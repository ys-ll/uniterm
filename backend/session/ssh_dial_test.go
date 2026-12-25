package session

import (
	"bufio"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// Throwaway ed25519 host key generated for this test file only.
const testHostKeyPEM = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
QyNTUxOQAAACDRZOogzYJH2+dHR2DzalwSpBRlruM7iyYOPB3U73OljQAAAJAyohktMqIZ
LQAAAAtzc2gtZWQyNTUxOQAAACDRZOogzYJH2+dHR2DzalwSpBRlruM7iyYOPB3U73OljQ
AAAEAQ+apRyVK0+7YQsk2Eo9jqx9EWht1aU8k2RMdUD4qIr9Fk6iDNgkfb50dHYPNqXBKk
FGWu4zuLJg48HdTvc6WNAAAACmt4bkBreG4tcGMBAgM=
-----END OPENSSH PRIVATE KEY-----`

// startAuthTestServer serves SSH connections with the given callbacks on a
// loopback port. The accept loop runs for the whole test because
// dialSSHWithAuthRetry reconnects for its keyboard-interactive phase.
func startAuthTestServer(t *testing.T, config *ssh.ServerConfig) string {
	t.Helper()
	signer, err := ssh.ParsePrivateKey([]byte(testHostKeyPEM))
	if err != nil {
		t.Fatalf("parse test host key: %v", err)
	}
	config.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					newCh.Reject(ssh.UnknownChannelType, "handshake-only test server")
				}
			}()
		}
	}()
	return ln.Addr().String()
}

// dialAuthTest dials addr through the patched auth flow with a password-type
// connection config, mirroring the interactive session's call shape: the
// keyboard-interactive callback rides the FIRST handshake, and the fallback
// handshake (for servers that cold-reject keyboard-interactive) drops it.
func dialAuthTest(t *testing.T, addr, password string, kb ssh.KeyboardInteractiveChallenge) (*ssh.Client, error) {
	t.Helper()
	config := ConnectionConfig{AuthType: "password", Password: password}
	newConfig := func(challenge ssh.KeyboardInteractiveChallenge) sshClientConfigFactory {
		return func() (*ssh.ClientConfig, func(), error) {
			methods, cleanup, authCallback, err := makeSSHAuthMethodsForAttemptWithCallback(config, challenge)
			if err != nil {
				return nil, nil, err
			}
			return &ssh.ClientConfig{
				User:            "tester",
				Auth:            methods,
				AuthCallback:    authCallback,
				Timeout:         5 * time.Second,
				HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			}, cleanup, nil
		}
	}
	sets, err := resolveSSHDialAlgorithms(nil)
	if err != nil {
		t.Fatalf("resolve algorithms: %v", err)
	}
	return dialSSHWithAuthRetry(addr, sets, newConfig(kb), newConfig(nil), func() (net.Conn, error) {
		return net.DialTimeout("tcp", addr, 5*time.Second)
	})
}

// dialAuthTestCounted is dialAuthTest with a dial counter so tests can pin how
// many TCP handshakes a given auth outcome costs.
func dialAuthTestCounted(t *testing.T, addr, password string, kb ssh.KeyboardInteractiveChallenge) (*ssh.Client, error, int) {
	t.Helper()
	dials := 0
	client, err := dialAuthTestInner(t, addr, password, kb, &dials)
	return client, err, dials
}

func dialAuthTestInner(t *testing.T, addr, password string, kb ssh.KeyboardInteractiveChallenge, dials *int) (*ssh.Client, error) {
	t.Helper()
	config := ConnectionConfig{AuthType: "password", Password: password}
	newConfig := func(challenge ssh.KeyboardInteractiveChallenge) sshClientConfigFactory {
		return func() (*ssh.ClientConfig, func(), error) {
			methods, cleanup, authCallback, err := makeSSHAuthMethodsForAttemptWithCallback(config, challenge)
			if err != nil {
				return nil, nil, err
			}
			return &ssh.ClientConfig{
				User:            "tester",
				Auth:            methods,
				AuthCallback:    authCallback,
				Timeout:         5 * time.Second,
				HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			}, cleanup, nil
		}
	}
	sets, err := resolveSSHDialAlgorithms(nil)
	if err != nil {
		t.Fatalf("resolve algorithms: %v", err)
	}
	return dialSSHWithAuthRetry(addr, sets, newConfig(kb), newConfig(nil), func() (net.Conn, error) {
		*dials++
		return net.DialTimeout("tcp", addr, 5*time.Second)
	})
}

// Server that advertises keyboard-interactive but rejects its initiation with
// a bare USERAUTH_FAILURE — exactly what x/crypto's server does when
// KeyboardInteractiveCallback errors before prompting, and what real servers
// do when the method is unusable for the account (root restricted to keys,
// dropbear without PAM). This is the shape that used to abort the handshake
// with "unexpected message type 51 (expected 60)".
func newColdKeyboardInteractiveServer(password string) *ssh.ServerConfig {
	return &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			if string(got) == password {
				return &ssh.Permissions{}, nil
			}
			return nil, errors.New("wrong password")
		},
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			return nil, errors.New("keyboard-interactive unavailable")
		},
	}
}

func TestDialSSHWithAuthRetryColdKeyboardInteractive(t *testing.T) {
	addr := startAuthTestServer(t, newColdKeyboardInteractiveServer("right"))

	t.Run("wrong password surfaces the server's auth error, not the 51/60 protocol leak", func(t *testing.T) {
		_, err := dialAuthTest(t, addr, "wrong", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			return nil, errors.New("unexpected prompt")
		})
		if err == nil {
			t.Fatal("expected auth failure")
		}
		if strings.Contains(err.Error(), kbdIntColdFailMarker) {
			t.Fatalf("error leaks the keyboard-interactive protocol failure: %v", err)
		}
		if !strings.Contains(err.Error(), authExhaustedMarker) {
			t.Fatalf("error is not a plain auth failure: %v", err)
		}
	})

	t.Run("right password connects after keyboard-interactive is cold-rejected", func(t *testing.T) {
		client, err := dialAuthTest(t, addr, "right", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			return nil, errors.New("keyboard-interactive callback must not run when the server cold-rejects it")
		})
		if err != nil {
			t.Fatalf("expected success: %v", err)
		}
		client.Close()
	})
}

// Server where password auth is rejected and login only completes through a
// keyboard-interactive prompt (OTP/2FA boxes, SuSE-style password-over-kbdint).
func newKeyboardInteractiveOnlyServer(password string) *ssh.ServerConfig {
	return &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			return nil, errors.New("password auth disabled")
		},
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			_, err := challenge("", "", []string{"Password: "}, []bool{false})
			if err != nil {
				return nil, err
			}
			return &ssh.Permissions{}, nil
		},
	}
}

func TestDialSSHWithAuthRetryKeyboardInteractiveFallback(t *testing.T) {
	addr := startAuthTestServer(t, newKeyboardInteractiveOnlyServer("otp-answer"))

	client, err := dialAuthTest(t, addr, "unused", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range questions {
			answers[i] = "otp-answer"
		}
		return answers, nil
	})
	if err != nil {
		t.Fatalf("expected keyboard-interactive fallback to authenticate: %v", err)
	}
	client.Close()
}

// Server where password auth is enabled but rejects the test password, and
// keyboard-interactive works normally (the common OpenSSH+PAM shape).
func newDualAuthServer(password string) *ssh.ServerConfig {
	return &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			if string(got) == password {
				return &ssh.Permissions{}, nil
			}
			return nil, errors.New("wrong password")
		},
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			_, err := challenge("", "", []string{"Password: "}, []bool{false})
			if err != nil {
				return nil, err
			}
			return &ssh.Permissions{}, nil
		},
	}
}

// Wrong-password flows must NOT pay a second handshake just to reach the
// keyboard-interactive prompt: the interactive challenge rides the first
// handshake, so a user typing the right answer at the prompt succeeds in one
// dial, and an aborted prompt ends in one dial too.
func TestDialSSHWithAuthRetrySingleHandshakeFlows(t *testing.T) {
	t.Run("keyboard-interactive-only server authenticates in one dial", func(t *testing.T) {
		addr := startAuthTestServer(t, newKeyboardInteractiveOnlyServer("otp-answer"))
		_, err, dials := dialAuthTestCounted(t, addr, "unused", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				answers[i] = "otp-answer"
			}
			return answers, nil
		})
		if err != nil {
			t.Fatalf("expected keyboard-interactive authentication to succeed: %v", err)
		}
		if dials != 1 {
			t.Fatalf("keyboard-interactive-only server took %d dials, want 1", dials)
		}
	})

	t.Run("wrong password then aborted prompt costs one dial", func(t *testing.T) {
		addr := startAuthTestServer(t, newDualAuthServer("right"))
		_, err, dials := dialAuthTestCounted(t, addr, "wrong", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			return nil, errors.New("auth cancelled")
		})
		if err == nil || !strings.Contains(err.Error(), "auth cancelled") {
			t.Fatalf("expected the prompt error to surface, got %v", err)
		}
		if dials != 1 {
			t.Fatalf("aborted interactive prompt took %d dials, want 1", dials)
		}
	})
}

func TestMakeSSHAuthMethodsOffersKeyboardInteractiveInSameHandshake(t *testing.T) {
	kb := func(user, instruction string, questions []string, echos []bool) ([]string, error) {
		return nil, errors.New("unused")
	}
	methods, err := makeSSHAuthMethods(ConnectionConfig{AuthType: "password", Password: "pw"}, kb)
	if err != nil {
		t.Fatalf("makeSSHAuthMethods() error = %v", err)
	}
	if len(methods) != 2 {
		t.Fatalf("makeSSHAuthMethods() returned %d methods, want password + keyboard-interactive", len(methods))
	}
}

// Password logins must try keyboard-interactive before the "password" method.
// OpenSSH's PAM stack keeps the failed auth chain of a rejected "password"
// method on the connection, and a later keyboard-interactive success makes
// pam_setcred() fail right after authentication, closing the connection.
func TestPasswordAuthTriesKeyboardInteractiveBeforePassword(t *testing.T) {
	var mu sync.Mutex
	var attempts []string
	srv := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			mu.Lock()
			attempts = append(attempts, "password")
			mu.Unlock()
			return nil, errors.New("password method must not run when keyboard-interactive succeeds")
		},
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			mu.Lock()
			attempts = append(attempts, "keyboard-interactive")
			mu.Unlock()
			answers, err := challenge("", "", []string{"Verification code: "}, []bool{false})
			if err != nil {
				return nil, err
			}
			if len(answers) != 1 || answers[0] != "123456" {
				return nil, errors.New("wrong verification code")
			}
			return &ssh.Permissions{}, nil
		},
	}
	addr := startAuthTestServer(t, srv)
	client, err := dialAuthTest(t, addr, "rightpass", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
		return []string{"123456"}, nil
	})
	if err != nil {
		t.Fatalf("expected keyboard-interactive authentication to succeed: %v", err)
	}
	client.Close()
	if len(attempts) != 1 || attempts[0] != "keyboard-interactive" {
		t.Fatalf("auth attempts = %v, want [keyboard-interactive] first and no password attempt", attempts)
	}
}

// Live probe for servers that reproduce issue-reported handshakes, e.g.
// UNITERM_LIVE_SSH=10.10.10.3:22 go test -run TestLiveSSH ./backend/session/
// Sends a dummy password only; at worst it burns one failed login attempt.
func TestLiveSSHColdKeyboardInteractiveServer(t *testing.T) {
	addr := os.Getenv("UNITERM_LIVE_SSH")
	if addr == "" {
		t.Skip("set UNITERM_LIVE_SSH=host[:port] to run")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		host, portStr = addr, "22"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("bad UNITERM_LIVE_SSH port: %v", err)
	}
	_, err = dialAuthTest(t, net.JoinHostPort(host, strconv.Itoa(port)), "__uniterm_diag__", func(user, instruction string, questions []string, echos []bool) ([]string, error) {
		return nil, errors.New("live probe does not answer challenges")
	})
	if err == nil {
		t.Fatal("expected the dummy password to be rejected")
	}
	if strings.Contains(err.Error(), kbdIntColdFailMarker) {
		t.Fatalf("handshake still leaks the keyboard-interactive protocol failure: %v", err)
	}
	t.Logf("live probe error (should be a plain auth failure): %v", err)
}

func TestDialSSHWithCipherFallbackRebuildsClientConfig(t *testing.T) {
	configCalls := 0
	dialCalls := 0
	cleanupCalls := 0
	newConfig := func() (*ssh.ClientConfig, func(), error) {
		configCalls++
		return &ssh.ClientConfig{User: "test", HostKeyCallback: ssh.InsecureIgnoreHostKey()}, func() { cleanupCalls++ }, nil
	}
	dial := func() (net.Conn, error) {
		dialCalls++
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			_, _ = bufio.NewReader(server).ReadString('\n')
		}()
		return client, nil
	}

	sets, algoErr := resolveSSHDialAlgorithms(nil)
	if algoErr != nil {
		t.Fatalf("resolve algorithms: %v", algoErr)
	}
	if _, err := dialSSHWithCipherFallback("example.invalid:22", sets, newConfig, dial); err == nil {
		t.Fatal("dialSSHWithCipherFallback() error = nil, want handshake error")
	}
	if configCalls != 2 {
		t.Fatalf("client config factory called %d times, want 2", configCalls)
	}
	if dialCalls != 2 {
		t.Fatalf("dialer called %d times, want 2", dialCalls)
	}
	if cleanupCalls != 2 {
		t.Fatalf("attempt cleanup called %d times, want 2", cleanupCalls)
	}
}

// Server that asks TWO hidden prompts in one challenge (some PAM stacks send
// username/password pairs). Unattended auto-answer must fail closed here
// rather than guess.
func newMultiPromptKeyboardInteractiveServer() *ssh.ServerConfig {
	return &ssh.ServerConfig{
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			_, err := challenge("", "", []string{"User: ", "Password: "}, []bool{false, false})
			return nil, err
		},
	}
}

// dialSSHProbe against a keyboard-interactive-only server: the saved password
// is submitted through the challenge round-trip in the first handshake, so
// hosts that never advertise the "password" method pass the test button.
func TestProbeSSHKeyboardInteractiveOnlyServer(t *testing.T) {
	addr := startAuthTestServer(t, newKeyboardInteractiveOnlyServer("right"))
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)

	client, err := dialSSHProbe(ConnectionConfig{AuthType: "password", Password: "right", Host: host, Port: port})
	if err != nil {
		t.Fatalf("probe on keyboard-interactive-only server: %v", err)
	}
	client.Close()
}

// Wrong password on a keyboard-interactive-only server must surface a plain
// auth failure, not a "cannot be answered" protocol message.
func TestProbeSSHKeyboardInteractiveOnlyServerWrongPassword(t *testing.T) {
	// Same server shape but the prompt answer is actually checked, so a wrong
	// saved password is rejected with USERAUTH_FAILURE.
	srv := &ssh.ServerConfig{
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			answers, err := challenge("", "", []string{"Password: "}, []bool{false})
			if err != nil {
				return nil, err
			}
			if len(answers) != 1 || answers[0] != "right" {
				return nil, errors.New("wrong answer")
			}
			return &ssh.Permissions{}, nil
		},
	}
	addr := startAuthTestServer(t, srv)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)

	_, err := dialSSHProbe(ConnectionConfig{AuthType: "password", Password: "wrong", Host: host, Port: port})
	if err == nil {
		t.Fatal("expected auth failure")
	}
	if !strings.Contains(err.Error(), authExhaustedMarker) {
		t.Fatalf("error is not a plain auth failure: %v", err)
	}
}

// Real OpenSSH servers deliver the post-authentication PAM account notice as
// a zero-question keyboard-interactive round before USERAUTH_SUCCESS. The
// saved-password challenge must answer it with empty answers and keep the
// handshake alive — failing closed here aborts every successful login.
func TestBuildAuthMethodsKeyboardInteractiveCompletionRound(t *testing.T) {
	srv := &ssh.ServerConfig{
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			answers, err := challenge("", "", []string{"Password: "}, []bool{false})
			if err != nil {
				return nil, err
			}
			if len(answers) != 1 || answers[0] != "right" {
				return nil, errors.New("wrong answer")
			}
			if _, err := challenge("", "Account notice", nil, nil); err != nil {
				return nil, err
			}
			return &ssh.Permissions{}, nil
		},
	}
	addr := startAuthTestServer(t, srv)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)

	client, err := dialSSHProbe(ConnectionConfig{AuthType: "password", Password: "right", Host: host, Port: port})
	if err != nil {
		t.Fatalf("probe must tolerate the zero-question completion round: %v", err)
	}
	client.Close()
}

// Unattended auth methods (SFTP / monitor / container runners) must
// authenticate on keyboard-interactive-only servers too.
func TestBuildAuthMethodsKeyboardInteractiveOnlyServer(t *testing.T) {
	addr := startAuthTestServer(t, newKeyboardInteractiveOnlyServer("right"))

	methods, cleanup, err := buildAuthMethodsWithCleanup(ConnectionConfig{AuthType: "password", Password: "right"})
	if err != nil {
		t.Fatalf("buildAuthMethodsWithCleanup: %v", err)
	}
	defer cleanup()
	raw, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn, chans, reqs, err := ssh.NewClientConn(raw, addr, &ssh.ClientConfig{
		User:            "tester",
		Auth:            methods,
		Timeout:         5 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatalf("keyboard-interactive-only server must authenticate unattended: %v", err)
	}
	ssh.NewClient(conn, chans, reqs).Close()
}

// Challenges the auto-answer cannot fill (multiple prompts) fail closed
// instead of blocking or guessing.
func TestBuildAuthMethodsMultiPromptChallengeFailsClosed(t *testing.T) {
	addr := startAuthTestServer(t, newMultiPromptKeyboardInteractiveServer())

	methods, cleanup, err := buildAuthMethodsWithCleanup(ConnectionConfig{AuthType: "password", Password: "pw"})
	if err != nil {
		t.Fatalf("buildAuthMethodsWithCleanup: %v", err)
	}
	defer cleanup()
	raw, dialErr := net.DialTimeout("tcp", addr, 5*time.Second)
	if dialErr != nil {
		t.Fatalf("dial: %v", dialErr)
	}
	_, _, _, err = ssh.NewClientConn(raw, addr, &ssh.ClientConfig{
		User:            "tester",
		Auth:            methods,
		Timeout:         5 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err == nil {
		t.Fatal("multi-prompt challenge must fail closed, want auth error")
	}
	if !strings.Contains(err.Error(), "cannot be answered automatically") {
		t.Fatalf("want fail-closed message, got %v", err)
	}
}
