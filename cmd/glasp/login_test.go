package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/takihito/glasp/internal/auth"
	"github.com/takihito/glasp/internal/config"
)

// writeAuthFixture writes a minimal .clasprc.json with dummy token data.
func writeAuthFixture(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, ".clasprc.json")
	payload := `{"token":{"access_token":"dummy-access-token","refresh_token":"dummy-refresh-token","token_type":"Bearer"}}`
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatalf("write auth fixture failed: %v", err)
	}
	return path
}

func TestLoginCommandWithAuthUsesParentProjectRoot(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	subdir := filepath.Join(root, "src")
	if err := os.MkdirAll(subdir, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.Chdir(subdir); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}
	authPath := writeAuthFixture(t, root)

	cmd := LoginCmd{Auth: authPath}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("LoginCmd.Run failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, ".glasp", "access.json")); err != nil {
		t.Fatalf("expected token cache under project root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(subdir, ".clasp.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no .clasp.json created in subdirectory, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(subdir, ".glasp")); !os.IsNotExist(err) {
		t.Fatalf("expected no .glasp directory created in subdirectory, stat err=%v", err)
	}
}

func TestLoginCommandWithAuthCreatesConfigWhenNoProject(t *testing.T) {
	root := useTempDir(t)
	authPath := writeAuthFixture(t, root)

	cmd := LoginCmd{Auth: authPath}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("LoginCmd.Run failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, ".clasp.json")); err != nil {
		t.Fatalf("expected .clasp.json created in current directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".glasp", "access.json")); err != nil {
		t.Fatalf("expected token cache under current directory: %v", err)
	}
}

func TestLoginCommandUseProjectScopesRejectsAuth(t *testing.T) {
	root := useTempDir(t)
	authPath := writeAuthFixture(t, root)

	cmd := LoginCmd{Auth: authPath, UseProjectScopes: true}
	err := cmd.Run(nil)
	if err == nil || !strings.Contains(err.Error(), "--use-project-scopes cannot be combined with --auth") {
		t.Fatalf("expected combination error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".glasp", "access.json")); !os.IsNotExist(statErr) {
		t.Fatalf("expected no token cache written, stat err=%v", statErr)
	}
}

func TestLoadProjectScopesUsesRootDir(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id", RootDir: "src"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	manifest := `{"oauthScopes": ["https://www.googleapis.com/auth/spreadsheets"]}`
	if err := os.WriteFile(filepath.Join(src, "appsscript.json"), []byte(manifest), 0644); err != nil {
		t.Fatalf("write manifest failed: %v", err)
	}

	scopes, err := loadProjectScopes(root)
	if err != nil {
		t.Fatalf("loadProjectScopes failed: %v", err)
	}
	if len(scopes) != 1 || scopes[0] != "https://www.googleapis.com/auth/spreadsheets" {
		t.Fatalf("unexpected scopes: %v", scopes)
	}
}

func TestLoadProjectScopesRejectsRootDirOutsideProject(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id", RootDir: "../outside"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	if _, err := loadProjectScopes(root); err == nil || !strings.Contains(err.Error(), "outside the project root") {
		t.Fatalf("expected outside-project error, got %v", err)
	}
}

func TestLoadProjectScopesMissingManifest(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	_, err := loadProjectScopes(root)
	if err == nil || !strings.Contains(err.Error(), "appsscript.json not found") {
		t.Fatalf("expected missing manifest error, got %v", err)
	}
	for _, hint := range []string{"glasp login", "glasp clone <scriptId>", "glasp pull", "glasp login --use-project-scopes"} {
		if !strings.Contains(err.Error(), hint) {
			t.Fatalf("expected hint %q in error, got %v", hint, err)
		}
	}
}

func TestLoginCommandUseProjectScopesWithoutProjectCreatesNothing(t *testing.T) {
	root := useTempDir(t)

	cmd := LoginCmd{UseProjectScopes: true}
	err := cmd.Run(nil)
	if err == nil || !strings.Contains(err.Error(), "requires an existing project") {
		t.Fatalf("expected missing project error, got %v", err)
	}
	if !strings.Contains(err.Error(), "glasp clone <scriptId>") {
		t.Fatalf("expected clone hint in error, got %v", err)
	}
	for _, name := range []string{".clasp.json", ".glasp", ".claspignore"} {
		if _, statErr := os.Stat(filepath.Join(root, name)); !os.IsNotExist(statErr) {
			t.Fatalf("expected %s not to be created, stat err=%v", name, statErr)
		}
	}
}

func TestLoginCommandCredsRejectsAuth(t *testing.T) {
	root := useTempDir(t)
	authPath := writeAuthFixture(t, root)

	cmd := LoginCmd{Auth: authPath, Creds: filepath.Join(root, "client_secret.json")}
	err := cmd.Run(nil)
	if err == nil || !strings.Contains(err.Error(), "--creds cannot be combined with --auth") {
		t.Fatalf("expected combination error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".clasp.json")); !os.IsNotExist(statErr) {
		t.Fatalf("expected no .clasp.json created, stat err=%v", statErr)
	}
}

func TestLoginCommandCredsInvalidFileCreatesNothing(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"web client", `{"web":{"client_id":"id","client_secret":"secret"}}`, "Web application"},
		{"broken json", `{`, "failed to parse"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := useTempDir(t)
			credsPath := filepath.Join(t.TempDir(), "client_secret.json")
			if err := os.WriteFile(credsPath, []byte(tt.content), 0600); err != nil {
				t.Fatalf("write failed: %v", err)
			}

			cmd := LoginCmd{Creds: credsPath}
			err := cmd.Run(nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error containing %q, got %v", tt.want, err)
			}
			for _, name := range []string{".clasp.json", ".glasp"} {
				if _, statErr := os.Stat(filepath.Join(root, name)); !os.IsNotExist(statErr) {
					t.Fatalf("expected no %s created, stat err=%v", name, statErr)
				}
			}
		})
	}
}

func TestLoginCommandCredsNonInteractiveFailsWithoutSavingClient(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	credsPath := filepath.Join(t.TempDir(), "client_secret.json")
	if err := os.WriteFile(credsPath, []byte(`{"installed":{"client_id":"id","client_secret":"secret"}}`), 0600); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	rc := &runContext{ctx: newBaseContext(true, 0)}

	cmd := LoginCmd{Creds: credsPath}
	err := cmd.Run(rc)
	if !errors.Is(err, auth.ErrInteractiveLoginRequired) {
		t.Fatalf("expected ErrInteractiveLoginRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "--creds") {
		t.Fatalf("expected the error to mention --creds, got %v", err)
	}
	if _, statErr := os.Stat(auth.ClientSecretPath(root)); !os.IsNotExist(statErr) {
		t.Fatalf("expected no saved client after a failed login, stat err=%v", statErr)
	}
}
