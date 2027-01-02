package netscan

import (
	"context"
	"net"
	"testing"
)

func TestLocalRange(t *testing.T) {
	for _, tc := range []struct {
		cidr string
		want PingRange
	}{
		{"192.168.3.44/24", PingRange{"192.168.3", 1, 254}},
		{"10.2.3.4/16", PingRange{"10.2.3", 1, 254}},
		{"172.16.3.135/25", PingRange{"172.16.3", 129, 254}},
		{"10.0.0.5/30", PingRange{"10.0.0", 5, 6}},
		{"10.0.0.5/31", PingRange{}},
		{"192.0.2.4/24", PingRange{}},
		{"fd00::1/64", PingRange{}},
	} {
		t.Run(tc.cidr, func(t *testing.T) {
			ip, n, err := net.ParseCIDR(tc.cidr)
			if err != nil {
				t.Fatal(err)
			}
			n.IP = ip
			got, ok := localRange(n)
			if got != tc.want || ok != (tc.want.Base != "") {
				t.Fatalf("got %+v, %v", got, ok)
			}
		})
	}
}

func TestPingLocalRejectsInvalidRanges(t *testing.T) {
	for _, tc := range []PingRange{{"192.0.2", 1, 1}, {"192.168.0", 1, 33}, {"10.0.0", 2, 1}, {"10.0.0", 0, 1}, {"10.0.0", 254, 255}} {
		if _, err := PingLocal(context.Background(), tc.Base, tc.First, tc.Last); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestManualPrivatePingPrefix(t *testing.T) {
	for _, base := range []string{"172.22.1", "192.168.10", "10.1.2"} {
		ip, err := pingBatchBase(base, 1, 32)
		if err != nil || uint32ToIP(ip).String() != base+".0" {
			t.Errorf("%s: %v", base, err)
		}
	}
	for _, base := range []string{"172.32.1", "10.0.256", "10.0", "10.0.1.2", "127.0.0"} {
		if _, err := pingBatchBase(base, 1, 32); err == nil {
			t.Errorf("accepted %s", base)
		}
	}
}

func TestParsePingReply(t *testing.T) {
	for _, tc := range []struct {
		line string
		want float64
	}{
		{"64 bytes from 127.0.0.1: icmp_seq=1 ttl=64 time=0.328 ms", 0.328},
		{"Reply from 127.0.0.1: bytes=32 time<1ms TTL=128", 0},
		{"Reply from 127.0.0.1: bytes=32 time=53ms TTL=128", 53},
	} {
		result := ParsePingReply(tc.line)
		if result.LatencyMS == nil || *result.LatencyMS != tc.want {
			t.Errorf("unexpected latency for %s", tc.line)
		}
	}
}

func TestPingLocalCancelledBeforeSend(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if results, err := PingLocal(ctx, "192.168.1", 1, 1); err != context.Canceled || results != nil {
		t.Fatalf("cancelled call returned %v, %v", results, err)
	}
}
