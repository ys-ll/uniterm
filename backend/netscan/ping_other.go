//go:build !windows

package netscan

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

func pingOnce(ctx context.Context, ip net.IP) PingResult {
	// "udp4" selects a datagram ICMP socket, not a UDP probe. The kernel
	// may rewrite the echo ID, so match the sender and a per-request payload.
	conn, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EPROTONOSUPPORT) || runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			return systemPing(ctx, ip)
		}
		return PingResult{State: "error"}
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := conn.SetDeadline(time.Now().Add(700 * time.Millisecond)); err != nil {
		return PingResult{State: "error"}
	}
	var token [8]byte
	rand.Read(token[:])
	request := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{Seq: 1, Data: token[:]}}
	packet, err := request.Marshal(nil)
	if err != nil {
		return PingResult{State: "error"}
	}
	sent := time.Now()
	if _, err = conn.WriteTo(packet, &net.UDPAddr{IP: ip}); err != nil {
		return PingResult{State: "error"}
	}
	var buf [1500]byte
	for {
		n, addr, err := conn.ReadFrom(buf[:])
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return PingResult{State: "silent"}
			}
			return PingResult{State: "error"}
		}
		peer, ok := addr.(*net.UDPAddr)
		if !ok || !peer.IP.Equal(ip) {
			continue
		}
		msg, err := icmp.ParseMessage(1, buf[:n])
		if err != nil || msg.Type != ipv4.ICMPTypeEchoReply || msg.Code != 0 {
			continue
		}
		if echo, ok := msg.Body.(*icmp.Echo); ok && echo.Seq == 1 && bytes.Equal(echo.Data, token[:]) {
			return pingReply(float64(time.Since(sent)) / float64(time.Millisecond))
		}
	}
}

// Some systems grant ping socket access only to the installed ping utility.
func systemPing(parent context.Context, ip net.IP) PingResult {
	ctx, cancel := context.WithTimeout(parent, 700*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ping", "-n", "-c", "1", ip.String())
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err == nil {
		return ParsePingReply(string(out))
	}
	if ctx.Err() != nil {
		return PingResult{State: "silent"}
	}
	if exit, ok := err.(*exec.ExitError); ok {
		noReply := 1
		if runtime.GOOS == "darwin" || runtime.GOOS == "freebsd" {
			noReply = 2
		}
		if exit.ExitCode() == noReply {
			return PingResult{State: "silent"}
		}
	}
	return PingResult{State: "error"}
}
