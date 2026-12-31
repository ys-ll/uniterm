// One-time password settings as stored on connections and identities:
// totpEnabled = uniTerm generates the code from a secret, totpMode 'append' =
// password+code go out as one password (RHEL IdM).
export interface OtpSettings {
  totpEnabled?: boolean
  totpSecret?: string
  totpMode?: '' | 'append'
  totpReuseMinutes?: number
}

// The enable switch is on for any type, including "ask me" which keeps
// totpEnabled false (no secret is generated).
export type OtpType = 'separate' | 'append' | 'append-ask'

export function otpEnabledOf(s: OtpSettings): boolean {
  return !!s.totpEnabled || s.totpMode === 'append'
}

export function otpTypeOf(s: OtpSettings): OtpType {
  if (s.totpMode !== 'append') return 'separate'
  return s.totpEnabled ? 'append' : 'append-ask'
}

export function setOtpEnabled(s: OtpSettings, on: boolean) {
  if (!on) {
    s.totpEnabled = false
    s.totpMode = ''
    s.totpReuseMinutes = 0
    return
  }
  // Turning the switch on starts with the separate-prompt type; an already
  // enabled setting keeps its type.
  if (!otpEnabledOf(s)) {
    s.totpEnabled = true
    s.totpMode = ''
  }
}

export function setOtpType(s: OtpSettings, type: OtpType) {
  s.totpEnabled = type !== 'append-ask'
  s.totpMode = type === 'separate' ? '' : 'append'
  if (type === 'separate') s.totpReuseMinutes = 0
}

/** Uppercase Base32 without spaces/padding, or '' when it is not valid. */
export function normalizeTotpSecret(secret?: string): string {
  const s = secret?.replace(/\s/g, '').toUpperCase().replace(/=+$/, '') || ''
  return /^[A-Z2-7]{16,}$/.test(s) ? s : ''
}
