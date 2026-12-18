# Phase 5: `rikki check` AST・`go.mod` 検証エンジン — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/001_initial_mvp.md`

## 2. 前フェーズからの引き継ぎ

* Phase 1〜4 で実装済みの全共通基盤・`init`・`add`・`bind`・`list`・`doctor` を引き継ぐ。
* `internal/archtest/arch_test.go` の依存ルールを厳守すること。

## 3. 今回の実装タスク

1. **`internal/features/check/` の 3 層実装**
   * `model.go`: `RuleID`（`ARCH001`〜`ARCH005`）、`Violation`（`File`, `Line`, `Rule`, `Message`, `Hint`）、`CheckReport`、および Infra から Core へ渡すプロジェクトスナップショット構造体（`ProjectSnapshot`, `FeatureSnapshot`, `GoModRequire` 等）。
   * `service.go`（Core 層・FS/OS 非依存）:
     以下の 5 ルールをすべて純粋ロジックで検査し、`File`（`/` 正規化）・`Line`・`Rule` 昇順で決定的にソートして返す：
     * **`ARCH001`（ファイル配置制限）**:
       * Feature ディレクトリ名が厳格 `snake_case` でない。
       * サブディレクトリが存在する。
       * `handler.go`, `core.go`, `infra.go`, `feature_test.go` 以外の `.go` ファイルが存在する。
       * 必須 4 ファイルのいずれかが欠落している。
     * **`ARCH002`（必須シンボル＆シグネチャ確認）**:
       * `handler.go`: `const RoutePattern`（有効な `"<METHOD> /..."` 文字列リテラル）、`type UseCase func(context.Context, Input) (Output, error)`、`func Handle(uc UseCase) http.HandlerFunc`。
       * `core.go`: `type Repository interface`、`type Input struct`、`type Output struct`、`func Execute(ctx context.Context, repo Repository, in Input) (Output, error)`。
       * `infra.go`: `func NewRepository(<db_mode別型>) Repository`（`postgres`/`sqlite`: `*db.Queries`, `spanner`: `*spanner.Client`, `mongo`: `*mongo.Database`）。
     * **`ARCH003`（層別禁止 import）**:
       * `core.go`: `database/sql`, `<module>/internal/db`, 各種 DB ドライバ/ORM（`pgx`, `modernc.org/sqlite`, `cloud.google.com/go/spanner`, `go.mongodb.org/mongo-driver`, `gorm.io`, `sqlx`, `entgo.io` 等）, `net/http`, `net`, `encoding/json`, `os`, `os/exec`, `io/fs`, `path/filepath`。
       * `handler.go`: `database/sql`, `<module>/internal/db`, および上記すべての DB ドライバ/ORM。
     * **`ARCH004`（機能間直接 import 禁止）**:
       * `internal/features/<A>/*.go` から `<module>/internal/features/<B>`（`A != B`）への import を禁止。
     * **`ARCH005`（`go.mod` 許可外モジュール検知）**:
       * `// indirect` 以外の直接 `require` モジュールが `rikki.json` の `allowed_modules` に含まれない場合に違反とする。
       * さらに、選択中の `db_mode` 以外の公式 DB ドライバ（`github.com/jackc/pgx`, `modernc.org/sqlite`, `cloud.google.com/go/spanner`, `go.mongodb.org/mongo-driver`）が `go.mod` に存在する場合は `// indirect` であっても違反とする。
   * `repository.go`（Infra 層）:
     * `fssafe` でプロジェクトルートを解決し、`rikki.json`, `go.mod`（単一行 `require` および `require ( ... )` ブロック両対応・行番号と `// indirect` フラグ保持）、`features_dir` 配下の全エントリと AST を読み込んで `ProjectSnapshot` を構築する。
     * 構文エラーのある `.go` ファイルもクラッシュせずファイル名・行番号付きの違反または解析エラーとして報告する。
2. **CLI 接続 (`internal/cli/cmd_check.go`)**
   * 違反 0 件時は正常メッセージ出力＋終了コード `0`。
   * 違反あり時は 1 行 1 違反で `<relative_path>:<line>: [<RULE_ID>] <違反内容> — <修正指示>` を出力し、終了コード `1` を返す。

## 4. テスト作成要件

* **単体テスト (`internal/features/check/service_test.go`)**:
  * 正常スナップショット（全 4 DB モード）で違反 0 件。
  * `ARCH001`〜`ARCH005` の各サブケースを網羅的にテストし、期待される `Rule`, `File`, `Line`, 修正指示（`Hint`）が出力されることを確認する。
  * `go.mod` の `// indirect` な通常推移的依存（例: `golang.org/x/crypto`）を誤検知せず、直接 `require` の許可外モジュールや他 DB ドライバ混入のみを正しく検知することを確認する。
  * 複数違反の出力順序が決定的であることを確認する。
* **結合テスト**:
  * `t.TempDir()` 上で `init` → `add create_user` → `bind` → `check` が違反 0 件で通過することを確認する（全 4 DB モード）。
  * `core.go` へ `net/http` を追加、`extra.go` を追加、サブディレクトリ作成、`Handle` シグネチャ改変、別 Feature を import、`go.mod` へ禁止モジュール追記した各ケースで `rikki check` が終了コード `1` と正確な行番号・ルール ID を返すことを確認する。
* **テスト方針**: 実時間を待たない（`time.Sleep` 禁止）。オフライン完結。

## 5. 完了条件

* `gofmt -l .` が空、`go vet ./...`・`go test ./...`（`internal/archtest` 含む）・`go build ./cmd/rikki` がすべて通過すること。
* 不要な成果物を残さないこと。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/001_initial_mvp.md` の Phase 5 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 検証コマンドの実行結果要約
3. Phase 6 への引き継ぎ事項（`check` ルール詳細・生成 `arch_test.go` と同期すべき仕様）
