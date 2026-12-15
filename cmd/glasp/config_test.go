package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/takihito/glasp/internal/config"
	"github.com/takihito/glasp/internal/iostreams"
)

func TestConfigInitCreatesConfig(t *testing.T) {
	root := useTempDir(t)
	cmd := ConfigInitCmd{}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("ConfigInitCmd.Run failed: %v", err)
	}

	cfgPath := filepath.Join(root, ".glasp", "config.json")
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config.json to exist: %v", err)
	}
	cfg, err := config.LoadGlaspConfig(root)
	if err != nil {
		t.Fatalf("LoadGlaspConfig failed: %v", err)
	}
	if cfg.Archive.Pull {
		t.Fatalf("expected archive.pull to be false by default")
	}
	if cfg.Archive.Push {
		t.Fatalf("expected archive.push to be false by default")
	}
}

func TestConfigInitRejectsExistingConfig(t *testing.T) {
	root := useTempDir(t)
	if err := os.MkdirAll(filepath.Join(root, ".glasp"), 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".glasp", "config.json"), []byte(`{"archive":{"pull":true}}`), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}

	cmd := ConfigInitCmd{}
	if err := cmd.Run(nil); err == nil {
		t.Fatalf("expected error when config already exists")
	}
}

func TestConfigInitCreatesConfigWithoutClaspConfig(t *testing.T) {
	root := useTempDir(t)
	cmd := ConfigInitCmd{}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("expected config init to work without .clasp.json in %s: %v", root, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".glasp", "config.json")); err != nil {
		t.Fatalf("expected config.json to exist: %v", err)
	}
}

// readClaspJSON returns the raw key/value pairs of .clasp.json in dir.
func readClaspJSON(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".clasp.json"))
	if err != nil {
		t.Fatalf("read .clasp.json failed: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal .clasp.json failed: %v", err)
	}
	return raw
}

func TestConfigInitCreatesEmptyClaspConfig(t *testing.T) {
	root := useTempDir(t)
	cmd := ConfigInitCmd{}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("ConfigInitCmd.Run failed: %v", err)
	}

	raw := readClaspJSON(t, root)
	want := map[string]any{"scriptId": ""}
	if !reflect.DeepEqual(raw, want) {
		t.Fatalf("unexpected .clasp.json: got %#v, want %#v", raw, want)
	}
}

func TestConfigInitWritesClaspOptions(t *testing.T) {
	root := useTempDir(t)
	cmd := ConfigInitCmd{RootDir: "src", FileExtension: ".TS", ScriptID: "abc_DEF-123"}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("ConfigInitCmd.Run failed: %v", err)
	}

	raw := readClaspJSON(t, root)
	want := map[string]any{"scriptId": "abc_DEF-123", "rootDir": "src", "fileExtension": "ts"}
	if !reflect.DeepEqual(raw, want) {
		t.Fatalf("unexpected .clasp.json: got %#v, want %#v", raw, want)
	}
}

func TestConfigInitCreatesClaspConfigWhenOnlyGlaspConfigExists(t *testing.T) {
	root := useTempDir(t)
	cfgPath := filepath.Join(root, ".glasp", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	original := []byte(`{"archive":{"pull":true}}`)
	if err := os.WriteFile(cfgPath, original, 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	cmd := ConfigInitCmd{ScriptID: "script-id"}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("ConfigInitCmd.Run failed: %v", err)
	}

	if got := readClaspJSON(t, root)["scriptId"]; got != "script-id" {
		t.Fatalf("expected scriptId script-id, got %#v", got)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config.json failed: %v", err)
	}
	if string(data) != string(original) {
		t.Fatalf("expected existing config.json to be left untouched, got %s", data)
	}
}

func TestConfigInitRejectsExistingClaspConfig(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "existing", RootDir: "src"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}

	cmd := ConfigInitCmd{}
	err := cmd.Run(nil)
	if err == nil {
		t.Fatalf("expected error when .clasp.json already exists")
	}
	wantMsg := ".clasp.json already exists: " + filepath.Join(root, ".clasp.json") + "; remove it first to re-initialize"
	if err.Error() != wantMsg {
		t.Fatalf("unexpected error:\n got: %v\nwant: %s", err, wantMsg)
	}

	raw := readClaspJSON(t, root)
	want := map[string]any{"scriptId": "existing", "rootDir": "src"}
	if !reflect.DeepEqual(raw, want) {
		t.Fatalf("expected existing .clasp.json to be left untouched: got %#v", raw)
	}
	if _, err := os.Stat(filepath.Join(root, ".glasp")); !os.IsNotExist(err) {
		t.Fatalf("expected no .glasp directory when .clasp.json exists, stat err=%v", err)
	}
}

// TestConfigInitRejectionLeavesNoHistory covers the main.go flow: history is
// recorded after Run, and must not create .glasp/ or .claspignore when
// config init is rejected.
func TestConfigInitRejectionLeavesNoHistory(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "existing"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}

	cmd := ConfigInitCmd{}
	runErr := cmd.Run(nil)
	if runErr == nil {
		t.Fatalf("expected error when .clasp.json already exists")
	}
	recordRunHistory([]string{"config", "init"}, "config init", time.Millisecond, runErr, runArchiveMeta{})

	for _, name := range []string{".glasp", ".claspignore"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("expected no %s after rejected config init, lstat err=%v", name, err)
		}
	}
}

func TestConfigInitRejectsOptionsWhenClaspConfigExists(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "existing"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}

	cmd := ConfigInitCmd{ScriptID: "other"}
	if err := cmd.Run(nil); err == nil {
		t.Fatalf("expected error when options are given for an existing .clasp.json")
	}
	if got := readClaspJSON(t, root)["scriptId"]; got != "existing" {
		t.Fatalf("expected .clasp.json to be left untouched, got scriptId %#v", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".glasp", "config.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no config.json on validation failure, stat err=%v", err)
	}
}

func TestConfigInitRejectsDanglingClaspSymlink(t *testing.T) {
	root := useTempDir(t)
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.Symlink(outside, filepath.Join(root, ".clasp.json")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	cmd := ConfigInitCmd{}
	if err := cmd.Run(nil); err == nil {
		t.Fatalf("expected error for dangling .clasp.json symlink")
	}
	if _, err := os.Lstat(outside); !os.IsNotExist(err) {
		t.Fatalf("expected symlink target not to be created, lstat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".glasp", "config.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no config.json on failure, stat err=%v", err)
	}
}

func TestConfigInitRejectsDirectoryClaspJSON(t *testing.T) {
	root := useTempDir(t)
	if err := os.Mkdir(filepath.Join(root, ".clasp.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := ConfigInitCmd{}
	if err := cmd.Run(nil); err == nil {
		t.Fatalf("expected error when .clasp.json is a directory")
	}
	if _, err := os.Stat(filepath.Join(root, ".glasp", "config.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no config.json on failure, stat err=%v", err)
	}
}

func TestConfigInitRejectsWhitespaceOptions(t *testing.T) {
	cases := map[string]ConfigInitCmd{
		"script id": {ScriptID: " "},
		"rootDir":   {RootDir: " "},
		"extension": {FileExtension: " "},
		"dot only":  {FileExtension: "."},
	}
	for name, cmd := range cases {
		t.Run(name, func(t *testing.T) {
			root := useTempDir(t)
			if err := cmd.Run(nil); err == nil {
				t.Fatalf("expected error")
			}
			if _, err := os.Stat(filepath.Join(root, ".glasp")); !os.IsNotExist(err) {
				t.Fatalf("expected no files created, stat err=%v", err)
			}
		})
	}
}

func TestConfigInitRejectsWhitespaceOptionsWhenClaspExists(t *testing.T) {
	root := useTempDir(t)
	if err := os.WriteFile(filepath.Join(root, ".clasp.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := ConfigInitCmd{ScriptID: " "}
	if err := cmd.Run(nil); err == nil {
		t.Fatalf("expected error when option given but .clasp.json exists")
	}
}

func TestConfigInitRejectsInvalidOptions(t *testing.T) {
	cases := map[string]ConfigInitCmd{
		"invalid script id":  {ScriptID: "abc/def"},
		"absolute rootDir":   {RootDir: "/tmp/src"},
		"rootDir outside":    {RootDir: "../src"},
		"rootDir parent":     {RootDir: "src/../.."},
		"tsx file extension": {FileExtension: "tsx"},
	}
	for name, cmd := range cases {
		t.Run(name, func(t *testing.T) {
			root := useTempDir(t)
			if err := cmd.Run(nil); err == nil {
				t.Fatalf("expected error for %+v", cmd)
			}
			if _, err := os.Stat(filepath.Join(root, ".clasp.json")); !os.IsNotExist(err) {
				t.Fatalf("expected no .clasp.json on validation failure, stat err=%v", err)
			}
			if _, err := os.Stat(filepath.Join(root, ".glasp")); !os.IsNotExist(err) {
				t.Fatalf("expected no .glasp directory on validation failure, stat err=%v", err)
			}
		})
	}
}

func TestConfigInitInsideParentProjectThenLoginUsesCurrentDir(t *testing.T) {
	parent := useTempDir(t)
	if err := config.SaveClaspConfig(parent, &config.ClaspConfig{}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	parentToken := filepath.Join(parent, ".glasp", "access.json")
	if err := os.MkdirAll(filepath.Dir(parentToken), 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(parentToken, []byte(`{"token":{"access_token":"parent"}}`), 0600); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	proj := filepath.Join(parent, "proj")
	if err := os.MkdirAll(proj, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.Chdir(proj); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}

	var errBuf bytes.Buffer
	origStderr := iostreams.Stderr
	iostreams.Stderr = &errBuf
	t.Cleanup(func() { iostreams.Stderr = origStderr })

	initCmd := ConfigInitCmd{}
	if err := initCmd.Run(nil); err != nil {
		t.Fatalf("ConfigInitCmd.Run failed: %v", err)
	}
	if !strings.Contains(errBuf.String(), parent) {
		t.Fatalf("expected note about parent project %s, got %q", parent, errBuf.String())
	}

	loginCmd := LoginCmd{Auth: writeAuthFixture(t, parent)}
	if err := loginCmd.Run(nil); err != nil {
		t.Fatalf("LoginCmd.Run failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".glasp", "access.json")); err != nil {
		t.Fatalf("expected token cache under current directory: %v", err)
	}
}
