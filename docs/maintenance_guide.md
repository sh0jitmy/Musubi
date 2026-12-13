# Musubi Operations, Development, and Maintenance Guide

> **Language:** **English** | [日本語](maintenance_guide.ja.md)

This document is a comprehensive maintainer guide covering the internal design, architectural boundaries, concurrency control model, development and testing workflows, and critical bug-fixing pitfalls of **Musubi (SNMP Network Scenario Orchestration Platform)**.

---

## 1. System Overview & Architecture Design

Musubi is a **scenario-driven orchestration platform** triggered by SNMP operations (Get / Set / BulkGet) and Trap/Inform reception against network devices (routers, switches, etc.).

```
                          +------------------------------------------+
                          |             Grafana UI / API             |
                          +------------------------------------------+
                                               |
                                               v
                          +------------------------------------------+
                          |           Gateway (REST & SSE)           |
                          |  - RFC 7807 Problem Details Error Model  |
                          |  - Prometheus Metrics (/metrics)         |
                          +------------------------------------------+
                               /              |             \
                              v               v              v
      +----------------------------+  +---------------+  +---------------------+
      |   Orchestrator (Engine)    |  | State (CEL)   |  |   Collector (SNMP)  |
      | - Scenario DSL & Runner    |  | - 2-Tier Repo |  | - UDP Trap Listener |
      | - Lease Lock Lifecycle Mgr |  | - Google CEL  |  | - GoSNMP Client     |
      +----------------------------+  +---------------+  +---------------------+
                     \                        |                       /
                      +-----------------------v----------------------+
                      |      Notification Hub & Telemetry Metrics    |
                      +----------------------------------------------+
                                              |
                                              v
                                   [ PostgreSQL / Ent ORM ]
```

### 1.1 Four Core Bounded Contexts

| Context | Package | Primary Responsibilities |
|---|---|---|
| **Collector** | `internal/collector` | SNMP v1/v2c/v3 client (Get/Set/BulkGet), UDP port (162/1162) Trap/Inform reception and decoding. |
| **State** | `internal/state` | 2-Tier (Raw OID layer / Derived variable layer) in-memory state management, Google CEL expression evaluation engine, state transition log generation. |
| **Orchestrator** | `internal/orchestrator` | Scenario DSL (YAML) parser, target lease lock management, step execution (Action/Wait-until/Teardown), orphan scenario detection. |
| **Gateway** | `internal/gateway` | REST API (Gin), RFC 7807 error handler, SSE (Server-Sent Events) / Long Polling delivery, Prometheus metrics exposure. |
| **Common** | `internal/common/*` | Lifecycle lease lock (`lifecycle`), async batcher (`batcher`), PubSub hub (`notification`), shared types (`types`), error definitions (`errors`). |

---

## 2. Core Lifecycle & Concurrency Control Model

### 2.1 Target, Scenario, and Job Lifecycle State Transitions

```mermaid
stateDiagram-v2
    [*] --> ONLINE : Target Registered
    ONLINE --> TESTING : Job Started (Lease Lock Acquired)
    TESTING --> ONLINE : Job Succeeded / Failed (Lock Released)
    ONLINE --> DRAINING : POST /v1/targets/:id/drain
    DRAINING --> DELETED : DELETE after active jobs complete
    ONLINE --> MAINTENANCE : Enter Maintenance Mode
    MAINTENANCE --> ONLINE : Maintenance Complete
    ONLINE --> DELETED : DELETE (no referencing scenarios or ?force=true)
```

### 2.2 Lifecycle 14-Pattern Verification Matrix (C-01 to C-14)

To prevent GitOps operational conflicts and accidental deletions, Musubi guarantees the following 14 invariants (continuously verified in `internal/orchestrator/lifecycle_permutation_test.go`):

| ID | Scenario / Target Operation | Expected Behavior |
|---|---|---|
| **C-01** | GitOps scenario pre-registration $\rightarrow$ Target registered later $\rightarrow$ Job execution | **Success (202 Accepted)**: Executable immediately once the pre-referenced target comes ONLINE. |
| **C-02** | Scenario registered $\rightarrow$ Job execution while target is unregistered | **Pre-flight Rejected (422 Pre-flight Failed)**: Immediately blocked with `TARGET_NOT_FOUND`. |
| **C-03** | Standard flow (Target registered $\rightarrow$ Scenario registered $\rightarrow$ Job execution) | **Success (202 Accepted $\rightarrow$ 200 SUCCESS)**. |
| **C-04** | Standard deletion of a target referenced by an active scenario | **Protected Rejection (400 Bad Request)**: Rejects deletion and returns the list of referencing scenario IDs. |
| **C-05** | Job execution against a target deleted with `?force=true` | **Pre-flight Rejected (422 Target Deleted)**: Blocks lock acquisition on deleted targets. |
| **C-06** | Orphan scenario detection after forced target deletion | **Detected & Isolated**: Detects orphans via `/v1/scenarios/orphans` and bulk-cleans via `/v1/scenarios/cleanups`. |
| **C-07** | Target deletion with `?cleanup_scenarios=true` | **Cascade Deletion**: Simultaneously cleans up dependent scenarios. |
| **C-08** | Standard deletion of a target with a running job (`TESTING`) | **Conflict Rejection (409 Conflict)**: Targets with running jobs cannot be deleted. |
| **C-09** | Target configuration change (IP/Port, etc.) during job execution | **Immutable Isolation**: Running jobs complete using the configuration snapshot captured at start time. |
| **C-10** | Scenario DSL version update (v1 $\rightarrow$ v2) during job execution | **Version Isolation**: Running jobs execute to completion using the v1 DSL definition. |
| **C-11** | Scenario deletion during job execution | **Protected Rejection (409 Conflict)**: Deletion is rejected unless `?force_abort=true` is specified. |
| **C-12** | Concurrent execution of two scenarios targeting the same device | **Exclusive Lease Lock (409 Conflict / 422)**: Prevents lock contention by safely rejecting one job. |
| **C-13** | Job execution against a target in `MAINTENANCE` mode | **Pre-flight Rejected (422 Target in Maintenance)**. |
| **C-14** | Execution request for a deleted scenario | **404 Not Found**. |

---

## 3. Domain Error Design (RFC 7807 Problem Details)

All API errors conform to **RFC 7807 (Problem Details for HTTP APIs)**.

```json
{
  "type": "https://musubi.io/errors/TARGET_REFERENCED",
  "title": "Bad Request",
  "status": 400,
  "detail": "Target 'spine1' is referenced by active scenarios.",
  "instance": "/v1/targets/spine1",
  "code": "TARGET_REFERENCED",
  "actionable_guidance": {
    "suggestion": "Remove referencing scenarios or pass ?force=true or ?cleanup_scenarios=true.",
    "doc_url": "https://musubi.io/docs/errors#TARGET_REFERENCED"
  },
  "invalid_params": null
}
```

---

## 4. Critical Pitfalls for Maintainers & Bug Fixes

### 4.1 Concurrency & Mutex Deadlock Prevention
- **Strict Lock Ordering**:
  - Whenever an operation spans both `LifecycleManager.mu` and `StateRepository.mu`, always acquire locks in the order **`LifecycleManager` $\rightarrow$ `StateRepository`**. Acquiring them in reverse order causes deadlocks.
- **No Synchronous Lock Acquisition in Callbacks**:
  - Inside `StateRepository.onTransition` or `NotificationHub` listener callbacks, avoid acquiring external mutexes synchronously; dispatch work via channel sends or asynchronous goroutines instead.

### 4.2 Preventing Goroutine Leaks
- **Context Cancellation**:
  - Every asynchronous task (SNMP listener, wait polling, SSE streams, etc.) must accept `ctx.Done()` or `context.WithCancel` and reliably return when cancelled.
- **Leak Verification in Tests**:
  - Always include `defer goleak.VerifyNone(t)` in unit tests to verify no stray goroutines remain after test completion.

### 4.3 UDP / SNMP Communication Characteristics & GoSNMP Caveats
- **Avoiding GoSNMP TrapListener Data Races**:
  - Because `gosnmp.TrapListener.Listen()` and `Close()` are prone to internal third-party data races, Musubi uses standard `net.ListenUDP` with a non-blocking loop driven by `conn.SetReadDeadline`. Preserve this design in `listener.go` when making changes.
- **SNMP v3 Authentication Parameters**:
  - Always use `strings.ToUpper` when parsing `AuthProtocol` (MD5/SHA/SHA224/SHA256/SHA384/SHA512) and `PrivProtocol` (DES/AES/AES192/AES256) to ensure case-insensitive handling.

### 4.4 Cross-Platform Compatibility (Windows / Linux / macOS)
- **Process Metrics Collection**:
  - Musubi's server CPU and memory metrics use the native capabilities of the Prometheus Go client (`client_golang`) without requiring an external `node_exporter`.
  - Because the runtime transparently invokes Win32 APIs (`GetProcessTimes`, `GetProcessMemoryInfo`) on Windows and `/proc/self/stat` on Linux, never hardcode OS-specific paths such as `/proc`.
- **Cross-Compilation Verification**:
  - After modifying code, always verify that `GOOS=windows GOARCH=amd64 go build ./cmd/...` succeeds with zero errors.

### 4.5 Database & ORM (Ent) Operations
- **Schema Modification Procedure**:
  1. Edit `ent/schema/*.go`.
  2. Run `go generate ./ent` to regenerate the ORM code.
  3. Test automatic migration (`client.Schema.Create`) through `database.NewClient`.
- **Flexible Switching Between Standalone SQLite and PostgreSQL**:
  - `internal/common/config` enables transparent switching between SQLite (`sqlite3`) and PostgreSQL (`postgres`) via `config.yaml` or environment variables (`DATABASE_DRIVER`, `DATABASE_DSN`).
  - When connecting to SQLite, `internal/database/db.go` automatically applies `PRAGMA foreign_keys = ON;` and `PRAGMA busy_timeout = 5000;` to prevent WAL mode lock contention.
  - Avoid writing RDBMS-specific raw SQL; always use Ent's type-safe query builders.

### 4.6 Log Retention & In-Process Cleaner Worker Design
- **Multi-Platform Autonomous Execution**:
  - Rather than relying on Linux `crontab` or OS-specific schedulers, log purging runs in an asynchronous Goroutine driven by `time.Ticker` (`internal/database/cleaner.go:StartBackgroundCleaner`).
  - Works autonomously as a single binary across Windows, macOS, Linux, and container environments.
- **Target Tables**:
  - `state_transition_logs` (state change history)
  - `jobs` (completed and failed historical jobs)
  - `audit_logs` (administrative and operational audit logs)
- **Manual Purge & API**:
  - CLI: `musubi-cli maintenance purge --days <N>`
  - API: `POST /v1/system/purge` (`{"days": 30}`)

### 4.7 Backup & Transactional Restore Engine Design
- **Archive Specification (`internal/database/backup.go`)**:
  - `.tar.gz` format containing `manifest.json`, `data.json`, and `checksum.sha256`.
  - Covers all 9 entities: Users, CredentialProfiles, Targets, Scenarios, ScenarioVersions, Jobs, JobSteps, StateTransitionLogs, and AuditLogs.
  - Because Ent's `Sensitive()` fields (`AuthPassphrase`, `PrivPassphrase`) are excluded from default JSON serialization, an explicit `BackupCredentialProfile` struct is used to safely export and import credentials.
- **Reliable Transactional Restore**:
  - Pre-validation: Decompresses gzip and verifies the SHA-256 checksum to reject corrupted or tampered archives before touching the database.
  - Single-Transaction Restore: Cleans up existing data and restores all entities within a single DB transaction, automatically rolling back immediately on any error.
- **In-Process Scheduled Backup Worker**:
  - `StartBackgroundBackup(ctx, client, dir, interval, maxKeep)` runs autonomously in a background Goroutine.
  - Automatically rotates and deletes older archives exceeding the configured retention count (default: 7 generations).

---

## 5. Development, Testing, and Verification Commands

### 5.1 Local Development Commands
```bash
# Build all binaries (musubi-server, musubi-cli, mock-snmp-agent)
make build

# Verify Windows cross-compilation
GOOS=windows GOARCH=amd64 go build ./cmd/...

# Run unit tests across all packages (with -race & goleak verification)
make test

# Measure coverage threshold (>= 80%) and output report
bash scripts/check_coverage.sh
```

### 5.2 Docker-Free E2E Automated Verification Script (Pure-Go Stack)
```bash
# Starts a temporary SQLite DB + Mock Agent + Musubi Server + CLI without Docker,
# automatically verifying target creation, ping, scenario execution, draining, backup, restore, and CLI connectivity
make sqlite-e2e
# Or
bash scripts/sqlite_e2e.sh
```

### 5.3 Docker Compose & E2E / Grafana Verification
```bash
# Start full stack including PostgreSQL, VictoriaMetrics, Grafana, and Mock Agent
docker compose -f deploy/docker-compose.yml up -d --build

# Check startup status (API Healthz)
curl http://localhost:8080/v1/system/healthz

# Open Grafana dashboard
open http://localhost:3000   # (admin / admin)
```

### 5.4 SNMP Scenario E2E Packet Capture (PCAP) Verification
```bash
# Execute Bulk-Get -> SET -> Inform-Request -> ACK E2E flow and generate PCAP
make pcap-verify
# Or
python3 scripts/verify_snmp_pcap_flow.py

# Inspect packet structure in the capture file
tcpdump -r test_reports/snmp_scenario_flow.pcap -nn -X
```

---

## 6. Directory & Source Code Structure

```
Musubi/
├── api/
│   └── openapi.yaml                 # OpenAPI 3.1 API specification
├── cmd/
│   ├── musubi-server/               # Musubi main server entrypoint (integrated scheduled backup/purge)
│   ├── musubi-cli/                  # Management CLI tool (maintenance purge, backup, targets, scenarios)
│   └── mock-snmp-agent/             # Mock SNMP agent (supports GET, SET, Bulk-Get, Inform-Request)
├── config.example.yaml              # SQLite / PostgreSQL configuration template
├── deploy/
│   ├── docker-compose.yml           # Docker Compose definition for E2E & demo (log rotation, TSDB retention configured)
│   ├── prometheus/                  # Prometheus scrape configuration (scrape_configs)
│   └── grafana/
│       ├── dashboards/
│       │   └── musubi_overview.json # Interactive filters & 2000-record pagination dashboard
│       └── provisioning/            # Automatic dashboard & data source provisioning
├── docs/
│   ├── architecture.md              # Detailed architecture design specification
│   ├── maintenance_guide.md         # This maintenance, development, and bug-fix guide
│   └── user_manual.md               # End-user manual
├── ent/                             # Ent ORM generated code & schema definitions
│   └── schema/                      # Schemas for Target, Scenario, Job, Credential, etc.
├── internal/
│   ├── collector/                   # SNMP client (BulkGet support) & UDP Trap/Inform listener (RFC 3416 ACK)
│   ├── common/                      # Shared modules (batcher, lease lock, hub, metrics, errors)
│   │   └── config/                  # Config loader (config.yaml & environment variable parser)
│   ├── database/                    # DB initialization, backup/restore, In-Process Cleaner Worker
│   ├── gateway/                     # REST API router, handlers, RFC 7807 converter, /v1/system/backups
│   ├── orchestrator/                # Scenario DSL execution engine (Bulk-Get, SET, wait.until), PCAP capture tests
│   ├── state/                       # 2-Tier state repository & Google CEL evaluator
│   └── testutil/snmpmock/           # Test mock SNMP agent (Bulk-Get, SET, Inform-Request)
├── scripts/
│   ├── check_coverage.sh            # Automated coverage verification script (>= 80%)
│   ├── demo.sh                      # Full-stack live demo script
│   ├── docker_e2e.sh                # Docker E2E test suite
│   ├── sqlite_e2e.sh                # Docker-free SQLite E2E test suite
│   ├── test_grafana_ui.py           # Automated Grafana UI verification script
│   └── verify_snmp_pcap_flow.py     # SNMP scenario PCAP packet verification script
└── test_reports/
    └── snmp_scenario_flow.pcap      # Generated standard libpcap 2.4 capture file
```
