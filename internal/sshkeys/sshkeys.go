package sshkeys

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DefaultKeysDir returns ~/.config/rexctl/keys.
func DefaultKeysDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "rexctl", "keys"), nil
}

// KeyPaths returns the private and public key file paths for wsName.
func KeyPaths(keysDir, wsName string) (privPath, pubPath string) {
	privPath = filepath.Join(keysDir, wsName+"_ed25519")
	pubPath = privPath + ".pub"
	return privPath, pubPath
}

// EnsureKeypair generates a workspace-scoped Ed25519 keypair if it does not already exist,
// returning the private key path and public key contents.
func EnsureKeypair(keysDir, wsName string) (string, string, error) {
	if err := os.MkdirAll(keysDir, 0o700); err != nil {
		return "", "", fmt.Errorf("create keys dir %s: %w", keysDir, err)
	}

	privPath, pubPath := KeyPaths(keysDir, wsName)
	if _, err := os.Stat(privPath); errors.Is(err, os.ErrNotExist) {
		cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-C", "rexctl-"+wsName, "-f", privPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", "", fmt.Errorf("ssh-keygen failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
	} else if err != nil {
		return "", "", fmt.Errorf("stat private key %s: %w", privPath, err)
	}

	if err := os.Chmod(privPath, 0o600); err != nil {
		return "", "", fmt.Errorf("chmod private key %s: %w", privPath, err)
	}
	pubBytes, err := os.ReadFile(pubPath)
	if err != nil {
		return "", "", fmt.Errorf("read public key %s: %w", pubPath, err)
	}
	return privPath, strings.TrimSpace(string(pubBytes)), nil
}

// RemoveKeypair deletes the workspace-scoped private and public keys if present.
func RemoveKeypair(keysDir, wsName string) error {
	privPath, pubPath := KeyPaths(keysDir, wsName)
	for _, p := range []string{privPath, pubPath} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove key %s: %w", p, err)
		}
	}
	return nil
}

// AddToAgent loads privPath into the running ssh-agent (best-effort).
func AddToAgent(privPath string) {
	_ = exec.Command("ssh-add", privPath).Run()
}

// RemoveFromAgent unloads privPath from the running ssh-agent (best-effort).
func RemoveFromAgent(privPath string) {
	_ = exec.Command("ssh-add", "-d", privPath).Run()
}

// RefreshKnownHost updates ~/.ssh/known_hosts for [127.0.0.1]:<port> (best-effort)
// so recycled ports do not trigger host-key mismatch or interactive yes/no prompts.
func RefreshKnownHost(port int) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return
	}
	knownHosts := filepath.Join(sshDir, "known_hosts")
	target := fmt.Sprintf("[127.0.0.1]:%d", port)
	_ = exec.Command("ssh-keygen", "-f", knownHosts, "-R", target).Run()

	out, err := exec.Command("ssh-keyscan", "-p", fmt.Sprintf("%d", port), "-t", "ed25519", "127.0.0.1").Output()
	if err != nil || len(out) == 0 {
		return
	}
	f, err := os.OpenFile(knownHosts, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.Write(out)
}
