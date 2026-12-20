# glasp

[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/takihito/glasp/badge)](https://scorecard.dev/viewer/?uri=github.com/takihito/glasp)

GAS（Google Apps Script）コードをローカルで開発・管理・デプロイできる CLIツールです。

Node.js ベースの [clasp](https://github.com/google/clasp) を置き換えるシングルバイナリの代替ツールで、clasp との完全な互換性を備えています。

**ドキュメント:** [https://takihito.github.io/glasp/ja/](https://takihito.github.io/glasp/ja/)

## 特徴

- clasp 完全互換（`.clasp.json`、`.claspignore`、`.clasprc.json`）
- push 時の TypeScript 自動トランスパイル（`fileExtension` 設定の有無を問わず動作）
- ローカルコールバックサーバーを使った OAuth2 認証
- コマンド実行履歴とリプレイ機能
- push/pull 操作のアーカイブ機能

## インストール

### クイックインストール（推奨）

**Linux / macOS:**

```bash
curl -fsSL https://takihito.github.io/glasp/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://takihito.github.io/glasp/install.ps1 | iex
```

デフォルトで `~/.local/bin` にインストールされます（Linux/macOS）。`sudo` は不要です。`~/.local/bin` が PATH に含まれていない場合は、シェルの設定ファイル（`~/.bashrc`, `~/.zshrc`）に追記してください:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

> **Windows:** PowerShell インストーラーが `%LOCALAPPDATA%\glasp\bin` を PATH に自動追加します。

インストール先を変更する場合:

```bash
# `GLASP_INSTALL_DIR` 環境変数を設定してからインストールスクリプトを実行してください。例: `/usr/local/bin` にインストールする場合:
curl -fsSL https://takihito.github.io/glasp/install.sh | GLASP_INSTALL_DIR=/usr/local/bin sh
```

`cosign` がインストールされていれば、インストーラーがリリースの署名を検証します。詳しくは [ダウンロードの検証](https://takihito.github.io/glasp/ja/installation) を参照してください。

### Homebrew（macOS / Linux）

```bash
brew tap takihito/tap
brew trust --formula takihito/tap/glasp
brew install glasp
```

> [takihito/tap](https://github.com/takihito/homebrew-tap) は非公式 tap のため `brew trust` が必要です。

### go install

```bash
go install github.com/takihito/glasp/cmd/glasp@latest
```

> この方法では OAuth 認証情報が含まれません。`GLASP_CLIENT_ID` と `GLASP_CLIENT_SECRET` 環境変数を設定してください。

### ソースからビルド

```bash
git clone https://github.com/takihito/glasp.git
cd glasp
make build    # bin/glasp にバイナリをビルド
make install  # ビルドしてグローバルにインストール
```

### OAuth 認証情報

| インストール方法 | 認証情報 |
|-----------------|---------|
| クイックインストール / Homebrew（ビルド済みバイナリ） | 埋め込み済み、環境変数で上書き可能 |
| `go install` / ソースビルド | 環境変数で指定が必要 |

```bash
export GLASP_CLIENT_ID="your-client-id"
export GLASP_CLIENT_SECRET="your-client-secret"
```

環境変数は埋め込み認証情報より優先されます。[Google Cloud Console](https://console.cloud.google.com/apis/credentials) からデスクトップアプリケーション用の OAuth 2.0 認証情報を作成してください。

## クイックスタート

```bash
# インストール（Linux / macOS）
curl -fsSL https://takihito.github.io/glasp/install.sh | sh

# プロジェクトディレクトリを作成
mkdir project-gas
cd project-gas

# .clasp.json を作成（スクリプト ID と rootDir を指定）
glasp config init --script-id=SCRIPT_ID --rootDir=src

# clasp の認証情報でログイン（ブラウザでログインする場合は `glasp login`）
glasp login --auth ~/.clasprc.json

# リモートファイルを src/ に取得
glasp pull
```

## コマンド一覧

| コマンド | エイリアス | 説明 |
|---------|-----------|------|
| `login` | | Google アカウントにログイン |
| `logout` | | Google アカウントからログアウト |
| `create-script` | `create` | 新しい Apps Script プロジェクトを作成 |
| `clone` | | 既存の Apps Script プロジェクトをクローン |
| `pull` | | Apps Script からプロジェクトファイルをダウンロード |
| `push` | | Apps Script にプロジェクトファイルをアップロード |
| `open-script` | `open` | Apps Script プロジェクトをブラウザで開く |
| `create-deployment` | | デプロイメントを作成 |
| `update-deployment` | `deploy` | 既存のデプロイメントを更新 |
| `list-deployments` | | スクリプトプロジェクトのデプロイメント一覧を表示 |
| `run-function` | | Apps Script の関数をリモート実行 |
| `convert` | | プロジェクトファイルを変換（TS <-> GAS） |
| `history` | | コマンド実行履歴を表示 |
| `config init` | | `.clasp.json` と `.glasp/config.json` を作成（`.clasp.json` が既にあればエラー） |
| `version` | | glasp のバージョンを表示 |

## 設定

### .clasp.json

clasp 標準の設定ファイル。glasp は同じフォーマットを読み取ります：

```json
{
  "scriptId": "your-script-id",
  "rootDir": "src",
  "fileExtension": "ts"
}
```

### .claspignore

gitignore 構文を使った clasp 標準の除外ファイル。glasp は `.claspignore` がなくても以下をデフォルトで除外します：

- `.glasp/` — glasp 内部ディレクトリ（`--force` 使用時も常に除外）
- `node_modules/` — npm 依存パッケージ

### .glasp/

glasp 固有のディレクトリ（自動作成、push 対象から除外）：

| ファイル | 説明 |
|---------|------|
| `access.json` | OAuth トークンキャッシュ（パーミッション 0600） |
| `client_secret.json` | `glasp login --creds` で保存した OAuth クライアント（パーミッション 0600。`logout` では消えません） |
| `config.json` | glasp 固有の設定（アーカイブ設定等） |
| `history.jsonl` | コマンド実行履歴（JSON Lines 形式） |
| `archive/` | push/pull のアーカイブ |
| `.gitignore` | `config.json` 以外を Git の管理対象から外す（自動作成） |

`.glasp/` ディレクトリはパーミッション `0700` で作成されます。初回作成時に glasp が自動的に `.claspignore` に `.glasp/` を追加するため、clasp が glasp の内部ファイルを push することを防ぎます。

また glasp は `.glasp/.gitignore` を（存在しない場合に）作成し、OAuth トークンキャッシュ（`access.json`）、保存した OAuth クライアント（`client_secret.json`）、履歴、アーカイブが Git にコミットされないようにします。`config.json` は共有できるよう対象外にしています。旧バージョンで作成された `.glasp/` にも、そのプロジェクトで次に glasp コマンドを実行した時点で作成されます。既存の `.glasp/.gitignore` は上書きしません。すでに `access.json` をコミットしてしまった場合は、トークンが漏洩したものとして扱ってください。Google アカウントの「セキュリティ」→「サードパーティ製のアプリとサービス」から glasp のアクセス権を削除してリフレッシュトークンを無効にし、`git rm --cached .glasp/access.json` で管理対象から外してから再ログインします。`glasp logout` はローカルのファイルを削除するだけでトークンは無効にならないこと、ファイルは Git の履歴に残ることに注意してください。

## Push

```bash
glasp push              # ローカルファイルを push
glasp push --force      # .claspignore を無視（ただし .glasp/ は常に除外）
glasp push --archive    # push したファイルをアーカイブ
glasp push --dryrun     # API 呼び出しなしのドライラン
glasp push --auth path  # 指定した .clasprc.json で認証
```

### TypeScript サポート

glasp は `.clasp.json` の `fileExtension` 設定の有無に関わらず、push 時に `.ts` ファイルを自動検出してトランスパイルします。これは clasp v2.4.2 と同じ挙動です。

- `.ts` ファイルは esbuild で JavaScript に変換してから push
- `.js` と `.gs` ファイルはそのまま push
- `.d.ts` ファイルは除外（型定義ファイルはデプロイ不要）
- `.ts` + `.js` 混在プロジェクトに対応（`fileExtension` が `"js"` でも `.ts` は常に収集される）
- 収集する拡張子をカスタマイズするには `.clasp.json` の `scriptExtensions` を使用

### 履歴からのリプレイ

```bash
glasp push --history-id <id>          # アーカイブされたペイロードから再 push
glasp push --history-id <id> --dryrun # リプレイのドライラン
```

## Pull

```bash
glasp pull              # リモートファイルを pull
glasp pull --archive    # pull したファイルをアーカイブ
```

`.clasp.json` で `fileExtension` を `"ts"` に設定している場合、pull したファイルは GAS JavaScript から TypeScript に自動変換されます。

## 履歴

```bash
glasp history                          # 全履歴を表示
glasp history --limit 10               # 直近 10 件
glasp history --status success         # ステータスで絞り込み（all|success|error）
glasp history --command push           # コマンド名で絞り込み
glasp history --order asc              # 古い順（デフォルト: desc）
```

出力形式は JSON 配列（エントリがない場合は `[]`）。

## Convert

```bash
glasp convert --gas-to-ts              # GAS JavaScript を TypeScript に変換
glasp convert --ts-to-gas              # TypeScript を GAS JavaScript に変換
glasp convert --ts-to-gas src/main.ts  # 特定のファイルを変換
```

## 認証

認証トークンは `.glasp/access.json` にパーミッション `0600` で保存されます。認証ソースの優先順位：

1. `--auth` フラグ（`.clasprc.json` のパスを指定）
2. プロジェクトキャッシュ（`.glasp/access.json`）
3. 対話型ログインフロー

プロジェクトキャッシュで使う OAuth クライアントは、次の順に決まります：

1. `glasp login --creds <ファイル>` / `GLASP_CREDS`（`login` 時のみ）
2. 以前の `glasp login --creds` で保存したクライアント（`.glasp/client_secret.json`）
3. `GLASP_CLIENT_ID` / `GLASP_CLIENT_SECRET`
4. ビルド時に埋め込まれたクライアント

`.glasp/access.json` には、トークンを発行した OAuth クライアントの ID を記録します（シークレットは記録しません）。トークンはそのクライアントでしか更新できません。そのため、コマンドが別のクライアントを使おうとしたときは、新しくブラウザでのログインを始めず、両方のクライアント（短縮表示）を示すエラーで止まります。`glasp login` の場合は、そのままログインし直します。

対話型ログインでは、毎回 Google の同意画面を表示させます（`prompt=consent`）。以前に許可したスコープでも（例: ローカルのキャッシュを削除するだけの `glasp logout` の後でも）、毎回リフレッシュトークンが発行されるようにするためです。

対話型ログインは、ブラウザでの操作が終わるのを最大 5 分待ちます。それを過ぎるとエラーで終了するので、`glasp login` をやり直してください。上限は `--login-timeout <秒>` または `GLASP_LOGIN_TIMEOUT` で変えられます（例: `glasp login --login-timeout 600`。`0` を指定すると既定の 5 分になります。上限は 1800 秒（30 分）で、それより大きい値は警告を出して 30 分に切り詰めます）。

### 非対話モード（`--non-interactive`）

プロジェクトキャッシュがない場合や、トークンを更新できなくなった場合、API を使うコマンド（`push`、`pull`、`run-function` など）は通常、ブラウザでの対話型ログインに切り替わります。cron、git フック、CI、スクリプトや AI エージェントから glasp を使う場合は、このログインを完了できる人がいません。`--non-interactive`（または `GLASP_NON_INTERACTIVE=1`）を指定すると、ログイン URL の表示やブラウザの起動をせず、すぐに終了コード 1 で終了します。

```bash
glasp --non-interactive run-function myFunction --result-only
# Error: interactive login required but non-interactive mode is enabled: no valid cached token at .glasp/access.json; ...

# 環境変数で指定することもできます
GLASP_NON_INTERACTIVE=1 glasp push
```

有効な（または更新できる）キャッシュ、`--auth`、`GLASP_AUTH` は、これまでどおり使えます。`--auth` と `GLASP_AUTH` は、どのモードでもブラウザでのログインに切り替わりません。

### PKCE（Proof Key for Code Exchange）

対話型ログインフローは PKCE（RFC 7636）を任意で有効化できます。OAuth2 認可コード横取り攻撃への対策となります。デフォルトは無効、オプトインで有効化します：

```bash
# CLI フラグで有効化
glasp login --pkce

# 環境変数で有効化
GLASP_USE_PKCE=1 glasp login
```

glasp はログイン毎に `code_verifier` を生成し、Google に `S256` `code_challenge` を送信、トークン交換時に verifier を提示します。verifier 自体はログや保存先に出力されません。`client_secret` との併用は可能で、既存の認証情報はそのまま動作します。

PKCE が適用されるのは対話型 `glasp login` フローのみです。

### プロジェクトのスコープ（`--use-project-scopes`）

デフォルトの `glasp login` は glasp 自体に必要なスコープ（`script.projects`、`script.deployments`、`drive.file`）のみを要求します。`glasp run-function` は Apps Script API 経由でスクリプトを実行するため、スクリプトが使用するすべてのスコープをトークンが持っている必要があり、不足していると `ACCESS_TOKEN_SCOPE_INSUFFICIENT` で失敗します。

`--use-project-scopes`（clasp の `login --use-project-scopes` 相当）を指定すると、プロジェクトの `rootDir` 配下の `appsscript.json` に宣言された `oauthScopes` も追加で要求します：

```bash
glasp login --use-project-scopes
glasp login --use-project-scopes --pkce

# 環境変数で有効化
GLASP_USE_PROJECT_SCOPES=1 glasp login
```

`appsscript.json` は `clone` / `pull` で取得するまでローカルに存在せず、`clone` / `pull` にはログインが必要です。初回は 2 回ログインします：

```bash
glasp login                       # 1. 標準スコープ（clone / pull にはこれで十分）
glasp clone <scriptId>            # 2. appsscript.json を取得
glasp login --use-project-scopes  # 3. プロジェクトの oauthScopes を追加
glasp run-function myFunction     # 4.
```

- `.glasp/access.json` のキャッシュトークンは使用せず、常に新規ログインを行います。`oauthScopes` を変更したら再実行してください。
- 既存のプロジェクトが前提です。`.clasp.json` がない場合はファイルを作らずにエラーになります。また、`appsscript.json` が存在しない場合や `https://` 以外のスコープが含まれる場合はエラーになります。`oauthScopes` が空の場合は警告を出してデフォルトスコープでログインします。
- `--auth` とは併用できません。
- 使用する OAuth クライアントがそれらのスコープを要求できる必要があります。glasp の埋め込みクライアントは、機密性の高いスコープについて Google の審査を受けていません。そのため、`calendar` や `spreadsheets` などを要求すると「このアプリはブロックされます」と表示されることがあります。その場合は、以下の手順で自前の OAuth クライアントを使ってください。

#### 自前の OAuth クライアントで関数を実行する

`run-function` は、OAuth クライアントが属する GCP プロジェクトを経由して Apps Script API を呼び出します。スクリプトもその GCP プロジェクトに紐づいている必要があるため、実際には自前の OAuth クライアントが必要です：

1. GCP プロジェクトを作成し、**Apps Script API** を有効にします。あわせて https://script.google.com/home/usersettings で「Google Apps Script API」をオンにします。
2. OAuth 同意画面を設定します：
   - ユーザーの種類は「外部」（Google Workspace なら「内部」も可）を選び、公開ステータスは「テスト」のまま、自分のアカウントをテストユーザーに追加します。
   - スコープには、glasp のスコープ（`script.projects`、`script.deployments`、`drive.file`）とプロジェクトの `oauthScopes` を追加します。
3. 種類「**デスクトップ アプリ**」の OAuth クライアントを作成します。
4. Apps Script エディタの **プロジェクトの設定 → Google Cloud Platform（GCP）プロジェクト** で、作成した GCP プロジェクトの番号に変更します。
5. `appsscript.json` に `"executionApi": {"access": "MYSELF"}` を追加して push し、種類「**API 実行可能ファイル**」でデプロイを作成します。
6. クライアントの JSON をダウンロードし、それを使ってログインしてから実行します（clasp の `login --creds` に相当します）：

```bash
glasp login --creds client_secret.json --use-project-scopes
glasp run-function myFunction
```

#### 自前の OAuth クライアントを使う（`--creds`）

`glasp login --creds <ファイル>`（または `GLASP_CREDS=<ファイル>`）は、Google Cloud Console からダウンロードしたクライアントシークレットのファイルにある OAuth クライアントでログインします：

- クライアントの種類は「**デスクトップ アプリ**」である必要があります（JSON に `installed` キーがあるもの）。glasp は OAuth のコールバックを localhost のランダムなポートで受け取るため、「ウェブ アプリケーション」のクライアントはエラーにします。
- キャッシュにトークンがあっても、必ずログインし直します。
- ログインに成功すると、クライアント ID とシークレットだけを `.glasp/client_secret.json`（`0600`）に保存します。以降のコマンド（`push`、`pull`、`run-function`、`login --use-project-scopes` など）は自動でこのクライアントを使うので、`--creds` や `GLASP_CLIENT_*` を毎回指定する必要はありません。ログインに失敗した場合は、それまでに保存したクライアントが残ります。
- glasp が使うのは、自分のために書き込んだクライアントのファイルだけです。macOS と Linux では、通常のファイルで、所有者が自分、パーミッションが `0600` でなければエラーで止まります。Windows では、glasp はフォルダーから引き継がない独自のアクセス権（自分だけを許可し、所有者も自分）でファイルを書き込み、それ以外のファイルはエラーで止まります。そのため、リポジトリからチェックアウトされた `client_secret.json` は、通常の設定では使われません（Git はファイルを `0644` か `0664` で、Windows ではフォルダーのアクセス権を引き継いで作成します）。ただし `umask 077` の環境では Git がファイルを `0600` で作成するので、このチェックを通ってしまいます。信頼できないリポジトリでは、stderr に表示されるクライアント ID を確認してください。ファイルをコピーしたりバックアップから戻したりするとパーミッションやアクセス権が変わることがあるので、その場合は `glasp login --creds` をやり直してください。保存したクライアントを使うコマンドは、その ID（短縮表示）を stderr に表示します。
- `glasp logout` はトークンを削除しますが、`.glasp/client_secret.json` は残します。次の `glasp login` は同じクライアントを使います。使うのをやめるときはファイルを削除してください。
- clasp はクライアントを `~/.clasprc.json` に保存しますが、glasp はプロジェクトごとに保存します。プロジェクトごとに `glasp login --creds` を実行してください。クライアントシークレットをローテーションしたときも同様です。
- `--auth` とは同時に使えません。`--non-interactive` と同時に指定すると、ブラウザでのログインが必要になるためエラーになります。

`GLASP_CLIENT_ID` / `GLASP_CLIENT_SECRET` も引き続き使えますが、その場合は毎回のコマンドで指定する必要があります。

補足：

- 関数の戻り値は、文字列、数値、真偽値、配列、単純なオブジェクトなど、シリアライズできる値である必要があります。`doGet` のように `HtmlOutput` を返すと、`Unexpected execution result type: HTML_RESPONSE` で失敗します。
- `run-function` は、デフォルト（dev モード）では最後に push したコードを実行します。
- `run-function` はデフォルトで実行レスポンス全体を JSON（`{"@type":"...","result":...}`）で出力します。`--result-only` を付けると、`clasp run` と同じように戻り値だけを出力します。文字列はクォートなしで、それ以外の値は 1 行の JSON で出力し、戻り値がない場合は何も出力しません。例：`glasp run-function myFunction --result-only`
- 公開ステータスが「テスト」のアプリに発行されたリフレッシュトークンは、7 日で失効することがあります。その場合は `glasp login --use-project-scopes` を再実行してください。

### `--auth` で `.clasprc.json` を利用する

すでに clasp を使っている場合、`~/.clasprc.json` に OAuth 認証情報が保存されています。`--auth` オプションを使えば、このファイルを glasp でそのまま再利用できます。**対話型ログインフローは不要です。**

```bash
# clasp の認証情報を glasp にインポート（.glasp/access.json に保存）
glasp login --auth ~/.clasprc.json

# または、login せずに各コマンドで直接 --auth を指定
glasp push --auth ~/.clasprc.json
glasp pull --auth ~/.clasprc.json
glasp clone SCRIPT_ID --auth ~/.clasprc.json

# ディレクトリを指定することも可能 — glasp がディレクトリ内の .clasprc.json を自動的に探します
glasp push --auth ~/
```

`glasp login --auth` は `.clasprc.json` の認証情報を glasp のプロジェクトキャッシュ（`.glasp/access.json`）にインポートします。以降のコマンドでは `--auth` の指定なしで動作します。インポートせずに使いたい場合は、各コマンドに `--auth` を直接指定してください。

以下のようなケースで特に便利です：

- **clasp から glasp への移行時** — 再認証なしですぐに glasp を使い始められます
- **CI/CD パイプライン** — clasp と glasp のワークフローで単一の `.clasprc.json` を共有できます
- **複数の Google アカウント** — アカウントごとに別々の `.clasprc.json` を用意し、`--auth` で切り替えられます

`--auth` オプションは認証が必要なすべてのコマンドで利用できます：`login`、`push`、`pull`、`clone`、`create-script`、`create-deployment`、`update-deployment`、`list-deployments`、`run-function`。

#### 対応する `.clasprc.json` のフォーマット

glasp は clasp が生成する `.clasprc.json` と同じフォーマットを読み取ります。以下の認証情報レイアウトに対応しています：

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

Google Cloud Console からダウンロードした `installed` および `web` 形式の認証情報にも対応しています。

#### トークンの自動更新

`--auth` で指定したファイルに `refresh_token` と OAuth クライアント認証情報が含まれている場合、glasp はアクセストークンを自動的に更新し、更新後のトークンをファイルに書き戻します。手動での更新操作なしに、セッションをまたいで認証情報を有効に保ちます。

## GitHub Actions

glasp は GitHub Actions ワークフロー内でのインストールと認証をまとめて行える Composite Action を提供しています。

### セットアップ

- ローカルで認証情報を取得します
  - `clasp login` を実行し、`~/.clasprc.json` の内容をコピーします
  - `glasp login` を実行し、`.glasp/access.json` の内容をコピーします
  ```bash
  GLASP_AUTH=$(cat .glasp/access.json)   # glasp login の場合
  GLASP_AUTH=$(cat ~/.clasprc.json)      # clasp login の場合
  ```
- repository secret `GLASP_AUTH` として登録します（**Settings → Secrets and variables → Actions**）

### 使い方

```yaml
steps:
  - uses: actions/checkout@v4
  - uses: takihito/glasp@v0.5.0
    with:
      version: 'v0.5.0'
      auth: '${{ secrets.GLASP_AUTH }}'  # 登録したシークレットを指定
  - run: glasp push
```

`auth` を設定すると、glasp が `GLASP_AUTH` 環境変数を通じて自動的に認証情報を読み取ります。各コマンドへの `--auth` フラグは不要です。

認証ソースの優先順位：`--auth` フラグ → `GLASP_AUTH` 環境変数 → プロジェクトキャッシュ

`.clasp.json` がサブディレクトリにある場合は `working-directory` input を使います（`GLASP_DIR` がセットされます）：

```yaml
- uses: takihito/glasp@v0.5.0
  with:
    version: 'v0.5.0'
    auth: '${{ secrets.GLASP_AUTH }}'
    working-directory: 'apps-script/dir' # .clasp.json があるディレクトリ（省略可）
    client-id: ${{ secrets.GLASP_CLIENT_ID }}         # OAuth2 クライアントIDを指定する場合（省略可）
    client-secret: ${{ secrets.GLASP_CLIENT_SECRET }} # OAuth2 クライアントシークレットを指定する場合（省略可）
```

デプロイメント作成や TypeScript プロジェクトを含む詳細な使用例は [GitHub Actions ドキュメント](https://takihito.github.io/glasp/ja/github-actions) を参照してください。

### step-security/harden-runner で egress を制限する

ワークフローで glasp を実行する際、[`step-security/harden-runner`](https://github.com/step-security/harden-runner) を `block` モードで併用すると、glasp が実際に通信する宛先のみに egress を制限できます：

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

エンドポイント一覧：

| Endpoint | 用途 |
| --- | --- |
| `api.github.com:443` | アクションインストーラが最新リリース情報を取得 |
| `github.com:443`, `objects.githubusercontent.com:443`, `release-assets.githubusercontent.com:443` | glasp バイナリと cosign のダウンロード |
| `tuf-repo-cdn.sigstore.dev:443` | cosign がリリース署名の検証に使う Sigstore の信頼ルートを取得 |
| `script.googleapis.com:443` | Apps Script API（`push`、`pull`、デプロイメント、`run-function`） |
| `www.googleapis.com:443` | プロジェクト作成・clone 時の Drive スコープ |
| `oauth2.googleapis.com:443` | OAuth アクセストークンのリフレッシュ |

## 環境変数

| 環境変数 | 対応フラグ | 説明 |
| --- | --- | --- |
| `GLASP_DIR` | `-C`, `--dir` | コマンド実行前に指定ディレクトリへ移動します。 |
| `GLASP_USE_PKCE` | `--pkce`（`login` 時） | 対話型 OAuth ログインで PKCE を有効化します。`1` / `true` 等を受理（kong が解析）。 |
| `GLASP_USE_PROJECT_SCOPES` | `--use-project-scopes`（`login` 時） | ログイン時に `appsscript.json` の `oauthScopes` も要求します。 |
| `GLASP_CREDS` | `--creds`（`login` 時） | OAuth クライアントシークレットのファイル（デスクトップ アプリ）のパス。そのクライアントでログインし、`.glasp/client_secret.json` に保存します。 |
| `GLASP_AUTH` | `--auth` | `.clasprc.json` の JSON 文字列をそのまま渡します。ファイルマウントが面倒な CI 環境向け。 |
| `GLASP_LOGIN_TIMEOUT` | `--login-timeout` | ブラウザでのログインが終わるまで待つ秒数。過ぎるとエラーで終了します。`0` は既定値（300 秒）。最大 1800 秒（30 分）で、超える値は 30 分に切り詰めます。 |
| `GLASP_NON_INTERACTIVE` | `--non-interactive` | ブラウザでのログインを開始せず、ログインが必要なときは終了コード 1 で終了します。 |
| `GLASP_CLIENT_ID` | — | OAuth クライアント ID。ビルド時に `-ldflags` で埋め込まれた値を上書きします。 |
| `GLASP_CLIENT_SECRET` | — | OAuth クライアントシークレット。ビルド時の埋め込み値を上書きします。 |

## 開発

```bash
make build              # bin/glasp にバイナリをビルド
make install            # ビルドしてグローバルにインストール
make test               # 全テストを実行
make clean              # バイナリ削除とテストキャッシュクリア

go test ./internal/auth/...          # 特定パッケージのテスト
go test ./cmd/glasp -run TestName    # 単一テストの実行
go test -v ./...                     # 全テストの詳細表示
```
