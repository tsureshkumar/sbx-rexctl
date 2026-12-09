package rexclient

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"
)

// AttachMode selects GUI or terminal attachment.
type AttachMode string

const (
	AttachGUI AttachMode = "gui"
	AttachTTY AttachMode = "tty"
)

// Client abstracts host `rex` CLI interactions for testing.
type Client interface {
	RegisterHost(ctx context.Context, wsName, sshURI string) error
	UnregisterHost(ctx context.Context, wsName string) error
	Attach(ctx context.Context, sshURI, sshKeyPath, workDir string, mode AttachMode) error
}

// ExecClient invokes the host `rex` binary.
type ExecClient struct {
	Binary  string
	Verbose bool
	LogOut  io.Writer
}

// NewExecClient creates an ExecClient using `rex` on PATH.
func NewExecClient(verbose bool, logOut io.Writer) *ExecClient {
	return &ExecClient{
		Binary:  "rex",
		Verbose: verbose,
		LogOut:  logOut,
	}
}

func (c *ExecClient) logCmd(args []string) {
	if c.Verbose && c.LogOut != nil {
		_, _ = fmt.Fprintf(c.LogOut, "+ %s %s\n", c.Binary, strings.Join(args, " "))
	}
}

// RegisterHost registers sshURI in the local Rex host list, updating it if it already exists.
func (c *ExecClient) RegisterHost(ctx context.Context, wsName, sshURI string) error {
	args := []string{"hosts", "add", wsName, sshURI}
	c.logCmd(args)
	cmd := exec.CommandContext(ctx, c.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		if strings.Contains(string(out), "already exists") {
			editArgs := []string{"hosts", "edit", wsName, "--endpoint", sshURI}
			c.logCmd(editArgs)
			editCmd := exec.CommandContext(ctx, c.Binary, editArgs...)
			if editOut, editErr := editCmd.CombinedOutput(); editErr != nil {
				return fmt.Errorf("rex hosts edit failed: %w: %s", editErr, strings.TrimSpace(string(editOut)))
			}
			return nil
		}
		return fmt.Errorf("rex hosts add failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// UnregisterHost removes wsName from the local Rex host list (best-effort).
func (c *ExecClient) UnregisterHost(ctx context.Context, wsName string) error {
	args := []string{"hosts", "remove", wsName}
	c.logCmd(args)
	cmd := exec.CommandContext(ctx, c.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rex hosts remove failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Attach connects to sshURI in GUI mode (macOS Rex app) or TTY mode (interactive SSH into the microVM).
func (c *ExecClient) Attach(ctx context.Context, sshURI, sshKeyPath, workDir string, mode AttachMode) error {
	var cmd *exec.Cmd
	if mode == AttachTTY {
		u, err := url.Parse(sshURI)
		if err != nil {
			return fmt.Errorf("parse ssh uri %q: %w", sshURI, err)
		}
		user := u.User.Username()
		if user == "" {
			user = "agent"
		}
		port := u.Port()
		if port == "" {
			port = "22"
		}
		args := []string{"-t", "-o", "IdentitiesOnly=yes", "-p", port}
		if sshKeyPath != "" {
			args = append(args, "-i", sshKeyPath)
		}
		args = append(args, fmt.Sprintf("%s@%s", user, u.Hostname()))
		if workDir != "" {
			remoteCmd := fmt.Sprintf("cd %q 2>/dev/null || true; exec \"${SHELL:-/bin/bash}\" -l", workDir)
			args = append(args, remoteCmd)
		}
		if c.Verbose && c.LogOut != nil {
			_, _ = fmt.Fprintf(c.LogOut, "+ ssh %s\n", strings.Join(args, " "))
		}
		cmd = exec.CommandContext(ctx, "ssh", args...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		if c.Verbose && c.LogOut != nil {
			_, _ = fmt.Fprintln(c.LogOut, "+ open -a Rex")
		}
		cmd = exec.CommandContext(ctx, "open", "-a", "Rex")
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("rex attach failed: %w", err)
	}
	return nil
}
