package session

import (
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
)

// RFB security type constants (RFC 6143 + common extensions).
const (
	rfbSecInvalid   byte = 0
	rfbSecNone      byte = 1
	rfbSecVncAuth   byte = 2
	rfbSecRA2       byte = 5
	rfbSecRA2ne     byte = 6
	rfbSecTight     byte = 16
	rfbSecUltra     byte = 17
	rfbSecTLS       byte = 18
	rfbSecVeNCrypt  byte = 19
	rfbSecSASL      byte = 20
	rfbSecMD5       byte = 21
	rfbSecXVP       byte = 22
	rfbSecARD       byte = 30
	rfbSecMSLogonII byte = 113
)

// VeNCrypt 0.2 security subtype constants.
const (
	vencryptPlain     uint32 = 256
	vencryptTLSNone   uint32 = 257
	vencryptTLSVnc    uint32 = 258
	vencryptTLSPlain  uint32 = 259
	vencryptX509None  uint32 = 260
	vencryptX509Vnc   uint32 = 261
	vencryptX509Plain uint32 = 262
	vencryptX509SASL  uint32 = 263
	vencryptTLSSASL   uint32 = 264
)

// VNCHandshakeOptions configures the server-side RFB handshake performed by
// VNCProxy and probeVNC.
type VNCHandshakeOptions struct {
	Host             string
	User             string
	Password         string
	Security         string // "" / "auto", "tls", "none"
	SkipVerify       bool
	AuthType         string // "" / "auto", "none", "vnc", "plain"
	RepeaterID       string
	AllowPassthrough bool // true for VNCProxy, false for probeVNC
}

// VNCHandshakeResult describes the outcome of performVNCHandshake.
type VNCHandshakeResult struct {
	Conn              net.Conn
	ServerVersion     string
	NegotiatedMinor   int
	SecurityType      byte
	VeNCryptSubType   uint32
	TLS               bool
	Authenticated     bool
	Passthrough       bool
	PassthroughBanner string
	PassthroughTypes  []byte
	Summary           string
}

func normalizeVNCSecurity(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "tls", "vencrypt":
		return "tls"
	case "none", "plain", "unencrypted":
		return "none"
	default:
		return "auto"
	}
}

func normalizeVNCAuthType(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "none":
		return "none"
	case "vnc", "vncauth", "password":
		return "vnc"
	case "plain", "userpass", "credentials":
		return "plain"
	default:
		return "auto"
	}
}

func vncSecurityTypeName(t byte) string {
	switch t {
	case rfbSecNone:
		return "None (1)"
	case rfbSecVncAuth:
		return "VncAuth (2)"
	case rfbSecRA2:
		return "RA2 (5)"
	case rfbSecRA2ne:
		return "RA2ne (6)"
	case rfbSecTight:
		return "Tight (16)"
	case rfbSecUltra:
		return "Ultra (17)"
	case rfbSecTLS:
		return "TLS (18)"
	case rfbSecVeNCrypt:
		return "VeNCrypt (19)"
	case rfbSecSASL:
		return "SASL (20)"
	case rfbSecMD5:
		return "MD5 (21)"
	case rfbSecXVP:
		return "XVP (22)"
	case rfbSecARD:
		return "ARD (30)"
	case rfbSecMSLogonII:
		return "MS-Logon II (113)"
	default:
		return fmt.Sprintf("Type(%d)", t)
	}
}

func vncVeNCryptSubTypeName(st uint32) string {
	switch st {
	case uint32(rfbSecNone):
		return "None (1)"
	case uint32(rfbSecVncAuth):
		return "VncAuth (2)"
	case vencryptPlain:
		return "Plain (256)"
	case vencryptTLSNone:
		return "TLSNone (257)"
	case vencryptTLSVnc:
		return "TLSVnc (258)"
	case vencryptTLSPlain:
		return "TLSPlain (259)"
	case vencryptX509None:
		return "X509None (260)"
	case vencryptX509Vnc:
		return "X509Vnc (261)"
	case vencryptX509Plain:
		return "X509Plain (262)"
	case vencryptX509SASL:
		return "X509SASL (263)"
	case vencryptTLSSASL:
		return "TLSSASL (264)"
	default:
		return fmt.Sprintf("SubType(%d)", st)
	}
}

func formatVNCSecurityTypes(types []byte) string {
	if len(types) == 0 {
		return "[]"
	}
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = vncSecurityTypeName(t)
	}
	return "[" + strings.Join(names, ", ") + "]"
}

func formatVeNCryptSubTypes(subtypes []uint32) string {
	if len(subtypes) == 0 {
		return "[]"
	}
	names := make([]string, len(subtypes))
	for i, st := range subtypes {
		names[i] = vncVeNCryptSubTypeName(st)
	}
	return "[" + strings.Join(names, ", ") + "]"
}

func readRFBU32(conn net.Conn) (uint32, error) {
	var buf [4]byte
	if _, err := readFull(conn, buf[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(buf[:]), nil
}

// readRFBReason reads a length-prefixed UTF-8 reason string sent by RFB 3.8
// servers (or RFB 3.3/3.7 on fatal rejection). Returns "" if unreadable.
func readRFBReason(conn net.Conn) string {
	n, err := readRFBU32(conn)
	if err != nil || n == 0 {
		return ""
	}
	const maxReasonLen = 4096
	if n > maxReasonLen {
		n = maxReasonLen
	}
	buf := make([]byte, n)
	if _, err := readFull(conn, buf); err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

func readRFBProtocolBanner(conn net.Conn, repeaterID string) (major, minor int, rawBanner string, err error) {
	banner := make([]byte, 12)
	if _, err := readFull(conn, banner); err != nil {
		return 0, 0, "", fmt.Errorf("reading RFB banner: %w", err)
	}
	if !strings.HasPrefix(string(banner), "RFB ") {
		return 0, 0, "", fmt.Errorf("not a VNC server (bad banner %q)", strings.TrimRight(string(banner), "\r\n"))
	}

	// UltraVNC Repeater Mode II sends "RFB 000.000\n" first and expects a
	// 250-byte null-padded "ID:<id>" (or "HOST:<host>") routing header before
	// relaying the real VNC server's RFB banner.
	if string(banner[4:11]) == "000.000" {
		if strings.TrimSpace(repeaterID) == "" {
			return 0, 0, "", errors.New("server is a VNC repeater (RFB 000.000), but no Repeater ID is configured")
		}
		header := strings.TrimSpace(repeaterID)
		if !strings.HasPrefix(header, "ID:") && !strings.HasPrefix(header, "HOST:") {
			header = "ID:" + header
		}
		var packet [250]byte
		copy(packet[:], header)
		if _, err := conn.Write(packet[:]); err != nil {
			return 0, 0, "", fmt.Errorf("sending VNC repeater ID: %w", err)
		}
		if _, err := readFull(conn, banner); err != nil {
			return 0, 0, "", fmt.Errorf("reading RFB banner behind repeater: %w", err)
		}
		if !strings.HasPrefix(string(banner), "RFB ") {
			return 0, 0, "", fmt.Errorf("repeater target is not a VNC server (bad banner %q)", strings.TrimRight(string(banner), "\r\n"))
		}
	}

	major, err1 := strconv.Atoi(string(banner[4:7]))
	minor, err2 := strconv.Atoi(string(banner[8:11]))
	if err1 != nil || err2 != nil {
		return 0, 0, "", fmt.Errorf("invalid RFB protocol version %q", strings.TrimRight(string(banner), "\r\n"))
	}
	return major, minor, string(banner), nil
}

// performVNCHandshake negotiates RFB version, security type, optional
// VeNCrypt/TLS upgrade, and authentication with the upstream VNC server.
func performVNCHandshake(conn net.Conn, opts VNCHandshakeOptions) (*VNCHandshakeResult, error) {
	secMode := normalizeVNCSecurity(opts.Security)
	authPref := normalizeVNCAuthType(opts.AuthType)

	major, minor, _, err := readRFBProtocolBanner(conn, opts.RepeaterID)
	if err != nil {
		return nil, err
	}
	serverVer := fmt.Sprintf("%d.%d", major, minor)

	// Reply with the highest RFB 3.x version we share.
	// Versions above 3.8 (e.g. RealVNC 4.x/5.x, Apple 3.889) speak 3.8 semantics.
	// UltraVNC 3.6 speaks 3.3 semantics.
	ourMinor := minor
	switch {
	case major > 3 || (major == 3 && minor >= 8) || minor >= 100:
		ourMinor = 8
	case minor == 7:
		ourMinor = 7
	default:
		ourMinor = 3
	}

	replyBanner := fmt.Sprintf("RFB %03d.%03d\n", 3, ourMinor)
	if _, err := conn.Write([]byte(replyBanner)); err != nil {
		return nil, fmt.Errorf("sending RFB protocol version: %w", err)
	}

	res := &VNCHandshakeResult{
		Conn:            conn,
		ServerVersion:   serverVer,
		NegotiatedMinor: ourMinor,
	}

	// RFB 3.3: server dictates the single security type as uint32.
	if ourMinor < 7 {
		return performRFB33Handshake(conn, res, opts, secMode, authPref)
	}

	// RFB 3.7 / 3.8: server sends a list of security types, client picks one.
	numTypes, err := readU8(conn)
	if err != nil {
		return nil, fmt.Errorf("reading RFB %s security types count: %w", serverVer, err)
	}
	if numTypes == 0 {
		reason := readRFBReason(conn)
		if reason != "" {
			return nil, fmt.Errorf("server rejected connection (RFB %s): %s", serverVer, reason)
		}
		return nil, fmt.Errorf("server rejected connection (RFB %s, no security types offered)", serverVer)
	}
	types := make([]byte, numTypes)
	if _, err := readFull(conn, types); err != nil {
		return nil, fmt.Errorf("reading RFB %s security types: %w", serverVer, err)
	}

	chosen, passthrough, pickErr := pickVNCSecurityTypeForHandshake(types, opts, secMode, authPref, serverVer)
	if pickErr != nil {
		return nil, pickErr
	}

	res.SecurityType = chosen
	if passthrough {
		res.Passthrough = true
		res.PassthroughBanner = replyBanner
		res.PassthroughTypes = []byte{chosen}
		res.Summary = fmt.Sprintf("RFB %s server reachable; offers %s", serverVer, vncSecurityTypeName(chosen))
		return res, nil
	}

	// Send chosen security type byte to server.
	if _, err := conn.Write([]byte{chosen}); err != nil {
		return nil, fmt.Errorf("sending selected security type %s: %w", vncSecurityTypeName(chosen), err)
	}

	switch chosen {
	case rfbSecNone:
		if ourMinor == 8 {
			if err := verifyRFBSecurityResult(conn, ourMinor, "None"); err != nil {
				return nil, err
			}
		}
		res.Summary = fmt.Sprintf("RFB %s handshake OK (None, no authentication required)", serverVer)
		return res, nil

	case rfbSecVncAuth:
		if err := performVncAuth(conn, opts.Password); err != nil {
			return nil, err
		}
		if err := verifyRFBSecurityResult(conn, ourMinor, "VncAuth"); err != nil {
			return nil, err
		}
		res.Authenticated = true
		res.Summary = fmt.Sprintf("RFB %s handshake OK (VncAuth, password accepted)", serverVer)
		return res, nil

	case rfbSecVeNCrypt:
		return performVeNCryptHandshake(conn, res, opts, secMode, authPref)

	default:
		return nil, fmt.Errorf("internal error: unhandled VNC security type %s", vncSecurityTypeName(chosen))
	}
}

func performRFB33Handshake(conn net.Conn, res *VNCHandshakeResult, opts VNCHandshakeOptions, secMode, authPref string) (*VNCHandshakeResult, error) {
	sec, err := readRFBU32(conn)
	if err != nil {
		return nil, fmt.Errorf("reading RFB 3.3 security type: %w", err)
	}
	if sec == 0 {
		reason := readRFBReason(conn)
		if reason != "" {
			return nil, fmt.Errorf("server rejected connection (RFB 3.3): %s", reason)
		}
		return nil, errors.New("server rejected connection (RFB 3.3)")
	}
	if secMode == "tls" {
		return nil, fmt.Errorf("TLS is required, but server uses legacy RFB %s (%s) without VeNCrypt/TLS", res.ServerVersion, vncSecurityTypeName(byte(sec)))
	}
	switch sec {
	case uint32(rfbSecNone):
		if authPref == "vnc" || authPref == "plain" {
			return nil, fmt.Errorf("server uses RFB %s None (1), which does not match requested auth=%s", res.ServerVersion, authPref)
		}
		res.SecurityType = rfbSecNone
		res.Summary = fmt.Sprintf("RFB %s handshake OK (None, no authentication required)", res.ServerVersion)
		return res, nil
	case uint32(rfbSecVncAuth):
		if authPref == "none" || authPref == "plain" {
			return nil, fmt.Errorf("server requires VncAuth (2) under RFB %s, which does not match requested auth=%s", res.ServerVersion, authPref)
		}
		res.SecurityType = rfbSecVncAuth
		if err := performVncAuth(conn, opts.Password); err != nil {
			return nil, err
		}
		if err := verifyRFBSecurityResult(conn, 3, "VncAuth"); err != nil {
			return nil, err
		}
		res.Authenticated = true
		res.Summary = fmt.Sprintf("RFB %s handshake OK (VncAuth, password accepted)", res.ServerVersion)
		return res, nil
	default:
		return nil, fmt.Errorf("server (RFB %s) selected unsupported security type %s", res.ServerVersion, vncSecurityTypeName(byte(sec)))
	}
}

func pickVNCSecurityTypeForHandshake(types []byte, opts VNCHandshakeOptions, secMode, authPref, serverVer string) (chosen byte, passthrough bool, err error) {
	has := func(t byte) bool { return slices.Contains(types, t) }

	// TLS-only mode requires VeNCrypt (19).
	if secMode == "tls" {
		if has(rfbSecVeNCrypt) {
			return rfbSecVeNCrypt, false, nil
		}
		return 0, false, fmt.Errorf("TLS encryption is required, but server (RFB %s) does not offer VeNCrypt; offered security types: %s", serverVer, formatVNCSecurityTypes(types))
	}

	// Auto mode prefers VeNCrypt (19) when offered so TLS-capable servers
	// (TigerVNC, QEMU/PVE, etc.) negotiate encryption automatically.
	if secMode == "auto" && has(rfbSecVeNCrypt) {
		return rfbSecVeNCrypt, false, nil
	}

	// Plaintext or non-VeNCrypt negotiation.
	switch authPref {
	case "none":
		if has(rfbSecNone) {
			return rfbSecNone, false, nil
		}
		if opts.AllowPassthrough && has(rfbSecTight) {
			return rfbSecTight, true, nil
		}
	case "vnc":
		if has(rfbSecVncAuth) {
			return rfbSecVncAuth, false, nil
		}
		if opts.AllowPassthrough && has(rfbSecTight) {
			return rfbSecTight, true, nil
		}
	case "plain":
		if opts.AllowPassthrough {
			if has(rfbSecARD) {
				return rfbSecARD, true, nil
			}
			if has(rfbSecMSLogonII) {
				return rfbSecMSLogonII, true, nil
			}
			if has(rfbSecTight) {
				return rfbSecTight, true, nil
			}
		}
		// Plain (256) is a VeNCrypt subtype without TLS; allow it when user
		// explicitly asked for plain auth even in security=none mode.
		if has(rfbSecVeNCrypt) {
			return rfbSecVeNCrypt, false, nil
		}
	default: // "auto"
		if opts.Password == "" && has(rfbSecNone) {
			return rfbSecNone, false, nil
		}
		if has(rfbSecVncAuth) {
			return rfbSecVncAuth, false, nil
		}
		if has(rfbSecNone) {
			return rfbSecNone, false, nil
		}
		if opts.AllowPassthrough {
			if has(rfbSecTight) {
				return rfbSecTight, true, nil
			}
			if has(rfbSecARD) {
				return rfbSecARD, true, nil
			}
			if has(rfbSecMSLogonII) {
				return rfbSecMSLogonII, true, nil
			}
		}
		// In security=none mode, VeNCrypt can still carry Plain (256) / VncAuth / None.
		if secMode == "none" && has(rfbSecVeNCrypt) {
			return rfbSecVeNCrypt, false, nil
		}
	}

	// Non-passthrough probe hints for native noVNC-handled types.
	if !opts.AllowPassthrough {
		if has(rfbSecARD) && (authPref == "auto" || authPref == "plain") {
			return rfbSecARD, true, nil
		}
		if has(rfbSecTight) {
			return rfbSecTight, true, nil
		}
		if has(rfbSecMSLogonII) && (authPref == "auto" || authPref == "plain") {
			return rfbSecMSLogonII, true, nil
		}
	}

	return 0, false, fmt.Errorf("offers no supported security type (RFB %s, security=%s, auth=%s; server offered: %s)",
		serverVer, secMode, authPref, formatVNCSecurityTypes(types))
}

func performVeNCryptHandshake(conn net.Conn, res *VNCHandshakeResult, opts VNCHandshakeOptions, secMode, authPref string) (*VNCHandshakeResult, error) {
	// 1. Server sends VeNCrypt version (major, minor).
	ver := make([]byte, 2)
	if _, err := readFull(conn, ver); err != nil {
		return nil, fmt.Errorf("VeNCrypt: reading server version: %w", err)
	}
	if ver[0] != 0 || ver[1] < 2 {
		return nil, fmt.Errorf("VeNCrypt: unsupported server version %d.%d (requires 0.2)", ver[0], ver[1])
	}
	// 2. Client replies 0.2.
	if _, err := conn.Write([]byte{0, 2}); err != nil {
		return nil, fmt.Errorf("VeNCrypt: sending client version: %w", err)
	}
	// 3. Server sends status (0 = accepted).
	status, err := readU8(conn)
	if err != nil {
		return nil, fmt.Errorf("VeNCrypt: reading version status: %w", err)
	}
	if status != 0 {
		return nil, fmt.Errorf("VeNCrypt: server rejected version 0.2 (status=%d)", status)
	}
	// 4. Server sends subtype count + uint32 subtypes.
	numSub, err := readU8(conn)
	if err != nil {
		return nil, fmt.Errorf("VeNCrypt: reading subtype count: %w", err)
	}
	if numSub == 0 {
		return nil, errors.New("VeNCrypt: server offered no security subtypes")
	}
	subtypes := make([]uint32, numSub)
	for i := range subtypes {
		st, err := readRFBU32(conn)
		if err != nil {
			return nil, fmt.Errorf("VeNCrypt: reading subtype %d: %w", i, err)
		}
		subtypes[i] = st
	}

	sub, err := pickVeNCryptSubType(subtypes, opts, secMode, authPref)
	if err != nil {
		return nil, err
	}
	res.VeNCryptSubType = sub

	// 5. Client sends chosen subtype (uint32 big-endian).
	var subBuf [4]byte
	binary.BigEndian.PutUint32(subBuf[:], sub)
	if _, err := conn.Write(subBuf[:]); err != nil {
		return nil, fmt.Errorf("VeNCrypt: sending subtype %s: %w", vncVeNCryptSubTypeName(sub), err)
	}

	// 6. TLS subtypes receive a 1-byte ack (1 = OK) followed by TLS upgrade.
	useTLS := sub == vencryptX509None || sub == vencryptX509Vnc || sub == vencryptX509Plain ||
		sub == vencryptTLSNone || sub == vencryptTLSVnc || sub == vencryptTLSPlain
	isAnonTLS := sub == vencryptTLSNone || sub == vencryptTLSVnc || sub == vencryptTLSPlain

	activeConn := conn
	if useTLS {
		ack, err := readU8(conn)
		if err != nil {
			return nil, fmt.Errorf("VeNCrypt %s: reading TLS ack: %w", vncVeNCryptSubTypeName(sub), err)
		}
		if ack == 0 {
			return nil, fmt.Errorf("VeNCrypt %s: server declined TLS upgrade", vncVeNCryptSubTypeName(sub))
		}

		tlsCfg := &tls.Config{
			InsecureSkipVerify: opts.SkipVerify || isAnonTLS,
			MinVersion:         tls.VersionTLS12,
		}
		// Set ServerName for SNI and hostname verification when Host is a DNS name.
		if host := strings.TrimSpace(opts.Host); host != "" && net.ParseIP(host) == nil {
			tlsCfg.ServerName = host
		}

		tlsConn := tls.Client(conn, tlsCfg)
		if err := tlsConn.Handshake(); err != nil {
			if isAnonTLS {
				return nil, fmt.Errorf("VeNCrypt %s TLS handshake failed (anonymous DH TLS without X.509 certificate is not supported by standard TLS; configure X509 VeNCrypt on the server or switch VNC security to None): %w",
					vncVeNCryptSubTypeName(sub), err)
			}
			if !opts.SkipVerify {
				return nil, fmt.Errorf("VeNCrypt %s TLS handshake failed (for self-signed VNC certificates, enable \"Skip certificate verification\"): %w",
					vncVeNCryptSubTypeName(sub), err)
			}
			return nil, fmt.Errorf("VeNCrypt %s TLS handshake failed: %w", vncVeNCryptSubTypeName(sub), err)
		}
		activeConn = tlsConn
		res.Conn = tlsConn
		res.TLS = true
	}

	// 7. Run inner authentication over activeConn.
	switch sub {
	case uint32(rfbSecNone), vencryptTLSNone, vencryptX509None:
		if res.NegotiatedMinor == 8 {
			if err := verifyRFBSecurityResult(activeConn, res.NegotiatedMinor, vncVeNCryptSubTypeName(sub)); err != nil {
				return nil, err
			}
		}
		res.Summary = fmt.Sprintf("RFB %s handshake OK via VeNCrypt %s", res.ServerVersion, vncVeNCryptSubTypeName(sub))
		return res, nil

	case uint32(rfbSecVncAuth), vencryptTLSVnc, vencryptX509Vnc:
		if err := performVncAuth(activeConn, opts.Password); err != nil {
			return nil, err
		}
		if err := verifyRFBSecurityResult(activeConn, res.NegotiatedMinor, vncVeNCryptSubTypeName(sub)); err != nil {
			return nil, err
		}
		res.Authenticated = true
		res.Summary = fmt.Sprintf("RFB %s handshake OK via VeNCrypt %s, password accepted", res.ServerVersion, vncVeNCryptSubTypeName(sub))
		return res, nil

	case vencryptPlain, vencryptTLSPlain, vencryptX509Plain:
		if err := performVNCPlainAuth(activeConn, opts.User, opts.Password); err != nil {
			return nil, err
		}
		if err := verifyRFBSecurityResult(activeConn, res.NegotiatedMinor, vncVeNCryptSubTypeName(sub)); err != nil {
			return nil, err
		}
		res.Authenticated = true
		res.Summary = fmt.Sprintf("RFB %s handshake OK via VeNCrypt %s, credentials accepted", res.ServerVersion, vncVeNCryptSubTypeName(sub))
		return res, nil

	default:
		return nil, fmt.Errorf("VeNCrypt: unsupported subtype %s", vncVeNCryptSubTypeName(sub))
	}
}

func pickVeNCryptSubType(subtypes []uint32, opts VNCHandshakeOptions, secMode, authPref string) (uint32, error) {
	has := func(st uint32) bool { return slices.Contains(subtypes, st) }

	// Build preference order. Prefer X509* over anonymous TLS* because Go's
	// crypto/tls natively supports X.509 TLS and does not support DH_anon.
	var candidates []uint32
	addTLS := func() {
		switch authPref {
		case "none":
			candidates = append(candidates, vencryptX509None, vencryptTLSNone)
		case "vnc":
			candidates = append(candidates, vencryptX509Vnc, vencryptTLSVnc)
		case "plain":
			candidates = append(candidates, vencryptX509Plain, vencryptTLSPlain)
		default: // "auto"
			if opts.User != "" && opts.Password != "" {
				candidates = append(candidates, vencryptX509Plain, vencryptX509Vnc, vencryptX509None, vencryptTLSPlain, vencryptTLSVnc, vencryptTLSNone)
			} else if opts.Password != "" {
				candidates = append(candidates, vencryptX509Vnc, vencryptX509None, vencryptX509Plain, vencryptTLSVnc, vencryptTLSNone, vencryptTLSPlain)
			} else {
				candidates = append(candidates, vencryptX509None, vencryptX509Vnc, vencryptX509Plain, vencryptTLSNone, vencryptTLSVnc, vencryptTLSPlain)
			}
		}
	}
	addPlain := func() {
		switch authPref {
		case "none":
			candidates = append(candidates, uint32(rfbSecNone))
		case "vnc":
			candidates = append(candidates, uint32(rfbSecVncAuth))
		case "plain":
			candidates = append(candidates, vencryptPlain)
		default: // "auto"
			if opts.User != "" && opts.Password != "" {
				candidates = append(candidates, vencryptPlain, uint32(rfbSecVncAuth), uint32(rfbSecNone))
			} else if opts.Password != "" {
				candidates = append(candidates, uint32(rfbSecVncAuth), uint32(rfbSecNone), vencryptPlain)
			} else {
				candidates = append(candidates, uint32(rfbSecNone), uint32(rfbSecVncAuth), vencryptPlain)
			}
		}
	}

	switch secMode {
	case "tls":
		addTLS()
	case "none":
		addPlain()
	default: // "auto"
		addTLS()
		addPlain()
	}

	for _, c := range candidates {
		if has(c) {
			return c, nil
		}
	}
	return 0, fmt.Errorf("VeNCrypt: no compatible subtype (security=%s, auth=%s); server offered: %s",
		secMode, authPref, formatVeNCryptSubTypes(subtypes))
}

func performVncAuth(conn net.Conn, password string) error {
	if password == "" {
		return errors.New("VNC server requires password authentication (VncAuth), but no password is configured")
	}
	challenge := make([]byte, 16)
	if _, err := readFull(conn, challenge); err != nil {
		return fmt.Errorf("reading VNC auth challenge: %w", err)
	}
	if _, err := conn.Write(vncAuthResponse(password, challenge)); err != nil {
		return fmt.Errorf("sending VNC auth response: %w", err)
	}
	return nil
}

func performVNCPlainAuth(conn net.Conn, user, password string) error {
	if user == "" || password == "" {
		return errors.New("VNC server requires username and password (Plain auth), but credentials are incomplete")
	}
	uBytes := []byte(user)
	pBytes := []byte(password)
	buf := make([]byte, 8+len(uBytes)+len(pBytes))
	binary.BigEndian.PutUint32(buf[0:4], uint32(len(uBytes)))
	binary.BigEndian.PutUint32(buf[4:8], uint32(len(pBytes)))
	copy(buf[8:], uBytes)
	copy(buf[8+len(uBytes):], pBytes)
	if _, err := conn.Write(buf); err != nil {
		return fmt.Errorf("sending VNC Plain credentials: %w", err)
	}
	return nil
}

func verifyRFBSecurityResult(conn net.Conn, minor int, authLabel string) error {
	result, err := readRFBU32(conn)
	if err != nil {
		return fmt.Errorf("reading %s SecurityResult: %w", authLabel, err)
	}
	if result == 0 {
		return nil
	}
	if minor >= 8 {
		if reason := readRFBReason(conn); reason != "" {
			return fmt.Errorf("%s authentication failed: %s", authLabel, reason)
		}
	}
	hint := vncResultHint(result)
	if hint != "" {
		return fmt.Errorf("%s rejected (result %d%s)", authLabel, result, hint)
	}
	return fmt.Errorf("%s authentication failed (result %d)", authLabel, result)
}

// runLocalNoVNCHandshake completes the local WebSocket-side RFB handshake
// with noVNC after the proxy has already negotiated with the upstream server.
//
//   - When res.Passthrough is false, the upstream handshake is complete; we
//     speak RFB 3.8 + None (1) + SecurityResult OK to local noVNC so it jumps
//     directly to ClientInit over the proxy's TLS/authenticated stream.
//   - When res.Passthrough is true, we replay the negotiated banner and
//     filtered security types list so noVNC completes Tight / ARD / MS-Logon II
//     directly against the upstream server.
func runLocalNoVNCHandshake(ws io.ReadWriter, res *VNCHandshakeResult) error {
	banner := "RFB 003.008\n"
	if res.Passthrough && res.PassthroughBanner != "" {
		banner = res.PassthroughBanner
	}
	if _, err := ws.Write([]byte(banner)); err != nil {
		return fmt.Errorf("writing local RFB banner: %w", err)
	}

	clientBanner := make([]byte, 12)
	if _, err := io.ReadFull(ws, clientBanner); err != nil {
		return fmt.Errorf("reading local noVNC banner: %w", err)
	}

	if res.Passthrough {
		msg := make([]byte, 1+len(res.PassthroughTypes))
		msg[0] = byte(len(res.PassthroughTypes))
		copy(msg[1:], res.PassthroughTypes)
		if _, err := ws.Write(msg); err != nil {
			return fmt.Errorf("writing local passthrough security types: %w", err)
		}
		return nil
	}

	// Determine what version local noVNC replied with (usually 003.008, or
	// 003.003 if forceRfb33 was ever used).
	localMinor := 8
	if len(clientBanner) == 12 && strings.HasPrefix(string(clientBanner), "RFB ") {
		if m, err := strconv.Atoi(string(clientBanner[8:11])); err == nil {
			localMinor = m
		}
	}

	if localMinor < 7 {
		// RFB 3.3: server sends uint32(None = 1).
		var sec [4]byte
		binary.BigEndian.PutUint32(sec[:], uint32(rfbSecNone))
		if _, err := ws.Write(sec[:]); err != nil {
			return fmt.Errorf("writing local RFB 3.3 None security: %w", err)
		}
		return nil
	}

	// RFB 3.7 / 3.8: offer only None (1).
	if _, err := ws.Write([]byte{1, rfbSecNone}); err != nil {
		return fmt.Errorf("writing local RFB security types: %w", err)
	}
	choice := make([]byte, 1)
	if _, err := io.ReadFull(ws, choice); err != nil {
		return fmt.Errorf("reading local noVNC security choice: %w", err)
	}
	if choice[0] != rfbSecNone {
		return fmt.Errorf("local noVNC selected unexpected security type %d", choice[0])
	}
	if localMinor >= 8 {
		// RFB 3.8 SecurityResult = 0 (OK).
		if _, err := ws.Write([]byte{0, 0, 0, 0}); err != nil {
			return fmt.Errorf("writing local RFB SecurityResult: %w", err)
		}
	}
	return nil
}
