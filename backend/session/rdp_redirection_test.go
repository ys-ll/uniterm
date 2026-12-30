package session

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"net"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/gorilla/websocket"
)

func encodeUTF16LEZ(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, (len(u16)+1)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(out[i*2:], v)
	}
	return out
}

func appendU32Blob(dst, blob []byte) []byte {
	var hdr [4]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(blob)))
	dst = append(dst, hdr[:]...)
	return append(dst, blob...)
}

func buildTestRedirectionPacket(sessionID, redirFlags uint32, fields ...[]byte) []byte {
	var body []byte
	for _, f := range fields {
		body = append(body, f...)
	}
	totalLen := 12 + len(body)
	pkt := make([]byte, 12, totalLen)
	binary.LittleEndian.PutUint16(pkt[0:2], secRedirectionPkt)
	binary.LittleEndian.PutUint16(pkt[2:4], uint16(totalLen))
	binary.LittleEndian.PutUint32(pkt[4:8], sessionID)
	binary.LittleEndian.PutUint32(pkt[8:12], redirFlags)
	return append(pkt, body...)
}

func wrapMCSSendDataIndicationTPKT(userData []byte) []byte {
	mcs := []byte{
		0x68,       // SendDataIndication (26 << 2)
		0x00, 0x01, // initiator
		0x03, 0xeb, // channelId 1003
		0x70, // dataPriority + segmentation
	}
	mcs = append(mcs, encodeRDPPERLength(len(userData))...)
	mcs = append(mcs, userData...)
	total := 7 + len(mcs)
	tpkt := []byte{0x03, 0x00, byte(total >> 8), byte(total), 0x02, 0xF0, 0x80}
	return append(tpkt, mcs...)
}

func wrapEnhancedSecurityRedirectionTPKT(redirPkt []byte) []byte {
	// ShareControlHeader (6 bytes): totalLength(2), pduType(2 == 0x000A), pduSource(2)
	// + pad2Octets (2 bytes) + RDP_SERVER_REDIRECTION_PACKET
	userData := make([]byte, 8+len(redirPkt))
	binary.LittleEndian.PutUint16(userData[0:2], uint16(len(userData)))
	binary.LittleEndian.PutUint16(userData[2:4], pduTypeServerRedirPkt)
	binary.LittleEndian.PutUint16(userData[4:6], 0x03ea)
	binary.LittleEndian.PutUint16(userData[6:8], 0x0000) // pad2Octets
	copy(userData[8:], redirPkt)
	return wrapMCSSendDataIndicationTPKT(userData)
}

func generateSelfSignedCert(t *testing.T, cn string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
	}
}

func TestParseServerRedirectionTPKT_EnhancedSecurity(t *testing.T) {
	cert := generateSelfSignedCert(t, "gnome-handover")
	leafDER := cert.Certificate[0]

	flags := uint32(lbTargetNetAddress | lbLoadBalanceInfo | lbUsername | lbDomain | lbPassword | lbTargetFQDN | lbTargetCertificate)
	token := []byte("Cookie: /org/gnome/RemoteDesktop/Client/4232829924\r\n")
	redirPkt := buildTestRedirectionPacket(
		42,
		flags,
		appendU32Blob(nil, encodeUTF16LEZ("127.0.0.1:3390")),
		appendU32Blob(nil, token),
		appendU32Blob(nil, encodeUTF16LEZ("handover-user")),
		appendU32Blob(nil, encodeUTF16LEZ("WORKGROUP")),
		appendU32Blob(nil, encodeUTF16LEZ("one-time-pass")),
		appendU32Blob(nil, encodeUTF16LEZ("desktop.local")),
		appendU32Blob(nil, leafDER),
	)
	tpkt := wrapEnhancedSecurityRedirectionTPKT(redirPkt)

	info, isRedir, err := parseServerRedirectionTPKT(tpkt, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !isRedir || info == nil {
		t.Fatalf("expected redirection packet, got isRedir=%v info=%+v", isRedir, info)
	}
	if info.SessionID != 42 {
		t.Fatalf("SessionID = %d, want 42", info.SessionID)
	}
	if info.TargetHost() != "127.0.0.1:3390" {
		t.Fatalf("TargetHost = %q, want 127.0.0.1:3390", info.TargetHost())
	}
	if !bytes.Equal(info.LoadBalanceInfo, token) {
		t.Fatalf("LoadBalanceInfo mismatch")
	}
	if !info.HasUsername || info.Username != "handover-user" {
		t.Fatalf("Username = (%v, %q)", info.HasUsername, info.Username)
	}
	if !info.HasDomain || info.Domain != "WORKGROUP" {
		t.Fatalf("Domain = (%v, %q)", info.HasDomain, info.Domain)
	}
	if !info.HasPassword || info.Password != "one-time-pass" {
		t.Fatalf("Password = (%v, %q)", info.HasPassword, info.Password)
	}
	if !bytes.Equal(info.TargetCertificate, leafDER) {
		t.Fatalf("TargetCertificate mismatch")
	}
}

func TestParseServerRedirectionTPKT_StandardSecurityAndCertChain(t *testing.T) {
	cert := generateSelfSignedCert(t, "rds-node")
	leafDER := cert.Certificate[0]

	// Wrap leafDER in MS-RDPBCGR SERVER_CERTIFICATE X.509 chain (dwVersion=2).
	certChain := make([]byte, 8)
	binary.LittleEndian.PutUint32(certChain[0:4], 2)
	binary.LittleEndian.PutUint32(certChain[4:8], 1)
	certChain = appendU32Blob(certChain, leafDER)

	redirPkt := buildTestRedirectionPacket(
		7,
		lbTargetFQDN|lbTargetCertificate|lbNoRedirect,
		appendU32Blob(nil, encodeUTF16LEZ("rds02.corp.local")),
		appendU32Blob(nil, certChain),
	)
	tpkt := wrapMCSSendDataIndicationTPKT(redirPkt)

	info, isRedir, err := parseServerRedirectionTPKT(tpkt, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !isRedir || info == nil {
		t.Fatalf("expected redirection packet")
	}
	if !info.NoRedirect {
		t.Fatal("expected NoRedirect=true for LB_NOREDIRECT")
	}
	if info.TargetHost() != "rds02.corp.local" {
		t.Fatalf("TargetHost = %q", info.TargetHost())
	}
	if !bytes.Equal(info.TargetCertificate, leafDER) {
		t.Fatal("expected extracted leaf DER from X.509 cert chain")
	}
}

func TestInjectX224RoutingToken(t *testing.T) {
	// Client X.224 CR with existing Cookie + 8-byte RDP_NEG_REQ.
	cookie := []byte("Cookie: mstshash=alice\r\n")
	negReq := []byte{0x01, 0x00, 0x08, 0x00, 0x03, 0x00, 0x00, 0x00}
	li := 6 + len(cookie) + len(negReq)
	total := 5 + li
	orig := []byte{0x03, 0x00, byte(total >> 8), byte(total), byte(li), 0xE0, 0x00, 0x00, 0x00, 0x00, 0x00}
	orig = append(orig, cookie...)
	orig = append(orig, negReq...)

	token := []byte("Cookie: msts=12345.67890.0000")
	rewritten, err := injectX224RoutingToken(orig, token)
	if err != nil {
		t.Fatalf("injectX224RoutingToken: %v", err)
	}
	if !bytes.Contains(rewritten, []byte("Cookie: msts=12345.67890.0000\r\n")) {
		t.Fatalf("routing token missing from rewritten X.224 CR: %q", rewritten)
	}
	if bytes.Contains(rewritten, []byte("mstshash=alice")) {
		t.Fatalf("old cookie should have been replaced")
	}
	if !bytes.HasSuffix(rewritten, negReq) {
		t.Fatalf("RDP_NEG_REQ should be preserved at the end")
	}
	if int(binary.BigEndian.Uint16(rewritten[2:4])) != len(rewritten) {
		t.Fatalf("TPKT length mismatch")
	}
	if int(rewritten[4])+5 != len(rewritten) {
		t.Fatalf("X.224 LI mismatch")
	}
}

func TestRDPServerRedirectFilter_FrameAlignment(t *testing.T) {
	// Build a CredSSP DER record containing an interior 0x03 byte, followed by
	// a Fast-Path PDU, followed by a split Enhanced Security Server Redirection PDU.
	credPayload := []byte{0xA0, 0x03, 0x02, 0x01, 0x06}
	credDER := append([]byte{0x30, byte(len(credPayload))}, credPayload...)
	fastPath := []byte{0x00, 0x05, 0xAA, 0xBB, 0xCC}

	redirPkt := buildTestRedirectionPacket(
		99,
		lbTargetNetAddress,
		appendU32Blob(nil, encodeUTF16LEZ("10.0.0.2")),
	)
	redirTPKT := wrapEnhancedSecurityRedirectionTPKT(redirPkt)

	stream := append(append(append([]byte(nil), credDER...), fastPath...), redirTPKT...)

	filter := &rdpServerRedirectFilter{}
	var forwarded []byte
	var gotRedir *RDPRedirectionInfo
	// Feed in tiny 3-byte chunks to exercise boundary splitting across all 3 frame types.
	for off := 0; off < len(stream); off += 3 {
		end := off + 3
		if end > len(stream) {
			end = len(stream)
		}
		fwd, redir, err := filter.feed(stream[off:end])
		if err != nil {
			t.Fatalf("unexpected filter error at offset %d: %v", off, err)
		}
		forwarded = append(forwarded, fwd...)
		if redir != nil {
			gotRedir = redir
			break
		}
	}

	if gotRedir == nil || gotRedir.SessionID != 99 || gotRedir.TargetHost() != "10.0.0.2" {
		t.Fatalf("gotRedir = %+v, want sessionID=99 target=10.0.0.2", gotRedir)
	}
	wantForwarded := append(append([]byte(nil), credDER...), fastPath...)
	if !bytes.Equal(forwarded, wantForwarded) {
		t.Fatalf("forwarded %x, want %x (redirection PDU must not be forwarded)", forwarded, wantForwarded)
	}
}

// startMockRDPTLSServer starts a local TLS RDP server that accepts one X.224 CR
// (recording it in receivedX224), replies with X.224 CC (HYBRID), completes TLS
// with cert, and runs handler on the decrypted TLS conn.
func startMockRDPTLSServer(t *testing.T, cert tls.Certificate, handler func(conn net.Conn, x224Req []byte)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				x224Req, err := readTPKTPDU(c, 5*time.Second)
				if err != nil {
					return
				}
				// X.224 Connection Confirm selecting HYBRID (0x02).
				cc := []byte{
					0x03, 0x00, 0x00, 0x13,
					0x0e, 0xd0, 0x00, 0x00, 0x12, 0x34, 0x00,
					0x02, 0x00, 0x08, 0x00, 0x02, 0x00, 0x00, 0x00,
				}
				if _, err := c.Write(cc); err != nil {
					return
				}
				tlsConn := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				handler(tlsConn, x224Req)
			}(raw)
		}
	}()
	return ln.Addr().String()
}

func encodeTestRDCleanPathReq(dest, authToken string) []byte {
	negReq := []byte{0x01, 0x00, 0x08, 0x00, 0x03, 0x00, 0x00, 0x00}
	x224 := append([]byte{0x03, 0x00, 0x00, 0x13, 0x0e, 0xE0, 0x00, 0x00, 0x00, 0x00, 0x00}, negReq...)
	var body []byte
	body = append(body, derExplicit(0, 0x02, derIntegerBytes(rdcleanPathVersion))...)
	body = append(body, derExplicit(2, 0x0C, []byte(dest))...)
	body = append(body, derExplicit(3, 0x0C, []byte(authToken))...)
	body = append(body, derExplicit(6, 0x04, x224)...)
	return derEncodeTLV(0x30, body)
}

func TestRDPProxy_EndToEndServerRedirection(t *testing.T) {
	entryCert := generateSelfSignedCert(t, "entry-node")
	targetCert := generateSelfSignedCert(t, "target-node")
	wantToken := []byte("Cookie: /org/gnome/RemoteDesktop/Client/4232829924\r\n")

	targetGotX224 := make(chan []byte, 1)
	targetAddr := startMockRDPTLSServer(t, targetCert, func(conn net.Conn, x224Req []byte) {
		targetGotX224 <- x224Req
		// Send a simple Fast-Path byte back so the client verifies the redirected leg works.
		_, _ = conn.Write([]byte{0x00, 0x04, 0xDE, 0xAD})
		buf := make([]byte, 64)
		_, _ = conn.Read(buf)
	})

	entryAddr := startMockRDPTLSServer(t, entryCert, func(conn net.Conn, _ []byte) {
		redirPkt := buildTestRedirectionPacket(
			1234,
			lbTargetNetAddress|lbLoadBalanceInfo|lbUsername|lbPassword|lbTargetCertificate,
			appendU32Blob(nil, encodeUTF16LEZ(targetAddr)),
			appendU32Blob(nil, wantToken),
			appendU32Blob(nil, encodeUTF16LEZ("one-time-user")),
			appendU32Blob(nil, encodeUTF16LEZ("one-time-secret")),
			appendU32Blob(nil, targetCert.Certificate[0]),
		)
		_, _ = conn.Write(wrapEnhancedSecurityRedirectionTPKT(redirPkt))
		_, _ = io.Copy(io.Discard, conn)
	})

	token := "test-redir-token"
	proxy := NewRDPProxy(entryAddr, nil, token, RDPOptions{
		SessionID:     "sess-redir",
		EnableCredSSP: true,
		Destination:   entryAddr,
	})
	redirCh := make(chan RDPRedirectEvent, 1)
	errCh := make(chan error, 1)
	proxy.SetOnRedirect(func(ev RDPRedirectEvent) { redirCh <- ev })
	proxy.SetOnError(func(err error) { errCh <- err })

	wsURL, err := proxy.Start()
	if err != nil {
		t.Fatalf("proxy start: %v", err)
	}
	defer proxy.Stop()

	// Hop 1: connect to entry node via proxy.
	ws1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws1: %v", err)
	}
	if err := ws1.WriteMessage(websocket.BinaryMessage, encodeTestRDCleanPathReq(entryAddr, token)); err != nil {
		t.Fatalf("write rdcleanpath req 1: %v", err)
	}
	if _, _, err := ws1.ReadMessage(); err != nil {
		t.Fatalf("read rdcleanpath resp 1: %v", err)
	}

	// Expect proxy to intercept redirection and emit RDPRedirectEvent (not forward raw PDU).
	select {
	case ev := <-redirCh:
		if ev.SessionID != "sess-redir" || ev.Hop != 1 || ev.Target != targetAddr {
			t.Fatalf("unexpected redirect event: %+v", ev)
		}
		if ev.Username != "one-time-user" || ev.Password != "one-time-secret" {
			t.Fatalf("unexpected redirected creds: %+v", ev)
		}
	case err := <-errCh:
		t.Fatalf("unexpected proxy error: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for redirect event")
	}
	ws1.Close()

	// Hop 2: reconnect to the same proxy URL; proxy must dial targetAddr with
	// injected routing token and verify targetCert.
	ws2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws2: %v", err)
	}
	defer ws2.Close()
	if err := ws2.WriteMessage(websocket.BinaryMessage, encodeTestRDCleanPathReq(entryAddr, token)); err != nil {
		t.Fatalf("write rdcleanpath req 2: %v", err)
	}
	if _, _, err := ws2.ReadMessage(); err != nil {
		t.Fatalf("read rdcleanpath resp 2: %v", err)
	}

	select {
	case x224 := <-targetGotX224:
		if !bytes.Contains(x224, wantToken) {
			t.Fatalf("target server did not receive injected routing token: %q", x224)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for target server to receive X.224 CR")
	}

	_, payload, err := ws2.ReadMessage()
	if err != nil {
		t.Fatalf("read redirected payload: %v", err)
	}
	if !bytes.Equal(payload, []byte{0x00, 0x04, 0xDE, 0xAD}) {
		t.Fatalf("redirected payload = %x, want 0004dead", payload)
	}
}

func TestRDPProxy_RedirectionCertMismatchRejected(t *testing.T) {
	entryCert := generateSelfSignedCert(t, "entry-node")
	wrongCert := generateSelfSignedCert(t, "wrong-node")
	expectedCert := generateSelfSignedCert(t, "expected-node")

	targetAddr := startMockRDPTLSServer(t, wrongCert, func(conn net.Conn, _ []byte) {
		_, _ = io.Copy(io.Discard, conn)
	})
	entryAddr := startMockRDPTLSServer(t, entryCert, func(conn net.Conn, _ []byte) {
		redirPkt := buildTestRedirectionPacket(
			1,
			lbTargetNetAddress|lbTargetCertificate,
			appendU32Blob(nil, encodeUTF16LEZ(targetAddr)),
			appendU32Blob(nil, expectedCert.Certificate[0]),
		)
		_, _ = conn.Write(wrapEnhancedSecurityRedirectionTPKT(redirPkt))
		_, _ = io.Copy(io.Discard, conn)
	})

	token := "test-cert-mismatch"
	proxy := NewRDPProxy(entryAddr, nil, token, RDPOptions{
		SessionID:     "sess-cert",
		EnableCredSSP: true,
		Destination:   entryAddr,
	})
	redirCh := make(chan RDPRedirectEvent, 1)
	errCh := make(chan error, 1)
	proxy.SetOnRedirect(func(ev RDPRedirectEvent) { redirCh <- ev })
	proxy.SetOnError(func(err error) { errCh <- err })

	wsURL, err := proxy.Start()
	if err != nil {
		t.Fatalf("proxy start: %v", err)
	}
	defer proxy.Stop()

	ws1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws1: %v", err)
	}
	_ = ws1.WriteMessage(websocket.BinaryMessage, encodeTestRDCleanPathReq(entryAddr, token))
	_, _, _ = ws1.ReadMessage()
	<-redirCh
	ws1.Close()

	ws2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws2: %v", err)
	}
	defer ws2.Close()
	_ = ws2.WriteMessage(websocket.BinaryMessage, encodeTestRDCleanPathReq(entryAddr, token))

	select {
	case err := <-errCh:
		if !errors.Is(err, errRDPRedirectCertVerify) {
			t.Fatalf("error = %v, want errRDPRedirectCertVerify", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for certificate mismatch error")
	}
}

func TestRDPProxy_RedirectionNoRedirectAborts(t *testing.T) {
	entryCert := generateSelfSignedCert(t, "entry-node")
	entryAddr := startMockRDPTLSServer(t, entryCert, func(conn net.Conn, _ []byte) {
		redirPkt := buildTestRedirectionPacket(1, lbNoRedirect)
		_, _ = conn.Write(wrapEnhancedSecurityRedirectionTPKT(redirPkt))
		_, _ = io.Copy(io.Discard, conn)
	})

	token := "test-noredirect"
	proxy := NewRDPProxy(entryAddr, nil, token, RDPOptions{
		SessionID:     "sess-noredir",
		EnableCredSSP: true,
		Destination:   entryAddr,
	})
	errCh := make(chan error, 1)
	proxy.SetOnError(func(err error) { errCh <- err })

	wsURL, err := proxy.Start()
	if err != nil {
		t.Fatalf("proxy start: %v", err)
	}
	defer proxy.Stop()

	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer ws.Close()
	_ = ws.WriteMessage(websocket.BinaryMessage, encodeTestRDCleanPathReq(entryAddr, token))
	_, _, _ = ws.ReadMessage()

	select {
	case err := <-errCh:
		if !errors.Is(err, errRDPRedirectNoRedirect) {
			t.Fatalf("error = %v, want errRDPRedirectNoRedirect", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for LB_NOREDIRECT error")
	}
}

// With TLS/NLA there is no security header, so user data starts with a length
// field: the share control totalLength or the virtual channel length. Lengths
// with bit 0x0400 set must not be mistaken for SEC_REDIRECTION_PKT.
func TestRDPServerRedirectFilter_OrdinaryPDUsAreNotRedirections(t *testing.T) {
	for _, size := range []int{1023, 1024, 1032, 1500, 2047, 2048, 3100} {
		sharePDU := make([]byte, size)
		binary.LittleEndian.PutUint16(sharePDU[0:2], uint16(size))
		binary.LittleEndian.PutUint16(sharePDU[2:4], 0x0017) // PDUTYPE_DATAPDU
		binary.LittleEndian.PutUint16(sharePDU[4:6], 0x03ea)

		channelPDU := make([]byte, 8+size)
		binary.LittleEndian.PutUint32(channelPDU[0:4], uint32(size))
		binary.LittleEndian.PutUint32(channelPDU[4:8], 0x00000003) // FIRST | LAST

		for name, userData := range map[string][]byte{"share data": sharePDU, "virtual channel": channelPDU} {
			tpkt := wrapMCSSendDataIndicationTPKT(userData)
			filter := &rdpServerRedirectFilter{}
			forward, redir, err := filter.feed(tpkt)
			if err != nil || redir != nil {
				t.Errorf("%s PDU of %d bytes treated as redirection: redir=%v err=%v", name, size, redir, err)
				continue
			}
			if !bytes.Equal(forward, tpkt) {
				t.Errorf("%s PDU of %d bytes was not forwarded unchanged", name, size)
			}
		}
	}
}
