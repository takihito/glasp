package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteFileAtomicCreatesFileWithPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	if err := WriteFileAtomic(path, []byte("hello"), 0600); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("expected 'hello', got %q", data)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat failed: %v", err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("expected perm 0600, got %o", info.Mode().Perm())
		}
	}
}

func TestWriteFileAtomicReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("initial WriteFile failed: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0644); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(data) != "new" {
		t.Fatalf("expected 'new', got %q", data)
	}
	// No leftover temp or backup files.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected exactly 1 file in dir, got %d: %v", len(entries), entries)
	}
}

// A fixed backup filename next to the destination would silently clobber a
// user's own file, so replacement must never touch path+".bak".
func TestWriteFileAtomicPreservesUnrelatedBakFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Code.gs")
	userBak := filepath.Join(dir, "Code.gs.bak")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("initial WriteFile failed: %v", err)
	}
	if err := os.WriteFile(userBak, []byte("user data"), 0644); err != nil {
		t.Fatalf("writing user .bak failed: %v", err)
	}

	if err := WriteFileAtomic(path, []byte("new"), 0644); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}

	data, err := os.ReadFile(userBak)
	if err != nil {
		t.Fatalf("user's .bak file was deleted: %v", err)
	}
	if string(data) != "user data" {
		t.Fatalf("user's .bak file was modified: got %q", data)
	}
}

// The destination must never be absent during replacement: it is replaced by
// a single rename, so no .bak (or any other) leftover is created either.
func TestWriteFileAtomicLeavesNoLeftoverFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Code.gs")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("initial WriteFile failed: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0644); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "Code.gs" {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("expected only Code.gs to remain, got %v", names)
	}
}

func TestWriteFileAtomicFailsForMissingDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist", "file.txt")
	if err := WriteFileAtomic(path, []byte("data"), 0644); err == nil {
		t.Fatal("expected error for missing parent directory")
	}
}

func TestWriteFileAtomicPreparedRunsHookBeforeWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	var seen string
	err := WriteFileAtomicPrepared(path, []byte("data"), 0600, func(tempPath string) error {
		if filepath.Dir(tempPath) != dir {
			t.Errorf("temp file %s is not next to %s", tempPath, path)
		}
		data, err := os.ReadFile(tempPath)
		if err != nil {
			return err
		}
		seen = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("WriteFileAtomicPrepared failed: %v", err)
	}
	if seen != "" {
		t.Fatalf("prepare ran after data was written: saw %q", seen)
	}
	if data, _ := os.ReadFile(path); string(data) != "data" {
		t.Fatalf("expected 'data', got %q", data)
	}
}

func TestWriteFileAtomicPreparedHookErrorLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	err := WriteFileAtomicPrepared(path, []byte("data"), 0600, func(string) error {
		return os.ErrPermission
	})
	if err == nil {
		t.Fatal("expected the hook error to be returned")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("expected no files after a failed prepare, got %v", entries)
	}
}
