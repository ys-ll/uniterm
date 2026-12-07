// Password prompt offers (sudo / su / doas …), frontend half.
//
// The backend watches SSH output, recognises password prompts and publishes
// "terminal:password-prompt" events. It never sends the password here: the UI
// only decides whether to show the offer and how much to trust it, then calls
// SessionFillPasswordPrompt(sessionId, offerId) on the user's confirmation.
// The backend re-checks that the prompt is still waiting before typing.
//
// Anything on screen can be printed by the remote side, so a prompt is a
// claim, not a fact. assessPasswordOffer() combines what the backend saw with
// what only the frontend knows (the command the user just ran) into a trust
// level that decides how the offer is presented:
//
//   expected — a sudo/doas/su prompt right after the user ran that command,
//              naming the logged-in user where the prompt names one. Offered
//              with a keyboard shortcut.
//   caution  — a password prompt the user plausibly triggered, but something
//              does not line up (a different user, a generic "Password:").
//              Offered with a warning; the shortcut still works.
//   suspect  — nobody asked for it (no privilege command was just run), the
//              prompt is for another machine, or this password was already
//              rejected / echoed. Click-only, with a red warning.

export type PasswordPromptKind = 'sudo' | 'doas' | 'generic' | 'remote' | 'other'
export type PasswordPromptSource = 'saved' | 'login'

export interface PasswordPromptEvent {
  type: 'offer' | 'clear' | 'rejected' | 'echoed'
  offerId: string
  prompt?: string
  kind?: PasswordPromptKind
  promptUser?: string
  promptHost?: string
  loginUser?: string
  userMatches?: boolean
  source?: PasswordPromptSource
  previouslyFailed?: boolean
  // The connection's own password is available (and allowed) for this prompt.
  hasPassword?: boolean
}

export interface SubmittedCommand {
  line: string
  at: number // ms timestamp of the Enter press
}

export type PasswordOfferTrust = 'expected' | 'caution' | 'suspect'

export interface PasswordOfferAssessment {
  trust: PasswordOfferTrust
  // i18n keys explaining the verdict, most important first.
  reasons: string[]
  // The command that triggered the prompt, when one was recognised.
  trigger?: string
  // Whether the keyboard shortcut may fill (suspect offers are click-only).
  allowShortcut: boolean
  // Whether the connection's own (login/sudo) password may be offered. False
  // for prompts that want another secret: a database client, a passphrase.
  allowConnectionPassword: boolean
  // The prompt wants another secret: lead with the saved-credentials list.
  savedCredentialsFirst: boolean
  // User name the command asked to log in as (`mysql -u root -p` → root),
  // used to rank saved credentials.
  userHint?: string
  // The database / tool client that asked (`mongosh`), when recognised.
  client?: string
}

// How long after pressing Enter a prompt still counts as caused by that
// command. sudo answers instantly; a slow `apt` wrapper may take a while.
export const PROMPT_TRIGGER_WINDOW_MS = 60_000

// Commands that legitimately ask for the user's own password. Matched on the
// first word (after env assignments / time / nice / command prefixes).
const OWN_PASSWORD_COMMANDS = new Set(['sudo', 'doas', 'pkexec', 'run0', 'sudoedit'])
// Commands that ask for ANOTHER account's password (root for bare `su`).
const OTHER_PASSWORD_COMMANDS = new Set(['su', 'login', 'passwd', 'chsh', 'chfn'])
// Commands that log in to another machine.
const REMOTE_LOGIN_COMMANDS = new Set(['ssh', 'scp', 'sftp', 'rsync', 'telnet', 'ftp', 'mosh'])

/**
 * The user a command logs in as: `-u root`, `-uroot`, `--user=root`,
 * `--username root`, `-U postgres` (psql), `mongodb://root@host`.
 */
export function userHintFrom(line: string): string | undefined {
  const words = line.split(/\s+/).map(w => w.replace(/^['"]|['"]$/g, ''))
  for (let i = 0; i < words.length; i++) {
    const w = words[i]
    let m = w.match(/^--(?:user|username|login)=(.+)$/)
    if (m) return m[1]
    if (/^(-u|-U|--user|--username|--login)$/.test(w) && words[i + 1] && !words[i + 1].startsWith('-')) {
      return words[i + 1]
    }
    m = w.match(/^-[uU]([^\s=-][^\s]*)$/)
    if (m) return m[1]
  }
  const uri = line.match(/[a-z+]+:\/\/([^:@/\s'"]+)(?::[^@/\s'"]*)?@/i)
  return uri ? decodeURIComponent(uri[1]) : undefined
}

const PREFIX_WORDS = new Set(['time', 'nice', 'nohup', 'command', 'builtin', 'exec', 'env', 'stdbuf', 'ionice'])

/** First real command word of a shell line (skips env assignments, prefixes). */
export function commandWord(line: string): string {
  // Only the first pipeline / list element matters: "sudo x | tee" → sudo,
  // but "echo hi; sudo x" also prompts via sudo, so scan every segment.
  return commandWords(line)[0] ?? ''
}

/** First command word of every segment in a shell line (`a && sudo b | c`). */
export function commandWords(line: string): string[] {
  const out: string[] = []
  for (const segment of line.split(/&&|\|\||[;|&]/)) {
    const words = segment.trim().split(/\s+/).filter(Boolean)
    let i = 0
    while (i < words.length) {
      const w = words[i]
      if (/^[A-Za-z_][A-Za-z0-9_]*=/.test(w) || PREFIX_WORDS.has(w) || (w.startsWith('-') && i > 0)) {
        i++
        continue
      }
      break
    }
    if (i < words.length) out.push(words[i].replace(/^.*\//, '')) // /usr/bin/sudo → sudo
  }
  return out
}

/**
 * The command part of a terminal row: strips the shell prompt
 * ("[alice@web1 ~]$ sudo ls" → "sudo ls"). The prompt ends at the first
 * prompt character followed by a space; a row without one is returned as is.
 */
export function commandFromScreenLine(row: string): string {
  const m = row.match(/^.*?[$#>%❯➜»λ]\s+(.*)$/)
  return (m ? m[1] : row).trim()
}

function triggerKind(line: string): 'own' | 'other' | 'remote' | null {
  const words = commandWords(line)
  if (words.some(w => OWN_PASSWORD_COMMANDS.has(w))) return 'own'
  if (words.some(w => OTHER_PASSWORD_COMMANDS.has(w))) return 'other'
  if (words.some(w => REMOTE_LOGIN_COMMANDS.has(w))) return 'remote'
  return null
}

export function assessPasswordOffer(
  ev: PasswordPromptEvent,
  lastCommand: SubmittedCommand | null,
  now: number = Date.now(),
): PasswordOfferAssessment {
  const reasons: string[] = []
  // `as` keeps the full union: lower() mutates it from a closure, which
  // control-flow narrowing cannot see.
  let trust = 'expected' as PasswordOfferTrust
  const lower = (t: PasswordOfferTrust) => {
    const order: PasswordOfferTrust[] = ['expected', 'caution', 'suspect']
    if (order.indexOf(t) > order.indexOf(trust)) trust = t
  }

  const recent = lastCommand && now - lastCommand.at <= PROMPT_TRIGGER_WINDOW_MS ? lastCommand : null
  const userHint = recent ? userHintFrom(recent.line) : undefined
  const trig = recent ? triggerKind(recent.line) : null

  // The backend classifies prompts by shape only. A prompt for some other
  // secret ("Enter password:", "Bind password for uid=…:", a passphrase) —
  // or a bare "Password:" that no privilege command asked for — belongs to a
  // program, so it is answered from saved credentials, never the login
  // password. No program names are involved.
  const loginStyle = ev.kind === 'sudo' || ev.kind === 'doas' || ev.kind === 'remote' ||
    (ev.kind === 'generic' && (trig === 'own' || trig === 'other'))
  if (!loginStyle) {
    const reasons: string[] = []
    let trust: PasswordOfferTrust = 'expected'
    if (!recent) {
      trust = 'suspect'
      reasons.push('passwordPrompt.reasonUnrequested')
    }
    reasons.push('passwordPrompt.reasonSecretPrompt')
    return {
      trust,
      reasons,
      trigger: recent ? recent.line : undefined,
      allowShortcut: trust !== 'suspect',
      allowConnectionPassword: false,
      savedCredentialsFirst: true,
      // `-u root` on the command line, else the account the prompt names
      // ("Bind password for uid=ldapuser,…" → ldapuser).
      userHint: userHint ?? ev.promptUser,
    }
  }

  if (ev.previouslyFailed) {
    lower('suspect')
    reasons.push('passwordPrompt.reasonPreviouslyFailed')
  }

  if (ev.kind === 'remote') {
    lower('suspect')
    reasons.push('passwordPrompt.reasonRemoteHost')
  }

  if (!trig) {
    // Output nobody asked for: a log being printed, a hostile MOTD, a
    // program fishing for input. The classic fake-prompt case.
    lower('suspect')
    reasons.push('passwordPrompt.reasonUnrequested')
  } else if (trig === 'other' && ev.kind !== 'sudo' && ev.kind !== 'doas') {
    // `su` asks for root's password, not this account's.
    lower('caution')
    reasons.push('passwordPrompt.reasonOtherAccount')
  } else if (trig === 'remote' && ev.kind !== 'remote') {
    lower('caution')
    reasons.push('passwordPrompt.reasonRemoteCommand')
  }

  if (ev.promptUser && !ev.userMatches && ev.kind !== 'remote') {
    lower('caution')
    reasons.push('passwordPrompt.reasonUserMismatch')
  } else if (!ev.promptUser && ev.kind === 'generic' && trig === 'own') {
    // sudo with a custom passprompt: plausible, but unverifiable.
    lower('caution')
    reasons.push('passwordPrompt.reasonNoUser')
  }

  if (trust === 'expected') reasons.push('passwordPrompt.reasonExpected')

  return {
    trust,
    reasons,
    trigger: recent && trig ? recent.line : undefined,
    allowShortcut: trust !== 'suspect',
    allowConnectionPassword: ev.hasPassword !== false,
    savedCredentialsFirst: !ev.hasPassword,
    userHint,
  }
}

export interface SavedCredentialOption {
  id: string
  name: string
  username: string
  // Its user name matches the one the command asked for.
  matches: boolean
}

/**
 * Saved identities that can answer a password prompt (those with a password),
 * ranked: user-name matches first, then by name.
 */
export function rankSavedCredentials(
  identities: { id: string; name: string; username: string; password?: string }[],
  userHint?: string,
): SavedCredentialOption[] {
  const hint = userHint?.toLowerCase()
  return identities
    .filter(i => !!i.password)
    .map(i => ({ id: i.id, name: i.name, username: i.username, matches: !!hint && i.username.toLowerCase() === hint }))
    .sort((a, b) => Number(b.matches) - Number(a.matches) || a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }))
}
