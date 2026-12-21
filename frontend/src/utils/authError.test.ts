import { describe, expect, it } from 'vitest'
import { isAuthFailureError, isHttpAuthRejection } from './authError'

describe('isAuthFailureError', () => {
  it('matches x/crypto auth exhaustion and server rejections', () => {
    expect(isAuthFailureError('ssh handshake: ssh: unable to authenticate, attempted methods [password], no supported methods remain')).toBe(true)
    expect(isAuthFailureError('Permission denied (publickey,password)')).toBe(true)
    expect(isAuthFailureError('Permission denied, please try again.')).toBe(true)
  })

  it('is case-insensitive', () => {
    expect(isAuthFailureError('UNABLE TO AUTHENTICATE')).toBe(true)
  })

  it('matches HTTP Basic Auth rejections (WebDAV / FTP-over-HTTP)', () => {
    expect(isAuthFailureError('webdav connect: Authorize /: 401')).toBe(true)
    expect(isAuthFailureError('ftp connect: 401 Unauthorized')).toBe(true)
    expect(isAuthFailureError('401')).toBe(true)
  })

  it('rejects non-auth failures', () => {
    expect(isAuthFailureError('tcp dial: dial tcp 10.0.0.1:22: connectex: No connection could be made because the target machine actively refused it.')).toBe(false)
    expect(isAuthFailureError('ssh handshake: ssh: handshake failed: EOF')).toBe(false)
    expect(isAuthFailureError('auth timeout')).toBe(false)
    expect(isAuthFailureError('auth cancelled')).toBe(false)
    expect(isAuthFailureError('tunnel start: ssh: handshake failed: ssh: unable to authenticate')).toBe(true)
    expect(isAuthFailureError('')).toBe(false)
    expect(isAuthFailureError(undefined)).toBe(false)
    // Port 4010 or a path containing "401" should not match (word boundary guard).
    expect(isAuthFailureError('serving on port 4010')).toBe(false)
  })
})

describe('isHttpAuthRejection', () => {
  it('matches HTTP 401 listing errors', () => {
    expect(isHttpAuthRejection('Authorize /dav/: 401')).toBe(true)
    expect(isHttpAuthRejection('list: 401 Unauthorized')).toBe(true)
  })

  it('does not treat directory permission errors as auth rejections', () => {
    expect(isHttpAuthRejection('sftp: permission denied')).toBe(false)
    expect(isHttpAuthRejection('550 Permission denied')).toBe(false)
    expect(isHttpAuthRejection('list /unauthorized: access denied')).toBe(false)
    expect(isHttpAuthRejection('serving on port 4010')).toBe(false)
    expect(isHttpAuthRejection(undefined)).toBe(false)
  })
})
