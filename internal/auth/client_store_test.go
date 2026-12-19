package auth

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func writeClientSecretFixture(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "client_secret_download.json")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write client secret fixture failed: %v", err)
	}
	return path
}

func TestLoadClientSecretFileInstalled(t *testing.T) {
	path := writeClientSecretFixture(t, t.TempDir(),
		`{"installed":{"client_id":"desktop-id","client_secret":"desktop-secret","project_id":"p","redirect_uris":["http://localhost"]}}`)
	cfg, err := LoadClientSecretFile(path)
	if err != nil {
		t.Fatalf("LoadClientSecretFile failed: %v", err)
	}
	if cfg.ClientID != "desktop-id" || cfg.ClientSecret != "desktop-secret" {
		t.Fatalf("unexpected client: id=%q", cfg.ClientID)
	}
	if len(cfg.Scopes) == 0 {
		t.Fatalf("expected glasp default scopes")
	}
}

func TestLoadClientSecretFileRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"web client", `{"web":{"client_id":"web-id","client_secret":"web-secret"}}`, "Web application"},
		{"no client", `{"token":{"access_token":"a"}}`, `no "installed" client`},
		{"missing secret", `{"installed":{"client_id":"desktop-id"}}`, "missing client_secret"},
		{"missing id", `{"installed":{"client_secret":"s"}}`, "missing client_id"},
		{"invalid json", `{`, "failed to parse"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeClientSecretFixture(t, t.TempDir(), tt.content)
			_, err := LoadClientSecretFile(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error containing %q, got %v", tt.want, err)
			}
		})
	}
	if _, err := LoadClientSecretFile(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatalf("expected error for a missing file")
	}
}

func TestSaveProjectClientRoundTrip(t *testing.T) {
	captureAuthOutput(t)
	root := t.TempDir()
	if err := SaveProjectClient(root, buildOAuthConfig("saved-id", "saved-secret")); err != nil {
		t.Fatalf("SaveProjectClient failed: %v", err)
	}
	path := ClientSecretPath(root)
	if path != filepath.Join(root, ".glasp", ClientSecretFileName) {
		t.Fatalf("unexpected client path %s", path)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat failed: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("client file mode=%v, want 0600", perm)
		}
	}
	origConfig := configFn
	t.Cleanup(func() { configFn = origConfig })
	configFn = func() (*oauth2.Config, error) {
		t.Fatalf("configFn must not be used when a client is saved")
		return nil, nil
	}
	cfg, err := ConfigForProject(root)
	if err != nil {
		t.Fatalf("ConfigForProject failed: %v", err)
	}
	if cfg.ClientID != "saved-id" || cfg.ClientSecret != "saved-secret" {
		t.Fatalf("expected saved client, got id=%q", cfg.ClientID)
	}
}

func TestSaveProjectClientRequiresIDAndSecret(t *testing.T) {
	if err := SaveProjectClient(t.TempDir(), buildOAuthConfig("id", "")); err == nil {
		t.Fatalf("expected error without a client secret")
	}
}

func TestConfigForProjectFallsBackToConfig(t *testing.T) {
	origConfig := configFn
	t.Cleanup(func() { configFn = origConfig })
	configFn = func() (*oauth2.Config, error) { return buildOAuthConfig("env-id", "env-secret"), nil }

	cfg, err := ConfigForProject(t.TempDir())
	if err != nil {
		t.Fatalf("ConfigForProject failed: %v", err)
	}
	if cfg.ClientID != "env-id" {
		t.Fatalf("expected fallback client, got %q", cfg.ClientID)
	}
}

func TestConfigForProjectReportsUnusableSavedClient(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".glasp"), 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(ClientSecretPath(root), []byte(`{`), 0600); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	// Pass the trust check (a no-op on Unix) so the content is what fails.
	if err := restrictToCurrentUser(ClientSecretPath(root)); err != nil {
		t.Fatalf("restrictToCurrentUser failed: %v", err)
	}
	_, err := ConfigForProject(root)
	if err == nil || !strings.Contains(err.Error(), "unusable") || !strings.Contains(err.Error(), "--creds") {
		t.Fatalf("expected guidance to run login --creds again, got %v", err)
	}
}

func TestLoginRecordsClientIDButNotSecret(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	completeLoginFlow(t, cacheFile,
		`{"access_token":"new-access","refresh_token":"new-refresh","token_type":"Bearer","expires_in":3600}`)

	if _, got, err := loadCachedToken(cacheFile); err != nil || got != "client-id" {
		t.Fatalf("recorded client ID=%q (err=%v), want client-id", got, err)
	}
	data, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if strings.Contains(string(data), "client-secret") {
		t.Fatalf("client secret must not be written to the token cache: %s", data)
	}
}

func saveValidTokenForClient(t *testing.T, cacheFile, clientID string) {
	t.Helper()
	if err := saveTokenForClient(cacheFile, &oauth2.Token{
		AccessToken: "cached-access",
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(time.Hour),
	}, clientID); err != nil {
		t.Fatalf("saveTokenForClient failed: %v", err)
	}
}

func TestLoginWithCachePathRejectsClientMismatch(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	saveValidTokenForClient(t, cacheFile, "other-client-id-0123456789")

	_, err := loginWithCachePath(context.Background(), testOAuthConfig(), cacheFile, LoginOptions{})
	if !errors.Is(err, ErrClientMismatch) {
		t.Fatalf("expected ErrClientMismatch, got %v", err)
	}
	if !strings.Contains(err.Error(), "--creds") {
		t.Fatalf("expected guidance about --creds, got %v", err)
	}
	if strings.Contains(err.Error(), "other-client-id-0123456789") {
		t.Fatalf("expected the client ID to be shortened, got %v", err)
	}
}

func TestLoginWithCachePathUsesMatchingClient(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	saveValidTokenForClient(t, cacheFile, testOAuthConfig().ClientID)

	client, err := loginWithCachePath(context.Background(), testOAuthConfig(), cacheFile, LoginOptions{})
	if err != nil || client == nil {
		t.Fatalf("expected cached token to be used, client=%v err=%v", client, err)
	}
}

func TestNonInteractiveReportsClientMismatchEvenWithRelogin(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	saveValidTokenForClient(t, cacheFile, "other-client")

	ctx := WithNonInteractive(context.Background(), true)
	_, err := loginWithCachePath(ctx, testOAuthConfig(), cacheFile, LoginOptions{ReloginOnClientMismatch: true})
	if !errors.Is(err, ErrClientMismatch) {
		t.Fatalf("expected ErrClientMismatch, got %v", err)
	}
}

// expectFullFlow runs loginWithCachePath and asserts that it starts the
// browser flow instead of returning the cached token.
func expectFullFlow(t *testing.T, cacheFile string, opts LoginOptions) {
	t.Helper()
	captureAuthOutput(t)
	opened := make(chan struct{}, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(string) { opened <- struct{}{} }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		_, err := loginWithCachePath(ctx, testOAuthConfig(), cacheFile, opts)
		errCh <- err
	}()
	select {
	case <-opened:
	case err := <-errCh:
		t.Fatalf("expected full OAuth flow, login returned early: err=%v", err)
	}
	cancel()
	<-errCh
}

func TestLoginWithCachePathReloginOnClientMismatch(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	saveValidTokenForClient(t, cacheFile, "other-client")
	expectFullFlow(t, cacheFile, LoginOptions{ReloginOnClientMismatch: true})
}

func TestLoginWithCachePathForceLoginIgnoresValidCache(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	saveValidTokenForClient(t, cacheFile, testOAuthConfig().ClientID)
	expectFullFlow(t, cacheFile, LoginOptions{ForceLogin: true})
}

func TestEnsureAccessTokenProjectCacheUsesSavedClient(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	root := t.TempDir()
	if err := SaveProjectClient(root, buildOAuthConfig("saved-id", "saved-secret")); err != nil {
		t.Fatalf("SaveProjectClient failed: %v", err)
	}
	origConfig := configFn
	origLogin := loginWithCachePathFn
	t.Cleanup(func() { configFn = origConfig; loginWithCachePathFn = origLogin })
	configFn = func() (*oauth2.Config, error) { return buildOAuthConfig("env-id", "env-secret"), nil }
	var gotClientID string
	loginWithCachePathFn = func(_ context.Context, cfg *oauth2.Config, _ string) (*http.Client, error) {
		gotClientID = cfg.ClientID
		return nil, nil
	}

	_, _ = EnsureAccessToken(context.Background(), Source{Kind: SourceKindProjectCache, Path: projectCacheFile(root)})
	if gotClientID != "saved-id" {
		t.Fatalf("expected the saved client to be used, got %q", gotClientID)
	}
}

func TestLogoutKeepsSavedClient(t *testing.T) {
	outBuf, errBuf := captureAuthOutput(t)
	root := t.TempDir()
	cacheFile := projectCacheFile(root)
	saveValidTokenForClient(t, cacheFile, "saved-id")
	if err := SaveProjectClient(root, buildOAuthConfig("saved-id", "saved-secret")); err != nil {
		t.Fatalf("SaveProjectClient failed: %v", err)
	}
	origCache := tokenCacheFile
	t.Cleanup(func() { tokenCacheFile = origCache })
	tokenCacheFile = func() (string, error) { return cacheFile, nil }
	outBuf.Reset()
	errBuf.Reset()

	if err := Logout(); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := os.Stat(cacheFile); !os.IsNotExist(err) {
		t.Fatalf("expected token cache removed, stat err=%v", err)
	}
	if _, err := os.Stat(ClientSecretPath(root)); err != nil {
		t.Fatalf("expected saved client kept: %v", err)
	}
	if !strings.Contains(errBuf.String(), "Kept the OAuth client") {
		t.Fatalf("expected a note about the kept client on stderr, got %q", errBuf.String())
	}
	if strings.Contains(outBuf.String(), "Kept the OAuth client") {
		t.Fatalf("the note must not go to stdout: %q", outBuf.String())
	}
}
