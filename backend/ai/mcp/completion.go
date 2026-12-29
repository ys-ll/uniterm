package mcp

import (
	"bytes"
	"encoding/base64"
	"strconv"
	"strings"
)

// CompletionCommand adds an in-band acknowledgement issued by the shell only
// after the submitted command returns. eval runs in the current shell, so cd,
// exports and shell variables survive. The input contains escaped control
// characters: terminal echo cannot impersonate the acknowledgement.
// For shells outside the known list, a degraded acknowledgement is built from
// two echo lines, each on its own input line: a newline is the one statement
// separator every shell accepts, so a command trailing in &, | or an open
// quote cannot swallow it (a "; printf" join would, and needs exit-code
// syntax too). The leading `echo ""` guarantees the marker starts on a fresh
// line even when the command's own output lacks a trailing newline, while
// passing an explicit argument so PowerShell's `echo` alias (`Write-Output`,
// whose `InputObject` parameter is mandatory) does not block waiting for
// interactive parameter input (#1852). Detection anchors on line start, and
// the typed occurrence always has "echo " before the command text, so terminal
// echo cannot impersonate it. Exit code is unknown in this mode.
//
// filterEncoding is non-empty only for shells whose piped native-program
// output is legacy-encoded (see session.LocalSession.ExecFilterEncoding): the
// job's output is then routed through a Perl filter that re-encodes lines
// which are not valid UTF-8 from that charset, while valid UTF-8 lines pass
// through untouched. The filter lives inside the shell pipeline because the
// garbling is unrecoverable after the MSYS console writer has run; the fifo
// keeps eval in the current shell so cd/exports still survive, and the wait
// before the marker guarantees the filter has flushed before completion is
// acknowledged. If mkfifo or perl is unavailable the wrapper degrades to the
// plain form.
func CompletionCommand(command, shell, filterEncoding, token, newline string) (string, *completionScanner, bool) {
	quoted := "'" + strings.ReplaceAll(command, "'", "'\"'\"'") + "'"
	// Use concealed screen text rather than OSC: ConPTY passes OSC through
	// ahead of pending screen updates, which would acknowledge completion
	// before the last output frame. Text shares the renderer's output order.
	format := `\n\033[8m__UT_` + token + `;%d__\033[0m\n`
	switch shell {
	case "bash", "zsh", "sh", "dash", "ksh":
		if filterEncoding == "" {
			return " eval " + quoted + "; printf '" + format + `' "$?"`,
				&completionScanner{prefix: []byte("__UT_" + token + ";")}, true
		}
		// The Perl filter validates each line against a strict UTF-8 byte
		// grammar (not Encode::decode/decode_utf8: their in-place UTF-8
		// optimization destroys the argument scalar, silently swallowing
		// lines) and re-encodes invalid ones from the legacy charset. A line
		// mixing both charsets is re-encoded as a whole — rare, since a line
		// is normally written by one program.
		filter := `BEGIN{$|=1} while (<>) { print m{\A(?:[\x00-\x7F]|[\xC2-\xDF][\x80-\xBF]|` +
			`[\xE0-\xEF][\x80-\xBF]{2}|[\xF0-\xF4][\x80-\xBF]{3})*\z} ? $_ : ` +
			`Encode::encode_utf8(Encode::decode("` + filterEncoding + `", $_)); }`
		return " __utc=" + quoted + "; __utd=; " +
				"if __utd=$(mktemp -d) && mkfifo \"$__utd/p\" 2>/dev/null && command -v perl >/dev/null 2>&1; then " +
				"perl -MEncode -e '" + filter + "' < \"$__utd/p\" & __utp=$!; " +
				"eval \"$__utc\" > \"$__utd/p\" 2>&1; __utr=$?; wait $__utp; rm -rf \"$__utd\"; " +
				"else [ -n \"$__utd\" ] && rm -rf \"$__utd\"; eval \"$__utc\"; __utr=$?; fi; " +
				"printf '" + format + "' \"$__utr\"; unset __utc __utd __utp __utr",
			&completionScanner{prefix: []byte("__UT_" + token + ";")}, true
	case "winrm-powershell":
		// Internal frame. WinRMSession splits the payload into short physical lines.
		payload := base64.StdEncoding.EncodeToString([]byte(command))
		return "__UE_JOB__:" + token + ":" + strconv.Itoa(len(payload)) + ":" + payload,
			&completionScanner{prefix: []byte("__UT_" + token + ";")}, true
	case "powershell", "pwsh":
		// $LASTEXITCODE is sticky across PowerShell cases. Reset it before
		// evaluation. Capture $? INSIDE the script block: Windows PowerShell
		// 5 resets it when an invocation/expression returns to its caller.
		name := "__ut_" + strings.ReplaceAll(token, "-", "_")
		// Keep terminal input on one line: PSReadLine does not treat a bulk
		// write containing literal LF inside a quoted string as a script paste.
		encoded := base64.StdEncoding.EncodeToString([]byte(command + "\n; $" + name + "=@($?, $global:LASTEXITCODE)"))
		psQuoted := "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + encoded + "'))"
		return ". { $global:LASTEXITCODE=0; try { . ([scriptblock]::Create(" + psQuoted + ")); if ($" + name + "[0]) { $" + name + "=0 } elseif ($" + name + "[1]) { $" + name + "=$" + name + "[1] } else { $" + name + "=1 } } catch { Write-Error $_ -ErrorAction Continue; $" + name + "=1 } } | Out-Default; [Console]::Write([Environment]::NewLine+([string][char]27)+'[8m__UT_" + token + ";'+$" + name + "+'__'+([string][char]27)+'[0m'+[Environment]::NewLine); Remove-Variable " + name,
			&completionScanner{prefix: []byte("__UT_" + token + ";")}, true
	default:
		// Never emit a bare `echo` with no arguments: in PowerShell `echo` is
		// an alias for `Write-Output`, which prompts interactively for
		// `InputObject[0]:` when invoked with no arguments and stalls the job
		// until timeout (#1852). `echo ""` prints a blank line in POSIX shells,
		// fish, csh/tcsh and PowerShell, and a non-blocking newline in cmd.exe.
		return command + newline + `echo ""` + newline + "echo __UT_" + token + "__",
			&completionScanner{prefix: []byte("\n__UT_" + token + "__"), plain: true}, true
	}
}

// completionScanner tolerates arbitrary read boundaries, including a split
// UTF-8 character next to the control sequence. Only this job's nonce matches.
// plain marks the echo fallback: the acknowledgement carries no exit code and
// the prefix already includes the trailing "__", so a prefix match completes
// immediately.
type completionScanner struct {
	prefix  []byte
	plain   bool
	pending []byte
}

func (s *completionScanner) feed(data []byte) (cleaned []byte, code int, complete bool) {
	if s.plain {
		return s.feedPlain(data)
	}
	buf := append(s.pending, data...)
	s.pending = nil
	for {
		i := bytes.Index(buf, s.prefix)
		if i < 0 {
			keep := 0
			for n := min(len(buf), len(s.prefix)-1); n > 0; n-- {
				if bytes.Equal(buf[len(buf)-n:], s.prefix[:n]) {
					keep = n
					break
				}
			}
			cleaned = append(cleaned, buf[:len(buf)-keep]...)
			s.pending = append([]byte(nil), buf[len(buf)-keep:]...)
			return
		}
		cleaned = append(cleaned, buf[:i]...)
		rest := buf[i+len(s.prefix):]
		end := bytes.Index(rest, []byte("__"))
		if end < 0 && len(rest) <= 16 {
			s.pending = append([]byte(nil), buf[i:]...)
			return
		}
		if end >= 0 {
			if status, err := strconv.Atoi(string(rest[:end])); err == nil {
				// Do not include the next prompt (or later shell output).
				return cleaned, status, true
			}
		}
		cleaned = append(cleaned, buf[i])
		buf = buf[i+1:]
	}
}

// plainLineMax bounds the bytes held back while a line could still turn out
// to be the echo fallback's marker line (control sequences only so far).
const plainLineMax = 4096

// feedPlain matches the echo fallback's marker at the start of a line. Between
// the newline and the marker a shell may emit carriage returns and control
// sequences: readline ends bracketed paste with "\x1b[?2004l\r" once Enter is
// pressed, and systemd's shell integration (Ubuntu 25.04+) adds an OSC 3008
// command-context sequence. Visible text there disqualifies the line, so the
// typed "echo __UT_…" still never matches. The prefix is "\n" + marker.
func (s *completionScanner) feedPlain(data []byte) (cleaned []byte, code int, complete bool) {
	marker := s.prefix[1:]
	buf := append(s.pending, data...)
	s.pending = nil
	from := 0
	for {
		i := bytes.IndexByte(buf[from:], '\n')
		if i < 0 {
			return append(cleaned, buf[from:]...), -1, false
		}
		nl := from + i
		j, more := skipControls(buf, nl+1)
		rest := buf[j:]
		switch {
		case !more && bytes.HasPrefix(rest, marker):
			// The marker line's own newline stays in the output.
			return append(cleaned, buf[from:nl+1]...), -1, true
		case (more || bytes.HasPrefix(marker, rest)) && len(buf)-nl <= plainLineMax:
			// Not decidable yet: hold the line back until more arrives.
			s.pending = append([]byte(nil), buf[nl:]...)
			return append(cleaned, buf[from:nl]...), -1, false
		}
		cleaned = append(cleaned, buf[from:nl+1]...)
		from = nl + 1
	}
}

// skipControls returns the index of the first byte at or after i that is not
// a carriage return or part of a complete escape sequence. more reports that
// buf ends inside an escape sequence. A malformed sequence stops the skip at
// its ESC so the caller can resync on the next newline: a broken or
// unterminated sequence must not swallow following lines.
func skipControls(buf []byte, i int) (int, bool) {
	for i < len(buf) {
		switch buf[i] {
		case '\r':
			i++
			continue
		case 0x1b:
		default:
			return i, false
		}
		if i+1 >= len(buf) {
			return i, true
		}
		switch kind := buf[i+1]; kind {
		case '[': // CSI: parameter/intermediate bytes, then a final byte
			k := i + 2
			for k < len(buf) && buf[k] >= 0x20 && buf[k] <= 0x3f {
				k++
			}
			if k >= len(buf) {
				return i, true
			}
			if buf[k] < 0x40 || buf[k] > 0x7e {
				return i, false
			}
			i = k + 1
		case ']', 'P', '_', '^': // OSC/DCS/APC/PM: up to BEL or ST
			k := i + 2
			for {
				if k >= len(buf) {
					return i, true
				}
				b := buf[k]
				if b == '\n' || b == '\r' {
					return i, false
				}
				if b == 0x07 && kind == ']' {
					i = k + 1
					break
				}
				if b == 0x1b {
					if k+1 >= len(buf) {
						return i, true
					}
					if buf[k+1] != '\\' {
						return i, false
					}
					i = k + 2
					break
				}
				k++
			}
		default: // ESC + intermediates (0x20-0x2f) + final byte (0x30-0x7e)
			k := i + 1
			for k < len(buf) && buf[k] >= 0x20 && buf[k] <= 0x2f {
				k++
			}
			if k >= len(buf) {
				return i, true
			}
			if buf[k] < 0x30 || buf[k] > 0x7e {
				return i, false
			}
			i = k + 1
		}
	}
	return i, false
}
