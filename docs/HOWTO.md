# rikki HOWTO（使い方・実践ガイド）

このドキュメントでは、`rikki` を使った Go バックエンドプロジェクトの作成から、機能追加・DB 接続・アーキテクチャ検証・AI エージェントとの併用ワークフローまでを順を追って説明します。

---

## 目次

1. [事前準備（ビルド）](#1-事前準備ビルド)
2. [プロジェクトを作成・初期化する（`rikki new` / `rikki init`）](#2-プロジェクトを作成初期化するrikki-new--rikki-init)
3. [環境を診断する（`rikki doctor`）](#3-環境を診断するrikki-doctor)
4. [機能を追加して実装する（`rikki add`）](#4-機能を追加して実装するrikki-add)
5. [自動配線と機能一覧（`rikki bind` / `rikki list`）](#5-自動配線と機能一覧rikki-bind--rikki-list)
6. [アーキテクチャ規約を検証する（`rikki check` / `go test`）](#6-アーキテクチャ規約を検証するrikki-check--go-test)
7. [DB モード別の運用ポイント](#7-db-モード別の運用ポイント)
8. [エラーハンドリング（`pkg/rikki`）](#8-エラーハンドリングpkgrikki)
9. [サーバーの起動と動作確認](#9-サーバーの起動と動作確認)
10. [AI エージェントとの併用ワークフロー](#10-ai-エージェントとの併用ワークフロー)
11. [トラブルシューティング・FAQ](#11-トラブルシューティングfaq)

---

## 1. 事前準備（ビルド）

`rikki` リポジトリのルートでビルドします（Go 1.23+ のみ、外部依存は不要です）。

```bash
# Linux / WSL2 / macOS
go build -o rikki ./cmd/rikki

# PATH の通った場所へ配置する場合
go install ./cmd/rikki
```

Windows (PowerShell):

```powershell
go build -o rikki.exe .\cmd\rikki
```

---

## 2. プロジェクトを作成・初期化する（`rikki new` / `rikki init`）

新規ディレクトリを作る場合は **`rikki new`**、既存の空ディレクトリ（`git init` 直後など `.git` のみ含むディレクトリも可）を初期化する場合は **`rikki init`** を使用します。

### A. 新規ディレクトリを作成する場合（`rikki new`）

```bash
rikki new <project_name> [--db postgres|sqlite|spanner|mongo] [--module <go_module_path>]
```

フラグは `<project_name>` の前後どちらにも指定できます。

```bash
# 例 1: デフォルト（postgres モード、モジュール名は myapp）
rikki new myapp

# 例 2: sqlite モード＋モジュールパス明示
rikki new myapp --db sqlite --module example.com/myapp

# 例 3: Cloud Spanner モード
rikki new billing_api --db spanner --module example.com/billing_api

# 例 4: MongoDB モード
rikki new catalog_api --db mongo --module example.com/catalog_api
```

### B. 既存の空ディレクトリを初期化する場合（`rikki init`）

```bash
mkdir myapp && cd myapp
git init
rikki init --db sqlite --module example.com/myapp
```

* `--module` を省略した場合はカレントディレクトリ名がモジュールパスとして使われます。
* カレントディレクトリに `.git` 以外のファイル・ディレクトリが 1 つでも存在する場合は、既存ファイルを保護するためエラー終了します。

### 命名規則の注意点

* `<project_name>`: 英数字で始まり、英数字・`.`・`-`・`_` のみ（最大 64 文字、`..` 禁止）。`rikki new` では既存ディレクトリを上書きせずエラー終了します。
* `--module`: `/` 区切りの有効な Go モジュールパスを指定します（`rikki new` で省略時は `<project_name>`、`rikki init` で省略時はカレントディレクトリ名を使用）。

### 生成されるディレクトリ構成

```text
myapp/
├── AGENTS.md                  # AI 行動規範（CLAUDE.md / GEMINI.md をハードリンク作成）
├── CLAUDE.md
├── GEMINI.md
├── arch_test.go               # go test ./... で実行される AST 規約検査テスト
├── go.mod                     # 選択 DB モードの公式ドライバのみ require
├── rikki.json                 # DB モード・モジュール・許可モジュール設定
├── sqlc.yaml                  # postgres / sqlite モード時のみ生成
├── cmd/
│   └── server/
│       └── main.go            # slog / DB 初期化・internal.NewMux 呼び出し・Graceful Shutdown
├── internal/
│   ├── bind_gen.go            # rikki bind が自動生成する DI・ルーティング配線
│   └── db/                    # DB モード別の初期化・最小スタブ（sqlc 実行前でもビルド可）
└── pkg/
    └── rikki/                 # 自己完結コア（error.go / handler.go / tx.go / rikki_test.go）
```

---

## 3. 環境を診断する（`rikki doctor`）

作成したプロジェクトディレクトリ内で `rikki doctor` を実行すると、`rikki.json` の `db_mode` に応じて Go 1.23.0 以上および必須ツールが揃っているか診断します。

```bash
cd myapp
rikki doctor
```

出力例（`sqlite` モードで `sqlc` 導入済みの場合）:

```text
OS/Arch: linux/amd64
DB mode: sqlite
[OK] go: go1.24.1
[OK] sqlc: v1.28.0
```

出力例（プロジェクト外で実行した場合、`postgres` 既定にフォールバックして診断されます）:

```text
OS/Arch: linux/amd64
DB mode: postgres
[WARN] rikki.json: rikki.json not found; using postgres defaults
[OK] go: go1.24.1
[OK] sqlc: v1.28.0
```

* `postgres` / `sqlite` モードでは `sqlc` が必須（未導入だと `[FAIL] sqlc` で終了コード `1`）、`spanner` / `mongo` モードでは不要（`[OK] sqlc: not required for ...`）です。
* ※`postgres` / `sqlite` でも初期スタブ（`internal/db/db.go`）が生成されているため、`sqlc` 未導入の段階でも `add` → `bind` → `check` → `list` → `go test -run TestArchitecture .` の試用自体は可能です。

---

## 4. 機能を追加して実装する（`rikki add`）

プロジェクトルート配下で `rikki add <feature_name>` を実行します。

```bash
cd myapp
rikki add create_user
```

* `<feature_name>` は厳格な `snake_case`（小文字英字始まり、英小文字・数字・単一 `_` のみ、Go 予約語や `init` / `main` / `internal` / `testdata` は不可）です。
* `internal/features/create_user/` 配下に**固定 4 ファイル**が生成されます。サブディレクトリや追加の `.go` ファイルは規約（`ARCH001`）で禁止されています。

### 各ファイルの責務と実装手順

#### ① `core.go`（Core 層: 純粋ビジネスロジック）

I/O や HTTP・DB 実装を一切知らず、`Repository` インターフェース越しに直列ロジックを記述します。

```go
package create_user

import (
	"context"
	"strings"

	"example.com/myapp/pkg/rikki"
)

type Repository interface {
	InsertUser(ctx context.Context, name string) (string, error)
}

type Input struct {
	Name string
}

type Output struct {
	ID   string
	Name string
}

func Execute(ctx context.Context, repo Repository, in Input) (Output, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Output{}, rikki.NewInvalidArgument("name is required")
	}
	id, err := repo.InsertUser(ctx, name)
	if err != nil {
		return Output{}, err
	}
	return Output{ID: id, Name: name}, nil
}
```

> **注意（`ARCH003`）**: `core.go` では `net/http`, `net`, `encoding/json`, `database/sql`, `<module>/internal/db`, 各種 DB ドライバ/ORM, `os`, `os/exec`, `io/fs`, `path/filepath` の import が禁止されています。

#### ② `handler.go`（Presentation 層: HTTP 入出力とバリデーション）

`RoutePattern`・`UseCase`・`Handle` の固定シグネチャを維持し、`rikki.JSONHandler` に接続します。

```go
package create_user

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"example.com/myapp/pkg/rikki"
)

const RoutePattern = "POST /api/v1/create_user"

type UseCase func(ctx context.Context, in Input) (Output, error)

type Request struct {
	Name string `json:"name"`
}

func (r Request) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name is required")
	}
	return nil
}

type Response struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func Handle(uc UseCase) http.HandlerFunc {
	return rikki.JSONHandler(func(ctx context.Context, req Request) (Response, error) {
		out, err := uc(ctx, Input{Name: req.Name})
		if err != nil {
			return Response{}, err
		}
		return Response{ID: out.ID, Name: out.Name}, nil
	})
}
```

`rikki.JSONHandler` が以下を自動で処理します:
* リクエストボディ上限 1 MiB 制限（超過時は `413 Request Entity Too Large`）
* JSON デコード時の未知フィールド拒否・末尾ゴミトークン拒否（`400 INVALID_ARGUMENT`）
* `Validate() error` 実装時の自動呼び出し（失敗時は `400 INVALID_ARGUMENT`）
* `*rikki.Error` に応じた HTTP ステータス変換と JSON レスポンス返却

#### ③ `infra.go`（Infra 層: DB アクセス実装）

`NewRepository(...) Repository` のシグネチャは選択した `db_mode` に合わせて生成されます。業務判断は書かず、永続化のみを担当します。

```go
package create_user

import (
	"context"

	"example.com/myapp/internal/db"
)

type repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) Repository {
	return &repository{q: q}
}

func (r *repository) InsertUser(ctx context.Context, name string) (string, error) {
	// sqlc で生成したクエリメソッド等を呼び出す
	return "usr_001", nil
}
```

#### ④ `feature_test.go`（単体テスト）

`Repository` の軽量スタブと `net/http/httptest` を使い、実 DB や外部ネットワークなしで `Execute` と `Handle` を検証します。

```bash
go test ./internal/features/create_user/...
```

---

## 5. 自動配線と機能一覧（`rikki bind` / `rikki list`）

### 自動配線（`rikki bind`）

Feature を追加したり `RoutePattern` を変更したら、必ず `rikki bind` を実行します。

```bash
rikki bind
```

出力例:

```text
Bound 1 features in internal/bind_gen.go
```

* `internal/features/*` を AST 解析し、Feature 名昇順で `internal/bind_gen.go`（`func NewMux(...) *http.ServeMux`）を決定的に上書き再生成します。
* `RoutePattern` の欠落・形式不正・他 Feature との重複/競合がある場合は `internal/bind_gen.go` を壊さずエラー終了（終了コード `1`）します。
* `internal/bind_gen.go` は手動編集せず、常に `rikki bind` で更新してください。

### 機能一覧の確認（`rikki list`）

```bash
rikki list
```

出力例:

```text
create_user
  RoutePattern: POST /api/v1/create_user
  Input: Name string
  Output: ID string, Name string
```

各 Feature のソースをすべて開かなくてもエンドポイントと入出力型を一望できるため、開発者や AI エージェントがコンテキストを把握する起点として便利です。

---

## 6. アーキテクチャ規約を検証する（`rikki check` / `go test`）

### `rikki check` の実行

```bash
rikki check
```

違反がなければ標準出力に `Architecture check passed.` と表示され終了コード `0` を返します。

違反がある場合は、ファイルパス・行番号・ルール ID の昇順で標準エラーへ出力し終了コード `1` を返します:

```text
internal/features/create_user/core.go:5: [ARCH003] forbidden import "net/http" — Move this dependency to handler.go or infra.go and pass plain data into Core.
```

### `go test`（`arch_test.go`）での検証

生成プロジェクト直下の `arch_test.go` でも同じ `ARCH001`〜`ARCH005` が自動実行されます。

```bash
# アーキテクチャ検査のみ高速に実行
go test -run TestArchitecture .

# プロジェクト全体のテストを実行
go test ./...
```

### よくある違反と対処法

| ルール ID | よくある原因 | 対処法 |
| :--- | :--- | :--- |
| `ARCH001` | Feature フォルダ内に `helper.go` 等を追加した／サブディレクトリを作った | 固定 4 ファイル（`handler.go` / `core.go` / `infra.go` / `feature_test.go`）に整理する |
| `ARCH002` | `Execute` や `Handle` の引数・戻り値型を変更した、`RoutePattern` にメソッド名がない | 規定シグネチャと `"METHOD /path"` 形式（例: `"POST /api/v1/users"`）に戻す |
| `ARCH003` | `core.go` で `net/http` / `encoding/json` / `internal/db` を import した | HTTP・JSON 変換は `handler.go`、DB 操作は `infra.go` へ移し、Core には純粋なデータ型とインターフェースのみ渡す |
| `ARCH004` | `internal/features/A` から `internal/features/B` を import した | Feature 間の直接参照を止め、共通データは DB / インターフェース経由にする |
| `ARCH005` | `go.mod` に未登録の外部ライブラリを追加した／別 DB ドライバを混入した | 不要なら削除。必要な正規依存なら `rikki.json` の `allowed_modules` にモジュールパスを明示追加する |

---

## 7. DB モード別の運用ポイント

### `postgres` / `sqlite`（`sqlc` 併用）

1. `internal/db/schema.sql` と `internal/db/query.sql` を編集します。
2. `sqlc generate` を実行すると、`sqlc.yaml` の設定に従って `internal/db/` へ型安全なクエリコードが生成されます。
3. トランザクションが必要な場合は `pkg/rikki` のヘルパーを使用します:
   * `postgres`: `rikki.RunInTx(ctx, pool, fn)` / `tx, ok := rikki.TxFromContext(ctx)`（`pgx.Tx`）
   * `sqlite`: `rikki.RunInTx(ctx, dbConn, fn)` / `tx, ok := rikki.TxFromContext(ctx)`（`*sql.Tx`）
   * `tx` が取得できた場合は `q.WithTx(tx)` でトランザクションに紐づく `*db.Queries` を取得できます。

### `spanner`

* `internal/db/schema.sql` で DDL を管理し、`infra.go` は `*spanner.Client` を受け取ります。
* トランザクションは `rikki.RunInTx(ctx, client, fn)` と `rikki.TxFromContext(ctx)`（`*spanner.ReadWriteTransaction`）を使用します。

### `mongo`

* `infra.go` は `*mongo.Database` を受け取ります。
* トランザクションは `rikki.RunInTx(ctx, client, fn)` と `rikki.TxFromContext(ctx)`（`*mongo.Session`）を使用します。

### 許可モジュール（`allowed_modules`）の追加

`rikki.json` の `allowed_modules` に記載されていない直接 `require` モジュールは `ARCH005` で拒否されます。正当な外部ライブラリを追加する場合は、以下のように `rikki.json` へ追記してから `go get` / `go mod tidy` を実行します。

```json
{
  "version": 1,
  "db_mode": "sqlite",
  "module": "example.com/myapp",
  "features_dir": "internal/features",
  "allowed_modules": [
    "modernc.org/sqlite",
    "github.com/google/uuid"
  ]
}
```

※選択していない他 DB モードの公式ドライバ（`pgx`, `modernc.org/sqlite`, `cloud.google.com/go/spanner`, `mongo-driver`）は `allowed_modules` に書いても混入禁止として `ARCH005` で検出されます。

---

## 8. エラーハンドリング（`pkg/rikki`）

`core.go` や `infra.go` から返すドメインエラーには `pkg/rikki` のコンストラクタを使用します。

| コンストラクタ | `Code` | HTTP ステータス | クライアント返却 `message` |
| :--- | :--- | :---: | :--- |
| `rikki.NewInvalidArgument(msg)` | `INVALID_ARGUMENT` | `400` | `msg` |
| `rikki.NewNotFound(msg)` | `NOT_FOUND` | `404` | `msg` |
| `rikki.NewConflict(msg)` | `CONFLICT` | `409` | `msg` |
| `rikki.NewInternal(msg, cause)` | `INTERNAL` | `500` | `"internal server error"`（詳細は `slog` へ記録） |
| その他の未分類 `error` | `INTERNAL` | `500` | `"internal server error"`（詳細は `slog` へ記録） |

統一エラーレスポンス形式:

```json
{
  "error": {
    "code": "INVALID_ARGUMENT",
    "message": "name is required"
  }
}
```

---

## 9. サーバーの起動と動作確認

依存モジュールを解決してサーバーを起動します（例: `sqlite` モード）。

```bash
go mod tidy
go test ./...

# サーバー起動（既定ポート :8080、SQLite ファイル既定 app.db）
HTTP_ADDR=:8080 DATABASE_URL=app.db go run ./cmd/server
```

別ターミナルからリクエストを送信して確認します:

```bash
curl -sS -X POST http://localhost:8080/api/v1/create_user \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice"}'
```

`Ctrl+C`（`SIGINT` / `SIGTERM`）で最大 10 秒の Graceful Shutdown が実行されます。

---

## 10. AI エージェントとの併用ワークフロー

`rikki new` / `rikki init` で生成されたプロジェクトには、`AGENTS.md`（およびハードリンクの `CLAUDE.md` / `GEMINI.md`）が同梱されます。AI エージェントへ機能開発を依頼する際は、以下のループを回すのが最も安定します。

1. **現状把握**: `rikki list` で既存エンドポイントと入出力を確認する。
2. **雛形生成**: `rikki add <feature_name>` で固定 4 ファイルを作成する。
3. **実装**: `core.go` → `handler.go` → `infra.go` → `feature_test.go` を実装する。
4. **自動配線**: `rikki bind` で `internal/bind_gen.go` を更新する。
5. **機械検証（自己修復ループ）**:
   ```bash
   rikki check && go vet ./... && go test ./...
   ```
   違反があれば `rikki check` のエラー行と修正指示（`Hint`）をそのまま修正に反映します。

---

## 11. トラブルシューティング・FAQ

### Q1. `rikki new` / `rikki init` 時にハードリンク作成の警告が出た

Windows の権限設定やハードリンク非対応のファイルシステムでは、`CLAUDE.md` / `GEMINI.md` をハードリンクではなく通常コピーへ自動フォールバックし、警告を表示します。動作上の問題はありませんが、`AGENTS.md` を編集した際は `CLAUDE.md` / `GEMINI.md` も合わせて更新してください。

### Q2. `rikki bind` で `RoutePattern` のエラーが出る

`handler.go` の `const RoutePattern` が以下の条件を満たしているか確認してください:
* 文字列リテラル定数であること（式や変数参照は不可）
* 先頭が許可された HTTP メソッド（`GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`）＋空白＋`/` 始まりのパスであること
* 他の Feature と同じパターン、または `http.ServeMux` 上で競合するパターンになっていないこと

### Q3. `rikki check` や `rikki add` で `rikki.json` が見つからないエラーが出る

`rikki` はカレントディレクトリから上位ディレクトリに向かって `rikki.json` を探索します。`rikki new` / `rikki init` で作成したプロジェクト配下のディレクトリへ `cd` してから実行してください。

### Q4. 終了コードが `2` になる

サブコマンド名やフラグの指定ミス、必須引数の不足です。`stderr` に表示される `Usage:` を確認してください。
* `0`: 正常終了
* `1`: 実行エラー・規約違反・診断失敗
* `2`: CLI 引数・フラグ不正
