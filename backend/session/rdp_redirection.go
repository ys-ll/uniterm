package session

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"unicode/utf16"
)

// MS-RDPBCGR §2.2.13 Server Redirection constants.
const (
	// pduTypeServerRedirPkt is PDUTYPE_SERVER_REDIR_PKT (10 = 0x000A) in
	// TS_ENHANCED_SECURITY_SERVER_REDIRECTION (§2.2.13.3.1), where PDUVersion
	// is 0 so the 16-bit ShareControlHeader.pduType equals 0x000A.
	pduTypeServerRedirPkt = 0x000A

	// secRedirectionPkt is SEC_REDIRECTION_PKT (0x0400) in
	// RDP_SERVER_REDIRECTION_PACKET.Flags (§2.2.13.1).
	secRedirectionPkt = 0x0400

	// RedirFlags bitmask values (§2.2.13.1).
	lbTargetNetAddress     = 0x00000001
	lbLoadBalanceInfo      = 0x00000002
	lbUsername             = 0x00000004
	lbDomain               = 0x00000008
	lbPassword             = 0x00000010
	lbDontStoreUsername    = 0x00000020
	lbSmartcardLogon       = 0x00000040
	lbNoRedirect           = 0x00000080
	lbTargetFQDN           = 0x00000100
	lbTargetNetBiosName    = 0x00000200
	lbTargetNetAddresses   = 0x00000800
	lbClientTsvURL         = 0x00001000
	lbServerTsvCapable     = 0x00002000
	lbPasswordIsPKEncrypt  = 0x00004000
	lbRedirectionGUID      = 0x00008000
	lbTargetCertificate    = 0x00010000
	lbRedirectionSupported = 0x00000001 // TS_UD_CS_CLUSTER.Flags

	// maxRDPRedirectHops caps chained server redirections to prevent loops.
	maxRDPRedirectHops = 5

	// maxRedirectFieldLen caps individual variable-length redirection fields
	// so a malformed packet cannot trigger huge allocations.
	maxRedirectFieldLen = 64 * 1024
)

var (
	errRDPRedirectNoRedirect = errors.New("RDP server sent non-redirecting redirection PDU (LB_NOREDIRECT)")
	errRDPRedirectHopLimit   = errors.New("RDP server redirection limit exceeded")
	errRDPRedirectCertVerify = errors.New("RDP redirected server certificate does not match TargetCertificate")
)

// RDPRedirectionInfo holds the parsed fields of an MS-RDPBCGR §2.2.13.1
// RDP_SERVER_REDIRECTION_PACKET. Sensitive fields (LoadBalanceInfo, Password)
// must never be logged in plaintext.
type RDPRedirectionInfo struct {
	SessionID          uint32
	RedirFlags         uint32
	NoRedirect         bool
	TargetNetAddress   string
	TargetFQDN         string
	TargetNetBiosName  string
	TargetNetAddresses []string
	LoadBalanceInfo    []byte // Routing token injected into the next X.224 CR
	Username           string
	HasUsername        bool
	Domain             string
	HasDomain          bool
	Password           string
	HasPassword        bool
	TargetCertificate  []byte // Expected leaf X.509 DER certificate (if LB_TARGET_CERTIFICATE)
}

// TargetHost returns the preferred redirection host (without stripping any
// explicit port the server may have included).
func (r *RDPRedirectionInfo) TargetHost() string {
	if s := strings.TrimSpace(r.TargetNetAddress); s != "" {
		return s
	}
	if s := strings.TrimSpace(r.TargetFQDN); s != "" {
		return s
	}
	for _, addr := range r.TargetNetAddresses {
		if s := strings.TrimSpace(addr); s != "" {
			return s
		}
	}
	if s := strings.TrimSpace(r.TargetNetBiosName); s != "" {
		return s
	}
	return ""
}

// RDPRedirectEvent is emitted to the frontend when the RDP proxy intercepts a
// server redirection and prepares the next hop. Routing tokens stay inside the
// proxy and are never sent to the frontend or logged.
type RDPRedirectEvent struct {
	SessionID   string `json:"sessionId"`
	Hop         int    `json:"hop"`
	Target      string `json:"target"`
	HasUsername bool   `json:"hasUsername,omitempty"`
	Username    string `json:"username,omitempty"`
	HasDomain   bool   `json:"hasDomain,omitempty"`
	Domain      string `json:"domain,omitempty"`
	HasPassword bool   `json:"hasPassword,omitempty"`
	Password    string `json:"password,omitempty"`
}

// parseServerRedirectionTPKT inspects a complete TPKT packet received from the
// RDP server. If the packet is an Enhanced Security (§2.2.13.3.1) or Standard
// Security (§2.2.13.1) Server Redirection PDU, it returns (info, true, nil).
// Non-redirection packets return (nil, false, nil) so they pass through
// untouched. Malformed redirection packets return (nil, true, err).
// standardSecurity reports whether the connection negotiated Standard RDP
// Security, the only mode whose user data starts with a security header.
func parseServerRedirectionTPKT(tpkt []byte, standardSecurity bool) (*RDPRedirectionInfo, bool, error) {
	// TPKT(4) + X.224 Data(3) + MCS SendDataIndication header(>=7)
	if len(tpkt) < 14 || tpkt[0] != 0x03 || tpkt[1] != 0x00 {
		return nil, false, nil
	}
	if tpkt[4] != 0x02 || tpkt[5] != 0xF0 || tpkt[6] != 0x80 {
		return nil, false, nil
	}
	// MCS SendDataIndication: choice 26 in top 6 bits (0x68).
	mcs := tpkt[7:]
	if len(mcs) < 7 || (mcs[0]>>2) != 26 {
		return nil, false, nil
	}
	// Skip choice(1) + initiator(2) + channelId(2) + dataPriority/seg(1) = 6 bytes.
	userDataLen, hdrLen := perLength(mcs[6:])
	if hdrLen == 0 || 6+hdrLen+userDataLen > len(mcs) {
		return nil, false, nil
	}
	userData := mcs[6+hdrLen : 6+hdrLen+userDataLen]

	// Case 1: Enhanced Security Server Redirection PDU (§2.2.13.3.1)
	// ShareControlHeader(6): totalLength(2) + pduType(2 == 0x000A) + pduSource(2)
	// followed by pad2Octets(2) and RDP_SERVER_REDIRECTION_PACKET (Flags == 0x0400).
	if len(userData) >= 12 {
		pduType := binary.LittleEndian.Uint16(userData[2:4])
		if pduType == pduTypeServerRedirPkt {
			// Verify the inner packet starts with SEC_REDIRECTION_PKT (0x0400)
			// after ShareControlHeader(6) + pad2Octets(2) = offset 8.
			if len(userData) < 20 {
				return nil, true, fmt.Errorf("truncated enhanced security server redirection PDU")
			}
			if binary.LittleEndian.Uint16(userData[8:10])&secRedirectionPkt == 0 {
				return nil, false, nil
			}
			info, err := parseRDPServerRedirectionPacket(userData[8:])
			return info, true, err
		}
	}

	// Case 2: Standard Security Server Redirection PDU (§2.2.13.1)
	// Basic Security Header / RDP_SERVER_REDIRECTION_PACKET starts directly
	// with Flags == SEC_REDIRECTION_PKT (0x0400). Under TLS/NLA these bytes are
	// a length instead, and every PDU of 1024-2047 bytes would match. Without
	// encryption Standard Security omits the header as well, so skip user data
	// whose first field is simply its own length.
	if standardSecurity && len(userData) >= 12 {
		flags := binary.LittleEndian.Uint16(userData[0:2])
		if flags&secRedirectionPkt != 0 && int(flags) != len(userData) {
			// Distinguish from encrypted standard-security packets (0x0008):
			// if SEC_ENCRYPT is set, the proxy cannot decrypt RC4 payloads.
			if flags&0x0008 != 0 {
				return nil, true, fmt.Errorf("encrypted standard-security server redirection PDU is not supported")
			}
			info, err := parseRDPServerRedirectionPacket(userData)
			return info, true, err
		}
	}

	return nil, false, nil
}

// parseRDPServerRedirectionPacket decodes an MS-RDPBCGR §2.2.13.1
// RDP_SERVER_REDIRECTION_PACKET starting at its 2-byte Flags field.
func parseRDPServerRedirectionPacket(buf []byte) (*RDPRedirectionInfo, error) {
	if len(buf) < 12 {
		return nil, fmt.Errorf("truncated RDP_SERVER_REDIRECTION_PACKET header")
	}
	flags := binary.LittleEndian.Uint16(buf[0:2])
	if flags&secRedirectionPkt == 0 {
		return nil, fmt.Errorf("unexpected redirection flags 0x%04x", flags)
	}
	pktLen := int(binary.LittleEndian.Uint16(buf[2:4]))
	if pktLen < 12 || pktLen > len(buf) {
		// Some servers omit trailing bytes or count slightly differently;
		// clamp to len(buf) only if pktLen == 0, otherwise reject truncation.
		if pktLen == 0 {
			pktLen = len(buf)
		} else {
			return nil, fmt.Errorf("invalid RDP_SERVER_REDIRECTION_PACKET length %d (have %d)", pktLen, len(buf))
		}
	}

	sessionID := binary.LittleEndian.Uint32(buf[4:8])
	redirFlags := binary.LittleEndian.Uint32(buf[8:12])
	info := &RDPRedirectionInfo{
		SessionID:  sessionID,
		RedirFlags: redirFlags,
		NoRedirect: redirFlags&lbNoRedirect != 0,
	}

	off := 12
	body := buf[:pktLen]

	readBlob := func(fieldName string) ([]byte, error) {
		if off+4 > len(body) {
			return nil, fmt.Errorf("truncated %s length", fieldName)
		}
		n := int(binary.LittleEndian.Uint32(body[off : off+4]))
		off += 4
		if n < 0 || n > maxRedirectFieldLen || off+n > len(body) {
			return nil, fmt.Errorf("invalid %s length %d", fieldName, n)
		}
		out := make([]byte, n)
		copy(out, body[off:off+n])
		off += n
		return out, nil
	}

	if redirFlags&lbTargetNetAddress != 0 {
		raw, err := readBlob("TargetNetAddress")
		if err != nil {
			return nil, err
		}
		info.TargetNetAddress = decodeUTF16LEZ(raw)
	}
	if redirFlags&lbLoadBalanceInfo != 0 {
		raw, err := readBlob("LoadBalanceInfo")
		if err != nil {
			return nil, err
		}
		info.LoadBalanceInfo = raw
	}
	if redirFlags&lbUsername != 0 {
		raw, err := readBlob("UserName")
		if err != nil {
			return nil, err
		}
		info.Username = decodeUTF16LEZ(raw)
		info.HasUsername = true
	}
	if redirFlags&lbDomain != 0 {
		raw, err := readBlob("Domain")
		if err != nil {
			return nil, err
		}
		info.Domain = decodeUTF16LEZ(raw)
		info.HasDomain = true
	}
	if redirFlags&lbPassword != 0 {
		raw, err := readBlob("Password")
		if err != nil {
			return nil, err
		}
		// Only decode plaintext UTF-16LE password when it is not a smartcard
		// PIN or PK-encrypted blob.
		if redirFlags&lbPasswordIsPKEncrypt == 0 && redirFlags&lbSmartcardLogon == 0 {
			info.Password = decodeUTF16LEZ(raw)
			info.HasPassword = true
		}
	}
	if redirFlags&lbTargetFQDN != 0 {
		raw, err := readBlob("TargetFQDN")
		if err != nil {
			return nil, err
		}
		info.TargetFQDN = decodeUTF16LEZ(raw)
	}
	if redirFlags&lbTargetNetBiosName != 0 {
		raw, err := readBlob("TargetNetBiosName")
		if err != nil {
			return nil, err
		}
		info.TargetNetBiosName = decodeUTF16LEZ(raw)
	}
	if redirFlags&lbTargetNetAddresses != 0 {
		raw, err := readBlob("TargetNetAddresses")
		if err != nil {
			return nil, err
		}
		addrs, err := parseTargetNetAddresses(raw)
		if err != nil {
			return nil, err
		}
		info.TargetNetAddresses = addrs
	}
	if redirFlags&lbClientTsvURL != 0 {
		if _, err := readBlob("TsvUrl"); err != nil {
			return nil, err
		}
	}
	if redirFlags&lbRedirectionGUID != 0 {
		if _, err := readBlob("RedirectionGuid"); err != nil {
			return nil, err
		}
	}
	if redirFlags&lbTargetCertificate != 0 {
		raw, err := readBlob("TargetCertificate")
		if err != nil {
			return nil, err
		}
		certDER, err := extractTargetCertDER(raw)
		if err != nil {
			return nil, err
		}
		info.TargetCertificate = certDER
	}

	return info, nil
}

func parseTargetNetAddresses(raw []byte) ([]string, error) {
	if len(raw) < 4 {
		return nil, fmt.Errorf("truncated TargetNetAddresses count")
	}
	count := int(binary.LittleEndian.Uint32(raw[0:4]))
	if count < 0 || count > 64 {
		return nil, fmt.Errorf("invalid TargetNetAddresses count %d", count)
	}
	off := 4
	addrs := make([]string, 0, count)
	for i := 0; i < count; i++ {
		if off+4 > len(raw) {
			return nil, fmt.Errorf("truncated TargetNetAddresses[%d] length", i)
		}
		n := int(binary.LittleEndian.Uint32(raw[off : off+4]))
		off += 4
		if n < 0 || off+n > len(raw) {
			return nil, fmt.Errorf("invalid TargetNetAddresses[%d] length %d", i, n)
		}
		if s := decodeUTF16LEZ(raw[off : off+n]); s != "" {
			addrs = append(addrs, s)
		}
		off += n
	}
	return addrs, nil
}

// extractTargetCertDER extracts the leaf X.509 DER certificate from
// TargetCertificate. Servers send either a raw X.509 DER SEQUENCE (0x30 ...)
// or an MS-RDPBCGR SERVER_CERTIFICATE X.509 chain structure (dwVersion=2,
// NumCertBlobs, [cbCert, abCert]...).
func extractTargetCertDER(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty TargetCertificate")
	}
	// Raw X.509 DER SEQUENCE.
	if raw[0] == 0x30 {
		if _, n, err := derTLV(raw, 0); err == nil && n <= len(raw) {
			out := make([]byte, n)
			copy(out, raw[:n])
			return out, nil
		}
	}
	// MS-RDPBCGR SERVER_CERTIFICATE: dwVersion(4) with CERT_CHAIN_VERSION_2 (2).
	if len(raw) >= 12 {
		dwVersion := binary.LittleEndian.Uint32(raw[0:4])
		if dwVersion&0x7fffffff == 2 {
			numBlobs := int(binary.LittleEndian.Uint32(raw[4:8]))
			if numBlobs < 1 || numBlobs > 16 {
				return nil, fmt.Errorf("invalid TargetCertificate chain count %d", numBlobs)
			}
			off := 8
			var lastCert []byte
			for i := 0; i < numBlobs; i++ {
				if off+4 > len(raw) {
					return nil, fmt.Errorf("truncated TargetCertificate blob %d", i)
				}
				cb := int(binary.LittleEndian.Uint32(raw[off : off+4]))
				off += 4
				if cb <= 0 || off+cb > len(raw) {
					return nil, fmt.Errorf("invalid TargetCertificate blob %d length %d", i, cb)
				}
				lastCert = raw[off : off+cb]
				off += cb
			}
			// In MS-RDPBCGR X.509 cert chains, the terminal server's leaf cert
			// is the last blob in the chain.
			out := make([]byte, len(lastCert))
			copy(out, lastCert)
			return out, nil
		}
	}
	return nil, fmt.Errorf("unsupported TargetCertificate format")
}

func decodeUTF16LEZ(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	n := len(b) / 2
	u16 := make([]uint16, 0, n)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

// resolveRedirectTarget resolves the next dial target ("host:port") from a
// redirection target string and the current target ("host:port").
func resolveRedirectTarget(currentTarget, redirectHost string) string {
	curHost, curPort, err := net.SplitHostPort(currentTarget)
	if err != nil {
		curHost = currentTarget
		curPort = strconv.Itoa(DefaultRDPPort)
	}
	trimmed := strings.TrimSpace(redirectHost)
	if trimmed == "" {
		return net.JoinHostPort(curHost, curPort)
	}
	if h, p, splitErr := net.SplitHostPort(trimmed); splitErr == nil && h != "" && p != "" {
		return net.JoinHostPort(h, p)
	}
	// Bare IPv6 literal or bare hostname/IPv4 without port.
	host := strings.TrimPrefix(strings.TrimSuffix(trimmed, "]"), "[")
	return net.JoinHostPort(host, curPort)
}

// injectX224RoutingToken replaces any existing cookie/routingToken in an X.224
// Connection Request TPKT with routingToken (MS-RDPBCGR §2.2.1.1).
func injectX224RoutingToken(x224Req, routingToken []byte) ([]byte, error) {
	if len(routingToken) == 0 {
		return x224Req, nil
	}
	if len(x224Req) < 11 || x224Req[0] != 0x03 || x224Req[1] != 0x00 || x224Req[5] != 0xE0 {
		return nil, fmt.Errorf("invalid X.224 Connection Request")
	}
	li := int(x224Req[4])
	end := 5 + li
	if li < 6 || end > len(x224Req) {
		return nil, fmt.Errorf("invalid X.224 LI")
	}
	// Preserve trailing RDP_NEG_REQ (8 bytes starting with type 0x01) if present.
	var negReq []byte
	if end-11 >= 8 && x224Req[end-8] == 0x01 && binary.LittleEndian.Uint16(x224Req[end-6:end-4]) == 8 {
		negReq = x224Req[end-8 : end]
	}

	token := append([]byte(nil), routingToken...)
	if !bytes.HasSuffix(token, []byte("\r\n")) {
		token = append(token, '\r', '\n')
	}

	newLI := 6 + len(token) + len(negReq)
	if newLI > 254 {
		return nil, fmt.Errorf("X.224 routing token too large (%d bytes)", len(token))
	}
	totalLen := 5 + newLI
	out := make([]byte, 0, totalLen)
	out = append(out, 0x03, 0x00, byte(totalLen>>8), byte(totalLen), byte(newLI))
	out = append(out, x224Req[5:11]...) // CR CDT, DST-REF, SRC-REF, CLASS
	out = append(out, token...)
	out = append(out, negReq...)
	return out, nil
}

// rdpServerRedirectFilter inspects server->client bytes for complete TPKT
// Server Redirection PDUs while staying frame-aligned across CredSSP DER
// records (0x30) and RDP Fast-Path output PDUs ((b0 & 0x03) == 0) so interior
// bytes matching 0x03 can never be mistaken for a TPKT header or stalled.
type rdpServerRedirectFilter struct {
	standardSecurity bool // Standard RDP Security negotiated (no TLS/NLA)
	pending          []byte
	skipRemaining    int // remaining bytes of an in-flight non-TPKT frame (CredSSP / Fast-Path)
}

// feed processes a chunk read from the RDP server. It returns:
//   - forward: bytes safe to forward immediately to the WASM client
//   - redir: non-nil if a Server Redirection PDU was intercepted (not included in forward)
//   - err: non-nil if a Server Redirection PDU was malformed
func (f *rdpServerRedirectFilter) feed(chunk []byte) (forward []byte, redir *RDPRedirectionInfo, err error) {
	if len(chunk) == 0 {
		return nil, nil, nil
	}
	data := chunk
	if len(f.pending) > 0 {
		f.pending = append(f.pending, chunk...)
		data = f.pending
		f.pending = nil
	}

	for len(data) > 0 {
		if f.skipRemaining > 0 {
			take := f.skipRemaining
			if take > len(data) {
				take = len(data)
			}
			forward = append(forward, data[:take]...)
			data = data[take:]
			f.skipRemaining -= take
			continue
		}

		// CredSSP DER SEQUENCE (0x30): forward frame-aligned without buffering
		// the payload.
		if data[0] == 0x30 {
			if len(data) < 2 {
				f.pending = append([]byte(nil), data...)
				return forward, nil, nil
			}
			if _, total, derErr := derHeaderLength(data); derErr == nil {
				if total <= len(data) {
					forward = append(forward, data[:total]...)
					data = data[total:]
					continue
				}
				forward = append(forward, data...)
				f.skipRemaining = total - len(data)
				return forward, nil, nil
			}
			if derHeaderNeedsMore(data) {
				f.pending = append([]byte(nil), data...)
				return forward, nil, nil
			}
			forward = append(forward, data...)
			return forward, nil, nil
		}

		// RDP Fast-Path output PDU ((b0 & 0x03) == 0): length is at byte 1
		// (1 byte if < 0x80, or 2 bytes big-endian with high bit set).
		if data[0]&0x03 == 0 {
			if len(data) < 2 {
				f.pending = append([]byte(nil), data...)
				return forward, nil, nil
			}
			var fpLen int
			if data[1]&0x80 == 0 {
				fpLen = int(data[1])
			} else {
				if len(data) < 3 {
					f.pending = append([]byte(nil), data...)
					return forward, nil, nil
				}
				fpLen = (int(data[1]&0x7f) << 8) | int(data[2])
			}
			if fpLen < 2 {
				forward = append(forward, data...)
				return forward, nil, nil
			}
			if fpLen <= len(data) {
				forward = append(forward, data[:fpLen]...)
				data = data[fpLen:]
				continue
			}
			forward = append(forward, data...)
			f.skipRemaining = fpLen - len(data)
			return forward, nil, nil
		}

		// TPKT packet (version 0x03, reserved 0x00).
		if data[0] != 0x03 {
			forward = append(forward, data...)
			return forward, nil, nil
		}
		if len(data) < 4 {
			f.pending = append([]byte(nil), data...)
			return forward, nil, nil
		}
		if data[1] != 0x00 {
			forward = append(forward, data...)
			return forward, nil, nil
		}
		pktLen := int(binary.BigEndian.Uint16(data[2:4]))
		if pktLen < 4 {
			forward = append(forward, data...)
			return forward, nil, nil
		}
		if len(data) < pktLen {
			f.pending = append([]byte(nil), data...)
			return forward, nil, nil
		}

		pkt := data[:pktLen]
		data = data[pktLen:]

		info, isRedir, parseErr := parseServerRedirectionTPKT(pkt, f.standardSecurity)
		if isRedir {
			return forward, info, parseErr
		}
		forward = append(forward, pkt...)
	}

	return forward, nil, nil
}

func derHeaderNeedsMore(buf []byte) bool {
	if len(buf) < 2 {
		return true
	}
	if buf[1]&0x80 != 0 {
		count := int(buf[1] & 0x7f)
		return count > 0 && count <= 4 && len(buf) < 2+count
	}
	return false
}

func derHeaderLength(buf []byte) (hdrLen, totalLen int, err error) {
	if len(buf) < 2 {
		return 0, 0, fmt.Errorf("short der header")
	}
	l := int(buf[1])
	hdrLen = 2
	if l&0x80 != 0 {
		count := l & 0x7f
		if count == 0 || count > 4 || len(buf) < 2+count {
			return 0, 0, fmt.Errorf("invalid der length")
		}
		l = 0
		for i := 0; i < count; i++ {
			l = (l << 8) | int(buf[2+i])
		}
		hdrLen = 2 + count
	}
	if l < 0 || l > 8*1024*1024 {
		return 0, 0, fmt.Errorf("der length out of range")
	}
	return hdrLen, hdrLen + l, nil
}
