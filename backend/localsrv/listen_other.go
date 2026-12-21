//go:build !windows

package localsrv

import (
	"context"
	"net"
)

// listen closes the service listener on cancellation to unblock Accept.
// Callers that manage Close themselves use listenTCP directly.
func listen(ctx context.Context, addr string) (net.Listener, error) {
	ln, err := listenTCP(ctx, "tcp", addr)
	if err == nil {
		context.AfterFunc(ctx, func() { _ = ln.Close() })
	}
	return ln, err
}

func listenUDP(addr string) (net.PacketConn, error) {
	return net.ListenPacket("udp", addr)
}

func listenTCP(ctx context.Context, network, addr string) (net.Listener, error) {
	var lc net.ListenConfig
	return lc.Listen(ctx, network, addr)
}
