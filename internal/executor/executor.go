// Package executor runs a POSIX shell script on this machine or on an SSH host. The script always travels on
// stdin (`sh -s`), so nothing in it — passwords included — shows up in a process argument list.
package executor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

// Executor runs scripts; stdout goes to w, the tail of stderr comes back as text.
type Executor interface {
	Run(ctx context.Context, script string, w io.Writer) (stderr string, err error)
	Close() error
}

// Quote makes s one shell word. Every value interpolated into a script goes through it.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ExitError is a script that ran and ended with a non-zero status.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// tail keeps the last bytes written (stderr of a long dump can be large).
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 16<<10 {
		t.buf = t.buf[len(t.buf)-16<<10:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// Local runs scripts on this machine.
type Local struct{}

// Run implements Executor.
func (Local) Run(ctx context.Context, script string, w io.Writer) (string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Stdout = w
	var errb tail
	cmd.Stderr = &errb
	// own process group, killed as a whole on cancel: the script is a pipeline (dump | gzip)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return errb.String(), ctx.Err()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return errb.String(), &ExitError{ee.ExitCode()}
	}
	return errb.String(), err
}

// Close implements Executor.
func (Local) Close() error { return nil }

// SSHConfig says how to reach the SSH host.
type SSHConfig struct {
	Host       string
	Port       int
	User       string
	Password   string // password authentication when Key is empty
	Key        string // PEM private key
	Passphrase string
	// HostKey is the recorded key ("<type> <base64>"). Without one the session is refused, unless AcceptNew
	// is set (an administrator's first test), in which case the key met is reported in SeenHostKey.
	HostKey   string
	AcceptNew bool
}

// ErrNoHostKey is a server whose host key was never recorded.
var ErrNoHostKey = errors.New("the SSH host key of this server is not recorded yet: test the server first")

// ErrHostKey is a host key different from the recorded one.
var ErrHostKey = errors.New("SSH host key mismatch: the host presents a different key from the one recorded")

// ParseKey checks a private key (and its passphrase).
func ParseKey(key, passphrase string) (ssh.Signer, error) {
	if passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase([]byte(key), []byte(passphrase))
	}
	return ssh.ParsePrivateKey([]byte(key))
}

// SSH runs scripts on a remote host over one connection.
type SSH struct {
	c *ssh.Client
	// SeenHostKey is the key the host presented.
	SeenHostKey string
}

// DialSSH connects and authenticates. The host key is compared before any credential is sent.
func DialSSH(ctx context.Context, cfg SSHConfig) (*SSH, error) {
	var auth []ssh.AuthMethod
	if cfg.Key != "" {
		signer, err := ParseKey(cfg.Key, cfg.Passphrase)
		if err != nil {
			return nil, fmt.Errorf("invalid SSH private key: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	} else {
		auth = append(auth, ssh.Password(cfg.Password), ssh.KeyboardInteractive(
			func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = cfg.Password
				}
				return answers, nil
			}))
	}
	s := &SSH{}
	conf := &ssh.ClientConfig{
		User:    cfg.User,
		Auth:    auth,
		Timeout: 15 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			s.SeenHostKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
			switch {
			case cfg.HostKey == "" && !cfg.AcceptNew:
				return ErrNoHostKey
			case cfg.HostKey != "" && cfg.HostKey != s.SeenHostKey:
				return ErrHostKey
			}
			return nil
		},
	}
	port := cfg.Port
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(port))
	d := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("SSH %s: %w", addr, err)
	}
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, conf)
	if err != nil {
		conn.Close()
		for _, known := range []error{ErrHostKey, ErrNoHostKey} {
			if strings.Contains(err.Error(), known.Error()) {
				return nil, known
			}
		}
		return nil, fmt.Errorf("SSH %s: %w", addr, err)
	}
	s.c = ssh.NewClient(cc, chans, reqs)
	return s, nil
}

// Run implements Executor.
func (s *SSH) Run(ctx context.Context, script string, w io.Writer) (string, error) {
	sess, err := s.c.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	sess.Stdin = strings.NewReader(script)
	sess.Stdout = w
	var errb tail
	sess.Stderr = &errb
	done := make(chan error, 1)
	go func() { done <- sess.Run("sh -s") }()
	// a dead link must fail the dump instead of hanging until the task timeout
	alive := time.NewTicker(30 * time.Second)
	defer alive.Stop()
	for {
		select {
		case err := <-done:
			var ee *ssh.ExitError
			if errors.As(err, &ee) {
				return errb.String(), &ExitError{ee.ExitStatus()}
			}
			return errb.String(), err
		case <-alive.C:
			// the answer itself has a deadline: a silent link would otherwise block here for the TCP timeout
			pong := make(chan error, 1)
			go func() { _, _, err := s.c.SendRequest("keepalive@openssh.com", true, nil); pong <- err }()
			select {
			case err := <-pong:
				if err == nil {
					continue
				}
			case <-time.After(15 * time.Second):
			case <-ctx.Done():
				continue
			}
			s.c.Close()
			return errb.String(), errors.New("SSH connection lost: the host stopped answering")
		case <-ctx.Done():
			// closing the channel sends SIGHUP to the remote shell and its pipeline
			_ = sess.Signal(ssh.SIGKILL)
			sess.Close()
			return errb.String(), ctx.Err()
		}
	}
}

// Close implements Executor.
func (s *SSH) Close() error { return s.c.Close() }

// Output runs a script and returns its stdout as text; a failure carries the script's stderr.
func Output(ctx context.Context, ex Executor, script string) (string, error) {
	var out bytes.Buffer
	stderr, err := ex.Run(ctx, script, &out)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if stderr != "" {
			return "", errors.New(lastLines(stderr, 3))
		}
		return "", err
	}
	return out.String(), nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
