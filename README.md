# Musubi - Air-gapped SNMP Scenario Orchestrator

> **Language:** **English** | [日本語](README.ja.md)

[![CI](https://github.com/sh0jitmy/Musubi/actions/workflows/ci.yml/badge.svg)](https://github.com/sh0jitmy/Musubi/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/sh0jitmy/Musubi)](https://goreportcard.com/report/github.com/sh0jitmy/Musubi)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![OpenAPI 3.1](https://img.shields.io/badge/OpenAPI-3.1.0-green.svg)](api/openapi.yaml)

**Musubi** is a **high-reliability, high-performance, event-driven SNMP network automated testing and state monitoring platform** designed for autonomous operation in air-gapped (completely isolated) environments.

Across multiple SNMP Agents (network devices such as routers, switches, and servers), Musubi provides automated testing based on declarative YAML scenarios, real-time verification triggered by SNMP Trap / Inform messages, type-safe state evaluation via CEL (Common Expression Language), and device protection through exclusive lease locks.

---

## 🌟 Key Features

* 🔒 **Air-gapped & Zero External Dependencies**: Operates completely self-contained via a single binary or Docker Compose even in isolated lab environments with no internet access.
* 💾 **Flexible SQLite / PostgreSQL Switching**: Runs completely standalone with embedded SQLite—no Docker or external database required—and seamlessly switches to production PostgreSQL via `config.yaml` or environment variables.
* 📦 **Reliable Backup & Restore**: Exports and restores all entities (configuration, credentials, scenarios, execution history, logs) into a `.tar.gz` archive with SHA-256 checksum verification. Includes built-in in-process scheduled backups and generational rotation.
* ⚡ **Millisecond-Scale Event-Driven Architecture**: Eliminates polling latency by evaluating CEL conditions immediately upon receiving SNMP Trap / Inform messages to advance scenarios in real time.
* 📐 **Declarative Evaluation with CEL (Common Expression Language)**: Intuitive, fast, and type-safe condition matching such as `raw['spine1']['IF-MIB::ifOperStatus.1'] == 'up'`.
* 🛡️ **Target Protection via Lease Lock**: Automatically prevents conflicting operations and accidental configuration changes on target devices caused by multiple engineers or concurrent tests.
* 📊 **Integrated Observability (VictoriaMetrics & Grafana)**: Ships with an official Grafana dashboard visualizing CPU, memory, bandwidth, SNMP telemetry, MIB tables, and Trap logs in real time.
* 💻 **Standalone HTMX Web Frontend (musubi-web)**: Lightweight, single-binary Web UI with zero dependency on external containers or Grafana. Provides real-time monitoring, an interactive YAML Scenario Studio with instant execution, and offline SSG export in fully air-gapped environments.
* 🧩 **Complete OpenAPI 3.1 & REST / SSE API**: Exposes all capabilities via a standardized RESTful API and SSE (Server-Sent Events) streams, accompanied by a standard CLI (`musubi-cli`).

---

## 🏗️ Architecture Overview

Musubi adopts a "Modular Monolith & Microservice-Ready" architecture featuring high-throughput asynchronous processing and clear domain boundaries.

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

## 📁 Repository Structure

```
Musubi/
├── api/
│   └── openapi.yaml               # Complete OpenAPI 3.1 API specification
├── cmd/
│   ├── musubi-server/             # Musubi main server binary
│   ├── musubi-web/                # Standalone HTMX Web frontend (UI / BFF)
│   ├── musubi-cli/                # Operations & automation CLI tool
│   └── mock-snmp-agent/           # Pure-Go Mock SNMP Agent for testing & verification
├── deploy/
│   ├── grafana/                   # Grafana provisioning config & monitoring dashboards
│   └── victoriametrics/           # VictoriaMetrics (TSDB) configuration
├── docs/
│   ├── user_manual.md             # Complete end-user manual
│   ├── architecture.md            # Detailed architecture design specification
│   ├── maintenance_guide.md       # Maintainer operations & troubleshooting guide
│   └── adr/                       # Architecture Decision Records (ADR)
├── ent/                           # Ent ORM schema definitions & generated code
├── examples/                      # Practical sample scenarios (8+ requests, Inform wait, etc.)
│   └── scenarios/                 # adhoc_8step_linkdown_recovery.yaml, etc.
├── internal/
│   ├── collector/                 # SNMP Trap/Inform listener & SNMP client
│   ├── common/                    # Shared infrastructure (errors, batcher, lifecycle, telemetry, notification)
│   ├── database/                  # DB connection & initial seed management
│   ├── gateway/                   # REST API router & middleware
│   ├── orchestrator/              # Scenario parser, pre-flight validation, job runner
│   ├── state/                     # CEL evaluation engine & state repository
│   ├── web/                       # HTMX frontend, templates, BFF client, SSG engine
│   └── testutil/                  # Test utilities & Mock SNMP Agent
├── scripts/
│   ├── demo.sh                    # One-command full-stack verification demo
│   └── docker_e2e.sh              # Docker Compose automated E2E test suite
├── docker-compose.yml             # Docker Compose definition for full-stack startup
├── Dockerfile                     # Multi-stage build Dockerfile
├── Makefile                       # Build, test, and static analysis automation Makefile
├── REQUIREMENTS.md                # Requirements checklist & self-evaluation report
└── README.md                      # This document
```

---

## 🚀 Quick Start

### 1. Full-Stack Startup with Docker Compose (Recommended)

```bash
# Build & start the entire stack (Musubi, Mock Agent, VictoriaMetrics, Grafana)
docker compose up -d --build

# Check startup health status
curl -s http://localhost:8080/v1/system/healths | jq .
```

* 🌐 **REST API & Swagger/OpenAPI**: `http://localhost:8080/v1/system/healthz`
* 📊 **Grafana Dashboard**: `http://localhost:3000/d/musubi-overview`
* 📈 **VictoriaMetrics TSDB**: `http://localhost:8428`

---

### 2. Standalone Instant Startup (SQLite Mode)

Without requiring an external RDBMS or container runtime, Musubi runs autonomously as a single process using embedded SQLite.

```bash
# Build all binaries into bin/
make build

# Create configuration file (edit as needed; starts immediately with default SQLite even if omitted)
cp config.example.yaml config.yaml

# Start the server (auto-initializes and migrates ./data/musubi.db by default)
./bin/musubi-server

# Start the Mock SNMP Agent in another terminal (for verification)
./bin/mock-snmp-agent

# Verify CLI help and server connectivity
./bin/musubi-cli --help
curl -s http://localhost:8080/v1/system/healthz
```

> [!TIP]
> **Switching to PostgreSQL**: Simply set `database.driver: "postgres"` and `database.dsn: "postgres://..."` in `config.yaml`, or pass the environment variables `DATABASE_DRIVER=postgres DATABASE_DSN="postgres://user:pass@host:5432/musubi?sslmode=disable"`, to switch seamlessly without rebuilding the binary.

---

### 3. Running the Standalone E2E Automated Test Suite

Using the pure-Go stack (Musubi Server + Mock SNMP Agent + CLI), you can instantly run end-to-end verification covering scenario execution, fault injection, and backup & restore without external containers:

```bash
make sqlite-e2e
```

---

### 4. Starting & Verifying the Standalone HTMX Web Frontend

Even in isolated or lightweight environments where Grafana or a container stack is unavailable, the pure-Go `musubi-web` binary provides a browser-based monitoring dashboard and Scenario Studio:

```bash
# One-command full startup (Mock Agent + Core Server + Web UI)
make run
# -> Open http://localhost:3001 in your browser

# Or start only the Web server standalone (port 3001)
./bin/musubi-web --port 3001 --api-endpoint http://localhost:8080

# Fully offline HTML export via Static Site Generation (SSG)
./bin/musubi-web --ssg-export ./dist

# Automated headless Chrome E2E UI verification & snapshot generation
make frontend-e2e
```

---

### 5. Running the One-Command Demo Script (Docker Environment)

Experience the entire workflow—from stack startup to credential profile creation, target registration, scenario import, and job execution—fully automated:

```bash
./scripts/demo.sh
```

---

## 💡 Basic Usage Workflow

```mermaid
sequenceDiagram
    autonumber
    actor User as Operator / CI
    participant CLI as musubi-cli
    participant API as musubi-server
    participant Device as Network Device (SNMP)

    Note over User,API: 1. Preparation Phase
    User->>CLI: credentials create (SNMP v3 credentials)
    CLI->>API: POST /v1/credentials
    User->>CLI: targets create (device IP, port, labels)
    CLI->>API: POST /v1/targets
    User->>CLI: scenarios import -f scenario.yaml
    CLI->>API: POST /v1/scenarios

    Note over User,Device: 2. Test Execution Phase
    User->>CLI: scenarios run --name bgp-check
    CLI->>API: POST /v1/scenarios/{name}/runs
    API->>API: Acquire Exclusive Target Lock (Lease Lock)
    API->>Device: Execute SNMP GET / SET
    Device-->>API: Send SNMP Trap / Inform
    API->>API: Evaluate State via CEL Expression (wait.until)
    API-->>User: SSE Real-Time Progress / Grafana Visualization
    API->>API: Release Lock & Run Teardown (Complete)
```

### Step 1: Register Credential Profile & Target
```bash
# Create an SNMP v3 credential profile
./bin/musubi-cli credentials create \
  --name "v3-admin" \
  --version "v3" \
  --sec-level "authPriv" \
  --username "admin" \
  --auth-proto "SHA256" --auth-pass "AuthPass123!" \
  --priv-proto "AES"    --priv-pass "PrivPass123!"

# Register a target device
./bin/musubi-cli targets create \
  --name "spine1" \
  --host "192.168.10.1" \
  --port 161 \
  --credential "v3-admin" \
  --labels "role=spine,site=dc1"
```

### Step 2: Author and Register a Scenario YAML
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
# Import the scenario
./bin/musubi-cli scenarios import --file ./scenarios/linkdown.yaml
```

### Step 3: Run the Scenario & Inspect Progress
```bash
# Run the scenario
./bin/musubi-cli scenarios run --name "spine1-failover-test"

# Check job status & logs
./bin/musubi-cli jobs status --id "<JOB_ID>"
./bin/musubi-cli jobs logs --id "<JOB_ID>"
```

### Step 4: One-Shot On-Demand Direct Scenario Execution (Ad-hoc Execution)
For non-repeating one-off tests or on-demand CI/CD checks, you can **execute a scenario directly in a single API call without separating registration and execution**. This keeps the scenario list clean while automatically recording all logs (job history, state transition logs, and audit logs).

```bash
# Synchronous one-shot execution of a sample scenario with 8+ requests & SNMP Inform-Request wait
curl -X POST http://localhost:8080/v1/scenarios/adhoc \
  -H "Content-Type: application/json" \
  -d '{
    "name": "adhoc-8step-linkdown-recovery",
    "wait": true,
    "inputs": { "target": "spine1" },
    "dsl_yaml": "'"$(cat examples/scenarios/adhoc_8step_linkdown_recovery.yaml | sed 's/"/\\"/g' | awk '{printf "%s\\n", $0}')"'"
  }'
```
**Response (`200 OK`):**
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

### Step 5: System Backup & Transactional Restore

All entities—targets, credentials, scenario definitions, version history, job history, and audit logs—can be backed up and restored as a `.tar.gz` archive with a SHA-256 checksum.

```bash
# 1. Create a backup (CLI)
./bin/musubi-cli backup create --output ./my-backup.tar.gz

# Or create & download a backup via REST API
BACKUP_INFO=$(curl -s -X POST http://localhost:8080/v1/system/backups)
DOWNLOAD_URL=$(echo "$BACKUP_INFO" | jq -r .download_url)
curl -s -O "http://localhost:8080${DOWNLOAD_URL}"

# 2. Restore from backup (safely replaces existing data inside a single transaction)
./bin/musubi-cli backup restore --archive ./my-backup.tar.gz
```

> [!NOTE]
> With `backup.enabled: true` in `config.yaml` (enabled by default), automatic background backups run at the configured interval (default: 1 hour) with generational rotation (retaining the latest 7 generations).

---

## 📊 Grafana Monitoring Dashboard & Interactive Real-Time Search

Musubi includes a pre-configured official Grafana dashboard integrated with VictoriaMetrics (TSDB) and PostgreSQL. It provides centralized monitoring of system resources, real-time SNMP telemetry, MIB caches, scenario execution history, and API audit logs.

* **Dashboard URL**: `http://localhost:3000/d/musubi-overview`

![Musubi Grafana Dashboard](docs/images/grafana_dashboard.png)

### Key Monitoring Panels & Interactive Filtering
- **🎛️ Interactive Top-Bar Filters (Variables)**:
  - **`Target`**: Instantly filter by target device (`All`, `spine1`, `spine2`, etc.) from a dropdown
  - **`Trigger`**: Filter by state transition trigger (`All`, `TRAP`, `INFORM`, `BULK_GET`, `POLLING`, `SET`, `API`)
  - **`Status`**: Filter by job execution status (`All`, `SUCCESS`, `FAILED`, `RUNNING`, `QUEUED`, `ABORTED`)
  - **`Search`**: Free-text substring search (OID, MIB name, scenario name, actor, etc.)
  - **Time Range Selector**: Time-bounded queries synchronized with Grafana's standard top-right time picker (`$__timeFilter`)
- **🖥️ System Resources & Network Bandwidth**: CPU usage, memory allocation (Heap/Sys/RSS), HTTP/SNMP bandwidth, and active Goroutine count
- **🎯 Per-Target SNMP Telemetry & MIB Data Cache**: Latest value, previous value, and acquisition source for IF-MIB, IP-MIB, SNMPv2-MIB, OSPF-MIB, BGP4-MIB, and more
- **⚡ Scenario Execution History & Audit Logs (2,000+ Record Pagination)**: Each table panel supports 25 rows/page pagination with inline sorting and search for responsive browsing even at high record volumes

---

## 💻 Standalone HTMX Web Frontend (musubi-web)

For isolated or local development environments where external containers, Grafana, or VictoriaMetrics are not available, Musubi provides a **lightweight, feature-rich standalone Web frontend built with pure Go + HTMX (`cmd/musubi-web`)**.

* **Access URL**: `http://localhost:3001`
* **Design Specification & ADR**: [ADR-0003: Standalone HTMX Frontend Architecture](docs/adr/0003-standalone-htmx-frontend-architecture.md)

### 1. Unified Monitoring Dashboard (Grafana Alternative)
Displays all metrics visualized in Grafana (CPU/memory/Goroutine resources, SNMP traffic rates, target device inventory, real-time MIB cache, scenario execution history, and API audit logs) in the browser with millisecond-grade automatic polling updates via HTMX (`hx-trigger="every 3s"`).

![Musubi Web Dashboard](docs/images/frontend_dashboard.png)

### 2. Interactive Scenario Authoring & Instant Execution Studio (Scenario Studio)
Includes an interactive YAML scenario editor, preset loading, one-click syntax pre-flight validation, and one-shot direct execution (`POST /v1/scenarios/adhoc`) integrated with exclusive target lease locking. Once started, HTMX automatically tracks job progress and execution logs in real time.

![Musubi Scenario Studio](docs/images/frontend_scenarios.png)

### 3. Key Highlights
- 🔒 **Fully Air-Gapped**: HTMX 1.9.12 and all CSS/JS assets are bundled inside the Go binary via `embed.FS`, eliminating any internet connection or external CDN dependency.
- 📦 **SSG (Static Site Generation) Support**: Running `./bin/musubi-web --ssg-export ./dist` exports standalone HTML/CSS/JS bundles for audit evidence or offline static review.
- 🧪 **Automated E2E UI Verification & Snapshots**: `make frontend-e2e` runs automated headless Chrome tests across all screens, captures 1920x1280 snapshots, and generates an HTML report (`test_reports/frontend_e2e_report.html`).

---

## ⚡ Large-Scale MIB Ingestion & High-Concurrency Load Benchmark Results

To verify Musubi's high-performance and low-latency characteristics, hardware load benchmarks were executed on an **Apple M2 (8 Cores: 4P+4E) / 16.0 GB RAM / macOS arm64** machine. See the [Load & Performance Benchmark Test Report](docs/load_test_report.md) for full details.

### 1. 2048 OID Bulk-Get / Walk State Ingestion Test
Measures the performance of fetching 2,048 MIB OIDs (256 interfaces × 8 attributes) in bulk from a single agent and ingesting them into the internal state repository (`stateRepo`).

| Metric | Measured Value | Result |
| :--- | :--- | :--- |
| **Total Target OIDs** | **2048 OIDs** | - |
| **Verified Ingested OIDs** | **2048 / 2048 OIDs** | **100.0% Complete Ingestion (PASS)** |
| **Processing Time (P50)** | **24.09 ms** | Ultra-fast (P95: 25.16 ms / Avg: 24.34 ms) |
| **OID Ingestion Throughput** | **84,146.38 OIDs/sec** | 84K+ OIDs/sec |
| **CEL Evaluation Latency** | **90.35 µs / query** | Sub-millisecond (< 0.1ms) evaluation |
| **Memory Usage (Heap In-Use)** | **4.07 MB** | < 0.03% of 16GB RAM |

### 2. 12-Agent Concurrent Scenario Execution (3,072 OIDs) Load Test
Simultaneously dispatches 12 scenario jobs (**Bulk-Get 256 OIDs → SNMP SET fault injection → Inform-Request ACK wait**) in parallel against 12 independent SNMP agents (256 OIDs each).

| Metric | Measured Value | Result / Notes |
| :--- | :--- | :--- |
| **Concurrent Agents** | **12 Agents** | 12-way parallel execution |
| **Total Concurrent OIDs** | **3,072 OIDs** | 256 OIDs × 12 Agents |
| **Job Success Rate** | **60 / 60 (100.0%)** | **0 errors (PASS)** (5 iterations) |
| **Total Concurrent Wall Time** | **93.73 ms** | Completion time for all 12 parallel jobs |
| **Job Latency (Min / P50 / P95 / Max)** | **5.17 ms / 10.55 ms / 41.11 ms / 41.17 ms** | Fast 10.55ms median response |
| **Job Execution Throughput** | **640.11 jobs/sec** | High-concurrency parallel processing |
| **OID Processing Throughput** | **163,869.13 OIDs/sec** | 160K+ OIDs/sec |
| **Memory Usage (Heap In-Use)** | **10.02 MB** | < 0.06% of 16GB RAM |

```bash
# Re-run benchmarks locally
make benchmark
```

---

## 📚 Documentation Index

| Document | Target Audience | Contents |
| :--- | :--- | :--- |
| 📖 [User Manual](docs/user_manual.md) | Users & Operators | Execution guide, scenario authoring details, CEL reference, operations, troubleshooting |
| 🏛️ [Architecture Design Specification](docs/architecture.md) | Designers & Architects | Modular monolith design, domain boundaries, sequence diagrams, lifecycle state matrix |
| 🔧 [Maintainer Guide](docs/maintenance_guide.md) | Maintainers & Developers | Internal implementation structure, coverage standards (80%+), static analysis, debugging |
| 🚀 [Load & Performance Benchmark Report](docs/load_test_report.md) | Architects & Evaluators | 2048 OID ingestion test, 12-Agent × 256 OID high-concurrency benchmark data (Apple M2) |
| 📄 [OpenAPI 3.1 Specification](api/openapi.yaml) | API Integrators | RESTful API endpoints, request/response JSON schema definitions |

---

## ⚙️ Development Commands

| Command | Description |
| :--- | :--- |
| `make run` | Start Mock Agent + Core Server (SQLite) + HTMX Web UI together (standalone with automatic port conflict avoidance) |
| `make fmt` | Format source code (`go fmt` / linter auto-fixes) |
| `make lint` | Strict static analysis across all packages via `golangci-lint` |
| `make test` | Run tests with race detection (`-race`) and 80% coverage threshold enforcement |
| `make pcap-verify` | Automated SNMP Bulk-Get / SET / Inform flow execution and PCAP packet structure analysis |
| `make benchmark` | Run large-scale MIB ingestion (2048 OID) & 12-Agent parallel load benchmarks and generate reports |
| `make build` | Compile all executable binaries (`musubi-server`, `musubi-cli`, `mock-snmp-agent`, `musubi-web`) into `bin/` |
| `make frontend-e2e` | Automated HTMX frontend E2E verification & snapshot generation via headless Chrome |
| `make e2e-report` | Run Go unit/E2E tests and generate a sanitized HTML report (`test_reports/index.html`) for GitHub Pages |
| `make workflow-check` | Validate GitHub Actions workflow YAML syntax |
| `make ssg-build` | Generate offline static HTML site (SSG) for archival and audit evidence |
| `make docker-e2e` | Execute the automated E2E verification script in Docker Compose |
| `make sqlite-e2e` | Execute the standalone E2E verification script using the pure-Go stack (SQLite + Mock Agent) |
| `make openapi-lint` | Lint the OpenAPI 3.1 schema syntax using Spectral |
| `make check` | Validate frontmatter and syntax of `.claude/skills/` custom skills |
| `make install-all` | Sync custom skills to Claude / Antigravity environments |
| `make clean` | Remove temporary files, compiled binaries, and test caches |

> 📊 **E2E Test Dashboard (GitHub Pages)**: On every push to the `main` branch, the CI pipeline (`.github/workflows/ci.yml`) runs `make e2e-report` and automatically publishes the sanitized HTML report and execution history to GitHub Pages (`https://sh0jitmy.github.io/Musubi/`).

---

## 📄 License

This project is licensed under the **Apache License 2.0**. See the [LICENSE](LICENSE) file for details.
