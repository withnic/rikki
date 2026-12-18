# 01_project_overview — rikki
<!-- reifu:preset=go-cli -->

> 記入ガイド: 常に最新の全体像を保つ正本（`prompts/phase0.md` で初回作成し、機能追加時は `prompts/add_feature.md` で更新する）。

## 1. プロジェクト概要と目的

* **目的**: AI エージェントと人間の双方が迷わず読み書きでき、制御フローを上から下へ一目で追える「直列パイプライン＋3層レイヤード（Vertical Slice）」を強制する、超軽量・オピニオネイテッドな Go 製プロジェクト基盤およびスキャフォールド CLI（`rikki`）を提供する。
* **想定ユーザー / 利用環境**:
  * AI コーディングエージェント（reifu 基盤を含む自律修復ループ）および Go バックエンド開発者
  * 対象 OS: Linux / WSL2 および Windows (PowerShell)
* **解決する課題**:
  1. AI エージェントによる設計上の揺れ（ディレクトリ構造・ライブラリ選定・責務混在・過剰抽象化）とハルシネーションを排除する。
  2. アーキテクチャ規約違反をプロンプト任せにせず、`rikki check` および `go test ./...`（`arch_test.go`）による AST 静的解析で機械的・即座に検知し、修正指示を返すことで自己修復ループを回せる状態を保証する。

## 2. 全体ワークフロー

1. **プロジェクト作成・初期化 (`rikki new <project_name> [--db postgres|sqlite|spanner|mongo] [--router chi|std] [--module <path>]` / `rikki init [--db ...] [--router ...] [--module <path>]`)**: `new` は新規ディレクトリを作成し、`init` は既存の空ディレクトリ（`.git` のみ許容）を初期化する。`rikki.json`・`pkg/rikki/`（DB モード別）・`internal/db/`（最小スタブ含む）・`internal/bind_gen.go`（ルーターモード別）・`cmd/server/main.go`・`arch_test.go`・`AGENTS.md`（`CLAUDE.md` / `GEMINI.md` ハードリンク）・`go.mod` を生成する。
2. **環境確認 (`rikki doctor`)**: `go` 1.23+ や選択 DB モードに応じた必須ツール（`postgres` / `sqlite` では `sqlc`）と OS 環境を検証する。
3. **機能追加 (`rikki add <feature_name>`)**: `internal/features/<feature_name>/` に固定 4 ファイル（`handler.go` / `core.go` / `infra.go` / `feature_test.go`）を生成する。開発者または AI は固定シグネチャ内に直列ロジックを実装する。
4. **自動配線 (`rikki bind`)**: `internal/features/*` を AST 解析し、選択ルーター（`chi` / `std`）に合わせて全機能の DI と HTTP ルーティングをまとめた `internal/bind_gen.go` を決定的に再生成する。
5. **コンテキスト把握 (`rikki list`)**: 全機能の `feature_name`・`RoutePattern`・`Input` / `Output` 構造体フィールドを一覧出力し、AI が最小トークンで全体像を把握できるようにする（`chi` / `std` どちらのルーターでも共通）。
6. **機械的検証 (`rikki check` / `go test ./...`)**: ファイル配置・必須シンボル＆シグネチャ・層別禁止 import・機能間 import・`go.mod` 許可外モジュールを検査し、違反があればファイル名・行番号・ルール ID・修正指示を出力して非ゼロ終了する。
7. **CLI 運用（`rikki version` / `rikki help` / `rikki update`）**: ビルドバージョン確認、サブコマンド別ヘルプ表示、GitHub Releases からの SHA-256 検証付き自己更新を提供する。

## 3. スコープ定義

| 区分 | 項目 | 内容・仕様 |
| :---- | :---- | :---- |
| **In-Scope** | CLI サブコマンド（10 種） | `new`, `init`, `add`, `bind`, `check`, `list`, `doctor`, `version`, `help`, `update` を単一バイナリ（`cmd/rikki`）で提供 |
| | DB モード対応（4 種） | `postgres`（デフォルト、`sqlc` + `pgx/v5`）, `sqlite`（`sqlc` + `modernc.org/sqlite`）, `spanner`（`cloud.google.com/go/spanner`）, `mongo`（`go.mongodb.org/mongo-driver/v2`） |
| | ルーターモード対応（2 種） | `chi`（新規作成時デフォルト、`github.com/go-chi/chi/v5`）, `std`（標準 `net/http.ServeMux`、既存 `rikki.json` 省略時の後方互換既定） |
| | 生成される `pkg/rikki` | DB モード別テンプレートから生成される自己完結コア（`JSONHandler` / `Validator` / `RunInTx` / `Error` / `rikki_test.go`） |
| | 生成される `arch_test.go` | `go test ./...` で自動実行される標準ライブラリのみの AST 規約検証テスト |
| | リリース・CI 基盤 | GoReleaser v2 によるマルチプラットフォーム配布（Linux / macOS / Windows × amd64 / arm64）、GitHub Actions によるテスト＆タグリリース、`go install github.com/withnic/rikki/cmd/rikki@latest` |
| | 対象環境 | Go 1.23+、Linux / WSL2 / macOS / Windows (PowerShell)、改行コード LF 統一・OS パス区切り非依存 |
| **Out-of-Scope** | 外部 CLI / 外部依存 | `rikki` CLI 本体への外部 Go モジュール追加（標準ライブラリのみで完結させる） |
| | `chi` 以外のルーター | Gin / Echo / Fiber 等の他サードパーティルーター対応 |
| | DB マイグレーション・ORM | マイグレーション実行機能、ORM 生成、実 DB サーバーへの接続テスト自動化 |
| | 既存プロジェクトの自動リファクタ | `rikki` 規約外で書かれた既存 Go コードの自動変換・自動修正（`--fix`）やルーター間自動変換 |
| | 認証・認可・OpenAPI 自動生成 | JWT/OAuth ミドルウェアや Swagger/OpenAPI スキーマ生成は対象外 |

## 4. 非機能要件・受け入れ基準

* **性能**:
  * `rikki check` / `rikki bind` / `rikki list` は数十機能規模のプロジェクトで 1 秒以内に完了すること。
  * 自動テストは外部ネットワーク・実時間待機（`time.Sleep` 等）に依存せず、全体が数秒以内で完結すること。
* **安全性・セキュリティ**:
  * `<project_name>`・`<feature_name>`・`rikki.json` のパス項目を厳格に検証し、パストラバーサル（`..`）・絶対パス注入・シンボリックリンクによるプロジェクトルート外脱出を禁止する。
  * `rikki doctor` の外部コマンド実行はシェルを介さず固定バイナリ名・タイムアウト付き（`exec.CommandContext`）で行う。
  * `rikki update` の外部通信は HTTPS かつ GitHub 公式ホストのみ許可し（リダイレクト先含む）、サイズ上限・`checksums.txt` による SHA-256 検証・Zip Slip 防止・置換失敗時のロールバックを標準搭載する。
  * 生成する `pkg/rikki` の `JSONHandler` はリクエストボディ上限（デフォルト 1 MiB、`http.MaxBytesReader`）・未知フィールド拒否・`Internal` エラー詳細のマスキング（`log/slog` 出力＋クライアントへは汎用メッセージ返却）を標準搭載する。
* **配布・実行形態**:
  * モジュールパスは `github.com/withnic/rikki` とし、`go install github.com/withnic/rikki/cmd/rikki@latest` または GoReleaser による GitHub Releases 単一バイナリとして配布する。
  * 生成プロジェクトは `rikki` モジュール自体に依存せず、`pkg/rikki/` をプロジェクト内に自己完結して保持する。
* **完了条件（受け入れ基準）**:
  - [ ] `cmd/rikki` が外部依存ゼロ（Go 標準ライブラリのみ）でビルドでき、`new` / `init` / `add` / `bind` / `check` / `list` / `doctor` の全 7 サブコマンドが動作すること。
  - [ ] `postgres`（デフォルト）・`sqlite`・`spanner`・`mongo` の全 4 モードで `rikki new`（および空ディレクトリでの `rikki init`）→ `rikki add create_user` → `rikki bind` → `rikki check` → `rikki list` が正常終了し、DB モード別の `pkg/rikki/tx.go` と `infra.go` が生成されること。
  - [ ] 生成プロジェクトの `pkg/rikki`（HTTP ハンドラ・エラー型・`database/sql` Tx 制御）および `arch_test.go` が自動テストで動作検証されていること。
  - [ ] `core.go` への `net/http` 等の禁止 import、許可外ファイル配置、必須シンボル欠落、機能間 import、`go.mod` 許可外モジュール追加のいずれでも、`rikki check` および `arch_test.go` が違反箇所・理由・修正指示を出力して失敗すること。
  - [ ] Linux / WSL2 と Windows のパス区切り差異に依存しない実装とテストが通ること。
  - [ ] `rikki` 自身の `internal/archtest/arch_test.go` および `go vet ./...` / `go test ./...` がすべて通過すること。
