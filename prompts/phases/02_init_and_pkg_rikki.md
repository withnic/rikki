# Phase 2: `rikki init` と `pkg/rikki` テンプレート群 — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/001_initial_mvp.md`

## 2. 前フェーズからの引き継ぎ

* Phase 1 で構築済みの `cmd/rikki/main.go`, `internal/cli/app.go`, `internal/shared/config`, `internal/shared/fssafe`, `internal/shared/astutil`, `internal/archtest/arch_test.go` を利用する。
* `internal/archtest/arch_test.go` のルール（Core 層は `os` / `path/filepath` / `io/fs` / `fmt.Print*` 等禁止）を常に満たすこと。

## 3. 今回の実装タスク

1. **`internal/features/scaffold/` の 3 層実装（`init` 用）**
   * `model.go`: `InitInput`, `GeneratedFile`, `LinkSpec`, `InitResult` 等を定義。
   * `templates.go` & `templates/`: `//go:embed` でプロジェクト初期化用テンプレート一式を埋め込む（`templates/` は `scaffold` 専用のため `internal/shared/` には置かない）。
   * `service.go`（Core 層・FS/OS 非依存）:
     * `<project_name>`（`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`、`..` や先頭ドット禁止）、`--module`（省略時は `<project_name>`）、`--db`（デフォルト `postgres`）の検証。
     * DB モードに応じた生成ファイル計画（`[]GeneratedFile` + `AGENTS.md` → `CLAUDE.md` / `GEMINI.md` リンク指示）をメモリ上で展開し、`Store` インターフェースへ委譲。
   * `repository.go`（Infra 層）:
     * 対象プロジェクトディレクトリが既存の場合は何も変更せずエラーを返す。
     * `fssafe.WriteFileLF` を使って LF 統一で全ファイルを書き出す。
     * `AGENTS.md` を `CLAUDE.md` / `GEMINI.md` へ `os.Link` でハードリンク作成し、非対応 FS で失敗した場合のみ通常コピーへフォールバックして警告を返す。
2. **生成される `pkg/rikki/` テンプレート群（DB モード別・自己完結）**
   * `error.go`: `Code`（`INVALID_ARGUMENT`, `NOT_FOUND`, `CONFLICT`, `INTERNAL`）、`Error` 型（`Unwrap()`, `Error()`, `HTTPStatus()`）、コンストラクタ（`NewInvalidArgument`, `NewNotFound`, `NewConflict`, `NewInternal`）。
   * `handler.go`: `Validator` インターフェース（`Validate() error`）、`JSONHandler[Req any, Res any](fn)`（`http.MaxBytesReader` 1 MiB 上限→`413`、`DisallowUnknownFields()`、末尾余剰トークン拒否、空ボディ時はゼロ値 `Req{}` として `Validate()` へ渡す、`INTERNAL` / 未分類エラーのクライアントマスク＆`slog.ErrorContext` 記録、統一 JSON エラーレスポンス）。
   * `tx.go`（4 DB モード別）:
     * `postgres`: `RunInTx(ctx, *pgxpool.Pool, fn)` / `TxFromContext(ctx) (pgx.Tx, bool)`（commit / rollback / panic 時 rollback）。
     * `sqlite`: `RunInTx(ctx, *sql.DB, fn)` / `TxFromContext(ctx) (*sql.Tx, bool)`（commit / rollback / panic 時 rollback）。
     * `spanner`: `RunInTx(ctx, *spanner.Client, fn)` / `TxFromContext(ctx) (*spanner.ReadWriteTransaction, bool)`。
     * `mongo`: `RunInTx(ctx, *mongo.Client, fn)` / `SessionFromContext(ctx) (*mongo.Session, bool)`。
   * `rikki_test.go`: `pkg/rikki` 自身の単体テストテンプレート（`JSONHandler` 正常系・バリデーション失敗・未知フィールド・末尾ゴミ・1 MiB 超過・`INTERNAL` マスク・`Error` マッピング。`sqlite` モード時は偽 `database/sql/driver` による `RunInTx` の commit/rollback/panic テストも含む）。
3. **その他の初期生成ファイルテンプレート**
   * `cmd/server/main.go`（`log/slog` JSON ハンドラ初期化・DB クライアント初期化・`internal.NewMux` 呼び出し・graceful shutdown）。
   * `internal/bind_gen.go`（Feature 0 件でもビルド可能な初期 `NewMux`）。
   * `internal/db/`（`postgres` / `sqlite`: `sqlc` 互換 `DBTX`・`Queries` スタブ `db.go`, `schema.sql`, `query.sql`, ルートに `sqlc.yaml` / `spanner`: `client.go`, `schema.sql` / `mongo`: `client.go`）。
   * `arch_test.go`（Phase 6 で完全実装するまでの最小プレースホルダ、構文有効で `go test` が通る状態）。
   * `AGENTS.md`（生成プロジェクト向け直列 3 層規約ガイド）、`rikki.json`、`go.mod`。
4. **CLI 接続 (`internal/cli/cmd_init.go`)**
   * `rikki init <project_name> [--db postgres|sqlite|spanner|mongo] [--module <path>]` を `app.go` に接続。

## 4. テスト作成要件

* **単体テスト (`internal/features/scaffold/service_test.go`)**:
  * インメモリ `Store` モックを使い、全 4 DB モードの生成ファイル一覧・`rikki.json` 内容・`go.mod` 内容を検証。
  * 不正 `<project_name>`・不正 `--db`・不正 `--module` の検証。
* **結合・生成コード実テスト**:
  * `t.TempDir()` 上で全 4 DB モードの `rikki init` を実行し、生成された全 `.go` ファイルを `go/parser` で構文解析してエラーゼロを確認する。
  * 生成された `sqlite` プロジェクトの `pkg/rikki/`（標準ライブラリのみで構成される `error.go`, `handler.go`, `tx.go`, `rikki_test.go`）を `t.TempDir()` 内で実際に `go test ./...`（`GOWORK=off`、外部ネットワーク不使用）を実行して全テスト通過を確認する。
  * `AGENTS.md` と `CLAUDE.md` / `GEMINI.md` の内容一致（および対応環境での同一 inode ハードリンク）を確認する。
* **セキュリティテスト**:
  * パストラバーサルを含む `<project_name>`（`../evil`, `a/b`, `.hidden`）および既存ディレクトリ指定時に、一切ファイルを作成・破壊せず終了コード `1` で失敗することを確認する。
* **テスト方針**: 実時間を待たない（`time.Sleep` 禁止）。オフライン完結。

## 5. 完了条件

* `gofmt -l .` が空、`go vet ./...`・`go test ./...`（`internal/archtest` 含む）・`go build ./cmd/rikki` がすべて通過すること。
* 不要な成果物（ビルドバイナリや一時ディレクトリ）を残さないこと。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/001_initial_mvp.md` の Phase 2 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 検証コマンドの実行結果要約
3. Phase 3 への引き継ぎ事項（`scaffold` のテンプレート構成・`bind_gen.go` 出力仕様との接続点）
