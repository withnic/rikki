# Phase 6: 生成 `arch_test.go` 完全実装・E2E・セキュリティ最終検証 — rikki

## 1. 参照ドキュメント（実装前に必ず読むこと）

* `AGENTS.md`
* `docs/design/01_project_overview.md`
* `docs/design/02_data_modeling.md`
* `docs/design/03_architecture.md`
* `docs/design/04_architecture_rules.md`
* `docs/specs/001_initial_mvp.md`

## 2. 前フェーズからの引き継ぎ

* Phase 1〜5 で `rikki` CLI の全 6 サブコマンド（`init`, `add`, `bind`, `check`, `list`, `doctor`）が実装済み。
* `scaffold` の生成テンプレートに含まれる `arch_test.go` は現在プレースホルダ状態のため、本フェーズで完全実装し、全体の E2E・セキュリティ・クロスプラットフォーム検証を仕上げる。

## 3. 今回の実装タスク

1. **生成プロジェクト用 `arch_test.go` テンプレートの完全実装**
   * `internal/features/scaffold/templates/` 配下の `arch_test.go` テンプレートを実装する。
   * Go 標準ライブラリのみ（`go/ast`, `go/parser`, `go/token`, `encoding/json`, `os`, `path/filepath`, `strings`, `testing` 等）で動作し、生成プロジェクト単体で `go test -run TestArchitecture ./...` がオフライン実行可能であること。
   * Phase 5 の `rikki check` と同一の 5 ルール（`ARCH001`〜`ARCH005`: ファイル配置・必須シンボル＆シグネチャ・層別禁止 import・機能間 import・`go.mod` 直接依存許可リスト＆他 DB ドライバ検知）を実装し、違反時は `<relative_path>:<line>: [<RULE_ID>] <違反内容> — <修正指示>` を出力してテストを失敗させること。
2. **全 4 DB モードの結合・E2E・違反注入テストの実装**
   * `internal/cli/e2e_test.go`（または適切な結合テスト）を追加し、以下を自動検証する：
     * `postgres`（デフォルト）・`sqlite`・`spanner`・`mongo` の全 4 モードで `init` → `add create_user` → `add get_user` → `bind` → `check` → `list` の一連フローがすべて終了コード `0` で成功すること。
     * 生成されたプロジェクトルートで `go test -run TestArchitecture .`（ルート `arch_test.go` のみ、外部ドライバ不要・`GOWORK=off`）を実際に実行し、正常時は PASS すること。
     * 生成されたプロジェクトの `core.go` に `import "net/http"` を注入した状態で、`rikki check` と `go test -run TestArchitecture .` の **両方** が違反行番号と `ARCH003` を出力して確実に FAIL すること。
     * その他 `ARCH001`（余剰 `.go` ファイル）、`ARCH002`（`Execute` 改変）、`ARCH004`（機能間 import）、`ARCH005`（`go.mod` 禁止モジュール追記）についても `rikki check` と生成 `arch_test.go` の整合性を検証すること。
3. **セキュリティ・クロスプラットフォーム検証と最終点検**
   * パストラバーサル（`..`・絶対パス・バックスラッシュ混入）・シンボリックリンク脱出（プロジェクトルート外を指すシンボリックリンクを `features/` 配下に配置したケース）・LF 改行統一・`/` パス出力正規化の自動テストを網羅する。
   * 実装中に判明した設計補足や注意点があれば `docs/design/` へ簡潔に反映し、`docs/specs/001_initial_mvp.md` の全自動チェック項目を確認・更新する。

## 4. テスト作成要件

* **単体・結合・E2E・セキュリティテスト**: 上記 2〜3 を `t.TempDir()` 上で完全にオフライン・実時間待ちゼロ（`time.Sleep` 禁止）で実行すること。
* `go test -run TestArchitecture .` 等のサブプロセス実行は `GOWORK=off` を指定し、ホストのワークスペース設定に影響されないようにすること。
* 詳細出力フラグ（`-v`）に依存せず、失敗時のみ原因が明快に出力されるテストにすること。

## 5. 完了条件

* `gofmt -l .` の出力が空であること。
* `go vet ./...` が通過すること。
* `go test ./...`（`internal/archtest/arch_test.go` および全 E2E テストを含む）がすべて通過すること。
* `go build ./cmd/rikki` が成功し、不要なビルド成果物や一時ファイルを残さないこと。
* 修復は 3 段階エスカレーション（上限 9 回）、テスト改ざん厳禁、未解決時は `BLOCKED_REPORT.md` を出力。
* `docs/specs/001_initial_mvp.md` の Phase 6 チェック項目をすべて更新すること（手動確認手順セクションを除く）。

## 6. 完了時の出力

1. 変更・作成したファイル一覧
2. 全最終検証コマンド（`gofmt`, `go vet`, `go test ./...`, `go build ./cmd/rikki`）の実行結果要約
3. 初回 MVP 完了報告と、ネットワーク接続環境での手動 E2E 確認手順（`docs/specs/001_initial_mvp.md` §7）への案内
