# Phase 9: `go-chi/chi` ルーター対応（`--router chi|std`） — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/002_cli_release_and_chi_router.md`
* `docs/lessons/code_review.md`

## 2. 前フェーズからの引き継ぎ

* Phase 7〜8 で `github.com/withnic/rikki` モジュールパス、`version` / `help` / `update` が実装済み。
* 本フェーズでは生成プロジェクトのルーターモード `chi`（新規作成時既定、`github.com/go-chi/chi/v5 v5.5.0`）と `std`（標準 `net/http.ServeMux`、既存 `rikki.json` 省略時の後方互換既定）を実装し、`scaffold` / `bind` / `check` / `archgen` / `list` の一貫性を確立する。

## 3. 今回の実装タスク

1. **設定スキーマ拡張（`internal/shared/config/config.go`）**
   * 定数追加: `RouterChi = "chi"`, `RouterStd = "std"`, `ModuleChi = "github.com/go-chi/chi/v5"`, `VersionChi = "v5.5.0"`。
   * `Config` に `Router string`（`json:"router"`）を追加する。
   * `ValidateRouter(router string) error` を追加（`chi` / `std` のみ許可）。
   * **後方互換の厳守**: `Parse` で `rikki.json` に `"router"` キー自体が省略されている既存ファイルは `c.Router = RouterStd` を設定する。一方、`"router": ""` や未知の値が明示されている場合はバリデーションエラーとする。
   * `DefaultAllowedModulesForRouter(dbMode, router string) []string`（または既存関数の更新）で `router == RouterChi` のとき DB ドライバに加えて `ModuleChi` を返すようにする。
2. **`chi` ルート構文・競合検証（`internal/shared/astutil/astutil.go`）**
   * 外部依存を追加せず Go 標準ライブラリ（`regexp` 等）のみで `NewChiRouteRegistry() func(string) error` および `NewRouteRegistryForRouter(router string) func(string) error` を実装する。
   * `<HTTP_METHOD> /<path>` 形式（許可メソッド: `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`）を受け取り、以下を検証する：
     * `{param}` および `{param:regex}`（正規表現内のネスト `{m,n}` を考慮し、`regexp.Compile` で正規表現の妥当性を検証）を許可。
     * 空の `{}`、空のパラメータ名 `{:regex}`、空の正規表現 `{id:}`、未閉じ `{`、対応のない `}`、パス途中の `*`（末尾 `/*` のみ許可）を拒否。
     * 同一 HTTP メソッドでパラメータ部を正規化したパスが重複する場合（例: `GET /users/{id}` と `GET /users/{user_id}`）を競合エラーとして検知。
3. **スキャフォールド＆CLI フラグ拡張（`internal/cli/cmd_init.go`, `cmd_help.go`, `internal/features/scaffold/`）**
   * `rikki new` / `rikki init` に `--router` フラグ（既定: `chi`、許可値: `chi` / `std`）を追加し、ヘルプ出力も更新する。
   * `InitInput` に `Router string` を追加し、空の場合は `config.RouterChi` を設定して `ValidateRouter` で検証する。
   * テンプレート更新（`internal/features/scaffold/templates/`）:
     * `common/rikki.json.tmpl`: `"router": "{{.Router}}"` と全 `AllowedModules`（`chi` 時は DB ドライバ + `github.com/go-chi/chi/v5`）を出力。
     * `common/go.mod.tmpl`: `chi` 時は `require (...)` で DB ドライバと `github.com/go-chi/chi/v5 v5.5.0` の両方を出力、`std` 時は DB ドライバのみ。
     * `common/internal/bind_gen.go.tmpl`: `chi` 時は空の `RegisterRoutes(r chi.Router, <db>)` と `NewMux(<db>, middlewares ...func(http.Handler) http.Handler) chi.Router` を生成、`std` 時は既存の `NewMux(<db>) *http.ServeMux` を維持。
     * `common/cmd/server/main.go.tmpl`: `chi` 時は `chi.NewRouter()` + `r.Use(middleware.Recoverer)` + `internal.RegisterRoutes(r, ...)` でサーバーを起動、`std` 時は既存維持。
     * `common/AGENTS.md.tmpl`: `chi` / `std` に応じたパスパラメータ取得（`chi.URLParam(r, "id")` / `r.PathValue("id")`）と `RegisterRoutes` / `NewMux` の指針を反映。
4. **自動配線 `bind` の `chi` 対応（`internal/features/bind/`）**
   * `BindStore.ProjectConfig()` / `BindInput` に `Router` を含め、`astutil.NewRouteRegistryForRouter(router)` を使用する。
   * `router == config.RouterChi` の場合、`internal/bind_gen.go` に `RegisterRoutes(r chi.Router, <db>)`（各 Feature を `r.Method("<METHOD>", "<path>", featureN.Handle(uc))` で登録）および `NewMux(<db>, middlewares ...func(http.Handler) http.Handler) chi.Router` を `gofmt` 済みで生成する。Feature 0 件でもコンパイル可能とする。
   * `router == config.RouterStd` の既存出力は一切変えない。
5. **アーキテクチャ検査 `check`・生成 `arch_test.go` 同期（`internal/features/check/`, `cmd/archgen/`）**
   * `ProjectSnapshot` に `Router` を追加し、`repository.go` の `RoutePattern` 検証に `astutil.NewRouteRegistryForRouter(cfg.Router)` を使用する。
   * `ARCH003`: `core.go` の禁止 import に `"github.com/go-chi/chi"`（配下含む、`within` 照合）を追加する。`handler.go` での `github.com/go-chi/chi/v5` import は許可する。
   * `cmd/archgen/main.go` の `skip` リスト等を必要に応じて調整し、`go generate ./cmd/archgen` を実行して `internal/features/scaffold/templates/common/arch_test.go.tmpl` を再生成する。

## 4. テスト作成要件

* `internal/shared/config/config_test.go`: `"router": "chi"` / `"std"`、省略時の `"std"` 後方互換フォールバック、不正値（`""`, `"gin"`）の拒否、`DefaultAllowedModules` の検証。
* `internal/shared/astutil/astutil_test.go`: `NewChiRouteRegistry` の正常系（`{id}`, `{id:[0-9]+}`, `{slug:[a-z]{2,8}}`, 末尾 `/*`）と異常系（`{}`, `{id:}`, `{id`, `{id:[}`, 途中 `*`, 競合ルート）。
* `internal/features/scaffold/` & `internal/features/bind/`: `chi` / `std` 両モードでの生成ファイル検証（`go/parser` 構文チェック、Feature 0 件・複数件の `RegisterRoutes` / `NewMux` 出力確認）。
* `internal/features/check/`: `chi` モードでの `{id:[0-9]+}` 許可・不正パターンでの `ARCH002`、`core.go` への `github.com/go-chi/chi/v5` import での `ARCH003`、`handler.go` での `github.com/go-chi/chi/v5` 許可。
* 結合・E2E テスト（`internal/cli/` 等）:
  * デフォルト（`chi`）および `--router std` での `new` / `init` → `add` → `bind` → `check` → `list`（`{id:[0-9]+}` を含むエンドポイントが `rikki list` で表示されることも確認）→ `go test -run TestArchitecture .`（`GOWORK=off`、オフライン実行）。
  * `chi` プロジェクトの `core.go` に `github.com/go-chi/chi/v5` を注入した際に `rikki check` と生成 `arch_test.go` の両方が `ARCH003` で失敗することを確認。
  * `cmd/archgen` の `TestTemplateIsCurrent` が通過することを確認。

## 5. 完了条件

* 変更範囲のテストが通過すること（`go test ./internal/shared/config ./internal/shared/astutil ./internal/features/scaffold ./internal/features/bind ./internal/features/check ./internal/features/list ./internal/cli ./cmd/archgen ./internal/archtest`）。
* `go build ./cmd/rikki` が成功し、不要なバイナリをリポジトリ内に残さないこと。
* フォーマット・静的解析・全体テストは `reifu hook verify`（手動実行時は `gofmt -s -w .`・`go vet ./...`・`go test ./...`）に委ね、同一コマンドの二重実行や不要な `-race` / `-v` の付与を避けること。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/002_cli_release_and_chi_router.md` の Phase 9 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 実行した確認コマンドとその結果要約
3. 次フェーズ（Phase 10: GoReleaser・GitHub Actions CI・ドキュメント刷新）への引き継ぎ事項
