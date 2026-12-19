package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/takihito/glasp/internal/auth"
	"github.com/takihito/glasp/internal/config"
	"github.com/takihito/glasp/internal/iostreams"
	"github.com/takihito/glasp/internal/syncer"
	"golang.org/x/oauth2"
)

// LoginCmd represents the 'login' subcommand.
type LoginCmd struct {
	Auth  string `help:"Path to .clasprc.json to import as login credentials."`
	Creds string `name:"creds" env:"GLASP_CREDS" help:"Path to an OAuth client secret file (Desktop app type) downloaded from Google Cloud Console. Logs in with that client and saves it to .glasp/client_secret.json for later commands. Always performs a fresh login."`
	PKCE  bool   `name:"pkce" env:"GLASP_USE_PKCE" help:"Enable PKCE (Proof Key for Code Exchange) for the interactive OAuth login flow."`

	UseProjectScopes bool `name:"use-project-scopes" env:"GLASP_USE_PROJECT_SCOPES" help:"Also request the oauthScopes declared in the project's appsscript.json (needed by 'run-function'). Always performs a fresh login."`
}

// Run executes the login command.
// The project root is resolved the same way as other commands: the nearest
// directory containing .clasp.json, searching upward from the current
// directory. Only when no project exists yet is an empty .clasp.json
// created in the current directory.
func (c *LoginCmd) Run(rc *runContext) error {
	authPath := strings.TrimSpace(c.Auth)
	credsPath := strings.TrimSpace(c.Creds)
	if authPath != "" && c.UseProjectScopes {
		return fmt.Errorf("login failed: --use-project-scopes cannot be combined with --auth")
	}
	if authPath != "" && credsPath != "" {
		return fmt.Errorf("login failed: --creds cannot be combined with --auth")
	}
	// Validate the client secret file before anything is written, so a bad
	// file does not leave an empty .clasp.json behind.
	var credsConfig *oauth2.Config
	if credsPath != "" {
		cfg, err := auth.LoadClientSecretFile(credsPath)
		if err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
		credsConfig = cfg
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	projectRoot, err := config.FindProjectRoot()
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	if projectRoot == "" && c.UseProjectScopes {
		// --use-project-scopes reads appsscript.json from an existing
		// project; do not leave an empty .clasp.json behind when there is
		// none.
		return fmt.Errorf("login failed: --use-project-scopes requires an existing project (.clasp.json not found): run 'glasp login' and then 'glasp clone <scriptId>', then retry 'glasp login --use-project-scopes'")
	}
	if projectRoot == "" {
		projectRoot = cwd
		if err := config.SaveClaspConfig(projectRoot, &config.ClaspConfig{}); err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
	} else if filepath.Clean(projectRoot) != filepath.Clean(cwd) {
		fmt.Fprintf(iostreams.Stderr, "Project root: %s\n", projectRoot)
	}

	if authPath != "" {
		cacheFile := filepath.Join(projectRoot, ".glasp", "access.json")
		if err := auth.ImportAuthFile(authPath, cacheFile); err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
		fmt.Fprintln(iostreams.Stdout, "Login successful.")
		return nil
	}

	// Client priority: --creds / GLASP_CREDS, then the client saved by an
	// earlier `login --creds` (.glasp/client_secret.json), then
	// GLASP_CLIENT_ID/GLASP_CLIENT_SECRET, then the build-time values.
	oauthConfig := credsConfig
	if oauthConfig == nil {
		oauthConfig, err = auth.ConfigForProject(projectRoot)
		if err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
	}
	opts := auth.LoginOptions{
		PKCE:                    c.PKCE,
		ForceLogin:              credsConfig != nil,
		ReloginOnClientMismatch: true,
	}
	if c.UseProjectScopes {
		scopes, err := loadProjectScopes(projectRoot)
		if err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
		if len(scopes) == 0 {
			slog.Warn("appsscript.json declares no oauthScopes; logging in with default scopes only")
		} else {
			fmt.Fprintf(iostreams.Stderr, "Requesting %d project scope(s) from %s:\n", len(scopes), config.ManifestFileName)
			for _, scope := range scopes {
				fmt.Fprintf(iostreams.Stderr, "  %s\n", scope)
			}
		}
		opts.ExtraScopes = scopes
	}
	_, err = auth.LoginWithOptions(rc.Context(), oauthConfig, opts)
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	// Save the client only after the token was issued, so a failed or
	// cancelled login keeps the previous client/token pair intact.
	if credsConfig != nil {
		if err := auth.SaveProjectClient(projectRoot, credsConfig); err != nil {
			return fmt.Errorf("login failed: %w", err)
		}
	}
	fmt.Fprintln(iostreams.Stdout, "Login successful.")
	return nil
}

// loadProjectScopes reads oauthScopes from appsscript.json in the project's
// content directory (projectRoot joined with rootDir from .clasp.json).
func loadProjectScopes(projectRoot string) ([]string, error) {
	cfg, err := config.LoadClaspConfig(projectRoot)
	if err != nil {
		return nil, err
	}
	dir, err := syncer.ResolveContentDir(projectRoot, cfg.RootDir)
	if err != nil {
		return nil, err
	}
	scopes, err := config.LoadManifestScopes(dir)
	if errors.Is(err, fs.ErrNotExist) {
		// appsscript.json only exists locally after clone/pull, which need a
		// login with the default scopes first. Point the user to that order.
		return nil, fmt.Errorf("%w\n%s is fetched by clone/pull: run 'glasp login' and then 'glasp clone <scriptId>' (or 'glasp pull'), then retry 'glasp login --use-project-scopes'", err, config.ManifestFileName)
	}
	return scopes, err
}

// LogoutCmd represents the 'logout' subcommand.
type LogoutCmd struct{}

// Run executes the logout command.
func (c *LogoutCmd) Run(rc *runContext) error {
	err := auth.Logout()
	if err != nil {
		return fmt.Errorf("logout failed: %w", err)
	}
	fmt.Fprintln(iostreams.Stdout, "Logout successful.")
	return nil
}
