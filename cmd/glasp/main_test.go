package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/kong"
	"github.com/takihito/glasp/internal/auth"
	"github.com/takihito/glasp/internal/config"
	"github.com/takihito/glasp/internal/history"
	"github.com/takihito/glasp/internal/iostreams"
	"google.golang.org/api/script/v1"
)

type fakeScriptClient struct {
	createProjectResp *script.Project
	createProjectErr  error
	getProjectResp    *script.Project
	getProjectErr     error
	getContentResp    *script.Content
	getContentErr     error
	updateContentResp *script.Content
	updateContentErr  error
	createVersionResp *script.Version
	createVersionErr  error
	createDeployResp  *script.Deployment
	createDeployErr   error
	updateDeployResp  *script.Deployment
	updateDeployErr   error
	listDeployResp    []*script.Deployment
	listDeployErr     error
	runFunctionResp   *script.Operation
	runFunctionErr    error

	createProjectTitle  string
	createProjectParent string
	getProjectScriptID  string
	getContentScriptID  string
	updateScriptID      string
	updateContent       *script.Content
	createVersionID     string
	createVersionDesc   string
	createDeployID      string
	createDeployConfig  *script.DeploymentConfig
	updateDeployID      string
	updateDeploymentID  string
	updateDeployConfig  *script.DeploymentConfig
	listDeployScriptID  string
	runFunctionScriptID string
	runFunctionName     string
	runFunctionParams   []any
	runFunctionDevMode  bool

	createProjectCalled bool
	getProjectCalled    bool
	getContentCalled    bool
	updateContentCalled bool
	createVersionCalled bool
	createDeployCalled  bool
	updateDeployCalled  bool
	listDeployCalled    bool
	runFunctionCalled   bool
}

func (f *fakeScriptClient) CreateProject(ctx context.Context, title, parentID string) (*script.Project, error) {
	f.createProjectCalled = true
	f.createProjectTitle = title
	f.createProjectParent = parentID
	if f.createProjectErr != nil {
		return nil, f.createProjectErr
	}
	return f.createProjectResp, nil
}

func (f *fakeScriptClient) GetProject(ctx context.Context, scriptID string) (*script.Project, error) {
	f.getProjectCalled = true
	f.getProjectScriptID = scriptID
	if f.getProjectErr != nil {
		return nil, f.getProjectErr
	}
	return f.getProjectResp, nil
}

func (f *fakeScriptClient) GetContent(ctx context.Context, scriptID string, versionNumber int64) (*script.Content, error) {
	f.getContentCalled = true
	f.getContentScriptID = scriptID
	if f.getContentErr != nil {
		return nil, f.getContentErr
	}
	return f.getContentResp, nil
}

func (f *fakeScriptClient) UpdateContent(ctx context.Context, scriptID string, content *script.Content) (*script.Content, error) {
	f.updateContentCalled = true
	f.updateScriptID = scriptID
	f.updateContent = content
	if f.updateContentErr != nil {
		return nil, f.updateContentErr
	}
	return f.updateContentResp, nil
}

func (f *fakeScriptClient) CreateVersion(ctx context.Context, scriptID, description string) (*script.Version, error) {
	f.createVersionCalled = true
	f.createVersionID = scriptID
	f.createVersionDesc = description
	if f.createVersionErr != nil {
		return nil, f.createVersionErr
	}
	return f.createVersionResp, nil
}

func (f *fakeScriptClient) CreateDeployment(ctx context.Context, scriptID string, deploymentConfig *script.DeploymentConfig) (*script.Deployment, error) {
	f.createDeployCalled = true
	f.createDeployID = scriptID
	f.createDeployConfig = deploymentConfig
	if f.createDeployErr != nil {
		return nil, f.createDeployErr
	}
	return f.createDeployResp, nil
}

func (f *fakeScriptClient) UpdateDeployment(ctx context.Context, scriptID, deploymentID string, deploymentConfig *script.DeploymentConfig) (*script.Deployment, error) {
	f.updateDeployCalled = true
	f.updateDeployID = scriptID
	f.updateDeploymentID = deploymentID
	f.updateDeployConfig = deploymentConfig
	if f.updateDeployErr != nil {
		return nil, f.updateDeployErr
	}
	return f.updateDeployResp, nil
}

func (f *fakeScriptClient) ListDeployments(ctx context.Context, scriptID string) ([]*script.Deployment, error) {
	f.listDeployCalled = true
	f.listDeployScriptID = scriptID
	if f.listDeployErr != nil {
		return nil, f.listDeployErr
	}
	return f.listDeployResp, nil
}

func (f *fakeScriptClient) RunFunction(ctx context.Context, scriptID, functionName string, params []any, devMode bool) (*script.Operation, error) {
	f.runFunctionCalled = true
	f.runFunctionScriptID = scriptID
	f.runFunctionName = functionName
	f.runFunctionParams = params
	f.runFunctionDevMode = devMode
	if f.runFunctionErr != nil {
		return nil, f.runFunctionErr
	}
	return f.runFunctionResp, nil
}

func useTempDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	originalWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get current dir: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("Failed to change dir: %v", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to resolve current dir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(originalWD)
	})
	return cwd
}

func sampleContent() *script.Content {
	return &script.Content{
		Files: []*script.File{
			{
				Name:   "Code",
				Type:   "SERVER_JS",
				Source: "function a() {}",
			},
			{
				Name:   "appsscript",
				Type:   "JSON",
				Source: "{}",
			},
		},
	}
}

func TestRecordRunHistoryStoresArchiveMetaAndCommand(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	meta := runArchiveMeta{
		Enabled:   true,
		Direction: "pull",
		Path:      filepath.Join(root, ".glasp", "archive", "script-id", "pull", "20260308_120000"),
	}

	// The command name is the canonical command resolved by kong (see
	// selectedCommandName); recordRunHistory stores it verbatim.
	recordRunHistory([]string{"open", "--foo"}, "open-script", 15*time.Millisecond, nil, meta)

	entries, err := history.Read(root, history.ReadOptions{Order: "asc"})
	if err != nil {
		t.Fatalf("history.Read failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one history entry, got %d", len(entries))
	}
	entry := entries[0]
	if entry.Command != "open-script" {
		t.Fatalf("expected command open-script, got %q", entry.Command)
	}
	if !entry.Archive.Enabled || entry.Archive.Direction != "pull" {
		t.Fatalf("unexpected archive metadata: %#v", entry.Archive)
	}
	if entry.Archive.Path == "" {
		t.Fatalf("expected archive path to be populated")
	}
}

func findContentFile(content *script.Content, name string) *script.File {
	if content == nil {
		return nil
	}
	for _, file := range content.Files {
		if file != nil && file.Name == name {
			return file
		}
	}
	return nil
}

// captureStdout redirects the package-level stdout writer into a buffer for
// the duration of run.
func captureStdout(t *testing.T, run func() error) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	orig := iostreams.Stdout
	iostreams.Stdout = &buf
	defer func() { iostreams.Stdout = orig }()
	runErr := run()
	return buf.String(), runErr
}

// captureOutput redirects the package-level stdout and stderr writers into
// separate buffers for the duration of run.
func captureOutput(t *testing.T, run func() error) (string, string, error) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	origOut, origErr := iostreams.Stdout, iostreams.Stderr
	iostreams.Stdout, iostreams.Stderr = &outBuf, &errBuf
	defer func() { iostreams.Stdout, iostreams.Stderr = origOut, origErr }()
	runErr := run()
	return outBuf.String(), errBuf.String(), runErr
}

func TestSelectedCommandName(t *testing.T) {
	// parseCommandName parses args through a real kong CLI and returns the
	// command name selectedCommandName derives, mirroring main()'s flow.
	parseCommandName := func(t *testing.T, args []string) string {
		t.Helper()
		var cli CLI
		p, err := kong.New(&cli, kong.Name("glasp"))
		if err != nil {
			t.Fatalf("kong.New failed: %v", err)
		}
		ctx, err := p.Parse(args)
		if err != nil {
			t.Fatalf("parse %v failed: %v", args, err)
		}
		return selectedCommandName(ctx)
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"single command", []string{"pull", "--dryrun"}, "pull"},
		{"nested config subcommand", []string{"config", "init"}, "config init"},
		{"positional value is not recorded", []string{"clone", "SCRIPT_ID"}, "clone"},
		{"function name positional is not recorded", []string{"run-function", "myFunc"}, "run-function"},
		{"valued global flag before subcommand", []string{"--timeout", "60", "push", "--archive"}, "push"},
		{"--dir value before subcommand", []string{"--dir", "/tmp", "version"}, "version"},
		{"short -C value before subcommand", []string{"-C", "/tmp", "pull"}, "pull"},
		{"boolean global flag", []string{"--no-timeout", "push"}, "push"},
		{"--flag=value form before subcommand", []string{"--timeout=60", "push"}, "push"},
		{"valued global flag before nested config", []string{"--timeout", "30", "config", "init"}, "config init"},
		// Aliases resolve to their canonical command names.
		{"open alias resolves to canonical", []string{"open", "--scriptId", "abc"}, "open-script"},
		{"create alias resolves to canonical", []string{"create"}, "create-script"},
		{"deploy alias resolves to canonical", []string{"deploy", "DEPLOY_ID"}, "update-deployment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseCommandName(t, tc.args); got != tc.want {
				t.Fatalf("selectedCommandName(%v) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}

	t.Run("nil context returns empty", func(t *testing.T) {
		if got := selectedCommandName(nil); got != "" {
			t.Fatalf("selectedCommandName(nil) = %q, want empty", got)
		}
	})
}

func TestSanitizeHistoryArgs(t *testing.T) {
	args := []string{
		"run-function",
		"--auth", "/tmp/.clasprc.json",
		"--params", `["token-value"]`,
		"--token=abc123",
		"--api-key=xyz",
		"--my-auth", "abc",
		"--auth-token=def",
		"--service-key", "ghi",
		"--password", "p@ss",
		"--secret", "s3",
		"--normal", "ok",
	}
	got := sanitizeHistoryArgs(args)
	want := []string{
		"run-function",
		"--auth", "REDACTED",
		"--params", "REDACTED",
		"--token=REDACTED",
		"--api-key=REDACTED",
		"--my-auth", "REDACTED",
		"--auth-token=REDACTED",
		"--service-key", "REDACTED",
		"--password", "REDACTED",
		"--secret", "REDACTED",
		"--normal", "ok",
	}
	if len(got) != len(want) {
		t.Fatalf("length mismatch: got=%d want=%d (%#v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg[%d] mismatch: got=%q want=%q", i, got[i], want[i])
		}
	}
}

func TestSanitizeHistoryArgsShortFlags(t *testing.T) {
	args := []string{
		"run-function",
		"myFunc",
		"-p", `["secret-value"]`,
		"--nondev",
	}
	got := sanitizeHistoryArgs(args)
	want := []string{
		"run-function",
		"myFunc",
		"-p", "REDACTED",
		"--nondev",
	}
	if len(got) != len(want) {
		t.Fatalf("length mismatch: got=%d want=%d (%#v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg[%d] mismatch: got=%q want=%q", i, got[i], want[i])
		}
	}
}

func TestCLIDirFlagParsed(t *testing.T) {
	var cli CLI
	p, err := kong.New(&cli)
	if err != nil {
		t.Fatalf("kong.New failed: %v", err)
	}
	if _, err = p.Parse([]string{"--dir", "/tmp", "version"}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if cli.Dir != "/tmp" {
		t.Fatalf("expected Dir=/tmp, got %q", cli.Dir)
	}
}

func TestCLIDirEnvVar(t *testing.T) {
	t.Setenv("GLASP_DIR", "/tmp")
	var cli CLI
	p, err := kong.New(&cli)
	if err != nil {
		t.Fatalf("kong.New failed: %v", err)
	}
	if _, err = p.Parse([]string{"version"}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if cli.Dir != "/tmp" {
		t.Fatalf("expected Dir=/tmp from GLASP_DIR, got %q", cli.Dir)
	}
}

func TestCLIDirShortFlag(t *testing.T) {
	var cli CLI
	p, err := kong.New(&cli)
	if err != nil {
		t.Fatalf("kong.New failed: %v", err)
	}
	if _, err = p.Parse([]string{"-C", "/tmp", "version"}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if cli.Dir != "/tmp" {
		t.Fatalf("expected Dir=/tmp via -C, got %q", cli.Dir)
	}
}

func TestSanitizeHistoryArgsDirNotRedacted(t *testing.T) {
	args := []string{"push", "--dir", "/workspace/gas", "--auth", "/tmp/.clasprc.json"}
	got := sanitizeHistoryArgs(args)
	if got[2] == "REDACTED" {
		t.Fatalf("--dir value should not be redacted, but was")
	}
	if got[2] != "/workspace/gas" {
		t.Fatalf("expected --dir value preserved as /workspace/gas, got %q", got[2])
	}
	// --auth should still be redacted
	if got[4] != "REDACTED" {
		t.Fatalf("expected --auth value to be redacted, got %q", got[4])
	}
}

// TestCaptureOutputIncludesAuthPackageOutput guards the shared iostreams
// writers: redirecting them from cmd/glasp must also capture what
// internal/auth prints, so no user-facing output escapes test capture.
func TestCaptureOutputIncludesAuthPackageOutput(t *testing.T) {
	root := useTempDir(t)
	// Anchor the project root in the temp dir so logout only looks at
	// root/.glasp/access.json, which does not exist.
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	out, errOut, err := captureOutput(t, func() error { return (&LogoutCmd{}).Run(nil) })
	if err != nil {
		t.Fatalf("LogoutCmd.Run failed: %v", err)
	}
	if !strings.Contains(out, "No cached token found at") {
		t.Fatalf("expected auth package output on captured stdout, got %q", out)
	}
	if !strings.Contains(out, "Logout successful.") {
		t.Fatalf("expected command output on captured stdout, got %q", out)
	}
	if errOut != "" {
		t.Fatalf("expected nothing on stderr, got %q", errOut)
	}
}

func TestNonInteractiveFlagAndEnvParse(t *testing.T) {
	parse := func(t *testing.T, args ...string) CLI {
		t.Helper()
		var cli CLI
		parser, err := kong.New(&cli)
		if err != nil {
			t.Fatalf("failed to build parser: %v", err)
		}
		if _, err := parser.Parse(args); err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		return cli
	}

	t.Run("default", func(t *testing.T) {
		unsetEnv(t, "GLASP_NON_INTERACTIVE")
		if parse(t, "push").NonInteractive {
			t.Fatalf("expected interactive by default")
		}
	})
	t.Run("flag", func(t *testing.T) {
		unsetEnv(t, "GLASP_NON_INTERACTIVE")
		if !parse(t, "--non-interactive", "run-function", "f").NonInteractive {
			t.Fatalf("expected --non-interactive to enable it")
		}
	})
	t.Run("env", func(t *testing.T) {
		t.Setenv("GLASP_NON_INTERACTIVE", "1")
		if !parse(t, "push").NonInteractive {
			t.Fatalf("expected GLASP_NON_INTERACTIVE=1 to enable it")
		}
	})
}

func TestNewBaseContextCarriesNonInteractive(t *testing.T) {
	if !auth.IsNonInteractive(newBaseContext(true, 0)) {
		t.Fatalf("expected non-interactive context")
	}
	if auth.IsNonInteractive(newBaseContext(false, 0)) {
		t.Fatalf("expected interactive context")
	}
	rc := &runContext{ctx: newBaseContext(true, 0)}
	if !auth.IsNonInteractive(rc.Context()) {
		t.Fatalf("expected runContext to expose the non-interactive context")
	}
}

// unsetEnv removes key for the duration of the test and restores it after.
// kong rejects a bool env var that is set to an empty string, so tests must
// unset it rather than set it to "".
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "") // registers restoration of the original value
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unsetenv %s: %v", key, err)
	}
}

func TestResolveLoginTimeout(t *testing.T) {
	if got := resolveLoginTimeout(0); got != 0 {
		t.Fatalf("expected 0 (keep auth default), got %s", got)
	}
	if got := resolveLoginTimeout(90); got != 90*time.Second {
		t.Fatalf("expected 90s, got %s", got)
	}
	var got time.Duration
	out := captureLog(t, func() { got = resolveLoginTimeout(-5) })
	if got != 0 {
		t.Fatalf("expected negative value to keep auth default, got %s", got)
	}
	if !strings.Contains(out, "--login-timeout/GLASP_LOGIN_TIMEOUT value is negative") {
		t.Fatalf("expected a warning for a negative value, got log: %q", out)
	}
	if got := resolveLoginTimeout(1800); got != 30*time.Minute {
		t.Fatalf("expected the maximum itself to be accepted, got %s", got)
	}
	out = captureLog(t, func() { got = resolveLoginTimeout(1801) })
	if got != auth.MaxLoginTimeout {
		t.Fatalf("expected value above the maximum to be capped at %s, got %s", auth.MaxLoginTimeout, got)
	}
	if !strings.Contains(out, "exceeds the maximum") {
		t.Fatalf("expected a warning for a value above the maximum, got log: %q", out)
	}
}

func TestLoginTimeoutFlagEnvAndContext(t *testing.T) {
	parse := func(t *testing.T, args ...string) CLI {
		t.Helper()
		var cli CLI
		parser, err := kong.New(&cli)
		if err != nil {
			t.Fatalf("failed to build parser: %v", err)
		}
		if _, err := parser.Parse(args); err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		return cli
	}

	t.Run("flag", func(t *testing.T) {
		unsetEnv(t, "GLASP_LOGIN_TIMEOUT")
		cli := parse(t, "--login-timeout", "120", "login")
		if cli.LoginTimeout != 120 {
			t.Fatalf("expected 120, got %d", cli.LoginTimeout)
		}
		ctx := newBaseContext(cli.NonInteractive, resolveLoginTimeout(cli.LoginTimeout))
		if got := auth.EffectiveLoginTimeout(ctx); got != 2*time.Minute {
			t.Fatalf("expected 2m in context, got %s", got)
		}
	})
	t.Run("env", func(t *testing.T) {
		t.Setenv("GLASP_LOGIN_TIMEOUT", "30")
		cli := parse(t, "push")
		ctx := newBaseContext(cli.NonInteractive, resolveLoginTimeout(cli.LoginTimeout))
		if got := auth.EffectiveLoginTimeout(ctx); got != 30*time.Second {
			t.Fatalf("expected 30s in context, got %s", got)
		}
	})
	t.Run("default", func(t *testing.T) {
		unsetEnv(t, "GLASP_LOGIN_TIMEOUT")
		cli := parse(t, "push")
		ctx := newBaseContext(cli.NonInteractive, resolveLoginTimeout(cli.LoginTimeout))
		if got := auth.EffectiveLoginTimeout(ctx); got != auth.DefaultLoginTimeout {
			t.Fatalf("expected default %s, got %s", auth.DefaultLoginTimeout, got)
		}
	})
}
