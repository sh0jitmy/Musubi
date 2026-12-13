# CLAUDE.md

## プロジェクトの概要

このプロジェクトは、SNMP ベースのネットワーク自動化・オーケストレーション＆テレメトリプラットフォーム **Musubi** です。
本リポジトリには、開発の品質・設計・セキュリティ・可観測性を向上させるための**日本語カスタムスキル（`.claude/skills/`）**が同梱されています。

## AIエージェント（Claude Code）への指示

> [!IMPORTANT]
> - **スキルの厳格な適用**: 本プロジェクトにおけるコードの実装、設計、リファクタリング、およびコードレビューを行う際は、必ず `.claude/skills/` にある各スキル（`golang-implementation`、`golang-lint-governance`、`golang-modernize`、`golang-concurrency-patterns`、`golang-performance`、`golang-security-supplychain`、`resilience-and-event-patterns`、`architecture-fitness`、`docs-sync`、`bilingual-docs`、`golang-sqlite-governance`、`multi-tier-e2e-testing`、`github-pages-e2e-report`、`observability-stack` 等）の指針に準拠してください。
> - **ドキュメントの常時同期 (`docs-sync`)**: コード・設定・Makefile・API・スキル等を変更した際は、タスク完了前に変更差分と関連ドキュメント（`README.md`, `REQUIREMENTS.md`, `CLAUDE.md` 等）の乖離を確認・同時同期してください。
> - **言語の統一**: コミットメッセージおよび PR タイトルは**英語**、それ以外の PR 説明、Issue、および AI によるレビューレポートは**完全な日本語**で記述してください。
> - **ライセンスヘッダーの維持**: 新規追加した Go ソースコードには必ず Apache-2.0 ライセンスヘッダーを付与し、`make license-check` をパスさせてください。

## 便利なコマンド

### Go開発タスク
- **コードフォーマット**: `make fmt`
- **静的解析の実行**: `make lint`
- **脆弱性スキャンの実行**: `make vulncheck`
- **単体テストの実行**: `make test`
- **マルチバイナリビルド**: `make build`

### 多層 E2E テスト & GitHub Pages レポート
- **No-Docker SQLite E2E**: `make sqlite-e2e`
- **Docker Compose フルスタック E2E**: `make docker-e2e`
- **E2E HTML レポート生成 (GitHub Pages 用)**: `make e2e-report`
- **CI ワークフロー YAML 検証**: `make workflow-check`

### 品質・スキル管理タスク
- **カスタムスキルのインストール**: `make install-all` (Claude & Antigravity)
- **プロジェクトの要件セルフチェック**: `make self-eval`
- **スキルの構文検証**: `make check`
