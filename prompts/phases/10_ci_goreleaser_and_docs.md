# Phase 10: GoReleaser・GitHub Actions CI・ドキュメント刷新 — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/002_cli_release_and_chi_router.md`

## 2. 前フェーズからの引き継ぎ

* Phase 7〜9 でモジュールパス `github.com/withnic/rikki`、`version` / `help` / `update`、`--router chi|std`（新規既定 `chi`）の実装とテストが完了済み。
* 本フェーズでは GoReleaser 設定・GitHub Actions ワークフロー（CI テストおよびタグリリース）・`README.md` / `docs/HOWTO.md` の刷新を行い、公開リリース準備を完結させる。

## 3. 今回の実装タスク

1. **`.goreleaser.yaml` の作成（GoReleaser v2）**
   * `version: 2` を宣言し、以下の内容で作成する（`internal/features/update` が期待するアセット名・`checksums.txt`・`buildinfo` 変数パスと 1 文字も違わず一致させること）：
     * `builds`:
       * `id: rikki`, `main: ./cmd/rikki`, `binary: rikki`
       * `env: [CGO_ENABLED=0]`
       * `goos: [linux, darwin, windows]`
       * `goarch: [amd64, arm64]`
       * `ldflags`:
         `-s -w -X github.com/withnic/rikki/internal/shared/buildinfo.Version={{.Version}} -X github.com/withnic/rikki/internal/shared/buildinfo.Commit={{.ShortCommit}} -X github.com/withnic/rikki/internal/shared/buildinfo.Date={{.Date}}`
     * `archives`:
       * `name_template: "rikki_{{ .Version }}_{{ .Os }}_{{ .Arch }}"`
       * `formats: [tar.gz]`
       * `format_overrides: [{goos: windows, formats: [zip]}]`
       * `files: [README.md]`（`LICENSE*` があれば含む）
     * `checksum`: `name_template: "checksums.txt"`, `algorithm: sha256`
     * `changelog`: 自動生成設定（`sort: asc` 等）
2. **GitHub Actions ワークフローの作成（全 Action をコミット SHA 固定＋バージョンコメント）**
   * 使用する正確な Action 参照（2026-12-02 時点の確認済み最新値、タグ直指定は禁止）：
     * `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`
     * `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0`
     * `goreleaser/goreleaser-action@a4f02ab5355a589de60d917a659ce617ed19b3de # v7.3.0`
   * **`.github/workflows/ci.yml`**:
     * トリガー: `push`（`branches: [main]`）、`pull_request`
     * `permissions: contents: read`
     * `strategy.fail-fast: false`, `strategy.matrix.os: [ubuntu-latest, windows-latest]`
     * `actions/setup-go`（`go-version: stable`）
     * ステップ:
       * `gofmt -l .` の差分がないことを検証（Linux / Windows 両シェルで正しく動くよう `shell: bash` を明示）
       * `go vet ./...`
       * `go test ./...`
       * `go build ./cmd/rikki`
   * **`.github/workflows/release.yml`**:
     * トリガー: `push`（`tags: ["v*"]`）
     * ジョブ `test`: `permissions: contents: read`, `ubuntu-latest` + `windows-latest` で `go vet ./...` および `go test ./...` を実行
     * ジョブ `release`: `needs: test`, `runs-on: ubuntu-latest`, `permissions: contents: write`
       * `actions/checkout`（`fetch-depth: 0`）
       * `actions/setup-go`（`go-version: stable`）
       * `goreleaser/goreleaser-action`（`version: v2.20.3`, `args: release --clean`, `env: GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}`）
3. **`README.md` および `docs/HOWTO.md` の刷新**
   * **`README.md`**:
     * インストール手順を一般的な公開 Go CLI 形式へ刷新する：
       1. `go install github.com/withnic/rikki/cmd/rikki@latest`（推奨）
       2. GitHub Releases（`https://github.com/withnic/rikki/releases`）からのバイナリダウンロード
       3. アップデート方法（`rikki update --check` / `rikki update`）
       4. ソースからのビルド（開発者向け）
     * サブコマンド一覧を全 10 コマンド（`new`, `init`, `add`, `bind`, `check`, `list`, `doctor`, `version`, `help`, `update`）へ更新する。
     * `new` / `init` の `--router chi|std`（既定 `chi`）と、`chi` ミドルウェア（`internal.RegisterRoutes` / `internal.NewMux`）および `rikki list` でのエンドポイント一覧表示の説明を追記する。
     * `go build` の例やクイックスタートも最新仕様と矛盾がないよう更新する。
   * **`docs/HOWTO.md`**:
     * セクション 1（導入手順）を `go install github.com/withnic/rikki/cmd/rikki@latest`・Releases・`rikki update` に更新する。
     * `--router chi|std` の使い方（`chi` でのミドルウェア追加例、`chi.URLParam` vs `r.PathValue`、`chi` 正規表現パスパラメータと `rikki list` の連携）および `rikki version` / `rikki help` を追記・整合させる。

## 4. テスト・検証要件

* `internal/features/update` のアセット名生成と `.goreleaser.yaml` の `name_template` / `checksum.name_template` / `ldflags` パスが完全に一致していることを目視およびテストで確認する（必要であれば `.goreleaser.yaml` の `ldflags` を指定した `go build` のローカル実行または `buildinfo` パス一致確認を行う）。
* `.github/workflows/ci.yml` / `release.yml` の全 `uses:` が 40 桁コミット SHA＋バージョンコメント形式であることを確認する。
* `gofmt` / `go vet` / `go test` / `go build ./cmd/rikki` でコードおよびテンプレートの整合を確認する。

## 5. 完了条件

* `.goreleaser.yaml`・`.github/workflows/ci.yml`・`.github/workflows/release.yml`・`README.md`・`docs/HOWTO.md` がすべて UTF-8 / LF で整備され、仕様書と矛盾がないこと。
* `go build ./cmd/rikki` が成功し、不要なバイナリをリポジトリ内に残さないこと。
* フォーマット・静的解析・全体テストは `reifu hook verify`（手動実行時は `gofmt -s -w .`・`go vet ./...`・`go test ./...`）に委ね、同一コマンドの二重実行や不要な `-race` / `-v` の付与を避けること。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/002_cli_release_and_chi_router.md` の Phase 10 チェック項目（手動確認セクションを除く）をすべて更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 実行した確認コマンドとその結果要約
3. 機能追加完了報告と、GitHub 公開後の手動確認手順（`docs/specs/002_cli_release_and_chi_router.md` §4）への案内
