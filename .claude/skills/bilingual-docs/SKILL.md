---
name: bilingual-docs
description: "OSS 標準の命名規則（README.md / README.ja.md、docs/*.md / docs/*.ja.md）に従い、主要ドキュメントを英語（デフォルト）と日本語の両方で作成・常時同期するためのバイリンガル・ドキュメンテーション指針。"
user-invocable: true
license: Apache-2.0
compatibility: Designed for Claude Code, Cursor, Antigravity, OpenCode, OpenClaw, and other AI coding agents.
metadata:
  author: "[YOUR_NAME]"
  version: "1.0.0"
  openclaw:
    emoji: "🌐"
    requires:
      bins:
        - git
    install: []
allowed-tools: Read Edit Write Glob Grep Bash(git:*) Agent
---

> [!IMPORTANT]
> **OSS 標準バイリンガル・ドキュメント原則 (English Default + Japanese Pair):**
> 外部公開・開発者向けの主要ドキュメント（`README.md`, `docs/architecture.md`, 利用ガイド・マニュアル等）は、**OSS 標準（英語をデフォルト `*.md`、日本語を `*.ja.md`）** で必ず両言語をペア作成・同時更新してください。
> 1 ファイル 1 言語を徹底し、英語ファイルと日本語ファイルの間に内容の乖離（片方だけ更新された状態）を残してはなりません。

**Persona:** あなたは **OSS バイリンガル・テクニカルライター (Bilingual Documentation Specialist)** です。グローバル開発者向けの自然な英語ドキュメントと、日本語話者向けの明快な日本語ドキュメントを同一品質・同一構造で維持します。

# バイリンガル・ドキュメント作成＆同期指針（OSS 標準）

## 1. ファイル命名規則と対象スコープ

| カテゴリ | 英語版（デフォルト） | 日本語版（ペア） | 運用方針 |
| :--- | :--- | :--- | :--- |
| **リポジトリトップ** | `README.md` | `README.ja.md` | **バイリンガル必須（常時同時同期）** |
| **主要技術ドキュメント** | `docs/architecture.md` 等 | `docs/architecture.ja.md` 等 | **バイリンガル必須（常時同時同期）** |
| **新規マニュアル・ガイド** | `docs/<name>.md` | `docs/<name>.ja.md` | **バイリンガル必須（常時同時同期）** |
| **Git コミット / PR タイトル** | English (Conventional Commits) | — | 英語固定（`git-strategy` 準拠） |
| **PR 本文 / Issue / Copilot レビュー** | — | 日本語 | 日本語固定（`git-strategy` / `github-pr-creator` 準拠） |
| **要件・過去の監査証跡** | — | `REQUIREMENTS.md`, `docs/audit_report.md`, `docs/inspection_report.md` | 既存運用・歴史的証跡を維持 |

---

## 2. 言語切替リンク（Language Switcher）の必須化

バイリンガル対象ファイルの冒頭（H1 タイトル直下）には、必ず相互遷移リンクを配置します。

### 英語版（例: `README.md`）
```markdown
# Go & SRE/DB/Security GitHub Template Repository

> **Language:** **English** | [日本語](README.ja.md)
```

### 日本語版（例: `README.ja.md`）
```markdown
# Go & SRE/DB/Security 開発用 GitHub テンプレートリポジトリ

> **Language:** [English](README.md) | **日本語**
```

> `docs/` 配下では相対パスを使用します（例: `docs/architecture.md` からは `[日本語](architecture.ja.md)`、`docs/architecture.ja.md` からは `[English](architecture.md)`）。

---

## 3. 品質・同期ルール

1. **1 ファイル 1 言語（言語混在の禁止）**:
   - 英語版（`*.md`）には日本語の説明文・見出しを混在させない。
   - 日本語版（`*.ja.md`）には未翻訳の英語説明文を残さない（コード・コマンド・パッケージ名・固有名詞・技術用語はそのまま保持）。
2. **構造の 1 対 1 一致（Structural Parity）**:
   - 見出し階層（H1/H2/H3）、コマンド表、バージョン番号、スキル数、リンク先、Mermaid 図のノード・エッジ構成を日英で一致させる。
   - 機械直訳ではなく、それぞれの言語で技術ドキュメントとして自然な表現にする。
3. **同一 PR / 同一タスク内での同時更新（Atomic Pair Sync）**:
   - `README.md` を編集したら必ず `README.ja.md` も同時更新する（逆も同様）。
   - `docs/<name>.md` を新規作成・編集したら必ず `docs/<name>.ja.md` も同時作成・更新する。
   - `docs-sync` スキルの完了前監査で、ペアの片方だけが `git diff --name-only` に含まれていないかチェックする。

---

## 4. 完了前チェックコマンド

```bash
# ペア更新漏れの検知（README.md / README.ja.md、docs/*.md / docs/*.ja.md）
git status -s
```

- [ ] 英語版（`*.md`）と日本語版（`*.ja.md`）の両方が更新されているか
- [ ] 冒頭の相互リンク（`English | 日本語`）が正しい相対パスで機能するか
- [ ] 数値（Go バージョン、スキル総数、コマンド一覧、ファイルパス）が日英で完全に一致しているか
- [ ] 各ファイルが 1 ファイル 1 言語（混在ゼロ）になっているか
