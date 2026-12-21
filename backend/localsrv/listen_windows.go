package localsrv

import (
	"context"
	"net"
	"os"
	"syscall"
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

// Without an exclusive bind, a separate IPv4 listener can take all IPv4
// traffic from a dual-stack wildcard listener on the same port.
func listenTCP(ctx context.Context, network, addr string) (net.Listener, error) {
	lc := net.ListenConfig{Control: setExclusiveAddrUse}
	return lc.Listen(ctx, network, addr)
}

func setExclusiveAddrUse(_, _ string, raw syscall.RawConn) error {
	// Winsock defines SO_EXCLUSIVEADDRUSE as (~SO_REUSEADDR).
	const soExclusiveAddrUse = ^syscall.SO_REUSEADDR
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, soExclusiveAddrUse, 1)
	}); err != nil {
		return err
	}
	return os.NewSyscallError("setsockopt SO_EXCLUSIVEADDRUSE", sockErr)
}
