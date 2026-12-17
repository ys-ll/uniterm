package session

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClassifyPasswordPrompt(t *testing.T) {
	cases := []struct {
		line string
		ok   bool
		kind PasswordPromptKind
		user string
		host string
	}{
		{"[sudo] password for alice: ", true, PasswordPromptSudo, "alice", ""},
		{"[sudo] password for alice.b:", true, PasswordPromptSudo, "alice.b", ""},
		{"[sudo: authenticate] Password:", true, PasswordPromptSudo, "", ""},
		{"[sudo] Passwort für alice:", true, PasswordPromptSudo, "alice", ""},
		{"[sudo] alice 的密码：", true, PasswordPromptSudo, "", ""},
		{"doas (alice@web1) password:", true, PasswordPromptDoas, "alice", ""},
		{"Password:", true, PasswordPromptGeneric, "", ""},
		{"Password: ", true, PasswordPromptGeneric, "", ""},
		{"密码：", true, PasswordPromptGeneric, "", ""},
		{"Password for alice:", true, PasswordPromptGeneric, "alice", ""},
		{"alice's password:", true, PasswordPromptGeneric, "alice", ""},
		{"bob@db01's password:", true, PasswordPromptRemote, "bob", "db01"},

		// Other secrets, recognised by shape only (no program names):
		// offered with saved credentials, never the connection password.
		{"Enter passphrase for key '/home/alice/.ssh/id_ed25519':", true, PasswordPromptOther, "", ""},
		{"Enter MySQL password:", true, PasswordPromptOther, "", ""},
		{"Enter password:", true, PasswordPromptOther, "", ""},
		{"Password for user postgres:", true, PasswordPromptOther, "postgres", ""},
		{"Bind password for uid=ldapuser,cn=users,dc=example,dc=com:", true, PasswordPromptOther, "ldapuser", ""},
		{"Enter LDAP Password:", true, PasswordPromptOther, "", ""},
		{"Vault password:", true, PasswordPromptOther, "", ""},
		{"Enter Auth Password:", true, PasswordPromptOther, "", ""},
		{"Mot de passe :", true, PasswordPromptGeneric, "", ""},
		{"Kennwort:", true, PasswordPromptGeneric, "", ""},
		{"Hasło:", true, PasswordPromptGeneric, "", ""},
		{"[sudo] Enter database password:", true, PasswordPromptSudo, "", ""},

		// Never offered.
		{"New password:", false, "", "", ""},
		{"Retype new password:", false, "", "", ""},
		{"[sudo] Enter OTP code:", false, "", "", ""},
		{"Verification code:", false, "", "", ""},
		{"Password: hunter2", false, "", "", ""}, // cursor not after a colon
		{"user@host:~$", false, "", "", ""},      // shell prompt
		{"Username:", false, "", "", ""},
		{"Dec  3 17:50:01 web1 sshd[4242]: Failed password for root from 10.0.0.1 port 22:", false, "", "", ""},
		{"2024-01-01 12:00:00 sshd[123]: Failed password for root from 10.0.0.1 port 22 ssh2 attempt:", false, "", "", ""},
	}
	for _, c := range cases {
		p, ok := classifyPasswordPrompt(c.line)
		if ok != c.ok {
			t.Errorf("%q: ok=%v want %v", c.line, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if p.kind != c.kind || p.user != c.user || p.host != c.host {
			t.Errorf("%q: got %+v want kind=%s user=%s host=%s", c.line, p, c.kind, c.user, c.host)
		}
	}
}

func TestScreenLineTracker(t *testing.T) {
	var tr screenLineTracker
	tr.Feed("hello\r\n\x1b[1;32m[sudo]\x1b[0m password for alice: ")
	if got := tr.PromptLine(); got != "[sudo] password for alice: " {
		t.Fatalf("prompt line = %q", got)
	}
	// Cursor moved back into the line: not waiting at the end any more.
	tr.Feed("\b\b")
	if got := tr.PromptLine(); got != "" {
		t.Fatalf("prompt line with cursor mid-line = %q", got)
	}
	// CR + erase-line rewrite (progress bars, readline redraws).
	tr.Feed("\r\x1b[KPassword: ")
	if got := tr.PromptLine(); got != "Password: " {
		t.Fatalf("after rewrite = %q", got)
	}
	// Alternate screen (vim, less): never a prompt.
	tr.Feed("\x1b[?1049h")
	if got := tr.PromptLine(); got != "" {
		t.Fatalf("alt screen prompt line = %q", got)
	}
	tr.Feed("\x1b[?1049l")
	// OSC title sequences are invisible.
	tr.Feed("\r\n\x1b]0;title\x07Password:")
	if got := tr.PromptLine(); got != "Password:" {
		t.Fatalf("after OSC = %q", got)
	}
}

func TestScreenLineTrackerAltScreenDoesNotGrowLine(t *testing.T) {
	var tr screenLineTracker
	tr.Feed("\x1b[?1049h")
	for i := 0; i < 5000; i++ {
		tr.Feed("\x1b[10;1H\x1b[2Ksome redraw text that never emits a newline")
		tr.Feed("\x1b(B\x1b[0m")
	}
	if len(tr.line) != 0 || tr.col != 0 {
		t.Fatalf("alt screen tracked line: len=%d col=%d", len(tr.line), tr.col)
	}
	tr.Feed("\x1b[?1049l")
	tr.Feed("Password: ")
	if got := tr.PromptLine(); got != "Password: " {
		t.Fatalf("after leaving alt screen = %q", got)
	}
}

func TestScreenLineTrackerLineBounded(t *testing.T) {
	var tr screenLineTracker
	tr.Feed(strings.Repeat("x", screenLineMaxRunes*3))
	if len(tr.line) > screenLineMaxRunes {
		t.Fatalf("line grew past cap: %d", len(tr.line))
	}
	// Cursor jumps far past the cap must not pad the line to that column.
	tr.Feed("\x1b[1;999999HA")
	if len(tr.line) > screenLineMaxRunes || tr.col > screenLineMaxRunes {
		t.Fatalf("cursor positioning grew line: len=%d col=%d", len(tr.line), tr.col)
	}
	tr.Feed("\n")
	tr.Feed("Password: ")
	if got := tr.PromptLine(); got != "Password: " {
		t.Fatalf("after reset = %q", got)
	}
}

func TestScreenLineTrackerCursorPosition(t *testing.T) {
	var tr screenLineTracker
	tr.Feed("abc\x1b[1;2HZ")
	if got := string(tr.line); got != "aZc" {
		t.Fatalf("line after cursor positioning = %q", got)
	}
	if tr.col != 2 || tr.PromptLine() != "" {
		t.Fatalf("cursor mid-line: col=%d prompt=%q", tr.col, tr.PromptLine())
	}
	tr.Feed("\x1b[1;4H")
	if got := tr.PromptLine(); got != "aZc" {
		t.Fatalf("prompt after moving to end = %q", got)
	}
}

// watcherHarness drives a watcher with a manual settle timer.
type watcherHarness struct {
	mu      sync.Mutex
	w       *passwordPromptWatcher
	events  []PasswordPromptEvent
	written []string
	settle  func()
	now     time.Time
}

func newWatcherHarness(t *testing.T, password string) *watcherHarness {
	t.Helper()
	h := &watcherHarness{now: time.Unix(1000, 0)}
	h.w = newPasswordPromptWatcher(
		"alice",
		func() (string, PasswordPromptSource) { return password, PasswordSourceSaved },
		func(b []byte) error {
			h.mu.Lock()
			h.written = append(h.written, string(b))
			h.mu.Unlock()
			return nil
		},
		func(ev PasswordPromptEvent) {
			h.mu.Lock()
			h.events = append(h.events, ev)
			h.mu.Unlock()
		},
	)
	h.w.now = func() time.Time { return h.now }
	h.w.afterFunc = func(_ time.Duration, f func()) *time.Timer {
		h.settle = f
		return time.NewTimer(time.Hour) // never fires on its own
	}
	return h
}

func (h *watcherHarness) fireSettle() {
	if f := h.settle; f != nil {
		h.settle = nil
		f()
	}
}

func (h *watcherHarness) lastEvent(t *testing.T) PasswordPromptEvent {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.events) == 0 {
		t.Fatal("no events")
	}
	return h.events[len(h.events)-1]
}

func TestWatcherOffersAndFills(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	h.w.Feed("alice@web1:~$ sudo apt update\r\n")
	h.w.Feed("[sudo] password for alice: ")
	if len(h.events) != 0 {
		t.Fatalf("offer published before settle: %+v", h.events)
	}
	h.fireSettle()
	ev := h.lastEvent(t)
	if ev.Type != "offer" || ev.Kind != PasswordPromptSudo || !ev.UserMatches || ev.PromptUser != "alice" {
		t.Fatalf("offer = %+v", ev)
	}
	if err := h.w.Fill(ev.OfferID); err != nil {
		t.Fatalf("fill: %v", err)
	}
	if len(h.written) != 1 || h.written[0] != "s3cret\r" {
		t.Fatalf("written = %q", h.written)
	}
	// A second click on the same offer must not type it again.
	if err := h.w.Fill(ev.OfferID); !errors.As(err, &errPasswordOfferStale{}) {
		t.Fatalf("second fill err = %v", err)
	}
}

func TestWatcherWithdrawsWhenOutputMovesOn(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	h.w.Feed("Password: ")
	h.fireSettle()
	offer := h.lastEvent(t)
	// The user typed the password and pressed Enter themselves.
	h.w.Feed("\r\nalice@web1:~$ ")
	if ev := h.lastEvent(t); ev.Type != "clear" || ev.OfferID != offer.OfferID {
		t.Fatalf("expected clear, got %+v", ev)
	}
	// A late click must not type the password into the shell.
	if err := h.w.Fill(offer.OfferID); err == nil {
		t.Fatal("stale fill accepted")
	}
	if len(h.written) != 0 {
		t.Fatalf("password written on stale offer: %q", h.written)
	}
}

func TestWatcherIgnoresStreamingLine(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	// A log line that briefly ends in "Password:" before the rest arrives.
	h.w.Feed("Password:")
	h.w.Feed(" was reset for 12 users\r\n")
	h.fireSettle()
	if len(h.events) != 0 {
		t.Fatalf("streaming line produced events: %+v", h.events)
	}
}

func TestWatcherNoPasswordOffersSavedOnly(t *testing.T) {
	h := newWatcherHarness(t, "")
	h.w.Feed("[sudo] password for alice: ")
	h.fireSettle()
	ev := h.lastEvent(t)
	if ev.Type != "offer" || ev.HasPassword {
		t.Fatalf("offer = %+v, want an offer without the connection password", ev)
	}
	if err := h.w.Fill(ev.OfferID); err == nil {
		t.Fatal("Fill typed something without a connection password")
	}
	if err := h.w.FillWith(ev.OfferID, "picked"); err != nil {
		t.Fatalf("FillWith: %v", err)
	}
	if len(h.written) != 1 || h.written[0] != "picked\r" {
		t.Fatalf("written = %q", h.written)
	}
}

func TestWatcherOtherSecretNeverTypesConnectionPassword(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	h.w.Feed("$ mysql -u root -p\r\nEnter MySQL password: ")
	h.fireSettle()
	ev := h.lastEvent(t)
	if ev.Kind != PasswordPromptOther || ev.HasPassword {
		t.Fatalf("offer = %+v", ev)
	}
	if err := h.w.Fill(ev.OfferID); err == nil || len(h.written) != 0 {
		t.Fatalf("connection password typed at a database prompt: err=%v written=%q", err, h.written)
	}
	if err := h.w.FillWith(ev.OfferID, "dbpw"); err != nil || h.written[0] != "dbpw\r" {
		t.Fatalf("FillWith: err=%v written=%q", err, h.written)
	}
	// A wrong database password must not taint later sudo offers.
	h.w.Feed("\r\nERROR 1045 (28000): Access denied\r\nauthentication failed\r\n$ sudo ls\r\n[sudo] password for alice: ")
	h.fireSettle()
	if next := h.lastEvent(t); next.Type != "offer" || next.PreviouslyFailed || !next.HasPassword {
		t.Fatalf("later sudo offer = %+v", next)
	}
}

func TestWatcherRejectionMarksLaterOffers(t *testing.T) {
	h := newWatcherHarness(t, "wrong")
	h.w.Feed("[sudo] password for alice: ")
	h.fireSettle()
	first := h.lastEvent(t)
	if first.PreviouslyFailed {
		t.Fatal("first offer marked as failed")
	}
	if err := h.w.Fill(first.OfferID); err != nil {
		t.Fatal(err)
	}
	h.w.Feed("\r\nSorry, try again.\r\n[sudo] password for alice: ")
	var sawRejected bool
	for _, ev := range h.events {
		if ev.Type == "rejected" && ev.OfferID == first.OfferID {
			sawRejected = true
		}
	}
	if !sawRejected {
		t.Fatalf("no rejected event: %+v", h.events)
	}
	h.fireSettle()
	second := h.lastEvent(t)
	if second.Type != "offer" || !second.PreviouslyFailed {
		t.Fatalf("re-offer = %+v", second)
	}
}

func TestWatcherDetectsEcho(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	// A fake prompt printed by `cat`: the tty still echoes input.
	h.w.Feed("Password: ")
	h.fireSettle()
	offer := h.lastEvent(t)
	if err := h.w.Fill(offer.OfferID); err != nil {
		t.Fatal(err)
	}
	h.w.Feed("s3cret\r\n")
	if ev := h.lastEvent(t); ev.Type != "echoed" {
		t.Fatalf("expected echoed, got %+v", ev)
	}
}

func TestWatcherEchoIgnoresPromptText(t *testing.T) {
	// "Password: " contains "Pass"; a real (echo-off) answer is no echo.
	h := newWatcherHarness(t, "Pass")
	h.w.Feed("Password: ")
	h.fireSettle()
	offer := h.lastEvent(t)
	if err := h.w.Fill(offer.OfferID); err != nil {
		t.Fatal(err)
	}
	h.w.Feed("\r\nalice@web1:~$ ")
	for _, ev := range h.events {
		if ev.Type == "echoed" {
			t.Fatalf("prompt text mistaken for echo: %+v", h.events)
		}
	}
}

func TestWatcherRemoteLoginNotUserMatch(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	h.w.Feed("alice@db01's password: ")
	h.fireSettle()
	ev := h.lastEvent(t)
	if ev.Kind != PasswordPromptRemote || ev.UserMatches || ev.PromptHost != "db01" {
		t.Fatalf("remote offer = %+v", ev)
	}
}

func TestWatcherDismissDoesNotReoffer(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	h.w.Feed("Password: ")
	h.fireSettle()
	offer := h.lastEvent(t)
	h.w.Dismiss(offer.OfferID)
	n := len(h.events)
	// Invisible output (a colour reset) leaves the same prompt on screen;
	// it must not pop again.
	h.w.Feed("\x1b[0m")
	h.fireSettle()
	if len(h.events) != n {
		t.Fatalf("dismissed prompt re-offered: %+v", h.events[n:])
	}
	if err := h.w.Fill(offer.OfferID); err == nil {
		t.Fatal("fill accepted after dismiss")
	}
}

func TestWatcherVerdictWindowExpires(t *testing.T) {
	h := newWatcherHarness(t, "s3cret")
	h.w.Feed("[sudo] password for alice: ")
	h.fireSettle()
	offer := h.lastEvent(t)
	if err := h.w.Fill(offer.OfferID); err != nil {
		t.Fatal(err)
	}
	h.w.Feed("\r\n")
	h.now = h.now.Add(passwordPromptVerdictWindow + time.Second)
	// Much later, unrelated output mentioning a failure is not a verdict.
	h.w.Feed("pam: authentication failure for bob\r\n")
	for _, ev := range h.events {
		if ev.Type == "rejected" {
			t.Fatalf("late output treated as rejection: %+v", h.events)
		}
	}
}
