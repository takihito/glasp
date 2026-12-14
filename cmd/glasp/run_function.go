package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/takihito/glasp/internal/iostreams"
)

// RunFunctionCmd represents the 'run-function' subcommand.
type RunFunctionCmd struct {
	FunctionName string `arg:"" help:"Function name to run."`
	NonDev       bool   `name:"nondev" help:"Run in non-dev mode (devMode=false)."`
	Params       string `name:"params" short:"p" help:"A JSON string array of parameters."`
	Auth         string `help:"Path to .clasprc.json used for authentication."`
	ResultOnly   bool   `name:"result-only" help:"Print only the function's return value (strings unquoted, other values as JSON) instead of the full execution response."`
}

// Run executes the run-function command.
func (c *RunFunctionCmd) Run(rc *runContext) error {
	authPath, err := optionalAuthPath(c.Auth)
	if err != nil {
		return err
	}
	functionName := strings.TrimSpace(c.FunctionName)
	if functionName == "" {
		return fmt.Errorf("function name is required")
	}
	pc, err := loadProjectContext()
	if err != nil {
		return err
	}
	params, err := parseRunParams(c.Params)
	if err != nil {
		return err
	}
	client, err := newProjectScriptClient(rc.Context(), pc.Root, authPath, rc.HTTPTimeout(), rc.HTTPRetries())
	if err != nil {
		return err
	}
	op, err := client.RunFunction(rc.Context(), pc.ScriptID, functionName, params, !c.NonDev)
	if err != nil {
		return err
	}
	if op == nil {
		return fmt.Errorf("empty execution response")
	}
	if !op.Done {
		return fmt.Errorf("script execution is still in progress")
	}
	if op.Error != nil {
		message := strings.TrimSpace(op.Error.Message)
		if message != "" || op.Error.Code != 0 {
			return fmt.Errorf("script execution failed: code=%d message=%s", op.Error.Code, message)
		}
		return fmt.Errorf("script execution failed")
	}
	return writeRunResult(iostreams.Stdout, op.Response, c.ResultOnly)
}

// writeRunResult prints the execution response. By default the full
// ExecutionResponse JSON is written. With resultOnly, only the function's
// return value is written: strings without quotes, other values as JSON,
// and nothing at all when the function returned no value.
func writeRunResult(w io.Writer, resp []byte, resultOnly bool) error {
	if !resultOnly {
		if len(resp) == 0 {
			_, err := fmt.Fprintln(w, "{}")
			return err
		}
		_, err := fmt.Fprintf(w, "%s\n", string(resp))
		return err
	}
	if len(strings.TrimSpace(string(resp))) == 0 {
		return nil
	}
	var execResp struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(resp, &execResp); err != nil {
		return fmt.Errorf("decode execution response: %w", err)
	}
	raw := strings.TrimSpace(string(execResp.Result))
	if raw == "" || raw == "null" {
		return nil
	}
	if strings.HasPrefix(raw, `"`) {
		var str string
		if err := json.Unmarshal([]byte(raw), &str); err != nil {
			return fmt.Errorf("decode execution result: %w", err)
		}
		_, err := fmt.Fprintln(w, str)
		return err
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(raw)); err != nil {
		return fmt.Errorf("compact execution result: %w", err)
	}
	_, err := fmt.Fprintln(w, compact.String())
	return err
}

func parseRunParams(raw string) ([]any, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return nil, fmt.Errorf("params must be a JSON array: %w", err)
	}
	params, ok := decoded.([]any)
	if !ok {
		return nil, fmt.Errorf("params must be a JSON array")
	}
	return params, nil
}
