# Musubi (結び) - Air-gapped SNMP Scenario Orchestrator

> **Language:** [English](README.md) | **日本語**

[![CI](https://github.com/sh0jitmy/Musubi/actions/workflows/ci.yml/badge.svg)](https://github.com/sh0jitmy/Musubi/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/sh0jitmy/Musubi)](https://goreportcard.com/report/github.com/sh0jitmy/Musubi)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![OpenAPI 3.1](https://img.shields.io/badge/OpenAPI-3.1.0-green.svg)](api/openapi.yaml)

**Musubi (結び)** は、エアギャップ（完全隔離）環境での自律稼働を前提に設計された、**高信頼・高性能なイベント駆動型 SNMP ネットワーク自動試験・状態監視プラットフォーム**です。

複数の SNMP Agent（ルータ、スイッチ、サーバー等のネットワーク機器）に対して、宣言的な YAML シナリオに基づく自動試験、SNMP Trap / Inform 連動のリアルタイム検証、CEL (Common Expression Language) による型安全な状態評価、排他リースロックによる機器保護を提供します。

---

## 🌟 主な特徴 (Key Features)

* 🔒 **Air-gapped ＆ ゼロ外部依存設計**: インターネット接続のない隔離ラボ環境でも、単一バイナリおよび Docker Compose で完結稼働。
* 💾 **SQLite / PostgreSQL 柔軟切り替え**: Docker や外部 DB 不要で SQLite による完全スタンドアロン自律稼働が可能。設定 (`config.yaml`) や環境変数で本番 PostgreSQL と容易に切り替え。
* 📦 **高信頼バックアップ ＆ リストア**: 全エンティティ（設定・認証・シナリオ・実行履歴・ログ）を SHA-256 チェックサム付き `.tar.gz` で瞬時に出力・復元。インプロセス定期バックアップと世代ローテーションも標準装備。
* ⚡ **ミリ秒級のイベント駆動アーキテクチャ**: ポーリング待ちによるタイムラグを排し、SNMP Trap / Inform 受信と同時に CEL 条件評価を実行してシナリオを即座に進捗。
* 📐 **CEL (Common Expression Language) による宣言的評価**: `raw['spine1']['IF-MIB::ifOperStatus.1'] == 'up'` のような直感的で高速・型安全な条件判定。
* 🛡️ **Lease Lock によるターゲット保護**: 複数エンジニアや並行テストによるターゲット機器の競合や誤設定変更を自動でブロック。
* 📊 **統合オブザーバビリティ (VictoriaMetrics & Grafana)**: CPU・メモリ・帯域・SNMP テレメトリ・MIB テーブル・Trap ログをリアルタイム可視化する公式ダッシュボードを同梱。
* 💻 **スタンドアロン HTMX Web フロントエンド (musubi-web)**: 外部コンテナや Grafana に依存せず単一バイナリで稼働する軽量 Web UI。リアルタイム監視、対話型 YAML シナリオ作成・即時実行スタジオ、SSG 静的書き出しを完全エアギャップで提供。
* 🧩 **OpenAPI 3.1 & REST / SSE API 完備**: 全機能を標準化された RESTful API および SSE (Server-Sent Events) ストリームで外部公開。CLI (`musubi-cli`) も標準提供。

---

## 🏗️ システムアーキテクチャ (Architecture Overview)

Musubi は「モジュラーモノリス (Modular Monolith) ＆ マイクロサービス対応」アーキテクチャを採用しており、高スループットな非同期処理と明確なドメイン境界を備えています。

```mermaid
graph TB
    subgraph Clients["Clients & Visualization Layer"]
        CLI["Musubi CLI (musubi-cli)"]
        WebUI["Web Browser / REST Client"]
        Grafana["Grafana Dashboard (:3000)"]
        MusubiWeb["Standalone Web UI (musubi-web :3001)"]
    end

    subgraph MusubiServer["Musubi Core Engine (musubi-server :8080)"]
        Gateway["REST API & SSE Gateway\n(Gin / OpenAPI 3.1)"]
        Orchestrator["Scenario Orchestrator\n(DAG Engine & Pre-flight)"]
        CELEval["CEL Evaluator\n(State Condition Matcher)"]
        StateStore["State Repository\n(Raw & Derived State)"]
        LifecycleMgr["Lifecycle & Lease Lock\n(Target In-Use Protection)"]
        Collector["SNMP Collector & Listener\n(UDP 162 Trap/Inform & Poller)"]
        NotifHub["Notification Hub\n(Ring-buffer Event Streamer)"]
    end

    subgraph StorageLayer["Data & Telemetry Storage"]
        EntDB[("PostgreSQL / SQLite\n(Ent ORM Persistence)")]
        TSDB["VictoriaMetrics (:8428)\n(Prometheus-compatible TSDB)"]
    end

    subgraph NetworkTargets["Network Devices & Test Target Sets"]
        Device1["Spine / Leaf Switches"]
        Device2["Routers & Firewalls"]
        MockAgent["Pure-Go Mock SNMP Agent (:161)"]
    end

    %% Flow connections
    CLI --> Gateway
    WebUI --> Gateway
    Grafana --> TSDB
    Grafana --> Gateway
    MusubiWeb --> Gateway

    Gateway --> Orchestrator
    Gateway --> StateStore
    Gateway --> LifecycleMgr
    Gateway --> NotifHub

    Orchestrator --> CELEval
    Orchestrator --> LifecycleMgr
    Orchestrator --> StateStore
    Orchestrator --> Collector

    Collector --> StateStore
    Collector --> NotifHub
    Collector <--> NetworkTargets

    Gateway --> EntDB
    Gateway --> TSDB
```

---

## 📁 リポジトリ構成 (Repository Structure)

```
Musubi/
├── api/
│   └── openapi.yaml               # OpenAPI 3.1 API 完全定義仕様書
├── cmd/
│   ├── musubi-server/             # Musubi メインサーバーバイナリ
│   ├── musubi-web/                # スタンドアロン HTMX Web フロントエンド (UI / BFF)
│   ├── musubi-cli/                # 運用・自動化用 CLI ツール
│   └── mock-snmp-agent/           # テスト・検証用 Pure-Go Mock SNMP エージェント
├── deploy/
│   ├── grafana/                   # Grafana プロビジョニング設定 & 監視ダッシュボード
│   └── victoriametrics/           # VictoriaMetrics (TSDB) 設定
├── docs/
│   ├── user_manual.md             # 📖 エンドユーザー向け完全利用マニュアル
│   ├── architecture.md            # 🏛️ 詳細アーキテクチャ設計仕様書
│   ├── maintenance_guide.md       # 🔧 メンテナー向け保守・トラブルシューティングガイド
│   └── adr/                       # アーキテクチャ決定記録 (ADR)
├── ent/                           # Ent ORM スキーマ定義 & 自動生成コード
├── examples/                      # 実践サンプルシナリオ (8+リクエスト & Inform待ち等)
│   └── scenarios/                 # adhoc_8step_linkdown_recovery.yaml 等
├── internal/
│   ├── collector/                 # SNMP Trap/Inform リスナー & SNMP クライアント
│   ├── common/                    # 共通基盤 (errors, batcher, lifecycle, telemetry, notification)
│   ├── database/                  # DB 接続 & 初期シード管理
│   ├── gateway/                   # REST API ルーター & ミドルウェア
│   ├── orchestrator/              # シナリオパーサー, プリフライト検証, ジョブランナー
│   ├── state/                     # CEL 評価エンジン & 状態リポジトリ
│   ├── web/                       # HTMX フロントエンド、テンプレート、BFFクライアント、SSGエンジン
│   └── testutil/                  # テスト用ユーティリティ & Mock SNMP Agent
├── scripts/
│   ├── demo.sh                    # フルスタック動作確認用ワンコマンドデモ
│   └── docker_e2e.sh              # Docker Compose E2E 自動テストスイート
├── docker-compose.yml             # コンテナ一括起動用 Docker Compose 定義
├── Dockerfile                     # マルチステージビルド Dockerfile
├── Makefile                       # ビルド・テスト・静的解析自動化 Makefile
├── REQUIREMENTS.md                # 要件チェックリスト & 自己評価レポート
└── README.md                      # 本ドキュメント
```

---

## 🚀 クイックスタート (Quick Start)

### 1. Docker Compose での一括起動 (推奨)

```bash
# スタック全体のビルド & 起動 (Musubi, Mock Agent, VictoriaMetrics, Grafana)
docker compose up -d --build

# 起動状態のヘルスチェック
curl -s http://localhost:8080/v1/system/healths | jq .
```

* 🌐 **REST API & Swagger/OpenAPI**: `http://localhost:8080/v1/system/healthz`
* 📊 **Grafana ダッシュボード**: `http://localhost:3000/d/musubi-overview`
* 📈 **VictoriaMetrics TSDB**: `http://localhost:8428`

---

### 2. スタンドアロン即時起動 (SQLite モード)

外部 RDBMS やコンテナ環境を必要とせず、Musubi は組み込み SQLite により単一プロセスで自律動作します。

```bash
# 全バイナリを bin/ に一括ビルド
make build

# 設定ファイルを作成 (必要に応じて編集。無指定でもデフォルト SQLite で即起動)
cp config.example.yaml config.yaml

# サーバーの起動 (デフォルト: ./data/musubi.db を自動初期化・マイグレーション)
./bin/musubi-server

# 別ターミナルで Mock SNMP Agent を起動 (検証用)
./bin/mock-snmp-agent

# CLI ヘルプおよびサーバー疎通の確認
./bin/musubi-cli --help
curl -s http://localhost:8080/v1/system/healthz
```

> [!TIP]
> **PostgreSQL との切り替え**: `config.yaml` 内の `database.driver: "postgres"` と `database.dsn: "postgres://..."` を指定するか、環境変数 `DATABASE_DRIVER=postgres DATABASE_DSN="postgres://user:pass@host:5432/musubi?sslmode=disable"` を渡すだけで、コードの再ビルドなしにシームレスに切り替えられます。

---

### 3. スタンドアロン E2E 自動テストスイートの実行

純 Go スタック（Musubi Server + Mock SNMP Agent + CLI）により、外部コンテナなしでシナリオ実行・障害注入・バックアップ＆リストア復元までの E2E テストを瞬時に検証できます：

```bash
make sqlite-e2e
```

---

### 4. スタンドアロン HTMX Web フロントエンドの起動 & 画面検証

Grafana やコンテナスタックを必要としない閉域・軽量環境でも、純 Go 製の `musubi-web` によりブラウザベースの監視ダッシュボードとシナリオ作成スタジオが利用可能です：

```bash
# ワンコマンドで一括起動 (Mock Agent + Core Server + Web UI)
make run
# -> ブラウザで http://localhost:3001 を開く

# または Web サーバーのみ単体起動 (ポート 3001)
./bin/musubi-web --port 3001 --api-endpoint http://localhost:8080

# 静的サイト生成 (SSG) による完全オフライン HTML エクスポート
./bin/musubi-web --ssg-export ./dist

# ヘッドレス Chrome による E2E UI 自動検証 & スナップショット生成
make frontend-e2e
```

---

### 5. ワンコマンド デモスクリプトの実行 (Docker 環境)

スタックの起動から、認証プロファイル作成、ターゲット登録、シナリオ登録、ジョブ実行までを完全自動で体験できます：

```bash
./scripts/demo.sh
```

---

## 💡 基本的な使い方 (Basic Usage Workflow)

```mermaid
sequenceDiagram
    autonumber
    actor User as オペレーター / CI
    participant CLI as musubi-cli
    participant API as musubi-server
    participant Device as ネットワーク機器 (SNMP)

    Note over User,API: 1. 準備フェーズ
    User->>CLI: credentials create (SNMP v3認証情報)
    CLI->>API: POST /v1/credentials
    User->>CLI: targets create (機器IP・ポート・ラベル)
    CLI->>API: POST /v1/targets
    User->>CLI: scenarios import -f scenario.yaml
    CLI->>API: POST /v1/scenarios

    Note over User,Device: 2. 試験実行フェーズ
    User->>CLI: scenarios run --name bgp-check
    CLI->>API: POST /v1/scenarios/{name}/runs
    API->>API: ターゲット排他ロック獲得 (Lease Lock)
    API->>Device: SNMP GET / SET 実行
    Device-->>API: SNMP Trap / Inform 送信
    API->>API: CEL 式による状態評価 (wait.until)
    API-->>User: SSE リアルタイム進捗通知 / Grafana 可視化
    API->>API: ロック解放 & Teardown 実行 (完了)
```

### ステップ 1: 認証プロファイル & ターゲット登録
```bash
# SNMP v3 認証プロファイル作成
./bin/musubi-cli credentials create \
  --name "v3-admin" \
  --version "v3" \
  --sec-level "authPriv" \
  --username "admin" \
  --auth-proto "SHA256" --auth-pass "AuthPass123!" \
  --priv-proto "AES"    --priv-pass "PrivPass123!"

# ターゲット機器登録
./bin/musubi-cli targets create \
  --name "spine1" \
  --host "192.168.10.1" \
  --port 161 \
  --credential "v3-admin" \
  --labels "role=spine,site=dc1"
```

### ステップ 2: シナリオ YAML の作成と登録
```yaml
# scenarios/linkdown.yaml
name: "spine1-failover-test"
target_locks: ["spine1"]
steps:
  - id: "check_link_up"
    target: "spine1"
    wait:
      until: "raw['spine1']['IF-MIB::ifOperStatus.1'] == 'up'"
      timeout: "5s"
  - id: "inject_link_down"
    target: "spine1"
    action: "action.snmp_set"
    params:
      oid: "1.3.6.1.2.1.2.2.1.7.1"
      type: "int"
      value: 2
teardown:
  - id: "restore_link"
    target: "spine1"
    action: "action.snmp_set"
    params:
      oid: "1.3.6.1.2.1.2.2.1.7.1"
      type: "int"
      value: 1
```

```bash
# シナリオのインポート
./bin/musubi-cli scenarios import --file ./scenarios/linkdown.yaml
```

### ステップ 3: シナリオ実行 & 進捗確認
```bash
# シナリオの実行
./bin/musubi-cli scenarios run --name "spine1-failover-test"

# ジョブのステータス & ログ確認
./bin/musubi-cli jobs status --id "<JOB_ID>"
./bin/musubi-cli jobs logs --id "<JOB_ID>"
```

### ステップ 4: ワンショット・オンデマンド シナリオ直接実行 (Ad-hoc Execution)
繰り返されない1回限りのテストやCI/CDからのオンデマンド試験では、**シナリオ登録と実行を分けずに1度のAPI呼び出しで直接実行** できます。シナリオ一覧を汚染せず、各種ログ（Job履歴、状態遷移ログ、監査ログ）を漏れなく自動記録します。

```bash
# 8リクエスト以上 & SNMP Inform-Request 受信待ちを含むサンプルシナリオの同期ワンショット実行
curl -X POST http://localhost:8080/v1/scenarios/adhoc \
  -H "Content-Type: application/json" \
  -d '{
    "name": "adhoc-8step-linkdown-recovery",
    "wait": true,
    "inputs": { "target": "spine1" },
    "dsl_yaml": "'"$(cat examples/scenarios/adhoc_8step_linkdown_recovery.yaml | sed 's/"/\\"/g' | awk '{printf "%s\\n", $0}')"'"
  }'
```
**レスポンス (`200 OK`):**
```json
{
  "job_id": "job-adhoc-1757112000000000",
  "scenario_id": "adhoc-8step-linkdown-recovery",
  "status": "SUCCESS",
  "duration_ms": 135,
  "locked_targets": ["spine1"],
  "stream_url": "/v1/events/streams?topics=job.step_advanced&job_id=job-adhoc-1757112000000000"
}
```

### ステップ 5: システムバックアップ ＆ トランザクションリストア

全ターゲット、認証情報、シナリオ定義、バージョン履歴、Job 履歴、監査ログなどの全エンティティを、SHA-256 チェックサム付き `.tar.gz` アーカイブとしてバックアップおよび復元可能です。

```bash
# 1. バックアップの作成 (CLI)
./bin/musubi-cli backup create --output ./my-backup.tar.gz

# または REST API 経由でのバックアップ作成 & ダウンロード
BACKUP_INFO=$(curl -s -X POST http://localhost:8080/v1/system/backups)
DOWNLOAD_URL=$(echo "$BACKUP_INFO" | jq -r .download_url)
curl -s -O "http://localhost:8080${DOWNLOAD_URL}"

# 2. バックアップからの復元 (トランザクション内で既存データを安全に置換)
./bin/musubi-cli backup restore --archive ./my-backup.tar.gz
```

> [!NOTE]
> `config.yaml` の `backup.enabled: true`（デフォルト有効）により、設定されたインターバル（デフォルト 1時間）で自動バックアップと世代数ローテーション（最新 7 世代保持）がバックグラウンドで自律実行されます。

---

## 📊 Grafana モニタリングダッシュボード & 対話型リアルタイム検索

Musubi には、VictoriaMetrics (TSDB) および PostgreSQL と連携した公式 Grafana ダッシュボードがプリセットされています。システムリソース、リアルタイム SNMP テレメトリ、MIB キャッシュ、シナリオ実行履歴、API 監査ログを一元監視できます。

* **ダッシュボード URL**: `http://localhost:3000/d/musubi-overview`

![Musubi Grafana Dashboard](docs/images/grafana_dashboard.png)

### 主な監視パネルと対話型フィルタリング機能
- **🎛️ ダッシュボード上部の対話型フィルター (Variables)**:
  - **`Target`**: ドロップダウンから対象機器（`All`, `spine1`, `spine2` 等）を即座に絞り込み
  - **`Trigger`**: 状態遷移の契機（`All`, `TRAP`, `INFORM`, `BULK_GET`, `POLLING`, `SET`, `API`）で抽出
  - **`Status`**: ジョブ実行ステータス（`All`, `SUCCESS`, `FAILED`, `RUNNING`, `QUEUED`, `ABORTED`）で選別
  - **`Search`**: フリーテキストによる部分一致検索（OID、MIB名、シナリオ名、実行者など）
  - **時間範囲セレクター**: 右上の Grafana 標準タイムピッカーと連動した期間指定検索（`$__timeFilter`）
- **🖥️ システムリソース & ネットワーク帯域**: CPU使用率、メモリ割り当て（Heap/Sys/RSS）、HTTP/SNMP帯域幅、Goroutine稼働数
- **🎯 ターゲット別 SNMP テレメトリ & MIB データキャッシュ**: IF-MIB, IP-MIB, SNMPv2-MIB, OSPF-MIB, BGP4-MIB などの最新値・前回値・取得元
- **⚡ シナリオ実行履歴 & 監査ログ (2000件+ ページネーション対応)**: 各テーブルパネルに 25件/ページのページネーションとインラインソート・検索を装備し、大量レコードでも軽快にブラウジング可能

---

## 💻 スタンドアロン HTMX Web フロントエンド (musubi-web)

Musubi は、外部コンテナや Grafana、VictoriaMetrics を利用できない閉域環境や開発ローカル環境向けに、**純 Go + HTMX による軽量・高機能なスタンドアロン Web フロントエンド (`cmd/musubi-web`)** を標準提供しています。

* **アクセス URL**: `http://localhost:3001`
* **設計仕様・意思決定**: [ADR-0003: Standalone HTMX Frontend Architecture](docs/adr/0003-standalone-htmx-frontend-architecture.md)

### 1. 統合モニタリングダッシュボード (Grafana 代替)
Grafana で可視化されている全メトリクス（CPU/メモリ/Goroutineリソース、SNMPトラフィックレート、ターゲット機器一覧、リアルタイム MIB キャッシュ、シナリオ実行履歴、API 監査ログ）を、HTMX (`hx-trigger="every 3s"`) によるミリ秒級の自動ポーリング更新でブラウザに表示します。

![Musubi Web Dashboard](docs/images/frontend_dashboard.png)

### 2. シナリオ対話作成・即時実行スタジオ (Scenario Studio)
YAML シナリオの対話型エディタ、プリセット読み込み、ワンクリック構文プリフライト検証、およびターゲット排他ロックと連動したワンショット直接実行 (`POST /v1/scenarios/adhoc`) を備えています。実行後は HTMX がジョブの進捗と実行ログをリアルタイムに自動追尾します。

![Musubi Scenario Studio](docs/images/frontend_scenarios.png)

### 3. 主な特長
- 🔒 **完全エアギャップ対応**: HTMX 1.9.12 および CSS/JS は Go バイナリ内に `embed.FS` でバンドルされており、インターネット接続や外部 CDN 依存は一切ありません。
- 📦 **SSG (Static Site Generation) サポート**: `./bin/musubi-web --ssg-export ./dist` を実行することで、監査証跡や静的確認用のスタンドアロン HTML/CSS/JS を一括書き出し可能。
- 🧪 **自動 E2E UI 検証 & スナップショット**: `make frontend-e2e` コマンドにより、ヘッドレス Chrome による全画面の自動テスト・解像度 1920x1280 のスナップショット生成・HTML レポート出力 (`test_reports/frontend_e2e_report.html`) が完結します。

---

## ⚡ 大規模MIB反映 & 高多重負荷ベンチマーク実測結果 (Benchmark Results)

Musubi の高性能・低遅延特性を検証するため、**Apple M2 (8 Cores: 4P+4E) / 16.0 GB RAM / macOS arm64** 環境にて実機負荷ベンチマークを実施しました。詳細は [負荷・性能ベンチマーク試験記録](docs/load_test_report.md) をご参照ください。

### 1. 2048 OID Bulk-Get / Walk ステータス反映試験
単一エージェントから 2048 個の MIB OID（256 インターフェース × 8 属性）を一括取得し、内部状態リポジトリ (`stateRepo`) へ反映する性能を測定。

| 測定項目 | 実測値 | 判定 |
| :--- | :--- | :--- |
| **対象 OID 総数** | **2048 OIDs** | - |
| **反映確認 OID 数** | **2048 / 2048 OIDs** | **100.0% 完全反映 (PASS)** |
| **処理所要時間 (P50)** | **24.09 ms** | 超高速 (P95: 25.16 ms / Avg: 24.34 ms) |
| **OID 取得スループット** | **84,146.38 OIDs/sec** | 秒間 8.4 万 OID 処理 |
| **CEL 式評価レイテンシ** | **90.35 µs / query** | サブミリ秒 (< 0.1ms) で即時判定 |
| **メモリ消費量 (Heap In-Use)** | **4.07 MB** | 16GB Spec に対し 0.03% 未満 |

### 2. 12 Agent 一斉並行シナリオ実行 (3,072 OIDs) 負荷試験
12 台の独立した SNMP エージェント（各 256 OIDs）に対して、12 本のシナリオジョブ（**Bulk-Get 256 OIDs → SNMP SET 障害注入 → Inform-Request ACK 待ち**）を一斉並行投入。

| 測定項目 | 実測値 | 判定・備考 |
| :--- | :--- | :--- |
| **同時並行 Agent 数** | **12 Agents** | 12 並列同時実行 |
| **同時処理 OID 総数** | **3,072 OIDs** | 256 OIDs × 12 Agents |
| **ジョブ成功率** | **60 / 60 (100.0%)** | **エラー 0 件 (PASS)** (5反復測定) |
| **一斉実行 総合所要時間** | **93.73 ms** | 全 12 ジョブ並列完了時間 |
| **ジョブレイテンシ (Min / P50 / P95 / Max)** | **5.17 ms / 10.55 ms / 41.11 ms / 41.17 ms** | 中央値 10.55ms の高速応答 |
| **ジョブ実行スループット** | **640.11 jobs/sec** | 高多重並行処理 |
| **OID 処理スループット** | **163,869.13 OIDs/sec** | 秒間 16 万 OID 処理 |
| **メモリ消費量 (Heap In-Use)** | **10.02 MB** | 16GB Spec に対し 0.06% 未満 |

```bash
# ローカル環境でのベンチマーク再実行コマンド
make benchmark
```

---

## 📚 ドキュメント一覧 (Documentation Index)

| ドキュメント | 対象読者 | 主な内容 |
| :--- | :--- | :--- |
| 📖 [ユーザー利用マニュアル](docs/user_manual.ja.md) | 利用者・オペレーター | 実行方法、シナリオ作成詳細、CEL式リファレンス、運用手順、トラブルシューティング |
| 🏛️ [アーキテクチャ設計仕様書](docs/architecture.ja.md) | 設計者・アーキテクト | モジュラーモノリス設計、ドメイン境界、シーケンス図、ライフサイクル置換表 |
| 🔧 [メンテナー向け保守ガイド](docs/maintenance_guide.ja.md) | メンテナー・開発者 | 内部実装構造、カバレッジ基準 (80%+)、静的解析、デバッグ手順 |
| 🚀 [負荷・性能ベンチマーク試験記録](docs/load_test_report.ja.md) | アーキテクト・評価者 | 2048 OID 反映試験、12 Agent × 256 OID 高多重シナリオ負荷試験実測データ (Apple M2) |
| 📄 [OpenAPI 3.1 仕様書](api/openapi.yaml) | API 連携開発者 | RESTful API エンドポイント、リクエスト/レスポンス JSON スキーマ定義 |

---

## ⚙️ 開発・検証コマンド一覧 (Development Commands)

| コマンド | 説明 |
| :--- | :--- |
| `make run` | Mock Agent + Core Server (SQLite) + HTMX Web UI を一括起動（スタンドアロン・ポート衝突自動回避） |
| `make fmt` | ソースコードのフォーマット (`go fmt` / リンター自動修正) |
| `make lint` | `golangci-lint` による全パッケージの厳格な静的解析 |
| `make test` | データ競合検知 (`-race`) および 80% 基準カバレッジ測定付きテスト実行 |
| `make pcap-verify` | SNMP Bulk-Get / SET / Inform フローの自動実行と PCAP パケット構造解析 |
| `make benchmark` | 大規模 MIB 反映 (2048 OID) & 12 Agent 並列負荷ベンチマーク実行とレポート生成 |
| `make build` | `bin/` 配下への全実行可能バイナリ (`musubi-server`, `musubi-cli`, `mock-snmp-agent`, `musubi-web`) コンパイル |
| `make frontend-e2e`| ヘッドレス Chrome による HTMX フロントエンド E2E 自動検証 & スナップショット生成 |
| `make e2e-report` | Go 単体・E2E テスト実行と GitHub Pages 向けサニタイズ済み HTML レポート (`test_reports/index.html`) 生成 |
| `make workflow-check` | GitHub Actions ワークフロー YAML の構文検証 |
| `make ssg-build` | オフライン閲覧・監査証跡用 HTML 静的サイト生成 (SSG) |
| `make docker-e2e` | Docker Compose 環境での E2E 自動検証スクリプト実行 |
| `make sqlite-e2e` | 純 Go スタック（SQLite + Mock Agent）によるスタンドアロン E2E 自動検証スクリプト実行 |
| `make openapi-lint` | Spectral による OpenAPI 3.1 スキーマ文法検証 |
| `make check` | `.claude/skills/` カスタムスキルのフロントマター・構文検証 |
| `make install-all` | カスタムスキルを Claude / Antigravity 環境へ一括同期 |
| `make clean` | 一時ファイル、バイナリ成果物、テストキャッシュの削除 |

> 📊 **E2E テストダッシュボード (GitHub Pages)**: `main` ブランチへのプッシュ時、CI パイプライン（`.github/workflows/ci.yml`）が `make e2e-report` を実行し、機密マスキング済み HTML レポートと実行履歴を GitHub Pages（`https://sh0jitmy.github.io/Musubi/`）へ自動公開します。

---

## 📄 ライセンス (License)

本プロジェクトは **Apache License 2.0** の下で公開されています。詳細については [LICENSE](LICENSE) ファイルをご参照ください。
