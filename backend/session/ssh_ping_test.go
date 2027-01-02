package session

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"
)

func TestPingSSHHostsOpensOneExecPerAddress(t *testing.T) {
	withTempKnownHosts(t)
	var mu sync.Mutex
	seen := map[string]bool{}
	addr, counts := startCwdSSHServer(t, newTestCwdFS(), "", func(command string) ([]byte, error) {
		mu.Lock()
		seen[command] = true
		mu.Unlock()
		return []byte(command), nil
	})
	addrs := []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("127.0.0.2")}
	results, err := PingSSHHosts(context.Background(), terminalTestConfig(addr), addrs)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results", len(results))
	}
	for i, want := range []string{"ping -n -c 1 127.0.0.1", "ping -n -c 1 127.0.0.2"} {
		if !seen[want] || results[i].Err != nil || !results[i].Replied || results[i].Out != want {
			t.Fatalf("result %d: %+v, seen %v", i, results[i], seen)
		}
	}
	if counts.shells.Load() != 0 || counts.execs.Load() != 2 || counts.connections.Load() != 1 {
		t.Fatal("expected one SSH connection and one exec channel per address without a terminal")
	}
}

func TestPingSSHClampsConcurrentChannels(t *testing.T) {
	withTempKnownHosts(t)
	var mu sync.Mutex
	active, peak := 0, 0
	release := make(chan struct{})
	addr, _ := startCwdSSHServer(t, newTestCwdFS(), "", func(string) ([]byte, error) {
		mu.Lock()
		active++
		if active > peak {
			peak = active
		}
		mu.Unlock()
		<-release
		mu.Lock()
		active--
		mu.Unlock()
		return []byte("ok"), nil
	})
	addrs := make([]netip.Addr, sshPingConcurrency+2)
	for i := range addrs {
		addrs[i] = netip.MustParseAddr(fmt.Sprintf("127.0.0.%d", i+1))
	}
	done := make(chan error, 1)
	go func() {
		_, err := PingSSHHosts(context.Background(), terminalTestConfig(addr), addrs)
		done <- err
	}()
	// Let the first wave fill every slot, then release it.
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := active
		mu.Unlock()
		if n == sshPingConcurrency {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d channels active, peak %d", n, peak)
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if peak > sshPingConcurrency {
		t.Fatalf("peak %d exceeded limit %d", peak, sshPingConcurrency)
	}
}

func TestPingSSHExitStatusOneIsSilent(t *testing.T) {
	withTempKnownHosts(t)
	addr, _ := startCwdSSHServer(t, newTestCwdFS(), "", func(string) ([]byte, error) {
		return []byte("100% packet loss"), errors.New("exit status 1")
	})
	results, err := PingSSHHosts(context.Background(), terminalTestConfig(addr), []netip.Addr{netip.MustParseAddr("127.0.0.1")})
	if err != nil || len(results) != 1 {
		t.Fatalf("got %+v, %v", results, err)
	}
	if results[0].Err != nil || results[0].Replied {
		t.Fatalf("unexpected result: %+v", results[0])
	}
}

func TestPingSSHCancelDuringCommand(t *testing.T) {
	withTempKnownHosts(t)
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	addr, _ := startCwdSSHServer(t, newTestCwdFS(), "", func(string) ([]byte, error) {
		close(started)
		<-release
		return nil, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := PingSSHHosts(ctx, terminalTestConfig(addr), []netip.Addr{netip.MustParseAddr("127.0.0.1")})
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("unexpected early return: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("SSH command did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SSH command still waiting after cancellation")
	}
}
