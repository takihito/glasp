package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/takihito/glasp/internal/config"
	"github.com/takihito/glasp/internal/iostreams"
	"google.golang.org/api/script/v1"
)

func TestRunFunctionCLIParsesOptions(t *testing.T) {
	var cli CLI
	parser, err := kong.New(&cli)
	if err != nil {
		t.Fatalf("failed to build parser: %v", err)
	}
	_, err = parser.Parse([]string{"run-function", "hello", "--nondev", "--params", `["a",1]`})
	if err != nil {
		t.Fatalf("expected run-function to parse, got %v", err)
	}
	if cli.RunFunction.FunctionName != "hello" {
		t.Fatalf("expected function hello, got %q", cli.RunFunction.FunctionName)
	}
	if !cli.RunFunction.NonDev {
		t.Fatalf("expected nondev true")
	}
	if cli.RunFunction.Params != `["a",1]` {
		t.Fatalf("expected params preserved, got %q", cli.RunFunction.Params)
	}
	if cli.RunFunction.ResultOnly {
		t.Fatalf("expected result-only false by default")
	}
}

func TestRunFunctionCLIParsesResultOnly(t *testing.T) {
	var cli CLI
	parser, err := kong.New(&cli)
	if err != nil {
		t.Fatalf("failed to build parser: %v", err)
	}
	if _, err := parser.Parse([]string{"run-function", "hello", "--result-only"}); err != nil {
		t.Fatalf("expected run-function --result-only to parse, got %v", err)
	}
	if !cli.RunFunction.ResultOnly {
		t.Fatalf("expected result-only true")
	}
}

func TestWriteRunResult(t *testing.T) {
	const typ = `"@type":"type.googleapis.com/google.apps.script.v1.ExecutionResponse"`
	tests := []struct {
		name       string
		resp       string
		resultOnly bool
		want       string
		wantErr    bool
	}{
		{name: "full response by default", resp: `{` + typ + `,"result":"ok"}`, want: `{` + typ + `,"result":"ok"}` + "\n"},
		{name: "empty response by default", resp: ``, want: "{}\n"},
		{name: "string unquoted", resp: `{` + typ + `,"result":"RESULT TEXT"}`, resultOnly: true, want: "RESULT TEXT\n"},
		{name: "string with newline and escapes", resp: `{"result":"line1\nline2 \"q\" \u3042"}`, resultOnly: true, want: "line1\nline2 \"q\" あ\n"},
		{name: "empty string", resp: `{"result":""}`, resultOnly: true, want: "\n"},
		{name: "number", resp: `{"result":42}`, resultOnly: true, want: "42\n"},
		{name: "bool", resp: `{"result":true}`, resultOnly: true, want: "true\n"},
		{name: "object compacted", resp: `{"result":{ "a" : 1,
 "b":[1, 2] }}`, resultOnly: true, want: `{"a":1,"b":[1,2]}` + "\n"},
		{name: "array", resp: `{"result":["x",1]}`, resultOnly: true, want: `["x",1]` + "\n"},
		{name: "null result", resp: `{"result":null}`, resultOnly: true, want: ""},
		{name: "missing result", resp: `{` + typ + `}`, resultOnly: true, want: ""},
		{name: "empty response", resp: ``, resultOnly: true, want: ""},
		{name: "invalid json", resp: `not-json`, resultOnly: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := writeRunResult(&buf, []byte(tt.resp), tt.resultOnly)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got output %q", buf.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("writeRunResult failed: %v", err)
			}
			if got := buf.String(); got != tt.want {
				t.Fatalf("output mismatch:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestRunFunctionCommandFlow(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	fake := &fakeScriptClient{
		runFunctionResp: &script.Operation{
			Done:     true,
			Response: []byte(`{"result":"ok"}`),
		},
	}
	orig := newScriptClientWithCacheAuthFn
	t.Cleanup(func() { newScriptClientWithCacheAuthFn = orig })
	newScriptClientWithCacheAuthFn = func(ctx context.Context, cachePath, authPath string) (scriptClient, error) {
		return fake, nil
	}

	cmd := RunFunctionCmd{FunctionName: "hello", Params: `["a",1]`}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("RunFunctionCmd.Run failed: %v", err)
	}
	if !fake.runFunctionCalled {
		t.Fatalf("expected RunFunction to be called")
	}
	if fake.runFunctionScriptID != "script-id" {
		t.Fatalf("expected script-id, got %s", fake.runFunctionScriptID)
	}
	if fake.runFunctionName != "hello" {
		t.Fatalf("expected function hello, got %s", fake.runFunctionName)
	}
	if !fake.runFunctionDevMode {
		t.Fatalf("expected devMode=true by default")
	}
	if len(fake.runFunctionParams) != 2 {
		t.Fatalf("unexpected params: %#v", fake.runFunctionParams)
	}
}

func TestRunFunctionCommandRejectsUnfinishedOperation(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	fake := &fakeScriptClient{
		runFunctionResp: &script.Operation{
			Done: false,
		},
	}
	orig := newScriptClientWithCacheAuthFn
	t.Cleanup(func() { newScriptClientWithCacheAuthFn = orig })
	newScriptClientWithCacheAuthFn = func(ctx context.Context, cachePath, authPath string) (scriptClient, error) {
		return fake, nil
	}

	cmd := RunFunctionCmd{FunctionName: "hello"}
	err := cmd.Run(nil)
	if err == nil {
		t.Fatalf("expected unfinished operation error")
	}
	if !strings.Contains(err.Error(), "still in progress") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunFunctionCommandRejectsNonJSONArrayParams(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	cmd := RunFunctionCmd{FunctionName: "hello", Params: `{"k":"v"}`}
	err := cmd.Run(nil)
	if err == nil {
		t.Fatalf("expected params validation error")
	}
	if !strings.Contains(err.Error(), "params must be a JSON array") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunFunctionCommandResultOnly(t *testing.T) {
	root := useTempDir(t)
	if err := config.SaveClaspConfig(root, &config.ClaspConfig{ScriptID: "script-id"}); err != nil {
		t.Fatalf("SaveClaspConfig failed: %v", err)
	}
	fake := &fakeScriptClient{
		runFunctionResp: &script.Operation{
			Done:     true,
			Response: []byte(`{"@type":"type.googleapis.com/google.apps.script.v1.ExecutionResponse","result":"RESULT TEXT"}`),
		},
	}
	orig := newScriptClientWithCacheAuthFn
	t.Cleanup(func() { newScriptClientWithCacheAuthFn = orig })
	newScriptClientWithCacheAuthFn = func(ctx context.Context, cachePath, authPath string) (scriptClient, error) {
		return fake, nil
	}
	var buf bytes.Buffer
	origStdout := iostreams.Stdout
	iostreams.Stdout = &buf
	t.Cleanup(func() { iostreams.Stdout = origStdout })

	cmd := RunFunctionCmd{FunctionName: "hello", ResultOnly: true}
	if err := cmd.Run(nil); err != nil {
		t.Fatalf("RunFunctionCmd.Run failed: %v", err)
	}
	if got := buf.String(); got != "RESULT TEXT\n" {
		t.Fatalf("expected only the result, got %q", got)
	}
}
