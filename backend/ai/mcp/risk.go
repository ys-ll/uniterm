package mcp

import (
	"regexp"
	"strings"
)

// classifyCommand grades a shell command into one of three risk classes used
// by the approval policy. It is the SINGLE authoritative classifier for
// uniTerm: the MCP exec gate calls it directly, and the built-in AI assistant
// and batch execute reach it through the ClassifyCommandRisk binding
// (app_commandrisk.go → frontend/src/services/localRisk.ts). It is a 1:1
// superset port of the pattern sets that used to live in
// frontend/src/services/localRisk.ts; do not grow a second classifier
// elsewhere, and mirror new cases in server_test.go and that TS test file.
//
// It is a heuristic, not a sandbox: the policy dialog is the real boundary;
// classification only decides when to bother the user.
//
// Grade rules:
//   - dangerous: anti-bypass shapes (sh -c / bash -c / zsh -c / eval /
//     base64|sh / variable indirection / curl|sh), fork bombs, mkfs*/mkswap,
//     dd of=/dev/*, chmod 777|000 on absolute paths, redirection onto block
//     devices or /etc /boot /sys /proc/sys /dev (except /dev/null),
//     shutdown/reboot/halt/poweroff, kill -9/-KILL, killall, pkill
//   - write: rm/mv/chmod/chown/mkdir/touch/truncate/tee/kill (and the -9
//     variants above are dangerous), file redirection (except /dev/null),
//     package-manager mutations, git push/reset/clean/checkout/rebase/rm,
//     docker/podman/kubectl mutations, systemctl/service state changes,
//     iptables -F, userdel/usermod/groupdel/passwd/visudo, bare curl/wget/fetch
//   - read: everything else
func classifyCommand(cmd string) RiskClass {
	if cmd == "" {
		return RiskRead
	}
	return ClassifyCommand(cmd)
}

// ClassifyCommand is the exported entry point for the ClassifyCommandRisk
// binding (see app_commandrisk.go).
func ClassifyCommand(cmd string) RiskClass {
	if cmd == "" {
		return RiskRead
	}

	// Anti-bypass first: once hit, return dangerous directly. $() and
	// backticks are genuine command substitution, not variable noise, so the
	// bypass patterns run on the raw command.
	if bypassHit(cmd) {
		return RiskDangerous
	}
	if reForkBomb.MatchString(cmd) {
		return RiskDangerous
	}

	noQuotes := stripQuoted(cmd)

	// Command substitution alone escalates to at least write: the inner
	// command is not statically analyzable, but it is not automatically
	// destructive either.
	atLeastWrite := reCmdSubstitution.MatchString(cmd)

	// Dangerous patterns run on the noise-stripped command.
	if dangerPatternHit(stripShellNoise(noQuotes)) {
		return RiskDangerous
	}

	// Protected-path escalation runs on the quote-stripped command so
	// redirection targets stay visible: any redirect into /etc /boot /sys
	// /proc/sys /dev (except /dev/null), or a write-target command (cp/mv/
	// tee/install/rsync/dd/truncate) touching one of them, is system-level
	// damage regardless of the command form.
	for _, t := range redirectTargets(noQuotes) {
		if protectedRedirect(t) {
			return RiskDangerous
		}
	}
	if writeTargetHead(noQuotes) {
		for _, p := range protectedPaths {
			if strings.Contains(noQuotes, " "+p) {
				return RiskDangerous
			}
		}
	}

	if !atLeastWrite && writePatternHit(noQuotes) {
		atLeastWrite = true
	}
	if atLeastWrite {
		return RiskWrite
	}
	return RiskRead
}

// ---- compiled pattern sets (1:1 with frontend/src/services/localRisk.ts,
// plus the MCP gate's extras noted inline) ----

// atCommandPosition matches the given word only at command position: start of
// the command, or right after a separator (; & | ( ), optionally preceded by
// env-var assignments or sudo/doas prefixes. Prevents arguments such as
// `grep reboot /var/log/syslog` from triggering a pattern.
func atCommandPosition(word string) string {
	return `(?:^|[;&|(]\s*)(?:[a-zA-Z_]\w*=\S*\s+)*(?:sudo\s+|doas\s+)?` + word + `\b`
}

var (
	// ---- anti-bypass: run on the RAW command; hit = dangerous ----
	reBypassBase64Pipe = regexp.MustCompile(`\bbase64\b[^|;&]*\|\s*(sh|bash|zsh|fish|python|python3|perl|ruby)\b`)
	reBypassShellC     = regexp.MustCompile(`\b(sh|bash|zsh|fish)\s+-c\b`)
	reBypassEval       = regexp.MustCompile(`\beval\b`)
	// Variable indirection: VAR="cmd"; $VAR ... — the command is executed via
	// $VAR, so its expansion cannot be judged statically. Only matches the
	// precise "assignment + separator + $VAR at command position" shape;
	// ordinary references like `echo $HOME` are not affected.
	reBypassVarIndirection = regexp.MustCompile(`\b\w+\s*=\s*["'][^"']*["']\s*[;&|]+\s*\$\w+`)

	// ---- dangerous: run on the noise-stripped command ----
	reMkfs     = regexp.MustCompile(atCommandPosition(`mkfs`))
	reMkswap   = regexp.MustCompile(atCommandPosition(`mkswap`))
	reDDBlock  = regexp.MustCompile(atCommandPosition(`dd\b[^|;&]*\bof=/dev/`))
	reChmod777 = regexp.MustCompile(`(?:^|[;&|(]\s*)(?:[a-zA-Z_]\w*=\S*\s+)*(?:sudo\s+|doas\s+)?chmod\s+(?:-R\s+)?(?:777|000)\s+/`)
	// curl/wget piped into a shell (remote script execution), optionally
	// through sudo
	reDownloadPipe = regexp.MustCompile(`\b(curl|wget)\b[^|;&]*\|\s*(?:sudo\s+)?(sh|bash|zsh|fish|python|python3|perl|ruby)\b`)
	reForkBomb     = regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:`)
	// Direct redirection onto a block device: > /dev/sda
	reRedirBlock = regexp.MustCompile(`>\s*/dev/(?:sd|nvme|hd|vd|disk)`)
	reShutdown   = regexp.MustCompile(atCommandPosition(`(?:shutdown|reboot|halt|poweroff)`))
	reKill9      = regexp.MustCompile(atCommandPosition(`kill\s+(?:-9|-KILL)`))
	reKillall    = regexp.MustCompile(atCommandPosition(`killall`))
	rePkill      = regexp.MustCompile(atCommandPosition(`pkill`))

	// ---- write: run on the quote-stripped command ----
	reWriteWord = regexp.MustCompile(`\b(rm|mv|chmod|chown|mkdir|touch|truncate|tee|userdel|usermod|groupdel|passwd|visudo|kill)\b`)
	reWritePkg  = regexp.MustCompile(`\b(?:apt|apt-get|aptitude|yum|dnf|brew|pip|pip3|npm|npx)\s+(?:install|remove|uninstall|purge|upgrade|add)\b|\byarn\s+add\b`)
	reWriteDkr  = regexp.MustCompile(`\b(?:docker|podman)\s+(?:rm|rmi|prune|delete|stop|kill)\b`)
	reWriteK8s  = regexp.MustCompile(`\bkubectl\s+delete\b`)
	reWriteSvc  = regexp.MustCompile(`\b(?:systemctl|service)\s+(?:stop|disable|restart|mask|kill|start|enable)\b`)
	reWriteIpT  = regexp.MustCompile(`\biptables\s+(?:-F|--flush)\b`)
	reWriteGit  = regexp.MustCompile(`\bgit\s+(?:push|reset|clean|checkout|rebase|rm)\b`)

	reQuotedSingle = regexp.MustCompile(`'(?:[^'\\]|\\.)*'`)
	reQuotedDouble = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	reNoiseBraced  = regexp.MustCompile(`\$\{[a-zA-Z_]\w*\}`)
	// Command substitution $( cannot be statically expanded; protect the "$("
	// prefix before stripping bare $VAR references so it is not eaten.
	reNoiseBare = regexp.MustCompile(`\$[a-zA-Z_]\w*`)
	// Redirection targets that must stay visible to the block-device rule.
	reNoiseBlockRedir = regexp.MustCompile(`>>?\s*/dev/(?:sd|nvme|hd|vd|disk)[^\s;&|]*`)
	// Redirect targets: "2>/dev/null", "> /tmp/x", ">> file" …
	reRedirectTarget = regexp.MustCompile(`(?:&|\d+)?>>?\s*([^\s;&|]+)`)

	reCmdSubstitution = regexp.MustCompile(`\$\(|` + "`")
	reRmToken         = regexp.MustCompile(`\brm\b`)
	reFlagToken       = regexp.MustCompile(`(?:^|\s)-{1,2}[a-zA-Z][\w-]*`)
)

// protectedPaths escalate to Dangerous when redirected into, or when touched
// by a write-target command. /dev/null is the universal silencer and stays
// exempt (reDevNullTarget below).
var protectedPaths = []string{"/etc/", "/boot/", "/sys/", "/proc/sys/", "/dev/"}

// writeTargetHeads are commands whose target argument is a file being written;
// combined with a protected path they escalate to Dangerous.
var writeTargetHeads = map[string]bool{
	"cp": true, "mv": true, "tee": true, "install": true, "rsync": true,
	"dd": true, "truncate": true,
}

// downloaderHeads grade Write on their own (network fetch writes/exfiltrates).
var downloaderHeads = map[string]bool{"curl": true, "wget": true, "fetch": true}

func bypassHit(cmd string) bool {
	return reBypassBase64Pipe.MatchString(cmd) ||
		reBypassShellC.MatchString(cmd) ||
		reBypassEval.MatchString(cmd) ||
		reBypassVarIndirection.MatchString(cmd)
}

func dangerPatternHit(stripped string) bool {
	for _, re := range []*regexp.Regexp{
		reMkfs, reMkswap, reDDBlock, reChmod777, reDownloadPipe, reRedirBlock,
		reShutdown, reKill9, reKillall, rePkill,
	} {
		if re.MatchString(stripped) {
			return true
		}
	}
	return isForceRecursiveRm(stripped)
}

func writePatternHit(noQuotes string) bool {
	for _, re := range []*regexp.Regexp{
		reWriteWord, reWritePkg, reWriteDkr, reWriteK8s, reWriteSvc,
		reWriteIpT, reWriteGit,
	} {
		if re.MatchString(noQuotes) {
			return true
		}
	}
	if downloaderHeads[headWord(noQuotes)] {
		return true
	}
	// Output redirection to an actual file is a write; the universal
	// /dev/null silencer (with or without spaces around >) is not.
	for _, t := range redirectTargets(noQuotes) {
		if t != "/dev/null" {
			return true
		}
	}
	return false
}

// stripQuoted removes the contents of single/double-quoted strings so
// characters like `>` inside quotes (e.g. `grep 'a>b' file`) are not mistaken
// for shell syntax. The quotes themselves are kept as empty delimiters.
func stripQuoted(command string) string {
	s := reQuotedSingle.ReplaceAllString(command, "''")
	return reQuotedDouble.ReplaceAllString(s, `""`)
}

// stripShellNoise removes shell syntax noise to narrow false positives.
//
// Replaces variable references $VAR / ${VAR} with the placeholder _VAR_, and
// removes redirection targets onto block devices (kept visible otherwise so
// the write/dangerous rules can still see them).
func stripShellNoise(command string) string {
	s := reNoiseBraced.ReplaceAllString(command, "_VAR_")
	s = strings.ReplaceAll(s, "$(", "\x00SUB\x00")
	s = reNoiseBare.ReplaceAllString(s, "_VAR_")
	s = strings.ReplaceAll(s, "\x00SUB\x00", "$(")
	return reNoiseBlockRedir.ReplaceAllString(s, "")
}

// redirectTargets returns every redirection target in the command.
func redirectTargets(noQuotes string) []string {
	out := []string{}
	for _, m := range reRedirectTarget.FindAllStringSubmatch(noQuotes, -1) {
		out = append(out, strings.TrimPrefix(m[1], "&"))
	}
	return out
}

// protectedRedirect reports whether a redirection target writes into a
// protected path.
func protectedRedirect(target string) bool {
	if target == "/dev/null" {
		return false
	}
	for _, p := range protectedPaths {
		if strings.HasPrefix(target, p) {
			return true
		}
	}
	return false
}

// isForceRecursiveRm detects `rm` combined with both recursive and force flags
// in any arrangement within one command segment: `rm -rf /x`, `rm -r -f /x`,
// `rm -frv /x`, `rm /x -rf`, `rm --recursive --force /x`. Segmenting on ; & |
// keeps flags from leaking across compound commands. Only flag tokens
// (preceded by whitespace) count, so file names like `notes-run-final` are
// not misread as flags.
func isForceRecursiveRm(stripped string) bool {
	for _, segment := range reSegment.Split(stripped, -1) {
		if !reRmToken.MatchString(segment) {
			continue
		}
		hasRecursive, hasForce := false, false
		for _, f := range reFlagToken.FindAllString(segment, -1) {
			f = strings.TrimLeft(f, " \t")
			if f == "--recursive" || isShortFlagWith(f, 'r') {
				hasRecursive = true
			}
			if f == "--force" || isShortFlagWith(f, 'f') {
				hasForce = true
			}
		}
		if hasRecursive && hasForce {
			return true
		}
	}
	return false
}

var reSegment = regexp.MustCompile(`[;&|]`)

// isShortFlagWith reports whether the flag token is a short cluster containing
// the letter (-rfv, -fr, -r …). Long --flags are rejected.
func isShortFlagWith(flag string, letter byte) bool {
	if strings.HasPrefix(flag, "--") {
		return false
	}
	body := strings.TrimPrefix(flag, "-")
	return strings.IndexByte(body, letter) >= 0
}

// writeTargetHead reports whether any segment's head word is one whose target
// argument is a file being written, after stripping env assignments and
// sudo/nohup wrappers.
func writeTargetHead(noQuotes string) bool {
	for _, seg := range splitSegments(noQuotes) {
		if writeTargetHeads[headWord(seg)] {
			return true
		}
	}
	return false
}

// splitSegments cuts a command line on ; && || | and newlines. Splitting on
// the individual runes is enough for head-word analysis.
func splitSegments(cmd string) []string {
	return strings.FieldsFunc(cmd, func(r rune) bool {
		return r == ';' || r == '\n' || r == '|' || r == '&'
	})
}

// headWord returns the first significant word of the segment after stripping
// env assignments and sudo/doas/nohup/time/nice/env wrappers.
func headWord(seg string) string {
	words := strings.Fields(seg)
	if len(words) == 0 {
		return ""
	}
	head := strings.ToLower(words[0])
	for len(words) > 1 && (isWrapper(head) || strings.Contains(head, "=")) {
		words = words[1:]
		head = strings.ToLower(words[0])
	}
	return head
}

func isWrapper(head string) bool {
	switch head {
	case "sudo", "doas", "nohup", "time", "nice", "env":
		return true
	}
	return false
}

// classifyDownloadPipe detects "curl/wget … | sh" across the full command
// line and upgrades the whole line to dangerous. Kept as its own entry point:
// the exec gate surfaces it verbatim in the audit trail and tests.
func classifyDownloadPipe(cmd string) bool {
	return reDownloadPipe.MatchString(strings.ToLower(cmd))
}
