import { describe, expect, it } from 'vitest'
import {
  normalizeTotpSecret,
  otpEnabledOf,
  otpTypeOf,
  setOtpEnabled,
  setOtpType,
  type OtpSettings,
  type OtpType,
} from './otpSettings'

describe('otpSettings', () => {
  it.each<OtpType>(['separate', 'append', 'append-ask'])('round-trips %s', (type) => {
    const s: OtpSettings = {}
    setOtpEnabled(s, true)
    expect(otpEnabledOf(s)).toBe(true)
    setOtpType(s, type)
    expect(otpEnabledOf(s)).toBe(true)
    expect(otpTypeOf(s)).toBe(type)
  })

  it('maps legacy totpEnabled values to the switch and separate type', () => {
    expect(otpEnabledOf({ totpEnabled: true, totpSecret: 'GEZDGNBVGY3TQOJQ' })).toBe(true)
    expect(otpTypeOf({ totpEnabled: true, totpMode: undefined })).toBe('separate')
    expect(otpEnabledOf({ totpEnabled: false })).toBe(false)
  })

  it('turn off clears mode and reuse time', () => {
    const s: OtpSettings = { totpEnabled: true, totpMode: 'append', totpReuseMinutes: 5 }
    setOtpEnabled(s, false)
    expect(otpEnabledOf(s)).toBe(false)
    expect(s.totpMode).toBe('')
    expect(s.totpReuseMinutes).toBe(0)
  })

  it('turn on from off starts with separate', () => {
    const s: OtpSettings = { totpEnabled: false, totpMode: '' }
    setOtpEnabled(s, true)
    expect(otpTypeOf(s)).toBe('separate')
  })

  it('normalizes secrets and rejects invalid ones', () => {
    expect(normalizeTotpSecret('gezd gnbv gy3t qojq==')).toBe('GEZDGNBVGY3TQOJQ')
    expect(normalizeTotpSecret('GEZDGNBV')).toBe('')
    expect(normalizeTotpSecret('GEZDGNBVGY3TQOJ1')).toBe('')
    expect(normalizeTotpSecret(undefined)).toBe('')
  })
})
