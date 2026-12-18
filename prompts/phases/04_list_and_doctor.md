# Phase 4: `rikki list` と `rikki doctor` — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/001_initial_mvp.md`

## 2. 前フェーズからの引き継ぎ

* Phase 1〜3 で実装済みの `shared/config`, `shared/fssafe`, `shared/astutil`, `features/scaffold`, `features/bind`, `internal/cli` を引き継ぐ。
* `internal/archtest/arch_test.go` の依存ルールを厳守すること（Core 層は `os` / `os/exec` / `path/filepath` 等禁止、Presentation 層は `os/exec` 禁止）。

## 3. 今回の実装タスク

1. **`rikki list` の実装（`internal/features/list/` + `internal/cli/cmd_list.go`）**
   * `model.go`: `FieldInfo`（`Name`, `Type`）、`FeatureSummary`（`Name`, `RoutePattern`, `InputFields`, `OutputFields`）、`ListReport`。
   * `service.go`（Core 層・FS/OS 非依存）:
     * `FeatureReader` インターフェースから取得した Feature 一覧を `Name` 昇順でソートし、構造化した `ListReport` を返す。
   * `repository.go`（Infra 層）:
     * `fssafe` でプロジェクトルートと `rikki.json` を解決し、`features_dir` 配下の各 Feature から `shared/astutil` で `RoutePattern`（`handler.go`）および `Input` / `Output` 構造体の全フィールド名と型表記（`core.go`）を抽出する。
   * Presentation (`internal/cli/cmd_list.go`):
     * AI・人間双方にとって簡潔で読みやすいテキスト形式で出力する（0 件時は空である旨を明示）。
2. **`rikki doctor` の実装（`internal/features/doctor/` + `internal/cli/cmd_doctor.go`）**
   * `model.go`: `CheckStatus`（`OK`, `Warn`, `Fail`）、`CheckItem`（`Name`, `Status`, `Detail`, `Hint`）、`DoctorReport`（`OS`, `Arch`, `DBMode`, `Items`, `HasFailure()`）。
   * `service.go`（Core 層・OS/exec 非依存）:
     * `EnvProbe` インターフェース（`GoVersion(ctx)`, `ToolVersion(ctx, name)`, `Platform() (os, arch string)`, `ProjectDBMode()`）経由で情報を取得。
     * Go バージョン文字列（例: `go version go1.23.4 linux/amd64`, `go1.24rc1` 等）を厳密パースし、Go 1.23 以上であることを判定。
     * `db_mode` が `postgres` または `sqlite` の場合は `sqlc` の存在・バージョンを必須チェック（`spanner` / `mongo` の場合は `sqlc` 不要としてスキップまたは情報表示）。プロジェクト外で実行された場合は `rikki.json` 未検出である旨を補足し、デフォルト（`postgres` 相当）で診断する。
   * `repository.go`（Infra 層）:
     * 固定許可コマンド（`"go"`, `"sqlc"`）のみを受け付け、シェルを一切介さず `exec.CommandContext` に固定引数 `["version"]` を渡して実行する。
     * コマンドタイムアウト（デフォルト 5 秒）を設定可能にし、テスト時に差し替えできる構造とする。
   * Presentation (`internal/cli/cmd_doctor.go`):
     * 診断結果と OS/Arch 情報を整形出力し、`report.HasFailure()` の場合は終了コード `1`、すべて OK の場合は `0` を返す。

## 4. テスト作成要件

* **単体テスト**:
  * `list/service_test.go`: 0 件・複数件ソート、`Input` / `Output` 構造体の各種フィールド型（プリミティブ・スライス・ポインタ・他パッケージ型・埋め込み・空構造体）の抽出確認。
  * `doctor/service_test.go`: モック `EnvProbe` を使い、Go 1.22.9（NG）/ Go 1.23.0（OK）/ Go 1.24.1（OK）/ Go 未検出（NG）/ 不正バージョン出力（NG）、`postgres`・`sqlite` での `sqlc` 有無、`spanner`・`mongo` で `sqlc` なしでも OK、タイムアウトエラー時の NG 判定を **実時間待ちゼロ** で全ケース検証する。
* **結合テスト**:
  * `t.TempDir()` 上で `init` → `add create_user`（`Input`/`Output` にフィールド追加）→ `list` を実行し、出力に `create_user`, `RoutePattern`, `Input` / `Output` フィールドが含まれることを検証する。
* **セキュリティテスト**:
  * `doctor/repository_test.go`: 許可されていないコマンド名が渡された場合に実行を拒否することを検証する。タイムアウトの検証はテスト用に極短い値（数ミリ秒）またはキャンセル済み `context.Context` を用いて実時間を待たずに確認する。
* **テスト方針**: 実時間を待たない（`time.Sleep` 禁止）。オフライン完結。

## 5. 完了条件

* `gofmt -l .` が空、`go vet ./...`・`go test ./...`（`internal/archtest` 含む）・`go build ./cmd/rikki` がすべて通過すること。
* 不要な成果物を残さないこと。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/001_initial_mvp.md` の Phase 4 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 検証コマンドの実行結果要約
3. Phase 5 への引き継ぎ事項
