package session

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// SSHPingResult is the outcome of one remote ping diagnostic.
type SSHPingResult struct {
	Out     string
	Replied bool
	Err     error
}

// Stay below OpenSSH's default MaxSessions (10) so a batch fits one connection.
const sshPingConcurrency = 8

// PingSSHHosts runs one fixed diagnostic per address over a single SSH
// connection without opening an interactive shell. Results follow addrs order.
func PingSSHHosts(ctx context.Context, cfg ConnectionConfig, addrs []netip.Addr) ([]SSHPingResult, error) {
	if len(addrs) == 0 {
		return nil, errors.New("no addresses to ping")
	}
	for _, addr := range addrs {
		if !addr.Is4() {
			return nil, errors.New("expected IPv4 address")
		}
	}
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	waves := (len(addrs) + sshPingConcurrency - 1) / sshPingConcurrency
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second+time.Duration(waves-1)*12*time.Second)
	defer cancel()
	client, err := dialSSHClientContext(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	command := "ping -n -c 1 "
	windows := strings.Contains(string(client.ServerVersion()), windowsOpenSSHMarker)
	if windows {
		command = "ping.exe -n 1 -w 3000 "
	}
	results := make([]SSHPingResult, len(addrs))
	slots := make(chan struct{}, sshPingConcurrency)
	var wg sync.WaitGroup
	for i, addr := range addrs {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			out, err := sshRunCommand(client, command+addr.String(), "", 12*time.Second)
			if err != nil {
				var exit *ssh.ExitError
				if errors.As(err, &exit) && exit.ExitStatus() == 1 && !strings.Contains(err.Error(), ": ") {
					return
				}
				results[i] = SSHPingResult{Err: err}
				return
			}
			// Windows may exit successfully after an ICMP unreachable message.
			results[i] = SSHPingResult{
				Out:     out,
				Replied: !windows || strings.Contains(strings.ToUpper(out), "TTL="),
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}
