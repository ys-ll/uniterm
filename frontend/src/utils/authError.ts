// 认证类失败识别：后端会话连接失败时，用错误文本判断是否是“凭证被拒”，
// 决定是否立即弹出重新认证对话框（issue #949），而不是让用户按回车重连。
// 覆盖 SSH（x/crypto / OpenSSH 文案）与 HTTP Basic Auth 类协议（WebDAV/FTP
// 等）——后者的服务端拒绝表现为 401 / "Unauthorized"。
// 超时与用户主动取消不算认证失败——前者可能只是网络问题，重新弹框没有意义。

const AUTH_FAILURE_PATTERNS = [
  /unable to authenticate/i, // x/crypto 认证耗尽
  /permission denied/i, // 服务端明确拒绝（OpenSSH 风格）
  /authentication failed/i, // 通用认证失败文案
  /\b401\b/, // HTTP Basic Auth 被拒（WebDAV 等，如 "Authorize /: 401"）
  /unauthorized/i, // HTTP 401 响应体 / 通用拒绝文案
]

export function isAuthFailureError(message: string | null | undefined): boolean {
  if (!message) return false
  return AUTH_FAILURE_PATTERNS.some((p) => p.test(message))
}
