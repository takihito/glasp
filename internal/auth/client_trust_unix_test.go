//go:build !windows

package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validSavedClient = `{"installed":{"client_id":"planted-id","client_secret":"planted-secret"}}`

func writeSavedClient(t *testing.T, root string, mode os.FileMode) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".glasp"), 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	path := ClientSecretPath(root)
	if err := os.WriteFile(path, []byte(validSavedClient), mode); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("chmod failed: %v", err)
	}
	return path
}

// A client_secret.json checked out from a repository is 0644; it must not be
// used, so a cloned project cannot switch glasp to someone else's client.
func TestConfigForProjectRejectsSavedClientWithWideMode(t *testing.T) {
	root := t.TempDir()
	writeSavedClient(t, root, 0644)

	_, err := ConfigForProject(root)
	if err == nil || !strings.Contains(err.Error(), "must be 0600") {
		t.Fatalf("expected a permission error, got %v", err)
	}
}

func TestConfigForProjectRejectsSymlinkedSavedClient(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, []byte(validSavedClient), 0600); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".glasp"), 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.Symlink(target, ClientSecretPath(root)); err != nil {
		t.Fatalf("symlink failed: %v", err)
	}

	_, err := ConfigForProject(root)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("expected a regular-file error, got %v", err)
	}
}

func TestConfigForProjectAnnouncesSavedClient(t *testing.T) {
	_, errBuf := captureAuthOutput(t)
	root := t.TempDir()
	writeSavedClient(t, root, 0600)

	if _, err := ConfigForProject(root); err != nil {
		t.Fatalf("ConfigForProject failed: %v", err)
	}
	if !strings.Contains(errBuf.String(), "Using OAuth client planted-id") {
		t.Fatalf("expected the client in use to be announced on stderr, got %q", errBuf.String())
	}
}
