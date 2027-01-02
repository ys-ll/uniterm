package netscan

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// PingResult keeps a missing measurement distinct from a sub-millisecond reply.
type PingResult struct {
	MAC       string   `json:"mac,omitempty"`
	State     string   `json:"state"`
	LatencyMS *float64 `json:"latencyMs,omitempty"`
}

func pingReply(ms float64) PingResult {
	return PingResult{State: "reply", LatencyMS: &ms}
}

var pingTime = regexp.MustCompile(`(?i)(?:time|[[:space:]][^[:space:]=<>]+)\s*([=<])\s*([0-9]+(?:[.,][0-9]+)?)\s*ms\b`)

// ParsePingReply reads the RTT of a successful one-shot ping, excluding
// process startup and SSH connection time.
func ParsePingReply(out string) PingResult {
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(strings.ToLower(line), "ttl=") {
			continue
		}
		if match := pingTime.FindStringSubmatch(line); match != nil {
			if match[1] == "<" {
				return pingReply(0)
			}
			if ms, err := strconv.ParseFloat(strings.ReplaceAll(match[2], ",", "."), 64); err == nil {
				return pingReply(ms)
			}
		}
	}
	return PingResult{State: "reply"}
}

// PingRange is the usable part of a local interface's private IPv4 /24.
type PingRange struct {
	Base  string `json:"base"`
	First int    `json:"first"`
	Last  int    `json:"last"`
}

func localRange(n *net.IPNet) (PingRange, bool) {
	ip := n.IP.To4()
	ones, bits := n.Mask.Size()
	if ip == nil || !ip.IsPrivate() || bits != 32 || ones > 30 {
		return PingRange{}, false
	}
	first, last := 1, 254
	if ones > 24 {
		first = int(ip[3]&n.Mask[3]) + 1
		last = first + (1 << (32 - ones)) - 3
	}
	return PingRange{subnetOf(ip).Base, first, last}, true
}

func LocalPingRanges() ([]PingRange, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	ranges := []PingRange{}
	seen := map[PingRange]bool{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			r, ok := localRange(n)
			if ok && !seen[r] {
				ranges = append(ranges, r)
				seen[r] = true
			}
		}
	}
	return ranges, nil
}

// Manual private subnets may be routed through a gateway or VPN. Interface
// discovery only supplies suggestions and cannot determine reachability.
func pingBatchBase(base string, first, last int) (uint32, error) {
	addr, err := netip.ParseAddr(base + ".0")
	if err != nil || !addr.Is4() || !addr.IsPrivate() {
		return 0, errors.New("expected a private IPv4 prefix")
	}
	if first < 1 || last > 254 || first > last || last-first >= 32 {
		return 0, errors.New("invalid ping batch (1-32 addresses, host numbers 1-254)")
	}
	return binary.BigEndian.Uint32(addr.AsSlice()), nil
}

func PingLocal(ctx context.Context, base string, first, last int) ([]PingResult, error) {
	ip, err := pingBatchBase(base, first, last)
	if err != nil {
		return nil, err
	}
	result := make([]PingResult, last-first+1)
	var wg sync.WaitGroup
	for i := range result {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			result[i] = pingOnce(ctx, uint32ToIP(ip+uint32(first+i)))
		}(i)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Only associate an existing cache entry with a responding address.
	var macs map[string]string
	for i, r := range result {
		if r.State != "reply" {
			continue
		}
		if macs == nil {
			macs = readARPTable(ctx)
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if len(macs) == 0 {
				break
			}
		}
		result[i].MAC = macs[uint32ToIP(ip+uint32(first+i)).String()]
	}
	return result, nil
}
