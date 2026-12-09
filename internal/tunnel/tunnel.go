package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DefaultHostLLMModel is used in Pi settings/models.json when --host-llm-model is omitted.
const DefaultHostLLMModel = "default"

// Manager abstracts SSH reverse-tunnel lifecycle for unit testing.
type Manager interface {
	StartReverseTunnel(ctx context.Context, sshPort int, sshUser, sshKeyPath string, llmPort int) (int, error)
	Stop(pid int) error
}

// SSHManager manages single-port SSH reverse tunnels using the `ssh` binary.
type SSHManager struct {
	Binary  string
	Verbose bool
	LogOut  io.Writer
}

// NewSSHManager creates an SSHManager using `ssh` on PATH.
func NewSSHManager(verbose bool, logOut io.Writer) *SSHManager {
	return &SSHManager{
		Binary:  "ssh",
		Verbose: verbose,
		LogOut:  logOut,
	}
}

// ResolveEndpoint parses a port (e.g. "11434") or URL (e.g. "http://127.0.0.1:11434/v1"
// or "http://host.docker.internal:11434/v1"). For port or loopback URLs, it returns
// an in-sandbox loopback endpoint and the host port to reverse-tunnel.
func ResolveEndpoint(raw string) (sandboxEndpoint string, tunnelPort int, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", 0, errors.New("empty --host-llm value")
	}

	if port, convErr := strconv.Atoi(trimmed); convErr == nil {
		if port < 1 || port > 65535 {
			return "", 0, fmt.Errorf("invalid --host-llm port %d", port)
		}
		return fmt.Sprintf("http://127.0.0.1:%d/v1", port), port, nil
	}

	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", 0, fmt.Errorf("invalid --host-llm %q: expected port (e.g. 11434) or URL", raw)
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1"
	}

	host := u.Hostname()
	if host == "127.0.0.1" || strings.EqualFold(host, "localhost") {
		portStr := u.Port()
		if portStr == "" {
			return "", 0, fmt.Errorf("--host-llm loopback URL %q must include a port", raw)
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return "", 0, fmt.Errorf("invalid port in --host-llm %q", raw)
		}
		u.Host = fmt.Sprintf("127.0.0.1:%d", port)
		return u.String(), port, nil
	}

	return u.String(), 0, nil
}

// StartReverseTunnel spawns an SSH reverse tunnel forwarding 127.0.0.1:<llmPort>
// inside the microVM to 127.0.0.1:<llmPort> on the host, returning its PID.
func (m *SSHManager) StartReverseTunnel(_ context.Context, sshPort int, sshUser, sshKeyPath string, llmPort int) (int, error) {
	args := []string{
		"-N",
		"-o", "BatchMode=yes",
		"-o", "IdentitiesOnly=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "ServerAliveInterval=30",
		"-i", sshKeyPath,
		"-R", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", llmPort, llmPort),
		"-p", strconv.Itoa(sshPort),
		fmt.Sprintf("%s@127.0.0.1", sshUser),
	}
	if m.Verbose && m.LogOut != nil {
		_, _ = fmt.Fprintf(m.LogOut, "+ %s %s &\n", m.Binary, strings.Join(args, " "))
	}

	cmd := exec.Command(m.Binary, args...)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start host-llm ssh tunnel: %w", err)
	}

	// Verify the tunnel did not immediately fail (e.g. ExitOnForwardFailure or auth error).
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	select {
	case err := <-waitCh:
		return 0, fmt.Errorf("host-llm ssh tunnel exited prematurely: %w", err)
	case <-time.After(300 * time.Millisecond):
		return cmd.Process.Pid, nil
	}
}

// Stop terminates a previously started reverse tunnel process by PID.
func (m *SSHManager) Stop(pid int) error {
	if pid <= 0 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("stop tunnel pid %d: %w", pid, err)
	}
	return nil
}
