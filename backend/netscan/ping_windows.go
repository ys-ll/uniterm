package netscan

import (
	"context"
	"encoding/binary"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ipHelper   = windows.NewLazySystemDLL("iphlpapi.dll")
	createICMP = ipHelper.NewProc("IcmpCreateFile")
	closeICMP  = ipHelper.NewProc("IcmpCloseHandle")
	sendEcho   = ipHelper.NewProc("IcmpSendEcho")
)

// Use the native API so an unreachable reply is never mistaken for success
// based on ping.exe's exit code or localized output.
func pingOnce(ctx context.Context, ip net.IP) PingResult {
	handle, _, _ := createICMP.Call()
	if handle == uintptr(windows.InvalidHandle) {
		return PingResult{State: "error"}
	}
	defer closeICMP.Call(handle)
	// A synchronous IcmpSendEcho already in flight finishes within its 700 ms timeout.
	if ctx.Err() != nil {
		return PingResult{State: "pending"}
	}
	var reply [16]uint64
	data := [4]byte{'p', 'i', 'n', 'g'}
	count, _, err := sendEcho.Call(handle, uintptr(binary.LittleEndian.Uint32(ip.To4())),
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0,
		uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply), 700)
	// ICMP_ECHO_REPLY starts with the IPv4 address and a DWORD status.
	status := uint32(reply[0] >> 32)
	if count == 0 {
		code, ok := err.(windows.Errno)
		if !ok {
			return PingResult{State: "error"}
		}
		status = uint32(code)
	} else if status == 0 {
		// RoundTripTime is the DWORD immediately following Status.
		return pingReply(float64(uint32(reply[1])))
	}
	switch status {
	case 11002, 11003, 11004, 11005, 11010, 11013:
		return PingResult{State: "silent"}
	}
	return PingResult{State: "error"}
}
