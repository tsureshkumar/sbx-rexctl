package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	// CurrentVersion is the supported workspaces.json schema version.
	CurrentVersion = 1
	// DefaultTemplate is the default sbx microVM template image name.
	DefaultTemplate = "sbx-rex-pi"
	// DefaultSSHUser is the default non-root operator user inside sbx-rex-pi.
	DefaultSSHUser = "agent"
)

var validWorkspaceName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Workspace represents a registered rexctl workspace and its sandbox metadata.
type Workspace struct {
	Name              string    `json:"name"`
	SandboxName       string    `json:"sandbox_name"`
	HostPath          string    `json:"host_path"`
	SSHPort           int       `json:"ssh_port"`
	SSHUser           string    `json:"ssh_user"`
	SSHKeyPath        string    `json:"ssh_key_path"`
	TailscaleEnabled  bool      `json:"tailscale_enabled"`
	TailscaleHostname string    `json:"tailscale_hostname,omitempty"`
	TailscaleURL      string    `json:"tailscale_url,omitempty"`
	HostLLMEndpoint   string    `json:"host_llm_endpoint,omitempty"`
	HostLLMModel      string    `json:"host_llm_model,omitempty"`
	HostLLMTunnelPID  int       `json:"host_llm_tunnel_pid,omitempty"`
	Template          string    `json:"template"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// Registry is the root structure persisted to ~/.config/rexctl/workspaces.json.
type Registry struct {
	Version    int                   `json:"version"`
	Workspaces map[string]*Workspace `json:"workspaces"`
}

// DefaultConfigDir returns ~/.config/rexctl.
func DefaultConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "rexctl"), nil
}

// DefaultConfigPath returns ~/.config/rexctl/workspaces.json.
func DefaultConfigPath() (string, error) {
	dir, err := DefaultConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "workspaces.json"), nil
}

// ValidateWorkspaceName checks that name matches ^[a-z0-9][a-z0-9-]{0,31}$.
func ValidateWorkspaceName(name string) error {
	if !validWorkspaceName.MatchString(name) {
		return fmt.Errorf("invalid workspace name %q: must match ^[a-z0-9][a-z0-9-]{0,31}$", name)
	}
	return nil
}

// SanitizeWorkspaceName derives a valid workspace name from a directory basename.
func SanitizeWorkspaceName(raw string) (string, error) {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c >= 'A' && c <= 'Z':
			out = append(out, c+('a'-'A'))
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-':
			out = append(out, c)
		case c == '_' || c == '.' || c == ' ':
			out = append(out, '-')
		}
	}
	// Trim leading non-alphanumeric hyphens
	for len(out) > 0 && out[0] == '-' {
		out = out[1:]
	}
	if len(out) > 32 {
		out = out[:32]
	}
	name := string(out)
	if err := ValidateWorkspaceName(name); err != nil {
		return "", fmt.Errorf("cannot derive workspace name from %q: %w", raw, err)
	}
	return name, nil
}

// Load reads and validates the registry from path. If the file does not exist,
// an empty v1 Registry is returned.
func Load(path string) (*Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Registry{
				Version:    CurrentVersion,
				Workspaces: make(map[string]*Workspace),
			}, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if reg.Version != CurrentVersion {
		return nil, fmt.Errorf("unsupported config version %d (expected %d)", reg.Version, CurrentVersion)
	}
	if reg.Workspaces == nil {
		reg.Workspaces = make(map[string]*Workspace)
	}
	return &reg, nil
}

// Save writes reg atomically to path (0700 dir, 0600 file) via temp file + os.Rename.
func Save(path string, reg *Registry) error {
	if reg == nil {
		return errors.New("cannot save nil registry")
	}
	if reg.Version == 0 {
		reg.Version = CurrentVersion
	}
	if reg.Workspaces == nil {
		reg.Workspaces = make(map[string]*Workspace)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "workspaces-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename config file: %w", err)
	}
	cleanup = false
	return nil
}
