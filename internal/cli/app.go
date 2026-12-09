package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/config"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/ports"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/rexclient"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/sbx"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/sshkeys"
	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/tunnel"
)

const (
	ExitOK            = 0
	ExitRuntime       = 1
	ExitInvalidArgs   = 2
	ExitNotFound      = 3
	ExitPortExhausted = 4
)

var tailscaleURLPattern = regexp.MustCompile(`https://[A-Za-z0-9.-]+\.ts\.net[^\s]*`)

// ExitError carries a deterministic process exit code.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

func exitErr(code int, format string, args ...any) error {
	return &ExitError{Code: code, Err: fmt.Errorf(format, args...)}
}

// App holds dependencies for rexctl command execution.
type App struct {
	ConfigPath  string
	KeysDir     string
	JSON        bool
	Verbose     bool
	Stdout      io.Writer
	Stderr      io.Writer
	Stdin       io.Reader
	SBX         sbx.Runner
	Rex         rexclient.Client
	Tunnel      tunnel.Manager
	PortChecker ports.AvailabilityChecker
	Now         func() time.Time
}

// NewDefaultApp constructs an App wired to real sbx/rex subprocess runners.
func NewDefaultApp() (*App, error) {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return nil, err
	}
	keysDir, err := sshkeys.DefaultKeysDir()
	if err != nil {
		return nil, err
	}
	return &App{
		ConfigPath:  cfgPath,
		KeysDir:     keysDir,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Stdin:       os.Stdin,
		PortChecker: ports.DefaultChecker,
		Now:         func() time.Time { return time.Now().UTC() },
	}, nil
}

// Run parses global flags and dispatches to the requested subcommand.
func (a *App) Run(ctx context.Context, args []string) int {
	err := a.runErr(ctx, args)
	if err == nil {
		return ExitOK
	}
	var ee *ExitError
	if errors.As(err, &ee) {
		if ee.Err != nil && ee.Err.Error() != "" {
			_, _ = fmt.Fprintf(a.Stderr, "error: %v\n", ee.Err)
		}
		return ee.Code
	}
	_, _ = fmt.Fprintf(a.Stderr, "error: %v\n", err)
	return ExitRuntime
}

func (a *App) ensureRunners() {
	if a.SBX == nil {
		a.SBX = sbx.NewExecRunner(a.Verbose, a.Stderr)
	}
	if a.Rex == nil {
		a.Rex = rexclient.NewExecClient(a.Verbose, a.Stderr)
	}
	if a.Tunnel == nil {
		a.Tunnel = tunnel.NewSSHManager(a.Verbose, a.Stderr)
	}
	if a.PortChecker == nil {
		a.PortChecker = ports.DefaultChecker
	}
	if a.Now == nil {
		a.Now = func() time.Time { return time.Now().UTC() }
	}
}

func (a *App) runErr(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("rexctl", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var cfgOverride string
	var jsonOut bool
	var verbose bool
	fs.StringVar(&cfgOverride, "config", "", "Override workspaces.json path")
	fs.BoolVar(&jsonOut, "json", false, "Emit JSON output")
	fs.BoolVar(&verbose, "verbose", false, "Log underlying sbx and rex commands")
	fs.BoolVar(&verbose, "v", false, "Log underlying sbx and rex commands")
	fs.Usage = func() {
		_, _ = fmt.Fprintf(a.Stderr, "Usage: rexctl [--config <path>] [--json] [--verbose|-v] <up|attach|ls|exec|down> [args]\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}
	if cfgOverride != "" {
		a.ConfigPath = cfgOverride
	}
	a.JSON = jsonOut
	a.Verbose = verbose
	a.ensureRunners()

	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return exitErr(ExitInvalidArgs, "missing subcommand")
	}

	sub, subArgs := rest[0], rest[1:]
	switch sub {
	case "up":
		return a.cmdUp(ctx, subArgs)
	case "attach":
		return a.cmdAttach(ctx, subArgs)
	case "ls":
		return a.cmdLs(ctx, subArgs)
	case "exec":
		return a.cmdExec(ctx, subArgs)
	case "down":
		return a.cmdDown(ctx, subArgs)
	default:
		fs.Usage()
		return exitErr(ExitInvalidArgs, "unknown subcommand %q", sub)
	}
}

func (a *App) cmdUp(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var wsName string
	var tailscale bool
	var template string
	var hostLLM string
	var hostLLMModel string
	fs.StringVar(&wsName, "name", "", "Workspace name")
	fs.BoolVar(&tailscale, "tailscale", false, "Enable Tailscale MagicDNS on rex server")
	fs.StringVar(&template, "template", config.DefaultTemplate, "sbx microVM template image")
	fs.StringVar(&hostLLM, "host-llm", "", "Host LLM port (e.g. 11434) or URL to bridge into the microVM")
	fs.StringVar(&hostLLMModel, "host-llm-model", "", "Default model ID for --host-llm")
	var pos []string
	if err := parseInterspersed(fs, args, &pos); err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}
	if len(pos) != 1 {
		return exitErr(ExitInvalidArgs, "usage: rexctl up <path> [--name <ws>] [--tailscale] [--template <image>]")
	}

	canonicalPath, err := canonicalizeWorkspaceDir(pos[0])
	if err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}

	if wsName == "" {
		wsName, err = config.SanitizeWorkspaceName(filepath.Base(canonicalPath))
		if err != nil {
			return exitErr(ExitInvalidArgs, "%v", err)
		}
	} else if err := config.ValidateWorkspaceName(wsName); err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}

	reg, err := config.Load(a.ConfigPath)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}

	if existing := reg.Workspaces[wsName]; existing != nil && existing.HostPath != canonicalPath {
		return exitErr(ExitInvalidArgs, "workspace %q already registered to %s (conflicts with %s)", wsName, existing.HostPath, canonicalPath)
	}

	sandboxName := "rex-" + wsName
	liveMap, err := a.liveStatusMap(ctx)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	if _, existsInSBX := liveMap[sandboxName]; existsInSBX && reg.Workspaces[wsName] == nil {
		return exitErr(ExitInvalidArgs, "orphan sandbox %q already exists in sbx; remove it with: sbx rm %s", sandboxName, sandboxName)
	}
	_, existsInSBX := liveMap[sandboxName]
	isRunning := liveMap[sandboxName] == "running"

	port, err := ports.Allocate(reg, wsName, isRunning, a.PortChecker)
	if err != nil {
		if errors.Is(err, ports.ErrPortExhausted) {
			return exitErr(ExitPortExhausted, "%v", err)
		}
		return exitErr(ExitRuntime, "%v", err)
	}

	privKeyPath, pubKey, err := sshkeys.EnsureKeypair(a.KeysDir, wsName)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}

	if !isRunning {
		if existsInSBX {
			if err := a.SBX.StartExisting(ctx, sandboxName); err != nil {
				return exitErr(ExitRuntime, "%v", err)
			}
		} else {
			if err := a.SBX.Run(ctx, sbx.RunOptions{
				SandboxName: sandboxName,
				SSHPort:     port,
				Template:    template,
				HostPath:    canonicalPath,
			}); err != nil {
				return exitErr(ExitRuntime, "%v", err)
			}
		}
	}

	if err := a.injectAuthorizedKey(ctx, sandboxName, pubKey); err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	sshkeys.AddToAgent(privKeyPath)
	sshkeys.RefreshKnownHost(port)

	var hostLLMEndpoint string
	var tunnelPID int
	if hostLLM != "" {
		var llmPort int
		hostLLMEndpoint, llmPort, err = tunnel.ResolveEndpoint(hostLLM)
		if err != nil {
			return exitErr(ExitInvalidArgs, "%v", err)
		}
		if hostLLMModel == "" {
			hostLLMModel = tunnel.DefaultHostLLMModel
		}
		if prev := reg.Workspaces[wsName]; prev != nil && prev.HostLLMTunnelPID > 0 {
			_ = a.Tunnel.Stop(prev.HostLLMTunnelPID)
		}
		if llmPort > 0 {
			tunnelPID, err = a.Tunnel.StartReverseTunnel(ctx, port, config.DefaultSSHUser, privKeyPath, llmPort)
			if err != nil {
				return exitErr(ExitRuntime, "%v", err)
			}
		}
		if err := a.configurePiHostLLM(ctx, sandboxName, hostLLMEndpoint, hostLLMModel); err != nil {
			_ = a.Tunnel.Stop(tunnelPID)
			return exitErr(ExitRuntime, "configure pi host-llm: %v", err)
		}
	} else {
		hostLLMModel = ""
	}

	rexArgs := []string{"rex", "server", "start"}
	tsHost := ""
	if tailscale {
		tsHost = sandboxName
		rexArgs = append(rexArgs, "--tailscale", "--tailscale-hostname="+tsHost)
	}
	rexOut, err := a.SBX.ExecOutput(ctx, sandboxName, rexArgs)
	if err != nil {
		return exitErr(ExitRuntime, "start rex server: %v", err)
	}
	tsURL := tailscaleURLPattern.FindString(rexOut)

	sshURI := fmt.Sprintf("ssh://%s@127.0.0.1:%d", config.DefaultSSHUser, port)
	if err := a.Rex.RegisterHost(ctx, wsName, sshURI); err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}

	now := a.Now()
	createdAt := now
	if prev := reg.Workspaces[wsName]; prev != nil && !prev.CreatedAt.IsZero() {
		createdAt = prev.CreatedAt
	}
	ws := &config.Workspace{
		Name:              wsName,
		SandboxName:       sandboxName,
		HostPath:          canonicalPath,
		SSHPort:           port,
		SSHUser:           config.DefaultSSHUser,
		SSHKeyPath:        privKeyPath,
		TailscaleEnabled:  tailscale,
		TailscaleHostname: tsHost,
		TailscaleURL:      tsURL,
		HostLLMEndpoint:   hostLLMEndpoint,
		HostLLMModel:      hostLLMModel,
		HostLLMTunnelPID:  tunnelPID,
		Template:          template,
		CreatedAt:         createdAt,
		UpdatedAt:         now,
	}
	reg.Workspaces[wsName] = ws
	if err := config.Save(a.ConfigPath, reg); err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}

	if a.JSON {
		return writeJSON(a.Stdout, ws)
	}
	_, _ = fmt.Fprintf(a.Stdout, "workspace %s ready (%s)\n", wsName, sshURI)
	if tsURL != "" {
		_, _ = fmt.Fprintf(a.Stdout, "tailscale: %s\n", tsURL)
	}
	if hostLLMEndpoint != "" {
		_, _ = fmt.Fprintf(a.Stdout, "host-llm: %s (model: %s)\n", hostLLMEndpoint, hostLLMModel)
	}
	return nil
}

func (a *App) cmdAttach(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("attach", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var useGUI bool
	var useTTY bool
	fs.BoolVar(&useGUI, "gui", false, "Attach using macOS Rex GUI (default)")
	fs.BoolVar(&useTTY, "tty", false, "Attach in current terminal")
	var pos []string
	if err := parseInterspersed(fs, args, &pos); err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}
	if useGUI && useTTY {
		return exitErr(ExitInvalidArgs, "--gui and --tty are mutually exclusive")
	}
	if len(pos) != 1 {
		return exitErr(ExitInvalidArgs, "usage: rexctl attach <ws> [--gui | --tty]")
	}
	wsName := pos[0]

	reg, err := config.Load(a.ConfigPath)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	ws := reg.Workspaces[wsName]
	if ws == nil {
		return exitErr(ExitNotFound, "workspace %q not found", wsName)
	}

	liveMap, err := a.liveStatusMap(ctx)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	if liveMap[ws.SandboxName] != "running" {
		return exitErr(ExitNotFound, "workspace %q is not running (run: rexctl up %s)", wsName, ws.HostPath)
	}

	mode := rexclient.AttachGUI
	if useTTY {
		mode = rexclient.AttachTTY
	}
	sshURI := fmt.Sprintf("ssh://%s@127.0.0.1:%d", ws.SSHUser, ws.SSHPort)
	if err := a.Rex.Attach(ctx, sshURI, ws.SSHKeyPath, ws.HostPath, mode); err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	if mode == rexclient.AttachGUI {
		_, _ = fmt.Fprintf(a.Stdout, "opened Rex app — select host %q (%s) in Rex before running commands (do not use Local)\n", wsName, sshURI)
	}
	return nil
}

type lsEntry struct {
	Workspace string `json:"workspace"`
	Status    string `json:"status"`
	HostPath  string `json:"host_path"`
	SSH       string `json:"ssh"`
	Tailscale string `json:"tailscale"`
}

func (a *App) cmdLs(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	if err := fs.Parse(args); err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}

	reg, err := config.Load(a.ConfigPath)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	liveMap, err := a.liveStatusMap(ctx)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}

	seenSandboxes := make(map[string]bool)
	var entries []lsEntry
	for name, ws := range reg.Workspaces {
		seenSandboxes[ws.SandboxName] = true
		status := "missing"
		if s, ok := liveMap[ws.SandboxName]; ok {
			status = s
		}
		ts := "-"
		if ws.TailscaleURL != "" {
			ts = ws.TailscaleURL
		} else if ws.TailscaleHostname != "" {
			ts = ws.TailscaleHostname
		}
		entries = append(entries, lsEntry{
			Workspace: name,
			Status:    status,
			HostPath:  ws.HostPath,
			SSH:       fmt.Sprintf("127.0.0.1:%d", ws.SSHPort),
			Tailscale: ts,
		})
	}

	for sbxName, sbxStatus := range liveMap {
		if seenSandboxes[sbxName] || !strings.HasPrefix(sbxName, "rex-") {
			continue
		}
		entries = append(entries, lsEntry{
			Workspace: strings.TrimPrefix(sbxName, "rex-"),
			Status:    "orphan(" + sbxStatus + ")",
			HostPath:  "-",
			SSH:       "-",
			Tailscale: "-",
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Workspace < entries[j].Workspace
	})

	if a.JSON {
		return writeJSON(a.Stdout, entries)
	}

	tw := tabwriter.NewWriter(a.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "WORKSPACE\tSTATUS\tHOST PATH\tSSH PORT\tTAILSCALE")
	for _, e := range entries {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", e.Workspace, e.Status, e.HostPath, e.SSH, e.Tailscale)
	}
	return tw.Flush()
}

func (a *App) cmdExec(ctx context.Context, args []string) error {
	if len(args) < 3 {
		return exitErr(ExitInvalidArgs, "usage: rexctl exec <ws> -- <cmd...>")
	}
	wsName := args[0]
	if args[1] != "--" {
		return exitErr(ExitInvalidArgs, "usage: rexctl exec <ws> -- <cmd...>")
	}
	command := args[2:]

	reg, err := config.Load(a.ConfigPath)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	ws := reg.Workspaces[wsName]
	if ws == nil {
		return exitErr(ExitNotFound, "workspace %q not found", wsName)
	}
	liveMap, err := a.liveStatusMap(ctx)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	if liveMap[ws.SandboxName] != "running" {
		return exitErr(ExitNotFound, "workspace %q is not running", wsName)
	}

	code, err := a.SBX.Exec(ctx, ws.SandboxName, command, sbx.IOStreams{
		Stdin:  a.Stdin,
		Stdout: a.Stdout,
		Stderr: a.Stderr,
	})
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	if code != 0 {
		return &ExitError{Code: code, Err: errors.New("")}
	}
	return nil
}

func (a *App) cmdDown(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("down", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var remove bool
	fs.BoolVar(&remove, "rm", false, "Remove microVM, registry entry, and workspace SSH key")
	var pos []string
	if err := parseInterspersed(fs, args, &pos); err != nil {
		return exitErr(ExitInvalidArgs, "%v", err)
	}
	if len(pos) != 1 {
		return exitErr(ExitInvalidArgs, "usage: rexctl down <ws> [--rm]")
	}
	wsName := pos[0]

	reg, err := config.Load(a.ConfigPath)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	ws := reg.Workspaces[wsName]
	if ws == nil {
		return exitErr(ExitNotFound, "workspace %q not found", wsName)
	}

	if ws.HostLLMTunnelPID > 0 {
		_ = a.Tunnel.Stop(ws.HostLLMTunnelPID)
		ws.HostLLMTunnelPID = 0
		if !remove {
			_ = config.Save(a.ConfigPath, reg)
		}
	}

	liveMap, err := a.liveStatusMap(ctx)
	if err != nil {
		return exitErr(ExitRuntime, "%v", err)
	}
	if liveMap[ws.SandboxName] == "running" {
		stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, _ = a.SBX.ExecOutput(stopCtx, ws.SandboxName, []string{"rex", "server", "stop"})
		cancel()
		if err := a.SBX.Stop(ctx, ws.SandboxName); err != nil {
			return exitErr(ExitRuntime, "%v", err)
		}
	}

	if remove {
		if _, exists := liveMap[ws.SandboxName]; exists {
			if err := a.SBX.Remove(ctx, ws.SandboxName); err != nil {
				return exitErr(ExitRuntime, "%v", err)
			}
		}
		_ = a.Rex.UnregisterHost(ctx, wsName)
		delete(reg.Workspaces, wsName)
		if err := config.Save(a.ConfigPath, reg); err != nil {
			return exitErr(ExitRuntime, "%v", err)
		}
		if err := sshkeys.RemoveKeypair(a.KeysDir, wsName); err != nil {
			return exitErr(ExitRuntime, "%v", err)
		}
		sshkeys.RemoveFromAgent(ws.SSHKeyPath)
	}

	if a.JSON {
		return writeJSON(a.Stdout, map[string]any{
			"workspace": wsName,
			"removed":   remove,
		})
	}
	if remove {
		_, _ = fmt.Fprintf(a.Stdout, "workspace %s stopped and removed\n", wsName)
	} else {
		_, _ = fmt.Fprintf(a.Stdout, "workspace %s stopped\n", wsName)
	}
	return nil
}

func (a *App) liveStatusMap(ctx context.Context) (map[string]string, error) {
	items, err := a.SBX.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(items))
	for _, it := range items {
		out[it.Name] = strings.ToLower(it.Status)
	}
	return out, nil
}

func (a *App) injectAuthorizedKey(ctx context.Context, sandboxName, pubKey string) error {
	script := fmt.Sprintf(`
set -e
mkdir -p /home/agent/.ssh
chmod 700 /home/agent/.ssh
touch /home/agent/.ssh/authorized_keys
chmod 600 /home/agent/.ssh/authorized_keys
grep -qxF %q /home/agent/.ssh/authorized_keys || printf '%%s\n' %q >> /home/agent/.ssh/authorized_keys
if command -v chown >/dev/null 2>&1 && [ "$(id -u)" = "0" ]; then
  chown -R agent:agent /home/agent/.ssh
fi
if ! pgrep -x sshd >/dev/null 2>&1; then
  if [ "$(id -u)" = "0" ]; then
    mkdir -p /run/sshd && chmod 0755 /run/sshd
    [ -f /etc/ssh/ssh_host_ed25519_key ] || ssh-keygen -A
    /usr/sbin/sshd
  else
    sudo -n mkdir -p /run/sshd && sudo -n chmod 0755 /run/sshd
    [ -f /etc/ssh/ssh_host_ed25519_key ] || sudo -n ssh-keygen -A
    sudo -n /usr/sbin/sshd
  fi
fi
`, pubKey, pubKey)
	_, err := a.SBX.ExecOutput(ctx, sandboxName, []string{"bash", "-c", script})
	return err
}

func (a *App) configurePiHostLLM(ctx context.Context, sandboxName, endpoint, model string) error {
	modelsDoc := map[string]any{
		"providers": map[string]any{
			"host-llm": map[string]any{
				"baseUrl": endpoint,
				"api":     "openai-completions",
				"apiKey":  "host-llm",
				"models": []map[string]any{
					{"id": model},
				},
			},
		},
	}
	settingsDoc := map[string]any{
		"defaultProvider": "host-llm",
		"defaultModel":    model,
	}
	modelsJSON, err := json.MarshalIndent(modelsDoc, "", "  ")
	if err != nil {
		return err
	}
	settingsJSON, err := json.MarshalIndent(settingsDoc, "", "  ")
	if err != nil {
		return err
	}

	script := fmt.Sprintf(`
set -e
mkdir -p /home/agent/.pi/agent
cat <<'EOF' > /home/agent/.pi/agent/models.json
%s
EOF
cat <<'EOF' > /home/agent/.pi/agent/settings.json
%s
EOF
if command -v chown >/dev/null 2>&1 && [ "$(id -u)" = "0" ]; then
  chown -R agent:agent /home/agent/.pi
fi
`, string(modelsJSON), string(settingsJSON))
	_, err = a.SBX.ExecOutput(ctx, sandboxName, []string{"bash", "-c", script})
	return err
}

func canonicalizeWorkspaceDir(raw string) (string, error) {
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", raw, err)
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("canonicalize path %q: %w", raw, err)
	}
	info, err := os.Stat(realPath)
	if err != nil {
		return "", fmt.Errorf("stat %q: %w", realPath, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("path %q is not a directory", realPath)
	}
	if realPath == "/" {
		return "", errors.New("refusing to mount root filesystem /")
	}
	if home, err := os.UserHomeDir(); err == nil && realPath == home {
		return "", fmt.Errorf("refusing to mount entire home directory %s", home)
	}
	return realPath, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// parseInterspersed parses flags even when they appear after positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string, pos *[]string) error {
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		*pos = append(*pos, rest[0])
		args = rest[1:]
	}
	return nil
}
