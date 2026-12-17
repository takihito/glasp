package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestOAuthStateValidateReuse(t *testing.T) {
	state := &oauthState{token: "token"}
	if err := state.validate("token"); err != nil {
		t.Fatalf("expected first validate to succeed, got %v", err)
	}
	if err := state.validate("token"); err == nil {
		t.Fatalf("expected reuse error, got nil")
	}
}

func TestLoginWithCachePathInvalidState(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		Endpoint: oauth2.Endpoint{
			AuthURL:  "http://example/auth",
			TokenURL: "http://example/token",
		},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json")

	authURLCh := make(chan string, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(url string) {
		authURLCh <- url
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := loginWithCachePath(context.Background(), cfg, cacheFile, LoginOptions{})
		errCh <- err
	}()

	authURL := <-authURLCh
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("failed to parse auth URL: %v", err)
	}
	if parsed.Query().Get("state") == "" {
		t.Fatalf("expected auth URL to contain state")
	}

	redirectURL := cfg.RedirectURL
	resp, err := http.Get(redirectURL + "?state=wrong&code=abc")
	if err != nil {
		t.Fatalf("failed to call redirect URL: %v", err)
	}
	_ = resp.Body.Close()

	if err := <-errCh; err == nil || !strings.Contains(err.Error(), "invalid state") {
		t.Fatalf("expected invalid state error, got %v", err)
	}
}

func TestLoginWithCachePathCancelled(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		Endpoint: oauth2.Endpoint{
			AuthURL:  "http://example/auth",
			TokenURL: "http://example/token",
		},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json")

	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(string) {}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := loginWithCachePath(ctx, cfg, cacheFile, LoginOptions{}); err == nil || !strings.Contains(err.Error(), "authentication cancelled") {
		t.Fatalf("expected authentication cancelled error, got %v", err)
	}
}

func TestShutdownServerMessage(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		msg, isErr := shutdownServerMessage(nil)
		if msg != "" || isErr {
			t.Fatalf("expected empty non-error result, got msg=%q isErr=%v", msg, isErr)
		}
	})

	t.Run("deadline-exceeded", func(t *testing.T) {
		msg, isErr := shutdownServerMessage(context.DeadlineExceeded)
		if msg == "" {
			t.Fatalf("expected message for deadline exceeded")
		}
		if isErr {
			t.Fatalf("expected deadline exceeded to be non-error")
		}
		if !strings.Contains(msg, "authentication already completed") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})

	t.Run("other-error", func(t *testing.T) {
		msg, isErr := shutdownServerMessage(errors.New("boom"))
		if msg == "" {
			t.Fatalf("expected message for generic error")
		}
		if !isErr {
			t.Fatalf("expected generic error to be treated as error")
		}
		if !strings.Contains(msg, "Error shutting down server: boom") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})
}

func TestLoginWithCachePathPKCEEnabled(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		Endpoint: oauth2.Endpoint{
			AuthURL:  "http://example/auth",
			TokenURL: "http://example/token",
		},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json")

	authURLCh := make(chan string, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(u string) { authURLCh <- u }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		_, err := loginWithCachePath(ctx, cfg, cacheFile, LoginOptions{PKCE: true})
		errCh <- err
	}()

	authURL := <-authURLCh
	cancel()
	<-errCh

	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("failed to parse auth URL: %v", err)
	}
	q := parsed.Query()
	if got := q.Get("code_challenge_method"); got != "S256" {
		t.Fatalf("code_challenge_method=%q, want S256", got)
	}
	if strings.TrimSpace(q.Get("code_challenge")) == "" {
		t.Fatalf("expected code_challenge query parameter")
	}
}

func TestLoginWithCachePathPKCEDisabled(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		Endpoint: oauth2.Endpoint{
			AuthURL:  "http://example/auth",
			TokenURL: "http://example/token",
		},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json")

	authURLCh := make(chan string, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(u string) { authURLCh <- u }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		_, err := loginWithCachePath(ctx, cfg, cacheFile, LoginOptions{})
		errCh <- err
	}()

	authURL := <-authURLCh
	cancel()
	<-errCh

	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("failed to parse auth URL: %v", err)
	}
	q := parsed.Query()
	if v := q.Get("code_challenge"); v != "" {
		t.Fatalf("expected no code_challenge, got %q", v)
	}
	if v := q.Get("code_challenge_method"); v != "" {
		t.Fatalf("expected no code_challenge_method, got %q", v)
	}
}

func TestMergeScopes(t *testing.T) {
	got := mergeScopes([]string{"a", "b"}, []string{"b", "c", "a", "d"})
	want := []string{"a", "b", "c", "d"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("mergeScopes=%v, want %v", got, want)
	}
}

func TestLoginWithCachePathExtraScopesBypassesCacheAndRequestsScopes(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		Scopes:       []string{"https://www.googleapis.com/auth/script.projects"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "http://example/auth",
			TokenURL: "http://example/token",
		},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json")
	// A valid, unexpired cached token would normally short-circuit the flow.
	if err := saveTokenForClient(cacheFile, &oauth2.Token{
		AccessToken: "cached-access",
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(time.Hour),
	}, ""); err != nil {
		t.Fatalf("saveTokenForClient failed: %v", err)
	}

	authURLCh := make(chan string, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(u string) { authURLCh <- u }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	extra := []string{
		"https://www.googleapis.com/auth/spreadsheets",
		"https://www.googleapis.com/auth/script.projects",
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := loginWithCachePath(ctx, cfg, cacheFile, LoginOptions{PKCE: true, ExtraScopes: extra})
		errCh <- err
	}()

	var authURL string
	select {
	case authURL = <-authURLCh:
	case err := <-errCh:
		t.Fatalf("expected full OAuth flow, login returned early: err=%v", err)
	}
	cancel()
	<-errCh

	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("failed to parse auth URL: %v", err)
	}
	q := parsed.Query()
	wantScope := "https://www.googleapis.com/auth/script.projects https://www.googleapis.com/auth/spreadsheets"
	if got := q.Get("scope"); got != wantScope {
		t.Fatalf("scope=%q, want %q", got, wantScope)
	}
	if q.Get("code_challenge_method") != "S256" {
		t.Fatalf("expected PKCE to remain enabled with extra scopes")
	}
	if got := q.Get("prompt"); got != "consent" {
		t.Fatalf("prompt=%q, want consent", got)
	}
	if len(cfg.Scopes) != 1 {
		t.Fatalf("caller config scopes mutated: %v", cfg.Scopes)
	}
}

// completeLoginFlow runs loginWithCachePath against a fake token endpoint
// that returns tokenJSON, simulating the browser by calling the local
// callback with the state from the authorization URL. It returns the
// authorization URL and the captured log output.
func completeLoginFlow(t *testing.T, cacheFile, tokenJSON string) (string, string) {
	t.Helper()
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(tokenJSON))
	}))
	t.Cleanup(tokenServer.Close)

	cfg := &oauth2.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		Endpoint: oauth2.Endpoint{
			AuthURL:  "http://example/auth",
			TokenURL: tokenServer.URL,
		},
	}

	authURLCh := make(chan string, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(u string) {
		authURLCh <- u
		go func() {
			parsed, err := url.Parse(u)
			if err != nil {
				return
			}
			q := parsed.Query()
			callback := q.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(q.Get("state"))
			resp, err := http.Get(callback)
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
	}

	var loginErr error
	logs := captureLog(t, func() {
		_, loginErr = loginWithCachePath(context.Background(), cfg, cacheFile, LoginOptions{})
	})
	if loginErr != nil {
		t.Fatalf("loginWithCachePath failed: %v", loginErr)
	}
	return <-authURLCh, logs
}

func TestLoginWithCachePathRequestsConsentAndSavesRefreshToken(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "token.json")
	authURL, logs := completeLoginFlow(t, cacheFile,
		`{"access_token":"new-access","refresh_token":"new-refresh","token_type":"Bearer","expires_in":3600}`)

	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("failed to parse auth URL: %v", err)
	}
	if got := parsed.Query().Get("prompt"); got != "consent" {
		t.Fatalf("prompt=%q, want consent", got)
	}
	if got := parsed.Query().Get("access_type"); got != "offline" {
		t.Fatalf("access_type=%q, want offline", got)
	}
	token, _, _, err := loadToken(cacheFile)
	if err != nil {
		t.Fatalf("loadToken failed: %v", err)
	}
	if token.RefreshToken != "new-refresh" {
		t.Fatalf("refresh token not saved")
	}
	if strings.Contains(logs, "no refresh token was returned") {
		t.Fatalf("unexpected missing refresh token warning: %s", logs)
	}
}

func TestLoginWithCachePathWarnsWhenRefreshTokenMissing(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "token.json")
	_, logs := completeLoginFlow(t, cacheFile,
		`{"access_token":"new-access","token_type":"Bearer","expires_in":3600}`)

	if !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "no refresh token was returned") {
		t.Fatalf("expected missing refresh token warning, got: %s", logs)
	}
	if strings.Contains(logs, "new-access") {
		t.Fatalf("access token leaked into logs: %s", logs)
	}
}
