package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadMissingReturnsEmptyRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent", "workspaces.json")
	reg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if reg.Version != CurrentVersion {
		t.Fatalf("Version = %d, want %d", reg.Version, CurrentVersion)
	}
	if len(reg.Workspaces) != 0 {
		t.Fatalf("Workspaces len = %d, want 0", len(reg.Workspaces))
	}
}

func TestSaveAndLoadAtomicPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "rexctl")
	path := filepath.Join(dir, "workspaces.json")
	now := time.Now().UTC().Truncate(time.Second)

	reg := &Registry{
		Version: CurrentVersion,
		Workspaces: map[string]*Workspace{
			"ws-alpha": {
				Name:        "ws-alpha",
				SandboxName: "rex-ws-alpha",
				HostPath:    "/tmp/ws-alpha",
				SSHPort:     2222,
				SSHUser:     DefaultSSHUser,
				Template:    DefaultTemplate,
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		},
	}

	if err := Save(path, reg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file perm = %o, want 0600", perm)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	ws := loaded.Workspaces["ws-alpha"]
	if ws == nil || ws.SSHPort != 2222 || ws.SandboxName != "rex-ws-alpha" {
		t.Fatalf("loaded workspace mismatch: %+v", ws)
	}
}

func TestSanitizeAndValidateWorkspaceName(t *testing.T) {
	name, err := SanitizeWorkspaceName("My_Project.v2")
	if err != nil {
		t.Fatalf("SanitizeWorkspaceName() error = %v", err)
	}
	if name != "my-project-v2" {
		t.Fatalf("got %q, want %q", name, "my-project-v2")
	}

	if err := ValidateWorkspaceName("Invalid_Name"); err == nil {
		t.Fatal("expected error for invalid workspace name")
	}
}
