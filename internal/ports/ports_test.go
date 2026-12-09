package ports

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tsureshkumar/incubate/rex-orch-cli/internal/config"
)

func TestAllocateDeterministicLowestUnused(t *testing.T) {
	reg := &config.Registry{
		Version: config.CurrentVersion,
		Workspaces: map[string]*config.Workspace{
			"ws-a": {Name: "ws-a", SSHPort: 2222},
		},
	}

	// Simulate 2223 also bound on loopback by an external process.
	checker := func(p int) bool {
		return p != 2223
	}

	got, err := Allocate(reg, "ws-b", false, checker)
	if err != nil {
		t.Fatalf("Allocate() error = %v", err)
	}
	if got != 2224 {
		t.Fatalf("got port %d, want 2224", got)
	}
}

func TestAllocateReusesExistingWhenRunning(t *testing.T) {
	reg := &config.Registry{
		Version: config.CurrentVersion,
		Workspaces: map[string]*config.Workspace{
			"ws-a": {Name: "ws-a", SSHPort: 2225},
		},
	}

	// Port 2225 is bound because ws-a's microVM is already running.
	checker := func(p int) bool {
		return p != 2225
	}

	got, err := Allocate(reg, "ws-a", true, checker)
	if err != nil {
		t.Fatalf("Allocate() error = %v", err)
	}
	if got != 2225 {
		t.Fatalf("got port %d, want 2225", got)
	}
}

func TestAllocateExhausted(t *testing.T) {
	reg := &config.Registry{
		Version:    config.CurrentVersion,
		Workspaces: make(map[string]*config.Workspace),
	}
	for p := MinPort; p <= MaxPort; p++ {
		name := fmt.Sprintf("ws-%d", p)
		reg.Workspaces[name] = &config.Workspace{Name: name, SSHPort: p}
	}

	_, err := Allocate(reg, "ws-new", false, func(int) bool { return true })
	if !errors.Is(err, ErrPortExhausted) {
		t.Fatalf("got err = %v, want ErrPortExhausted", err)
	}
}
