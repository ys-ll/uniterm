package packetcap

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ys-ll/uniterm/backend/session"
	"golang.org/x/crypto/ssh"
)

// remoteDialConfig converts a ResolvedSSH into a session.ConnectionConfig for
// DialSSHClient. remote_capture.go owns the mapping so the app layer can hand
// us a plain resolved struct instead of reaching into the session package.
func remoteDialConfig(r *ResolvedSSH) session.ConnectionConfig {
	return session.ConnectionConfig{
		Host:       r.Host,
		Port:       r.Port,
		User:       r.User,
		Password:   r.Password,
		AuthType:   r.AuthType,
		KeyPath:    r.KeyPath,
		KeyContent: r.KeyContent,
		IdentityId: r.IdentityID,
	}
}

var remoteStopGrace = 500 * time.Millisecond

// remoteTcpdumpCommand builds the remote shell command that runs tcpdump over
// SSH. It excludes the capture session's own SSH 4-tuple (via $SSH_CONNECTION,
// falling back to the SSH port) to prevent a self-capturing positive feedback
// loop where every captured packet sent over SSH generates another SSH packet
// that tcpdump immediately captures again. Using `exec` replaces the shell
// process with tcpdump so SIGINT / channel closure terminates tcpdump directly.
//
// An optional filter expression (already rendered from the parsed UI filter)
// is pushed down to tcpdump so non-matching traffic never crosses SSH. It is
// combined with the self-exclusion through a shell variable so the user
// expression stays a single pre-quoted prefix next to the dynamic exclusion.
func remoteTcpdumpCommand(iface string, sshPort int, filterBPF ...string) string {
	if iface == "" {
		iface = "any"
	}
	if sshPort <= 0 {
		sshPort = 22
	}
	prefix := ""
	if len(filterBPF) > 0 && filterBPF[0] != "" {
		prefix = "(" + filterBPF[0] + ") and "
	}
	quotedIface := shellQuote(iface)
	return fmt.Sprintf(
		`set -- $SSH_CONNECTION; if [ $# -ge 4 ]; then c=${1%%%%%%*}; s=${3%%%%%%*}; self="not (host $c and port $2 and host $s and port $4)"; else self="not port %d"; fi; exec tcpdump -i %s -s 0 -U -w - %s"$self"`,
		sshPort, quotedIface, shellQuote(prefix),
	)
}

// remoteCapture connects to the remote Linux/macOS host over SSH and runs
// tcpdump, streaming raw pcap records (tcpdump -w -) back over stdout. Each
// captured frame is fed through the shared onPacket pipeline (parse + filter +
// emit), so remote traffic looks identical to local to the frontend.
//
// The SSH dial is non-interactive (session.DialSSHClient): no credential prompt
// appears here — the app layer already injected resolved credentials via
// SSHConfig (including any one-time password from the UI dialog).
func remoteCapture(ctx context.Context, cfg CaptureConfig, onPacket func(*Packet)) error {
	if cfg.SSHConfig == nil {
		return fmt.Errorf("remote capture: missing resolved SSH config")
	}
	if cfg.SSHConfig.Host == "" {
		return fmt.Errorf("remote capture: missing remote host")
	}

	client, err := session.DialSSHClient(remoteDialConfig(cfg.SSHConfig))
	if err != nil {
		return fmt.Errorf("remote ssh dial: %w", err)
	}
	defer client.Close()

	if ctx.Err() != nil {
		return errStopped
	}

	sess, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("remote ssh session: %w", err)
	}
	defer sess.Close()

	// tcpdump writes the raw pcap stream to stdout with -U (unbuffered: each
	// captured packet is flushed immediately, keeping the stream near-real-time
	// instead of buffering many packets in kernel/stdio).
	command := remoteTcpdumpCommand(cfg.RemoteIface, cfg.SSHConfig.Port, ParseFilter(cfg.Filter).BPF())
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return fmt.Errorf("remote stdout pipe: %w", err)
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		return fmt.Errorf("remote stderr pipe: %w", err)
	}
	if err := sess.Start(command); err != nil {
		return fmt.Errorf("remote capture start: %w", err)
	}

	// Watch ctx cancellation so Stop() immediately interrupts blocking stdout
	// reads and terminates remote tcpdump. First send SIGINT for a clean exit;
	// if tcpdump/sshd does not exit within grace, force-close the session and
	// SSH client so neither io.ReadFull nor sess.Wait can hang.
	grace := remoteStopGrace
	stopDone := make(chan struct{})
	watcherDone := make(chan struct{})
	defer func() {
		close(stopDone)
		<-watcherDone
	}()
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			_ = sess.Signal(ssh.SIGINT)
			timer := time.NewTimer(grace)
			defer timer.Stop()
			select {
			case <-stopDone:
			case <-timer.C:
				_ = sess.Close()
				_ = client.Close()
			}
		case <-stopDone:
		}
	}()

	// Surface tcpdump's stderr (e.g. "Operation not permitted", "no suitable
	// device") to the frontend as a friendly error, and to a terminal log.
	errCh := make(chan error, 1)
	go func() {
		b, _ := io.ReadAll(stderr)
		if len(bytes.TrimSpace(b)) > 0 {
			errCh <- fmt.Errorf("remote tcpdump: %s", strings.TrimSpace(string(b)))
			return
		}
		errCh <- nil
	}()

	// Drain the pcap stream and hand every frame to the shared pipeline. Runs
	// until ctx is cancelled (Stop) or tcpdump exits.
	streamErr := streamPcap(ctx, stdout, onPacket)

	// Tell tcpdump to stop cleanly, then reap the process with a bounded wait
	// so no orphan remains and shutdown can never hang indefinitely.
	_ = sess.Signal(ssh.SIGINT)
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- sess.Wait()
	}()
	select {
	case <-waitDone:
	case <-time.After(grace):
		_ = sess.Close()
		_ = client.Close()
		<-waitDone
	}

	if ctx.Err() != nil {
		// User cancelled: a stream error during shutdown is expected.
		return errStopped
	}

	select {
	case se := <-errCh:
		if se != nil {
			if streamErr == nil {
				streamErr = se
			} else {
				// Attach stderr detail to the stream error.
				streamErr = fmt.Errorf("%v; %w", se, streamErr)
			}
		}
	case <-time.After(200 * time.Millisecond):
	}

	if streamErr != nil {
		return streamErr
	}
	return errStopped
}

// streamPcap reads a pcap byte stream from r and calls onPacket for every frame
// with its capture timestamp. Returns nil on success, the pcap read error on
// failure, or errStopped if ctx is cancelled.
func streamPcap(ctx context.Context, r io.Reader, onPacket func(*Packet)) error {
	br := bufio.NewReaderSize(r, 1<<16)

	// pcap global header: 24 bytes. Magic 0xa1b2c3d4 (linktype at offset 20).
	var gh [24]byte
	if _, err := io.ReadFull(br, gh[:]); err != nil {
		if ctx.Err() != nil {
			return errStopped
		}
		return fmt.Errorf("remote pcap global header: %w", err)
	}
	// Endianness: little-endian magic (d4 c3 b2 a1) is the common case; check
	// the byte order so linktype/timestamps parse correctly on all hosts.
	bo := binary.ByteOrder(binary.LittleEndian)
	if bytes.Equal(gh[0:4], []byte{0xa1, 0xb2, 0xc3, 0xd4}) {
		bo = binary.BigEndian
	}
	snaplen := bo.Uint32(gh[16:20])
	linktype := bo.Uint32(gh[20:24])

	var prev []byte
	for {
		if ctx.Err() != nil {
			return errStopped
		}
		var ph [16]byte
		if _, err := io.ReadFull(br, ph[:]); err != nil {
			if err == io.EOF {
				return nil
			}
			// A short read while stopping is normal.
			if ctx.Err() != nil {
				return errStopped
			}
			return fmt.Errorf("remote pcap record: %w", err)
		}
		sec := bo.Uint32(ph[0:4])
		usec := bo.Uint32(ph[4:8])
		incl := bo.Uint32(ph[8:12])
		if incl == 0 || (snaplen != 0 && incl > snaplen*2) {
			// Sanity guard against corrupt lengths; skip malformed records.
			continue
		}
		if cap(prev) < int(incl) {
			prev = make([]byte, int(incl))
		}
		buf := prev[:int(incl)]
		if _, err := io.ReadFull(br, buf); err != nil {
			if ctx.Err() != nil {
				return errStopped
			}
			return fmt.Errorf("remote pcap frame: %w", err)
		}
		frame := normalizePcapFrame(buf, linktype)
		if len(frame) == 0 {
			continue
		}
		ts := time.Unix(int64(sec), int64(usec)*1000)
		if p := ParseFrame(frame, ts); p != nil {
			onPacket(p)
		}
	}
}

// normalizePcapFrame converts non-Ethernet pcap link-layer encodings (such as
// Linux cooked capture from `tcpdump -i any` or BSD loopback) into a frame
// shape ParseFrame understands (Ethernet or raw IP).
func normalizePcapFrame(buf []byte, linktype uint32) []byte {
	const (
		dltNull      = 0   // BSD/macOS loopback (4-byte AF header)
		dltEn10mb    = 1   // Ethernet (14-byte header)
		dltRawOpenBS = 12  // OpenBSD raw IP
		dltRaw       = 101 // Raw IPv4/IPv6
		dltLoop      = 108 // OpenBSD loopback (4-byte AF header)
		dltLinuxSLL  = 113 // Linux cooked capture v1 (16-byte header, proto at 14..15)
		dltLinuxSLL2 = 276 // Linux cooked capture v2 (20-byte header, proto at 0..1)
	)
	switch linktype {
	case dltEn10mb, dltRaw, dltRawOpenBS:
		return buf
	case dltNull, dltLoop:
		if len(buf) <= 4 {
			return nil
		}
		return buf[4:]
	case dltLinuxSLL:
		if len(buf) <= 16 {
			return nil
		}
		return extractCookedPayload(buf[14:16], buf[16:])
	case dltLinuxSLL2:
		if len(buf) <= 20 {
			return nil
		}
		return extractCookedPayload(buf[0:2], buf[20:])
	default:
		return buf
	}
}

func extractCookedPayload(protoBytes, payload []byte) []byte {
	if len(protoBytes) < 2 || len(payload) == 0 {
		return nil
	}
	proto := uint16(protoBytes[0])<<8 | uint16(protoBytes[1])
	// Strip a single 802.1Q / 802.1ad VLAN tag if present.
	if (proto == 0x8100 || proto == 0x88a8) && len(payload) > 4 {
		proto = uint16(payload[2])<<8 | uint16(payload[3])
		payload = payload[4:]
	}
	switch proto {
	case 0x0800, 0x86dd:
		return payload
	case 0x0806:
		// Prepend a synthetic 14-byte Ethernet header so ParseFrame decodes ARP.
		eth := make([]byte, 14+len(payload))
		eth[12] = 0x08
		eth[13] = 0x06
		copy(eth[14:], payload)
		return eth
	default:
		return nil
	}
}

// ListRemoteInterfaces enumerates the remote Linux/macOS host's network
// interfaces over SSH. It reuses the local Interface shape so the frontend
// dropdown is uniform. A synthetic "any" entry is NOT added here — the UI adds
// it (tcpdump supports -i any).
func ListRemoteInterfaces(r *ResolvedSSH) ([]Interface, error) {
	if r == nil || r.Host == "" {
		return nil, fmt.Errorf("remote capture: missing resolved SSH config")
	}
	client, err := session.DialSSHClient(remoteDialConfig(r))
	if err != nil {
		return nil, fmt.Errorf("remote ssh dial: %w", err)
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("remote ssh session: %w", err)
	}
	defer sess.Close()

	// One shell snippet lists each interface name plus its type (1 = Ethernet)
	// and IPv4 addresses. Uses /sys/class/net which exists on Linux hosts.
	script := "for i in /sys/class/net/*; do n=${i##*/}; t=$(cat $i/type 2>/dev/null); ips=$(ip -4 -o addr show $n 2>/dev/null | awk '{print $4}' | cut -d/ -f1 | paste -sd, -); echo \"$n|$t|$ips\"; done 2>/dev/null"
	out, err := sess.Output(script)
	if err != nil {
		// Output conflates stdout/stderr; fall back to a simpler listing on a
		// fresh session (an ssh.Session can only run one command).
		sess2, err2 := client.NewSession()
		if err2 != nil {
			return nil, fmt.Errorf("remote interface list: %v", err)
		}
		defer sess2.Close()
		out, err2 = sess2.Output("ls /sys/class/net/ 2>/dev/null")
		if err2 != nil {
			return nil, fmt.Errorf("remote interface list: %v", err)
		}
		var res []Interface
		for _, name := range strings.Fields(string(out)) {
			res = append(res, Interface{Name: name, Flags: "remote"})
		}
		return res, nil
	}

	var res []Interface
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		name := parts[0]
		ip := ""
		flags := "remote"
		if len(parts) > 2 {
			ip = parts[2]
		}
		if len(parts) > 1 && parts[1] == "1" {
			flags = "ethernet"
		}
		res = append(res, Interface{Name: name, IP: ip, Flags: flags})
	}
	return res, nil
}

// shellQuote single-quotes a shell argument safely (tcpdump -i needs the iface
// name verbatim; iface names are alphanumeric but quoting keeps it robust).
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
