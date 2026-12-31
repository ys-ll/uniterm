export interface Identity {
  id: string
  name: string
  username: string
  authType: 'password' | 'key' | 'keyText'
  password?: string
  keyPath?: string
  keyContent?: string // inline private-key text (authType === 'keyText')
  // One-time password settings for every connection using this identity; same
  // meaning as the ConnectionConfig fields.
  totpEnabled?: boolean
  totpSecret?: string
  totpMode?: '' | 'append'
  totpReuseMinutes?: number
}

export interface IdentityStoreData {
  identities: Identity[]
}
