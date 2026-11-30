package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManifest(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), []byte(content), 0644); err != nil {
		t.Fatalf("write manifest failed: %v", err)
	}
}

func TestLoadManifestScopes(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, `{
  "timeZone": "Asia/Tokyo",
  "oauthScopes": [
    "https://www.googleapis.com/auth/spreadsheets",
    "  https://www.googleapis.com/auth/script.external_request  ",
    "",
    "https://www.googleapis.com/auth/spreadsheets"
  ]
}`)
	got, err := LoadManifestScopes(dir)
	if err != nil {
		t.Fatalf("LoadManifestScopes failed: %v", err)
	}
	want := []string{
		"https://www.googleapis.com/auth/spreadsheets",
		"https://www.googleapis.com/auth/script.external_request",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("scopes=%v, want %v", got, want)
	}
}

func TestLoadManifestScopesNoScopes(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, `{"timeZone": "Asia/Tokyo"}`)
	got, err := LoadManifestScopes(dir)
	if err != nil {
		t.Fatalf("LoadManifestScopes failed: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no scopes, got %v", got)
	}
}

func TestLoadManifestScopesMissingIsNotExist(t *testing.T) {
	_, err := LoadManifestScopes(t.TempDir())
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected error wrapping fs.ErrNotExist, got %v", err)
	}
}

func TestLoadManifestScopesErrors(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
		wantErr  string
	}{
		{"missing", "", "not found"},
		{"malformed", `{"oauthScopes": `, "failed to parse"},
		{"wrong type", `{"oauthScopes": "https://www.googleapis.com/auth/drive"}`, "failed to parse"},
		{"non-https", `{"oauthScopes": ["http://example.com/scope"]}`, "invalid OAuth scope"},
		{"embedded space", `{"oauthScopes": ["https://a https://b"]}`, "invalid OAuth scope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.manifest != "" {
				writeManifest(t, dir, tt.manifest)
			}
			_, err := LoadManifestScopes(dir)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err=%v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
