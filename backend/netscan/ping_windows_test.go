package netscan

import (
	"context"
	"net"
	"testing"
)

func TestPingLoopback(t *testing.T) {
	if got := pingOnce(context.Background(), net.IPv4(127, 0, 0, 1)); got.State != "reply" || got.LatencyMS == nil || *got.LatencyMS < 0 {
		t.Fatalf("got %+v", got)
	}
}
