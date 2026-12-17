package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/takihito/glasp/internal/browser"
	"github.com/takihito/glasp/internal/iostreams"
	"golang.org/x/oauth2"
)

// openBrowser opens the specified URL in the default browser of the user.
// Failures are logged only: the login flow keeps waiting for the callback
// and the user can open the printed URL manually.
func openBrowser(url string) {
	if err := browser.Start(url); err != nil {
		slog.Warn("failed to open browser", "error", err)
		// The user cannot proceed without this URL, so it goes to the
		// user-facing writer rather than the level-filtered logger.
		fmt.Fprintf(iostreams.Stderr, "Please manually open your browser and go to: %s\n", url)
	}
}

func generateStateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed to generate state token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

var (
	// テストで差し替えられるよう、関数参照を保持する。
	openBrowserFn        = openBrowser
	generateStateTokenFn = generateStateToken
)

type oauthState struct {
	token string
	used  bool
	mu    sync.Mutex
}

func (s *oauthState) validate(incoming string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.used {
		return fmt.Errorf("state token already used")
	}
	if incoming == "" || incoming != s.token {
		return fmt.Errorf("invalid state in response")
	}
	s.used = true
	return nil
}

// LoginOptions configures optional behavior of the interactive login flow.
type LoginOptions struct {
	// PKCE enables PKCE (Proof Key for Code Exchange) for the OAuth code exchange.
	PKCE bool
	// ExtraScopes are requested in addition to the config's default scopes
	// (e.g. the oauthScopes declared in appsscript.json). When non-empty the
	// cached token is ignored and the full OAuth flow always runs, because a
	// previously cached token would not carry the additional scopes.
	ExtraScopes []string
	// ForceLogin ignores the cached token and always runs the full OAuth
	// flow (e.g. `glasp login --creds`, which switches to another client).
	ForceLogin bool
	// ReloginOnClientMismatch runs the full OAuth flow instead of failing
	// with ErrClientMismatch when the cached token was issued for another
	// OAuth client. `glasp login` sets it: logging in again is exactly what
	// fixes the mismatch.
	ReloginOnClientMismatch bool
}

// Login performs the OAuth2 login flow using the project-local token cache.
func Login(ctx context.Context, config *oauth2.Config) (*http.Client, error) {
	return LoginWithOptions(ctx, config, LoginOptions{})
}

// LoginWithOptions performs the OAuth2 login flow with explicit options.
func LoginWithOptions(ctx context.Context, config *oauth2.Config, opts LoginOptions) (*http.Client, error) {
	cacheFile, err := tokenCacheFile()
	if err != nil {
		return nil, fmt.Errorf("failed to get token cache file path: %w", err)
	}
	return loginWithCachePath(ctx, config, cacheFile, opts)
}

// LoginWithCachePath performs the OAuth2 login flow using an explicit cache file path.
func LoginWithCachePath(ctx context.Context, config *oauth2.Config, cacheFile string) (*http.Client, error) {
	if strings.TrimSpace(cacheFile) == "" {
		return nil, fmt.Errorf("token cache file path is required")
	}
	return loginWithCachePath(ctx, config, cacheFile, LoginOptions{})
}

// clientFromCachedToken tries to build a client from the cached token,
// refreshing it through the token source when needed. ok is false when the
// cache is missing or unusable and the full OAuth flow must run instead.
// err is ErrClientMismatch (wrapped) when the cache records another OAuth
// client than config; the token is then neither used nor refreshed.
func clientFromCachedToken(ctx context.Context, config *oauth2.Config, cacheFile string) (client *http.Client, ok bool, err error) {
	token, _, _, loadErr := loadToken(cacheFile)
	if loadErr != nil {
		slog.Debug("no cached token found or failed to load", "error", loadErr)
		return nil, false, nil
	}
	if err := checkCachedClient(cacheFile, recordedClientID(cacheFile), config); err != nil {
		return nil, false, err
	}
	// config.TokenSource automatically refreshes the token if it's expired
	// and a refresh token is available.
	tokenSource := config.TokenSource(ctx, token)
	freshToken, tokenErr := tokenSource.Token()
	if tokenErr != nil {
		slog.Debug("cached token or refresh token is invalid; proceeding with full OAuth flow", "error", tokenErr)
		return nil, false, nil
	}
	// Save the token back to cache in case it was refreshed. The refresh
	// succeeded with config's client, so that client is recorded.
	if freshToken.AccessToken != token.AccessToken {
		if saveErr := saveTokenForClient(cacheFile, freshToken, config.ClientID); saveErr != nil {
			slog.Warn("failed to save refreshed token", "error", saveErr)
		}
	}
	fmt.Fprintf(iostreams.Stderr, "Using cached or refreshed token from %s\n", cacheFile)
	return oauth2.NewClient(ctx, tokenSource), true, nil
}

type authCodeResult struct {
	code string
	err  error
}

// startCallbackServer serves the OAuth redirect endpoint on the listener and
// returns the server together with a channel that receives exactly one
// result: the authorization code, a callback error, or a serve error.
func startCallbackServer(listener net.Listener, state *oauthState) (*http.Server, <-chan authCodeResult) {
	resultChan := make(chan authCodeResult, 1)
	sendResult := func(result authCodeResult) {
		select {
		case resultChan <- result:
		default:
		}
	}

	// Use a local ServeMux to avoid polluting the global http handler.
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2callback", func(w http.ResponseWriter, r *http.Request) {
		incomingState := r.URL.Query().Get("state")
		if err := state.validate(incomingState); err != nil {
			errmsg := "Invalid state in response."
			http.Error(w, errmsg, http.StatusBadRequest)
			slog.Warn("invalid state in OAuth callback response", "error", err)
			sendResult(authCodeResult{err: err})
			return
		}
		slog.Debug("valid state token received")
		code := r.URL.Query().Get("code")
		if code == "" {
			errmsg := "No code in response. "
			if errParam := r.URL.Query().Get("error"); errParam != "" {
				errmsg += fmt.Sprintf("Google returned error: %s", errParam)
			}
			http.Error(w, errmsg, http.StatusBadRequest)
			slog.Warn("no authorization code in OAuth callback response",
				"google_error", r.URL.Query().Get("error"))
			sendResult(authCodeResult{err: fmt.Errorf("%s", errmsg)})
			return
		}
		slog.Debug("received authorization code", "length", len(code))
		fmt.Fprintf(w, "Authentication successful! You can close this tab.")
		sendResult(authCodeResult{code: code})
	})

	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			slog.Error("OAuth callback server listen error", "error", err)
			sendResult(authCodeResult{err: fmt.Errorf("listen: %w", err)})
		}
	}()
	return srv, resultChan
}

// mergeScopes returns base followed by the entries of extra that are not
// already present, preserving order.
func mergeScopes(base, extra []string) []string {
	merged := make([]string, 0, len(base)+len(extra))
	seen := make(map[string]struct{}, len(base)+len(extra))
	for _, list := range [][]string{base, extra} {
		for _, scope := range list {
			if _, dup := seen[scope]; dup {
				continue
			}
			seen[scope] = struct{}{}
			merged = append(merged, scope)
		}
	}
	return merged
}

func loginWithCachePath(ctx context.Context, config *oauth2.Config, cacheFile string, opts LoginOptions) (*http.Client, error) {
	pkce := opts.PKCE
	if len(opts.ExtraScopes) > 0 {
		// Work on a copy so the caller's config keeps its default scopes.
		scoped := *config
		scoped.Scopes = mergeScopes(config.Scopes, opts.ExtraScopes)
		config = &scoped
		slog.Debug("requesting additional OAuth scopes", "extraScopes", len(opts.ExtraScopes), "totalScopes", len(config.Scopes))
	} else if opts.ForceLogin {
		slog.Debug("ignoring cached token: a new login was requested")
	} else {
		client, ok, err := clientFromCachedToken(ctx, config, cacheFile)
		switch {
		case err != nil && (!opts.ReloginOnClientMismatch || IsNonInteractive(ctx)):
			// In non-interactive mode a re-login cannot happen; report the
			// mismatch itself rather than a generic "no valid cached token".
			return nil, err
		case err != nil:
			slog.Warn("cached token was issued for a different OAuth client; logging in again", "error", err)
		case ok:
			return client, nil
		}
	}

	// Token not found or invalid (or extra scopes requested): the full OAuth2
	// flow is needed. Fail fast before printing the URL or opening a browser
	// when the caller forbids interaction.
	if IsNonInteractive(ctx) {
		if len(opts.ExtraScopes) > 0 {
			return nil, fmt.Errorf("%w: requesting additional scopes needs browser login; run 'glasp login --use-project-scopes' interactively", ErrInteractiveLoginRequired)
		}
		if opts.ForceLogin {
			return nil, fmt.Errorf("%w: logging in with a new OAuth client (--creds) needs browser login; run it without --non-interactive", ErrInteractiveLoginRequired)
		}
		return nil, fmt.Errorf("%w: no valid cached token at %s; run 'glasp login' interactively, or use --auth or GLASP_AUTH", ErrInteractiveLoginRequired, cacheFile)
	}

	// Perform full OAuth2 flow

	// Start a local server on a random free port.
	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return nil, fmt.Errorf("failed to start local server: %w", err)
	}
	defer listener.Close()

	// Update the RedirectURL with the dynamically chosen port
	port := listener.Addr().(*net.TCPAddr).Port
	config.RedirectURL = fmt.Sprintf("http://localhost:%d/oauth2callback", port)

	stateToken, err := generateStateTokenFn()
	if err != nil {
		return nil, err
	}
	state := &oauthState{token: stateToken}
	var pkceVerifier string
	// prompt=consent (ApprovalForce) makes Google show the consent screen and
	// issue a refresh token every time. Without it, Google may skip consent
	// for scopes the user already granted (e.g. after `glasp logout`, which
	// only deletes the local cache, or when repeating
	// `login --use-project-scopes`) and omit refresh_token, leaving a cache
	// that stops working once the access token expires.
	authCodeOpts := []oauth2.AuthCodeOption{oauth2.AccessTypeOffline, oauth2.ApprovalForce}
	if pkce {
		pkceVerifier = oauth2.GenerateVerifier()
		authCodeOpts = append(authCodeOpts, oauth2.S256ChallengeOption(pkceVerifier))
		fmt.Fprintln(iostreams.Stderr, "PKCE enabled: requesting authorization with S256 code challenge")
	}
	authCodeURL := config.AuthCodeURL(stateToken, authCodeOpts...)
	fmt.Fprintf(iostreams.Stderr, "Go to the following link in your browser:\n%s\n", authCodeURL)
	openBrowserFn(authCodeURL)

	srv, resultChan := startCallbackServer(listener, state)
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if message, isError := shutdownServerMessage(srv.Shutdown(shutdownCtx)); message != "" {
			if isError {
				slog.Error(message)
			} else {
				fmt.Fprintln(iostreams.Stderr, message)
			}
		}
	}()
	timeout := EffectiveLoginTimeout(ctx)
	fmt.Fprintf(iostreams.Stderr, "Waiting for authentication flow to complete in browser (times out in %s)...\n", timeout)

	// Wait for the auth code, an error, cancellation or the timeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var result authCodeResult
	select {
	case result = <-resultChan:
	case <-ctx.Done():
		return nil, fmt.Errorf("authentication cancelled: %w", ctx.Err())
	case <-timer.C:
		return nil, fmt.Errorf("%w after %s; run 'glasp login' to try again", ErrLoginTimeout, timeout)
	}
	if result.err != nil {
		return nil, fmt.Errorf("authentication failed: %w", result.err)
	}

	// Exchange the code for a token
	var exchangeOpts []oauth2.AuthCodeOption
	if pkceVerifier != "" {
		exchangeOpts = append(exchangeOpts, oauth2.VerifierOption(pkceVerifier))
		fmt.Fprintln(iostreams.Stderr, "PKCE: exchanging authorization code with code_verifier")
	}
	token, err := config.Exchange(ctx, result.code, exchangeOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange authorization code: %w", err)
	}

	if strings.TrimSpace(token.RefreshToken) == "" {
		// Should not happen with prompt=consent, but keep the user informed:
		// without a refresh token the cached credentials expire with the
		// access token.
		slog.Warn("no refresh token was returned; the saved credentials will stop working when the access token expires. Revoke glasp's access in your Google Account settings and run 'glasp login' again")
	}

	// Save the token
	if err := saveTokenForClient(cacheFile, token, config.ClientID); err != nil {
		return nil, fmt.Errorf("failed to save token: %w", err)
	}

	return oauth2.NewClient(ctx, config.TokenSource(ctx, token)), nil
}

func shutdownServerMessage(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "OAuth callback server shutdown timed out; authentication already completed.", false
	}
	return fmt.Sprintf("Error shutting down server: %v", err), true
}
