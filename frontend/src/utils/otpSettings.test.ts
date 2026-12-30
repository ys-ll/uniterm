import { describe, expect, it } from 'vitest'
import { applyOtpChoice, normalizeTotpSecret, otpChoiceOf, type OtpChoice, type OtpSettings } from './otpSettings'

describe('otpSettings', () => {
  it.each<OtpChoice>(['off', 'separate', 'append', 'append-ask'])('round-trips %s', (choice) => {
    const s: OtpSettings = {}
    applyOtpChoice(s, choice)
    expect(otpChoiceOf(s)).toBe(choice)
  })

  it('normalizes secrets and rejects invalid ones', () => {
    expect(normalizeTotpSecret('gezd gnbv gy3t qojq==')).toBe('GEZDGNBVGY3TQOJQ')
    expect(normalizeTotpSecret('GEZDGNBV')).toBe('')
    expect(normalizeTotpSecret('GEZDGNBVGY3TQOJ1')).toBe('')
    expect(normalizeTotpSecret(undefined)).toBe('')
  })
})
