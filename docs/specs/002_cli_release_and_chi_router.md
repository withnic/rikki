# 002_cli_release_and_chi_router — CLI 運用機能・リリース自動化・`go-chi/chi` ルーター対応

> 参照正本: `docs/design/01_project_overview.md`, `02_data_modeling.md`, `03_architecture.md`, `04_architecture_rules.md`

## 1. 背景・目的

`rikki` を GitHub 上で公開（`github.com/withnic/rikki`）し、外部ユーザーが標準的な Go CLI として導入・継続利用できる状態にするため、以下の 4 領域を整備する。

1. **公開モジュールパスと配布基盤**: `go.mod` を `github.com/withnic/rikki` へ移行し、`go install github.com/withnic/rikki/cmd/rikki@latest` および GoReleaser による GitHub Releases バイナリ配布・GitHub Actions CI を整備する。
2. **CLI 基本コマンド拡充（`version` / `help` / `update`）**: 導入済みバージョンの確認、各サブコマンドの詳細ヘルプ、GitHub Releases からの安全な自己更新（SHA-256 検証付き）を提供する。
3. **`go-chi/chi` ルーター対応**: 生成プロジェクトのルーターとして `chi`（デフォルト）と標準 `net/http.ServeMux`（`std`）を選択できるようにし、`chi` のミドルウェア構成と `rikki list` / `rikki bind` / `rikki check` の一貫性を両立する。
4. **ドキュメント刷新**: `README.md` および `docs/HOWTO.md` を公開配布・新コマンド・`chi` ルーター前提の内容へ更新する。

### スコープ定義

* **In-Scope**:
  * `go.mod` のモジュールパス変更（`rikki` → `github.com/withnic/rikki`）および全内部 import・`archtest`・`cmd/archgen` の更新
  * `rikki version`（`-v` / `--version`）およびビルドメタデータ埋め込み（`ldflags` + `runtime/debug.ReadBuildInfo` フォールバック）
  * `rikki help [subcommand]`（`-h` / `--help`、`<subcommand> -h` / `--help`）
  * `rikki update [--check]`（GitHub Releases API からの最新安定版確認・アーカイブ取得・SHA-256 検証・バイナリ自己置換、外部依存ゼロ）
  * `rikki new` / `rikki init` の `--router chi|std`（新規作成時の既定: `chi`）、`rikki.json` の `"router"` フィールド（省略時は後方互換のため `std`）、`bind` / `check` / `arch_test.go` / `list` の `chi` 対応
  * `.goreleaser.yaml`（GoReleaser v2）、`.github/workflows/ci.yml`（Linux + Windows）、`.github/workflows/release.yml`（`v*` タグリリース、全 Action コミット SHA 固定）
  * `README.md` / `docs/HOWTO.md` の更新
* **Out-of-Scope**:
  * `rikki` CLI 本体への外部 Go モジュール追加（標準ライブラリのみで完結を維持）
  * `chi` 以外のサードパーティルーター（Gin / Echo / Fiber 等）への対応
  * Homebrew / Scoop / Winget などのパッケージマネージャ向け Tap/Manifest 自動公開
  * 既存プロジェクトを `std` ↔ `chi` 間で自動マイグレーションするコマンド

---

## 2. 詳細仕様

### 2.1 Go モジュールパス変更

* `go.mod` のモジュール宣言を `module github.com/withnic/rikki` へ変更する（Go バージョン宣言 `go 1.23` および外部依存ゼロを維持）。
* `cmd/`・`internal/` 配下の全 import パス（`"rikki/internal/..."` → `"github.com/withnic/rikki/internal/..."`）を更新する。
* `internal/archtest/arch_test.go` および `cmd/archgen/main.go` 内のモジュールプレフィックスを `"github.com/withnic/rikki/internal/"` へ更新する。

### 2.2 ビルド情報と `rikki version`

* 新規共通基盤 `internal/shared/buildinfo`（`cli` と `update` の 2 箇所から参照）を配置し、以下を定義する：
  * パッケージ変数（`-ldflags -X` 注入対象）: `Version = "dev"`, `Commit = "none"`, `Date = "unknown"`
  * `Current() Info`: `Version == "dev"` の場合は `runtime/debug.ReadBuildInfo()` を参照し、`Main.Version` が空でも `"(devel)"` でもない場合（`go install ...@vX.Y.Z` 経由）はそれを採用する。`vcs.revision` / `vcs.time` が取得できる場合は `Commit` / `Date` のフォールバックにも使用する。
* CLI インターフェース：
  * `rikki version`, `rikki --version`, `rikki -v`: 標準出力へ以下形式で 1 行出力し終了コード `0` を返す。
    ```text
    rikki <version> (commit: <commit>, built: <date>, go: <goVersion>, os/arch: <goos>/<goarch>)
    ```
  * 余剰引数・未対応フラグがある場合は `stderr` にエラーと Usage を出して終了コード `2`。
  * `rikki version --help` / `-h` は `version` のヘルプを標準出力へ出して終了コード `0`。

### 2.3 `rikki help`

* グローバルヘルプ（`rikki help`, `rikki --help`, `rikki -h`）:
  * 概要、使用法、全 10 サブコマンド（`new`, `init`, `add`, `bind`, `check`, `list`, `doctor`, `version`, `help`, `update`）の一覧と 1 行説明、グローバルフラグ（`-h/--help`, `-v/--version`）を標準出力へ出力し、終了コード `0` を返す。
* サブコマンドヘルプ（`rikki help <subcmd>`, `rikki <subcmd> --help`, `rikki <subcmd> -h`）:
  * 対象サブコマンドの構文・概要・フラグ一覧（既定値含む）・使用例を標準出力へ出力し、終了コード `0` を返す。
* 異常系：
  * 未知のコマンド（`rikki help unknown`）または余剰引数（`rikki help new extra`）は `stderr` へエラーと全体 Usage を出力し、終了コード `2` を返す。
  * 引数なしで `rikki` を実行した場合は従来通り全体 Usage を `stderr` へ出力し、終了コード `2` を返す。
* `update` は Phase 7 でヘルプのみのプレースホルダとして追加し、Phase 8 で本実装（§2.4）に置き換え済み。

### 2.4 `rikki update`

#### コマンド仕様
* 構文: `rikki update [--check]`
  * `--check`: 最新リリースの確認のみ行い、バイナリ置換は行わない。
  * 現在バージョンが最新以上の場合: 最新である旨を標準出力へ出力し、終了コード `0`。
  * `--check` 指定時に新しいバージョンがある場合: 現在バージョン・最新バージョン・更新実行案内を標準出力へ出力し、終了コード `0`。
  * `--check` 未指定で新しいバージョンがある場合: 対象 OS/Arch のアーカイブと `checksums.txt` を取得し、SHA-256 検証後に実行中バイナリを置換して完了メッセージを標準出力へ出力し、終了コード `0`。
  * ネットワークエラー・HTTP エラー・対象 OS/Arch アセット不在・SHA-256 不一致・ファイル書き込みエラー時は既存バイナリを壊さずに `stderr` へエラーを出力し、終了コード `1`。

#### アーキテクチャ配置（3 層厳守）
* Presentation: `internal/cli/cmd_update.go`（フラグ解析・出力整形・終了コード制御）
* Core: `internal/features/update/model.go`, `service.go`（OS / FS / HTTP 非依存）
  * SemVer パース＆比較（先頭 `v` あり/なし対応、数値 major/minor/patch 比較、プレリリースは安定版より古いと判定）
  * `dev` / `(devel)` など非 SemVer のローカル開発ビルドは、最新安定版が存在すれば更新対象として扱う
  * 対象アセット名解決: GoReleaser の命名規約 `rikki_<version_without_v>_<goos>_<goarch>.<ext>`（`windows` は `.zip`、その他は `.tar.gz`）および `checksums.txt`
  * `checksums.txt` パースと SHA-256（`crypto/sha256`）ダイジェスト照合
* Infra: `internal/features/update/repository.go`（業務判断なし）
  * GitHub Releases API（既定: `https://api.github.com/repos/withnic/rikki/releases/latest`）からタグ名とアセット URL 一覧を取得
  * ダウンロード・アーカイブ展開（`archive/tar` + `compress/gzip` / `archive/zip`）・実行バイナリ置換

#### セキュリティ制約・エッジケース
* **HTTPS とホスト許可リスト**:
  * リリース API およびアセットダウンロード（リダイレクト先を含む `http.Client.CheckRedirect`）は **HTTPS のみ** 許可し、許可ホストを GitHub 公式ドメイン（`api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`）に限定する（テスト時のみ差し替え可能な構成とし、本番既定では緩和しない）。
* **タイムアウトとサイズ上限**:
  * API 呼び出しは 15 秒、アセットダウンロードは 60 秒の `context.WithTimeout` を設定する（テストでは注入可能な設定・偽サーバーで実時間待ちなしに検証する）。
  * `io.LimitReader` により API 応答は 2 MiB、`checksums.txt` は 1 MiB、アーカイブおよび展開後バイナリは各 100 MiB を上限とし、超過時はエラー終了する。
* **整合性検証（必須）**:
  * `checksums.txt` に対象アセットのエントリが存在しない場合や、ダウンロード済みアーカイブの SHA-256 が一致しない場合は即座に中断し、展開・置換を行わない。
* **Zip Slip / パス境界防御**:
  * アーカイブ展開は期待バイナリ名（Unix: `rikki`, Windows: `rikki.exe`）と `path.Base` が一致し、`..` や先頭 `/` やシンボリックリンクを含まない通常ファイルのみをメモリまたは一時ファイルへ読み出す。該当バイナリが見つからない場合はエラーとする。
* **安全な自己置換（Linux / macOS / Windows）**:
  * `os.Executable()` を `filepath.EvalSymlinks` で解決した実体パスの同一ディレクトリに一時ファイルを作成し、実行権限（Unix は既存ファイル権限または `0o755`）を付与した上で置換する。
  * Unix 系: 一時ファイルを `os.Rename` でアトミック置換する。
  * Windows: 実行中バイナリは直接上書きできないため、既存バイナリを `<exe>.old` へリネーム退避してから新バイナリを `<exe>` へリネームする。新バイナリの配置に失敗した場合は `<exe>.old` を元のパスへ戻してロールバックする（`<exe>.old` の削除はベストエフォートで試行する）。

### 2.5 `go-chi/chi` ルーター対応

#### 設定と後方互換（`rikki.json` / CLI フラグ）
* `rikki new <project_name> [--db mode] [--router chi|std] [--module path]`
* `rikki init [--db mode] [--router chi|std] [--module path]`
  * `--router` の許可値: `chi`, `std`。
  * **新規作成時の既定値**: `chi`。
* `rikki.json`:
  * フィールド `"router": "chi"` または `"router": "std"` を追加する（`version` は `1` のまま）。
  * **既存プロジェクトとの後方互換**: `rikki.json` に `"router"` フィールドが省略されている場合は `"std"` として読み込む（既存プロジェクトの `go.mod` / `internal/bind_gen.go` を破壊しないため）。
  * `"router"` が明示されているのに `"chi"` / `"std"` 以外の値（空文字含む）の場合はバリデーションエラーとする。
* `DefaultAllowedModules(dbMode, router)`:
  * `router == "std"`: `[<DBドライバ>]`（従来通り）
  * `router == "chi"`: `[<DBドライバ>, "github.com/go-chi/chi/v5"]`
* 生成 `go.mod` の `chi` バージョン: `github.com/go-chi/chi/v5 v5.5.0`（2026-12-02 確認済み最新安定版）。

#### 生成コード仕様（`scaffold` / `bind`）
* Feature の `handler.go` は `chi` / `std` 共通で `const RoutePattern = "POST /api/v1/<feature_name>"` / `type UseCase` / `func Handle(uc UseCase) http.HandlerFunc` を維持する（これにより `rikki list` は両ルーターでそのままエンドポイントを表示できる）。
* `internal/bind_gen.go`:
  * **`std` モード**: 従来通り `func NewMux(<db>) *http.ServeMux` を生成。
  * **`chi` モード**: 以下の 2 関数を生成する（`chi` はルート登録前に `r.Use(...)` を呼ぶ必要があるため）：
    ```go
    func RegisterRoutes(r chi.Router, <db>) {
        // Feature 名昇順で各 Feature の Repository / UseCase を組み立て、
        // r.Method("<METHOD>", "<path>", feature0.Handle(uc)) で登録
    }

    func NewMux(<db>, middlewares ...func(http.Handler) http.Handler) chi.Router {
        r := chi.NewRouter()
        if len(middlewares) > 0 {
            r.Use(middlewares...)
        }
        RegisterRoutes(r, <dbParam>)
        return r
    }
    ```
  * Feature が 0 件でもコンパイル可能な `RegisterRoutes` / `NewMux` を生成する。
* `cmd/server/main.go`:
  * **`std` モード**: 従来通り `mux := internal.NewMux(...)`。
  * **`chi` モード**: `r := chi.NewRouter(); r.Use(middleware.Recoverer); internal.RegisterRoutes(r, ...)` とし、`server.Handler = r` で起動する。
* `AGENTS.md` テンプレート:
  * 選択されたルーターに応じたパスパラメータ取得方法（`chi`: `chi.URLParam(r, "id")`、`std`: `r.PathValue("id")`）および `internal.RegisterRoutes` / `internal.NewMux` の使い方を簡潔に明記する。

#### ルート構文検証とアーキテクチャ検査（`astutil` / `bind` / `check` / `arch_test.go`）
* **`chi` ルート構文・競合検証（`astutil.NewChiRouteRegistry`、標準ライブラリのみ）**:
  * 形式: `<HTTP_METHOD> /<path>`（許可メソッドは従来通り `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`）。
  * パス要素内の `{param}` および `{param:regex}`（正規表現内の量指定子 `{m,n}` のネストに対応）を解釈し、以下を検証する：
    * 空のパラメータ名 `{}`、未閉じ `{`、対応のない `}`、空の正規表現 `{id:}`、無効な正規表現（`regexp.Compile` 失敗）を拒否する。
    * `*` ワイルドカードはパス末尾の `/*` のみ許可する。
  * 競合検査: `METHOD` とパラメータ部を正規化したパス（例: `GET /users/{*}`）が重複する場合は競合エラーを返す（例: `GET /users/{id}` と `GET /users/{user_id}` は競合として検知）。
* **`ARCH002`**:
  * `handler.go` の `RoutePattern` 検証を `rikki.json` の `router` に応じて切り替える（`std` は `net/http.ServeMux`、`chi` は `NewChiRouteRegistry`）。
* **`ARCH003`**:
  * `core.go` の禁止 import に `"github.com/go-chi/chi"`（配下含む、`/` 境界前方一致）を追加する。
  * `handler.go` での `github.com/go-chi/chi/v5` import は許可する（`chi.URLParam` 等のため）。
* **`ARCH005`**:
  * 従来通り `go.mod` 直接依存を `allowed_modules` と照合する（`std` モードで未許可の `chi` を追加した場合は違反として検知される）。
* **テンプレート同期**:
  * `go generate ./cmd/archgen` により `internal/features/scaffold/templates/common/arch_test.go.tmpl` を再生成し、`rikki check` と生成 `arch_test.go` が `router: "chi"` / `"std"` の双方で完全に同一の結果を返すことを保証する。

### 2.6 GoReleaser・GitHub Actions CI・ドキュメント

#### `.goreleaser.yaml`
* GoReleaser v2 形式（`version: 2`）。
* `builds`: `id: rikki`, `main: ./cmd/rikki`, `binary: rikki`, `env: [CGO_ENABLED=0]`, `goos: [linux, darwin, windows]`, `goarch: [amd64, arm64]`。
* `ldflags`:
  ```text
  -s -w -X github.com/withnic/rikki/internal/shared/buildinfo.Version={{.Version}} -X github.com/withnic/rikki/internal/shared/buildinfo.Commit={{.ShortCommit}} -X github.com/withnic/rikki/internal/shared/buildinfo.Date={{.Date}}
  ```
* `archives`:
  * `name_template: "rikki_{{ .Version }}_{{ .Os }}_{{ .Arch }}"`
  * `formats: [tar.gz]`
  * `format_overrides: [{goos: windows, formats: [zip]}]`
* `checksum`: `name_template: "checksums.txt"`, `algorithm: sha256`。

#### GitHub Actions ワークフロー（全 Action をコミット SHA 固定＋バージョンコメント）
2026-12-02 時点の GitHub API 確認済み最新リリース・コミット SHA を使用する：
* `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`
* `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0`
* `goreleaser/goreleaser-action@a4f02ab5355a589de60d917a659ce617ed19b3de # v7.3.0`（GoReleaser 本体: `v2.20.3`）

1. **`.github/workflows/ci.yml`**:
   * トリガー: 本家リポジトリの全ブランチへの `push`。fork からの PR で本家のランナーを起動しないよう、`pull_request` は使用しない。
   * `permissions: contents: read`。
   * `strategy.matrix.os: [ubuntu-latest, windows-latest]`。
   * 検証ステップ: `gofmt -l .` 差分チェック、`go vet ./...`、`go test ./...`、`go build ./cmd/rikki`。
2. **`.github/workflows/release.yml`**:
   * トリガー: `push`（`tags: ["v*"]`）。
   * `test` ジョブ（`permissions: contents: read`, `ubuntu-latest` / `windows-latest`）で `go vet ./...`・`go test ./...` を通過させる。
   * `release` ジョブ（`needs: test`, `runs-on: ubuntu-latest`, `permissions: contents: write`）で `fetch-depth: 0` チェックアウト後、`goreleaser/goreleaser-action`（`version: v2.20.3`, `args: release --clean`）を実行して GitHub Releases へ公開する。

#### `README.md` / `docs/HOWTO.md`
* インストール手順を `go install github.com/withnic/rikki/cmd/rikki@latest` を標準とし、GitHub Releases バイナリ取得・ソースビルド・`rikki update` の手順を整理する。
* サブコマンド一覧に `version`, `help`, `update` を追加し、`new` / `init` の `--router chi|std`（既定 `chi`）と `chi` ミドルウェア・`rikki list` との連携例を追記する。

---

## 3. 受け入れ基準チェックリスト

### Phase 7: モジュールパス移行・`version`・`help`
- [x] `go.mod` のモジュールパスが `github.com/withnic/rikki` になり、外部依存ゼロ（Go 標準ライブラリのみ）のまま `go build ./cmd/rikki`・`go vet ./...`・`go test ./...`（`internal/archtest/arch_test.go` および `TestTemplateIsCurrent` を含む）がすべて通過すること。
- [x] `internal/shared/buildinfo` が `ldflags` 注入値および `runtime/debug.ReadBuildInfo` フォールバックを単体テストで検証できていること。
- [x] `rikki version` / `rikki --version` / `rikki -v` が期待フォーマットでバージョン情報を標準出力へ出力して終了コード `0` を返し、余剰引数時は終了コード `2` を返すこと。
- [x] `rikki help` / `rikki --help` / `rikki -h` が全 10 サブコマンドの一覧を標準出力へ出力して終了コード `0` を返すこと。
- [x] `rikki help <subcmd>` および `rikki <subcmd> --help` / `-h` が全サブコマンドそれぞれの詳細ヘルプを標準出力へ出力して終了コード `0` を返し、未知コマンド時は `stderr` 出力＋終了コード `2` を返すこと。

### Phase 8: `rikki update` 自己更新機能
- [x] `internal/features/update` が 3 層規約（Core 層は OS / FS / HTTP 非依存）を満たし、`go test ./internal/archtest/...` を通過すること。
- [x] SemVer 比較（最新済み / マイナー・メジャー更新 / プレリリース / `dev` ビルド）、OS/Arch 別アセット名解決（`.tar.gz` / `.zip`）、`checksums.txt` パースと SHA-256 照合が純粋な単体テストで検証されていること。
- [x] `httptest.NewTLSServer` を用いたオフラインテスト（実時間待ちなし）で以下を検証していること：
  - [x] `--check` でバイナリを変更せず更新有無を報告すること。
  - [x] 最新版がある場合、`tar.gz` および `zip` の両形式で SHA-256 検証後にバイナリを置換できること。
  - [x] SHA-256 不一致・非 HTTPS URL・未許可ホストへのリダイレクト・Zip Slip パス（`../evil`）・サイズ上限超過・タイムアウト（キャンセル済みコンテキスト）のいずれでも既存バイナリを変更せずエラー終了（終了コード `1`）すること。
  - [x] 置換処理のロールバック経路（退避リネーム後の配置失敗時に元バイナリを復元する経路）が自動テストで検証されていること。

### Phase 9: `go-chi/chi` ルーター対応
- [ ] `rikki.json` の `"router"` フィールドが `"chi"` / `"std"` のみ受理し、省略された既存 `rikki.json` は `"std"` として読み込まれること（後方互換テストあり）。
- [ ] `rikki new` / `rikki init` が `--router` 省略時に `chi`、`--router std` 指定時に `std` でプロジェクト一式（`rikki.json`, `go.mod`, `internal/bind_gen.go`, `cmd/server/main.go`, `AGENTS.md` 等）を生成すること。
- [ ] `chi` モードの `rikki bind` が `RegisterRoutes(r chi.Router, <db>)` と `NewMux(<db>, middlewares ...func(http.Handler) http.Handler) chi.Router` を生成し、Feature 0 件・複数件ともに `go/parser` で構文エラーがないこと。
- [ ] `chi` モードで `{id}` や `{id:[0-9]+}` を含む `RoutePattern` が `rikki bind`・`rikki check`・`rikki list`・生成 `arch_test.go` のすべてで正しく扱われ、不正な波括弧・無効な正規表現・競合ルート（`GET /users/{id}` と `GET /users/{user_id}`）がエラーまたは `ARCH002` 違反として検知されること。
- [ ] `core.go` に `github.com/go-chi/chi/v5` を import した場合、`rikki check` と生成 `arch_test.go` の両方が `ARCH003` 違反を報告し、`handler.go` での `github.com/go-chi/chi/v5` import は許可されること。
- [ ] `std` モードの既存機能（全 4 DB モードの E2E・`NewMux` シグネチャ・`ARCH001`〜`ARCH005`）にリグレッションがなく、`go generate ./cmd/archgen` 後の `TestTemplateIsCurrent` が通過すること。

### Phase 10: GoReleaser・GitHub Actions CI・ドキュメント刷新
- [ ] `.goreleaser.yaml` が GoReleaser v2 仕様に従い、`buildinfo` への `ldflags` 注入と `rikki update` が期待するアセット名・`checksums.txt`（SHA-256）と完全に一致すること。
- [ ] `.github/workflows/ci.yml`（Linux + Windows で `gofmt` / `go vet` / `go test` / `go build`）および `.github/workflows/release.yml`（`v*` タグでテスト通過後に GoReleaser 実行）が作成され、全 `uses:` が 40 桁コミット SHA＋バージョンコメントで固定されていること。
- [ ] `README.md` と `docs/HOWTO.md` が `go install github.com/withnic/rikki/cmd/rikki@latest`・GitHub Releases・`version` / `help` / `update`・`--router chi|std` の内容へ更新されていること。
- [ ] `gofmt -l .`・`go vet ./...`・`go test ./...`・`go build ./cmd/rikki` がすべて通過すること。

---

## 4. 手動確認手順（GitHub 公開・実ネットワーク環境）

オフライン自動テストでは外部 GitHub API への通信や実タグによるリリース公開を行わないため、GitHub リポジトリを public にした後に以下を手動確認する：

1. **CI の確認**: 本家のブランチ へ push し、`.github/workflows/ci.yml` が `ubuntu-latest` と `windows-latest` の両方で成功することを確認する。
2. **初回リリースの確認**: `git tag v0.1.0 && git push origin v0.1.0` を実行し、`.github/workflows/release.yml` が成功して GitHub Releases に `rikki_0.1.0_<os>_<arch>.tar.gz` / `.zip` と `checksums.txt` が公開されることを確認する。
3. **`go install` と `version` の確認**:
   * `go install github.com/withnic/rikki/cmd/rikki@v0.1.0` を実行し、`rikki version` に `v0.1.0` が表示されることを確認する。
4. **`rikki update` の確認**:
   * 古いビルド（例: `go build ./cmd/rikki` で `dev` バージョンを作成）に対して `./rikki update --check` で `v0.1.0` が検知されること、続けて `./rikki update` でバイナリが `v0.1.0` へ置換され `./rikki version` が `v0.1.0` になることを確認する。
5. **`chi` モード実ドライバ E2E の確認**:
   * `rikki new demo_chi --db sqlite --module example.com/demo_chi`（既定 `chi`）→ `cd demo_chi && rikki add get_user && rikki bind && rikki check && rikki list` → `go mod tidy && go test ./...` が通過することを確認する。
