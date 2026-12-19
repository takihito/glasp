# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**glasp** is a Go CLI tool that replaces Node.js-based `clasp` for managing Google Apps Script projects. It's a single-binary, high-performance alternative with full clasp compatibility.

## Build & Test Commands

```bash
make build              # Build binary to bin/glasp (injects OAuth credentials from .env via ldflags)
make install            # Build and install globally
make test               # Run all tests (loads .env for credentials)
make clean              # Remove binary and clear test cache

# Run tests incrementally (recommended order):
go test ./internal/auth/...          # Target package first
go test ./internal/...               # Related packages
go test ./cmd/glasp -run TestName    # Single test
go test -v ./...                     # Full suite
```

## Architecture

### Entry Point & CLI

All CLI commands are defined in `cmd/glasp/main.go` as a single struct parsed by `github.com/alecthomas/kong`. Commands: login, logout, create, clone, pull, push, open, create-deployment, deploy (alias for update-deployment), list-deployments, run, convert, history, config, version.

### Internal Packages

- **auth** — OAuth2 flow with local HTTP callback server; tokens stored at `.glasp/access.json` (0600 perms). Auth source priority: `--auth` flag → project cache → login flow. Supports `.clasprc.json` for clasp compatibility. Interactive login optionally uses PKCE (S256) when `--pkce` or `GLASP_USE_PKCE` is set; `code_verifier` is never logged or persisted. The interactive flow always sends `prompt=consent` so Google issues a refresh token every time (otherwise it may be omitted for already-granted scopes). `--use-project-scopes` / `GLASP_USE_PROJECT_SCOPES` adds the `oauthScopes` from `appsscript.json` (under `rootDir`) to the requested scopes and bypasses the cached token (needed for `run-function`). The browser flow waits for the callback at most `auth.DefaultLoginTimeout` (5 minutes), overridable per invocation via `--login-timeout` / `GLASP_LOGIN_TIMEOUT` (seconds, passed via `auth.WithLoginTimeout(ctx)`, capped at `auth.MaxLoginTimeout` = 30 minutes); it then fails with `ErrLoginTimeout`. Non-interactive mode (`--non-interactive` / `GLASP_NON_INTERACTIVE`, passed via `auth.WithNonInteractive(ctx)`) makes every path that would start the browser flow fail fast with `ErrInteractiveLoginRequired`; the check lives in one place, `loginWithCachePath`. `login --creds <file>` / `GLASP_CREDS` logs in with a user-supplied OAuth client (Desktop app `installed` JSON only; `web` is rejected), always bypassing the cache, and after success saves only its ID/secret to `.glasp/client_secret.json` (0600, `client_store.go`); `logout` keeps that file. A saved client is only loaded if it is a regular file owned by the current user with mode 0600 on Unix; on Windows `SaveProjectClient` writes it with a protected, current-user-only DACL and owner (`restrictToCurrentUser`, applied to the temp file via `fsutil.WriteFileAtomicPrepared`) and `checkSavedClientTrusted` requires that shape (owner = current user, `SE_DACL_PROTECTED`, allow entries only for the user/SYSTEM/Administrators). So a `client_secret.json` planted in a cloned repo (0644/0664, or an inherited ACL on Windows) is refused; on Unix this is a heuristic, since with umask 077 Git checks files out as 0600 and they pass. The saved client's (masked) ID is printed to stderr when used. OAuth client priority for the project cache: `--creds` (login only) → `.glasp/client_secret.json` → `GLASP_CLIENT_ID`/`GLASP_CLIENT_SECRET` → ldflags (`ConfigForProject`). `access.json` records the issuing client's `clientId` (never the secret); a mismatch with the client about to be used fails with `ErrClientMismatch` (`login` re-logs in instead, except in non-interactive mode). Caches without `clientId` are not checked.
- **config** — Reads `.clasp.json` (clasp compat) and `.glasp/config.json` (glasp-specific archive settings). Parses `.claspignore` using go-gitignore. Default ignores: `.glasp/`, `node_modules/`. `EnsureGlaspDir` creates `.glasp/` (0700 perms) and auto-adds `.glasp/` to `.claspignore`.
- **scriptapi** — Thin wrapper around Google Apps Script API v1.
- **syncer** — Collects local files (respecting .claspignore), builds API content payloads, and applies remote content to local disk. Default file extensions include `.js`, `.gs`, `.ts`, `.html`. `.d.ts` files and the `.glasp/` directory are always excluded from collection.
- **transform** — TypeScript ↔ GAS conversion using esbuild Go API. Auto-applied on push when `.ts` files are detected (regardless of `fileExtension` setting). On pull, applied when `fileExtension` is "ts".
- **iostreams** — Shared writers for user-facing output: `iostreams.Stdout` (command results only) and `iostreams.Stderr` (progress, warnings, guidance). All packages print through them instead of keeping their own `stdout`/`stderr` variables.
- **history** — Command execution history in `.glasp/history.jsonl` (JSON Lines). File-locked writes, sensitive args masked. Supports replay via `push --history-id <id>`.

### Push/Pull Flow

**Push**: CollectLocalFiles → (optional TS→GAS transform) → BuildContent → UpdateContent API → (optional archive to `.glasp/archive/`)

**Pull**: GetContent API → (optional GAS→TS transform) → ApplyRemoteContent → (optional archive)

### Archive Structure

Archives live under `.glasp/archive/<scriptId>/<push|pull>/<timestamp>/` with `manifest.json`, `working/`, and (push only) `payload/` + `payloadIndex`.

## Logging

- Diagnostic logs use `log/slog` via the default logger (`slog.Warn(...)` etc.); the handler is configured once in `cmd/glasp/main.go` (`--log-level`/`GLASP_LOG_LEVEL`, `--log-format`/`GLASP_LOG_FORMAT`, output to stderr, default level info)
- User-facing command output (results, login guidance) uses `fmt.Fprintf` on the shared, injectable `iostreams.Stdout`/`iostreams.Stderr` writers (`internal/iostreams`; every package prints through them, so tests redirect them in one place) and is never filtered by log level — do not move it to slog
- stdout carries only the command's result (e.g. `Pushed project ...`, deployment IDs, `run-function` output) so it can be piped; progress, warnings and guidance (auth/browser login messages, token cache notices, skipped-file summaries, archive notices) go to stderr
- Levels: Debug = OAuth flow progress; Info = notifications (file created/converted); Warn = recoverable fallbacks; Error = failures surfaced through logs
- Never log tokens, authorization codes, or other secrets; log lengths or masked values instead
- Tests capture logs by swapping the default logger (`slog.SetDefault` with a `TextHandler` writing to a buffer; see `captureLog` in `cmd/glasp/timeout_test.go`)

## Key Conventions

- Language: Go (latest stable), standard project layout (`cmd/`, `internal/`)
- CLI framework: `github.com/alecthomas/kong` — declarative, type-safe struct tags
- Must maintain compatibility with clasp's `.clasp.json`, `.claspignore`, and file path conversion logic
- Errors must be wrapped with context (Go idiomatic check-and-return)
- OAuth credentials (`GLASP_CLIENT_ID`, `GLASP_CLIENT_SECRET`) injected at build time via `-ldflags` from `.env`
- Environment variables tied to CLI flags use kong's `env:` tag (`GLASP_DIR` → `--dir`, `GLASP_USE_PKCE` → `--pkce`, `GLASP_USE_PROJECT_SCOPES` → `--use-project-scopes`, `GLASP_NON_INTERACTIVE` → `--non-interactive`, `GLASP_LOGIN_TIMEOUT` → `--login-timeout`, `GLASP_CREDS` → `login --creds`); env vars without a 1:1 flag (`GLASP_AUTH`, `GLASP_CLIENT_ID`, `GLASP_CLIENT_SECRET`) are read via `os.Getenv` because they participate in fallback chains
- Detailed AI development guidelines in `AGENTS.md` and `docs/ai/static/`
