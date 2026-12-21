// Classifies connection failures as credential rejections from the error text,
// so the UI can immediately re-prompt for credentials instead of waiting for
// the user to retry manually. Covers SSH (x/crypto / OpenSSH wording) and HTTP
// Basic Auth protocols (WebDAV/FTP etc.), whose servers reject with
// 401 / "Unauthorized". Timeouts and user-initiated cancellations are not auth
// failures: the former is often just a network problem, so re-prompting would
// not help.

const AUTH_FAILURE_PATTERNS = [
  /unable to authenticate/i, // x/crypto exhausted its auth methods
  /permission denied/i, // server explicitly rejected credentials (OpenSSH style)
  /authentication failed/i, // generic auth failure wording
  /\b401\b/, // HTTP Basic Auth rejected (WebDAV etc., e.g. "Authorize /: 401")
  /unauthorized/i, // HTTP 401 response body / generic rejection wording
]

// Stricter check for listing/navigation errors on an already-connected
// session: only an HTTP 401 means the stored credentials are stale. Generic
// "permission denied" / "unauthorized" wording also comes from directory-level
// ACL failures (e.g. SFTP or FTP returning permission denied for one folder),
// which must not reopen the credential dialog.
const HTTP_AUTH_REJECTION_PATTERNS = [
  /\b401\b/,
]

export function isAuthFailureError(message: string | null | undefined): boolean {
  if (!message) return false
  return AUTH_FAILURE_PATTERNS.some((p) => p.test(message))
}

export function isHttpAuthRejection(message: string | null | undefined): boolean {
  if (!message) return false
  return HTTP_AUTH_REJECTION_PATTERNS.some((p) => p.test(message))
}
