package session

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ys-ll/uniterm/backend/credentials"
	"golang.org/x/crypto/ssh"
)

// Appended one-time codes (RHEL IdM / FreeIPA password+OTP, RADIUS …).
//
// These servers want "<password><code>" as ONE password instead of asking for
// the code separately. withAppendedOTP builds that password right before a
// login and hands the dial code a config whose Password is the combined
// value, so every password path works unchanged.
//
// A code is accepted once by the server. Servers can cache a successful login
// (SSSD cached_auth_timeout), during which the SAME combined password keeps
// working; TOTPReuseMinutes mirrors that window so further logins and sudo on
// the host don't each need a new code. Combined passwords live in memory only.

// TOTPModeAppend is the ConnectionConfig.TOTPMode value for appended codes.
// Empty keeps the separate-prompt behavior of automaticTOTPChallenge.
const TOTPModeAppend = "append"

const (
	totpPeriod = 30 * time.Second
	// Stop reusing slightly before the server does, so a login that starts at
	// the very end of the window is not refused.
	otpReuseMargin = 10 * time.Second
	// Longest queue of logins waiting for their own unused code. A terminal
	// shows the wait, so opening many hosts that share a token may queue.
	otpMaxPeriodsAhead         = 4
	otpMaxPeriodsAheadTerminal = 20
)

var (
	firstFactorPrompt  = regexp.MustCompile(`(?i)\bfirst[ -]+factor\b`)
	secondFactorPrompt = regexp.MustCompile(`(?i)\bsecond[ -]+factor\b`)
)

func appendsOTP(config ConnectionConfig) bool {
	return config.TOTPMode == TOTPModeAppend && (config.AuthType == "" || config.AuthType == "password")
}

func (c ConnectionConfig) otpAlreadySent() bool { return c.otpSent != nil && c.otpSent.Load() }

// passwordMethod is ssh.Password for an appended code that goes out only once:
// keyboard-interactive is tried first, and repeating a combination it already
// had refused would count twice towards an account lockout.
func passwordMethod(config ConnectionConfig) ssh.AuthMethod {
	if config.otpSent == nil {
		return ssh.Password(config.Password)
	}
	return ssh.PasswordCallback(func() (string, error) {
		if config.otpSent.Swap(true) {
			return "", errors.New(savedPasswordRefused)
		}
		return config.Password, nil
	})
}

// otpKey identifies the server-side login cache: one account on one host. A
// tunneled connection is keyed by its real target, not the local forwarder.
func otpKey(config ConnectionConfig) string {
	host, port := config.Host, config.Port
	if config.TunnelTargetHost != "" {
		host, port = config.TunnelTargetHost, config.TunnelTargetPort
	}
	return config.User + "@" + net.JoinHostPort(strings.ToLower(host), strconv.Itoa(port))
}

type otpReuseEntry struct {
	password string
	expires  time.Time
}

type otpStore struct {
	mu      sync.Mutex
	entries map[string]otpReuseEntry
	// lastStep is the newest time step used per secret (hashed): the server
	// refuses a code it has already seen.
	lastStep map[[sha256.Size]byte]int64
	// logins holds one slot per key: parallel logins to a host take turns, so
	// the later ones reuse the first one's code.
	logins map[string]chan struct{}
	now    func() time.Time
	wait   func(d time.Duration, done <-chan struct{}) error
}

func newOTPStore() *otpStore {
	return &otpStore{
		entries:  map[string]otpReuseEntry{},
		lastStep: map[[sha256.Size]byte]int64{},
		logins:   map[string]chan struct{}{},
		now:      time.Now,
		wait: func(d time.Duration, done <-chan struct{}) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-t.C:
				return nil
			case <-done:
				return errors.New("auth cancelled")
			}
		},
	}
}

var appendedOTP = newOTPStore()

func (s *otpStore) get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[key]
	if !ok {
		return "", false
	}
	if !s.now().Before(e.expires) {
		delete(s.entries, key)
		return "", false
	}
	return e.password, true
}

// put remembers a combined password for reuse, counted from its first use.
func (s *otpStore) put(key, password string, usedAt time.Time, reuseMinutes int) {
	if reuseMinutes <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[key] = otpReuseEntry{password, usedAt.Add(time.Duration(reuseMinutes)*time.Minute - otpReuseMargin)}
}

// acquire waits for this key's login turn and returns its release function.
func (s *otpStore) acquire(key string, done <-chan struct{}) (func(), error) {
	s.mu.Lock()
	slot := s.logins[key]
	if slot == nil {
		slot = make(chan struct{}, 1)
		s.logins[key] = slot
	}
	s.mu.Unlock()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-done:
		return nil, errors.New("auth cancelled")
	}
}

// forget drops password for key; a newer one stored meanwhile is kept.
func (s *otpStore) forget(key, password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries[key].password == password {
		delete(s.entries, key)
	}
}

// code returns a code for secret that no login has used yet, waiting for the
// next 30-second step when the current one is spent.
func (s *otpStore) code(secret string, note func(wait time.Duration), done <-chan struct{}) (string, error) {
	now := s.now()
	if _, err := totpCode(secret, now); err != nil {
		return "", err
	}
	id := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(secret))))
	period := int64(totpPeriod / time.Second)
	current := now.Unix() / period

	s.mu.Lock()
	step := current
	if last, ok := s.lastStep[id]; ok && last >= step {
		step = last + 1
	}
	limit := int64(otpMaxPeriodsAhead)
	if note != nil {
		limit = otpMaxPeriodsAheadTerminal
	}
	if step-current > limit {
		s.mu.Unlock()
		return "", errors.New("too many logins are waiting for a one-time code, try again in a minute")
	}
	s.lastStep[id] = step
	s.mu.Unlock()

	at := now
	if step > current {
		at = time.Unix(step*period, 0)
		d := at.Sub(now)
		if note != nil {
			note(d)
		}
		if err := s.wait(d, done); err != nil {
			// Give the unused step back when nobody queued behind it.
			s.mu.Lock()
			if s.lastStep[id] == step {
				s.lastStep[id] = step - 1
			}
			s.mu.Unlock()
			return "", err
		}
	}
	return totpCode(secret, at)
}

// otpInteraction is what a login can do besides dialing. The zero value is an
// unattended login: it can reuse or generate codes but never ask for one.
type otpInteraction struct {
	prompt func(label string) (string, error)
	note   func(wait time.Duration)
	// typed returns the combined password the user entered at the server's
	// prompt during the dial, if any: that one was accepted, not ours.
	typed func() string
	done  <-chan struct{}
}

// freshAppendedOTP builds a new combined password from config's own password
// and a generated or typed code. It also returns the password without code.
func freshAppendedOTP(config ConnectionConfig, ui otpInteraction) (combined, base string, err error) {
	base = config.Password
	if base == "" {
		if ui.prompt == nil {
			return "", "", errors.New("this connection asks for its password: log in from a terminal tab first")
		}
		if base, err = ui.prompt("Password: "); err != nil {
			return "", "", err
		}
	}
	var code string
	if config.TOTPEnabled {
		code, err = appendedOTP.code(config.TOTPSecret, ui.note, ui.done)
	} else if ui.prompt == nil {
		err = errors.New("this connection asks for a one-time code: log in from a terminal tab first and set a reuse time")
	} else {
		code, err = ui.prompt("One-time code: ")
		code = strings.TrimSpace(code)
	}
	if err != nil {
		return "", "", err
	}
	return base + code, base, nil
}

// withAppendedOTP runs dial with the password the server expects. For other
// connections it is a plain call. A remembered combined password is tried
// first; if the server refuses it (its cache ended early) it is dropped and
// the login is repeated once with a new code. The config passed to dial is
// returned so callers can keep using it.
func withAppendedOTP[T any](config ConnectionConfig, ui otpInteraction, dial func(cfg ConnectionConfig, reused bool) (T, error)) (T, ConnectionConfig, error) {
	if !appendsOTP(config) || credentials.IsEncrypted(config.Password) {
		// A still-encrypted password means the vault is locked: the normal
		// password path already reports or prompts for that.
		client, err := dial(config, false)
		return client, config, err
	}
	resolved := config
	resolved.otpBasePassword = config.Password
	key := otpKey(config)
	if _, ok := appendedOTP.get(key); !ok && config.TOTPReuseMinutes > 0 {
		release, err := appendedOTP.acquire(key, ui.done)
		if err != nil {
			var none T
			return none, config, err
		}
		defer release()
	}
	if pw, ok := appendedOTP.get(key); ok {
		resolved.Password, resolved.otpSent = pw, new(atomic.Bool)
		client, err := dial(resolved, true)
		if err == nil || !isSSHAuthFailure(err) {
			return client, resolved, err
		}
		appendedOTP.forget(key, pw)
	}
	combined, base, err := freshAppendedOTP(config, ui)
	if err != nil {
		var none T
		return none, config, err
	}
	resolved.Password, resolved.otpBasePassword, resolved.otpSent = combined, base, new(atomic.Bool)
	usedAt := appendedOTP.now()
	client, err := dial(resolved, false)
	if err == nil {
		if ui.typed != nil {
			if pw := ui.typed(); pw != "" {
				resolved.Password, usedAt = pw, appendedOTP.now()
			}
		}
		appendedOTP.put(key, resolved.Password, usedAt, config.TOTPReuseMinutes)
	}
	return client, resolved, err
}

// connectWithAppendedOTP adapts withAppendedOTP to unattended Connect methods.
func connectWithAppendedOTP(config ConnectionConfig, connect func(ConnectionConfig) error) error {
	_, _, err := withAppendedOTP(config, otpInteraction{}, func(cfg ConnectionConfig, _ bool) (struct{}, error) {
		return struct{}{}, connect(cfg)
	})
	return err
}

func isSSHAuthFailure(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, authExhaustedMarker) || strings.Contains(msg, savedPasswordRefused) ||
		strings.Contains(msg, "Too many authentication failures")
}

// appendedOTPChallenge answers SSSD's two-factor form for a combined
// password: it goes in "First Factor", and "Second Factor" stays empty, which
// SSSD defines as "the first field holds both".
func appendedOTPChallenge(config ConnectionConfig, next ssh.KeyboardInteractiveChallenge) ssh.KeyboardInteractiveChallenge {
	if next == nil || !appendsOTP(config) || config.Password == "" || credentials.IsEncrypted(config.Password) {
		return next
	}
	markSent := func() {
		if config.otpSent != nil {
			config.otpSent.Store(true)
		}
	}
	// firstSent: our combined password just answered the previous question, so
	// a "Second Factor" question right after it is the empty half of the form.
	firstSent := false
	return func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		afterFirst := firstSent
		firstSent = false
		if afterFirst && len(questions) == 1 && secondFactorPrompt.MatchString(questions[0]) {
			return []string{""}, nil
		}
		if config.otpAlreadySent() {
			return next(name, instruction, questions, echos)
		}
		if len(questions) == 2 && firstFactorPrompt.MatchString(questions[0]) && secondFactorPrompt.MatchString(questions[1]) {
			markSent()
			return []string{config.Password, ""}, nil
		}
		answers, err := next(name, instruction, questions, echos)
		if err == nil && len(answers) == 1 && answers[0] == config.Password {
			markSent()
			firstSent = true
		}
		return answers, err
	}
}

// otpForPrompt supplies the combined password for sudo prompts in a shell.
// current returns the remembered one; fresh makes a new one (it may wait for
// the next code) and is nil when the code has to be typed by the user.
func otpForPrompt(config ConnectionConfig, done <-chan struct{}) (current func() string, fresh func() (string, error)) {
	key := otpKey(config)
	current = func() string {
		pw, _ := appendedOTP.get(key)
		return pw
	}
	base := config.otpBasePassword
	if base == "" || !config.TOTPEnabled {
		return current, nil
	}
	config.Password = base
	return current, func() (string, error) {
		pw, _, err := freshAppendedOTP(config, otpInteraction{done: done})
		if err != nil {
			return "", fmt.Errorf("one-time code: %w", err)
		}
		appendedOTP.put(key, pw, appendedOTP.now(), config.TOTPReuseMinutes)
		return pw, nil
	}
}
