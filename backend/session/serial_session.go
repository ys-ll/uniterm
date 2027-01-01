package session

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
)

type SerialSession struct {
	baseSession
	port                 serial.Port
	name                 string
	mode                 serial.Mode
	controlMu            sync.Mutex
	writeMu              sync.Mutex
	line                 serialLine
	lineMode             bool
	charDelay, lineDelay time.Duration
	nextWrite            time.Time
	receiveMode          string
	skipLF               bool
	quit                 chan struct{}
	quitOnce             sync.Once

	mu             sync.RWMutex
	enc            encoding.Encoding
	decoder        *encoding.Decoder
	decodeLeftover []byte
	decodeScratch  []byte

	localEcho   bool
	newlineMode string // "cr" | "crlf" | "lf"
	lfOut       lfOutputNormalizer
}

func NewSerialSession(id string) *SerialSession {
	return &SerialSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "serial",
			status:      StatusDisconnected,
		},
		quit: make(chan struct{}),
	}
}

func (s *SerialSession) Connect(config ConnectionConfig) error {
	s.SetLogOnConnect(config.LogOnConnect)
	s.localEcho = config.LocalEcho
	s.newlineMode = config.NewlineMode
	s.name = config.SerialPort
	s.receiveMode = config.SerialReceiveMode
	s.lineMode = config.SerialSendMode == "line"
	s.charDelay = time.Duration(min(max(config.SerialCharDelay, 0), 60000)) * time.Millisecond
	s.lineDelay = time.Duration(min(max(config.SerialLineDelay, 0), 60000)) * time.Millisecond
	mode, err := serialMode(config)
	if err != nil || s.name == "" {
		s.setStatus(StatusError)
		if err != nil {
			return err
		}
		return fmt.Errorf("select a serial port")
	}
	s.mode = mode
	s.setStatus(StatusConnecting)
	s.title = fmt.Sprintf("%s@%d", s.name, mode.BaudRate)
	port, err := serial.Open(s.name, &mode)
	if err != nil {
		s.setStatus(StatusError)
		return serialError(s.name, err)
	}
	// s.port is assigned once before readLoop starts. Write() is safe to call
	// on a closed port (returns an error), matching SSH/Telnet convention of
	// not nil-ing closed handles.
	s.port = port
	s.setStatus(StatusConnected)

	s.startEmitLoop()
	go s.readLoop()
	return nil
}

// Preserve bare CR in terminal mode: shells use it to redraw after Tab.
func (s *SerialSession) receive(data []byte) []byte {
	switch s.receiveMode {
	case "raw", "crlf":
		return data
	case "cr":
		out := make([]byte, 0, len(data))
		for _, b := range data {
			skip := s.skipLF && b == '\n'
			s.skipLF = b == '\r'
			if skip {
				continue
			}
			out = append(out, b)
			if s.skipLF {
				out = append(out, '\n')
			}
		}
		return out
	default:
		return s.lfOut.Normalize(data)
	}
}

// SetEncoding configures the character encoding for this session.
// name: "" / "utf-8" (passthrough) | "gbk" | "gb2312" | "gb18030" |
// "big5" | "shift-jis" | "euc-jp" | "euc-kr".
func (s *SerialSession) SetEncoding(name string) {
	enc := encodingByName(name)
	s.mu.Lock()
	s.enc = enc
	if enc == nil {
		s.decoder = nil
	} else {
		s.decoder = enc.NewDecoder()
	}
	s.decodeLeftover = nil
	s.mu.Unlock()
}

// decodeOutput converts a chunk of device bytes to UTF-8 using the configured
// decoder. Partial trailing multibyte sequences are buffered until the next
// call. Must only be called from the single readLoop goroutine.
func (s *SerialSession) decodeOutput(data []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.decoder == nil {
		return data
	}
	s.decodeScratch = s.decodeScratch[:0]
	s.decodeScratch = append(s.decodeScratch, s.decodeLeftover...)
	s.decodeScratch = append(s.decodeScratch, data...)
	src := s.decodeScratch

	var out []byte
	dst := make([]byte, 8192)
	for {
		nDst, nSrc, err := s.decoder.Transform(dst, src, false)
		out = append(out, dst[:nDst]...)
		src = src[nSrc:]
		if err == transform.ErrShortDst {
			continue
		}
		break
	}
	if len(src) > 0 {
		s.decodeLeftover = append(s.decodeLeftover[:0], src...)
	} else {
		s.decodeLeftover = src[:0]
	}
	return out
}

func (s *SerialSession) readLoop() {
	// 16 KiB reused read buffer; emitData/emitBinary's callbacks copy the
	// bytes, so buf[:n] can be handed off without an extra allocation.
	buf := make([]byte, 16384)
	for {
		n, err := s.port.Read(buf)
		if n > 0 {
			data := buf[:n]
			if s.IsZmodemMode() {
				s.emitBinary(data)
			} else if looksLikeZmodemHeader(data) {
				s.SetZmodemMode(true)
				s.emitBinary(data)
			} else {
				decoded := s.decodeOutput(s.receive(data))
				s.emitData(decoded)
			}
		}
		if err != nil {
			select {
			case <-s.quit:
				return
			default:
			}
			if err != io.EOF {
				s.emitData([]byte(fmt.Sprintf("\r\n\x1b[31m[Serial device disconnected or read error: %v]\x1b[0m\r\n", err)))
			} else {
				s.emitData(disconnectNotice("Serial device disconnected."))
			}
			s.Disconnect()
			return
		}
	}
}

func (s *SerialSession) Disconnect() error {
	s.quitOnce.Do(func() {
		s.SetZmodemMode(false)
		close(s.quit)
		s.controlMu.Lock()
		if s.port != nil {
			s.port.Close()
		}
		s.controlMu.Unlock()
		s.setStatus(StatusDisconnected)
	})
	return nil
}

func (s *SerialSession) Resize(cols, rows int) error {
	// Serial sessions don't support terminal resize in the SSH sense.
	// Store pending size for consistency but it's a no-op.
	s.SetPendingSize(cols, rows)
	return nil
}

func (s *SerialSession) IsConnected() bool {
	return s.Status() == StatusConnected
}

// ListSerialPorts returns the names of available serial ports.
func ListSerialPorts() ([]string, error) {
	ports, err := serial.GetPortsList()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(ports))
	for i, p := range ports {
		names[i] = p
	}
	return names, nil
}

type SerialDevice struct {
	Name    string `json:"name"`
	Product string `json:"product"`
	VID     string `json:"vid"`
	PID     string `json:"pid"`
}

func SerialPortDetails() ([]SerialDevice, error) {
	ports, err := ListSerialPorts()
	if err != nil {
		return nil, err
	}
	// Some drivers expose a port without a corresponding USB descriptor.
	details, _ := enumerator.GetDetailedPortsList()
	byName := map[string]*enumerator.PortDetails{}
	for _, p := range details {
		byName[p.Name] = p
	}
	result := make([]SerialDevice, 0, len(ports))
	for _, name := range ports {
		d := SerialDevice{Name: name}
		if p := byName[name]; p != nil {
			d.Product = p.Product
			if d.Product == "" {
				d.Product = p.Manufacturer
			}
			d.VID, d.PID = p.VID, p.PID
		}
		result = append(result, d)
	}
	return result, nil
}

func serialMode(c ConnectionConfig) (serial.Mode, error) {
	m := serial.Mode{BaudRate: c.SerialBaudRate, DataBits: c.SerialDataBits, FlowControl: c.SerialFlowControl}
	if m.DataBits == 0 {
		m.DataBits = 8
	}
	if m.BaudRate < 1 || m.BaudRate > 2147483647 || m.DataBits < 5 || m.DataBits > 8 {
		return m, errors.New("invalid serial baud rate or data bits")
	}
	switch c.SerialStopBits {
	case 0, 1:
		m.StopBits = serial.OneStopBit
	case 1.5:
		m.StopBits = serial.OnePointFiveStopBits
	case 2:
		m.StopBits = serial.TwoStopBits
	default:
		return m, errors.New("invalid serial stop bits")
	}
	parity, ok := map[string]serial.Parity{"": serial.NoParity, "none": serial.NoParity, "odd": serial.OddParity, "even": serial.EvenParity, "mark": serial.MarkParity, "space": serial.SpaceParity}[strings.ToLower(c.SerialParity)]
	if !ok {
		return m, errors.New("invalid serial parity")
	}
	m.Parity = parity
	switch m.FlowControl {
	case "", "none", "rtscts", "xonxoff":
	default:
		return m, errors.New("invalid serial flow control")
	}
	explicit := func(v string) bool { return v == "on" || v == "off" }
	if explicit(c.SerialDTR) || (m.FlowControl != "rtscts" && explicit(c.SerialRTS)) {
		m.InitialStatusBits = &serial.ModemOutputBits{DTR: c.SerialDTR != "off", RTS: m.FlowControl == "rtscts" || c.SerialRTS != "off"}
	}
	return m, nil
}

func serialError(name string, err error) error {
	hint := "check device and driver"
	if errors.Is(err, os.ErrNotExist) {
		hint = "reconnect the device and refresh the port list"
	}
	if errors.Is(err, os.ErrPermission) {
		hint = "check serial device permissions and group membership"
	}
	var pe *serial.PortError
	if errors.As(err, &pe) {
		switch pe.Code() {
		case serial.PortBusy:
			hint = "close other applications using the port or check access rights"
		case serial.PortNotFound:
			hint = "reconnect the device and refresh the port list"
		case serial.PermissionDenied:
			hint = "check serial device permissions and group membership"
		case serial.InvalidSerialPort, serial.InvalidSpeed, serial.InvalidParity, serial.InvalidDataBits, serial.InvalidStopBits:
			hint = "check baud rate, data bits, parity, stop bits and driver support"
		}
	}
	return fmt.Errorf("%s: %w (%s)", name, err, hint)
}

// Configure changes the live port only. Saved profiles are edited separately.
func (s *SerialSession) Configure(c ConnectionConfig) error {
	m, err := serialMode(c)
	if err != nil {
		return err
	}
	s.controlMu.Lock()
	defer s.controlMu.Unlock()
	if !s.IsConnected() {
		return errors.New("serial port disconnected")
	}
	prev := s.mode
	apply := func(next, old serial.Mode) error {
		if err := s.port.SetMode(&next); err != nil {
			return err
		}
		bits := func(mode serial.Mode) serial.ModemOutputBits {
			if mode.InitialStatusBits == nil {
				return serial.ModemOutputBits{DTR: true, RTS: true}
			}
			return *mode.InitialStatusBits
		}
		a, b := bits(next), bits(old)
		if a.DTR != b.DTR {
			if err := s.port.SetDTR(a.DTR); err != nil {
				return err
			}
		}
		if next.FlowControl != "rtscts" && (old.FlowControl == "rtscts" || a.RTS != b.RTS) {
			return s.port.SetRTS(a.RTS)
		}
		return nil
	}
	if err := apply(m, prev); err != nil {
		if undo := apply(prev, m); undo != nil {
			return fmt.Errorf("%w; restore failed: %v, reconnect device", err, undo)
		}
		return serialError(s.name, err)
	}
	s.mode = m
	return nil
}

func (s *SerialSession) SendBreak() error {
	s.controlMu.Lock()
	defer s.controlMu.Unlock()
	if !s.IsConnected() {
		return errors.New("serial port disconnected")
	}
	return s.port.Break(250 * time.Millisecond)
}

// Binary transfers bypass line editing, pacing, echo, codecs and newline conversion.
func (s *SerialSession) WriteBinary(data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.writeAll(data)
}

func (s *SerialSession) writeAll(data []byte) error {
	for len(data) > 0 {
		select {
		case <-s.quit:
			return io.ErrClosedPipe
		default:
		}
		if s.port == nil {
			return io.ErrClosedPipe
		}
		n, err := s.port.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func (s *SerialSession) Write(data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.lineMode {
		return s.editLine(data)
	}
	if err := s.sendText(data); err != nil {
		return err
	}
	if s.localEcho {
		s.emitData(translateNewlineInput("crlf", data))
	}
	return nil
}

func (s *SerialSession) sendText(data []byte) error {
	s.mu.RLock()
	enc := s.enc
	s.mu.RUnlock()
	// Pace complete Unicode characters and keep CRLF together, including
	// across successive IPC writes (the next deadline belongs to the session).
	for len(data) > 0 {
		n := len(data)
		if s.charDelay > 0 {
			_, n = utf8.DecodeRune(data)
		} else if s.lineDelay > 0 {
			if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
				n = i + 1
			}
		}
		endLine := data[n-1] == '\r' || data[n-1] == '\n'
		if data[n-1] == '\r' && n < len(data) && data[n] == '\n' {
			n++
		}
		if wait := time.Until(s.nextWrite); wait > 0 {
			select {
			case <-s.quit:
				return io.ErrClosedPipe
			case <-time.After(wait):
			}
		}
		payload := translateNewlineInput(s.newlineMode, encodeTerminalInput(enc, data[:n]))
		if err := s.writeAll(payload); err != nil {
			return err
		}
		delay := s.charDelay
		if endLine {
			delay = max(delay, s.lineDelay)
		}
		if delay > 0 {
			s.nextWrite = time.Now().Add(delay)
		}
		data = data[n:]
	}
	return nil
}

// History is per session and only collected when local echo is enabled.
type serialLine struct {
	buf     []rune
	pos     int
	history []string
	index   int
	draft   string
	afterCR bool
}

func (s *SerialSession) editLine(data []byte) error {
	l := &s.line
	var echo bytes.Buffer
	defer func() {
		if s.localEcho && echo.Len() > 0 {
			s.emitData(echo.Bytes())
		}
	}()
	left := func(n int) {
		if n > 0 {
			fmt.Fprintf(&echo, "\x1b[%dD", n)
		}
	}
	width := func(rs []rune) int { return runewidth.StringWidth(string(rs)) }
	for len(data) > 0 {
		r, n := utf8.DecodeRune(data)
		skip := r == '\n' && l.afterCR
		l.afterCR = r == '\r'
		if skip {
			data = data[n:]
			continue
		}
		switch r {
		case '\r', '\n':
			line := string(l.buf)
			if err := s.sendText([]byte(line + "\r")); err != nil {
				return err
			}
			if s.localEcho && line != "" && (len(l.history) == 0 || l.history[len(l.history)-1] != line) {
				l.history = append(l.history, line)
				if len(l.history) > 100 {
					l.history = l.history[1:]
				}
			}
			echo.WriteString("\r\n")
			l.buf, l.pos, l.index, l.draft = nil, 0, len(l.history), ""
		case 3:
			l.buf, l.pos, l.index, l.draft = nil, 0, len(l.history), ""
			echo.WriteString("^C\r\n")
			if err := s.sendText([]byte{3}); err != nil {
				return err
			}
		case 8, 127, 27:
			before := width(l.buf[:l.pos])
			key := "backspace"
			if r == 27 {
				if bytes.HasPrefix(data, []byte("\x1b[3~")) {
					key = "backspace"
					n = 4
				} else if len(data) >= 3 && (data[1] == '[' || data[1] == 'O') {
					key = string(data[2])
					n = 3
				} else {
					data = data[1:]
					continue
				}
			}
			switch key {
			case "backspace":
				if l.pos > 0 {
					l.pos--
					l.buf = append(l.buf[:l.pos], l.buf[l.pos+1:]...)
				}
			case "D":
				l.pos = max(0, l.pos-1)
			case "C":
				l.pos = min(len(l.buf), l.pos+1)
			case "A", "B":
				if l.index == len(l.history) {
					l.draft = string(l.buf)
				}
				if key == "A" {
					l.index = max(0, l.index-1)
				} else {
					l.index = min(len(l.history), l.index+1)
				}
				text := l.draft
				if l.index < len(l.history) {
					text = l.history[l.index]
				}
				l.buf = []rune(text)
				l.pos = len(l.buf)
			}
			left(before)
			echo.WriteString("\x1b[K")
			echo.WriteString(string(l.buf))
			left(width(l.buf[l.pos:]))
		default:
			l.buf = append(l.buf, 0)
			copy(l.buf[l.pos+1:], l.buf[l.pos:])
			l.buf[l.pos] = r
			echo.WriteString(string(l.buf[l.pos:]))
			l.pos++
			left(width(l.buf[l.pos:]))
		}
		data = data[n:]
	}
	return nil
}
