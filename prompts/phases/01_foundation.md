# Phase 1: プロジェクト骨格・共通基盤・アーキテクチャ検査 — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/001_initial_mvp.md`

## 2. 前フェーズからの引き継ぎ

* 初回実装フェーズ。設計書および `docs/specs/001_initial_mvp.md` が確定済み。
* `rikki` 本体は Go 1.23+・外部依存ゼロ（標準ライブラリのみ）で構成する。

## 3. 今回の実装タスク

1. **Go モジュールと最小ビルド対象の作成**
   * `go.mod` を作成（モジュールパス: `rikki` またはリポジトリ名、Go 1.23+、外部 `require` なし）。
   * `cmd/rikki/main.go`: `internal/cli.Run(os.Args[1:], os.Stdout, os.Stderr)` を呼び出して終了コードを返す薄いエントリポイント。
   * `internal/cli/app.go`: 標準 `flag` によるサブコマンドディスパッチ骨格（`init`, `add`, `bind`, `check`, `list`, `doctor`, `-h`/`--help`）。未実装コマンドは明確な未実装エラー（終了コード `1`）、未知コマンド・フラグ不正は Usage を `stderr` に出力して終了コード `2` を返す。
2. **共通基盤 `internal/shared/config` の実装**
   * `rikki.json` スキーマ構造体（`Version`, `DBMode`, `Module`, `FeaturesDir`, `AllowedModules`）。
   * DB モード定数（`postgres`, `sqlite`, `spanner`, `mongo`）、検証関数、`DefaultAllowedModules(mode)`、他 DB ドライバ一覧定数。
   * JSON パース（`DisallowUnknownFields`）と書き出し（インデント整形・LF 統一）、`Validate()`（`version == 1`, 有効な `db_mode`, 非空 `module`, 安全な相対パス `features_dir`）。
3. **共通基盤 `internal/shared/fssafe` の実装**
   * プロジェクトルート探索（カレントディレクトリから上位へ `rikki.json` を探索）。
   * 安全なパス解決 `ResolveWithinRoot(root, relPath string) (string, error)`: `..`・絶対パス・NUL バイト・バックスラッシュ混入の拒否、および `filepath.EvalSymlinks` によるシンボリックリンク脱出防御。
   * `WriteFileLF(root, relPath string, data []byte, perm os.FileMode) error`: 改行を LF 統一して安全に書き込むヘルパー。
   * パス表示正規化（`filepath.ToSlash`）。
4. **共通基盤 `internal/shared/astutil` の実装**
   * `internal/features/<name>/*.go` の読み込み・`go/parser` 解析ヘルパー。
   * `const RoutePattern` の文字列リテラル抽出、`struct`（`Input`, `Output`）のフィールド一覧抽出、`import` パスと行番号の抽出、関数・型宣言の検索ヘルパー。
5. **アーキテクチャ依存検査テスト `internal/archtest/arch_test.go` の作成（`04_architecture_rules.md` §5 準拠）**
   * `internal/features/*/service.go` および `model.go`（Core 層）に対し、`os`, `os/exec`, `io/fs`, `path/filepath`, `net`, `net/http`, `database/sql`, `flag` の import を禁止し、`fmt.Print*`, `os.Stdout`, `os.Stderr` の使用も `go/ast` で禁止する。
   * `internal/cli/`（Presentation 層）に対し、`database/sql`, `os/exec` の import を禁止する。
   * `internal/features/<A>` から `internal/features/<B>`（`A != B`）への相互参照、および `internal/shared/` から `internal/features/`・`internal/cli/` への逆依存を禁止する。

## 4. テスト作成要件

* **単体テスト**:
  * `internal/shared/config/config_test.go`: 正常パース・デフォルト補完・未知フィールド拒否・不正 `db_mode` / `version` / `features_dir` 拒否。
  * `internal/shared/fssafe/fssafe_test.go`: ルート探索・正常相対パス・CRLF→LF 変換。
  * `internal/shared/astutil/astutil_test.go`: `RoutePattern` 抽出・`Input`/`Output` フィールド抽出・import 抽出・構文エラー処理。
  * `internal/cli/app_test.go`: ヘルプ出力・未知サブコマンド（終了コード `2`）・引数不足検証。
* **セキュリティテスト**:
  * `fssafe_test.go` でパストラバーサル（`../outside`, `/etc/passwd`, `a\..\..\b`, NUL バイト）および `t.TempDir()` 外を指すシンボリックリンク脱出が確実に拒否されることを検証する（Windows 等でシンボリックリンク作成権限がない環境のみ適切にスキップ分岐する）。
* **テスト方針**: 実時間を待たない（`time.Sleep` 禁止）。`-v` 等の冗長出力なしで高速に完了させること。

## 5. 完了条件

* `gofmt -l .` の出力が空であること。
* `go vet ./...` が通過すること。
* `go test ./...`（`internal/archtest/arch_test.go` を含む）がすべて通過すること。
* `go build ./cmd/rikki` が成功し、作業ツリーにビルド済みバイナリ等の不要な成果物を残さないこと。
* 修復は 3 段階エスカレーション（各 Level 最大 3 回・計上限 9 回）に従い、テスト改ざん（アサーション緩和・削除・スキップ）は厳禁。上限到達時は `BLOCKED_REPORT.md` を出力して停止すること。
* `docs/specs/001_initial_mvp.md` の Phase 1 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 実行した検証コマンド（`gofmt`, `go vet`, `go test`, `go build`）の結果要約
3. Phase 2 への引き継ぎ事項（公開関数シグネチャ・注意点）
