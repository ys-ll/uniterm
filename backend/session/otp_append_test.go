package session

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// idmServer mimics RHEL IdM + SSSD: password+code is one password, each code
// works once, and a good login is cached for cacheFor.
type idmServer struct {
	mu       sync.Mutex
	clock    time.Time
	cacheFor time.Duration
	lastStep int64
	cached   string
	cachedAt time.Time
	attempts []string
	failures int
	online   int // logins that spent a code
}

func (m *idmServer) now() time.Time { m.mu.Lock(); defer m.mu.Unlock(); return m.clock }
func (m *idmServer) advance(d time.Duration) {
	m.mu.Lock()
	m.clock = m.clock.Add(d)
	m.mu.Unlock()
}

func (m *idmServer) check(pw string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts = append(m.attempts, pw)
	if pw == m.cached && pw != "" && m.clock.Sub(m.cachedAt) < m.cacheFor {
		return nil
	}
	code, _ := totpCode(testTOTPSecret, m.clock)
	step := m.clock.Unix() / 30
	if pw != "base"+code || step <= m.lastStep {
		m.failures++
		return errors.New("denied")
	}
	m.lastStep, m.cached, m.cachedAt = step, pw, m.clock
	m.online++
	return nil
}

// startIdM serves m and points the package's code store at its clock.
func startIdM(t *testing.T, m *idmServer, form string) ConnectionConfig {
	t.Helper()
	withTempKnownHosts(t)
	m.clock = time.Unix(1_900_000_005, 0)
	cfg := &ssh.ServerConfig{MaxAuthTries: 3}
	if form == "password" || form == "both" {
		cfg.PasswordCallback = func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) { return nil, m.check(string(pw)) }
	}
	if form != "password" {
		cfg.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			questions := []string{"Password: "}
			if form == "factors" { // sshd sends PAM prompts one at a time
				questions = []string{"First Factor: ", "Second Factor (optional): "}
			}
			err := errors.New("denied")
			for try := 0; try < 2 && err != nil; try++ { // re-asks after a refusal
				var pw string
				for _, q := range questions {
					a, askErr := ask("", "", []string{q}, []bool{false})
					if askErr != nil {
						return nil, askErr
					}
					pw += a[0]
				}
				err = m.check(pw)
			}
			return nil, err
		}
	}
	host, port, _ := net.SplitHostPort(startAuthTestServer(t, cfg))
	p, _ := strconv.Atoi(port)

	store := newOTPStore()
	store.now = m.now
	store.wait = func(d time.Duration, _ <-chan struct{}) error { m.advance(d); return nil }
	old := appendedOTP
	appendedOTP = store
	t.Cleanup(func() { appendedOTP = old })
	return ConnectionConfig{Type: "ssh", Host: host, Port: p, User: "alice", AuthType: "password", Password: "base",
		TOTPEnabled: true, TOTPSecret: testTOTPSecret, TOTPMode: TOTPModeAppend, TOTPReuseMinutes: 10}
}

func mustLogin(t *testing.T, config ConnectionConfig) {
	t.Helper()
	client, err := dialSSHProbe(config)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	client.Close()
}

func TestAppendOTPLoginAndReuse(t *testing.T) {
	for _, form := range []string{"password", "single", "factors", "both"} {
		t.Run(form, func(t *testing.T) {
			m := &idmServer{cacheFor: 10 * time.Minute}
			config := startIdM(t, m, form)
			mustLogin(t, config)
			m.advance(9 * time.Minute)
			mustLogin(t, config) // same password+code, still cached by the server
			if m.online != 1 || m.failures != 0 {
				t.Fatalf("within the window: %d codes spent, %d failures", m.online, m.failures)
			}
			m.advance(2 * time.Minute)
			mustLogin(t, config) // window over: a new code, without a failed try
			if m.online != 2 || m.failures != 0 {
				t.Fatalf("after the window: %d codes spent, %d failures", m.online, m.failures)
			}
		})
	}
}

func TestAppendOTPWithoutReuseWaitsForUnusedCode(t *testing.T) {
	m := &idmServer{}
	config := startIdM(t, m, "password")
	config.TOTPReuseMinutes = 0
	for i := 0; i < 3; i++ {
		mustLogin(t, config)
	}
	if m.online != 3 || m.failures != 0 {
		t.Fatalf("%d codes spent, %d failures", m.online, m.failures)
	}
}

func TestAppendOTPRecoversWhenServerCacheEndsEarly(t *testing.T) {
	for _, form := range []string{"password", "single", "factors", "both"} {
		t.Run(form, func(t *testing.T) {
			m := &idmServer{cacheFor: time.Minute} // shorter than the configured 10 minutes
			config := startIdM(t, m, form)
			mustLogin(t, config)
			m.advance(5 * time.Minute)
			mustLogin(t, config)
			terminalLogin(t, config, func(p string) string { t.Errorf("asked %q", p); return "" })
			// The outdated one must be refused only once (account lockout).
			if m.online != 2 || m.failures != 1 {
				t.Fatalf("%d codes spent, %d failures", m.online, m.failures)
			}
		})
	}
}

func TestAppendOTPUnattendedNeedsTerminalForTypedCode(t *testing.T) {
	m := &idmServer{cacheFor: 10 * time.Minute}
	config := startIdM(t, m, "password")
	config.TOTPEnabled, config.TOTPSecret = false, ""
	if _, err := dialSSHProbe(config); err == nil || !strings.Contains(err.Error(), "one-time code") {
		t.Fatalf("err = %v, want a one-time code message", err)
	}
	if len(m.attempts) != 0 {
		t.Fatalf("sent %d passwords without a code", len(m.attempts))
	}
}

// terminalLogin runs a terminal Connect, answering prompts in order. The test
// server refuses the shell channel, so Connect ends after authentication.
func terminalLogin(t *testing.T, config ConnectionConfig, answer func(prompt string) string) {
	t.Helper()
	s := NewSSHSession("t")
	var mu sync.Mutex
	seen := ""
	s.SetOnDataCallback(func(b []byte) {
		mu.Lock()
		defer mu.Unlock()
		seen += string(b)
		for _, p := range []string{"One-time code: ", "Password: "} {
			if strings.HasSuffix(strings.TrimRight(seen, " "), strings.TrimSpace(p)) {
				seen = ""
				go s.Write([]byte(answer(p) + "\r"))
			}
		}
	})
	done := make(chan error, 1)
	go func() { done <- s.Connect(config) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "new session") {
			t.Fatalf("Connect = %v, want it to get past authentication", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Connect hung")
	}
}

func TestAppendOTPTypedCodeIsReused(t *testing.T) {
	m := &idmServer{cacheFor: 10 * time.Minute}
	config := startIdM(t, m, "password")
	config.TOTPEnabled, config.TOTPSecret, config.Password = false, "", ""
	asked := 0
	answer := func(p string) string {
		asked++
		if p == "Password: " {
			return "base"
		}
		code, _ := totpCode(testTOTPSecret, m.now())
		return code
	}
	terminalLogin(t, config, answer)
	if asked != 2 || m.online != 1 || m.failures != 0 {
		t.Fatalf("asked %d, codes %d, failures %d", asked, m.online, m.failures)
	}
	mustLogin(t, config) // e.g. monitoring: unattended, reuses the terminal's
	terminalLogin(t, config, answer)
	if asked != 2 || m.online != 1 {
		t.Fatalf("second login asked again: asked %d, codes %d", asked, m.online)
	}
}

func TestAppendOTPRemembersRetypedPassword(t *testing.T) {
	for _, form := range []string{"single", "both"} {
		t.Run(form, func(t *testing.T) {
			m := &idmServer{cacheFor: 10 * time.Minute}
			config := startIdM(t, m, form)
			config.Password = "outdated"
			terminalLogin(t, config, func(string) string {
				code, _ := totpCode(testTOTPSecret, m.now())
				return "base" + code
			})
			mustLogin(t, config)
			if m.failures != 1 || m.online != 1 {
				t.Fatalf("%d codes spent, %d failures", m.online, m.failures)
			}
		})
	}
}

func TestAppendOTPSudoFill(t *testing.T) {
	m := &idmServer{cacheFor: 10 * time.Minute}
	config := startIdM(t, m, "password")
	_, resolved, err := withAppendedOTP(config, otpInteraction{}, dialSSHProbeOnce)
	if err != nil {
		t.Fatal(err)
	}
	h := newWatcherHarness(t, "")
	current, fresh := otpForPrompt(resolved, nil)
	h.w.password = func() (string, PasswordPromptSource) { return current(), PasswordSourceSaved }
	h.w.fresh = fresh
	h.w.onRefused = func(pw string) { appendedOTP.forget(otpKey(resolved), pw) }

	fill := func(prompt string) string {
		t.Helper()
		h.w.Feed("$ sudo true\r\n" + prompt)
		h.fireSettle()
		ev := h.lastEvent(t)
		if ev.Type != "offer" || !ev.HasPassword || ev.PreviouslyFailed {
			t.Fatalf("offer = %+v", ev)
		}
		if err := h.w.Fill(ev.OfferID); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(h.written[len(h.written)-1], "\r")
	}
	first := fill("[sudo] password for alice: ")
	if first != resolved.Password || m.check(first) != nil {
		t.Fatal("sudo should reuse the login's password+code inside the window")
	}
	h.w.Feed("\r\n")
	h.now = h.now.Add(time.Minute)
	m.advance(11 * time.Minute)
	second := fill("First Factor: ")
	if second == first || m.check(second) != nil {
		t.Fatal("sudo needs a new code after the window")
	}
	h.w.Feed("\r\nSorry, try again.\r\n")
	m.advance(time.Minute)
	if third := fill("First Factor: "); third == second {
		t.Fatal("a refused password+code was offered again")
	}
	if h.w.Fill("stale") == nil {
		t.Fatal("stale offer accepted")
	}
}

func TestSeparateOTPAnswersFactorPrompts(t *testing.T) {
	config := ConnectionConfig{AuthType: "password", Password: "saved", TOTPEnabled: true, TOTPSecret: testTOTPSecret}
	cb := automaticTOTPChallenge(config, nil)
	a, err := cb("", "", []string{"First Factor: "}, []bool{false})
	if err != nil || a[0] != "saved" {
		t.Fatalf("first factor: %v %v", a, err)
	}
	a, err = cb("", "", []string{"Second Factor (optional): "}, []bool{false})
	if err != nil || len(a[0]) != 6 {
		t.Fatalf("second factor: %d chars, %v", len(a[0]), err)
	}
}

func TestAppendOTPIgnoredForKeyLogins(t *testing.T) {
	if appendsOTP(ConnectionConfig{AuthType: "key", TOTPMode: TOTPModeAppend}) {
		t.Fatal("append must only apply to password logins")
	}
}

func TestAppendOTPSharedIdentityAcrossHosts(t *testing.T) {
	id := Identity{ID: "i1", Username: "alice", AuthType: "password", Password: "base",
		TOTPEnabled: true, TOTPSecret: testTOTPSecret, TOTPMode: TOTPModeAppend, TOTPReuseMinutes: 10}
	resolve := func(string) (Identity, bool) { return id, true }
	m := &idmServer{} // one directory, no login cache: every code works once
	host := startIdM(t, m, "password")
	for i := 0; i < 3; i++ {
		config, err := MaterializeIdentity(ConnectionConfig{Host: host.Host, Port: host.Port, AuthType: "identity", IdentityId: "i1"}, resolve)
		if err != nil {
			t.Fatal(err)
		}
		// Tunnel target makes each one a different host for the reuse cache.
		config.TunnelTargetHost, config.TunnelTargetPort = "host"+strconv.Itoa(i), 22
		mustLogin(t, config)
	}
	if m.online != 3 || m.failures != 0 {
		t.Fatalf("%d codes spent, %d failures", m.online, m.failures)
	}

	own, _ := MaterializeIdentity(ConnectionConfig{AuthType: "identity", IdentityId: "i1", TOTPMode: TOTPModeAppend, TOTPReuseMinutes: 3}, resolve)
	if own.TOTPEnabled || own.TOTPSecret != "" || own.TOTPReuseMinutes != 3 {
		t.Fatal("the connection's own OTP setting must win")
	}
}

func TestAppendOTPParallelLoginsShareOneCode(t *testing.T) {
	m := &idmServer{cacheFor: 10 * time.Minute}
	config := startIdM(t, m, "password")
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client, err := dialSSHProbe(config)
			if err != nil {
				t.Errorf("login: %v", err)
				return
			}
			client.Close()
		}()
	}
	wg.Wait()
	if m.online != 1 || m.failures != 0 {
		t.Fatalf("%d codes spent, %d failures", m.online, m.failures)
	}
}
