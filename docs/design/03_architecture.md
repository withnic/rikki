# 03_architecture — rikki

> 記入ガイド: 常に最新のシステム構成・依存ルール・セキュリティ境界・設計判断（ADR メモ）を保つ正本。

## 1. 技術スタック・前提

* **プリセット**: `go-cli`
* **言語 / ランタイム**: Go 1.23+（`rikki` CLI 本体は外部依存ゼロ、Go 標準ライブラリのみ）
* **リンター / フォーマッター**: `gofmt` / `go vet ./...`（`go-cli` プリセット標準の検証ステップに従う）
* **データストア / 外部連携**: ローカルファイル操作（`rikki.json`, `go.mod`, Go ソースファイル）、`doctor` における `go` / `sqlc` バージョン確認、および `update` における GitHub Releases API / アセット取得（HTTPS 限定・標準ライブラリのみ）
* **テストフレームワーク**: Go 標準 `testing`（`go test ./...`）＋ `internal/archtest/arch_test.go`
* **CI / リリース基盤**: GitHub Actions（`.github/workflows/ci.yml`, `release.yml`、全 Action をコミット SHA 固定）＋ GoReleaser v2（`.goreleaser.yaml`）

## 2. コンポーネント分割と依存方向

共通アーキテクチャ規約（`docs/design/04_architecture_rules.md` §3 A: Go）の **言語標準レイアウト × 機能ごとの縦割り 3 層（Presentation → Core ← Infra）** を厳守する。

```text
cmd/rikki/main.go               # 起動・DI配線・終了コード返却のみ
        │
        ▼
internal/cli/                   # 【Presentation層】flagによる引数解析・コマンドディスパッチ・出力整形
        │
        ▼
internal/features/<feature>/    # 機能ごとの縦割り（1機能＝1パッケージ）
  ├── model.go                  # 【Core層】ドメイン型・入出力構造体（外部I/O非依存）
  ├── service.go                # 【Core層】純粋ビジネスロジック・検証・生成計画（OS/FS/CLI/HTTP非依存）
  └── repository.go             # 【Infra層】ファイルI/O・AST読み込み・外部コマンド実行（業務判断なし）
        │
        ▼
internal/shared/                # 2機能以上が共有する基盤のみ（業務ロジックは置かない）
  ├── buildinfo/                # ビルドバージョン・コミット・日時（cli の version と update 機能が使用）
  ├── config/                   # rikki.json スキーマ・DB/ルーターモード定数・デフォルト許可リスト（全5機能が使用）
  ├── fssafe/                   # プロジェクトルート探索・パス境界検査・LF書き込み（4機能が使用）
  └── astutil/                  # Feature Goファイルの共通AST抽出・ルート検証ヘルパー（bind/check/list の3機能が使用）
```

### 各機能の責務マッピング

| Feature (`internal/features/`) | Presentation (`internal/cli/`) | Core (`model.go` / `service.go`) | Infra (`repository.go`) |
| :---- | :---- | :---- | :---- |
| `scaffold` | `cmd_init.go`, `cmd_add.go` | `<project_name>` / `<feature_name>` / `--module` / `--db` / `--router` 検証、埋め込みテンプレート展開（メモリ上で `[]GeneratedFile` 計画生成） | パス境界検証付きディレクトリ/ファイル作成（LF 統一）、`AGENTS.md` ハードリンク作成（非対応 FS はコピー） |
| `bind` | `cmd_bind.go` | Feature 探索条件・検証・保存順序の決定、Feature 一覧のソート、`RoutePattern` 重複検証、`router`（`chi` / `std`）に応じた `internal/bind_gen.go` ソース生成＋`go/format` 整形 | `internal/features/` 走査・AST 抽出、`internal/bind_gen.go` 書き込み |
| `check` | `cmd_check.go` | `ARCH001`〜`ARCH005` 規約判定（ファイル配置・必須シンボル・禁止 import・機能間 import・`go.mod` 許可リスト）、違反ソート | プロジェクト走査・`go/parser` AST ロード・`go.mod` パース・ルーター別構文チェック |
| `list` | `cmd_list.go` | Feature 名昇順ソート、`RoutePattern`・`Input` / `Output` フィールド一覧の構造化 | `internal/features/` 読み込み・AST パース |
| `doctor` | `cmd_doctor.go` | Go バージョン文字列解析（1.23+ 判定）、`db_mode` 別必須ツール判定、診断レポート生成 | `exec.CommandContext` による `go version` / `sqlc version` 実行（タイムアウト付き・非シェル） |
| `update` | `cmd_update.go` | SemVer 比較・最新判定、OS/Arch 別アセット選定、`checksums.txt` パースおよび SHA-256 照合 | GitHub Releases API 問い合わせ・HTTPS 限定ダウンロード・Zip Slip 防御展開・実行中バイナリ安全置換（ロールバック付き） |
| （CLI 組み込み） | `cmd_version.go`, `cmd_help.go` | ビルド情報表示（`internal/shared/buildinfo`）、コマンド別ヘルプ定義 | なし |

### 単方向依存ルール（`internal/archtest/arch_test.go` で機械検査）

* `internal/features/*/service.go` および `model.go`（Core 層）での禁止 import:
  * `os`, `os/exec`, `io/fs`, `path/filepath`, `net`, `net/http`, `database/sql`, `flag`
  * さらに `fmt.Print*`・`os.Stdout`・`os.Stderr` の直接使用を `go/ast` で禁止
* `internal/cli/`（Presentation 層）での禁止 import:
  * `database/sql`, `os/exec`
* `internal/features/<A>` から `internal/features/<B>`（`A != B`）への相互参照を禁止
* `internal/shared/` から `internal/features/` および `internal/cli/` への逆依存を禁止

## 3. ディレクトリ構成

### 3.1 `rikki` リポジトリ本体

```text
rikki/
├── .github/
│   └── workflows/
│       ├── ci.yml                       # PR / main push 時のテスト（Linux + Windows）
│       └── release.yml                  # v* タグ時のテスト＋GoReleaser リリース
├── .goreleaser.yaml                     # GoReleaser v2 マルチプラットフォーム配布定義
├── cmd/
│   ├── archgen/                        # 開発用のアーキテクチャ検査テンプレート生成器
│   └── rikki/
│       └── main.go                      # エントリポイント（cli.Run 呼び出しのみ）
├── internal/
│   ├── cli/
│   │   ├── app.go                       # サブコマンドディスパッチ・Usage
│   │   ├── cmd_init.go
│   │   ├── cmd_add.go
│   │   ├── cmd_bind.go
│   │   ├── cmd_check.go
│   │   ├── cmd_list.go
│   │   ├── cmd_doctor.go
│   │   ├── cmd_version.go
│   │   ├── cmd_help.go
│   │   ├── cmd_update.go
│   │   └── app_test.go
│   ├── features/
│   │   ├── scaffold/
│   │   │   ├── model.go
│   │   │   ├── service.go
│   │   │   ├── repository.go
│   │   │   ├── templates.go             # //go:embed templates/*
│   │   │   ├── templates/               # init / add / pkg/rikki / arch_test.go / AGENTS.md テンプレート群
│   │   │   └── service_test.go
│   │   ├── bind/
│   │   │   ├── model.go
│   │   │   ├── service.go
│   │   │   ├── repository.go
│   │   │   └── service_test.go
│   │   ├── check/
│   │   │   ├── model.go
│   │   │   ├── service.go
│   │   │   ├── repository.go
│   │   │   └── service_test.go
│   │   ├── list/
│   │   │   ├── model.go
│   │   │   ├── service.go
│   │   │   ├── repository.go
│   │   │   └── service_test.go
│   │   ├── doctor/
│   │   │   ├── model.go
│   │   │   ├── service.go
│   │   │   ├── repository.go
│   │   │   └── service_test.go
│   │   └── update/
│   │       ├── model.go
│   │       ├── service.go
│   │       ├── repository.go
│   │       └── service_test.go
│   ├── shared/
│   │   ├── buildinfo/
│   │   │   ├── buildinfo.go
│   │   │   └── buildinfo_test.go
│   │   ├── config/
│   │   │   ├── config.go
│   │   │   └── config_test.go
│   │   ├── fssafe/
│   │   │   ├── fssafe.go
│   │   │   └── fssafe_test.go
│   │   └── astutil/
│   │       ├── astutil.go
│   │       └── astutil_test.go
│   └── archtest/
│       └── arch_test.go                 # 04_architecture_rules.md §5 準拠の依存検査テスト
├── go.mod                               # module github.com/withnic/rikki (Go 1.23+、外部依存ゼロ)
├── AGENTS.md
├── docs/
└── prompts/
```

### 3.2 `rikki init` が生成するターゲットプロジェクト構成

```text
<project_name>/
├── cmd/server/main.go                   # slog初期化・DB初期化・internal.NewMux呼び出し
├── internal/
│   ├── bind_gen.go                      # rikki bind 自動生成（NewMux）
│   ├── db/                              # DBモード別初期化・スタブ（postgres/sqliteはsqlc互換Queriesスタブ）
│   └── features/<feature_name>/         # rikki add で生成（handler.go / core.go / infra.go / feature_test.go）
├── pkg/rikki/                           # DBモード別に生成される自己完結コア（error.go / handler.go / tx.go / rikki_test.go）
├── Makefile                             # make check で ast-grep と全 Go テストを実行
├── sgconfig.yml                         # rules/ast-grep/ を参照
├── rules/                               # ast-grep/ の構文規約、architecture/ の go/types 検査と依存元別 YAML、README.md
├── arch_test.go                         # 標準ライブラリのみの AST 規約検査テスト
├── AGENTS.md                            # AI行動規範（CLAUDE.md / GEMINI.md はハードリンク）
├── rikki.json                           # DBモード・モジュール・許可リスト設定
├── sqlc.yaml                            # postgres / sqlite モード時のみ生成
└── go.mod                               # 選択DBモードの公式ドライバのみを require
```

## 4. セキュリティ境界・環境差異

* **ファイル操作境界 (`internal/shared/fssafe`)**:
  * 書き込み・読み込み対象の全パスを `filepath.Clean` および `filepath.Rel(root, target)` で検証し、`..` を含む相対パス・絶対パス・ルート外シンボリックリンク（`filepath.EvalSymlinks` で親ディレクトリを含めて検証）を拒否する。
  * `ResolveWithinRoot` は未作成の末尾パスを許可する。`WriteFileLF` は既存の親ディレクトリ内に一時ファイルを書いてから置き換える。Go 1.23 互換のパス解決と I/O は別の操作になるため、呼び出し元は操作中にディレクトリ構成を変更できる第三者がいない作業ツリーを使用する。
  * 既存ディレクトリの上書き防止（`new` は未存在確認、`init` は `.git` 以外が空であることを確認、`add` は未存在確認）。
* **外部コマンド実行境界 (`doctor`)**:
  * シェル（`sh -c` / `cmd /C`）を一切使用せず、固定バイナリ名（`"go"`, `"sqlc"`）と固定引数（`"version"`）のみを `exec.CommandContext` で実行する。`go version` は `GOTOOLCHAIN=local` で起動し、診断中の自動ダウンロードを抑止する。
  * タイムアウト（デフォルト 5 秒）を `context.WithTimeout` で強制し、診断ロジックのテストでは `EnvProbe` を差し替え、コマンド実行境界のテストではキャンセル済みまたは期限切れのコンテキストを使う。
* **自己更新・外部通信境界 (`update`)**:
  * HTTPS スキームのみ許可し、許可ホストを GitHub 公式ドメイン（`api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`）に限定する。リダイレクト先にも同一検証を `http.Client.CheckRedirect` で強制する。
  * `io.LimitReader` により API 応答（2 MiB）・`checksums.txt`（1 MiB）・アーカイブおよび展開後バイナリ（各 100 MiB）にサイズ上限を設ける。
  * 展開前に `checksums.txt` と SHA-256 ダイジェストを必須照合し、展開時は期待バイナリ名に一致する通常ファイルのみを読み込むことで Zip Slip やシンボリックリンク攻撃を防ぐ。
  * バイナリ置換は実体ファイルと同一ディレクトリの一時ファイル経由で行い、Windows では既存ファイルを `.old` へ退避してから置換・失敗時ロールバックを行う。
  * 許可ホストはポート省略または `443` のみ一致とする（`host:port` 形式の許可エントリはテスト用）。最新リリースがドラフト・プレリリース・非 SemVer タグの場合は更新せずエラーにする。アーカイブ内に `..`・絶対パス・シンボリックリンク・ハードリンクのエントリが 1 つでもあれば、期待バイナリ以外のエントリでも展開全体を中止する。
  * Infra（`update.Repository`）はエンドポイント・`http.Client`・許可ホスト・実行ファイルパス取得・置換方式（`GOOS`）を構造体フィールドで差し替えられ、サイズ上限とリネーム関数はパッケージ内テスト用フックで差し替える。CLI は `newUpdateClient` 変数でネットワークを使わないクライアントへ差し替えてテストする。
* **生成コードの HTTP セキュリティ (`pkg/rikki/handler.go`)**:
  * `http.MaxBytesReader(w, r.Body, 1<<20)` によりリクエストボディ上限を 1 MiB に制限する。
  * `json.NewDecoder` に `DisallowUnknownFields()` を設定し、末尾の余剰トークンを拒否する。
  * `CodeInternal` および未分類エラーの詳細は `slog.ErrorContext` のみに出力し、HTTP レスポンスには固定メッセージ `"internal server error"` を返す。
* **OS / WSL 差異**:
  * テンプレートおよび生成ファイル内の内部パス表現は `/`（`path` パッケージ）に統一し、OS ファイルシステムアクセス時のみ `filepath.FromSlash` を使用する。
  * 出力するすべてのファイル改行コードを LF（`\n`）に統一し、出力パス表示も `/` 区切りに正規化する（`filepath.ToSlash`）。
  * `AGENTS.md` → `CLAUDE.md` / `GEMINI.md` の同期は `os.Link` でハードリンクを作成し、権限やファイルシステム制約で失敗した場合のみ通常コピーへフォールバックして標準エラーに警告を出す。

## 5. テスト戦略

1. **単体テスト（高速・外部依存なし・実時間待ちなし）**:
   * `internal/shared/*`: `rikki.json` バリデーション、`fssafe` のパストラバーサル/シンボリックリンク脱出防御、`astutil` の AST 抽出精度。
   * `internal/features/*`: Core 層の `service.go` をインメモリモックで全分岐テスト（正常系・異常系・境界値・エラーメッセージ形式）。`doctor` は偽コマンドランナーでバージョン比較（1.22 NG / 1.23 OK / 1.24 OK / タイムアウト）を即時テスト。
2. **結合 / テンプレート / E2E テスト**:
   * `t.TempDir()` 上で `init` → `add` → `bind` → `check` → `list` の一連フローを全 4 DB モードで実行し、生成された全 `.go` ファイルが `go/parser` で構文エラーゼロであることを検証。
   * 生成プロジェクトの `pkg/rikki`（`handler.go` / `error.go` / `sqlite` `tx.go` / `rikki_test.go`）は、外部ドライバ不要な構成で動作検証する。
   * 生成プロジェクトのルートで `GOWORK=off` を指定して `go test -run TestArchitecture .` を実行する。ルートの検査は AST と設定ファイルを読み、DB ドライバの取得は不要。`go test ./...` が対象とするサーバーなどのパッケージは、ビルド時に選択済みのドライバを必要とする。
   * 規約違反注入テスト（`core.go` へ `net/http` import、許可外 `.go` ファイル追加、必須関数改変、機能間 import、`go.mod` へ禁止モジュール追加）で、`rikki check` と生成 `arch_test.go` の両方が期待ルール ID・行番号・修正指示を返して失敗することを確認する。
   * ※ 外部 DB ドライバ取得（`go mod tidy`）を伴う実ドライバ結合テストは、ネットワーク接続可能な環境での手動確認手順として仕様書に記載する。
3. **アーキテクチャ検査 & 完了検証**:
   * `go test ./internal/archtest/...` で `rikki` 本体の 3 層依存ルールを常時検査。
   * 最終検証: `gofmt -l .`（差分ゼロ）、`go vet ./...`、`go test ./...`、`go build ./cmd/rikki`。

## 6. 設計判断・ハマりどころメモ（ADR）

* **2026-12-02 — プリセット選定**: `rikki` 本体は Go 単一バイナリ CLI であるため、組み込みプリセット `go-cli` を採用する。
* **2026-12-02 — `pkg/rikki` のテンプレート配布と DB 固有 `RunInTx`**: 生成プロジェクトが `rikki` 外部モジュールや未選択の DB ドライバに依存しないよう、`pkg/rikki/` は `rikki init` 時に DB モード別テンプレートから自己完結コードとして生成する。`RunInTx` の第 2 引数は各 DB のネイティブ型（`postgres`: `*pgxpool.Pool`, `sqlite`: `*sql.DB`, `spanner`: `*spanner.Client`, `mongo`: `*mongo.Client`）とする。
* **2026-12-02 — `Handle(uc UseCase)` と `Execute` の接続**: `handler.go` に `type UseCase func(ctx context.Context, in Input) (Output, error)` を定義し、`internal/bind_gen.go` が `repo` を束縛したクロージャで `Execute(ctx, repo, in)` をラップして `Handle(uc)` に渡す。これにより `handler.go`・`core.go` の固定シグネチャを保ちつつ単体テスト容易性を確保する。
* **2026-12-02 — `go.mod` 許可外モジュール検査の `// indirect` 扱い**: 推移的依存（`// indirect`）を誤検知しないよう、`ARCH005` は直接 `require` 行のみを `allowed_modules` と照合する。同時に、他 DB モードの公式ドライバ混入は `indirect` を含めて明示禁止とする。
* **2026-12-02 — `templates/` の配置場所**: `04_architecture_rules.md` §4.5 に従い、`templates/` は 2 機能以上が使う共有基盤ではなく `scaffold` 機能専用であるため `internal/features/scaffold/templates/` に配置する（`bind` は自パッケージ内に `bind_gen.go` コード生成ロジックを持つ）。
* **2026-12-02 — `wire` → `bind` / `internal/bind_gen.go` への改名**: 初期入力仕様（`000_source_spec.md`）では `rikki wire` / `internal/wire.go` としていたが、Google 製 DI ツール `google/wire` と名前が衝突し人間・AI の混同（`wireinject` 等のハルシネーション）を招くため、サブコマンドを `rikki bind`、自動生成ファイルを `internal/bind_gen.go`（Go の `*_gen.go` 慣習）へ改名した。

* **2026-12-02 — 初期配線の接続点**: `init` の空ルーターは `internal.NewMux` に PostgreSQL / SQLite では `*db.Queries`、Spanner では `*spanner.Client`、MongoDB では `*mongo.Database` を受け取る。Phase 3 の `bind` はこのシグネチャを維持してルートを追加する。
* **2026-12-02 — 生成サーバーの起動設定**: HTTP は `HTTP_ADDR`（既定 `:8080`）で待ち受ける。PostgreSQL と SQLite は `DATABASE_URL`（SQLite の既定は `app.db`）、Spanner は `SPANNER_DATABASE`、MongoDB は `MONGODB_URI` と `MONGODB_DATABASE`（DB 名の既定は `app`）を参照する。

* **Phase 3 のルート検証**: `bind` は Core で HTTP メソッドとパスの形式、空値、重複を確認し、Infra で `http.ServeMux` の登録規則に照らしてパターン構文と競合を検証する。全ルートの検証とソース整形が終わってから `bind_gen.go` を置き換える。`features_dir` が未作成の初期プロジェクトは Feature 0 件として扱う。
* **Phase 5 のルート構文検査**: 実行時と同じ構文規則を使い、Core を HTTP 非依存に保つため、`check` は Infra で個別の `RoutePattern` を `http.ServeMux` に登録できるか確認し、その結果を Core の `ARCH002` 判定に渡す。
* **Phase 6 の生成テスト**: `cmd/archgen` は CLI と生成テストで同じ規約を適用するため、`check` 機能と必要な共通基盤のソースを単一ファイルのテンプレートにまとめる。開発ツールであり配布バイナリではないため 3 層規約の対象外とする。リポジトリルートから `go generate ./cmd/archgen` で更新する。検査コードを変更したときはテンプレートを再生成し、`TestTemplateIsCurrent` で差分がないことを確認する。生成テストのファイル探索は生成プロジェクトのルートを境界とする。
* **2026-12-02 — `new` と `init` の分離**: 一般的な CLI 慣習（`cargo` / `reifu` 等）に合わせて、新規ディレクトリ作成を `rikki new <project_name>`、既存の空ディレクトリ（`.git` のみ許容）初期化を `rikki init` として分離した。
* **2026-12-02 — モジュールパス公開移行と `buildinfo` 共有基盤**: `go install github.com/withnic/rikki/cmd/rikki@latest` および GoReleaser 配布に対応するため `go.mod` のモジュールパスを `github.com/withnic/rikki` へ移行する。ビルドメタデータは `cli`（`version`）と `update`（現在バージョン比較）の 2 箇所で共有するため `internal/shared/buildinfo` に配置し、`-ldflags` 未注入時は `runtime/debug.ReadBuildInfo()` へフォールバックすることで `go install ...@vX.Y.Z` 経由のバイナリでも正確なバージョン判定を可能にする。
* **2026-12-03 — CLI ヘルプ定義の単一表**: サブコマンドの構文・概要・フラグ・使用例は `internal/cli/cmd_help.go` の `commands` 表 1 か所で定義し、ディスパッチ（`app.go`）・`rikki help <cmd>`・`rikki <cmd> --help` が同じ表を参照する。`-ldflags` 未注入時の `Commit` / `Date` は個別に `vcs.revision` / `vcs.time` へフォールバックする（注入済みの値は上書きしない）。
* **2026-12-02 — `rikki update` の外部依存ゼロ実現**: `net/http`, `archive/tar`, `compress/gzip`, `archive/zip`, `crypto/sha256` の標準ライブラリのみで GitHub Releases からの自己更新を実装し、CLI 本体の外部依存ゼロ方針を維持する。
* **2026-12-02 — `go-chi/chi` ルーター対応と後方互換**: 新規作成（`rikki new` / `rikki init`）時の `--router` 既定値は `chi` としつつ、`rikki.json` に `"router"` フィールドが存在しない既存プロジェクトを読み込む場合は後方互換のため `std` として扱う。`chi` はルート登録前に `r.Use(...)` を呼ぶ必要があるため、`chi` モードの `internal/bind_gen.go` は `RegisterRoutes(r chi.Router, <db>)` と `NewMux(<db>, middlewares ...func(http.Handler) http.Handler) chi.Router` の両方を生成し、`handler.go` の `const RoutePattern` 規約は不変とすることで `rikki list` のエンドポイント一覧と完全な一貫性を保つ。
