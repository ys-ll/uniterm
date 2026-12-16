const MAX_COMMAND_LENGTH = 200

// Client tools whose -p flag takes the password inline (mysql -pSECRET,
// mysql -p'SECRET'). An interactive "-p" with no attached value prompts and
// carries no secret, so it stays recordable.
const INLINE_PASSWORD_CLIENT =
  /\b(?:mysql\w*|mysqldump|mariadb\w*|mongo(?:sh)?|psql|pg_dump|sqlcmd|redis-cli|clickhouse-client)\b[^\n]*\s-p(?:'[^']+'|"[^"]+"|\S+)/i

export function shouldSkipHistoryCommand(command: string): boolean {
  const trimmed = command.trim()
  if (!trimmed) return true
  if (trimmed.includes('__AI_DONE_')) return true
  if (trimmed.length > MAX_COMMAND_LENGTH) return true
  if (trimmed.length <= 1) return true
  // Shell comments (e.g. "# apt update")
  if (trimmed.startsWith('#')) return true
  // Session control commands
  if (/^(exit|logout|clear)$/i.test(trimmed)) return true
  // System control / dangerous commands
  if (/^\s*(?:sudo\s+)?(reboot|shutdown|halt|poweroff)(\s+.*)?$/i.test(trimmed)) return true
  if (/^\s*init\s+(0|6)\b/i.test(trimmed)) return true
  // Commands with potential sensitive info (passwords, tokens, secrets, keys)
  if (/(?:password|passwd|token|api[_-]?key|secret|private[_-]?key|access[_-]?key)\s*[=:]\s*\S+/i.test(trimmed)) return true
  if (/(?:^|\s)(?:-p|--password)(?:\s+|=)\S+/i.test(trimmed)) return true
  if (INLINE_PASSWORD_CLIENT.test(trimmed)) return true
  if (/\bsshpass\b[^\n]*\s-p\s*\S+/i.test(trimmed)) return true
  if (/\bredis-cli\b[^\n]*\s-a\s*\S+/i.test(trimmed)) return true
  if (/\b(?:curl|wget)\b[^\n]*\s(?:-u|--user)(?:\s+|=)\S+:\S+/i.test(trimmed)) return true
  // Credentials embedded in a URL (postgres://user:pass@host/...)
  if (/\b[a-z][a-z0-9+.-]*:\/\/[^/\s:@]+:[^/\s@]+@/i.test(trimmed)) return true
  if (/Authorization:\s*Bearer\s+\S+/i.test(trimmed)) return true
  return false
}
