package session

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// buildX224ConnectionRequest must produce the frame layout the proxy's own
// helpers (rewriteX224SslOnly / parseX224SelectedProtocol) expect — the probe
// runs the same negotiation the session will.
func TestBuildX224ConnectionRequestLayout(t *testing.T) {
	pdu := buildX224ConnectionRequest(x224ProtoHybrid)
	if len(pdu) != 19 {
		t.Fatalf("expected 19-byte X.224 request, got %d", len(pdu))
	}
	if pdu[0] != 3 || pdu[4] != 14 || pdu[5] != 0xE0 || pdu[11] != 0x01 || pdu[13] != 8 {
		t.Fatalf("unexpected request layout: %v", pdu)
	}
	if got := binary.LittleEndian.Uint32(pdu[15:19]); got != x224ProtoHybrid {
		t.Fatalf("expected HYBRID requestedProtocols, got 0x%x", got)
	}
	// rewriteX224SslOnly only fires on frames >= 20 bytes (real client
	// requests carry more variable part), so it does not apply to the
	// synthesized 19-byte probe request.
}

// vncAuthResponse: deterministic 16-byte response keyed by the first 8
// password chars (VNC passwords are 8-char truncated).
func TestVncAuthResponse(t *testing.T) {
	challenge := make([]byte, 16)
	a := vncAuthResponse("longpassword", challenge)
	b := vncAuthResponse("longpass", challenge)
	if !bytes.Equal(a, b) {
		t.Fatalf("passwords sharing the first 8 chars must match")
	}
	if len(a) != 16 {
		t.Fatalf("expected 16-byte response, got %d", len(a))
	}
	c := vncAuthResponse("otherpass", challenge)
	if bytes.Equal(a, c) {
		t.Fatalf("different passwords must produce different responses")
	}
}

// Verify the probe's result using the same security list as the macOS
// report (#1701), without confusing reachability with credential validation.
func TestVNCProbeAppleAccountAuth(t *testing.T) {
	for _, tt := range []struct {
		name   string
		banner string
		offer  []byte
		pick   byte
		want   string
		failed bool
	}{
		{"Apple banner", "RFB 003.889\n", []byte{30, 33, 36, 35}, 0, "verify sign-in", false},
		{"Apple on 3.7", "RFB 003.007\n", []byte{30}, 0, "verify sign-in", false},
		{"unsupported only", "RFB 003.008\n", []byte{33, 36, 35}, 0, "offers no supported security type", true},
		{"standard None on 3.7", "RFB 003.007\n", []byte{30, 1}, 1, "no authentication required", false},
		{"standard password on 3.8", "RFB 003.008\n", []byte{30, 2}, 2, "password accepted", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			const password = "test-pass"
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			serverDone := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					serverDone <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				serverDone <- func() error {
					if _, err := io.WriteString(conn, tt.banner); err != nil {
						return err
					}
					reply := make([]byte, 12)
					if _, err := io.ReadFull(conn, reply); err != nil {
						return err
					}
					wantReply := tt.banner
					if tt.banner == "RFB 003.889\n" {
						wantReply = "RFB 003.008\n"
					}
					if string(reply) != wantReply {
						return fmt.Errorf("version reply = %q, want %q", reply, wantReply)
					}
					if _, err := conn.Write(append([]byte{byte(len(tt.offer))}, tt.offer...)); err != nil {
						return err
					}
					pick, err := readU8(conn)
					if tt.pick == 0 && err == io.EOF {
						return nil
					}
					if err != nil || pick != tt.pick {
						return fmt.Errorf("selected type = %d, err = %v; want %d", pick, err, tt.pick)
					}
					if pick != 2 {
						return nil
					}
					challenge := make([]byte, 16)
					if _, err := conn.Write(challenge); err != nil {
						return err
					}
					response := make([]byte, 16)
					if _, err := io.ReadFull(conn, response); err != nil {
						return err
					}
					if !bytes.Equal(response, vncAuthResponse(password, challenge)) {
						return fmt.Errorf("incorrect password challenge response")
					}
					return binary.Write(conn, binary.BigEndian, uint32(0))
				}()
			}()
			host, portText, _ := net.SplitHostPort(listener.Addr().String())
			port, _ := strconv.Atoi(portText)
			desc, err := probeVNC(ConnectionConfig{Host: host, Port: port, Password: password})
			if tt.failed {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("err = %v, want %q", err, tt.want)
				}
			} else if err != nil || !strings.Contains(desc, tt.want) {
				t.Fatalf("desc = %q, err = %v, want %q", desc, err, tt.want)
			}
			if err := <-serverDone; err != nil {
				t.Fatal(err)
			}
		})
	}
}

// SpiceLinkMess must be encoded exactly as the wire format specifies so the
// probe keeps interop with real servers.
func TestSpiceLinkMessEncoding(t *testing.T) {
	msg := spiceProbeLinkMess()
	if string(msg[0:4]) != "REDQ" {
		t.Fatalf("bad magic: %q", msg[0:4])
	}
	if binary.LittleEndian.Uint32(msg[4:8]) != 2 || binary.LittleEndian.Uint32(msg[8:12]) != 2 {
		t.Fatalf("expected protocol version 2.2")
	}
	if binary.LittleEndian.Uint32(msg[12:16]) != 18 {
		t.Fatalf("size must cover the 14-byte body plus one cap word, got %d", binary.LittleEndian.Uint32(msg[12:16]))
	}
	if msg[20] != spiceChannelMain {
		t.Fatalf("channel_type must be main(1)")
	}
}

// ProbeConnection must route the four desktop types to their desktop probes
// (closed-port dial errors name the protocol), not the unsupported default.
func TestDesktopProbeDispatchMentionsType(t *testing.T) {
	for _, typ := range []string{"rdp", "vnc", "spice", "x11-desktop"} {
		t.Run(typ, func(t *testing.T) {
			config := ConnectionConfig{Type: typ, Host: "127.0.0.1", Port: 1}
			_, err := ProbeConnection(config)
			if err == nil {
				t.Fatalf("expected error probing closed port")
			}
			if strings.Contains(err.Error(), "does not support connection testing") {
				t.Fatalf("type %q was not dispatched to a desktop probe: %v", typ, err)
			}
			if !strings.Contains(err.Error(), typ) {
				t.Fatalf("error should mention the probed type %q, got: %v", typ, err)
			}
		})
	}
}
