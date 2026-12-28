// Maps raw RDP failure text (IronRDP engine / backend proxy) to a localized
// hint key shown under the error message in the RDP error overlay. Matching
// keys off the engine's stable NegotiationFailure Display strings and the
// X.224 initiation error, so the mapping survives message rewording upstream.
const HINT_MATCHERS: Array<[RegExp, string]> = [
  // Server replied NEG_FAILURE(5): CredSSP (NLA) is required (issue #1404).
  [/Enhanced RDP Security with CredSSP/i, 'rdp.hintNlaRequired'],
  // Server only speaks the legacy standard RDP security (RC4) — e.g. xrdp
  // with security_layer=rdp (issue #1374).
  [/STANDARD_RDP_SECURITY|Standard RDP Security/i, 'rdp.hintLegacySecurity'],
]

export function rdpErrorHintKey(reason: string): string | null {
  if (!reason) return null
  for (const [pattern, key] of HINT_MATCHERS) {
    if (pattern.test(reason)) return key
  }
  return null
}

// Redacts routing tokens / cookies (e.g. "Cookie: msts=..." or GNOME Remote
// Desktop handover IDs) from raw RDP engine error strings so sensitive tokens
// are never displayed in the UI or copied into issue reports (issue #2013).
export function sanitizeRdpError(reason: string): string {
  if (!reason) return reason
  return reason
    .replace(/Cookie:\s*[^\r\n"'|\s]+/gi, 'Cookie: [REDACTED]')
    .replace(/\/org\/gnome\/RemoteDesktop\/Client\/\S+/gi, '/org/gnome/RemoteDesktop/Client/[REDACTED]')
}
