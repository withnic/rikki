# Phase 8: `rikki update` 自己更新機能実装 — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/002_cli_release_and_chi_router.md`

## 2. 前フェーズからの引き継ぎ

* Phase 7 でモジュールパス `github.com/withnic/rikki`、`internal/shared/buildinfo`、`rikki version`、`rikki help` が実装済み。
* 本フェーズでは GitHub Releases から現在 OS/Arch 対応アーカイブを取得し、SHA-256 検証の上でバイナリを自己置換する `rikki update [--check]` を、外部依存ゼロ（Go 標準ライブラリのみ）かつ 3 層アーキテクチャ厳守で実装する。

## 3. 今回の実装タスク

1. **Core 層（`internal/features/update/model.go`, `service.go`）**
   * `os` / `os/exec` / `io/fs` / `path/filepath` / `net` / `net/http` / `flag` を一切 import せず、`fmt.Print*` も使用しないこと（`internal/archtest/arch_test.go` 厳守）。
   * 型定義: `Release`, `Asset`, `Options`（`CheckOnly`, `CurrentVersion`, `GOOS`, `GOARCH`）, `Result`（`CurrentVersion`, `LatestVersion`, `Updated`, `UpdateAvailable`）, `Client`（リリース取得・ダウンロード・バイナリ置換のインターフェース）。
   * SemVer パース＆比較: `vX.Y.Z` / `X.Y.Z`、プレリリース判定（安定版 > プレリリース）。`dev` / `(devel)` など非 SemVer 開発ビルド時は最新安定版があれば `UpdateAvailable = true` と判定する。
   * アセット名解決: GoReleaser v2 命名規約 `rikki_<version_without_v>_<goos>_<goarch>.<ext>`（`windows` は `.zip`、その他は `.tar.gz`）および `checksums.txt`、期待バイナリ名（`windows` は `rikki.exe`、その他は `rikki`）。
   * `checksums.txt` パースと `crypto/sha256` によるダイジェスト照合（一致しない場合や対象ファイル欠落時はエラー）。
   * ワークフロー制御関数 `Run(ctx context.Context, opts Options, client Client) (Result, error)`:
     1. 最新リリース取得 → バージョン比較
     2. 最新済みならそのまま返却、`CheckOnly` ならダウンロードせず返却
     3. アセットと `checksums.txt` の URL 解決 → 両方取得 → SHA-256 検証 → 展開・置換の呼び出し
2. **Infra 層（`internal/features/update/repository.go`）**
   * GitHub Releases API（既定: `https://api.github.com/repos/withnic/rikki/releases/latest`）への HTTPS GET（`Accept: application/vnd.github+json`、`User-Agent: rikki/<version>`、API タイムアウト 15 秒 / ダウンロード 60 秒、テスト時はクライアント・エンドポイント・許可ホスト検証を構造体フィールドから差し替え可能とする）。
   * URL セキュリティ検証: HTTPS 強制および許可ホスト（`api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`）のみ許可。`http.Client.CheckRedirect` でも同じ検証を強制し、非 HTTPS や未許可ホストへのリダイレクトを拒否する。
   * サイズ上限: `io.LimitReader` により API 応答 2 MiB、`checksums.txt` 1 MiB、アーカイブおよび展開後バイナリ各 100 MiB を上限とし、上限超過時はエラーにする。
   * アーカイブ展開（`archive/tar` + `compress/gzip` および `archive/zip`）: Zip Slip 防止のため、`..` や絶対パスやシンボリックリンクを含まず `path.Base` が期待バイナリ名（`rikki` / `rikki.exe`）と一致する通常ファイルのみを抽出する。
   * 実行バイナリの安全置換:
     * `os.Executable()` → `filepath.EvalSymlinks` で実体パスを解決し、同一ディレクトリに一時ファイルを作成・権限設定（Unix は既存モードまたは `0o755`）。
     * Unix 系: 一時ファイルを `os.Rename` でアトミック置換。
     * Windows（およびロールバック経路を OS 非依存で単体テスト可能にするヘルパー）: 既存バイナリを `<exe>.old` にリネーム退避してから新バイナリを配置し、配置失敗時は `<exe>.old` を元のパスへ復元してロールバックする（成功後の `<exe>.old` 削除はベストエフォート）。
3. **Presentation 層（`internal/cli/cmd_update.go`, `app.go`）**
   * `rikki update [--check]` を `internal/cli/app.go` へ配線する。
   * `internal/shared/buildinfo.Current().Version` と `runtime.GOOS` / `runtime.GOARCH` を渡して `update.Run` を呼び出し、結果メッセージ（最新済み / `--check` 時の更新案内 / 更新完了）を標準出力へ出力（終了コード `0`）、失敗時は `stderr` 出力（終了コード `1`）、不正フラグ・余剰引数は `stderr` 出力＋Usage（終了コード `2`）。

## 4. テスト作成要件

* `internal/features/update/service_test.go`:
  * SemVer 比較（同一 / 古い / 新しい / プレリリース / `dev` / `(devel)` / 不正タグ）。
  * OS/Arch 別アセット名解決（`linux/amd64`, `darwin/arm64`, `windows/amd64`）。
  * `checksums.txt` パース・SHA-256 一致/不一致・エントリ欠落エラー。
  * インメモリモック `Client` による `Run` 全分岐（最新済み / `--check` / 正常更新 / 検証失敗時に置換が呼ばれないこと）。
* `internal/features/update/repository_test.go`:
  * `httptest.NewTLSServer` を用いた完全オフライン・実時間待ちなしのテスト：
    * `tar.gz` および `zip` からの正常ダウンロード・検証・一時バイナリ置換。
    * SHA-256 不一致・非 HTTPS URL・未許可ホストへのリダイレクト・Zip Slip（`../evil` やシンボリックリンク）・サイズ上限超過・キャンセル済みコンテキストでのタイムアウト異常系（いずれも既存バイナリ不変を確認）。
    * 退避リネーム＋配置失敗時のロールバック経路（既存バイナリ復元）の自動テスト。
* `internal/cli/` テスト:
  * `rikki update --help` / `-h`、不正フラグ・余剰引数（終了コード `2`）、`rikki update --check` の CLI 配線確認。

## 5. 完了条件

* 変更範囲のテストが通過すること（`go test ./internal/features/update ./internal/cli ./internal/archtest`）。
* `go build ./cmd/rikki` が成功し、不要なバイナリをリポジトリ内に残さないこと。
* フォーマット・静的解析・全体テストは `reifu hook verify`（手動実行時は `gofmt -s -w .`・`go vet ./...`・`go test ./...`）に委ね、同一コマンドの二重実行や不要な `-race` / `-v` の付与を避けること。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/002_cli_release_and_chi_router.md` の Phase 8 チェック項目を更新すること。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 実行した確認コマンドとその結果要約
3. 次フェーズ（Phase 9: `go-chi/chi` ルーター対応）への引き継ぎ事項
