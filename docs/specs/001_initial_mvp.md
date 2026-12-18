# 001_initial_mvp — rikki 初回 MVP 仕様書・受け入れチェックリスト

> 参照正本: `docs/design/01_project_overview.md`, `02_data_modeling.md`, `03_architecture.md`, `04_architecture_rules.md`

## 1. プロジェクト骨格・共通基盤・アーキテクチャ検査（Phase 1）

- [x] `go.mod` が Go 1.23+・外部依存ゼロ（標準ライブラリのみ）で構成され、`go build ./cmd/rikki` が成功すること。
- [x] `internal/cli/app.go` が `init` / `add` / `bind` / `check` / `list` / `doctor` のサブコマンドディスパッチと終了コード（`0` / `1` / `2`）を提供すること。
- [x] `internal/shared/config` が `rikki.json` の読み込み・書き出し・バリデーション（`version`, `db_mode`, `module`, `features_dir`, `allowed_modules`、未知フィールド拒否）を行えること。
- [x] `internal/shared/fssafe` がプロジェクトルート探索・パス境界検査（`..` / 絶対パス / シンボリックリンク脱出拒否）・LF 統一ファイル書き込みを提供すること。
- [x] `internal/shared/astutil` が `internal/features/<name>/*.go` の AST パースおよび基本情報抽出ヘルパーを提供すること。
- [x] `internal/archtest/arch_test.go` が `docs/design/04_architecture_rules.md` §5 に準拠し、Core 層禁止 import・`fmt.Print*` / `os.Stdout` / `os.Stderr`・Presentation 層禁止 import・機能間 import・`shared/` 逆依存を検査して通過すること。

## 2. `rikki init` と `pkg/rikki` テンプレート群（Phase 2）

- [x] `rikki init <project_name> [--db postgres|sqlite|spanner|mongo] [--module <path>]` が全 4 DB モードのプロジェクト基盤一式（`cmd/server/main.go`, `internal/bind_gen.go`, `internal/db/*`, `pkg/rikki/*`, `arch_test.go`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `rikki.json`, `go.mod`, 該当モード時 `sqlc.yaml`）を生成すること。
- [x] `AGENTS.md` が `CLAUDE.md` / `GEMINI.md` へハードリンク（非対応 FS はコピー＋警告）で同期されること。
- [x] ハードリンク作成エラーを注入し、非対応時のコピーと警告、および I/O エラー時の部分生成の取り消しを検証すること。
- [x] `pkg/rikki` の生成コードが以下を満たし、単体テスト（オフライン実行）が通過すること：
  - [x] SQLite の `pkg/rikki` は生成されたモジュール名と Go 言語バージョンを維持したモジュールモードでテストすること。
  - [x] `JSONHandler[Req, Res]` が JSON デコード・`DisallowUnknownFields`・末尾ゴミ拒否・1 MiB ボディ上限（`413`）・`Validator` 自動実行・統一 JSON エラーレスポンス変換を行うこと。
  - [x] `rikki.Error` が `INVALID_ARGUMENT`(400) / `NOT_FOUND`(404) / `CONFLICT`(409) / `INTERNAL`(500) へ自動マッピングし、`INTERNAL` と未分類エラーの詳細を HTTP 応答からマスクして `log/slog` へ記録すること。
  - [x] `RunInTx` / `TxFromContext` が DB モード別のネイティブ型（`postgres`: `*pgxpool.Pool`, `sqlite`: `*sql.DB`, `spanner`: `*spanner.Client`, `mongo`: `*mongo.Client`）で生成され、ロールバック／コミット／パニック時ロールバックを正しく扱うこと。
- [x] 既存プロジェクトディレクトリへの `init` やパストラバーサル入力がファイル変更なしでエラー終了（終了コード `1`）すること。

## 3. `rikki add` と `rikki bind`（Phase 3）

- [x] `rikki add <feature_name>` が `snake_case` および Go 予約語検証を行い、`internal/features/<feature_name>/` に固定 4 ファイル（`handler.go`, `core.go`, `infra.go`, `feature_test.go`）を DB モード別に生成すること。
- [x] 既存 Feature への `add` や不正な名前入力がファイル変更なしでエラー終了（終了コード `1`）すること。
- [x] `rikki bind` が `internal/features/*` を AST 解析し、Feature 名昇順で決定的な `internal/bind_gen.go`（`NewMux`・`UseCase` クロージャ配線・`RoutePattern` 登録）を `gofmt` 済みで再生成すること。
- [x] `rikki bind` が Feature 0 件でもコンパイル可能な `internal/bind_gen.go` を生成し、`RoutePattern` の欠落や重複がある場合は `bind_gen.go` を壊さず終了コード `1` で失敗すること。
- [x] `rikki bind` が `.` または `_` で始まるディレクトリと `testdata` を除外し、生成に失敗した場合は保存処理を呼ばないこと。

## 4. `rikki list` と `rikki doctor`（Phase 4）

- [x] `rikki list` が全 Feature の `feature_name`・`RoutePattern`・`Input` / `Output` 構造体フィールド一覧を昇順で整形出力すること。
- [x] `rikki doctor` が `go` 1.23+、DB モードに応じた必須ツール（`postgres` / `sqlite` は `sqlc`）、OS / Arch 情報を検査・表示し、要件未達時は終了コード `1` を返すこと。
- [x] `rikki doctor` の外部コマンド実行が非シェル・タイムアウト付きであり、テストではモック差し替えにより実時間待ちなしで検証されていること。
- [x] `rikki doctor` が実験設定や配布元情報を含む単一行の `go version` 出力でも最低バージョン要件を判定し、複数行や不正なプラットフォーム表記を拒否すること。

## 5. `rikki check` AST・`go.mod` 検証エンジン（Phase 5）

- [x] `rikki check` が `ARCH001`〜`ARCH005` の全ルールを検証し、違反時は `<relative_path>:<line>: [<RULE_ID>] <違反内容> — <修正指示>` 形式で決定的に出力して終了コード `1` を返すこと：
  - [x] `ARCH001`: 許可外 `.go` ファイル・サブディレクトリ・必須 4 ファイル欠落・非 `snake_case` ディレクトリ名
  - [x] `ARCH002`: `RoutePattern` / `UseCase` / `Handle` / `Repository` / `Input` / `Output` / `Execute` / `NewRepository` の欠落およびシグネチャ違反
  - [x] `ARCH003`: `core.go`・`handler.go` の禁止 import（標準ライブラリは完全一致、DB ドライバ・ORM・`<module>/internal/db` は配下も対象）。標準ライブラリの別パッケージを誤検知しない回帰テストを含む。
  - [x] `ARCH004`: Feature 間の直接 import
  - [x] `ARCH005`: `go.mod` 直接 `require` の許可リスト違反および他 DB モード公式ドライバ混入

## 6. 生成 `arch_test.go` 完全実装・E2E・セキュリティ最終検証（Phase 6）

- [x] 生成プロジェクトの `arch_test.go` が標準ライブラリのみで `rikki check` と同等の全ルール（`ARCH001`〜`ARCH005`）を検査すること。生成プロジェクトのルートで `GOWORK=off` を指定し、`go test -run TestArchitecture .` がオフラインで動作すること。実ドライバを含む全パッケージの `go test ./...` は §7 の手動確認で実行する。
- [x] 全 4 DB モード（`postgres`, `sqlite`, `spanner`, `mongo`）で `init` → `add create_user` → `add get_user` → `bind` → `check` → `list` が正常終了し、違反注入時に `rikki check` および `arch_test.go` が確実に失敗する結合テストが通過すること。
- [x] パストラバーサル・シンボリックリンク脱出・Windows/Linux パス区切り差異（`filepath.ToSlash` / `FromSlash`）・LF 改行統一を検証するセキュリティ＆クロスプラットフォームテストが通過すること。
- [x] 全テスト・静的検査（`gofmt -l .`, `go vet ./...`, `go test ./...`, `go build ./cmd/rikki`）が通過すること。

## 7. 手動確認手順（ネットワーク接続環境での実ドライバ E2E）

オフライン自動テストでは外部 Go モジュールのダウンロードを行わないため、ネットワーク接続可能な環境で以下を手動確認する：

1. `go build -o ./rikki ./cmd/rikki` でバイナリを作成する。
2. 任意の作業ディレクトリで `postgres` / `sqlite` / `spanner` / `mongo` それぞれに対し以下を実行し、すべて正常終了することを確認する：
   * `rikki init demo_<mode> --db <mode>`
   * `cd demo_<mode> && rikki add create_user && rikki bind && rikki check && rikki list`
   * `go mod tidy && go test ./...`
3. `internal/features/create_user/core.go` に `import "net/http"` を追加した状態で `rikki check` と `go test ./...` を実行し、違反行と修正指示が出力されて失敗することを確認する。
