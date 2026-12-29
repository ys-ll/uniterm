package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/masterzen/winrm"
)

// WinRM runs a persistent PowerShell process inside a WS-Management shell and
// presents it as a line-oriented terminal: keystrokes are edited locally, a
// completed line is sent to the remote PowerShell process, and output streams
// back through the same emit path as other terminal sessions.
//
// The protocol has no pseudo-terminal, so there is no local echo or prompt
// from the remote side; the session owns both. A sentinel written to stdout
// after every evaluated line marks command completion and carries the current
// working directory for the local prompt.
type WinRMSession struct {
	baseSession

	mu       sync.Mutex
	client   *winrm.Client
	shell    *winrm.Shell
	cmd      *winrm.Command
	cancel   context.CancelFunc
	cleanup  func()
	quit     chan struct{}
	quitOnce sync.Once
	endOnce  sync.Once

	inputCh chan string

	// Local line-editing state.
	inMu      sync.Mutex
	line      []rune
	history   []string
	histIdx   int
	histSaved []rune
	escState  int
	escBuf    []rune
	lastWasCR bool
	executing bool
	exiting   bool

	// Output parser state; only touched by the stdout reader goroutine.
	outMu                  sync.Mutex
	pending                []byte
	stdoutText, stderrText winRMText

	onVersion       func(string)
	firstPromptSeen bool
	promptMu        sync.Mutex
	prompt          string

	// stderr mu: serializes CLIXML fragments across reads.
	errMu sync.Mutex
}

const (
	// winrmSentinel prefixes the marker the remote agent writes after each
	// command completes. The leading newline separates it from any output
	// that did not end with one.
	winrmSentinel = "\n__UE_DONE__:"
	// winrmExitAgent tells the remote agent loop to exit.
	winrmExitAgent = "__UE_EXIT__"
	// winrmOperationTimeout keeps the background output poll short so a
	// pending GetOutput request does not delay the next SendInput request
	// for long (the server serializes requests per shell).
	winrmOperationTimeout = "PT1S"
	// winrmEnvelopeSize matches the library default (153600).
	winrmEnvelopeSize = 153600
)

const (
	winrmEscNone = iota
	winrmEscPrefix
	winrmEscCSI
)

// winrmAgentScript is passed to powershell.exe -EncodedCommand. It reads
// UTF-8 lines from stdin, evaluates each in the same runspace (so variables,
// functions and the current location persist), and writes a sentinel line
// with the current directory after every command.
const winrmAgentScript = `$ProgressPreference = 'SilentlyContinue'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false } catch {}
try { $OutputEncoding = [Console]::OutputEncoding } catch {}
$__ue_in = New-Object System.IO.StreamReader([Console]::OpenStandardInput(), (New-Object System.Text.UTF8Encoding $false))
$__ue_out = [Console]::Out
$__ue_psver = ''
try { $__ue_psver = $PSVersionTable.PSVersion.ToString(2) } catch {}
$__ue_out.Write([char]10 + "__UE_DONE__:PSVER=" + $__ue_psver + [char]9 + (Get-Location).Path + [char]10)
$__ue_out.Flush()
while ($true) {
  $__ue_line = $__ue_in.ReadLine()
  if ($null -eq $__ue_line) { break }
  if ($__ue_line -eq '__UE_EXIT__') { break }
  if ($__ue_line -cmatch '^__UE_JOB__:(fg-[a-zA-Z0-9_-]+):([0-9]+)$') {
    $__ue_id = $Matches[1]
    $__ue_len = [int]$Matches[2]
    $__ue_buf = New-Object System.Text.StringBuilder
    while ($true) {
      $__ue_part = $__ue_in.ReadLine()
      if ($null -eq $__ue_part) { return }
      if ($__ue_part -eq '.') { break }
      [void]$__ue_buf.Append($__ue_part)
    }
    $__ue_rc = 1
    try {
      if ($__ue_buf.Length -ne $__ue_len) { throw 'WinRM: incomplete command; not executed' }
      $__ue_src = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($__ue_buf.ToString()))
      $__ue_block = [scriptblock]::Create($__ue_src + [Environment]::NewLine + '; $__ue_result=@($?, $global:LASTEXITCODE)')
      $global:LASTEXITCODE = 0
      $__ue_result = @($false, 1)
      . $__ue_block 2>&1 | Out-String -Stream | ForEach-Object { $__ue_out.WriteLine($_) }
      if ($__ue_result[0]) { $__ue_rc = 0 } elseif ($__ue_result[1]) { $__ue_rc = $__ue_result[1] }
    } catch {
      $__ue_out.WriteLine(($_ | Out-String))
    } finally {
      $__ue_buf = $__ue_src = $__ue_block = $null
      $__ue_out.Flush()
      $__ue_out.WriteLine('__UT_' + $__ue_id + ';' + $__ue_rc + '__')
      $__ue_out.Flush()
    }
  } else {
    try {
      Invoke-Expression $__ue_line 2>&1 | Out-Default
    } catch {
      $__ue_out.Write(($_ | Out-String) + [char]10)
      $__ue_out.Flush()
    }
  }
  $__ue_out.Write([char]10 + "__UE_DONE__:" + (Get-Location).Path + [char]10)
  $__ue_out.Flush()
}
`

// ForegroundShell selects the single-line PowerShell completion wrapper.
func (s *WinRMSession) ForegroundShell() string { return "powershell" }

func NewWinRMSession(id string) *WinRMSession {
	return &WinRMSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "winrm",
			status:      StatusDisconnected,
		},
		quit:    make(chan struct{}),
		inputCh: make(chan string, 16),
		histIdx: -1,
	}
}

func (s *WinRMSession) Connect(config ConnectionConfig) error {
	if strings.TrimSpace(config.Host) == "" {
		s.setStatus(StatusError)
		return fmt.Errorf("winrm host is required")
	}
	useHTTPS := config.WinRMUseHTTPS
	port := config.Port
	if port <= 0 {
		if useHTTPS {
			port = 5986
		} else {
			port = 5985
		}
	}

	client, cleanup, err := newWinRMClient(config, port, useHTTPS)
	if err != nil {
		s.setStatus(StatusError)
		return err
	}
	s.setStatus(StatusConnecting)
	s.title = fmt.Sprintf("%s:%d", config.Host, port)

	shell, err := client.CreateShell()
	if err != nil {
		cleanup()
		s.setStatus(StatusError)
		return fmt.Errorf("winrm open shell: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := shell.ExecuteWithContext(
		ctx,
		"powershell.exe",
		"-NoLogo", "-NoProfile", "-OutputFormat", "Text",
		"-EncodedCommand", encodePowerShellScript(winrmAgentScript),
	)
	if err != nil {
		cancel()
		_ = shell.Close()
		cleanup()
		s.setStatus(StatusError)
		return fmt.Errorf("winrm start powershell: %w", err)
	}

	s.mu.Lock()
	s.client = client
	s.shell = shell
	s.cmd = cmd
	s.cancel = cancel
	s.cleanup = cleanup
	s.mu.Unlock()
	s.firstPromptSeen = false
	s.inputCh = make(chan string, 16)

	s.startEmitLoop()
	s.setStatus(StatusConnected)

	go s.inputLoop(ctx, cmd)
	go s.readStdout(cmd)
	go s.readStderr(cmd)
	return nil
}

func encodePowerShellScript(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, len(units)*2)
	for i, u := range units {
		buf[2*i] = byte(u)
		buf[2*i+1] = byte(u >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func newWinRMClient(config ConnectionConfig, port int, useHTTPS bool) (*winrm.Client, func(), error) {
	auth, err := winrmAuthMechanism(config)
	if err != nil {
		return nil, func() {}, err
	}
	user := config.User
	domain := strings.TrimSpace(config.RdpDomain)
	if domain != "" && !strings.ContainsAny(user, "\\@") {
		user = domain + "\\" + user
	}

	endpoint := winrm.NewEndpoint(
		config.Host, port, useHTTPS, config.WinRMSkipVerify,
		nil, nil, nil, 30*time.Second,
	)
	params := winrm.NewParameters(winrmOperationTimeout, "en-US", winrmEnvelopeSize)
	cleanup := func() {}

	proxyFunc := winrmProxyFunc(config.Proxy)

	switch auth {
	case "ntlm":
		if proxyFunc != nil {
			params.TransportDecorator = func() winrm.Transporter {
				return winrm.NewClientNTLMWithProxyFunc(proxyFunc)
			}
		} else {
			params.TransportDecorator = func() winrm.Transporter { return &winrm.ClientNTLM{} }
		}
	case "basic":
		if proxyFunc != nil {
			params.TransportDecorator = func() winrm.Transporter {
				return winrm.NewClientWithProxyFunc(proxyFunc)
			}
		}
		// Nil decorator keeps the default transport, which sends HTTP Basic
		// credentials.
	case "kerberos":
		settings, kerbCleanup, err := winRMKerberosSettings(config, port, useHTTPS)
		if err != nil {
			return nil, cleanup, err
		}
		cleanup = kerbCleanup
		params.TransportDecorator = func() winrm.Transporter {
			return winrm.NewClientKerberos(settings)
		}
	}

	client, err := winrm.NewClientWithParameters(endpoint, user, config.Password, params)
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("winrm client: %w", err)
	}
	return client, cleanup, nil
}

// winrmAuthMechanism resolves the WinRM authentication mechanism. The shared
// AuthType selects the credential source: "kerberos" uses the local Kerberos
// ticket cache (kinit / KRB5CCNAME), while password/identity sources (identity
// has been materialized into password by Connect time) use the WinRM-specific
// NTLM/Basic mechanism.
func winrmAuthMechanism(config ConnectionConfig) (string, error) {
	if strings.EqualFold(strings.TrimSpace(config.AuthType), "kerberos") {
		return "kerberos", nil
	}
	switch strings.ToLower(strings.TrimSpace(config.WinRMAuthType)) {
	case "", "ntlm":
		return "ntlm", nil
	case "basic":
		return "basic", nil
	default:
		return "", fmt.Errorf("unsupported winrm auth type: %s", config.WinRMAuthType)
	}
}

func winrmProxyFunc(proxy *SocksProxy) func(*http.Request) (*url.URL, error) {
	if proxy == nil || proxy.Host == "" || proxy.Port <= 0 {
		return nil
	}
	scheme := "http"
	if strings.EqualFold(proxy.Kind, "socks5") || strings.EqualFold(proxy.Kind, "socks5h") {
		scheme = "socks5"
	}
	u := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(proxy.Host, strconv.Itoa(proxy.Port)),
	}
	if proxy.User != "" {
		u.User = url.UserPassword(proxy.User, proxy.Pass)
	}
	return http.ProxyURL(u)
}

func winRMKerberosSettings(config ConnectionConfig, port int, useHTTPS bool) (*winrm.Settings, func(), error) {
	cfgPath, err := kerberosConfigPath()
	if err != nil {
		return nil, func() {}, fmt.Errorf("winrm kerberos: %w", err)
	}
	proto := "http"
	if useHTTPS {
		proto = "https"
	}
	settings := &winrm.Settings{
		WinRMUsername: config.User,
		WinRMPassword: config.Password,
		WinRMHost:     config.Host,
		WinRMPort:     port,
		WinRMProto:    proto,
		WinRMInsecure: config.WinRMSkipVerify,
		KrbRealm:      config.KerberosRealm,
		KrbConfig:     cfgPath,
		KrbSpn:        "HTTP/" + config.Host,
	}
	cachePath, cleanup, err := kerberosCachePath()
	if err != nil {
		return nil, func() {}, fmt.Errorf("winrm kerberos: %w", err)
	}
	settings.KrbCCache = cachePath
	return settings, cleanup, nil
}

func (s *WinRMSession) inputLoop(ctx context.Context, cmd *winrm.Command) {
	for {
		select {
		case <-s.quit:
			return
		case <-ctx.Done():
			return
		case line := <-s.inputCh:
			if err := writeWinRMLine(cmd.Stdin, line); err != nil {
				select {
				case <-s.quit:
					return
				default:
				}
				s.emitData([]byte(fmt.Sprintf("\r\n\x1b[31m[WinRM input error: %v]\x1b[0m\r\n", err)))
				s.Disconnect()
				return
			}
		}
	}
}

// WS-Man wraps each stdin write in base64 and SOAP. Keep each send well
// below the envelope limit; the agent's StreamReader joins the chunks.
const winrmInputChunk = 32 * 1024

func writeWinRMLine(w io.Writer, line string) error {
	data := []byte(line + "\r\n")
	for len(data) > 0 {
		part := data[:min(len(data), winrmInputChunk)]
		// A short logical line alone is not sufficient if the host truncates an
		// individual WS-Man Send. Never combine job records in the same write.
		if strings.HasPrefix(line, "__UE_JOB__:") {
			if i := bytes.IndexByte(part, '\n'); i >= 0 {
				part = part[:i+1]
			}
		}
		n, err := w.Write(part)
		if err != nil {
			return err
		}
		if n != len(part) {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func (s *WinRMSession) readStdout(cmd *winrm.Command) {
	buf := make([]byte, 8192)
	for {
		n, err := cmd.Stdout.Read(buf)
		if n > 0 {
			s.RecordReadActivity()
			s.consumeOutput(buf[:n])
		}
		if err != nil {
			s.streamEnded(err)
			return
		}
	}
}

func (s *WinRMSession) readStderr(cmd *winrm.Command) {
	buf := make([]byte, 4096)
	for {
		n, err := cmd.Stderr.Read(buf)
		if n > 0 {
			text := s.stderrText.normalize(s.decodeStderr(buf[:n]))
			if len(text) > 0 {
				s.emitData(text)
			}
		}
		if err != nil {
			return
		}
	}
}

var (
	clixmlObjRe    = regexp.MustCompile(`(?s)<Objs[^>]*>.*</Objs>`)
	clixmlStringRe = regexp.MustCompile(`(?s)<S(?:\s[^>]*)?>([^<]*)</S>`)
	clixmlEscapeRe = regexp.MustCompile(`_x([0-9A-Fa-f]{4})_`)
)

// decodeStderr unwraps the CLIXML envelope PowerShell uses for its redirected
// error stream. Non-CLIXML data passes through unchanged. Fragments that do
// not yet form a complete document are dropped by the caller's next chunk.
func (s *WinRMSession) decodeStderr(data []byte) []byte {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	raw := string(data)
	if !strings.Contains(raw, "<Objs") && !strings.Contains(raw, "CLIXML") {
		return data
	}
	doc := clixmlObjRe.FindString(raw)
	if doc == "" {
		return nil
	}
	matches := clixmlStringRe.FindAllStringSubmatch(doc, -1)
	var out strings.Builder
	for _, m := range matches {
		text := html.UnescapeString(m[1])
		text = clixmlEscapeRe.ReplaceAllStringFunc(text, func(esc string) string {
			code, err := strconv.ParseInt(esc[2:6], 16, 32)
			if err != nil {
				return esc
			}
			return string(rune(code))
		})
		out.WriteString(text)
	}
	return []byte(out.String())
}

// WinRM mixes host LF and console CRLF. Normalize after protocol parsing,
// keeping per-stream state across reads (including split UTF-8 preambles).
type winRMText struct {
	midLine, lastCR bool
	prefix          []byte
}

func (t *winRMText) normalize(data []byte) []byte {
	const bom = "\xef\xbb\xbf"
	if len(t.prefix) > 0 {
		data = append(t.prefix, data...)
		t.prefix = nil
	}
	out := make([]byte, 0, len(data))
	for len(data) > 0 {
		if !t.midLine && data[0] == bom[0] {
			if len(data) < len(bom) && string(data) == bom[:len(data)] {
				t.prefix = bytes.Clone(data)
				break
			}
			if bytes.HasPrefix(data, []byte(bom)) {
				data = data[len(bom):]
				continue
			}
		}
		c := data[0]
		data = data[1:]
		if c == '\n' && !t.lastCR {
			out = append(out, '\r')
		}
		out = append(out, c)
		t.lastCR = c == '\r'
		t.midLine = c != '\n'
	}
	return out
}

func (s *WinRMSession) emitStdout(data []byte) {
	if out := s.stdoutText.normalize(data); len(out) > 0 {
		s.emitData(out)
	}
}

func (s *WinRMSession) consumeOutput(chunk []byte) {
	s.outMu.Lock()
	defer s.outMu.Unlock()

	s.pending = append(s.pending, chunk...)
	for {
		buf := s.pending
		idx := bytes.Index(buf, []byte(winrmSentinel))
		if idx < 0 {
			hold := len(winrmSentinel) - 1
			if len(buf) > hold {
				s.emitStdout(buf[:len(buf)-hold])
				s.pending = append(s.pending[:0], buf[len(buf)-hold:]...)
			}
			return
		}

		promptStart := idx + len(winrmSentinel)
		nl := bytes.IndexByte(buf[promptStart:], '\n')
		if nl < 0 {
			// The output before the marker is complete; hold the marker and
			// prompt bytes until the terminating newline arrives.
			if idx > 0 {
				s.emitStdout(buf[:idx])
				s.pending = append(s.pending[:0], buf[idx:]...)
			}
			return
		}

		head := buf[:idx]
		path := strings.TrimRight(string(buf[promptStart:promptStart+nl]), "\r")
		tail := buf[promptStart+nl+1:]

		s.emitStdout(head)
		if s.stdoutText.midLine {
			s.emitStdout([]byte("\n"))
		}
		s.stdoutText = winRMText{}
		s.pending = append([]byte(nil), tail...)
		s.handlePrompt(path)
	}
}

var winRMVersionPattern = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}$`)

// SetVersionCallback is installed before Connect, before the stdout reader starts.
func (s *WinRMSession) SetVersionCallback(cb func(string)) { s.onVersion = cb }

func (s *WinRMSession) handlePrompt(cwd string) {
	if !s.firstPromptSeen {
		s.firstPromptSeen = true
		if field, path, ok := strings.Cut(cwd, "\t"); ok && strings.HasPrefix(field, "PSVER=") {
			cwd = path
			v := strings.TrimPrefix(field, "PSVER=")
			if s.onVersion != nil && winRMVersionPattern.MatchString(v) {
				s.onVersion(v)
			}
		}
	}
	s.promptMu.Lock()
	s.prompt = cwd
	s.promptMu.Unlock()

	s.inMu.Lock()
	exiting := s.exiting
	s.executing = false
	s.inMu.Unlock()
	if exiting {
		return
	}
	s.emitData([]byte(s.promptText()))
}

func (s *WinRMSession) promptText() string {
	s.promptMu.Lock()
	cwd := s.prompt
	s.promptMu.Unlock()
	if cwd == "" {
		return "\x1b[33mPS>\x1b[0m "
	}
	return "\x1b[33mPS " + cwd + ">\x1b[0m "
}

// Keep physical lines short even on legacy WinRM hosts. Queue the entire
// frame at once so keystrokes cannot interleave with the payload.
const winrmPayloadWidth = 640

func frameWinRMJob(line string) (string, error) {
	header, payload, ok := strings.Cut(line, "__UE_JOB__:")
	if !ok || header != "" {
		return "", errors.New("WinRM: missing job header")
	}
	id, rest, _ := strings.Cut(payload, ":")
	length, body, ok := strings.Cut(rest, ":")
	if !ok || !winrmJobID.MatchString(id) || length != strconv.Itoa(len(body)) || strings.ContainsAny(body, "\r\n.") {
		return "", errors.New("WinRM: invalid job frame")
	}
	var buf strings.Builder
	buf.WriteString("__UE_JOB__:" + id + ":" + length + "\r\n")
	for len(body) > 0 {
		n := min(len(body), winrmPayloadWidth)
		buf.WriteString(body[:n])
		buf.WriteString("\r\n")
		body = body[n:]
	}
	buf.WriteByte('.')
	return buf.String(), nil
}

var winrmJobID = regexp.MustCompile(`^fg-[a-zA-Z0-9_-]{1,80}$`)

// WriteForegroundLine bypasses the interactive editor and its local echo.
func (s *WinRMSession) WriteForegroundLine(line string) error {
	s.inMu.Lock()
	defer s.inMu.Unlock()
	if s.exiting {
		return io.ErrClosedPipe
	}
	if len(s.line) != 0 || s.escState != winrmEscNone {
		return errors.New("WinRM: finish or clear pending terminal input first")
	}
	frame, err := frameWinRMJob(line)
	if err != nil {
		return err
	}
	select {
	case <-s.quit:
		return io.ErrClosedPipe
	case s.inputCh <- frame:
		s.executing = true
		s.emitData([]byte("\r\n"))
		return nil
	default:
		return errors.New("WinRM input queue full")
	}
}

func (s *WinRMSession) Write(data []byte) error {
	s.inMu.Lock()
	defer s.inMu.Unlock()
	if s.exiting {
		return nil
	}
	for _, r := range string(data) {
		if r != '\r' && r != '\n' {
			s.lastWasCR = false
		}
		if s.escState != winrmEscNone {
			s.handleEscapeRuneLocked(r)
			continue
		}
		switch r {
		case '\x1b':
			s.escState = winrmEscPrefix
		case '\r':
			s.lastWasCR = true
			s.submitLocked()
		case '\n':
			if s.lastWasCR {
				s.lastWasCR = false
				continue
			}
			s.submitLocked()
		case 0x7f, 0x08:
			if len(s.line) > 0 {
				s.line = s.line[:len(s.line)-1]
				s.emitData([]byte("\b \b"))
			}
		case 0x03:
			s.line = s.line[:0]
			s.histIdx = -1
			if s.executing {
				s.emitData([]byte("^C\r\n\x1b[33m[WinRM cannot interrupt a running command]\x1b[0m\r\n"))
			} else {
				s.emitData([]byte("^C\r\n" + s.promptText()))
			}
		default:
			if r >= 0x20 {
				s.line = append(s.line, r)
				s.emitData([]byte(string(r)))
			}
		}
	}
	return nil
}

func (s *WinRMSession) handleEscapeRuneLocked(r rune) {
	switch s.escState {
	case winrmEscPrefix:
		if r == '[' || r == 'O' {
			s.escState = winrmEscCSI
			s.escBuf = s.escBuf[:0]
		} else {
			s.escState = winrmEscNone
		}
	case winrmEscCSI:
		s.escBuf = append(s.escBuf, r)
		if r >= 0x40 && r <= 0x7e {
			seq := string(s.escBuf)
			s.escBuf = s.escBuf[:0]
			s.escState = winrmEscNone
			switch seq {
			case "A":
				s.historyPrevLocked()
			case "B":
				s.historyNextLocked()
			}
		} else if len(s.escBuf) > 16 {
			s.escBuf = s.escBuf[:0]
			s.escState = winrmEscNone
		}
	}
}

func (s *WinRMSession) historyPrevLocked() {
	if len(s.history) == 0 {
		return
	}
	if s.histIdx == -1 {
		s.histSaved = append([]rune(nil), s.line...)
		s.histIdx = len(s.history) - 1
	} else if s.histIdx > 0 {
		s.histIdx--
	} else {
		return
	}
	s.line = append(s.line[:0], []rune(s.history[s.histIdx])...)
	s.redrawLineLocked()
}

func (s *WinRMSession) historyNextLocked() {
	if s.histIdx == -1 {
		return
	}
	if s.histIdx < len(s.history)-1 {
		s.histIdx++
		s.line = append(s.line[:0], []rune(s.history[s.histIdx])...)
	} else {
		s.histIdx = -1
		s.line = append(s.line[:0], s.histSaved...)
		s.histSaved = nil
	}
	s.redrawLineLocked()
}

func (s *WinRMSession) redrawLineLocked() {
	s.emitData([]byte("\r\x1b[K" + s.promptText() + string(s.line)))
}

func (s *WinRMSession) submitLocked() {
	line := string(s.line)
	s.line = s.line[:0]
	s.lastWasCR = false
	s.histIdx = -1
	s.histSaved = nil
	s.emitData([]byte("\r\n"))

	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		s.emitData([]byte(s.promptText()))
		return
	}
	if len(s.history) == 0 || s.history[len(s.history)-1] != line {
		s.history = append(s.history, line)
	}
	if strings.EqualFold(trimmed, "exit") || strings.EqualFold(trimmed, "quit") {
		s.exiting = true
		s.sendLineLocked(winrmExitAgent)
		return
	}
	s.executing = true
	s.sendLineLocked(line)
}

func (s *WinRMSession) sendLineLocked(line string) {
	select {
	case s.inputCh <- line:
	case <-s.quit:
	}
}

func (s *WinRMSession) streamEnded(err error) {
	select {
	case <-s.quit:
		return
	default:
	}
	s.endOnce.Do(func() {
		s.inMu.Lock()
		exiting := s.exiting
		s.inMu.Unlock()
		if exiting {
			s.emitData([]byte("\r\nSession closed.\r\n"))
		} else if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
			s.emitData([]byte(fmt.Sprintf("\r\n\x1b[31m[WinRM connection lost: %v]\x1b[0m\r\n", err)))
		} else {
			s.emitData(disconnectNotice("Connection closed by remote host."))
		}
		s.Disconnect()
	})
}

func (s *WinRMSession) Disconnect() error {
	s.quitOnce.Do(func() {
		close(s.quit)
		s.setStatus(StatusDisconnected)

		s.mu.Lock()
		cancel := s.cancel
		shell := s.shell
		cleanup := s.cleanup
		s.mu.Unlock()

		if cancel != nil {
			cancel()
		}
		go func() {
			if shell != nil {
				_ = shell.Close()
			}
			if cleanup != nil {
				cleanup()
			}
		}()
	})
	return nil
}

// Resize is a no-op for WinRM: the remote PowerShell process has no
// pseudo-terminal whose size could be negotiated.
func (s *WinRMSession) Resize(cols, rows int) error {
	s.SetPendingSize(cols, rows)
	return nil
}

func (s *WinRMSession) IsConnected() bool {
	return s.Status() == StatusConnected
}
