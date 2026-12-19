package auth

import (
	"context"
	"errors"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func testOAuthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID: "client-id",
		Scopes:   []string{"https://www.googleapis.com/auth/script.projects"},
		Endpoint: oauth2.Endpoint{AuthURL: "http://example/auth", TokenURL: "http://127.0.0.1:1/token"},
	}
}

// failIfBrowserOpened makes the test fail if the OAuth flow tries to open a
// browser.
func failIfBrowserOpened(t *testing.T) {
	t.Helper()
	orig := openBrowserFn
	t.Cleanup(func() { openBrowserFn = orig })
	openBrowserFn = func(u string) { t.Errorf("browser must not be opened in non-interactive mode (url=%s)", u) }
}

func TestWithNonInteractive(t *testing.T) {
	ctx := context.Background()
	if IsNonInteractive(ctx) {
		t.Fatalf("expected interactive by default")
	}
	if !IsNonInteractive(WithNonInteractive(ctx, true)) {
		t.Fatalf("expected non-interactive when enabled")
	}
	if IsNonInteractive(WithNonInteractive(ctx, false)) {
		t.Fatalf("expected interactive when disabled")
	}
}

func TestNonInteractiveFailsFastWithoutCache(t *testing.T) {
	failIfBrowserOpened(t)
	_, errBuf := captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")

	ctx := WithNonInteractive(context.Background(), true)
	_, err := loginWithCachePath(ctx, testOAuthConfig(), cacheFile, LoginOptions{})
	if !errors.Is(err, ErrInteractiveLoginRequired) {
		t.Fatalf("expected ErrInteractiveLoginRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), cacheFile) {
		t.Fatalf("expected error to name the cache file, got %v", err)
	}
	if strings.Contains(errBuf.String(), "Go to the following link") {
		t.Fatalf("expected no browser guidance, got %q", errBuf.String())
	}
}

func TestNonInteractiveUsesValidCachedToken(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	if err := saveTokenForClient(cacheFile, &oauth2.Token{
		AccessToken: "cached-access",
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(time.Hour),
	}, ""); err != nil {
		t.Fatalf("saveTokenForClient failed: %v", err)
	}

	ctx := WithNonInteractive(context.Background(), true)
	client, err := loginWithCachePath(ctx, testOAuthConfig(), cacheFile, LoginOptions{})
	if err != nil {
		t.Fatalf("expected cached token to be used, got %v", err)
	}
	if client == nil {
		t.Fatalf("expected a client")
	}
}

func TestNonInteractiveFailsWhenCachedTokenCannotRefresh(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")
	// Expired and without a refresh token: the cache is unusable.
	if err := saveTokenForClient(cacheFile, &oauth2.Token{
		AccessToken: "expired-access",
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(-time.Hour),
	}, ""); err != nil {
		t.Fatalf("saveTokenForClient failed: %v", err)
	}

	ctx := WithNonInteractive(context.Background(), true)
	_, err := loginWithCachePath(ctx, testOAuthConfig(), cacheFile, LoginOptions{})
	if !errors.Is(err, ErrInteractiveLoginRequired) {
		t.Fatalf("expected ErrInteractiveLoginRequired, got %v", err)
	}
}

func TestNonInteractiveRejectsExtraScopes(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	cacheFile := filepath.Join(t.TempDir(), "access.json")

	ctx := WithNonInteractive(context.Background(), true)
	_, err := loginWithCachePath(ctx, testOAuthConfig(), cacheFile, LoginOptions{
		ExtraScopes: []string{"https://www.googleapis.com/auth/spreadsheets"},
	})
	if !errors.Is(err, ErrInteractiveLoginRequired) {
		t.Fatalf("expected ErrInteractiveLoginRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "--use-project-scopes") {
		t.Fatalf("expected hint about --use-project-scopes, got %v", err)
	}
}

func TestEnsureAccessTokenProjectCacheHonorsNonInteractive(t *testing.T) {
	failIfBrowserOpened(t)
	captureAuthOutput(t)
	origConfig := configFn
	t.Cleanup(func() { configFn = origConfig })
	configFn = func() (*oauth2.Config, error) { return testOAuthConfig(), nil }

	ctx := WithNonInteractive(context.Background(), true)
	_, err := EnsureAccessToken(ctx, Source{
		Kind: SourceKindProjectCache,
		Path: filepath.Join(t.TempDir(), "access.json"),
	})
	if !errors.Is(err, ErrInteractiveLoginRequired) {
		t.Fatalf("expected ErrInteractiveLoginRequired through EnsureAccessToken, got %v", err)
	}
}

func TestInteractiveLoginTimesOut(t *testing.T) {
	_, errBuf := captureAuthOutput(t)
	origTimeout := loginTimeout
	t.Cleanup(func() { loginTimeout = origTimeout })
	loginTimeout = 50 * time.Millisecond

	authURLCh := make(chan string, 1)
	origOpen := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpen })
	openBrowserFn = func(u string) { authURLCh <- u }

	cacheFile := filepath.Join(t.TempDir(), "access.json")
	start := time.Now()
	_, err := loginWithCachePath(context.Background(), testOAuthConfig(), cacheFile, LoginOptions{})
	if !errors.Is(err, ErrLoginTimeout) {
		t.Fatalf("expected ErrLoginTimeout, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("expected the flow to stop soon after the timeout, took %s", elapsed)
	}
	if !strings.Contains(errBuf.String(), "times out in 50ms") {
		t.Fatalf("expected the timeout to be announced, got %q", errBuf.String())
	}

	// The local callback server must be shut down after the timeout.
	parsed, perr := url.Parse(<-authURLCh)
	if perr != nil {
		t.Fatalf("failed to parse auth URL: %v", perr)
	}
	redirect, perr := url.Parse(parsed.Query().Get("redirect_uri"))
	if perr != nil {
		t.Fatalf("failed to parse redirect_uri: %v", perr)
	}
	conn, derr := net.DialTimeout("tcp", redirect.Host, time.Second)
	if derr == nil {
		conn.Close()
		t.Fatalf("expected callback server at %s to be closed after timeout", redirect.Host)
	}
}

func TestEffectiveLoginTimeout(t *testing.T) {
	ctx := context.Background()
	if got := EffectiveLoginTimeout(ctx); got != DefaultLoginTimeout {
		t.Fatalf("expected default %s, got %s", DefaultLoginTimeout, got)
	}
	if got := EffectiveLoginTimeout(WithLoginTimeout(ctx, 30*time.Second)); got != 30*time.Second {
		t.Fatalf("expected override 30s, got %s", got)
	}
	for _, d := range []time.Duration{0, -time.Second} {
		if got := EffectiveLoginTimeout(WithLoginTimeout(ctx, d)); got != DefaultLoginTimeout {
			t.Fatalf("expected non-positive %s to keep the default, got %s", d, got)
		}
	}
	if got := EffectiveLoginTimeout(WithLoginTimeout(ctx, 2*time.Hour)); got != MaxLoginTimeout {
		t.Fatalf("expected override above the maximum to be capped at %s, got %s", MaxLoginTimeout, got)
	}
}

func TestInteractiveLoginTimeoutFromContext(t *testing.T) {
	_, errBuf := captureAuthOutput(t)
	origOpen := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpen })
	openBrowserFn = func(string) {}

	// The package default stays at 5 minutes: only the context override can
	// make this test finish quickly.
	ctx := WithLoginTimeout(context.Background(), 50*time.Millisecond)
	_, err := loginWithCachePath(ctx, testOAuthConfig(), filepath.Join(t.TempDir(), "access.json"), LoginOptions{})
	if !errors.Is(err, ErrLoginTimeout) {
		t.Fatalf("expected ErrLoginTimeout, got %v", err)
	}
	if !strings.Contains(err.Error(), "after 50ms") {
		t.Fatalf("expected the configured timeout in the error, got %v", err)
	}
	if !strings.Contains(errBuf.String(), "times out in 50ms") {
		t.Fatalf("expected the configured timeout to be announced, got %q", errBuf.String())
	}
}
