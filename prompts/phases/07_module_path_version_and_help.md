# Phase 7: モジュールパス移行・`version`・`help` コマンド実装 — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/002_cli_release_and_chi_router.md`

## 2. 前フェーズからの引き継ぎ

* Phase 1〜6（および `new` / `init` 分離）で 7 サブコマンド（`new`, `init`, `add`, `bind`, `check`, `list`, `doctor`）が実装済み。
* 現在 `go.mod` は `module rikki` のままであり、`internal/cli/app.go` には最小限の 1 行 Usage のみがある。本フェーズで公開モジュールパスへ移行し、ビルド情報・`version`・`help` を整備する。

## 3. 今回の実装タスク

1. **Go モジュールパスの `github.com/withnic/rikki` への移行**
   * `go.mod` のモジュール宣言を `module github.com/withnic/rikki` に変更する（`go 1.23` および外部依存ゼロを維持）。
   * `cmd/` および `internal/` 配下の全 `.go` ファイルで `"rikki/internal/..."` の import を `"github.com/withnic/rikki/internal/..."` へ更新する。
   * `internal/archtest/arch_test.go` の `const module` およびテストケース内の import パスを `"github.com/withnic/rikki/internal/"` へ更新する。
   * `cmd/archgen/main.go` のローカルパッケージ判定プレフィックスを `"github.com/withnic/rikki/internal/"` へ更新する。
   * ※ `arch_test.go.tmpl` に差分が生じる場合は `go generate ./cmd/archgen` を実行して同期する。
2. **ビルドメタデータ共通基盤（`internal/shared/buildinfo`）の実装**
   * `internal/shared/buildinfo/buildinfo.go` を作成し、`-ldflags -X` 注入対象変数 `Version = "dev"`, `Commit = "none"`, `Date = "unknown"` と `Info` 構造体・`Current() Info`・`Format(info Info) string` を実装する。
   * `Version == "dev"` かつ `runtime/debug.ReadBuildInfo()` から空でも `"(devel)"` でもない `Main.Version` が得られる場合はそれを採用し、同様に `vcs.revision` / `vcs.time` もフォールバック利用する（`ReadBuildInfo` 読み込み部分はテスト時に差し替え可能な内部関数にして単体テスト可能とする）。
   * 出力形式: `rikki <version> (commit: <commit>, built: <date>, go: <goVersion>, os/arch: <goos>/<goarch>)`。
3. **`rikki version` および `rikki help` の実装（`internal/cli/`）**
   * `internal/cli/cmd_version.go`: `rikki version` / `rikki --version` / `rikki -v` を実装（標準出力へ 1 行出力・終了コード `0`、余剰引数や不正フラグ時は `stderr` 出力＋終了コード `2`、`--help` / `-h` は詳細ヘルプ出力＋終了コード `0`）。
   * `internal/cli/cmd_help.go`:
     * 全体ヘルプ（`rikki help`, `rikki --help`, `rikki -h`）: 概要・Usage・全 10 サブコマンド一覧（`new`, `init`, `add`, `bind`, `check`, `list`, `doctor`, `version`, `help`, `update`）とグローバルフラグを標準出力へ出力（終了コード `0`）。
     * サブコマンド詳細ヘルプ（`rikki help <subcmd>`, `rikki <subcmd> --help`, `rikki <subcmd> -h`）: 各サブコマンドの構文・概要・フラグ説明・使用例を標準出力へ出力（終了コード `0`）。
     * 未知コマンドや余剰引数は `stderr` にエラーと Usage を出力して終了コード `2`。
   * `internal/cli/app.go`: `version` / `-v` / `--version` / `help` / `-h` / `--help` のディスパッチを統合する（`update` は Phase 8 で本実装するため、本フェーズではヘルプ一覧には含めつつ、未実装コマンド扱いとするかプレースホルダ方針をテストと矛盾なく保つこと。`update` コマンドのディスパッチ自体は Phase 8 で追加する）。

## 4. テスト作成要件

* `internal/shared/buildinfo/buildinfo_test.go`:
  * `ldflags` 注入時の優先表示、`Version == "dev"` 時の `ReadBuildInfo` フォールバック（`v1.2.3` / `(devel)` / `vcs.revision` / `vcs.time`）、`Format` 出力形式をテストする。
* `internal/cli/app_test.go`（または `cmd_help_version_test.go`）:
  * `version` / `--version` / `-v` の正常終了・出力検証・余剰引数エラー（終了コード `2`）。
  * `help` / `--help` / `-h` の全体ヘルプ出力検証（終了コード `0`）。
  * 全サブコマンドに対する `rikki help <subcmd>` と `rikki <subcmd> --help` / `-h` の出力一致および終了コード `0`。
  * `rikki help unknown`・`rikki help new extra`・引数なし実行の終了コード `2` 検証。
* 外部ネットワーク・実時間待ちは一切使用しないこと。

## 5. 完了条件

* 変更範囲のテストが通過すること（`go test ./internal/shared/buildinfo ./internal/cli ./internal/archtest ./cmd/archgen`）。
* `go build ./cmd/rikki` が成功し、不要なバイナリをリポジトリ内に残さないこと。
* フォーマット・静的解析・全体テストは `reifu hook verify`（手動実行時は `gofmt -s -w .`・`go vet ./...`・`go test ./...`）に委ね、同一コマンドの二重実行や不要な `-race` / `-v` の付与を避けること。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/002_cli_release_and_chi_router.md` の Phase 7 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 実行した確認コマンドとその結果要約
3. 次フェーズ（Phase 8: `rikki update` 自己更新機能）への引き継ぎ事項
