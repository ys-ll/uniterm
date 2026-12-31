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
	"encoding/json"
	"io"
	"math/big"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func selfSignedTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{der},
			PrivateKey:  priv,
		}},
	}
}

func startMockRFBServer(t *testing.T, handler func(net.Conn)) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				handler(conn)
			}(c)
		}
	}()
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return host, port
}

func writeRFBReason(w io.Writer, msg string) {
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(msg)))
	_, _ = w.Write(hdr[:])
	_, _ = w.Write([]byte(msg))
}

func TestVNCHandshakeVeNCryptX509Subtypes(t *testing.T) {
	tlsCfg := selfSignedTLSConfig(t)
	challenge := []byte("0123456789abcdef")

	cases := []struct {
		name     string
		subtype  uint32
		user     string
		password string
		wantAuth bool
	}{
		{"X509None", vencryptX509None, "", "", false},
		{"X509Vnc", vencryptX509Vnc, "", "secret12", true},
		{"X509Plain", vencryptX509Plain, "alice", "s3cret!", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, port := startMockRFBServer(t, func(c net.Conn) {
				_, _ = c.Write([]byte("RFB 003.008\n"))
				buf := make([]byte, 12)
				if _, err := io.ReadFull(c, buf); err != nil {
					return
				}
				// Offer VeNCrypt (19) only.
				_, _ = c.Write([]byte{1, rfbSecVeNCrypt})
				choice := make([]byte, 1)
				if _, err := io.ReadFull(c, choice); err != nil || choice[0] != rfbSecVeNCrypt {
					return
				}
				// VeNCrypt 0.2 negotiation.
				_, _ = c.Write([]byte{0, 2})
				cver := make([]byte, 2)
				if _, err := io.ReadFull(c, cver); err != nil {
					return
				}
				_, _ = c.Write([]byte{0}) // version accepted
				// Send 1 subtype.
				var stMsg [5]byte
				stMsg[0] = 1
				binary.BigEndian.PutUint32(stMsg[1:5], tc.subtype)
				_, _ = c.Write(stMsg[:])
				chosen := make([]byte, 4)
				if _, err := io.ReadFull(c, chosen); err != nil || binary.BigEndian.Uint32(chosen) != tc.subtype {
					return
				}
				// Ack = 1 -> upgrade to TLS.
				_, _ = c.Write([]byte{1})
				tlsConn := tls.Server(c, tlsCfg)
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				switch tc.subtype {
				case vencryptX509None:
					_, _ = tlsConn.Write([]byte{0, 0, 0, 0})
				case vencryptX509Vnc:
					_, _ = tlsConn.Write(challenge)
					resp := make([]byte, 16)
					if _, err := io.ReadFull(tlsConn, resp); err != nil {
						return
					}
					if bytes.Equal(resp, vncAuthResponse(tc.password, challenge)) {
						_, _ = tlsConn.Write([]byte{0, 0, 0, 0})
					} else {
						_, _ = tlsConn.Write([]byte{0, 0, 0, 1})
						writeRFBReason(tlsConn, "Invalid VNC password")
					}
				case vencryptX509Plain:
					hdr := make([]byte, 8)
					if _, err := io.ReadFull(tlsConn, hdr); err != nil {
						return
					}
					uLen := binary.BigEndian.Uint32(hdr[0:4])
					pLen := binary.BigEndian.Uint32(hdr[4:8])
					uBuf := make([]byte, uLen)
					pBuf := make([]byte, pLen)
					if _, err := io.ReadFull(tlsConn, uBuf); err != nil {
						return
					}
					if _, err := io.ReadFull(tlsConn, pBuf); err != nil {
						return
					}
					if string(uBuf) == tc.user && string(pBuf) == tc.password {
						_, _ = tlsConn.Write([]byte{0, 0, 0, 0})
					} else {
						_, _ = tlsConn.Write([]byte{0, 0, 0, 1})
						writeRFBReason(tlsConn, "Invalid username or password")
					}
				}
			})

			// 1. SkipVerify=true should succeed.
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			res, err := performVNCHandshake(conn, VNCHandshakeOptions{
				Host:       host,
				User:       tc.user,
				Password:   tc.password,
				Security:   "tls",
				SkipVerify: true,
			})
			if err != nil {
				t.Fatalf("expected handshake success, got: %v", err)
			}
			if !res.TLS || res.VeNCryptSubType != tc.subtype || res.Authenticated != tc.wantAuth {
				t.Fatalf("unexpected result: %+v", res)
			}

			// 2. SkipVerify=false against self-signed cert should fail with hint.
			conn2, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn2.Close()
			_, err = performVNCHandshake(conn2, VNCHandshakeOptions{
				Host:       host,
				User:       tc.user,
				Password:   tc.password,
				Security:   "tls",
				SkipVerify: false,
			})
			if err == nil || !strings.Contains(err.Error(), "Skip certificate verification") {
				t.Fatalf("expected cert verification hint, got: %v", err)
			}
		})
	}
}

func TestVNCHandshakeSecurityPolicyAndDiagnostics(t *testing.T) {
	t.Run("tls_required_rejected_on_plaintext_server", func(t *testing.T) {
		host, port := startMockRFBServer(t, func(c net.Conn) {
			_, _ = c.Write([]byte("RFB 003.008\n"))
			buf := make([]byte, 12)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte{2, rfbSecNone, rfbSecVncAuth})
		})
		conn, _ := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
		defer conn.Close()
		_, err := performVNCHandshake(conn, VNCHandshakeOptions{Security: "tls"})
		if err == nil || !strings.Contains(err.Error(), "does not offer VeNCrypt") || !strings.Contains(err.Error(), "VncAuth (2)") {
			t.Fatalf("expected TLS diagnostic with offered types, got: %v", err)
		}
	})

	t.Run("rfb38_security_result_reason_surfaced", func(t *testing.T) {
		host, port := startMockRFBServer(t, func(c net.Conn) {
			_, _ = c.Write([]byte("RFB 003.008\n"))
			buf := make([]byte, 12)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte{1, rfbSecVncAuth})
			choice := make([]byte, 1)
			_, _ = io.ReadFull(c, choice)
			_, _ = c.Write(make([]byte, 16))
			resp := make([]byte, 16)
			_, _ = io.ReadFull(c, resp)
			_, _ = c.Write([]byte{0, 0, 0, 1})
			writeRFBReason(c, "Too many authentication failures")
		})
		conn, _ := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
		defer conn.Close()
		_, err := performVNCHandshake(conn, VNCHandshakeOptions{Password: "wrong"})
		if err == nil || !strings.Contains(err.Error(), "Too many authentication failures") {
			t.Fatalf("expected RFB 3.8 reason string, got: %v", err)
		}
	})

	t.Run("rfb33_legacy_none_and_tls_rejection", func(t *testing.T) {
		host, port := startMockRFBServer(t, func(c net.Conn) {
			_, _ = c.Write([]byte("RFB 003.003\n"))
			buf := make([]byte, 12)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte{0, 0, 0, 1}) // None
		})
		conn, _ := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
		defer conn.Close()
		res, err := performVNCHandshake(conn, VNCHandshakeOptions{Security: "auto"})
		if err != nil || res.SecurityType != rfbSecNone || res.NegotiatedMinor != 3 {
			t.Fatalf("expected RFB 3.3 None success, got res=%+v err=%v", res, err)
		}

		conn2, _ := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
		defer conn2.Close()
		_, err = performVNCHandshake(conn2, VNCHandshakeOptions{Security: "tls"})
		if err == nil || !strings.Contains(err.Error(), "TLS is required") {
			t.Fatalf("expected TLS rejection on RFB 3.3, got: %v", err)
		}
	})

	t.Run("repeater_mode_ii_preamble", func(t *testing.T) {
		gotRepeater := make(chan string, 1)
		host, port := startMockRFBServer(t, func(c net.Conn) {
			_, _ = c.Write([]byte("RFB 000.000\n"))
			pkt := make([]byte, 250)
			if _, err := io.ReadFull(c, pkt); err != nil {
				return
			}
			gotRepeater <- string(bytes.TrimRight(pkt, "\x00"))
			_, _ = c.Write([]byte("RFB 003.008\n"))
			buf := make([]byte, 12)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte{1, rfbSecNone})
			choice := make([]byte, 1)
			_, _ = io.ReadFull(c, choice)
			_, _ = c.Write([]byte{0, 0, 0, 0})
		})
		conn, _ := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
		defer conn.Close()
		if _, err := performVNCHandshake(conn, VNCHandshakeOptions{RepeaterID: "host-42"}); err != nil {
			t.Fatalf("repeater handshake failed: %v", err)
		}
		if got := <-gotRepeater; got != "ID:host-42" {
			t.Fatalf("repeater packet = %q, want ID:host-42", got)
		}
	})

	t.Run("passthrough_tight_16", func(t *testing.T) {
		host, port := startMockRFBServer(t, func(c net.Conn) {
			_, _ = c.Write([]byte("RFB 003.008\n"))
			buf := make([]byte, 12)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte{1, rfbSecTight})
		})
		conn, _ := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
		defer conn.Close()
		res, err := performVNCHandshake(conn, VNCHandshakeOptions{AllowPassthrough: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Passthrough || res.SecurityType != rfbSecTight || len(res.PassthroughTypes) != 1 || res.PassthroughTypes[0] != rfbSecTight {
			t.Fatalf("unexpected passthrough result: %+v", res)
		}
	})
}

func TestVNCProxyEndToEndVeNCryptTLSAndDiagnostics(t *testing.T) {
	tlsCfg := selfSignedTLSConfig(t)
	challenge := []byte("fedcba9876543210")
	const secret = "vncpass!"

	host, port := startMockRFBServer(t, func(c net.Conn) {
		_, _ = c.Write([]byte("RFB 003.008\n"))
		buf := make([]byte, 12)
		if _, err := io.ReadFull(c, buf); err != nil {
			return
		}
		_, _ = c.Write([]byte{1, rfbSecVeNCrypt})
		choice := make([]byte, 1)
		if _, err := io.ReadFull(c, choice); err != nil {
			return
		}
		_, _ = c.Write([]byte{0, 2})
		cver := make([]byte, 2)
		if _, err := io.ReadFull(c, cver); err != nil {
			return
		}
		_, _ = c.Write([]byte{0})
		var stMsg [5]byte
		stMsg[0] = 1
		binary.BigEndian.PutUint32(stMsg[1:5], vencryptX509Vnc)
		_, _ = c.Write(stMsg[:])
		chosen := make([]byte, 4)
		if _, err := io.ReadFull(c, chosen); err != nil {
			return
		}
		_, _ = c.Write([]byte{1})
		tlsConn := tls.Server(c, tlsCfg)
		if err := tlsConn.Handshake(); err != nil {
			return
		}
		_, _ = tlsConn.Write(challenge)
		resp := make([]byte, 16)
		if _, err := io.ReadFull(tlsConn, resp); err != nil {
			return
		}
		if !bytes.Equal(resp, vncAuthResponse(secret, challenge)) {
			_, _ = tlsConn.Write([]byte{0, 0, 0, 1})
			writeRFBReason(tlsConn, "Bad VNC password")
			return
		}
		_, _ = tlsConn.Write([]byte{0, 0, 0, 0})
		// Expect ClientInit (1 byte) over TLS and echo back a ServerInit marker.
		ci := make([]byte, 1)
		if _, err := io.ReadFull(tlsConn, ci); err != nil {
			return
		}
		_, _ = tlsConn.Write([]byte("OK-SERVER-INIT"))
	})

	// 1. Full VeNCrypt TLS relay via VNCProxy -> local WebSocket client.
	proxy := NewVNCProxy(net.JoinHostPort(host, strconv.Itoa(port)), nil, VNCHandshakeOptions{
		Host:             host,
		Password:         secret,
		Security:         "tls",
		SkipVerify:       true,
		AllowPassthrough: true,
	})
	wsURL, err := proxy.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Stop()

	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	// Local RFB 3.8 + None (1) handshake with VNCProxy.
	_, banner, err := ws.ReadMessage()
	if err != nil || string(banner) != "RFB 003.008\n" {
		t.Fatalf("local banner = %q, err=%v", banner, err)
	}
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("RFB 003.008\n")); err != nil {
		t.Fatal(err)
	}
	_, typesMsg, err := ws.ReadMessage()
	if err != nil || !bytes.Equal(typesMsg, []byte{1, rfbSecNone}) {
		t.Fatalf("local security types = %v, err=%v", typesMsg, err)
	}
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte{rfbSecNone}); err != nil {
		t.Fatal(err)
	}
	_, secRes, err := ws.ReadMessage()
	if err != nil || !bytes.Equal(secRes, []byte{0, 0, 0, 0}) {
		t.Fatalf("local security result = %v, err=%v", secRes, err)
	}
	// Send ClientInit and verify TLS-encrypted relay round-trip.
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte{1}); err != nil {
		t.Fatal(err)
	}
	_, payload, err := ws.ReadMessage()
	if err != nil || string(payload) != "OK-SERVER-INIT" {
		t.Fatalf("relayed payload = %q, err=%v", payload, err)
	}

	// 2. Verify probeVNC succeeds against the same VeNCrypt X509Vnc server.
	desc, err := probeVNC(ConnectionConfig{
		Type:          "vnc",
		Host:          host,
		Port:          port,
		Password:      secret,
		VncSecurity:   "tls",
		VncSkipVerify: true,
	})
	if err != nil || !strings.Contains(desc, "X509Vnc") {
		t.Fatalf("probeVNC desc=%q err=%v", desc, err)
	}

	// 3. Verify VNCProxy surfaces diagnostic error callback on wrong password.
	errCh := make(chan string, 1)
	badProxy := NewVNCProxy(net.JoinHostPort(host, strconv.Itoa(port)), nil, VNCHandshakeOptions{
		Host:             host,
		Password:         "wrongpw",
		Security:         "tls",
		SkipVerify:       true,
		AllowPassthrough: true,
	})
	badProxy.SetOnError(func(msg string) {
		select {
		case errCh <- msg:
		default:
		}
	})
	badURL, err := badProxy.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer badProxy.Stop()

	badWS, _, err := websocket.DefaultDialer.Dial(badURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer badWS.Close()
	_, _, readErr := badWS.ReadMessage()
	if readErr == nil {
		t.Fatal("expected websocket close on auth failure")
	}
	select {
	case msg := <-errCh:
		if !strings.Contains(msg, "Bad VNC password") {
			t.Fatalf("diagnostic error = %q, want 'Bad VNC password'", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for VNCProxy diagnostic error callback")
	}
}

func TestVNCExtendedConfigJSONRoundTrip(t *testing.T) {
	q := 0
	c := 0
	orig := ConnectionConfig{
		Type:             "vnc",
		Host:             "10.0.0.1",
		Port:             5901,
		VncSecurity:      "tls",
		VncSkipVerify:    true,
		VncAuthType:      "plain",
		VncQuality:       &q,
		VncCompression:   &c,
		VncEncoding:      "zrle",
		VncResizeSession: true,
	}
	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	var loaded ConnectionConfig
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.VncSecurity != "tls" || !loaded.VncSkipVerify || loaded.VncAuthType != "plain" ||
		loaded.VncEncoding != "zrle" || !loaded.VncResizeSession {
		t.Fatalf("VNC config fields lost: %+v", loaded)
	}
	if loaded.VncQuality == nil || *loaded.VncQuality != 0 || loaded.VncCompression == nil || *loaded.VncCompression != 0 {
		t.Fatalf("zero quality/compression lost: q=%v c=%v", loaded.VncQuality, loaded.VncCompression)
	}
}
