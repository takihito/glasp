package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ManifestFileName is the Apps Script project manifest file name.
const ManifestFileName = "appsscript.json"

// manifestScopes is the subset of appsscript.json needed to read OAuth scopes.
type manifestScopes struct {
	OAuthScopes []string `json:"oauthScopes"`
}

// LoadManifestScopes reads appsscript.json in dir and returns its oauthScopes,
// trimmed and de-duplicated in declaration order. It returns an error when
// the manifest is missing or malformed, or when a scope is not an https URL.
// An empty slice (with nil error) means the manifest declares no scopes.
func LoadManifestScopes(dir string) ([]string, error) {
	path := filepath.Join(dir, ManifestFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Wrap err so callers can detect the missing manifest with
			// errors.Is(err, fs.ErrNotExist).
			return nil, fmt.Errorf("%s not found in %s: %w", ManifestFileName, dir, err)
		}
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var manifest manifestScopes
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	scopes := make([]string, 0, len(manifest.OAuthScopes))
	seen := make(map[string]struct{}, len(manifest.OAuthScopes))
	for _, raw := range manifest.OAuthScopes {
		scope := strings.TrimSpace(raw)
		if scope == "" {
			continue
		}
		// The manifest may come from a cloned repository; accept only
		// well-formed scope URLs so nothing unexpected is injected into
		// the authorization request.
		if !strings.HasPrefix(scope, "https://") || strings.ContainsAny(scope, " \t\r\n") {
			return nil, fmt.Errorf("invalid OAuth scope %q in %s", scope, path)
		}
		if _, dup := seen[scope]; dup {
			continue
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	return scopes, nil
}
