// One-time password settings as stored on connections and identities:
// totpEnabled = uniTerm generates the code from a secret, totpMode 'append' =
// password+code go out as one password (RHEL IdM).
export interface OtpSettings {
  totpEnabled?: boolean
  totpSecret?: string
  totpMode?: '' | 'append'
  totpReuseMinutes?: number
}

export type OtpChoice = 'off' | 'separate' | 'append' | 'append-ask'

export function otpChoiceOf(s: OtpSettings): OtpChoice {
  if (s.totpMode === 'append') return s.totpEnabled ? 'append' : 'append-ask'
  return s.totpEnabled ? 'separate' : 'off'
}

export function applyOtpChoice(s: OtpSettings, choice: OtpChoice) {
  s.totpEnabled = choice === 'separate' || choice === 'append'
  s.totpMode = choice.startsWith('append') ? 'append' : ''
}

/** Uppercase Base32 without spaces/padding, or '' when it is not valid. */
export function normalizeTotpSecret(secret?: string): string {
  const s = secret?.replace(/\s/g, '').toUpperCase().replace(/=+$/, '') || ''
  return /^[A-Z2-7]{16,}$/.test(s) ? s : ''
}
