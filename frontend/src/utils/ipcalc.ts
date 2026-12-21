export interface Ipv4CalcResult {
  ipLong: number
  prefix: number
  maskLong: number
  baseLong: number
  broadcastLong: number
  firstLong: number
  lastLong: number
  size: number
  usable: number
}

export interface Ipv6CalcResult {
  normalize: string
  abbreviate: string
  first: string
  last: string
  size: string
  ptr: string
}

export function ipv4ToLong(ip: string): number | null {
  const parts = ip.trim().split('.')
  if (parts.length !== 4) return null
  let value = 0
  for (const part of parts) {
    if (!/^\d{1,3}$/.test(part)) return null
    const n = Number(part)
    if (n < 0 || n > 255) return null
    value = (value << 8) | n
  }
  return value >>> 0
}

export function longToIpv4(v: number): string {
  return `${(v >>> 24) & 0xff}.${(v >>> 16) & 0xff}.${(v >>> 8) & 0xff}.${v & 0xff}`
}

export function longToDotted(v: number, base: number, prefix: string, width: number): string {
  const octets: string[] = []
  for (let i = 3; i >= 0; i--) {
    const octet = (v >>> (i * 8)) & 0xff
    octets.push(prefix + octet.toString(base).padStart(width, '0'))
  }
  return octets.join('.')
}

function countLeadingOnes(v: number): number {
  let count = 0
  for (let i = 31; i >= 0; i--) {
    if ((v >>> i) & 1) count++
    else break
  }
  return count
}

function parsePrefix(value: string): number | null {
  if (!/^(0|[1-9]\d?)$/.test(value)) return null
  const n = Number(value)
  return n >= 0 && n <= 32 ? n : null
}

function parseMaskOctet(oct: string): number | null {
  let n: number
  let match: RegExpExecArray | null
  if ((match = /^0b([01]{1,8})$/i.exec(oct))) {
    n = parseInt(match[1], 2)
  } else if ((match = /^0x([0-9a-f]{1,2})$/i.exec(oct))) {
    n = parseInt(match[1], 16)
  } else if (/^0[0-7]{1,3}$/.test(oct)) {
    n = parseInt(oct.slice(1), 8)
  } else if (/^(0|[1-9]\d{0,2})$/.test(oct)) {
    n = Number(oct)
  } else {
    return null
  }
  return n >= 0 && n <= 255 ? n : null
}

export function maskToPrefix(mask: string): number | null {
  const m = mask.trim()
  const prefix = parsePrefix(m)
  if (prefix !== null) return prefix
  if (!m.includes('.')) return null
  const octets = m.split('.')
  if (octets.length !== 4) return null
  let maskLong = 0
  for (const oct of octets) {
    const n = parseMaskOctet(oct)
    if (n === null) return null
    maskLong = (maskLong << 8) | n
  }
  maskLong >>>= 0
  const p = countLeadingOnes(maskLong)
  const expected = (p === 0 ? 0 : (0xffffffff << (32 - p))) >>> 0
  if (expected !== maskLong) return null
  return p
}

export function parseIpv4Input(input: string): { ipLong: number; cidrPrefix: number | null } | null {
  const value = input.trim()
  const slash = value.indexOf('/')
  if (slash === -1) {
    const ipLong = ipv4ToLong(value)
    return ipLong === null ? null : { ipLong, cidrPrefix: null }
  }
  if (value.indexOf('/', slash + 1) !== -1) return null
  const ipLong = ipv4ToLong(value.slice(0, slash))
  const cidrPrefix = parsePrefix(value.slice(slash + 1).trim())
  if (ipLong === null || cidrPrefix === null) return null
  return { ipLong, cidrPrefix }
}

export function calculateIpv4(ipLong: number, prefix: number): Ipv4CalcResult {
  const maskLong = (prefix === 0 ? 0 : (0xffffffff << (32 - prefix))) >>> 0
  const baseLong = (ipLong & maskLong) >>> 0
  const broadcastLong = (ipLong | (~maskLong >>> 0)) >>> 0
  const size = Math.pow(2, 32 - prefix)
  const usable = prefix === 32 ? 1 : prefix === 31 ? 2 : Math.max(size - 2, 0)
  const firstLong = prefix >= 31 ? baseLong : ((baseLong + 1) >>> 0)
  const lastLong = prefix >= 31 ? broadcastLong : ((broadcastLong - 1) >>> 0)
  return { ipLong, prefix, maskLong, baseLong, broadcastLong, firstLong, lastLong, size, usable }
}

function bytesToBigInt(bytes: number[]): bigint {
  let v = 0n
  for (const b of bytes) v = (v << 8n) | BigInt(b)
  return v
}

function bigToIp6(v: bigint): string {
  const groups: string[] = []
  for (let i = 7; i >= 0; i--) {
    groups.push(((v >> BigInt(i * 16)) & 0xffffn).toString(16))
  }
  return abbreviateIp6(groups.join(':'))
}

function expandEmbeddedIpv4(addr: string): string | null {
  if (!addr.includes('.')) return addr
  const lastColon = addr.lastIndexOf(':')
  if (lastColon === -1) return null
  const ipv4 = ipv4ToLong(addr.slice(lastColon + 1))
  if (ipv4 === null) return null
  const hi = ((ipv4 >>> 16) & 0xffff).toString(16)
  const lo = (ipv4 & 0xffff).toString(16)
  return `${addr.slice(0, lastColon + 1)}${hi}:${lo}`
}

// Expand an IPv6 address to full 8-hextet form with leading zeros.
// Returns null when the input is not a valid IPv6 address.
export function normalizeIp6(addr: string): string | null {
  const raw = addr.trim()
  if (!raw) return null
  const a = expandEmbeddedIpv4(raw)
  if (a === null) return null
  let head = a
  let tail: string[] = []
  let doubleColon = false
  if (a.includes('::')) {
    if (a.split('::').length > 2) return null
    doubleColon = true
    const [h, tl] = a.split('::')
    head = h
    if (tl && tl.length) tail = tl.toLowerCase().split(':')
  }
  const headParts = head ? head.toLowerCase().split(':') : []
  for (const p of headParts) if (p === '') return null
  for (const p of tail) if (p === '') return null
  const parts = [...headParts, ...tail]
  if (parts.length > 8) return null
  const groups: string[] = []
  for (const p of parts) {
    if (!/^[0-9a-f]{1,4}$/.test(p)) return null
    groups.push(p.padStart(4, '0'))
  }
  if (doubleColon) {
    const missing = 8 - groups.length
    if (missing < 1) return null
    const fill = Array(missing).fill('0000')
    return [...groups.slice(0, headParts.length), ...fill, ...groups.slice(headParts.length)].join(':')
  }
  if (groups.length !== 8) return null
  return groups.join(':')
}

// Compress an already-normalized full address to its shortest "::" form,
// following RFC 5952 (longest run, leftmost on ties).
export function abbreviateIp6(full: string): string {
  const groups = full.split(':')
  let bestStart = -1
  let bestLen = 0
  let curStart = -1
  let curLen = 0
  for (let i = 0; i < groups.length; i++) {
    if (groups[i] === '0000' || groups[i] === '0') {
      if (curStart === -1) { curStart = i; curLen = 1 }
      else curLen++
    } else {
      if (curLen > bestLen) {
        bestLen = curLen; bestStart = curStart
      }
      curStart = -1; curLen = 0
    }
  }
  if (curLen > bestLen) {
    bestLen = curLen; bestStart = curStart
  }
  const trimmed = groups.map(g => (parseInt(g, 16) === 0 ? '0' : g.replace(/^0+/, '')))
  if (bestLen < 2) return trimmed.join(':')
  const left = trimmed.slice(0, bestStart)
  const right = trimmed.slice(bestStart + bestLen)
  const leftStr = left.length ? left.join(':') : ''
  const rightStr = right.length ? right.join(':') : ''
  return `${leftStr}::${rightStr}`
}

// Reverse-DNS pointer record: nibbles reversed + ".ip6.arpa".
export function ptrIp6(full: string): string {
  const hex = full.replace(/:/g, '')
  const reversed = hex.split('').reverse().join('.')
  return `${reversed}.ip6.arpa`
}

export function calculateIpv6(addr: string, prefix: number): Ipv6CalcResult | null {
  const full = normalizeIp6(addr)
  if (!full) return null
  const group16 = full.split(':').map(h => parseInt(h, 16))
  const addrBits = group16.flatMap(g => [
    (g >> 8) & 0xff,
    g & 0xff,
  ])
  const addrBig = bytesToBigInt(addrBits)
  const hostBits = 128 - prefix
  const maskBig = (BigInt(1) << BigInt(hostBits)) - BigInt(1)
  const baseBig = addrBig & ~maskBig
  const endBig = baseBig | maskBig
  const sizeBig = maskBig + BigInt(1)
  return {
    normalize: full,
    abbreviate: abbreviateIp6(full),
    first: bigToIp6(baseBig),
    last: bigToIp6(endBig),
    size: sizeBig.toString(),
    ptr: ptrIp6(full),
  }
}
