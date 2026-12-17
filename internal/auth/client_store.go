package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/oauth2"

	"github.com/takihito/glasp/internal/fsutil"
	"github.com/takihito/glasp/internal/iostreams"
)

// ClientSecretFileName is the name of the saved OAuth client file inside
// .glasp/. `glasp login --creds <file>` writes it next to the token cache
// (access.json) so that later commands refresh the token with the same OAuth
// client that issued it. It is kept on logout so that a re-login does not need
// --creds again.
const ClientSecretFileName = "client_secret.json"

// ErrClientMismatch is returned when the cached token records a different
// OAuth client than the one that would be used to refresh it. A token can
// only be refreshed by the client that issued it.
var ErrClientMismatch = errors.New("cached token was issued for a different OAuth client")

// clientSecretFile models a Google OAuth client secret file as downloaded
// from the Google Cloud Console.
type clientSecretFile struct {
	Installed *clientSecretEntry `json:"installed,omitempty"`
	Web       *clientSecretEntry `json:"web,omitempty"`
}

type clientSecretEntry struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// LoadClientSecretFile reads a Google OAuth client secret file (the JSON
// downloaded for an OAuth client of type "Desktop app") and returns an OAuth
// config with glasp's default scopes. "Web application" clients are rejected:
// glasp receives the OAuth callback on a random localhost port, which cannot
// match the fixed redirect URIs a web client requires.
func LoadClientSecretFile(path string) (*oauth2.Config, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, fmt.Errorf("OAuth client secret file path is required")
	}
	cleanPath := filepath.Clean(trimmed)
	data, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read OAuth client secret file %s: %w", cleanPath, err)
	}
	var file clientSecretFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse OAuth client secret file %s: %w", cleanPath, err)
	}
	if file.Installed == nil {
		if file.Web != nil {
			return nil, fmt.Errorf("OAuth client secret file %s is for a \"Web application\" client, which glasp cannot use; create an OAuth client of type \"Desktop app\" and download its JSON", cleanPath)
		}
		return nil, fmt.Errorf("OAuth client secret file %s has no \"installed\" client; download the JSON of an OAuth client of type \"Desktop app\"", cleanPath)
	}
	clientID := strings.TrimSpace(file.Installed.ClientID)
	clientSecret := strings.TrimSpace(file.Installed.ClientSecret)
	var missing []string
	if clientID == "" {
		missing = append(missing, "client_id")
	}
	if clientSecret == "" {
		missing = append(missing, "client_secret")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("OAuth client secret file %s is missing %s", cleanPath, strings.Join(missing, ", "))
	}
	return buildOAuthConfig(clientID, clientSecret), nil
}

// projectCacheFile returns the token cache path of a project.
func projectCacheFile(projectRoot string) string {
	return filepath.Join(projectRoot, ".glasp", "access.json")
}

// clientSecretPathForCache returns the saved OAuth client path that belongs
// to a token cache file: both live in the same .glasp/ directory.
func clientSecretPathForCache(cacheFile string) string {
	return filepath.Join(filepath.Dir(cacheFile), ClientSecretFileName)
}

// ClientSecretPath returns the path of the saved OAuth client of a project.
func ClientSecretPath(projectRoot string) string {
	return clientSecretPathForCache(projectCacheFile(projectRoot))
}

// ConfigForProject returns the OAuth config used with the project's token
// cache: the client saved by `glasp login --creds` when present, otherwise
// Config() (GLASP_CLIENT_ID/GLASP_CLIENT_SECRET, then the build-time values).
func ConfigForProject(projectRoot string) (*oauth2.Config, error) {
	return configForCacheFile(projectCacheFile(projectRoot))
}

// configForCacheFile resolves the OAuth config for a token cache file. See
// ConfigForProject.
func configForCacheFile(cacheFile string) (*oauth2.Config, error) {
	path := clientSecretPathForCache(cacheFile)
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return configFn()
		}
		return nil, fmt.Errorf("failed to check saved OAuth client %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("saved OAuth client %s is not a regular file; run 'glasp login --creds <client_secret.json>' again, or delete it", path)
	}
	if err := checkSavedClientTrusted(path, info); err != nil {
		return nil, err
	}
	cfg, err := LoadClientSecretFile(path)
	if err != nil {
		return nil, fmt.Errorf("saved OAuth client is unusable (run 'glasp login --creds <client_secret.json>' again): %w", err)
	}
	fmt.Fprintf(iostreams.Stderr, "Using OAuth client %s from %s\n", maskClientID(cfg.ClientID), path)
	return cfg, nil
}

// SaveProjectClient saves the OAuth client of cfg to the project's
// .glasp/client_secret.json (0600, written atomically). Only the client ID and
// secret are stored, in the "installed" format LoadClientSecretFile reads.
func SaveProjectClient(projectRoot string, cfg *oauth2.Config) error {
	if cfg == nil || strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" {
		return fmt.Errorf("OAuth client ID and secret are required")
	}
	path := ClientSecretPath(projectRoot)
	data, err := json.MarshalIndent(clientSecretFile{Installed: &clientSecretEntry{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
	}}, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal OAuth client: %w", err)
	}
	if err := ensureTokenCacheDir(path); err != nil {
		return err
	}
	fmt.Fprintf(iostreams.Stderr, "Saving OAuth client to: %s\n", path)
	if err := fsutil.WriteFileAtomicPrepared(path, append(data, '\n'), 0600, restrictToCurrentUser); err != nil {
		return fmt.Errorf("failed to save OAuth client: %w", err)
	}
	return nil
}

// maskClientID shortens an OAuth client ID for messages. Client IDs are not
// secret, but the full value is not needed to tell two clients apart.
func maskClientID(clientID string) string {
	const keep = 12
	if len(clientID) <= keep {
		return clientID
	}
	return clientID[:keep] + "..."
}

// checkCachedClient compares the client ID recorded in the token cache with
// the client that is about to use it. An empty recorded ID (caches written
// before glasp recorded it, or imported with `login --auth`) is not checked.
func checkCachedClient(cacheFile, recordedClientID string, config *oauth2.Config) error {
	if recordedClientID == "" || config == nil || recordedClientID == config.ClientID {
		return nil
	}
	return fmt.Errorf("%w: %s was issued for client %s but the current client is %s; run 'glasp login' again (add --creds <client_secret.json> for your own OAuth client), or use the client the token was issued for",
		ErrClientMismatch, cacheFile, maskClientID(recordedClientID), maskClientID(config.ClientID))
}
