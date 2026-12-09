package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/config"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/rexclient"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/sbx"
)

type fakeSBX struct {
	sandboxes    map[string]string
	runCalls     []sbx.RunOptions
	restartCalls []string
	execCalls    [][]string
	stopCalls []string
	rmCalls   []string
	execOut   map[string]string
}

func newFakeSBX() *fakeSBX {
	return &fakeSBX{
		sandboxes: make(map[string]string),
		execOut:   make(map[string]string),
	}
}

func (f *fakeSBX) Run(_ context.Context, opts sbx.RunOptions) error {
	f.runCalls = append(f.runCalls, opts)
	f.sandboxes[opts.SandboxName] = "running"
	return nil
}

func (f *fakeSBX) StartExisting(_ context.Context, sandboxName string) error {
	f.restartCalls = append(f.restartCalls, sandboxName)
	f.sandboxes[sandboxName] = "running"
	return nil
}

func (f *fakeSBX) Exec(_ context.Context, sandboxName string, cmd []string, _ sbx.IOStreams) (int, error) {
	f.execCalls = append(f.execCalls, append([]string{sandboxName}, cmd...))
	return 0, nil
}

func (f *fakeSBX) ExecOutput(_ context.Context, sandboxName string, cmd []string) (string, error) {
	f.execCalls = append(f.execCalls, append([]string{sandboxName}, cmd...))
	key := strings.Join(cmd, " ")
	return f.execOut[key], nil
}

func (f *fakeSBX) Stop(_ context.Context, sandboxName string) error {
	f.stopCalls = append(f.stopCalls, sandboxName)
	f.sandboxes[sandboxName] = "stopped"
	return nil
}

func (f *fakeSBX) Remove(_ context.Context, sandboxName string) error {
	f.rmCalls = append(f.rmCalls, sandboxName)
	delete(f.sandboxes, sandboxName)
	return nil
}

func (f *fakeSBX) List(_ context.Context) ([]sbx.SandboxInfo, error) {
	var out []sbx.SandboxInfo
	for name, status := range f.sandboxes {
		out = append(out, sbx.SandboxInfo{Name: name, Status: status})
	}
	return out, nil
}

type fakeRex struct {
	registered map[string]string
	attached   []string
}

func newFakeRex() *fakeRex {
	return &fakeRex{registered: make(map[string]string)}
}

func (f *fakeRex) RegisterHost(_ context.Context, wsName, sshURI string) error {
	f.registered[wsName] = sshURI
	return nil
}

func (f *fakeRex) UnregisterHost(_ context.Context, wsName string) error {
	delete(f.registered, wsName)
	return nil
}

func (f *fakeRex) Attach(_ context.Context, sshURI, _, _ string, mode rexclient.AttachMode) error {
	f.attached = append(f.attached, string(mode)+":"+sshURI)
	return nil
}

type fakeTunnel struct {
	started []int
	stopped []int
	nextPID int
}

func newFakeTunnel() *fakeTunnel {
	return &fakeTunnel{nextPID: 9001}
}

func (f *fakeTunnel) StartReverseTunnel(_ context.Context, _ int, _, _ string, llmPort int) (int, error) {
	f.started = append(f.started, llmPort)
	pid := f.nextPID
	f.nextPID++
	return pid, nil
}

func (f *fakeTunnel) Stop(pid int) error {
	f.stopped = append(f.stopped, pid)
	return nil
}

func newTestApp(t *testing.T, fakeS *fakeSBX, fakeR *fakeRex) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	tmp := t.TempDir()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	app := &App{
		ConfigPath:  filepath.Join(tmp, "workspaces.json"),
		KeysDir:     filepath.Join(tmp, "keys"),
		Stdout:      stdout,
		Stderr:      stderr,
		Stdin:       strings.NewReader(""),
		SBX:         fakeS,
		Rex:         fakeR,
		Tunnel:      newFakeTunnel(),
		PortChecker: func(int) bool { return true },
		Now:         func() time.Time { return time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC) },
	}
	return app, stdout, stderr
}

func TestUpLsAttachDownRmLifecycle(t *testing.T) {
	wsDir := t.TempDir()
	fakeS := newFakeSBX()
	fakeS.execOut["rex server start --tailscale --tailscale-hostname=rex-alpha"] = "Tailscale URL: https://rex-alpha.tailnet.ts.net\n"
	fakeR := newFakeRex()
	app, stdout, stderr := newTestApp(t, fakeS, fakeR)

	// 1. up with --tailscale
	code := app.Run(context.Background(), []string{"up", wsDir, "--name", "alpha", "--tailscale"})
	if code != ExitOK {
		t.Fatalf("up exit=%d, stderr=%s", code, stderr.String())
	}
	if len(fakeS.runCalls) != 1 || fakeS.runCalls[0].SSHPort != 2222 {
		t.Fatalf("unexpected runCalls: %+v", fakeS.runCalls)
	}
	if fakeR.registered["alpha"] != "ssh://agent@127.0.0.1:2222" {
		t.Fatalf("unexpected registered host: %+v", fakeR.registered)
	}

	// 2. idempotent second up does not call sbx run again
	stdout.Reset()
	code = app.Run(context.Background(), []string{"up", wsDir, "--name", "alpha", "--tailscale"})
	if code != ExitOK || len(fakeS.runCalls) != 1 {
		t.Fatalf("idempotent up failed: code=%d runCalls=%d", code, len(fakeS.runCalls))
	}

	// 3. ls --json reports running + tailscale URL
	stdout.Reset()
	code = app.Run(context.Background(), []string{"--json", "ls"})
	if code != ExitOK {
		t.Fatalf("ls exit=%d, stderr=%s", code, stderr.String())
	}
	var entries []lsEntry
	if err := json.Unmarshal(stdout.Bytes(), &entries); err != nil {
		t.Fatalf("unmarshal ls json: %v", err)
	}
	if len(entries) != 1 || entries[0].Status != "running" || entries[0].Tailscale != "https://rex-alpha.tailnet.ts.net" {
		t.Fatalf("unexpected ls entries: %+v", entries)
	}

	// 4. attach --tty and --gui reminder
	code = app.Run(context.Background(), []string{"attach", "alpha", "--tty"})
	if code != ExitOK || len(fakeR.attached) != 1 || fakeR.attached[0] != "tty:ssh://agent@127.0.0.1:2222" {
		t.Fatalf("attach failed: code=%d attached=%+v", code, fakeR.attached)
	}
	stdout.Reset()
	code = app.Run(context.Background(), []string{"attach", "alpha", "--gui"})
	if code != ExitOK || !strings.Contains(stdout.String(), `select host "alpha"`) {
		t.Fatalf("expected GUI host reminder, got code=%d stdout=%q", code, stdout.String())
	}

	// 5. down --rm
	code = app.Run(context.Background(), []string{"down", "alpha", "--rm"})
	if code != ExitOK {
		t.Fatalf("down --rm exit=%d, stderr=%s", code, stderr.String())
	}
	reg, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(reg.Workspaces) != 0 {
		t.Fatalf("expected workspace removed from registry, got %+v", reg.Workspaces)
	}
}

func TestUpPathConflictReturnsExit2(t *testing.T) {
	ws1 := t.TempDir()
	ws2 := t.TempDir()
	fakeS := newFakeSBX()
	fakeR := newFakeRex()
	app, _, _ := newTestApp(t, fakeS, fakeR)

	if code := app.Run(context.Background(), []string{"up", ws1, "--name", "shared"}); code != ExitOK {
		t.Fatalf("first up failed: %d", code)
	}
	if code := app.Run(context.Background(), []string{"up", ws2, "--name", "shared"}); code != ExitInvalidArgs {
		t.Fatalf("expected ExitInvalidArgs (%d) on path conflict, got %d", ExitInvalidArgs, code)
	}
}

func TestAttachMutuallyExclusiveFlags(t *testing.T) {
	fakeS := newFakeSBX()
	fakeR := newFakeRex()
	app, _, _ := newTestApp(t, fakeS, fakeR)

	if code := app.Run(context.Background(), []string{"attach", "alpha", "--gui", "--tty"}); code != ExitInvalidArgs {
		t.Fatalf("expected ExitInvalidArgs (%d), got %d", ExitInvalidArgs, code)
	}
}

func TestUpWithHostLLMStartsAndStopsTunnel(t *testing.T) {
	wsDir := t.TempDir()
	fakeS := newFakeSBX()
	fakeR := newFakeRex()
	fakeT := newFakeTunnel()
	app, stdout, stderr := newTestApp(t, fakeS, fakeR)
	app.Tunnel = fakeT

	code := app.Run(context.Background(), []string{"up", wsDir, "--name", "llmws", "--host-llm", "11434", "--host-llm-model", "llama3.2"})
	if code != ExitOK {
		t.Fatalf("up --host-llm exit=%d, stderr=%s", code, stderr.String())
	}
	if len(fakeT.started) != 1 || fakeT.started[0] != 11434 {
		t.Fatalf("expected tunnel started for port 11434, got %+v", fakeT.started)
	}
	if !strings.Contains(stdout.String(), "host-llm: http://127.0.0.1:11434/v1 (model: llama3.2)") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}

	reg, err := config.Load(app.ConfigPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	ws := reg.Workspaces["llmws"]
	if ws == nil || ws.HostLLMTunnelPID != 9001 || ws.HostLLMModel != "llama3.2" {
		t.Fatalf("unexpected workspace host-llm metadata: %+v", ws)
	}

	if code := app.Run(context.Background(), []string{"down", "llmws", "--rm"}); code != ExitOK {
		t.Fatalf("down exit=%d", code)
	}
	if len(fakeT.stopped) != 1 || fakeT.stopped[0] != 9001 {
		t.Fatalf("expected tunnel pid 9001 stopped, got %+v", fakeT.stopped)
	}
}

func TestUpRestartsStoppedExistingSandbox(t *testing.T) {
	wsDir := t.TempDir()
	fakeS := newFakeSBX()
	fakeR := newFakeRex()
	app, _, stderr := newTestApp(t, fakeS, fakeR)

	if code := app.Run(context.Background(), []string{"up", wsDir, "--name", "alpha"}); code != ExitOK {
		t.Fatalf("initial up failed: %d (%s)", code, stderr.String())
	}
	if code := app.Run(context.Background(), []string{"down", "alpha"}); code != ExitOK {
		t.Fatalf("down failed: %d (%s)", code, stderr.String())
	}
	if code := app.Run(context.Background(), []string{"up", wsDir, "--name", "alpha"}); code != ExitOK {
		t.Fatalf("restart up failed: %d (%s)", code, stderr.String())
	}
	if len(fakeS.runCalls) != 1 || len(fakeS.restartCalls) != 1 || fakeS.restartCalls[0] != "rex-alpha" {
		t.Fatalf("expected 1 Run and 1 StartExisting(rex-alpha), got run=%d restart=%+v", len(fakeS.runCalls), fakeS.restartCalls)
	}
}
