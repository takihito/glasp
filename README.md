# glasp

[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/takihito/glasp/badge)](https://scorecard.dev/viewer/?uri=github.com/takihito/glasp)

A CLI tool for developing, managing, and deploying GAS (Google Apps Script) code locally.

A single-binary alternative that replaces Node.js-based [clasp](https://github.com/google/clasp), with full clasp compatibility.

**Documentation:** [https://takihito.github.io/glasp/](https://takihito.github.io/glasp/)

## Features

- Full clasp compatibility (`.clasp.json`, `.claspignore`, `.clasprc.json`)
- TypeScript auto-transpilation on push (with or without `fileExtension` setting)
- OAuth2 authentication with local callback server
- Command execution history with replay support
- Archive support for push/pull operations

## Installation

### Quick Install (recommended)

**Linux / macOS:**

```bash
curl -fsSL https://takihito.github.io/glasp/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://takihito.github.io/glasp/install.ps1 | iex
```

Installs to `~/.local/bin` by default (Linux/macOS). No `sudo` required. If `~/.local/bin` is not in your PATH, add it to your shell profile (`~/.bashrc`, `~/.zshrc`):

```bash
export PATH="$HOME/.local/bin:$PATH"
```

> **Windows:** The PowerShell installer adds `%LOCALAPPDATA%\glasp\bin` to PATH automatically.

To change the install directory:

```bash
# Set the `GLASP_INSTALL_DIR` environment variable before running the install script. Example: to install to `/usr/local/bin`:
curl -fsSL https://takihito.github.io/glasp/install.sh | GLASP_INSTALL_DIR=/usr/local/bin sh
```

The installer verifies the release signature when `cosign` is installed. See [Verifying downloads](https://takihito.github.io/glasp/installation#verifying-downloads).

### Homebrew (macOS / Linux)

```bash
brew tap takihito/tap
brew trust --formula takihito/tap/glasp
brew install glasp
```

> `brew trust` is required because [takihito/tap](https://github.com/takihito/homebrew-tap) is a non-official tap. 

### go install

```bash
go install github.com/takihito/glasp/cmd/glasp@latest
```

> This method does not embed OAuth credentials. Set `GLASP_CLIENT_ID` and `GLASP_CLIENT_SECRET` environment variables.

### Build from source

```bash
git clone https://github.com/takihito/glasp.git
cd glasp
make build    # Build binary to bin/glasp
make install  # Build and install globally
```

### OAuth credentials

| Install method | Credentials |
|---------------|-------------|
| Quick Install / Homebrew (pre-built binaries) | Embedded, override with env vars |
| `go install` / source build | Env vars required |

```bash
export GLASP_CLIENT_ID="your-client-id"
export GLASP_CLIENT_SECRET="your-client-secret"
```

Environment variables take precedence over embedded credentials. See [Google Cloud Console](https://console.cloud.google.com/apis/credentials) to create OAuth 2.0 credentials for a Desktop application.

## Quick Start

```bash
# Install (Linux / macOS)
curl -fsSL https://takihito.github.io/glasp/install.sh | sh

# Create a project directory
mkdir project-gas
cd project-gas

# Create .clasp.json (set the script ID and rootDir)
glasp config init --script-id=SCRIPT_ID --rootDir=src

# Log in by reusing clasp credentials (or run `glasp login` for the browser flow)
glasp login --auth ~/.clasprc.json

# Pull remote files into src/
glasp pull
```

## Commands

| Command | Alias | Description |
|---------|-------|-------------|
| `login` | | Log in to Google account |
| `logout` | | Log out from Google account |
| `create-script` | `create` | Create a new Apps Script project |
| `clone` | | Clone an existing Apps Script project |
| `pull` | | Download project files from Apps Script |
| `push` | | Upload project files to Apps Script |
| `open-script` | `open` | Open the Apps Script project in browser |
| `create-deployment` | | Create a deployment |
| `update-deployment` | `deploy` | Update an existing deployment |
| `list-deployments` | | List deployments for a script project |
| `run-function` | | Run an Apps Script function remotely |
| `convert` | | Convert project files (TS <-> GAS) |
| `history` | | Show command execution history |
| `config init` | | Create `.clasp.json` and `.glasp/config.json` (fails if `.clasp.json` exists) |
| `version` | | Show glasp version |

## Configuration

### .clasp.json

Standard clasp configuration file. glasp reads the same format:

```json
{
  "scriptId": "your-script-id",
  "rootDir": "src",
  "fileExtension": "ts"
}
```

### .claspignore

Standard clasp ignore file using gitignore syntax. glasp applies the following default excludes even without `.claspignore`:

- `.glasp/` — glasp internal directory (always excluded, even with `--force`)
- `node_modules/` — npm dependencies

### .glasp/

glasp-specific directory (created automatically, excluded from push):

| File | Description |
|------|-------------|
| `access.json` | OAuth token cache (0600 perms) |
| `client_secret.json` | OAuth client saved by `glasp login --creds` (0600 perms; kept on `logout`) |
| `config.json` | glasp-specific settings (archive config) |
| `history.jsonl` | Command execution history (JSON Lines) |
| `archive/` | Push/pull archives |
| `.gitignore` | Keeps everything except `config.json` out of Git (created automatically) |

The `.glasp/` directory is created with `0700` permissions. When first created, glasp automatically adds `.glasp/` to `.claspignore` so that clasp will not push glasp's internal files.

glasp also creates `.glasp/.gitignore` (if it does not exist) so that the OAuth token cache (`access.json`), the saved OAuth client (`client_secret.json`), history and archives are never committed to Git, while `config.json` can still be shared. Directories created by older versions get this file the next time a glasp command runs in the project. An existing `.glasp/.gitignore` is never overwritten. If `access.json` was already committed, treat the token as leaked: remove glasp's access in your Google Account (Security → Third-party apps & services) to revoke the refresh token, untrack the file with `git rm --cached .glasp/access.json`, and log in again. Note that `glasp logout` only deletes the local file and does not revoke the token, and that the file remains in Git history.

## Push

```bash
glasp push              # Push local files
glasp push --force      # Ignore .claspignore (but .glasp/ is always excluded)
glasp push --archive    # Archive pushed files
glasp push --dryrun     # Dry run without API calls
glasp push --auth path  # Use specific .clasprc.json for auth
```

### TypeScript Support

glasp automatically detects and transpiles `.ts` files on push, regardless of `fileExtension` setting in `.clasp.json`. This matches clasp v2.4.2 behavior.

- `.ts` files are transpiled to JavaScript via esbuild before push
- `.js` and `.gs` files are passed through unchanged
- `.d.ts` files are excluded (declaration files are not deployable)
- Mixed `.ts` + `.js` projects are supported (`.ts` is always collected even when `fileExtension` is `"js"`)
- To customize which extensions are collected, use `scriptExtensions` in `.clasp.json`

### History Replay

```bash
glasp push --history-id <id>          # Re-push from archived payload
glasp push --history-id <id> --dryrun # Dry run replay
```

## Pull

```bash
glasp pull              # Pull remote files
glasp pull --archive    # Archive pulled files
```

When `fileExtension` is set to `"ts"` in `.clasp.json`, pulled files are automatically converted from GAS JavaScript to TypeScript.

## History

```bash
glasp history                          # Show all history
glasp history --limit 10               # Last 10 entries
glasp history --status success         # Filter by status (all|success|error)
glasp history --command push           # Filter by command name
glasp history --order asc              # Oldest first (default: desc)
```

Output format is JSON array (`[]` when no entries).

## Convert

```bash
glasp convert --gas-to-ts              # Convert GAS JS to TypeScript
glasp convert --ts-to-gas              # Convert TypeScript to GAS JS
glasp convert --ts-to-gas src/main.ts  # Convert specific files
```

## Authentication

Auth tokens are stored at `.glasp/access.json` with `0600` permissions. Auth source priority:

1. `--auth` flag (path to `.clasprc.json`)
2. Project cache (`.glasp/access.json`)
3. Interactive login flow

The OAuth client used with the project cache is chosen in this order:

1. `glasp login --creds <file>` / `GLASP_CREDS` (login only)
2. The client saved by an earlier `glasp login --creds` (`.glasp/client_secret.json`)
3. `GLASP_CLIENT_ID` / `GLASP_CLIENT_SECRET`
4. The client embedded at build time

`.glasp/access.json` records the ID of the OAuth client that issued the token (never the secret). A token can only be refreshed by that client, so when a command would use another client, glasp stops with an error that names both clients (shortened) instead of starting a new browser login. `glasp login` logs in again in that case.

The interactive login always asks Google to show the consent screen (`prompt=consent`) so that a refresh token is issued every time, even for scopes you granted before (e.g. after `glasp logout`, which only deletes the local cache).

The interactive login waits up to 5 minutes for the browser to complete; after that glasp exits with an error and you can run `glasp login` again. Change the limit with `--login-timeout <seconds>` or `GLASP_LOGIN_TIMEOUT` (for example `glasp login --login-timeout 600`; `0` keeps the 5-minute default; the maximum is 1800 seconds (30 minutes), and larger values are capped with a warning).

### Non-interactive mode (`--non-interactive`)

When the project cache is missing or can no longer be refreshed, API commands (`push`, `pull`, `run-function`, ...) normally fall back to the interactive browser login. In cron jobs, git hooks, CI, or when glasp is driven by scripts or AI agents, nobody can complete that flow. Pass `--non-interactive` (or set `GLASP_NON_INTERACTIVE=1`) to make glasp fail immediately with exit code 1 instead of printing a login URL or opening a browser:

```bash
glasp --non-interactive run-function myFunction --result-only
# Error: interactive login required but non-interactive mode is enabled: no valid cached token at .glasp/access.json; ...

# Or via environment variable
GLASP_NON_INTERACTIVE=1 glasp push
```

A valid or refreshable cached token, `--auth`, and `GLASP_AUTH` keep working as usual; `--auth` and `GLASP_AUTH` never start the browser flow in any mode.

### PKCE (Proof Key for Code Exchange)

The interactive login flow optionally supports PKCE (RFC 7636) to harden the OAuth2 authorization code exchange against code interception attacks. PKCE is opt-in:

```bash
# Enable via CLI flag
glasp login --pkce

# Or enable via environment variable
GLASP_USE_PKCE=1 glasp login
```

glasp generates a cryptographic `code_verifier` per login, sends an `S256` `code_challenge` to Google, and provides the verifier at token exchange. The verifier itself is never logged or persisted. PKCE coexists with `client_secret`; existing credentials continue to work.

PKCE applies only to the interactive `glasp login` flow.

### Project scopes (`--use-project-scopes`)

By default, `glasp login` requests only the scopes glasp itself needs (`script.projects`, `script.deployments`, `drive.file`). `glasp run-function` executes your script through the Apps Script API, which requires the token to also carry every scope the script uses; otherwise it fails with `ACCESS_TOKEN_SCOPE_INSUFFICIENT`.

`--use-project-scopes` (equivalent to clasp's `login --use-project-scopes`) additionally requests the `oauthScopes` declared in `appsscript.json` under the project's `rootDir`:

```bash
glasp login --use-project-scopes
glasp login --use-project-scopes --pkce

# Or via environment variable
GLASP_USE_PROJECT_SCOPES=1 glasp login
```

`appsscript.json` is only available locally after `clone`/`pull`, which themselves need a login. On a fresh setup, log in twice:

```bash
glasp login                       # 1. default scopes (enough for clone/pull)
glasp clone <scriptId>            # 2. fetches appsscript.json
glasp login --use-project-scopes  # 3. adds the project's oauthScopes
glasp run-function myFunction     # 4.
```

- The cached token in `.glasp/access.json` is ignored and a fresh login is always performed, so re-run it after changing `oauthScopes`.
- It requires an existing project: without `.clasp.json` it fails without creating any files. It also fails if `appsscript.json` is missing or contains a non-`https://` scope; if `oauthScopes` is empty, glasp warns and logs in with the default scopes.
- It cannot be combined with `--auth`.
- The OAuth client must be allowed to request these scopes. With glasp's embedded client, Google may block sensitive scopes such as `calendar` or `spreadsheets` ("This app is blocked"), because the client is not verified for them. In that case, use your own OAuth client (below).

#### Running functions with your own OAuth client

`run-function` calls the Apps Script API through the GCP project that owns the OAuth client, and the script must be linked to that same GCP project. In practice, you need your own OAuth client:

1. Create a GCP project and enable the **Apps Script API** in it. Also turn on "Google Apps Script API" at https://script.google.com/home/usersettings.
2. Configure the OAuth consent screen:
   - Choose "External" (or "Internal" for Google Workspace) and keep it in "Testing", with your account added as a test user.
   - Add glasp's scopes (`script.projects`, `script.deployments`, `drive.file`) and your project's `oauthScopes`.
3. Create an OAuth client of type **Desktop app**.
4. In the Apps Script editor, go to **Project Settings → Google Cloud Platform (GCP) Project** and change it to your GCP project number.
5. Add `"executionApi": {"access": "MYSELF"}` to `appsscript.json`, push, and create a deployment of type **API Executable**.
6. Download the client's JSON, then log in with it and run (equivalent to clasp's `login --creds`):

```bash
glasp login --creds client_secret.json --use-project-scopes
glasp run-function myFunction
```

#### Using your own OAuth client (`--creds`)

`glasp login --creds <file>` (or `GLASP_CREDS=<file>`) logs in with the OAuth client in a client secret file downloaded from Google Cloud Console:

- The client must be of type **Desktop app** (the JSON has an `installed` key). "Web application" clients are rejected, because glasp receives the OAuth callback on a random localhost port.
- It always performs a fresh login, even when a token is cached.
- After a successful login, only the client ID and secret are saved to `.glasp/client_secret.json` (`0600`). Later commands (`push`, `pull`, `run-function`, `login --use-project-scopes`, ...) use this client automatically, so you do not need `--creds` or `GLASP_CLIENT_*` again. If the login fails, the previously saved client is kept.
- glasp only trusts a saved client file it wrote for you: on macOS and Linux the file must be a regular file owned by you with mode `0600`; on Windows glasp writes it with access rules of its own (not inherited from the folder) that allow only you, owned by you. Any other file stops commands with an error. A `client_secret.json` checked out from a repository is therefore refused in the usual setup (Git creates files as `0644` or `0664`, or with the folder's inherited access rules on Windows). With `umask 077`, however, Git creates checked-out files as `0600`, so such a file passes the check: check the client ID printed on stderr in a repository you do not trust. Copying or restoring the file can change its permissions or access rules; run `glasp login --creds` again in that case. Commands that use the saved client print its ID (shortened) on stderr.
- `glasp logout` deletes the token but keeps `.glasp/client_secret.json`, so the next `glasp login` uses the same client. Delete the file to stop using it.
- Unlike clasp, which saves the client in `~/.clasprc.json`, glasp saves it per project. Run `glasp login --creds` in each project, and again after rotating the client secret.
- It cannot be combined with `--auth`. With `--non-interactive` it fails, because a fresh login needs the browser.

`GLASP_CLIENT_ID` / `GLASP_CLIENT_SECRET` still work, but then they must be set for every command.

Notes:

- The function's return value must be serializable (strings, numbers, booleans, arrays, plain objects). Returning an `HtmlOutput`, as `doGet` does, fails with `Unexpected execution result type: HTML_RESPONSE`.
- `run-function` runs the most recently pushed code by default (dev mode).
- By default `run-function` prints the full execution response as JSON (`{"@type":"...","result":...}`). Add `--result-only` to print only the return value, as `clasp run` does: strings are printed without quotes, other values as single-line JSON, and nothing is printed when the function returns no value. For example, `glasp run-function myFunction --result-only`.
- Refresh tokens issued to apps in "Testing" status may expire after 7 days. Run `glasp login --use-project-scopes` again when that happens.

### Using `--auth` with `.clasprc.json`

If you already use clasp, you likely have a `~/.clasprc.json` file containing your OAuth credentials. The `--auth` option lets you reuse this file directly with glasp — **no need to go through the interactive login flow**.

```bash
# Import clasp credentials into glasp (saves to .glasp/access.json)
glasp login --auth ~/.clasprc.json

# Or use --auth directly on each command without login
glasp push --auth ~/.clasprc.json
glasp pull --auth ~/.clasprc.json
glasp clone SCRIPT_ID --auth ~/.clasprc.json

# You can also pass a directory — glasp will look for .clasprc.json inside it
glasp push --auth ~/
```

`glasp login --auth` imports the credentials from `.clasprc.json` into glasp's project cache (`.glasp/access.json`), so subsequent commands work without specifying `--auth` each time. If you prefer not to import, you can pass `--auth` directly on individual commands instead.

This is especially useful when:

- **Migrating from clasp to glasp** — start using glasp immediately without re-authenticating
- **CI/CD pipelines** — share a single `.clasprc.json` across clasp and glasp workflows
- **Multiple Google accounts** — keep separate `.clasprc.json` files per account and switch with `--auth`

The `--auth` option is available on all commands that require authentication: `login`, `push`, `pull`, `clone`, `create-script`, `create-deployment`, `update-deployment`, `list-deployments`, and `run-function`.

#### Supported `.clasprc.json` formats

glasp reads the same `.clasprc.json` format that clasp produces. The following credential layouts are supported:

```json
{
  "oauth2ClientSettings": {
    "clientId": "...",
    "clientSecret": "..."
  },
  "token": {
    "access_token": "...",
    "refresh_token": "...",
    "token_type": "Bearer",
    "expiry_date": 1234567890000
  }
}
```

Also supported: `installed` and `web` credential formats from Google Cloud Console downloads.

#### Token refresh

When `--auth` is used with a file containing a `refresh_token` and OAuth client credentials, glasp automatically refreshes the access token and persists the updated token back to the file. This keeps your credentials valid across sessions without manual intervention.

## GitHub Actions

glasp provides a composite action to install and authenticate inside a GitHub Actions workflow.

### Setup

- Obtain credentials locally:
  - Run `clasp login` and copy the contents of `~/.clasprc.json`, or
  - Run `glasp login` and copy the contents of `.glasp/access.json`
  ```bash
  GLASP_AUTH=$(cat .glasp/access.json)   # glasp login
  GLASP_AUTH=$(cat ~/.clasprc.json)      # clasp login
  ```
- Add it as a repository secret named `GLASP_AUTH` (**Settings → Secrets and variables → Actions**)

### Usage

```yaml
steps:
  - uses: actions/checkout@v4
  - uses: takihito/glasp@v0.5.0
    with:
      version: 'v0.5.0'
      auth: '${{ secrets.GLASP_AUTH }}'  # pass the registered secret
  - run: glasp push
```

When `auth` is provided, glasp automatically picks it up via the `GLASP_AUTH` environment variable — no `--auth` flag needed on each command.

Auth source priority: `--auth` flag → `GLASP_AUTH` env var → project cache

If `.clasp.json` is in a subdirectory, use the `working-directory` input (sets `GLASP_DIR`):

```yaml
- uses: takihito/glasp@v0.5.0
  with:
    version: 'v0.5.0'
    auth: '${{ secrets.GLASP_AUTH }}'
    working-directory: 'apps-script/dir' # directory containing .clasp.json (optional)
    client-id: ${{ secrets.GLASP_CLIENT_ID }}         # Optional: specify OAuth2 client ID
    client-secret: ${{ secrets.GLASP_CLIENT_SECRET }} # Optional: specify OAuth2 client secret
```

See the [GitHub Actions documentation](https://takihito.github.io/glasp/github-actions) for full examples including deployments and TypeScript projects.

### Hardening egress with step-security/harden-runner

When running glasp inside a workflow, pair it with [`step-security/harden-runner`](https://github.com/step-security/harden-runner) in `block` mode to restrict outbound traffic to only the endpoints glasp actually needs:

```yaml
steps:
  - name: Harden the runner
    uses: step-security/harden-runner@v2
    with:
      egress-policy: block
      allowed-endpoints: >
        api.github.com:443
        github.com:443
        objects.githubusercontent.com:443
        release-assets.githubusercontent.com:443
        tuf-repo-cdn.sigstore.dev:443
        script.googleapis.com:443
        www.googleapis.com:443
        oauth2.googleapis.com:443

  - uses: actions/checkout@v4
  - uses: takihito/glasp@v0.5.0
    with:
      auth: ${{ secrets.GLASP_AUTH }}
  - run: glasp push
```

Endpoint reference:

| Endpoint | Why glasp needs it |
| --- | --- |
| `api.github.com:443` | The action installer queries the latest release metadata. |
| `github.com:443`, `objects.githubusercontent.com:443`, `release-assets.githubusercontent.com:443` | Downloading the released `glasp` binary and cosign. |
| `tuf-repo-cdn.sigstore.dev:443` | cosign fetches the Sigstore trust root to verify the release signature. |
| `script.googleapis.com:443` | Apps Script API (`push`, `pull`, deployments, `run-function`). |
| `www.googleapis.com:443` | Drive scope used during project creation/clone. |
| `oauth2.googleapis.com:443` | Refreshing the OAuth access token. |

## Environment Variables

| Variable | Equivalent flag | Description |
| --- | --- | --- |
| `GLASP_DIR` | `-C`, `--dir` | Change to this directory before executing any command. |
| `GLASP_USE_PKCE` | `--pkce` (on `login`) | Enable PKCE for the interactive OAuth login flow. Accepts `1`, `true`, etc. (parsed by kong). |
| `GLASP_USE_PROJECT_SCOPES` | `--use-project-scopes` (on `login`) | Also request the `oauthScopes` from `appsscript.json` during login. |
| `GLASP_CREDS` | `--creds` (on `login`) | Path to an OAuth client secret file (Desktop app). Logs in with that client and saves it to `.glasp/client_secret.json`. |
| `GLASP_AUTH` | `--auth` | Raw `.clasprc.json` content. Used by CI workflows where mounting a file is inconvenient. |
| `GLASP_LOGIN_TIMEOUT` | `--login-timeout` | Seconds to wait for the browser login to complete before failing. `0` = default (300s); maximum 1800s (30m), larger values are capped. |
| `GLASP_NON_INTERACTIVE` | `--non-interactive` | Never start the browser login flow; fail with exit code 1 when login is required. |
| `GLASP_CLIENT_ID` | — | OAuth client ID. Overrides the value baked in at build time via `-ldflags`. |
| `GLASP_CLIENT_SECRET` | — | OAuth client secret. Overrides the value baked in at build time via `-ldflags`. |

## Development

```bash
make build              # Build binary to bin/glasp
make install            # Build and install globally
make test               # Run all tests
make clean              # Remove binary and clear test cache

go test ./internal/auth/...          # Test specific package
go test ./cmd/glasp -run TestName    # Run single test
go test -v ./...                     # Full verbose test suite
```
