# 02_data_modeling — rikki

> 記入ガイド: 常に最新のデータ設計・ドメイン用語・永続化仕様を保つ正本。開発中に判明したドメインルールや制約もここへ追記して育てる。

## 1. ドメイン用語・ビジネスルール

| 用語 | 意味・制約 |
| :---- | :---- |
| **DB モード (`db_mode`)** | 生成プロジェクトが採用する単一の DB アクセス方式。`postgres`（デフォルト）/ `sqlite` / `spanner` / `mongo` の 4 値のみ許可。混在は禁止。 |
| **ルーターモード (`router`)** | 生成プロジェクトが採用する HTTP ルーター。`chi`（新規作成時デフォルト、`github.com/go-chi/chi/v5`）/ `std`（標準 `net/http.ServeMux`）の 2 値のみ許可。既存 `rikki.json` で省略された場合は後方互換のため `std` として扱う。 |
| **Feature（機能）** | `internal/features/<feature_name>/` の 1 パッケージで完結する Vertical Slice。パッケージ名・ディレクトリ名は厳格な `snake_case`。 |
| **固定 4 ファイル** | 各 Feature ディレクトリ内に許可される `.go` ファイルは `handler.go` / `core.go` / `infra.go` / `feature_test.go` の 4 つのみ。サブディレクトリ作成は禁止。 |
| **RoutePattern** | `handler.go` の定数 `const RoutePattern = "<METHOD> /..."`（例: `POST /api/v1/create_user`、`GET /api/v1/users/{id}`）。`std` は Go 1.22+ `net/http` パターン形式、`chi` は chi パス構文（`{id:[0-9]+}` 等を含む）を検証する。全 Feature 間で重複・競合禁止。 |
| **UseCase** | `handler.go` で定義する関数型 `type UseCase func(ctx context.Context, in Input) (Output, error)`。`internal/bind_gen.go` が `Repository` を束縛したクロージャで `Execute` と接続する。 |
| **Bind (`internal/bind_gen.go`)** | `rikki bind` が自動生成する DI・ルーティング配線ファイル（`package internal`）。`std` では `NewMux(...) *http.ServeMux`、`chi` では `RegisterRoutes(r chi.Router, ...)` と `NewMux(..., middlewares ...func(http.Handler) http.Handler) chi.Router` を提供し、Feature 名昇順で決定的に出力する。 |
| **許可モジュール (`allowed_modules`)** | `rikki.json` で許可する外部 Go モジュールパスの一覧。`go.mod` の直接 `require`（`// indirect` 以外）はすべて本一覧に含まれていなければならない。 |
| **Violation（規約違反）** | `rikki check` および `arch_test.go` が報告する単一の違反レコード。`File` / `Line` / `Rule` / `Message` / `Hint` を持つ。 |

## 2. エンティティ・永続化設計（ファイル仕様）

`rikki` CLI はローカルファイルのみを扱い、独自データベースは持たない。

### 2.1 `rikki.json`（プロジェクト設定・許可リスト）

プロジェクトルート直下に配置する UTF-8 / LF の JSON ファイル。

```json
{
  "version": 1,
  "db_mode": "postgres",
  "router": "chi",
  "module": "example.com/myapp",
  "features_dir": "internal/features",
  "allowed_modules": [
    "github.com/jackc/pgx/v5",
    "github.com/go-chi/chi/v5"
  ]
}
```

| フィールド | 型 | 必須 | 説明・制約 |
| :---- | :---- | :---- | :---- |
| `version` | `int` | 必須 | スキーマバージョン。現在は `1` のみ受理。 |
| `db_mode` | `string` | 必須 | `"postgres"` / `"sqlite"` / `"spanner"` / `"mongo"` のいずれか。 |
| `router` | `string` | 任意 | `"chi"` / `"std"` のいずれか。`rikki new` / `rikki init` 生成時は既定 `"chi"` を明示出力。既存 `rikki.json` で省略時は後方互換のため `"std"` として扱う。 |
| `module` | `string` | 必須 | 生成プロジェクトの Go モジュールパス（`go.mod` の `module` 行と一致）。 |
| `features_dir` | `string` | 任意 | Feature 親ディレクトリの相対パス。省略時は `"internal/features"`。`/` 区切りのクリーンな相対パスのみ許可。 |
| `allowed_modules` | `[]string` | 必須 | 直接 `require` を許可する外部 Go モジュールパスの配列。`router: "chi"` 選択時は `"github.com/go-chi/chi/v5"` がデフォルトで含まれる。 |

### 2.2 DB モード別マッピング（固定テーブル）

生成時は下表のドライバに加え、依存ルール YAML の読み込み用に `go.yaml.in/yaml/v3` を `go.mod` と `allowed_modules` に含める。

| `db_mode` | デフォルト `allowed_modules` | `pkg/rikki.RunInTx` 第 2 引数 | `TxFromContext` 戻り値 | `infra.go` `NewRepository` 引数 | `doctor` 追加ツール |
| :---- | :---- | :---- | :---- | :---- | :---- |
| `postgres` | `["github.com/jackc/pgx/v5"]` | `*pgxpool.Pool` | `(pgx.Tx, bool)` | `q *db.Queries` | `sqlc` |
| `sqlite` | `["modernc.org/sqlite"]` | `*sql.DB` | `(*sql.Tx, bool)` | `q *db.Queries` | `sqlc` |
| `spanner` | `["cloud.google.com/go/spanner"]` | `*spanner.Client` | `(*spanner.ReadWriteTransaction, bool)` | `client *spanner.Client` | なし |
| `mongo` | `["go.mongodb.org/mongo-driver/v2"]` | `*mongo.Client` | `(*mongo.Session, bool)`（`mongo.SessionFromContext` 経由） | `database *mongo.Database` | なし |

> **注記（`postgres` / `sqlite` の初期スタブ）**: `sqlc generate` 実行前でもコンパイル・`rikki check` が通るよう、`rikki init` 時に `internal/db/db.go`（`DBTX`・`Queries`・`New`・`WithTx`）・`internal/db/schema.sql`・`internal/db/query.sql`・`sqlc.yaml` を生成する。

### 2.3 生成プロジェクトの `pkg/rikki` ドメインエラー型と HTTP ステータス対応

```go
type Code string

const (
    CodeInvalidArgument Code = "INVALID_ARGUMENT"
    CodeNotFound        Code = "NOT_FOUND"
    CodeConflict        Code = "CONFLICT"
    CodeInternal        Code = "INTERNAL"
)

type Error struct {
    Code    Code
    Message string
    Cause   error // HTTP レスポンスには出力せず log/slog にのみ記録
}
```

| `rikki.Code` | HTTP ステータス | クライアント返却 `message` |
| :---- | :---- | :---- |
| `INVALID_ARGUMENT` | `400 Bad Request` | `err.Message` |
| `NOT_FOUND` | `404 Not Found` | `err.Message` |
| `CONFLICT` | `409 Conflict` | `err.Message` |
| `INTERNAL` / 未分類 `error` | `500 Internal Server Error` | 固定値 `"internal server error"`（内部詳細をマスクし `slog.ErrorContext` へ記録） |
| ボディ上限超過（> 1 MiB） | `413 Request Entity Too Large` | 固定値 `"request body too large"` |

統一エラー JSON 形式:
```json
{
  "error": {
    "code": "INVALID_ARGUMENT",
    "message": "name is required"
  }
}
```

### 2.4 生成プロジェクトの Feature 固定シグネチャ

* **`handler.go`**:
  * `const RoutePattern = "POST /api/v1/<feature_name>"`
  * `type UseCase func(ctx context.Context, in Input) (Output, error)`
  * `func Handle(uc UseCase) http.HandlerFunc`
* **`core.go`**:
  * `type Repository interface { ... }`
  * `type Input struct { ... }`
  * `type Output struct { ... }`
  * `func Execute(ctx context.Context, repo Repository, in Input) (Output, error)`
* **`infra.go`**:
  * `func NewRepository(<DBモード別引数>) Repository`

### 2.5 アーキテクチャ検査ルール一覧（`rikki check` & `arch_test.go` 共通）

| ルール ID | 検査対象 | 違反条件 |
| :---- | :---- | :---- |
| `ARCH001` | `internal/features/<name>/` | `<name>` が `snake_case` 違反、サブディレクトリ存在、固定 4 ファイル以外の `.go` ファイル存在、または必須 4 ファイルのいずれかが欠落 |
| `ARCH002` | `handler.go` / `core.go` / `infra.go` | 規定の定数・型・関数（`RoutePattern`, `UseCase`, `Handle`, `Repository`, `Input`, `Output`, `Execute`, `NewRepository`）の欠落またはシグネチャ不一致 |
| `ARCH003` | `core.go` / `handler.go` | 層ごとの禁止 import（`core.go`: `database/sql`, `<module>/internal/db`, 各種 DB ドライバ/ORM, `net/http`, `net`, `encoding/json`, `os`, `os/exec`, `io/fs`, `path/filepath`, `github.com/go-chi/chi`（配下含む） / `handler.go`: `database/sql`, `<module>/internal/db`, 各種 DB ドライバ/ORM。`handler.go` での `github.com/go-chi/chi/v5` は許可） |
| `ARCH004` | `internal/features/<A>/*.go` | 他機能 `<module>/internal/features/<B>`（`A != B`）への直接 import |
| `ARCH005` | `go.mod` | `// indirect` 以外の直接 `require` に `rikki.json` の `allowed_modules` 外のモジュールが存在、または非選択 DB モードの公式ドライバ（`pgx`, `modernc.org/sqlite`, `cloud.google.com/go/spanner`, `mongo-driver`）が `go.mod` に混入 |

出力フォーマット（1 行 1 違反、`/` 区切りの相対パス・行番号・ルール ID の昇順で決定的にソート）:
```text
<relative_path>:<line>: [<RULE_ID>] <違反内容> — <修正指示>
```

- 行を特定できる違反には物理行番号を使う。ディレクトリ、欠落ファイル、欠落シンボルは 1 行目として報告する。Go 構文エラーはファイル名と物理行番号を含む解析エラーとして終了コード `1` で報告する。
- `rikki check` は違反と解析エラーを標準エラーに、検査成功メッセージを標準出力に出す。
- `ARCH002` は AST でパッケージレベルの宣言・型・引数・戻り値を比較する。引数名・戻り値名や import の別名は許容する。`RoutePattern` は許可されたメソッド付きの文字列リテラルで、`router: "std"` では `http.ServeMux`、`router: "chi"` では chi 互換のパス構文（`{param}` / `{param:regex}` 等）を満たすこと。
- `ARCH003` は標準ライブラリ（`database/sql` を含む）を完全一致で照合し、DB ドライバ・ORM・`<module>/internal/db`・`github.com/go-chi/chi` は完全一致または `/` 区切りの前方一致で照合する。
- `ARCH004` の Feature パスには設定済みの `features_dir` を使い、他の Feature 配下のパッケージへの import も検知する。
- `ARCH005` は直接依存を許可リストと完全一致で照合し、他 DB モードの公式ドライバはメジャーバージョン接尾辞付きのモジュールも検知する。

## 3. バリデーション・セキュリティ制約

* **許可される入力形式**:
  * `<project_name>`: `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`（`..` を含む名前は禁止）。明示の `--module` がある場合、ディレクトリ名としての OS 固有の制約はディレクトリ作成時に適用される。
  * `--module`: 英数字・`.`・`-`・`_` からなる空でない要素を `/` で区切る。先頭の `-`、連続する `..`、各要素の先頭・末尾の `.` を禁止する。各要素の最初のドットより前が Windows の予約名（`CON`、`PRN`、`AUX`、`NUL`、`COM1`〜`COM9`、`LPT1`〜`LPT9`）に大文字小文字を問わず一致する場合も禁止する。省略時は `<project_name>` に同じ検証を適用する。
  * `<feature_name>`: `^[a-z][a-z0-9_]{0,63}$`（厳格な `snake_case`、連続アンダースコアや末尾アンダースコア不可、Go 言語予約語および `init` / `main` / `internal` / `testdata` 禁止）。
  * `--db`: `postgres` / `sqlite` / `spanner` / `mongo` のみ。
  * `--router`: `chi` / `std` のみ。
  * `RoutePattern`: `"<HTTP_METHOD> /<path>"` 形式（`GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`）。
* **拒否する入力（セキュリティ境界）**:
  * パストラバーサル（`..`、絶対パス、ドライブレター、NUL バイト `\x00`、バックスラッシュ混入）。
  * シンボリックリンクによるプロジェクトルート外への脱出（`filepath.EvalSymlinks` で解決後、ルート配下であることを検証）。
  * `rikki.json` の未知フィールド（`DisallowUnknownFields`）および未対応の `version`・不正な `router`・不正な `features_dir`。
  * `rikki new` 対象ディレクトリが既に存在する場合は上書きせずエラー終了。`rikki init` 対象ディレクトリが空でない場合（`.git` 以外のエントリが存在する場合）も既存ファイルを変更せずエラー終了。`rikki add` 対象 Feature ディレクトリが既に存在する場合も上書きせずエラー終了。
  * `rikki update` における非 HTTPS URL・GitHub 公式以外のホスト（リダイレクト先含む）・SHA-256 不一致・Zip Slip パス・サイズ上限超過。
* **デフォルト値・NULL / 空値の扱い**:
  * `rikki new` / `rikki init` で `--db` 省略時は `postgres`、`--router` 省略時は `chi`。`rikki init` で `--module` 省略時はカレントディレクトリ名をデフォルトモジュールパスとする。
  * `rikki.json` の `features_dir` 省略時は `"internal/features"`、`router` 省略時は後方互換のため `"std"`。
  * `rikki.JSONHandler` は空リクエストボディをゼロ値 `Req{}` として扱い `Validate()` に委ねる。不正 JSON・未知フィールド・末尾ゴミトークンは `400 INVALID_ARGUMENT` を返す。

## 4. 状態遷移・処理フロー

| コマンド / 処理 | 前提条件 | 正常時の挙動 | 異常時の挙動 |
| :---- | :---- | :---- | :---- |
| `rikki new` | カレントディレクトリ配下に `<project_name>` が未存在 | 新規ディレクトリ配下にプロジェクト基盤一式（`db_mode` / `router` 別）を LF 統一で生成、`AGENTS.md` を `CLAUDE.md` / `GEMINI.md` へハードリンク（非対応 FS はコピー＋警告） | 入力不正・既存ディレクトリ時は一切ファイルを残さず終了コード `1` |
| `rikki init` | カレントディレクトリが空（`.git` のみ許容） | カレントディレクトリ直下にプロジェクト基盤一式（`db_mode` / `router` 別）を LF 統一で生成、`AGENTS.md` を `CLAUDE.md` / `GEMINI.md` へハードリンク（非対応 FS はコピー＋警告） | 入力不正・非空ディレクトリ時は既存ファイルや `.git` を壊さず終了コード `1` |
| `rikki add` | プロジェクトルート（`rikki.json` あり）配下、対象 Feature 未存在 | `db_mode` に応じた固定 4 ファイルを生成 | `rikki.json` 不在・名前不正・既存 Feature 時は変更せず終了コード `1` |
| `rikki bind` | `rikki.json` 存在、`features_dir` が存在する場合は読み取り可能 | 全 Feature を AST 解析し、`router`（`chi` / `std`）に応じた `internal/bind_gen.go` を `gofmt` 済みで上書き生成 | 構文エラー・`RoutePattern` の欠落・形式不正・重複・競合時は `bind_gen.go` を壊さず終了コード `1` |
| `rikki check` | `rikki.json`・`go.mod` 存在 | `ARCH001`〜`ARCH005` を検証し違反 0 件なら完了メッセージ出力 | 1 件以上違反があれば全違反を整形出力して終了コード `1` |
| `rikki list` | `rikki.json` 存在 | Feature 名昇順で `RoutePattern`・`Input` / `Output` フィールド一覧を出力（0 件時は空である旨を出力） | 構文エラー・設定不正時は終了コード `1` |
| `rikki doctor` | 任意ディレクトリ（`rikki.json` があれば `db_mode` を参照、なければ `postgres` 相当で参考チェック） | `go`（1.23+）・必要ツール（`sqlc`）・OS/Arch を検証し結果一覧を出力 | 必須ツール欠落またはバージョン不足時は終了コード `1` |
| `rikki version` | なし（`-v` / `--version` も同等） | ビルドバージョン・コミット・ビルド日時・Go バージョン・OS/Arch を標準出力へ出力して終了コード `0` | 余剰引数・不正フラグ時は `stderr` 出力＋終了コード `2` |
| `rikki help` | なし（`-h` / `--help` および `<subcmd> -h/--help` も同等） | 全コマンド一覧または指定サブコマンドの詳細ヘルプを標準出力へ出力して終了コード `0` | 未知コマンド・余剰引数時は `stderr` 出力＋終了コード `2` |
| `rikki update` | ネットワーク接続（GitHub Releases 公開前提） | 最新安定版を確認し、`--check` 時は結果表示のみ、実行時は SHA-256 検証後にバイナリを安全置換して終了コード `0` | 通信・検証・権限エラー時は既存バイナリを保持したまま `stderr` 出力＋終了コード `1` |

`rikki bind`、`rikki check`、`rikki list` は Go のパッケージ探索に合わせて、`features_dir` 直下の名前が `.` または `_` で始まるディレクトリと `testdata` を走査対象から除外する。未作成の `features_dir` は Feature 0 件として扱う。

`rikki list` はフィールドの宣言順を維持し、埋め込みフィールドには型の非修飾名を表示する。

`rikki doctor` の最低 Go バージョンは正式リリースの `go1.23.0` とし、Go のバージョン順序で比較する。プロジェクト外での `postgres` 相当へのフォールバックは警告として表示し、終了コードは必須ツールの診断結果で決まる。設定の読み取りや検証に失敗した場合は診断失敗とする。

`go version` の出力は単一行を受け付け、`go version` に続く第 3 トークンをバージョン、末尾を `os/arch` として検証する。両者の間にある `GOEXPERIMENT` や配布元の追加情報は判定から除外する。バージョン単体の形式も受け付ける。

## 5. エラー方針・終了コード

| コード | 種別 | 発生条件 |
| :---- | :---- | :---- |
| `0` | 正常終了 | コマンドが正常完了（`check` で違反 0 件、`doctor` で必須要件充足） |
| `1` | 実行エラー / 検証失敗 | バリデーション失敗、ファイル既存、AST 解析失敗、`check` 規約違反、`doctor` 要件不足、I/O エラー |
| `2` | CLI 引数・フラグ不正 | 未知サブコマンド、必須引数不足、不正なフラグ指定（Usage を `stderr` に出力） |
