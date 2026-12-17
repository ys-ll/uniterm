package container

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"strings"
	"sync"
)

type SSHRunner struct {
	client *ssh.Client
	mode   RunMode
}

func NewSSHRunner(client *ssh.Client) *SSHRunner {
	return &SSHRunner{client: client, mode: RunModeUser}
}

// NewSSHRunnerWithMode builds a runner that executes remote commands according
// to the selected run mode (currently: current user or passwordless sudo).
func NewSSHRunnerWithMode(client *ssh.Client, mode RunMode) *SSHRunner {
	return &SSHRunner{client: client, mode: mode}
}

func (r *SSHRunner) Client() *ssh.Client { return r.client }

// sshPATHExtension is appended to $PATH for every remote command. The sshd
// exec channel (non-interactive, no profile sourced) often has a minimal
// PATH: Synology DSM installs docker in /usr/local/bin, which only login
// shells pick up via /etc/profile — so runtime detection and every docker
// command fail there even though the binary exists. The extra dirs are
// harmless no-ops on hosts that already carry them in PATH.
const sshPATHExtension = "/usr/local/bin:/usr/local/sbin:/opt/bin"

// joinSSHCommand prefixes the PATH extension before joining argv.
func joinSSHCommand(argv []string) string {
	return joinSSHCommandWithSudo(argv, false)
}

// joinSSHCommandWithSudo builds the remote shell command. Under sudo the PATH
// extension has to be forwarded through `env` as well because sudo resets PATH
// to secure_path, which may drop the extra dirs.
func joinSSHCommandWithSudo(argv []string, sudo bool) string {
	ext := "PATH=$PATH:" + sshPATHExtension
	cmd := JoinShellCommand(argv)
	if !sudo {
		return ext + " " + cmd
	}
	return ext + ` sudo -n env PATH="$PATH:` + sshPATHExtension + `" ` + cmd
}

func (r *SSHRunner) command(argv []string) string {
	return joinSSHCommandWithSudo(argv, r.mode.UsesSudo())
}

func (r *SSHRunner) Run(ctx context.Context, argv []string) ([]byte, error) {
	return r.run(ctx, argv, nil)
}

func (r *SSHRunner) RunStdin(ctx context.Context, argv []string, stdin []byte) ([]byte, error) {
	return r.run(ctx, argv, stdin)
}

// RunStdinStream 带流式标准输入执行：本机 tar 流经 SSH stdin 直达远端容器。
// 写完 stdin 并关闭后等退出，stdout 全量收集（导入类命令 stdout 近似为空）。
func (r *SSHRunner) RunStdinStream(ctx context.Context, argv []string, stdin io.Reader) (out []byte, retErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	defer func() {
		if ctx.Err() != nil {
			retErr = ctx.Err()
		}
	}()
	sess, err := r.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	stop := closeSSHSessionOnCancel(ctx, sess)
	defer stop()
	var stdout, stderr bytes.Buffer
	sess.Stdout = &stdout
	sess.Stderr = &stderr
	w, err := sess.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := sess.Start(r.command(argv)); err != nil {
		return nil, err
	}
	if _, err := io.Copy(w, stdin); err != nil {
		_ = sess.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		_ = sess.Close()
		return nil, err
	}
	if err := sess.Wait(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s", annotateRuntimeError(msg))
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// sshRawStream 是远端命令 stdout 的二进制流；Close 关会话，Wait 等退出。
// stderr 收进缓冲，非零退出时并入错误（nerdctl cp 失败原因在此）。
type sshRawStream struct {
	io.Reader // ssh.StdoutPipe 返回 io.Reader，Close 由 sess 承担
	sess      *ssh.Session
	stderr    *bytes.Buffer
	once      sync.Once
}

func (s *sshRawStream) Wait() error {
	err := s.sess.Wait()
	if err != nil && strings.Contains(err.Error(), "exited without exit status") {
		return nil // 远端被杀/会话关闭时的噪音退出态，不算错误
	}
	if err != nil {
		if msg := strings.TrimSpace(s.stderr.String()); msg != "" {
			return fmt.Errorf("%s", annotateRuntimeError(msg))
		}
	}
	return err
}

func (s *sshRawStream) Close() error {
	s.once.Do(func() {
		_ = s.sess.Close()
	})
	return nil
}

func (r *SSHRunner) RunRaw(_ context.Context, argv []string) (RawStream, error) {
	sess, err := r.client.NewSession()
	if err != nil {
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	stderrBuf := &bytes.Buffer{}
	go func() {
		_, _ = io.Copy(stderrBuf, stderr)
	}()
	if err := sess.Start(r.command(argv)); err != nil {
		sess.Close()
		return nil, err
	}
	return &sshRawStream{Reader: stdout, sess: sess, stderr: stderrBuf}, nil
}

func (r *SSHRunner) run(ctx context.Context, argv []string, stdin []byte) (out []byte, retErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	defer func() {
		if ctx.Err() != nil {
			retErr = ctx.Err()
		}
	}()
	sess, err := r.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	stop := closeSSHSessionOnCancel(ctx, sess)
	defer stop()
	var stdout, stderr bytes.Buffer
	sess.Stdout = &stdout
	sess.Stderr = &stderr
	if stdin == nil {
		if err := sess.Run(r.command(argv)); err != nil {
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return nil, fmt.Errorf("%s", annotateRuntimeError(msg))
			}
			return nil, err
		}
		return stdout.Bytes(), nil
	}
	// stdin 管道必须在 Start 前创建；启动后写入并关闭，再等退出。
	w, err := sess.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := sess.Start(r.command(argv)); err != nil {
		return nil, err
	}
	if _, err := w.Write(stdin); err != nil {
		_ = sess.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		_ = sess.Close()
		return nil, err
	}
	if err := sess.Wait(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s", annotateRuntimeError(msg))
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

type sshLineStream struct {
	lines    chan string
	done     chan error
	sess     *ssh.Session
	once     sync.Once
	waitOnce sync.Once
	waitErr  error
}

func (s *sshLineStream) Lines() <-chan string { return s.lines }

// Wait 缓存结果：Close 与消费者可并发/重复调用，均拿到同一真实退出状态。
func (s *sshLineStream) Wait() error {
	s.waitOnce.Do(func() { s.waitErr = <-s.done })
	return s.waitErr
}

// Close 尽力而为：关闭会话（远端进程随之终止）并等回收，不传播错误。
func (s *sshLineStream) Close() error {
	s.once.Do(func() {
		_ = s.sess.Close()
		_ = s.Wait()
	})
	return nil
}

func (r *SSHRunner) RunStream(_ context.Context, argv []string) (LineStream, error) {
	sess, err := r.client.NewSession()
	if err != nil {
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	if err := sess.Start(r.command(argv)); err != nil {
		sess.Close()
		return nil, err
	}
	s := &sshLineStream{lines: make(chan string, 64), done: make(chan error, 1), sess: sess}
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 256*1024), 256*1024)
		for sc.Scan() {
			s.lines <- sc.Text()
		}
		close(s.lines)
		s.done <- sess.Wait()
	}()
	return s, nil
}

type sshPTY struct {
	sess  *ssh.Session
	stdin io.Writer
	data  chan []byte
	mu    sync.Mutex
	once  sync.Once
}

func (r *SSHRunner) RunPTY(_ context.Context, argv []string, cols, rows int) (PTYStream, error) {
	sess, err := r.client.NewSession()
	if err != nil {
		return nil, err
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		sess.Close()
		return nil, err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	if err := sess.Start(r.command(argv)); err != nil {
		sess.Close()
		return nil, err
	}
	p := &sshPTY{sess: sess, stdin: stdin, data: make(chan []byte, 32)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				p.data <- cp
			}
			if err != nil {
				close(p.data)
				return
			}
		}
	}()
	return p, nil
}

func (p *sshPTY) Data() <-chan []byte { return p.data }
func (p *sshPTY) Write(b []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, err := p.stdin.Write(b)
	return err
}
func (p *sshPTY) Resize(cols, rows int) error { return p.sess.WindowChange(rows, cols) }
func (p *sshPTY) Close() error {
	var err error
	p.once.Do(func() { err = p.sess.Close() })
	return err
}

// Closing the command channel interrupts blocked writes and Wait without
// closing the shared SSH client used by the rest of the connection.
func closeSSHSessionOnCancel(ctx context.Context, sess *ssh.Session) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = sess.Close()
		case <-done:
		}
	}()
	return func() { close(done) }
}
