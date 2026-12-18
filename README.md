![rikki（律機）](./docs/assets/rikki.jpg)
# rikki

AI エージェントと人間の双方が迷わず読み書きでき、制御フローを上から下へ一目で追える **「直列パイプライン＋3層レイヤード（Vertical Slice）」** を強制する、超軽量・オピニオネイテッドな Go 製プロジェクト基盤およびスキャフォールド CLI です。

`rikki` CLI 本体は **Go 1.23+ の標準ライブラリのみ（外部依存ゼロ）** で構成され、単一バイナリとして動作します。

詳しい実践ガイド・チュートリアルは **[docs/HOWTO.md](docs/HOWTO.md)** を参照してください。

---

## 主な特徴

* **Vertical Slice × 固定 4 ファイル構成**: 機能追加（`rikki add`）ごとに `internal/features/<feature_name>/` 配下へ `handler.go` / `core.go` / `infra.go` / `feature_test.go` の 4 ファイルを生成し、責務の境界を固定します。
* **機械的なアーキテクチャ検証**: `rikki check` と生成される `arch_test.go`（`go test ./...`）が Go の AST 解析で `ARCH001`〜`ARCH005` を検査し、違反箇所・ルール ID・修正指示を出力します。
* **決定的な自動配線**: `rikki bind` が全 Feature を AST 解析し、DI と HTTP ルーティングをまとめた `internal/bind_gen.go` を `gofmt` 済みで再生成します。
* **AI 向け最小トークン一覧**: `rikki list` で全機能の `RoutePattern` と `Input` / `Output` フィールドを一覧出力し、AI がコード全体を読まずに全体像を把握できます。
* **4 種の DB モードに対応**: `postgres`（デフォルト）/ `sqlite` / `spanner` / `mongo` に対応し、モード別のトランザクション制御・リポジトリ・設定ファイルを生成します。
* **自己完結コア `pkg/rikki`**: 生成プロジェクトは `rikki` モジュール自体に依存せず、`pkg/rikki/`（HTTP JSON ハンドラ・エラー型・トランザクション制御・単体テスト）をプロジェクト内に保持します。

---

## 動作要件

* **Go**: 1.23.0 以上
* **OS**: Linux / WSL2 / macOS / Windows (PowerShell)
* **sqlc**: `postgres` または `sqlite` モードでは必須（`sqlc generate` によるクエリコード生成および `rikki doctor` の診断対象）。`spanner` / `mongo` モードでは不要です。
  * ※`rikki new` / `rikki init` は初期スタブ（`internal/db/db.go`）を同梱するため、`sqlc` 未導入でも `add`〜`go test -run TestArchitecture .` の試用までは動作します。

---

## インストール

`go install` で最新版をインストールします。

```bash
go install github.com/withnic/rikki/cmd/rikki@latest
rikki --help
```

`rikki` が見つからない場合は、`go env GOBIN` で表示されるディレクトリを `PATH` に追加してください。出力が空の場合は、`go env GOPATH` で表示されるディレクトリ直下の `bin` を追加します。

---

## バイナリ配布とアップデート

[GitHub Releases](https://github.com/withnic/rikki/releases) で安定版が公開されたら、OS と CPU に合うファイルをダウンロードできます。Linux と macOS（`darwin`）は `.tar.gz`、Windows は `.zip` で、各 OS の `amd64` と `arm64` に対応します。展開した `rikki`（Windows は `rikki.exe`）を `PATH` の通ったディレクトリに置いてください。

```bash
rikki version         # 現在のバージョンとビルド情報を表示
rikki update --check  # 更新の有無だけ確認
rikki update          # 新しい安定版があれば更新
```

`rikki update` は GitHub Releases の `checksums.txt` と照合して SHA-256 を検証し、実行中のバイナリを置き換えます。初回の安定版公開までは、上記の `go install` を再実行して更新してください。

---

## クイックスタート

```bash
# 1. 新規プロジェクトを作成（例: sqlite モード）
#    ※既存の空ディレクトリ（.git のみ可）を初期化する場合は `rikki init --db sqlite --module example.com/myapp`
rikki new myapp --db sqlite --module example.com/myapp
cd myapp

# 2. 環境確認（選択した DB モードに応じて Go 1.23+ や sqlc を診断）
#    ※postgres/sqlite モードでは sqlc がないと FAIL になりますが、初期スタブにより下記 3〜7 の試用は続行できます
rikki doctor

# 3. 機能（Vertical Slice）を追加
rikki add create_user

# 4. DI と HTTP ルーティングを自動配線（internal/bind_gen.go を更新）
rikki bind

# 5. アーキテクチャ規約を検証
rikki check

# 6. 機能一覧を確認
rikki list

# 7. アーキテクチャテストを実行（外部ネットワーク不要）
go test -run TestArchitecture .
```

依存モジュールを取得してサーバーを起動・全テストを実行する手順は [docs/HOWTO.md](docs/HOWTO.md) を参照してください。

---

## サブコマンド一覧

| コマンド | 構文 | 概要 |
| :--- | :--- | :--- |
| `new` | `rikki new <project_name> [--db mode] [--module path]` | `<project_name>` ディレクトリを新規作成し、プロジェクト基盤一式を生成 |
| `init` | `rikki init [--db mode] [--module path]` | 既存の空ディレクトリ（`.git` のみ許容）をプロジェクトとして初期化 |
| `add` | `rikki add <feature_name>` | `internal/features/<feature_name>/` に固定 4 ファイルを生成 |
| `bind` | `rikki bind` | 全 Feature を AST 解析し `internal/bind_gen.go`（`NewMux`）を再生成 |
| `check` | `rikki check` | `ARCH001`〜`ARCH005` の規約違反を検査して報告 |
| `list` | `rikki list` | Feature 名昇順で `RoutePattern` と `Input` / `Output` 構造体フィールドを一覧出力 |
| `doctor` | `rikki doctor` | Go バージョン（1.23+）・DB モード別必須ツール・OS/Arch を診断 |
| `version` | `rikki version` | バージョン、コミット、ビルド日時、Go バージョン、OS/Arch を表示 |
| `help` | `rikki help [command]` | CLI 全体または指定したコマンドのヘルプを表示 |
| `update` | `rikki update [--check]` | 最新の安定版に更新。`--check` は更新の有無だけを確認 |

グローバルフラグ `-h` / `--help` でヘルプを、`-v` / `--version` でバージョン情報を表示できます。例として、`rikki help update` で更新方法を確認できます。

### 終了コード

| コード | 意味 |
| :---: | :--- |
| `0` | 正常終了（`check` で違反 0 件、`doctor` で必須要件充足） |
| `1` | 実行エラー・検証失敗（バリデーション失敗、既存ファイル衝突、AST 解析失敗、`check` 違反、`doctor` 要件不足など） |
| `2` | CLI 引数・フラグ不正（Usage を `stderr` へ出力） |

---

## 対応 DB モード

| `--db` | デフォルト許可ドライバ（`allowed_modules`） | `sqlc` | 主な環境変数（生成サーバー） |
| :--- | :--- | :---: | :--- |
| `postgres`（既定） | `github.com/jackc/pgx/v5` | 必須 | `DATABASE_URL`, `HTTP_ADDR` |
| `sqlite` | `modernc.org/sqlite` | 必須 | `DATABASE_URL`（既定: `app.db`）, `HTTP_ADDR` |
| `spanner` | `cloud.google.com/go/spanner` | 不要 | `SPANNER_DATABASE`, `HTTP_ADDR` |
| `mongo` | `go.mongodb.org/mongo-driver/v2` | 不要 | `MONGODB_URI`, `MONGODB_DATABASE`（既定: `app`）, `HTTP_ADDR` |

---

## アーキテクチャ検査ルール（`ARCH001`〜`ARCH005`）

`rikki check` と生成プロジェクト直下の `arch_test.go` は、同じ 5 つのルールで規約違反を検知します。

| ルール ID | 検査内容 |
| :--- | :--- |
| `ARCH001` | Feature 名の `snake_case` 制約、サブディレクトリ禁止、固定 4 ファイル（`handler.go` / `core.go` / `infra.go` / `feature_test.go`）過不足チェック |
| `ARCH002` | 必須シンボル・シグネチャの検証（`RoutePattern`, `UseCase`, `Handle`, `Repository`, `Input`, `Output`, `Execute`, `NewRepository`） |
| `ARCH003` | 層別禁止 import 検査（`core.go` への HTTP / DB / OS / JSON 依存禁止、`handler.go` への DB 直接依存禁止） |
| `ARCH004` | 他 Feature パッケージへの直接 import 禁止 |
| `ARCH005` | `go.mod` の直接依存が `rikki.json` の `allowed_modules` に含まれること、および非選択 DB ドライバの混入禁止 |

### 生成アプリのレイヤー検査

`rikki new` と `rikki init` は Makefile と拡張可能な検査ルールを生成します。
Make と [ast-grep CLI](https://ast-grep.github.io/guide/quick-start.html) を用意し、アプリのルートで実行します。

```bash
go mod tidy        # 初回の依存解決
make check         # ast-grep と全 Go テスト
make check-layers  # ast-grep と型による依存検査だけを実行
```

- `make check-ast` は `rules/ast-grep/*.yml` で Handler の repository 直接 import、Handler・Core の DB 依存、Core の HTTP・JSON・OS 依存を検査します。
- `make check-types` は `go/types` で同一機能内の参照先の定義ファイルを特定します。標準では層をまたぐ参照を Handler → Core と Infra → Core に限定し、Handler からの `NewRepository` 呼び出しも検出します。
- ファイルと層の対応は `rules/architecture/layers.yml`、許可先は依存元ごとの `*.rule.yml` で管理します。独自検査は `*_test.go` で追加できます。生成先の `rules/README.md` に実装例があります。

`rikki check` とルートの `arch_test.go` は従来の ARCH001〜005 を検査します。追加ルールの実行には上記の Make ターゲットを使います。

---

## ドキュメント

* **実践ガイド / HOWTO**: [docs/HOWTO.md](docs/HOWTO.md)
* **設計ドキュメント**:
  * [docs/design/01_project_overview.md](docs/design/01_project_overview.md) — プロジェクト概要・スコープ・受け入れ基準
  * [docs/design/02_data_modeling.md](docs/design/02_data_modeling.md) — データ設計・`rikki.json`・ルール仕様・終了コード
  * [docs/design/03_architecture.md](docs/design/03_architecture.md) — 全体構成・セキュリティ境界・設計判断
  * [docs/design/04_architecture_rules.md](docs/design/04_architecture_rules.md) — 共通アーキテクチャ規約

---

## `rikki` 本体の開発コマンド

このリポジトリ自体を修正・検証するときは以下の標準コマンドを使用します。

```bash
gofmt -s -w .
go vet ./...
go test ./...
go build ./...
```

`internal/features/check` の規約ルールを変更したときは、生成プロジェクト用 `arch_test.go` テンプレートも再生成します:

```bash
go generate ./cmd/archgen
```
