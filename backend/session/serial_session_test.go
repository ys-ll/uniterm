package session

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"go.bug.st/serial"
)

type fakeSerial struct {
	serial.Port
	buf      bytes.Buffer
	modes    []serial.Mode
	dtr, rts []bool
	duration time.Duration
}

func (p *fakeSerial) Write(b []byte) (int, error) { return p.buf.Write(b[:min(2, len(b))]) }
func (p *fakeSerial) SetDTR(v bool) error         { p.dtr = append(p.dtr, v); return nil }
func (p *fakeSerial) SetRTS(v bool) error         { p.rts = append(p.rts, v); return nil }
func (p *fakeSerial) Break(d time.Duration) error { p.duration = d; return nil }
func (p *fakeSerial) SetMode(m *serial.Mode) error {
	p.modes = append(p.modes, *m)
	if m.BaudRate == 42 {
		return errors.New("unsupported")
	}
	return nil
}
func serialFixture() (*SerialSession, *fakeSerial) {
	s := NewSerialSession("test")
	p := &fakeSerial{}
	s.port = p
	s.setStatus(StatusConnected)
	s.mode, _ = serialMode(ConnectionConfig{SerialBaudRate: 9600})
	return s, p
}

func TestSerialFlowAndLiveControl(t *testing.T) {
	s, p := serialFixture()
	if s.mode.InitialStatusBits != nil || s.mode.DataBits != 8 {
		t.Fatal("unexpected default mode")
	}
	c := ConnectionConfig{SerialBaudRate: 115200, SerialFlowControl: "rtscts", SerialDTR: "off", SerialRTS: "off"}
	if err := s.Configure(c); err != nil {
		t.Fatal(err)
	}
	if len(p.rts) != 0 || len(p.dtr) != 1 || p.dtr[0] || s.mode.FlowControl != "rtscts" {
		t.Fatal("hardware flow must own RTS")
	}
	c.SerialFlowControl = "xonxoff"
	if err := s.Configure(c); err != nil || len(p.rts) != 1 || p.rts[0] {
		t.Fatalf("RTS not restored: %v", err)
	}
	c.SerialBaudRate = 42
	if s.Configure(c) == nil || p.modes[len(p.modes)-1].BaudRate != 115200 {
		t.Fatal("rollback failed")
	}
	if err := s.SendBreak(); err != nil || p.duration != 250*time.Millisecond {
		t.Fatal("break")
	}
	c.SerialFlowControl = "bad"
	if s.Configure(c) == nil {
		t.Fatal("invalid flow accepted")
	}
}

func TestSerialReceiveSplitAndTabRedraw(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"auto", "abc\t\rprompt\r\nnext\r\n"},
		{"cr", "abc\t\r\nprompt\r\nnext\n"},
		{"raw", "abc\t\rprompt\r\nnext\n"},
	} {
		data := []byte("abc\t\rprompt\r\nnext\n")
		for i := 0; i <= len(data); i++ {
			s := NewSerialSession("test")
			s.receiveMode = tc.mode
			got := string(s.receive(data[:i])) + string(s.receive(data[i:]))
			if got != tc.want {
				t.Fatalf("mode %s split %d: %q", tc.mode, i, got)
			}
		}
	}
}

func TestSerialTextAndRaw(t *testing.T) {
	s, p := serialFixture()
	s.SetEncoding("gbk")
	s.newlineMode = "crlf"
	s.localEcho = true
	var echo bytes.Buffer
	s.SetOnDataCallback(func(b []byte) { echo.Write(b) })
	if err := s.Write([]byte("中\r")); err != nil {
		t.Fatal(err)
	}
	if p.buf.String() != "\xd6\xd0\r\n" || echo.String() != "中\r\n" {
		t.Fatalf("%x %q", p.buf.Bytes(), echo.String())
	}
	p.buf.Reset()
	s.lineMode = true
	raw := []byte{0, 0xff, 13, 17, 19, 10}
	if err := s.WriteBinary(raw); err != nil || !bytes.Equal(raw, p.buf.Bytes()) || echo.String() != "中\r\n" {
		t.Fatalf("binary altered %x", p.buf.Bytes())
	}
	if got := string(s.decodeOutput([]byte{0xd6})) + string(s.decodeOutput([]byte{0xd0})); got != "中" {
		t.Fatal(got)
	}
}

func TestSerialArrowKeysStayLocal(t *testing.T) {
	s, p := serialFixture()
	s.lineMode, s.localEcho = true, true
	for _, key := range []string{"one\r", "two\r", "draft", "\x1b[A", "\x1b[A", "\x1b[B", "\x1b[D", "\x1b[D", "\x1b[C", "!", "\r"} {
		if err := s.Write([]byte(key)); err != nil {
			t.Fatal(err)
		}
	}
	if got := p.buf.String(); got != "one\rtwo\rtw!o\r" {
		t.Fatalf("unexpected device input %q", got)
	}
}

func TestSerialLineEditingAndPacing(t *testing.T) {
	s, p := serialFixture()
	s.lineMode, s.localEcho = true, true
	s.newlineMode = "lf"
	if err := s.Write([]byte("ac\x1b[Db")); err != nil || p.buf.Len() != 0 {
		t.Fatal("early write")
	}
	if err := s.Write([]byte("\r\nx\x7fy\r\x1b[A\r")); err != nil || p.buf.String() != "abc\ny\ny\n" {
		t.Fatalf("line edit: %q %v", p.buf.String(), err)
	}
	s.lineDelay = time.Hour
	if err := s.Write([]byte("last\r")); err != nil || time.Until(s.nextWrite) < time.Minute {
		t.Fatal("missing delay")
	}
	close(s.quit)
	if !errors.Is(s.Write([]byte("new\r")), io.ErrClosedPipe) {
		t.Fatal("delay should abort at disconnect")
	}
}
