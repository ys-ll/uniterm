package session

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Password prompt offers (sudo / su / doas …).
//
// When a shell session prints something that looks like a password prompt,
// the terminal OFFERS to type the connection's password — it never types it
// on its own. Terminal output is controlled by whatever runs on the remote
// side (a log being cat'ed, a hostile MOTD, a program reading stdin), so a
// prompt seen in the stream is a hint, not an authorization. The safety model:
//
//   - The password never leaves the backend. The frontend only sees the prompt
//     text and context flags, and answers with an offer ID.
//   - A fill is accepted only for the offer that is still current: once any
//     further output moves the cursor off the prompt line, the offer is
//     withdrawn and a late click cannot type the password into the shell.
//   - The offer carries trust signals the UI shows before the user decides:
//     whether the prompt names the logged-in user and whether the saved
//     password was already rejected in this session.
//   - After a fill, rejection ("Sorry, try again") marks the password as
//     rejected so it is never offered silently again, and an echo of the
//     password back in the output (a real password prompt turns echo off)
//     raises a warning that the prompt was probably fake.

// PasswordPromptKind classifies a detected prompt.
type PasswordPromptKind string

const (
	PasswordPromptSudo    PasswordPromptKind = "sudo"
	PasswordPromptDoas    PasswordPromptKind = "doas"
	PasswordPromptGeneric PasswordPromptKind = "generic"
	// PasswordPromptRemote is "bob@otherhost's password:" — an ssh/scp login
	// to a different machine started from inside this session.
	PasswordPromptRemote PasswordPromptKind = "remote"
	// PasswordPromptOther is a prompt for some other secret — a database,
	// key passphrase or vault ("Enter password:" after `mysql -p` is
	// generic; "Enter MySQL password:" is other). Only a saved credential the
	// user picks may answer it, never the connection's own password.
	PasswordPromptOther PasswordPromptKind = "other"
)

// PasswordPromptSource tells the UI which password a fill would type.
type PasswordPromptSource string

const (
	// PasswordSourceSaved is the password stored on the connection.
	PasswordSourceSaved PasswordPromptSource = "saved"
	// PasswordSourceLogin is the password the user typed to log in to this
	// session (kept in memory only, for the lifetime of the session).
	PasswordSourceLogin PasswordPromptSource = "login"
)

// PasswordPromptEvent is published to the frontend. Exactly one of the
// shapes applies, selected by Type:
//
//	"offer"   — a prompt is waiting; the remaining fields describe it.
//	"clear"   — the offer with OfferID is withdrawn (output moved on).
//	"rejected"— the password typed for OfferID was refused by the remote.
//	"echoed"  — the password typed for OfferID was echoed back (fake prompt).
type PasswordPromptEvent struct {
	Type             string               `json:"type"`
	OfferID          string               `json:"offerId"`
	Prompt           string               `json:"prompt,omitempty"`
	Kind             PasswordPromptKind   `json:"kind,omitempty"`
	PromptUser       string               `json:"promptUser,omitempty"`
	PromptHost       string               `json:"promptHost,omitempty"`
	LoginUser        string               `json:"loginUser,omitempty"`
	UserMatches      bool                 `json:"userMatches,omitempty"`
	Source           PasswordPromptSource `json:"source,omitempty"`
	PreviouslyFailed bool                 `json:"previouslyFailed,omitempty"`
	// HasPassword: the connection's own password is available to fill.
	HasPassword bool `json:"hasPassword,omitempty"`
}

// PasswordPromptSink receives prompt events for a session. Installed by the
// App layer (forwarded as the "terminal:password-prompt" event).
var PasswordPromptSink func(sessionID string, ev PasswordPromptEvent)

// ── Detection ────────────────────────────────────────────────────────────

const (
	// Longest prompt line considered. Real prompts are short; long lines are
	// log output that happens to end in "password:".
	passwordPromptMaxLen = 120
	// Visible-text tail kept for rejection / echo matching after a fill.
	passwordPromptTailLimit = 2048
	// How long after a fill the remote's verdict is watched for.
	passwordPromptVerdictWindow = 8 * time.Second
	// Debounce before an offer is published, so a "Password: x" line that
	// is still streaming in never flashes an offer.
	passwordPromptSettleDelay = 150 * time.Millisecond
)

var (
	// [sudo] password for alice:   [sudo: authenticate] Password:
	// Localized sudo keeps the "[sudo" tag: "[sudo] Passwort für alice:".
	sudoPromptRe = regexp.MustCompile(`^\[sudo[^\]]*\]\s*(.*)$`)
	// doas (alice@host) password:
	doasPromptRe = regexp.MustCompile(`(?i)^doas \(([^@)\s]+)@[^)]*\) password:$`)
	// Extracts the user from "password for alice:" / "Passwort für alice:".
	promptForUserRe = regexp.MustCompile(`(?i)\b(?:for|für|pour|para|per|voor)\s+([A-Za-z0-9._@-]+?)\s*:$`)
	// "alice's password:" (pkexec, some PAM modules)
	possessiveUserRe = regexp.MustCompile(`(?i)^([A-Za-z0-9._-]+)'s password:$`)
	// bob@otherhost's password:   (ssh / scp / sftp to another machine)
	remoteLoginRe = regexp.MustCompile(`(?i)^([A-Za-z0-9._-]+)@([A-Za-z0-9._:\[\]-]+)'s password:$`)
	// A secret word, multilingual. Any prompt containing one is a secret
	// prompt; its shape (below) decides whether it may be the login password.
	secretWordRe = regexp.MustCompile(`(?i)(\bpass(?:word|wort|phrase)\b|\bkennwort\b|mot de passe|phrase secrète|contraseña|senha|wachtwoord|lösenord|hasło|\bheslo\b|şifre|пароль|密码|密碼|口令|パスワード|비밀번호)`)
	// The bare login-password shape: "Password:", "Password for alice:",
	// "Passwort für alice:", "密码：". Anything else that asks for a secret
	// ("Enter password:", "Bind password for uid=…:", "Password for user
	// postgres:") belongs to some program, not to the login account.
	// "First Factor:" is SSSD's (RHEL IdM) password field when OTP is on.
	barePasswordRe = regexp.MustCompile(`(?i)^(?:first factor|pass(?:word|wort)|kennwort|mot de passe|contraseña|senha|wachtwoord|lösenord|hasło|heslo|şifre|пароль|密码|密碼|口令|パスワード|비밀번호)(?:\s+(?:for|für|pour|para|per|voor)\s+[A-Za-z0-9._@-]+)?\s*[:：]$`)
	// Prompts never offered at all: setting or confirming a password, and
	// one-time codes — no saved secret is the right answer there.
	neverOfferRe = regexp.MustCompile(`(?i)(\bnew\b|retype|re-enter|again|confirm|\bold\b|verify|\botp\b|one[- ]time|token|\bcode\b|\bpin\b|新密码|确认|再次|重复|验证码|動態|动态)`)
	// Log lines that happen to end in "password …:" (sshd, journald): a
	// leading timestamp or a "prog[pid]:" tag means output, not a prompt.
	logLineRe = regexp.MustCompile(`^(?:\d{4}-\d{2}-\d{2}|[A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2})|\w\[\d+\]:`)
	// The account a prompt names, to rank saved credentials: uid=/cn= of a
	// directory DN, or "password for user <name>:".
	dnUserRe      = regexp.MustCompile(`(?i)\b(?:uid|cn)=([^,\s:]+)`)
	forUserWordRe = regexp.MustCompile(`(?i)\bfor\s+user\s+([A-Za-z0-9._@-]+)\s*[:：]$`)
	// Lines the remote prints when the typed password was refused.
	passwordRejectedRe = regexp.MustCompile(`(?i)(sorry, try again|incorrect password|authentication fail|auth(?:entication)? failure|wrong password|密码错误|认证失败|鉴定故障|身份验证失败)`)
)

// classifyPasswordPrompt reports whether line (one visible terminal line,
// cursor at its end) is a password prompt, and what kind. It looks only at
// the prompt's shape, never at program names: sudo/doas/ssh have their own
// recognisable formats, a bare "Password:" is login-style (generic), and any
// other line asking for a secret is "other" — answered from saved
// credentials, never with the connection's password. Whether a generic
// prompt really wants the login password is decided by the frontend from the
// command that triggered it (sudo/su/doas…).
func classifyPasswordPrompt(line string) (p classifiedPrompt, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || utf8.RuneCountInString(line) > passwordPromptMaxLen {
		return p, false
	}
	if !strings.HasSuffix(line, ":") && !strings.HasSuffix(line, "：") {
		return p, false
	}
	if neverOfferRe.MatchString(line) || logLineRe.MatchString(line) {
		return p, false
	}
	if m := sudoPromptRe.FindStringSubmatch(line); m != nil {
		p.kind = PasswordPromptSudo
		if u := promptForUserRe.FindStringSubmatch(m[1]); u != nil {
			p.user = u[1]
		}
		return p, true
	}
	if m := doasPromptRe.FindStringSubmatch(line); m != nil {
		return classifiedPrompt{kind: PasswordPromptDoas, user: m[1]}, true
	}
	if m := remoteLoginRe.FindStringSubmatch(line); m != nil {
		return classifiedPrompt{kind: PasswordPromptRemote, user: m[1], host: m[2]}, true
	}
	if m := possessiveUserRe.FindStringSubmatch(line); m != nil {
		return classifiedPrompt{kind: PasswordPromptGeneric, user: m[1]}, true
	}
	if barePasswordRe.MatchString(line) {
		p.kind = PasswordPromptGeneric
		if u := promptForUserRe.FindStringSubmatch(line); u != nil {
			p.user = u[1]
		}
		return p, true
	}
	if !secretWordRe.MatchString(line) {
		return p, false
	}
	p.kind = PasswordPromptOther
	if u := dnUserRe.FindStringSubmatch(line); u != nil {
		p.user = u[1]
	} else if u := forUserWordRe.FindStringSubmatch(line); u != nil {
		p.user = u[1]
	} else if u := promptForUserRe.FindStringSubmatch(line); u != nil {
		p.user = u[1]
	}
	return p, true
}

type classifiedPrompt struct {
	kind PasswordPromptKind
	user string
	host string
}

// screenLineTracker follows the visible text of the line the cursor is on,
// well enough to tell whether a prompt is still the last thing printed. It
// strips escape sequences and applies CR / BS / LF the way a terminal would
// for a plain line.
// screenLineMaxRunes bounds the tracked line: anything longer can never be a
// password prompt (passwordPromptMaxLen is far smaller), and full-screen TUIs
// that redraw without newlines must not grow it without bound.
const screenLineMaxRunes = 4096

type screenLineTracker struct {
	line      []rune
	col       int
	esc       int // 0 none, 1 after ESC, 2 in CSI, 3 in OSC/DCS string, 4 ESC inside string
	altScreen bool
	csiParams strings.Builder
	tail      strings.Builder // visible text since the last Reset, newline separated
}

func (t *screenLineTracker) Feed(text string) {
	for _, r := range text {
		switch t.esc {
		case 1:
			switch r {
			case '[':
				t.esc = 2
				t.csiParams.Reset()
			case ']', 'P', '_', '^', 'X':
				t.esc = 3
			default:
				t.esc = 0
			}
			continue
		case 2:
			if r >= 0x40 && r <= 0x7e {
				t.applyCSI(r, t.csiParams.String())
				t.esc = 0
			} else {
				t.csiParams.WriteRune(r)
			}
			continue
		case 3:
			if r == 0x07 {
				t.esc = 0
			} else if r == 0x1b {
				t.esc = 4
			}
			continue
		case 4:
			if r == '\\' {
				t.esc = 0
			} else {
				t.esc = 3
			}
			continue
		}
		// Full-screen apps own the alternate screen; only parse escape
		// sequences there so leaving it is still detected, and never track
		// their redraw text.
		if t.altScreen {
			if r == 0x1b {
				t.esc = 1
			}
			continue
		}
		switch r {
		case 0x1b:
			t.esc = 1
		case '\n':
			t.writeTail(string(t.line))
			t.writeTail("\n")
			t.resetLine()
		case '\r':
			t.col = 0
		case '\b':
			if t.col > 0 {
				t.col--
			}
		case '\t':
			t.put(' ')
		default:
			if r >= 0x20 && r != 0x7f {
				t.put(r)
			}
		}
	}
}

// resetLine clears the tracked line, releasing oversized backing arrays
// instead of pinning them for the lifetime of the session.
func (t *screenLineTracker) resetLine() {
	if cap(t.line) > screenLineMaxRunes {
		t.line = nil
	} else {
		t.line = t.line[:0]
	}
	t.col = 0
}

func (t *screenLineTracker) put(r rune) {
	if t.col >= screenLineMaxRunes {
		return
	}
	if t.col < len(t.line) {
		t.line[t.col] = r
	} else {
		for len(t.line) < t.col {
			t.line = append(t.line, ' ')
		}
		t.line = append(t.line, r)
	}
	t.col++
}

func (t *screenLineTracker) applyCSI(final rune, params string) {
	switch final {
	case 'K': // erase in line
		switch params {
		case "", "0":
			if t.col < len(t.line) {
				t.line = t.line[:t.col]
			}
		case "2":
			t.resetLine()
		}
	case 'J': // erase display: treat full clears as a fresh line
		if params == "2" || params == "3" {
			t.resetLine()
		}
	case 'G': // cursor to column
		n, _ := strconv.Atoi(params)
		if n < 1 {
			n = 1
		}
		t.col = n - 1
		if t.col > screenLineMaxRunes {
			t.col = screenLineMaxRunes
		}
	case 'H', 'f': // cursor position: row;col (row is irrelevant for a single line)
		col := 1
		if i := strings.IndexByte(params, ';'); i >= 0 {
			col, _ = strconv.Atoi(params[i+1:])
		}
		if col < 1 {
			col = 1
		}
		t.col = col - 1
		if t.col > screenLineMaxRunes {
			t.col = screenLineMaxRunes
		}
	case 'D': // cursor back
		n, _ := strconv.Atoi(params)
		if n < 1 {
			n = 1
		}
		t.col -= n
		if t.col < 0 {
			t.col = 0
		}
	case 'h', 'l':
		if params == "?1049" || params == "?47" || params == "?1047" {
			next := final == 'h'
			if next != t.altScreen {
				t.altScreen = next
				t.line = nil
				t.col = 0
			}
		}
	}
}

func (t *screenLineTracker) writeTail(s string) {
	t.tail.WriteString(s)
	if t.tail.Len() > passwordPromptTailLimit*2 {
		keep := t.tail.String()
		keep = keep[len(keep)-passwordPromptTailLimit:]
		t.tail.Reset()
		t.tail.WriteString(keep)
	}
}

// PromptLine returns the current line when the cursor sits at its end (a
// prompt waits for input there); otherwise "".
func (t *screenLineTracker) PromptLine() string {
	if t.altScreen || t.col != len(t.line) {
		return ""
	}
	return string(t.line)
}

// TailSinceReset returns visible text printed since ResetTail, including the
// current partial line.
func (t *screenLineTracker) TailSinceReset() string {
	return t.tail.String() + string(t.line)
}

func (t *screenLineTracker) ResetTail() { t.tail.Reset() }

// ── Watcher (per session) ────────────────────────────────────────────────

type passwordPromptOffer struct {
	id   string
	line string
	kind PasswordPromptKind
}

type passwordPromptFill struct {
	offerID  string
	line     string
	password string
	at       time.Time
	// fromConnection: the connection's own password was typed (its
	// rejection marks later offers "previously failed").
	fromConnection bool
}

// passwordPromptWatcher owns detection state for one session. Feed is called
// from the read loop; Fill from the App layer; the settle timer from its own
// goroutine — all under mu.
type passwordPromptWatcher struct {
	mu       sync.Mutex
	tracker  screenLineTracker
	emit     func(PasswordPromptEvent)
	write    func([]byte) error
	password func() (string, PasswordPromptSource)
	// fresh is set for password+one-time-code logins that can make a new
	// code: a fill is possible even when password() has nothing left.
	fresh func() (string, error)
	// onRefused is set when the password changes with every code. It drops
	// the refused one; the next offer then carries a different password, so
	// it is not flagged as "already rejected".
	onRefused func(password string)
	loginUser string
	now       func() time.Time
	settle    time.Duration
	afterFunc func(time.Duration, func()) *time.Timer

	seq        uint64
	candidate  *passwordPromptOffer // matched, waiting to settle
	offer      *passwordPromptOffer // published, awaiting the user
	settleTmr  *time.Timer
	fill       *passwordPromptFill // waiting for the remote's verdict
	rejected   bool                // password refused earlier in this session
	lastPrompt string              // prompt line already offered (no re-offer on redraws)
}

func newPasswordPromptWatcher(
	loginUser string,
	password func() (string, PasswordPromptSource),
	write func([]byte) error,
	emit func(PasswordPromptEvent),
) *passwordPromptWatcher {
	return &passwordPromptWatcher{
		loginUser: loginUser,
		password:  password,
		write:     write,
		emit:      emit,
		now:       time.Now,
		settle:    passwordPromptSettleDelay,
		afterFunc: time.AfterFunc,
	}
}

// Feed processes decoded terminal output.
func (w *passwordPromptWatcher) Feed(text string) {
	if w == nil || text == "" {
		return
	}
	var events []PasswordPromptEvent
	w.mu.Lock()
	w.tracker.Feed(text)
	events = w.checkVerdictLocked(events)
	line := w.tracker.PromptLine()

	// Output moved on: withdraw any offer or pending candidate.
	if w.offer != nil && line != w.offer.line {
		events = append(events, PasswordPromptEvent{Type: "clear", OfferID: w.offer.id})
		w.offer = nil
	}
	if w.candidate != nil && line != w.candidate.line {
		w.cancelCandidateLocked()
	}
	if line != w.lastPrompt {
		w.lastPrompt = ""
	}

	if w.offer == nil && w.candidate == nil && w.fill == nil && line != "" && line != w.lastPrompt {
		if _, ok := classifyPasswordPrompt(line); ok {
			// Offered even without a connection password: the user may
			// answer it with a saved credential (HasPassword tells the UI).
			w.seq++
			w.candidate = &passwordPromptOffer{id: strconv.FormatUint(w.seq, 10), line: line}
			id := w.candidate.id
			w.settleTmr = w.afterFunc(w.settle, func() { w.publish(id) })
		}
	}
	w.mu.Unlock()
	w.emitAll(events)
}

func (w *passwordPromptWatcher) cancelCandidateLocked() {
	if w.settleTmr != nil {
		w.settleTmr.Stop()
		w.settleTmr = nil
	}
	w.candidate = nil
}

// publish turns a settled candidate into an offer.
func (w *passwordPromptWatcher) publish(id string) {
	w.mu.Lock()
	c := w.candidate
	if c == nil || c.id != id || w.tracker.PromptLine() != c.line {
		w.mu.Unlock()
		return
	}
	w.candidate = nil
	w.settleTmr = nil
	cp, ok := classifyPasswordPrompt(c.line)
	pw, source := w.password()
	if !ok {
		w.mu.Unlock()
		return
	}
	c.kind = cp.kind
	w.offer = c
	w.lastPrompt = c.line
	// A login to another host asks for THAT account's password, so a
	// matching user name there says nothing about this connection.
	userMatches := cp.kind != PasswordPromptRemote && cp.kind != PasswordPromptOther && cp.user != "" && w.loginUser != "" &&
		strings.EqualFold(cp.user, w.loginUser)
	ev := PasswordPromptEvent{
		Type:             "offer",
		OfferID:          c.id,
		Prompt:           strings.TrimSpace(c.line),
		Kind:             cp.kind,
		PromptUser:       cp.user,
		PromptHost:       cp.host,
		LoginUser:        w.loginUser,
		UserMatches:      userMatches,
		Source:           source,
		PreviouslyFailed: w.rejected,
		HasPassword:      (pw != "" || w.fresh != nil) && cp.kind != PasswordPromptOther,
	}
	w.mu.Unlock()
	w.emitAll([]PasswordPromptEvent{ev})
}

// Dismiss withdraws the current offer without typing anything (the user
// started typing or pressed Esc). The same prompt line is not offered again
// until the output moves on.
func (w *passwordPromptWatcher) Dismiss(offerID string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.offer != nil && w.offer.id == offerID {
		w.offer = nil
	}
	w.mu.Unlock()
}

// errPasswordOfferStale is returned when the user acts on an offer that is no
// longer current — typing then would land the password in the shell.
type errPasswordOfferStale struct{}

func (errPasswordOfferStale) Error() string {
	return "password prompt is no longer waiting for input"
}

// Fill types the password for offerID, only if that offer is still current
// and the prompt is still the last thing on screen.
func (w *passwordPromptWatcher) Fill(offerID string) error {
	if w == nil {
		return errPasswordOfferStale{}
	}
	pw := ""
	if w.fresh != nil {
		w.mu.Lock()
		stale := w.offer == nil || w.offer.id != offerID
		w.mu.Unlock()
		if stale {
			return errPasswordOfferStale{} // don't spend a code on it
		}
		if pw, _ = w.password(); pw == "" {
			// May wait for the next code, so not under the lock; fillWith
			// checks again that the prompt is still waiting.
			var err error
			if pw, err = w.fresh(); err != nil {
				return err
			}
		}
	}
	return w.fillWith(offerID, pw, true)
}

// refusedLocked records that the remote refused the connection's password.
func (w *passwordPromptWatcher) refusedLocked(f *passwordPromptFill) {
	if !f.fromConnection {
		return
	}
	if w.onRefused != nil {
		w.onRefused(f.password)
		return
	}
	w.rejected = true
}

// FillWith types secret (a saved credential the user picked) at the prompt
// identified by offerID — only while that prompt is still waiting for input.
func (w *passwordPromptWatcher) FillWith(offerID, secret string) error {
	if secret == "" {
		return errors.New("that saved credential has no password")
	}
	return w.fillWith(offerID, secret, false)
}

func (w *passwordPromptWatcher) fillWith(offerID, secret string, fromConnection bool) error {
	if w == nil {
		return errPasswordOfferStale{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.offer == nil || w.offer.id != offerID || w.tracker.PromptLine() != w.offer.line {
		return errPasswordOfferStale{}
	}
	pw := secret
	if fromConnection {
		if w.offer.kind == PasswordPromptOther {
			return errors.New("this prompt is not for the connection's password")
		}
		if pw == "" {
			pw, _ = w.password()
		}
	}
	if pw == "" {
		return errPasswordOfferStale{}
	}
	if err := w.write([]byte(pw + "\r")); err != nil {
		return err
	}
	w.tracker.ResetTail()
	w.fill = &passwordPromptFill{offerID: offerID, line: w.offer.line, password: pw, at: w.now(), fromConnection: fromConnection}
	w.offer = nil
	// This prompt is answered; if the remote asks again (wrong password) the
	// identical line is a new prompt and may be offered again (flagged).
	w.lastPrompt = ""
	return nil
}

// checkVerdictLocked inspects output that followed a fill: an echo of the
// password means echo was on (not a real password prompt); a rejection line
// means the password was wrong; the shell carrying on means it was taken.
func (w *passwordPromptWatcher) checkVerdictLocked(events []PasswordPromptEvent) []PasswordPromptEvent {
	f := w.fill
	if f == nil {
		return events
	}
	tail := w.tracker.TailSinceReset()
	// A real password prompt turns echo off, so the typed password never
	// shows on the prompt line. Only the answer line is checked, so a short
	// password that happens to appear in later command output is no echo.
	// The prompt text itself is excluded ("Password: " contains "Pass").
	answerLine := tail
	if i := strings.IndexByte(tail, '\n'); i >= 0 {
		answerLine = tail[:i]
	}
	answerLine = strings.TrimPrefix(answerLine, f.line)
	switch {
	case w.now().Sub(f.at) > passwordPromptVerdictWindow:
		w.fill = nil
	case f.password != "" && strings.Contains(answerLine, f.password):
		events = append(events, PasswordPromptEvent{Type: "echoed", OfferID: f.offerID})
		w.rejected = w.rejected || f.fromConnection // never offer it silently again
		w.fill = nil
	case passwordRejectedRe.MatchString(firstLines(tail, 4)):
		// Only the lines right after the answer: a refusal is printed
		// there, while the output of the command sudo then runs (a log
		// grep, say) may legitimately mention "authentication failure".
		events = append(events, PasswordPromptEvent{Type: "rejected", OfferID: f.offerID})
		w.refusedLocked(f)
		w.fill = nil
	case strings.Contains(tail, "\n"):
		// The prompt line was answered and output moved past it without a
		// refusal so far. Keep watching (sudo prints "Sorry" on the next
		// line, after a delay) until the window closes or a new prompt
		// appears. The same prompt again means the password was refused
		// silently; a different prompt (sudo ran a command that asks for
		// its own password) ends the watch so it can be offered.
		if line := w.tracker.PromptLine(); line != "" {
			if _, ok := classifyPasswordPrompt(line); ok {
				if line == f.line {
					events = append(events, PasswordPromptEvent{Type: "rejected", OfferID: f.offerID})
					w.refusedLocked(f)
				}
				w.fill = nil
			}
		}
	}
	if w.fill == nil {
		w.tracker.ResetTail()
	}
	return events
}

// firstLines returns at most n newline-separated lines from the start of s.
func firstLines(s string, n int) string {
	idx := 0
	for i := 0; i < n; i++ {
		j := strings.IndexByte(s[idx:], '\n')
		if j < 0 {
			return s
		}
		idx += j + 1
	}
	return s[:idx]
}

func (w *passwordPromptWatcher) emitAll(events []PasswordPromptEvent) {
	if w.emit == nil {
		return
	}
	for _, ev := range events {
		w.emit(ev)
	}
}

// Close stops timers and drops the remembered password state.
func (w *passwordPromptWatcher) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.cancelCandidateLocked()
	w.offer = nil
	w.fill = nil
	w.mu.Unlock()
}
