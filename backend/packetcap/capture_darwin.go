//go:build darwin

package packetcap

import (
	"context"
	"fmt"
	"net"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// captureElevated is the non-root path on macOS: it reuses the single resident
// elevated daemon (osascript admin helper, prompted once per app run) which owns
// the /dev/bpf raw device and streams packets back over a pipe. See
// daemon_darwin.go for the persist-privilege design.
func captureElevated(ctx context.Context, cfg CaptureConfig, onPacket func(*Packet)) error {
	return darwinDaemonCapture(ctx, cfg, onPacket)
}

// platformCapture implements the macOS Berkeley Packet Filter (/dev/bpf) raw
// capture. It opens a BPF device, binds it to the selected interface, enables
// promiscuous + immediate mode, and parses the BPF record stream into L2 frames
// (Ethernet header included) that it delivers to onPacket.
func platformCapture(ctx context.Context, cfg CaptureConfig, onPacket func([]byte)) error {
	iface, err := net.InterfaceByName(cfg.InterfaceName)
	if err != nil {
		iface, err = darwinIfaceByIP(cfg.InterfaceIP)
	}
	if err != nil {
		return fmt.Errorf("找不到网卡 %q：%v", cfg.InterfaceIP, err)
	}

	fd, err := darwinOpenBPF()
	if err != nil {
		return fmt.Errorf("打开 /dev/bpf 失败: %v", err)
	}
	defer unix.Close(fd)

	// Bump the kernel buffer so bursts don't drop records on a busy interface.
	const buflen = 1 << 20
	_ = unix.IoctlSetPointerInt(fd, unix.BIOCSBLEN, buflen)

	// Bind to the selected interface via BIOSETIF (ifreq containing the name).
	if err := darwinSetIf(fd, iface.Name); err != nil {
		return fmt.Errorf("绑定网卡 %s 失败: %v", iface.Name, err)
	}

	// Promiscuous mode.
	_ = unix.IoctlSetPointerInt(fd, unix.BIOCPROMISC, 1)
	// Deliver a packet as soon as it arrives (low latency).
	_ = unix.IoctlSetPointerInt(fd, unix.BIOCIMMEDIATE, 1)

	// Query the interface's data-link type. macOS BPF hands back each interface
	// in its native L2 encoding: most physical edges (Ethernet en0, Wi-Fi tunnel)
	// as well as utun*/lo0 come back with DLT_NULL — a 4-byte address-family
	// header and NO MAC header. darwinNormalizeFrame uses this to strip those
	// non-Ethernet link-layer bytes, otherwise ParseFrame reads garbage and
	// every packet is dropped.
	dlt, _ := unix.IoctlGetInt(fd, unix.BIOCGDLT)

	// read() must be given a buffer at least as large as the kernel BPF buffer
	// (bd_bufsize); a smaller one fails with EINVAL on macOS. BIOCSBLEN above
	// may have been rejected, so ask the kernel for the effective size and size
	// our reads accordingly.
	rdlen, err := unix.IoctlGetInt(fd, unix.BIOCGBLEN)
	if err != nil || rdlen <= 0 {
		rdlen = buflen
	}
	buf := make([]byte, rdlen)

	var readerr error
	for {
		select {
		case <-ctx.Done():
			return errStopped
		default:
		}
		n, err := unix.Read(fd, buf)
		if err != nil {
			if err == unix.EINTR {
				continue
			}
			readerr = err
			break
		}
		if n <= 0 {
			continue
		}
		darwinEmitBPFRecords(buf[:n], dlt, onPacket)
	}
	if readerr != nil {
		return fmt.Errorf("读取 bpf 失败: %v", readerr)
	}
	return errStopped
}

// darwinOpenBPF opens the first available /dev/bpfN device (N = 0..7).
func darwinOpenBPF() (int, error) {
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("/dev/bpf%d", i)
		fd, err := unix.Open(name, unix.O_RDWR, 0)
		if err == nil {
			return fd, nil
		}
		if !os.IsNotExist(err) {
			continue // busy; try the next one
		}
	}
	return -1, fmt.Errorf("没有可用的 /dev/bpf 设备（可能需要 root 权限）")
}

// darwinSetIf issues BIOSETIF, passing the interface name in an ifreq buffer.
func darwinSetIf(fd int, name string) error {
	if len(name) >= 16 {
		name = name[:15]
	}
	// struct ifreq { char ifr_name[16]; ... } — the kernel only reads ifr_name
	// for BIOSETIF, so a 16-byte NUL-padded name buffer is sufficient.
	var buf [16]byte
	copy(buf[:], name)
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(unix.BIOCSETIF), uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return errno
	}
	return nil
}

// darwinBPFHdrMin is the size of struct bpf_hdr without alignment padding on
// this platform: timeval32 (8) + bh_caplen (4) + bh_datalen (4) + bh_hdrlen (2)
// = 18 bytes. The kernel may set bh_hdrlen to 18 or 20 depending on the
// interface so the payload starts 4-byte aligned (Ethernet/14-byte L2 → 18,
// DLT_NULL/PPP/4-byte L2 → 20). Always take the actual size from bh_hdrlen.
const darwinBPFHdrMin = 18

// darwinEmitBPFRecords walks the BPF record stream, extracting each frame (data
// region after a struct bpf_hdr) and passing it to onPacket. Records are
// word-aligned: the next header starts at align4(hdrlen + caplen) past the
// current header. dlt is the interface's data-link type read via BIOCGDLT; it is
// used to strip non-Ethernet link-layer headers (e.g. DLT_NULL) so the decoder
// sees the underlying IP datagram.
func darwinEmitBPFRecords(data []byte, dlt int, onPacket func([]byte)) {
	off := 0
	for off+darwinBPFHdrMin <= len(data) {
		// struct bpf_hdr on 64-bit macOS: <net/bpf.h> defines BPF_TIMEVAL as
		// timeval32 under __LP64__, so the layout is
		//   bh_tstamp (2x u32, 8B) | bh_caplen u32 @8 | bh_datalen u32 @12 |
		//   bh_hdrlen u16 @16
		// followed by 0 or 2 bytes of padding; bh_hdrlen (18 or 20) covers the
		// padding and is the only reliable way to find the frame start.
		// (Assuming a 64-bit timeval here made caplen/hdrlen read garbage,
		// which dropped every packet.)
		hlen := int(uint16(data[off+16]) | uint16(data[off+17])<<8)
		caplen := le32(data, off+8)
		if hlen < darwinBPFHdrMin || hlen > 64 {
			return // corrupt header; stop
		}
		start := off + hlen
		end := start + caplen
		if end > len(data) {
			return // truncated final record
		}
		frame := make([]byte, caplen)
		copy(frame, data[start:end])
		onPacket(darwinNormalizeFrame(dlt, frame))
		off += wordAlign(hlen + caplen)
		if off >= len(data) {
			break
		}
	}
}

// darwinNormalizeFrame drops the link-layer header for interfaces whose data-link
// type is not Ethernet so ParseFrame can classify the inner datagram. On macOS
// most physical and virtual interfaces (lo0, utun*, and typically en0 as well)
// report DLT_NULL / DLT_LOOP: a 4-byte address-family followed by the IP
// datagram. DLT_RAW is already a bare IP datagram. Ethernet (DLT_EN10MB) and
// anything unrecognised pass through untouched. Returns a fresh slice when any
// bytes are dropped so callers may retain it.
func darwinNormalizeFrame(dlt int, frame []byte) []byte {
	switch dlt {
	case unix.DLT_NULL, unix.DLT_LOOP:
		// 4-byte AF header followed by the IP datagram. macOS writes the AF
		// family in host byte order; we discard it entirely so endianness is
		// irrelevant.
		if len(frame) > 4 {
			out := make([]byte, len(frame)-4)
			copy(out, frame[4:])
			return out
		}
		return nil
	case unix.DLT_RAW:
		return frame
	case unix.DLT_PPP:
		// 4-byte PPP header: address/control (0xff 0x03) followed by the
		// 2-byte protocol (0x0021 IPv4 / 0x0057 IPv6). Some links hand back
		// just the protocol field, so strip 2 bytes in that case.
		if len(frame) >= 4 && frame[0] == 0xff && frame[1] == 0x03 {
			return frame[4:]
		}
		if len(frame) >= 2 && frame[0] == 0x00 && (frame[1] == 0x21 || frame[1] == 0x57) {
			return frame[2:]
		}
		return frame
	default:
		return frame
	}
}

// le32 reads a little-endian uint32 at b[i:i+4].
func le32(b []byte, i int) int {
	return int(b[i]) | int(b[i+1])<<8 | int(b[i+2])<<16 | int(b[i+3])<<24
}

// wordAlign rounds x up to the next 4-byte (word) boundary, matching BPF_WORDALIGN.
func wordAlign(x int) int {
	return (x + 3) &^ 3
}

func darwinIfaceByIP(ip string) (*net.Interface, error) {
	target := net.ParseIP(ip)
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, ifc := range ifaces {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.Equal(target) {
				c := ifc
				return &c, nil
			}
		}
	}
	return nil, fmt.Errorf("no interface with IP %s", ip)
}
