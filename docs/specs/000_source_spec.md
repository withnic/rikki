# **rikki（律機）仕様書**

# **AI駆動開発向け「直列＋3層レイヤード」Go基盤仕様**

## **1\. 概要・目的**

* **名称:** rikki（律機）  
* **コンセプト:** AIエージェントが迷わず読み書きでき、人間・AI双方が制御フローを一目で追える「直列パイプライン＋3層レイヤードアーキテクチャ」を強制する、超軽量・オピニオネイテッドなGo製プロジェクト基盤およびスキャフォールドCLI。  
* **設計思想 (Convention over Configuration の極限化):**  
  * ライブラリ選定・ディレクトリ配置・ファイル名・関数シグネチャ・依存方向を完全に固定し、AIの設計上の迷いやハルシネーションを排除。  
  * 規約違反はプロンプトだけでなく、`rikki check` および `go test`（AST解析テスト）によって機械的に即座検知し、AIの自己修復ループ（reifu基盤との連携）を回せる状態を保証。

---

## **2\. 技術スタック・固定ライブラリ**

DB アクセスは `--db` オプション（`postgres` \[デフォルト\] / `sqlite` / `spanner` / `mongo`）で指定し、選択モードを `rikki.json` に記録する。許可リスト外のドライバおよび外部パッケージ追加は禁止とし、違反は `rikki check` で検出する。

| カテゴリ | 選定技術 / ライブラリ | 制約・運用ルール |
| :---- | :---- | :---- |
| **言語 / 環境** | Go 1.23+ | 標準ライブラリ優先、ジェネリクス活用 |
| **HTTP Router** | 標準 `net/http` | Go 1.22+ パスパラメータ対応ルーター ＋ `pkg/rikki` 薄いラッパー |
| **DB Access** | `postgres`: `sqlc` ＋ `pgx/v5``sqlite`: `sqlc` ＋ `modernc.org/sqlite``spanner`: `cloud.google.com/go/spanner``mongo`: `go.mongodb.org/mongo-driver/v2/mongo` | `postgres`/`sqlite`: SQLからコード生成。ORMおよび生SQL直接記述は禁止`spanner`/`mongo`: sqlc不使用。公式SDK/ドライバの操作を `infra.go` に直列記述 |
| **Logging** | 標準 `log/slog` | 構造化JSONログの出力に固定 |
| **Validation** | 外部ライブラリ不使用 | Presentation層の `Validate() error` メソッド内に直列記述 |
| **CLI Framework** | 標準 `flag` | サブコマンドディスパッチは自作し、外部CLIライブラリ（cobra等）は不使用 |

---

## **3\. ディレクトリ規約・3層構造**

機能は `internal/features/<feature_name>/` 配下に\*\*Vertical Slice（機能単位）\*\*で配置し、各ディレクトリ内は固定の4ファイル構成とする。

```
<project_root>/
├── cmd/
│   └── server/
│       └── main.go              # エントリポイント（wire.go の呼び出しのみ）
├── internal/
│   ├── wire.go                  # 【自動生成】rikki wire が生成する全機能のDI・ルーティング配線

│   ├── db/                      # postgres/sqlite: sqlc生成コード・SQL / spanner/mongo: クライアント初期化・スキーマ
│   └── features/
│       └── <feature_name>/      # 機能単位ディレクトリ（snake_case）
│           ├── handler.go       # [Presentation層] HTTP受付・入力検証・レスポンス変換
│           ├── core.go          # [UseCase/Domain層] 直列ビジネスロジック（外部I/O禁止）
│           ├── infra.go         # [Infrastructure層] DB(sqlc)・外部API実装
│           └── feature_test.go  # 機能単位の統合・単体テスト
├── pkg/
│   └── rikki/                   # フレームワークコア（HTTPラッパー、Tx制御、共通エラー型）
├── arch_test.go                 # アーキテクチャ規約検証テスト（go test で自動実行）
├── AGENTS.md                    # AIエージェント行動規範（CLAUDE.md / GEMINI.md はハードリンク）
└── rikki.json                   # 許可ライブラリ・パス設定ファイル
```

### **各層の責務と固定シグネチャ**

AIは生成されたテンプレート内の固定シグネチャ内部に、\*\*上から下への直列処理（`if err != nil` による早期リターン）\*\*でロジックを実装する。なお、`handler.go` と `core.go` は選択された DB モードに一切依存せず完全に同一のシグネチャ・書き方を維持する。

1. **Presentation層 (`handler.go`)**  
   * **責務:** JSONデコード、入力バリデーション（`Validate() error`）、`core.Execute` の呼び出し、HTTPステータス・JSONレスポンス返却。  
   * **固定定義:**  
     * `const RoutePattern = "POST /api/v1/<feature_name>"`（`rikki wire` がAST解析で自動抽出）  
     * `func Handle(uc UseCase) http.HandlerFunc`  
2. **Core / UseCase層 (`core.go`)**  
   * **責務:** 純粋なビジネスロジックの直列実行。DBやHTTPの存在を知らず、`Repository` インターフェース経由でのみ外部データとやり取りする。  
   * **固定定義:**  
     * `type Repository interface { ... }`  
     * `type Input struct { ... }` / `type Output struct { ... }`  
     * `func Execute(ctx context.Context, repo Repository, in Input) (Output, error)`  
3. **Infrastructure層 (`infra.go`)**  
   * **責務:**`core.go` で定義された `Repository` インターフェースの具体実装（`--db` モードに応じたDBクライアント/生成コードをラップ）。  
   * **固定定義:**  
     * `postgres` / `sqlite`: `func NewRepository(q *db.Queries) Repository`  
       `spanner`: `func NewRepository(client *spanner.Client) Repository`  
       `mongo`: `func NewRepository(db *mongo.Database) Repository`

---

## **4\. コアパッケージ (`pkg/rikki`) 仕様**

* **HTTPハンドラアダプタ**  
  `rikki.JSONHandler[Req any, Res any](fn func(ctx context.Context, req Req) (Res, error)) http.HandlerFunc`  
  * リクエストJSONのデコード、`Req` が `Validator` インターフェース（`Validate() error`）を実装していれば自動実行、エラー時の統一JSONレスポンス返却（HTTPステータスコード自動変換）を処理。  
* **透過的トランザクション制御**  
  `rikki.RunInTx(ctx context.Context, db *sql.DB, fn func(ctx context.Context) error) error`  
  * `rikki.json` の DB モードに応じた各 DB のネイティブトランザクション機構を `context.Context` 経由で透過的に引き回し、`core.go` のインターフェースを汚さずに複数操作の原子性を担保。  
* **ドメインエラー型**  
  `rikki.Error`  
  * エラーコード（`InvalidArgument` / `NotFound` / `Conflict` / `Internal`）とHTTPステータスコードの自動マッピングを提供。

---

## **5\. `rikki` CLI コマンド仕様**

単一バイナリCLI（`cmd/rikki`）として実装し、以下の6サブコマンドを提供する。

1. **`rikki init <project_name> [--db postgres|sqlite|spanner|mongo]`**  
2. 指定された DB モード（デフォルト: `postgres`）の設定を含む `rikki.json` およびプロジェクト基盤一式（`pkg/rikki`、`arch_test.go`、`AGENTS.md`、`go.mod` 等）を生成。  
3. **`rikki add <feature_name>`**  
   * `internal/features/<feature_name>/` を作成し、`rikki.json` の DB 設定に応じた `infra.go` を含む4つの固定ファイルを生成。既存ディレクトリが存在する場合はエラー終了。  
4. **`rikki wire`**  
   * `internal/features/*` を `go/ast` で解析し、DB モードに合わせた依存注入・ルーティング配線を含む `internal/wire.go` を再生成。  
5. **`rikki check`**  
   * `go/ast` および `go.mod` を解析し規約違反を検証。違反時は終了コード `1` で「ファイル名:行番号: \[ルール\] 違反内容と修正指示」を出力。  
6. **`rikki list`**  
   * 全機能の `feature_name`、`RoutePattern`、`Input` / `Output` 構造体フィールドの一覧を一覧形式で出力（AIコンテキスト把握用）。  
7. **`rikki doctor`**  
   * `go`（1.23+）、DB モードに応じた必須ツール（`postgres`/`sqlite` の場合は `sqlc`）のインストール状態および動作OS環境をチェック。

---

## **6\. アーキテクチャ自動検証ルール (`rikki check` & `arch_test.go`)**

以下のルールを機械的にチェックし、1つでも違反があればビルドおよびテストを失敗させる。

* **ファイル配置制限:** `internal/features/<name>/` 配下には `handler.go`, `core.go`, `infra.go`, `feature_test.go` 以外の `.go` ファイルを置いてはならない（サブディレクトリ作成も禁止）。  
* **必須シンボル存在確認:** 各ファイルに規定の定数・関数（`RoutePattern`, `Handle`, `Execute`, `NewRepository`）が正しいシグネチャで存在すること。  
* **依存方向・Import制限:**  
  * `core.go` における DB 関連パッケージ（`database/sql`, `internal/db`, `pgx`, `sqlite`, `spanner`, `mongo-driver` 等）および `net/http`, `encoding/json` の `import` を禁止。  
  * `handler.go` における DB 関連パッケージ（`database/sql`, `internal/db`, 各種 DB ドライバ）の `import` を禁止。  
  * 機能間での直接 `import`（例: `internal/features/A` から `internal/features/B` の参照）を禁止。  
* **許可外ライブラリ検知:**`go.mod` 内の `require` に `rikki.json` の許可リストに含まれないモジュール（指定外の DB ドライバ含む）が存在しないこと。

---

## **7\. 受け入れ条件 (Definition of Done)**

- [ ] `cmd/rikki` がビルドでき、`init` / `add` / `wire` / `check` / `list` / `doctor` の全6サブコマンドが正常に動作すること。  
- [ ] デフォルト（`postgres`）および `--db spanner`, `--db mongo` で `rikki init` → `rikki add create_user` → `rikki wire` → `rikki check` → `go test ./...` の一連のフローが正常終了し、`infra.go` が各 DB 向けのテンプレートで生成されること。  
- [ ] `core.go` に `net/http` を `import` させた状態で `rikki check` または `go test ./...` を実行した際、違反行と理由を示す明確なエラーメッセージを出力して処理が失敗すること。  
- [ ] Windows (PowerShell) および WSL2 / Linux の両環境において、パス区切り文字の違いに依存せず同一の挙動を示すこと。

## **8\. reifu 実装フェーズ分割（自律実行タスク用）**

reifu で段階的に実装を進める際は、以下の3フェーズに分割して投入する。

* **Phase 1: コアパッケージ＆設定スキーマ（`pkg/rikki/`・`rikki.json`）**  
  * `JSONHandler`、`RunInTx`（`postgres` / `sqlite` / `spanner` / `mongo` の各コンテキストTx引き回し）、`rikki.Error` の実装および単体テスト。  
* **Phase 2: スキャフォールド＆自動配線CLI（`cmd/rikki/`・`internal/generator/`）**  
  * `rikki init --db <mode>`、`rikki add <feature_name>`、`rikki wire`、`rikki list`、`rikki doctor` の実装（OSパス非依存の `filepath` / `embed` テンプレート生成）。  
* **Phase 3: ASTアーキテクチャ検証エンジン（`rikki check`・`arch_test.go`）**  
  * `go/ast` によるファイル配置・必須シンボル・禁止 `import`・`go.mod` 許可外ライブラリ検知と、修正指示付きエラー出力の実装。

