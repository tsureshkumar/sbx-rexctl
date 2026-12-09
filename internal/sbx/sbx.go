package sbx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// SandboxInfo represents a live sandbox reported by `sbx ls`.
type SandboxInfo struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// RunOptions configures `sbx run`.
type RunOptions struct {
	SandboxName string
	SSHPort     int
	Template    string
	HostPath    string
}

// IOStreams holds stdio handles for interactive/streaming `sbx exec`.
type IOStreams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Runner abstracts `sbx` CLI invocations for unit testing.
type Runner interface {
	Run(ctx context.Context, opts RunOptions) error
	StartExisting(ctx context.Context, sandboxName string) error
	Exec(ctx context.Context, sandboxName string, cmd []string, streams IOStreams) (int, error)
	ExecOutput(ctx context.Context, sandboxName string, cmd []string) (string, error)
	Stop(ctx context.Context, sandboxName string) error
	Remove(ctx context.Context, sandboxName string) error
	List(ctx context.Context) ([]SandboxInfo, error)
}

// ExecRunner invokes the `sbx` binary via os/exec.
type ExecRunner struct {
	Binary  string
	Verbose bool
	LogOut  io.Writer
}

// NewExecRunner creates an ExecRunner using `sbx` on PATH.
func NewExecRunner(verbose bool, logOut io.Writer) *ExecRunner {
	return &ExecRunner{
		Binary:  "sbx",
		Verbose: verbose,
		LogOut:  logOut,
	}
}

func (r *ExecRunner) logCmd(args []string) {
	if r.Verbose && r.LogOut != nil {
		_, _ = fmt.Fprintf(r.LogOut, "+ %s %s\n", r.Binary, strings.Join(args, " "))
	}
}

func (r *ExecRunner) Run(ctx context.Context, opts RunOptions) error {
	args := []string{
		"run",
		"--detach",
		"--name", opts.SandboxName,
		"--publish", fmt.Sprintf("127.0.0.1:%d:22", opts.SSHPort),
		"--template", opts.Template,
		"shell",
		opts.HostPath,
	}
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sbx run failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// StartExisting restarts a previously created (stopped) sandbox without --template or --publish.
func (r *ExecRunner) StartExisting(ctx context.Context, sandboxName string) error {
	args := []string{"run", "--detach", "--name", sandboxName}
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sbx run (restart) failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r *ExecRunner) Exec(ctx context.Context, sandboxName string, command []string, streams IOStreams) (int, error) {
	args := append([]string{"exec", sandboxName, "--"}, command...)
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	cmd.Stdin = streams.Stdin
	cmd.Stdout = streams.Stdout
	cmd.Stderr = streams.Stderr

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 1, fmt.Errorf("sbx exec failed: %w", err)
	}
	return 0, nil
}

func (r *ExecRunner) ExecOutput(ctx context.Context, sandboxName string, command []string) (string, error) {
	args := append([]string{"exec", sandboxName, "--"}, command...)
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("sbx exec failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (r *ExecRunner) Stop(ctx context.Context, sandboxName string) error {
	args := []string{"stop", sandboxName}
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sbx stop failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r *ExecRunner) Remove(ctx context.Context, sandboxName string) error {
	args := []string{"rm", "--force", sandboxName}
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sbx rm failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r *ExecRunner) List(ctx context.Context) ([]SandboxInfo, error) {
	args := []string{"ls", "--json"}
	r.logCmd(args)
	cmd := exec.CommandContext(ctx, r.Binary, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Fallback to plain `sbx ls` if `--json` is unsupported.
		argsPlain := []string{"ls"}
		r.logCmd(argsPlain)
		cmdPlain := exec.CommandContext(ctx, r.Binary, argsPlain...)
		plainOut, plainErr := cmdPlain.CombinedOutput()
		if plainErr != nil {
			return nil, fmt.Errorf("sbx ls failed: %w: %s", plainErr, strings.TrimSpace(string(plainOut)))
		}
		return ParseListOutput(plainOut)
	}
	return ParseListOutput(out)
}

// ParseListOutput parses JSON array, NDJSON, or tabular `sbx ls` output.
func ParseListOutput(data []byte) ([]SandboxInfo, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, nil
	}

	if trimmed[0] == '[' {
		var items []SandboxInfo
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("parse sbx ls json: %w", err)
		}
		return items, nil
	}

	if trimmed[0] == '{' {
		var items []SandboxInfo
		scanner := bufio.NewScanner(bytes.NewReader(trimmed))
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var item SandboxInfo
			if err := json.Unmarshal(line, &item); err != nil {
				return nil, fmt.Errorf("parse sbx ls ndjson: %w", err)
			}
			items = append(items, item)
		}
		return items, scanner.Err()
	}

	// Tabular fallback: skip header line if first column is NAME
	var items []SandboxInfo
	scanner := bufio.NewScanner(bytes.NewReader(trimmed))
	for i := 0; scanner.Scan(); i++ {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		if i == 0 && strings.EqualFold(fields[0], "NAME") {
			continue
		}
		status := "unknown"
		if len(fields) >= 2 {
			status = strings.ToLower(fields[1])
		}
		items = append(items, SandboxInfo{
			Name:   fields[0],
			Status: status,
		})
	}
	return items, scanner.Err()
}
