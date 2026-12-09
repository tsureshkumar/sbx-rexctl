package sshkeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAndRemoveKeypair(t *testing.T) {
	keysDir := filepath.Join(t.TempDir(), "keys")

	privPath, pubKey, err := EnsureKeypair(keysDir, "ws-alpha")
	if err != nil {
		t.Fatalf("EnsureKeypair() error = %v", err)
	}
	if !strings.HasPrefix(pubKey, "ssh-ed25519 ") {
		t.Fatalf("unexpected public key: %q", pubKey)
	}

	info, err := os.Stat(privPath)
	if err != nil {
		t.Fatalf("Stat(privPath) error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("privKey perm = %o, want 0600", perm)
	}

	// Idempotent second call returns identical key.
	privPath2, pubKey2, err := EnsureKeypair(keysDir, "ws-alpha")
	if err != nil {
		t.Fatalf("second EnsureKeypair() error = %v", err)
	}
	if privPath2 != privPath || pubKey2 != pubKey {
		t.Fatalf("idempotency mismatch: got (%q, %q), want (%q, %q)", privPath2, pubKey2, privPath, pubKey)
	}

	if err := RemoveKeypair(keysDir, "ws-alpha"); err != nil {
		t.Fatalf("RemoveKeypair() error = %v", err)
	}
	if _, err := os.Stat(privPath); !os.IsNotExist(err) {
		t.Fatalf("expected privPath to be removed, got err=%v", err)
	}
}
