package auth

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/takihito/glasp/internal/iostreams"
)

// captureAuthOutput redirects the package-level stdout and stderr writers into
// separate buffers until the test ends.
func captureAuthOutput(t *testing.T) (*bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	origOut, origErr := iostreams.Stdout, iostreams.Stderr
	iostreams.Stdout, iostreams.Stderr = &outBuf, &errBuf
	t.Cleanup(func() { iostreams.Stdout, iostreams.Stderr = origOut, origErr })
	return &outBuf, &errBuf
}

func TestCachedTokenNoticeGoesToStderr(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID: "client-id",
		Endpoint: oauth2.Endpoint{AuthURL: "http://example/auth", TokenURL: "http://example/token"},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json")
	outBuf, errBuf := captureAuthOutput(t)
	if err := saveTokenForClient(cacheFile, &oauth2.Token{
		AccessToken: "cached-access",
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(time.Hour),
	}, ""); err != nil {
		t.Fatalf("saveTokenForClient failed: %v", err)
	}

	if _, ok, err := clientFromCachedToken(context.Background(), cfg, cacheFile); err != nil || !ok {
		t.Fatalf("expected cached token to be usable")
	}
	if outBuf.Len() != 0 {
		t.Fatalf("expected nothing on stdout, got %q", outBuf.String())
	}
	got := errBuf.String()
	for _, want := range []string{"Saving credential file to:", "Using cached or refreshed token from"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q on stderr, got %q", want, got)
		}
	}
}

func TestInteractiveLoginGuidanceGoesToStderr(t *testing.T) {
	cfg := &oauth2.Config{
		ClientID: "client-id",
		Scopes:   []string{"https://www.googleapis.com/auth/script.projects"},
		Endpoint: oauth2.Endpoint{AuthURL: "http://example/auth", TokenURL: "http://example/token"},
	}
	cacheFile := filepath.Join(t.TempDir(), "token.json") // no cache: full OAuth flow
	outBuf, errBuf := captureAuthOutput(t)

	browserOpened := make(chan struct{}, 1)
	origOpenBrowser := openBrowserFn
	t.Cleanup(func() { openBrowserFn = origOpenBrowser })
	openBrowserFn = func(string) { browserOpened <- struct{}{} }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		_, err := loginWithCachePath(ctx, cfg, cacheFile, LoginOptions{PKCE: true})
		errCh <- err
	}()
	select {
	case <-browserOpened:
	case err := <-errCh:
		t.Fatalf("expected full OAuth flow, login returned early: err=%v", err)
	}
	cancel()
	<-errCh

	if outBuf.Len() != 0 {
		t.Fatalf("expected nothing on stdout, got %q", outBuf.String())
	}
	got := errBuf.String()
	for _, want := range []string{"PKCE enabled", "Go to the following link in your browser:", "Waiting for authentication flow to complete in browser (times out in 5m0s)..."} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q on stderr, got %q", want, got)
		}
	}
}
