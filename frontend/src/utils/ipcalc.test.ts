import { describe, it, expect } from 'vitest'
import {
  abbreviateIp6,
  calculateIpv4,
  calculateIpv6,
  ipv4ToLong,
  longToDotted,
  longToIpv4,
  maskToPrefix,
  normalizeIp6,
  parseIpv4Input,
  ptrIp6,
} from './ipcalc'

describe('ipv4 conversion', () => {
  it('parses valid addresses', () => {
    expect(ipv4ToLong('192.168.1.1')).toBe(3232235777)
    expect(ipv4ToLong('0.0.0.0')).toBe(0)
    expect(ipv4ToLong('255.255.255.255')).toBe(0xffffffff)
  })

  it('rejects invalid addresses', () => {
    expect(ipv4ToLong('192.168.1')).toBeNull()
    expect(ipv4ToLong('192.168.1.256')).toBeNull()
    expect(ipv4ToLong('192.168.1.1/24')).toBeNull()
    expect(ipv4ToLong('a.b.c.d')).toBeNull()
  })

  it('formats addresses', () => {
    expect(longToIpv4(3232235777)).toBe('192.168.1.1')
    expect(longToDotted(0xc0a80101, 16, '0x', 2)).toBe('0xc0.0xa8.0x01.0x01')
    expect(longToDotted(0xc0a80101, 2, '0b', 8)).toBe(
      '0b11000000.0b10101000.0b00000001.0b00000001',
    )
  })
})

describe('maskToPrefix', () => {
  it('accepts prefix lengths', () => {
    expect(maskToPrefix('0')).toBe(0)
    expect(maskToPrefix('24')).toBe(24)
    expect(maskToPrefix('32')).toBe(32)
    expect(maskToPrefix('33')).toBeNull()
    expect(maskToPrefix('')).toBeNull()
  })

  it('accepts dotted masks in decimal, hex, binary, and octal', () => {
    expect(maskToPrefix('255.255.255.0')).toBe(24)
    expect(maskToPrefix('255.255.0.0')).toBe(16)
    expect(maskToPrefix('0.0.0.0')).toBe(0)
    expect(maskToPrefix('255.255.255.255')).toBe(32)
    expect(maskToPrefix('0xff.0xff.0xff.0x00')).toBe(24)
    expect(maskToPrefix('0XFF.0XFF.0XFF.0X00')).toBe(24)
    expect(maskToPrefix('0b11111111.0b11111111.0b11111111.0b0')).toBe(24)
    expect(maskToPrefix('0377.0377.0377.0')).toBe(24)
  })

  it('rejects malformed masks', () => {
    expect(maskToPrefix('255.255..0')).toBeNull()
    expect(maskToPrefix('255.255.255')).toBeNull()
    expect(maskToPrefix('255.255.255.1')).toBeNull()
    expect(maskToPrefix('255.0.255.0')).toBeNull()
    expect(maskToPrefix('0b12.0.0.0')).toBeNull()
    expect(maskToPrefix('0x1g.0.0.0')).toBeNull()
    expect(maskToPrefix('08.0.0.0')).toBeNull()
    expect(maskToPrefix('0400.0.0.0')).toBeNull()
  })
})

describe('parseIpv4Input', () => {
  it('parses plain addresses and CIDR notation', () => {
    expect(parseIpv4Input('192.168.1.1')).toEqual({ ipLong: 3232235777, cidrPrefix: null })
    expect(parseIpv4Input('192.168.1.1/24')).toEqual({ ipLong: 3232235777, cidrPrefix: 24 })
    expect(parseIpv4Input('10.0.0.1 / 8')).toEqual({ ipLong: 167772161, cidrPrefix: 8 })
  })

  it('rejects invalid CIDR notation', () => {
    expect(parseIpv4Input('192.168.1.1/33')).toBeNull()
    expect(parseIpv4Input('192.168.1.1/')).toBeNull()
    expect(parseIpv4Input('192.168.1.1/24/8')).toBeNull()
    expect(parseIpv4Input('192.168.1.1/255.255.255.0')).toBeNull()
  })
})

describe('calculateIpv4', () => {
  it('calculates a /24 network', () => {
    const r = calculateIpv4(3232235777, 24)
    expect(longToIpv4(r.maskLong)).toBe('255.255.255.0')
    expect(longToIpv4(r.baseLong)).toBe('192.168.1.0')
    expect(longToIpv4(r.broadcastLong)).toBe('192.168.1.255')
    expect(longToIpv4(r.firstLong)).toBe('192.168.1.1')
    expect(longToIpv4(r.lastLong)).toBe('192.168.1.254')
    expect(r.size).toBe(256)
    expect(r.usable).toBe(254)
  })

  it('treats both addresses as usable for /31', () => {
    const r = calculateIpv4(3232235777, 31)
    expect(longToIpv4(r.baseLong)).toBe('192.168.1.0')
    expect(longToIpv4(r.broadcastLong)).toBe('192.168.1.1')
    expect(longToIpv4(r.firstLong)).toBe('192.168.1.0')
    expect(longToIpv4(r.lastLong)).toBe('192.168.1.1')
    expect(r.size).toBe(2)
    expect(r.usable).toBe(2)
  })

  it('reports a single usable address for /32', () => {
    const r = calculateIpv4(3232235777, 32)
    expect(longToIpv4(r.baseLong)).toBe('192.168.1.1')
    expect(longToIpv4(r.firstLong)).toBe('192.168.1.1')
    expect(longToIpv4(r.lastLong)).toBe('192.168.1.1')
    expect(r.size).toBe(1)
    expect(r.usable).toBe(1)
  })

  it('handles /0', () => {
    const r = calculateIpv4(3232235777, 0)
    expect(longToIpv4(r.maskLong)).toBe('0.0.0.0')
    expect(longToIpv4(r.baseLong)).toBe('0.0.0.0')
    expect(longToIpv4(r.broadcastLong)).toBe('255.255.255.255')
    expect(r.size).toBe(4294967296)
    expect(r.usable).toBe(4294967294)
  })
})

describe('ipv6 normalization and abbreviation', () => {
  it('expands shorthand addresses', () => {
    expect(normalizeIp6('2404:68::')).toBe('2404:0068:0000:0000:0000:0000:0000:0000')
    expect(normalizeIp6('::')).toBe('0000:0000:0000:0000:0000:0000:0000:0000')
    expect(normalizeIp6('::1')).toBe('0000:0000:0000:0000:0000:0000:0000:0001')
    expect(normalizeIp6('2001:DB8::1')).toBe('2001:0db8:0000:0000:0000:0000:0000:0001')
    expect(normalizeIp6('1:2:3:4:5:6:7:8')).toBe('0001:0002:0003:0004:0005:0006:0007:0008')
  })

  it('supports IPv4-embedded addresses', () => {
    expect(normalizeIp6('::ffff:192.168.1.1')).toBe(
      '0000:0000:0000:0000:0000:ffff:c0a8:0101',
    )
    expect(normalizeIp6('64:ff9b::192.0.2.1')).toBe(
      '0064:ff9b:0000:0000:0000:0000:c000:0201',
    )
  })

  it('rejects invalid addresses', () => {
    expect(normalizeIp6('')).toBeNull()
    expect(normalizeIp6('1::2::3')).toBeNull()
    expect(normalizeIp6('1:2:3:4:5:6:7:8:9')).toBeNull()
    expect(normalizeIp6('1:2:3:4:5:6:7')).toBeNull()
    expect(normalizeIp6(':::')).toBeNull()
    expect(normalizeIp6('12345::')).toBeNull()
    expect(normalizeIp6('::ffff:999.1.1.1')).toBeNull()
    expect(normalizeIp6('192.168.1.1')).toBeNull()
  })

  it('compresses the leftmost run on ties (RFC 5952)', () => {
    const full = normalizeIp6('2001:0:0:1:0:0:1:1')!
    expect(abbreviateIp6(full)).toBe('2001::1:0:0:1:1')
  })

  it('compresses the longest run', () => {
    const full = normalizeIp6('2001:0:1:0:0:0:0:1')!
    expect(abbreviateIp6(full)).toBe('2001:0:1::1')
  })

  it('does not compress a single zero group', () => {
    const full = normalizeIp6('2001:0:1:1:1:1:1:1')!
    expect(abbreviateIp6(full)).toBe('2001:0:1:1:1:1:1:1')
  })
})

describe('ipv6 calculation', () => {
  it('calculates network range and PTR', () => {
    const r = calculateIpv6('2001:db8::1', 64)!
    expect(r.normalize).toBe('2001:0db8:0000:0000:0000:0000:0000:0001')
    expect(r.abbreviate).toBe('2001:db8::1')
    expect(r.first).toBe('2001:db8::')
    expect(r.last).toBe('2001:db8::ffff:ffff:ffff:ffff')
    expect(r.size).toBe('18446744073709551616')
    expect(r.ptr).toBe(
      '1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa',
    )
  })

  it('returns null for invalid input', () => {
    expect(calculateIpv6('not-an-address', 64)).toBeNull()
  })

  it('builds the full PTR record', () => {
    const full = normalizeIp6('2001:db8::1')!
    expect(ptrIp6(full)).toBe(
      '1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa',
    )
  })
})
