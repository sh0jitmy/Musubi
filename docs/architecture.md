# SNMP Scenario Orchestrator (Musubi) Architecture Design Specification

> **Language:** **English** | [日本語](architecture.ja.md)

**Version:** 1.1 (Modular Monolith & Microservices Architecture)  
**Status:** Approved  
**Author:** Architecture & Engineering Team  

---

## 1. Executive Summary & Core Tenets

**SNMP Scenario Orchestrator (Musubi)** is an open-source network testing platform that executes scenario-based automated testing, state monitoring, and event-driven control across multiple SNMP Agents (network devices).

To eliminate cascading failure risks inherent in a tightly coupled monolith (such as trap floods or polling delays bringing down API endpoints or the scenario engine), Musubi adopts a **Modular Monolith & Microservices-Ready** architecture.

### Core Tenets

```
┌──────────────────────────────────────────────────────────────────────────┐
│                             CORE TENETS                                  │
├──────────────────────────────────────────────────────────────────────────┤
│ 1. Event Driven       : Async event-driven execution on Trap/Inform/Poll │
│ 2. State Driven       : Decoupled from SNMP; CEL eval on Raw/Derived     │
│ 3. Protocol Agnostic  : Scenario Engine knows no SNMP; Action Plugins    │
│ 4. Clear Boundaries   : Separation of NotificationHub & StateService     │
│ 5. API-First Design   : OpenAPI 3.1 compliant; full REST/SSE exposure    │
│ 6. Pure-Go Testing    : Zero-dependency pure-Go gosnmp Mock Agents       │
│ 7. Modular Monolith   : 4 isolated domain modules for fault isolation &  │
│    & Microservices    : Dual support for single binary / containers      │
└──────────────────────────────────────────────────────────────────────────┘
```

---

## 2. Overall System Architecture (Modular Monolith & Microservices)

The system is composed of **4 independent domain modules (Bounded Contexts)** with clear boundaries, loosely coupled via in-process interfaces or gRPC/PubSub.

```mermaid
graph TB
    subgraph Clients["Clients & Visualization Layer"]
        CLI["Musubi CLI (urfave/cli)"]
        UserUI["Custom User Frontend / CI-CD"]
        EmbedUI["Musubi Embedded Web UI (embed.FS - SSE)"]
        Grafana["Grafana (Dashboards & Infinity Plugin)"]
    end

    subgraph ModuleGateway["1. Gateway Module (musubi-gateway)"]
        REST["REST API Server (OpenAPI 3.1)"]
        SSE["SSE & Long-Polling Event Streamer"]
        Auth["Auth & Casbin RBAC Middleware (JWT / Casbin)"]
    end

    subgraph ModuleOrchestrator["2. Orchestrator Module (musubi-orchestrator)"]
        ScenarioEngine["Scenario Engine (DSL / Context)"]
        CELEval["CEL Evaluator (wait.until)"]
        ActionEngine["Action Engine (Plugin Manager)"]
        ActionPlugins["Action Plugins (snmp, sleep, custom)"]
    end

    subgraph ModuleState["3. State Service Module (musubi-state)"]
        StateService["StateService (Diff & Transition Engine)"]
        RawState["Raw State Store (SNMP Data)"]
        DerivedState["Derived State Store (Context)"]
    end

    subgraph ModuleCollector["4. SNMP Collector Module (musubi-collector)"]
        TrapReceiver["Trap / Inform Receiver (UDP 162 - 0xA2 ACK)"]
        PollingEngine["1s Fast Poller & 10min BulkGet Engine"]
        SNMPClient["gosnmp Client Pool"]
        MIBManager["MIB Registry (OID Lookup & Tree)"]
    end

    subgraph MetricsObservability["Metrics & TSDB Layer (VictoriaMetrics)"]
        VictoriaMetrics["VictoriaMetrics (OSS TSDB /metrics Scrape)"]
    end

    subgraph PersistenceLayer["Persistence & Maintenance Layer (PostgreSQL)"]
        EntDB[("PostgreSQL Database")]
        BackupWorker["Backup & Restore / Retention Worker"]
    end

    subgraph Targets["Target Devices & Test Environment"]
        DeviceSpine1["Spine1 (128 Target Sets)"]
        DeviceSpine2["Spine2 (128 Target Sets)"]
        MockAgents["Pure-Go Mock SNMP Agents (testutil)"]
    end

    %% Client connections
    CLI --> REST
    CLI --> SSE
    UserUI --> REST
    UserUI --> SSE
    EmbedUI --> REST
    EmbedUI --> SSE
    Grafana --> REST
    Grafana --> VictoriaMetrics

    %% Gateway to Services
    REST --> Auth
    SSE --> Auth
    Auth --> ScenarioEngine
    Auth --> StateService
    Auth --> MIBManager

    %% Metrics Collection
    VictoriaMetrics -.->|Scrape /metrics| ModuleGateway
    VictoriaMetrics -.->|Scrape /metrics| ModuleOrchestrator
    VictoriaMetrics -.->|Scrape /metrics| ModuleState
    VictoriaMetrics -.->|Scrape /metrics| ModuleCollector

    %% Core interactions
    ScenarioEngine --> CELEval
    ScenarioEngine --> ActionEngine
    CELEval -.->|Read State| StateService
    NotificationHub -.->|Dispatch Notice| ScenarioEngine
    NotificationHub -.->|Stream Events (SSE)| SSE

    ActionEngine --> ActionPlugins
    ActionPlugins -.->|SNMP Requests| SNMPClient
    ActionPlugins -.->|Targets| Targets

    %% State Service & Store
    StateService --> RawState
    StateService --> DerivedState
    StateService -->|StateChangedNotice| NotificationHub
    StateService -->|Record Transition| EntDB

    %% SNMP Subsystem
    TrapReceiver -->|Update Raw| StateService
    TrapReceiver -->|Send ACK 0xA2| Targets
    TrapReceiver -->|Trap/Inform Notice| NotificationHub
    PollingEngine -->|GET/BULKGET| SNMPClient
    PollingEngine -->|Update Raw| StateService
    SNMPClient --> Targets

    Targets --> TrapReceiver

    %% Persistence
    ScenarioEngine --> EntDB
    BackupWorker --> EntDB
```

---

## 3. Layered Package Structure & DDD Design (Clean DDD Architecture & Shared Kernel)

Following Go best practices, Musubi adopts **Domain-Driven Design (DDD) & Clean/Hexagonal Layered Architecture**.
Common cross-service functionality (error handling, batch writing, metrics, event delivery) is consolidated into a **Shared Kernel (`internal/common`)** to eliminate reinvention and implementation duplication.

```
musubi/
├── api/
│   ├── openapi.yaml                 # Complete OpenAPI 3.1 specification
│   └── oapi-codegen.cfg.yaml        # REST code generation configuration
├── cmd/
│   ├── app/                         # Server binary entrypoint (Modular Monolith)
│   │   ├── main.go
│   │   └── main_test.go
│   └── musubi-cli/                  # Operations & CI/CD CLI tool (urfave/cli)
│       └── main.go
├── config/                          # Application configuration & RBAC policies
│   ├── config.go
│   ├── config.yaml
│   ├── rbac_model.conf              # Casbin RBAC model definition
│   └── rbac_policy.csv              # Default role & permission definitions
├── docs/                            # Architecture documentation & ADRs
│   ├── architecture.md
│   └── adr/
├── ent/                             # Ent ORM schemas (single source of truth)
│   ├── schema/
│   │   ├── scenario.go              # Scenario definitions
│   │   ├── scenarioversion.go       # Scenario version history (YAML storage)
│   │   ├── target.go                # Monitored target devices
│   │   ├── credential.go            # SNMP v1/v2c/v3 credential profiles
│   │   ├── job.go                   # Scenario execution instances
│   │   ├── jobstep.go               # Step execution history & output
│   │   ├── traplog.go               # Received Trap logs
│   │   ├── informlog.go             # Received Inform & ACK response logs
│   │   ├── pollinglog.go            # Periodic Polling observation logs (Change-Only)
│   │   ├── statetransitionlog.go    # State Transition logs
│   │   ├── user.go                  # Users & roles
│   │   └── auditlog.go              # API & operational audit logs (360-day retention)
│   └── generate.go
├── internal/
│   ├── common/                      # ★ Shared Kernel (cross-module foundation)
│   │   ├── errors/                  # Common domain errors & HTTP/CLI code mapping
│   │   │   ├── errors.go            # AppError (Code, Message, Details, HTTPStatus)
│   │   │   └── codes.go             # ErrNotFound, ErrConflict, ErrTimeout, ErrValidation
│   │   ├── batcher/                 # Generic async batch writer (RingBuffer)
│   │   │   └── batch_writer.go      # Shared persistence for Log / Transition / Metrics
│   │   ├── notification/            # In-Process Pub/Sub Hub (Event Plane)
│   │   │   ├── hub.go               # NotificationHub interface & implementation
│   │   │   ├── notice.go            # Notice, NoticeType definitions
│   │   │   └── subscriber.go        # Buffered subscribers
│   │   ├── telemetry/               # OpenTelemetry & VictoriaMetrics foundation
│   │   │   ├── tracer.go            # Context Propagation & Trace
│   │   │   └── metrics.go           # PromQL-compatible Counters / Gauges / Histograms
│   │   ├── lifecycle/               # Graceful Shutdown & health check foundation
│   │   │   └── manager.go           # SIGINT/SIGTERM signal & drain coordination
│   │   └── types/                   # Common Value Objects (UUID, Timestamp, Pagination)
│   │
│   ├── collector/                   # [Bounded Context 1: SNMP Collector]
│   │   ├── domain/                  # Pure domain layer (Entities, VOs, Repositories)
│   │   │   ├── target.go            # Target, CredentialProfile Entities
│   │   │   ├── packet.go            # SNMPPDU, TrapPacket, InformPacket VOs
│   │   │   ├── repository.go        # TargetRepo, TrapLogRepo interfaces
│   │   │   └── events.go            # TrapReceivedEvent, PollingCompletedEvent
│   │   ├── application/             # Use-case layer
│   │   │   ├── trap_receiver_uc.go  # Immediate 0xA2 ACK reply & event publishing
│   │   │   ├── fast_poll_uc.go      # 1s/1OID fast polling & diff detection
│   │   │   └── bulk_poll_uc.go      # 10min Jitter BulkGet table retrieval
│   │   └── infrastructure/          # Infrastructure layer (gosnmp, UDP Socket, Ent Repo)
│   │       ├── snmp_client_pool.go  # gosnmp connection pool
│   │       ├── udp_trap_listener.go # UDP 162 listener with 4MB receive buffer
│   │       ├── mib_registry.go      # MIB parser & OID reverse-lookup table
│   │       └── ent_target_repo.go   # Ent ORM adapter
│   │
│   ├── state/                       # [Bounded Context 2: State & Transition]
│   │   ├── domain/                  # Pure domain layer
│   │   │   ├── state_key.go         # raw.<target>.<oid>, derived.<ns>.<key> VOs
│   │   │   ├── transition.go        # State Transition Entity
│   │   │   ├── repository.go        # StateStore, TransitionLogRepo interfaces
│   │   │   └── events.go            # StateChangedEvent
│   │   ├── application/             # Use-case layer
│   │   │   ├── update_state_uc.go   # Old/new diff detection & StateChangedNotice
│   │   │   └── query_state_uc.go    # State listing & transition history queries
│   │   └── infrastructure/          # Infrastructure layer
│   │       ├── sharded_memory_store.go # Per-target Sharded RWMutex in-memory store
│   │       └── ent_transition_repo.go  # Ent ORM + Batcher persistence adapter
│   │
│   ├── orchestrator/                # [Bounded Context 3: Scenario Engine]
│   │   ├── domain/                  # Pure domain layer
│   │   │   ├── scenario.go          # Scenario, Version, Job, JobStep Entities
│   │   │   ├── dsl.go               # AST & Step definitions
│   │   │   ├── cel_evaluator.go     # CEL Engine domain interface
│   │   │   ├── action_plugin.go     # ActionPlugin domain interface
│   │   │   ├── repository.go        # ScenarioRepo, JobRepo interfaces
│   │   │   └── events.go            # JobStarted, StepAdvanced, JobFinished Events
│   │   ├── application/             # Use-case layer
│   │   │   ├── run_scenario_uc.go   # Scenario execution, Step parallel Join / Loop control
│   │   │   ├── resume_on_state_uc.go# StateChanged-triggered wait.until evaluation
│   │   │   └── gitops_export_uc.go  # Bulk scenario YAML export/import
│   │   └── infrastructure/          # Infrastructure layer
│   │       ├── cel_engine.go        # cel-go pre-compiled AST cache
│   │       ├── ent_scenario_repo.go # Ent ORM adapter
│   │       ├── ent_job_repo.go
│   │       └── plugins/             # Action Plugin implementations
│   │           ├── snmp_get_plugin.go
│   │           ├── snmp_set_plugin.go
│   │           ├── snmp_bulk_plugin.go
│   │           └── sleep_plugin.go
│   │
│   ├── gateway/                     # [Bounded Context 4: Presentation & API]
│   │   ├── domain/                  # Pure domain layer
│   │   │   ├── auth.go              # User, Role, Session VOs
│   │   │   └── repository.go        # UserRepo, AuditLogRepo interfaces
│   │   ├── application/             # Use-case layer
│   │   │   ├── auth_uc.go           # Login & JWT issuance
│   │   │   └── sse_stream_uc.go     # SSE event streaming delivery
│   │   └── infrastructure/          # Infrastructure layer
│   │       ├── http/                # Gin REST Controllers & routing
│   │       │   ├── router.go
│   │       │   ├── middleware/      # Casbin RBAC, JWT Auth, OTel, Masking
│   │       │   └── handler/         # Scenario, Job, State, MIB, Backup, SSE
│   │       ├── auth/                # Casbin Enforcer & JWT Signer
│   │       └── web/                 # Embedded Web UI (//go:embed ui/*)
│   │
│   └── testutil/                    # Common testing modules
│       └── snmpmock/                # Pure-Go gosnmp Mock Agent (dynamic ports)
│           ├── agent.go
│           ├── pdu_handler.go
│           └── sender.go
├── web/                             # Embedded Scenario Runner Web UI assets
│   ├── embed.go                     # //go:embed ui/*
│   └── ui/
│       ├── index.html
│       ├── style.css
│       └── app.js
├── docker-compose.yml               # PostgreSQL, VictoriaMetrics, Grafana, Musubi
├── go.mod
├── go.sum
└── Makefile
```

---

## 4. Detailed Component Design

### 4.0. DDD Layered Architecture & Shared Kernel Design Principles

Each Bounded Context (`collector`, `state`, `orchestrator`, `gateway`) strictly enforces the following **clean 3-layer architecture**, completely decoupling domain logic from transport protocols and databases.

```
┌────────────────────────────────────────────────────────────────────────┐
│ 1. Domain Layer (Pure Go with Zero External Dependencies)              │
│    - Entities, Value Objects, Domain Events, Repository Interfaces     │
├────────────────────────────────────────────────────────────────────────┤
│ 2. Application Layer (Use-Case Layer)                                  │
│    - UseCases, Command/Query Handlers, DTOs, Transaction Boundaries    │
├────────────────────────────────────────────────────────────────────────┤
│ 3. Infrastructure / Adapter Layer                                      │
│    - Ent ORM Repositories (PostgreSQL), gosnmp, UDP Socket, Casbin     │
└────────────────────────────────────────────────────────────────────────┘
```

#### 1. Type-Safe Data Model via Ent ORM (`entgo.io/ent`)
- All persistent entities are defined in a single place under `ent/schema/`, providing type-safe queries, CRUD operations, and migrations through code generation.
- For domain-layer Repository Interfaces (e.g., `ScenarioRepository`), infrastructure-layer adapters like `ent_scenario_repo.go` wrap the Ent Client to achieve Dependency Inversion (DIP).

#### 2. Consolidating Cross-Cutting Concerns in the Shared Kernel (`internal/common/`)
Cross-cutting concerns commonly duplicated across services are centralized to prevent fragmented implementations:
- **`internal/common/errors`**: Unified domain error type `AppError` (Code, Message, Details, HTTPStatus, CLIErrCode).
- **`internal/common/batcher`**: Generic asynchronous batch writer `BatchWriter[T]` (RingBuffer aggregating 100 items / 500ms, shared across log and state history persistence).
- **`internal/common/notification`**: High-speed in-process Pub/Sub Hub (`NotificationHub`).
- **`internal/common/telemetry`**: Shared VictoriaMetrics metrics and OpenTelemetry tracing utilities.
- **`internal/common/lifecycle`**: Signal coordination (`SIGINT`/`SIGTERM`), drain handling, and graceful shutdown manager.

---

### 4.1. NotificationHub (`internal/common/notification`)
A high-speed, asynchronous messaging mechanism dedicated to notification delivery (Pub/Sub).

```go
type NoticeType string

const (
    NoticeTrapReceived    NoticeType = "trap.received"
    NoticeInformReceived  NoticeType = "inform.received"
    NoticeStateChanged    NoticeType = "state.changed"
    NoticeJobStarted      NoticeType = "job.started"
    NoticeJobStepAdvanced NoticeType = "job.step_advanced"
    NoticeJobFinished     NoticeType = "job.finished"
    NoticeJobFailed       NoticeType = "job.failed"
)

type Notice struct {
    ID        string         `json:"id"`
    Type      NoticeType     `json:"type"`
    Target    string         `json:"target,omitempty"`
    Payload   map[string]any `json:"payload"`
    Timestamp time.Time      `json:"timestamp"`
}

type NotificationHub interface {
    Publish(notice Notice)
    Subscribe(ctx context.Context, types ...NoticeType) (<-chan Notice, func())
}
```

- **Buffered & Non-Blocking**: Each subscriber is allocated a buffered channel to prevent slow subscribers from blocking the entire bus.
- **Cleanup**: Context cancellation or explicit invocation of the unsubscribe function prevents memory and goroutine leaks.

---

### 4.2. StateService & Two-Tier StateStore (`internal/state`)

#### Two-Tier State Separation
1. **Raw State**: Stores raw data observed from external devices (SNMP) in `map[Target]map[OID]Value`.
2. **Derived State**: Stores variables, flags, and aggregated data computed during scenario execution in `map[Namespace]map[Key]Value`.

```go
type StateStore interface {
    GetRaw(target, key string) (any, bool)
    SetRaw(target, key string, val any) (oldVal any, changed bool)
    GetAllRaw(target string) map[string]any

    GetDerived(namespace, key string) (any, bool)
    SetDerived(namespace, key string, val any) (oldVal any, changed bool)
    GetAllDerived(namespace string) map[string]any
}
```

#### Diff Detection (State Transition) Flow
When `StateService.UpdateRaw` or `UpdateDerived` is called:
1. Retrieve the current value from `StateStore`.
2. Compare it with the new value (`reflect.DeepEqual` or primitive comparison).
3. If changed (`changed == true`):
   - Update `StateStore` with the new value.
   - Create a `StateTransitionLog` (Target, Key, OldValue, NewValue, Trigger, Timestamp) and persist it asynchronously to PostgreSQL.
   - Publish `NoticeStateChanged` to `NotificationHub`.

---

### 4.3. Scenario Engine & CEL Evaluator (`internal/engine`)

#### Scenario DSL Specification (`v1alpha1`)
```yaml
apiVersion: v1alpha1
name: spine-linkdown-recovery-test
description: Tests interface link down and verifies automated failover
inputs:
  target_spine:
    type: string
    default: spine1
  if_index:
    type: integer
    default: 1

steps:
  - id: step-1
    name: "Set interface down on target spine"
    action: snmp.set
    target: "${inputs.target_spine}"
    params:
      oid: "IF-MIB::ifAdminStatus.${inputs.if_index}"
      value: 2 # down (integer)

  - id: step-2
    name: "Wait until operStatus reflects down"
    wait:
      until: "raw[inputs.target_spine]['IF-MIB::ifOperStatus.' + string(inputs.if_index)] == 'down'"
      timeout: 30s
      interval: 1s

  - id: step-3
    name: "Parallel verification on redundant leaf nodes"
    parallel:
      steps:
        - action: snmp.get
          target: leaf1
          params:
            oid: "IP-FORWARD-MIB::inetCidrRouteStatus"
        - action: snmp.get
          target: leaf2
          params:
            oid: "IP-FORWARD-MIB::inetCidrRouteStatus"

  - id: step-4
    name: "Restore interface admin status"
    action: snmp.set
    target: "${inputs.target_spine}"
    params:
      oid: "IF-MIB::ifAdminStatus.${inputs.if_index}"
      value: 1 # up
```

#### CEL Evaluation Environment
The following environment variables are automatically injected into the `google/cel-go` environment:
- `raw`: `map[string]map[string]any` (Raw State across all targets)
- `derived`: `map[string]map[string]any` (Derived State across all namespaces)
- `inputs`: Dynamic parameters passed when executing the scenario

---

### 4.4. Action Plugin Architecture (`internal/action`)

To facilitate complex operations and external integrations that are difficult to express purely in DSL, Musubi defines the `ActionPlugin` interface.

```go
type ActionContext struct {
    Context      context.Context
    Target       string
    Params       map[string]any
    StateReader  state.StateReader
    StateWriter  state.StateWriter
    Logger       *slog.Logger
}

type ActionResult struct {
    Success        bool           `json:"success"`
    Output         map[string]any `json:"output,omitempty"`
    StateMutations map[string]any `json:"state_mutations,omitempty"`
    Error          error          `json:"error,omitempty"`
}

type ActionPlugin interface {
    Name() string
    Validate(params map[string]any) error
    Execute(actx *ActionContext) (*ActionResult, error)
}
```

---

### 4.5. Trap & InformRequest Receiver (`internal/snmp`)

#### Immediate InformRequest ACK Sequence
In compliance with RFC 3416 / RFC 1905, upon receiving a `gosnmp.InformRequest` (PDU Type `0xA6`), the receiver immediately replies to the originating Agent with a `gosnmp.GetResponse` (PDU Type `0xA2`).

```
Agent (UDP Socket)                 Musubi TrapReceiver (UDP 162)
      │                                         │
      │─── InformRequest (ReqID: 5501, OIDs) ──►│
      │                                         │ 1. Parse PDU & Varbinds
      │                                         │ 2. Build Response (PDU Type 0xA2, ReqID: 5501)
      │◄── Response (ReqID: 5501, Error: 0) ────│ 3. Sendto Agent IP:Port immediately
      │                                         │ 4. StateService.UpdateRaw(...)
      │                                         │ 5. NotificationHub.Publish(NoticeInformReceived)
      │                                         │ 6. Async DB Log (InformLog)
```

---

### 4.6. Pure-Go Mock SNMP Agent (`internal/testutil/snmpmock`)

Provides a fast, completely in-memory Mock Agent for testing without requiring external tools (`net-snmp` or Python `snmpsimd`).

- **Dynamic UDP Binding**: Launches multiple instances without port collisions via `net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})`.
- **PDU Handler**: Responds to `GetRequest`, `SetRequest`, and `GetBulkRequest`. `SET` operations mutate internal OID values in real time.
- **Trap / Inform Sender**: Initiates Trap / `InformRequest` packets (with ACK verification) toward the Musubi Receiver under test scenario control.

---

### 4.7. Log Management, Retention Policy & Storage Design (`internal/logcleaner`)

To run smoothly with minimal overhead (100–300 IOPS, low power consumption) even on a developer laptop (MacBook / standard SSD / Docker Desktop), Musubi adopts **Change-Only Logging** and **Buffered Batch Insert** as its default baseline architecture.

All retention periods and record caps are fully configurable by users via `config.yaml` or environment variables.

#### 1. Baseline Design Values & Capacity Sizing

Detailed sizing based on user requirements (**`job_step_logs`: 30 days**, **`audit_logs`: 360 days**, **`polling_logs`: 30 days**, **`debug_logs`: 5 days**, **others: 90 days**):

| Table / Log Type | Recording Policy | Default Retention | Default Record Cap (CAP) | Est. Size / Record (Data + Index) | Est. Data Volume |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **`polling_logs`** | **Change-Only** (diffs & errors only) | **30 days** | **1,000,000 rows** | ~450 Bytes | **~0.45 GB** (450 MB) |
| **`job_step_logs`** | Step execution details & output | **30 days** | **300,000 rows** | ~650 Bytes | **~0.20 GB** (200 MB) |
| **`audit_logs`** | All API requests & operational audit logs | **360 days** | **500,000 rows** | ~600 Bytes | **~0.30 GB** (300 MB) |
| **`debug_logs`** | Detailed application debug logs | **5 days** | **300,000 rows** | ~500 Bytes | **~0.15 GB** (150 MB) |
| **`state_transition_logs`** | State change records | **90 days** | **1,000,000 rows** | ~700 Bytes | **~0.70 GB** (700 MB) |
| **`trap_logs`** | Received Trap logs | **90 days** | **500,000 rows** | ~600 Bytes | **~0.30 GB** (300 MB) |
| **`inform_logs`** | Received Inform delivery logs | **90 days** | **500,000 rows** | ~600 Bytes | **~0.30 GB** (300 MB) |
| Other master / scenario / Job data | Configuration definitions | Permanent / 90 days | - | - | **~0.05 GB** (50 MB) |

- **Raw Data + Index Footprint**: **~2.45 GB**
- **MVCC Dead Tuples & Vacuum Workspace (+35%)**: +0.85 GB
- **WAL Log Buffer (`max_wal_size`) & Temp Workspace**: +1.50 GB
- **Safety Margin (keep disk utilization < 70%)**: +1.50 GB
- **Recommended Provisioning**: **~5 GB – 7 GB** (SSD / NVMe / Docker Volume)
- **Required IOPS**: **100 – 300 IOPS** (kept ultra-low via Change-Only + Batch Insert)

#### 2. I/O Reduction Architecture Details

1. **Change-Only Logging**:
   - Normal periodic polling responses with no value change from the previous poll only update the in-memory `LastPolledAt` timestamp and skip PostgreSQL `INSERT`s.
   - Persistence to the DB occurs only on value changes (`StateTransition`) or on timeout/communication errors.
2. **Buffered Batch Insert**:
   - `internal/database/buffer.go` accumulates logs in an in-memory queue and executes a single multi-row `INSERT` whenever **100 records accumulate** or **2 seconds elapse**.
   - Reduces transaction commits and WAL `fsync` calls by 100x, smoothing out disk write frequency.
3. **Debug Log Purge**:
   - `debug_logs` are stored in a local file (`/var/log/musubi/debug.log`) or PostgreSQL with a 5-day TTL, and a daily job completely purges entries older than 5 days.

#### 3. User Configuration Example (`config.yaml`)

```yaml
logging:
  policy: "change_only"       # "change_only" (recommended, diffs only) or "all" (log all polls)
  level: "INFO"               # "DEBUG", "INFO", "WARN", "ERROR"
  batch:
    max_records: 100          # Batch write record count
    flush_interval: "2s"      # Flush interval

retention:
  cleaner_schedule: "0 3 * * *" # Run purge daily at 03:00 AM
  tables:
    polling_logs:
      days: 30
      max_records: 1000000
    job_step_logs:
      days: 30
      max_records: 300000
    audit_logs:
      days: 360
      max_records: 500000
    debug_logs:
      days: 5
      max_records: 300000
    state_transition_logs:
      days: 90
      max_records: 1000000
    trap_logs:
      days: 90
      max_records: 500000
    inform_logs:
      days: 90
      max_records: 500000
```

---

### 4.8. Frontend & API / CLI Design (Web UI, SSE & CLI-First)

1. **Embedded Web UI (`web/ui` — Fully Offline SPA via `//go:embed`)**:
   - Fully bundled into the single binary via `//go:embed ui/*` (zero external CDNs, zero outbound requests).
   - **1. Scenario Runner Screen (`/ui/scenarios`)**:
     - Scenario listing, dynamic parameter form generation, one-click execution, and real-time step progress bars & logs over SSE.
   - **2. Target & Credential Profile Management Screen (`/ui/targets`)**:
     - **Visual List & Status Badges**: Lists registered devices with real-time operational status (🟢 ONLINE / 🔴 OFFLINE / 🟡 TESTING / Locked / ⚪ MAINTENANCE).
     - **Create / Edit Modal**: Easily configure SNMP v1/v2c community strings, SNMPv3 USM authentication/encryption parameters, labels, and polling settings from the GUI.
     - **One-Click Connectivity Test (SNMP Ping)**: Immediately fetches `sysUpTime` against registered devices and displays authentication errors or reachability results directly in the GUI.
     - **Bulk Inventory Import / Export**: Drag-and-drop `targets.yaml` for bulk registration and export.
     - **★ Target Create / Update / Delete Change History Modal**: View a timeline of who changed what, when, and how (Before/After diff).
   - **3. State Inspector & Transition History Screen (`/ui/states`)**:
     - Per-device Raw State / Derived State tree view and real-time State Transition timeline.
   - **4. MIB Tree Browser (`/ui/mibs`)**:
     - Browse standard and vendor MIB OID trees, reverse-lookup symbolic names, and sample live OIDs.

2. **REST & Server-Sent Events (SSE) API (Full OpenAPI 3.1 Compliance)**:
   - `POST/GET/PUT/DELETE /api/v1/targets`: Target CRUD
   - `GET /api/v1/targets/{id}/history`: **Complete target create/update/delete change history (with Diffs)**
   - `POST /api/v1/targets/{id}/ping`: Target reachability & SNMP authentication test
   - `POST/GET/PUT/DELETE /api/v1/credentials`: Credential profile CRUD
   - `GET /api/v1/credentials/{id}/history`: **Credential change history (with secret masking)**
   - `POST /api/v1/scenarios`: Register scenario
   - `POST /api/v1/scenarios/{id}/run`: Execute scenario with parameters
   - `GET /api/v1/states/raw` & `/derived`: List states
   - `GET /api/v1/states/transitions`: State transition history
   - `GET /api/v1/events/stream`: **SSE real-time progress & state change streamer**
   - `GET /api/v1/events/poll`: **Long Polling fallback** (`?since=<id>&timeout=30s`)
   - `GET /api/v1/mibs/tree`: MIB tree structure
   - `GET /api/v1/scenarios/export` & `POST /api/v1/scenarios/import`: Bulk scenario backup/restore

3. **Official CLI Tool (`cmd/musubi-cli` / `urfave/cli`)**:
   - `musubi-cli target create / list / edit / delete / ping / import / export`
   - `musubi-cli target history <target_name>`: Display target change history in the terminal
   - `musubi-cli scenario run <file.yaml> [--params k=v] [--follow]`: Track real-time SSE progress in the terminal
   - `musubi-cli state watch [--target <name>]`: Live terminal stream of state transitions
   - `musubi-cli backup create` / `restore apply`

4. **Grafana & VictoriaMetrics Integration**:
   - Directly visualize `/api/v1/mibs/tree` using the **Infinity Plugin**.
   - Visualize per-service Musubi performance metrics from VictoriaMetrics.

---

### 4.9. Performance Budget & Traffic Specifications

This system is engineered to comfortably process the following **confirmed production network traffic specifications** continuously in the background on a developer laptop (MacBook / standard 4–8 core laptop).

#### Confirmed Traffic Requirements
1. **Fast Polling**:
   - **128 sets × 1 OID per second** (**128 SNMP GET requests/sec** total)
2. **Periodic BulkGet**:
   - Bulk table retrieval of **up to 4 MIBs every 10 minutes** (smoothed over 60 seconds via jittered scheduling)
3. **InformRequest / Trap Ingestion**:
   - **Steady-State**: **avg ~96 traps/sec** (continuous Trap/Inform ingestion & immediate `0xA2` ACK reply)
   - **Burst Peak**: **512 traps/sec** (momentary peak during faults or topology changes)
4. **Concurrent Scenario Execution**:
   - **48 parallel scenarios** (Action execution & CEL condition evaluation per step)

---

#### 1. RAM Budget Estimate

| Component | Normal Operation (128 Polling @ 1s + avg 96 Trap/s) | 48 Concurrent Tests + 512 Trap Peak | Breakdown / Notes |
| :--- | :--- | :--- | :--- |
| **Go Musubi App Core** | **~140 MB – 180 MB** | **~240 MB – 340 MB** | 128 Target States, 48 Contexts, CEL AST Cache, 4096 RingBuffer |
| **PostgreSQL Container** | **~220 MB – 300 MB** | **~320 MB – 450 MB** | Tuned for `shared_buffers: 256MB`, `work_mem: 32MB` |
| **Grafana Container** (optional) | **~80 MB – 100 MB** | **~100 MB – 150 MB** | Dashboard visualization |
| **Total System RAM** | **~440 MB – 580 MB** | **< 850 MB (under 1 GB max)** | **~5% of a 16 GB laptop's RAM** |

---

#### 2. CPU Budget Estimate (1 Core = 100% Baseline)

Estimated single-core load on a modern laptop CPU (Apple Silicon M1–M4, or Intel Core Ultra / AMD Ryzen 8-core):

| Operating Phase | Traffic & Workload Details | Single-Core Load | Total Multi-Core Utilization (8 Cores) | User Experience / Impact |
| :--- | :--- | :--- | :--- | :--- |
| **1. Steady-State (128 Polling @ 1s + avg 96 Trap/s)** | 128 GET/s + 96 Trap/s ACK replies + diff detection | **~6% – 10%** | **~1%** | Silent operation; negligible battery impact |
| **2. 10-Min Periodic BulkGet** | Above + 128 devices × 4 MIB tables (jittered ~8.5 ops/s) | **~10% – 15%** | **~1.5% – 2%** | Completes smoothly in background with no spikes |
| **3. 48 Concurrent Scenarios** | Above + 48 parallel scenarios, CEL eval, SSE streaming | **18% – 30%** | **~2.5% – 4%** | Zero impact on other dev work or browser usage |
| **4. 512 Traps/sec Burst** | 512 traps/s PDU decode, immediate `0xA2` ACK, state update | **35% – 48%** (peak) | **~5% – 6%** | Brief spike; returns to steady state in < 1 second |

---

#### 3. Architecture Optimizations for High Traffic

1. **Dramatic DB I/O Reduction via Change-Only Logging**:
   - Fast polling at 128 GET/sec produces ~11 million checks per day, but **unchanged normal data updates only `LastPolledAt` in memory and skips DB `INSERT`s**.
   - Reduces 128 DB `INSERT`s/sec to near zero (state changes only), protecting laptop SSD lifespan and IOPS.
2. **Jittered BulkGet Scheduling (`internal/polling`)**:
   - To avoid a thundering herd at second 0 during 10-minute bulk fetches across 128 devices × 4 MIBs, each target is assigned an execution offset (jitter) spread across 60 seconds.
3. **Per-Target Sharded RWMutex (`internal/state`)**:
   - Uses **target-level sharded locks** so concurrent updates from 128-device 1s polling and avg 96 traps/sec never contend on a single global lock.
4. **Fast Inform ACK Replies & 4 MB UDP Buffer**:
   - Dedicated receiver goroutines reply with **`0xA2 Response` (ACK) within 1–2ms** for InformRequests ranging from avg 96 to burst 512 traps/sec.
   - Configures a 4 MB OS UDP receive buffer to eliminate packet drops.
5. **In-Memory Batch Writes (100 records or 500ms)**:
   - Aggregates writes into ~1 bulk `INSERT`/sec at avg 96 traps/sec, or 1 every ~200ms at burst 512 traps/sec (1–5 transactions/sec), keeping PostgreSQL disk load around 100–200 IOPS.

---

#### 4. Performance Budget Goals Summary

```
┌────────────────────────────────────────────────────────────────────────┐
│             HIGH-SCALE LAPTOP PERFORMANCE BUDGET GOALS                 │
├────────────────────────────────────────────────────────────────────────┤
│ - Polling Scale   : 128 sets @ 1s/1OID, 10min/4MIB BulkGet (Jittered)  │
│ - Trap/Inform     : Steady avg 96 traps/s, Burst 512 traps/s (Fast ACK)│
│ - Concurrent Jobs : 48 Parallel Scenarios Concurrent Execution         │
│ - CPU Utilization : Steady < 10%, 48-Parallel < 30%, Burst < 48% (1c)  │
│ - Memory (RAM)    : Musubi Core < 350 MB, Total Stack (w/ DB) < 850 MB │
│ - Storage         : 5 GB – 7 GB (360d Audit, 90d Transition, 30d Log)  │
│ - Disk I/O        : 100 – 300 IOPS (Low load via Batch Buffer)         │
│ - Response Latency: REST API < 20ms, Trap/Inform ACK Reply < 5ms       │
└────────────────────────────────────────────────────────────────────────┘
```

---

### 4.10. Modular Monolith to Microservices Separation Design

In large-scale network testing (128 targets, 48 parallel scenarios, 512 traps/sec), a **single tightly coupled monolith risks whole-process failure during network congestion or trap storms**.

Musubi adopts a structure that seamlessly switches between **Modular Monolith (development / laptop default)** and **Microservices (production / cluster default)** from the same codebase.

#### 1. Four Independent Domain Modules (Bounded Contexts)

| Module | Independent Responsibilities | Isolated Risks |
| :--- | :--- | :--- |
| **`gateway`**<br>(`musubi-gateway`) | - OpenAPI 3.1 REST API handling<br>- SSE / real-time event streaming<br>- JWT authentication & RBAC<br>- Embedded Web UI serving | Shields backend processing from sudden spikes in client connections |
| **`orchestrator`**<br>(`musubi-orchestrator`) | - Scenario YAML DSL parsing<br>- CEL expression evaluation (`wait.until`)<br>- Step execution / Parallel Join / Loop control<br>- Action Plugin management | Complex scenario calculations or blocking steps never impede SNMP packet reception |
| **`state`**<br>(`musubi-state`) | - Raw State & Derived State management<br>- Old/new diff detection<br>- State transition log persistence | Isolates memory-intensive workloads and lock contention |
| **`collector`**<br>(`musubi-collector`) | - UDP 162 reception & immediate `0xA2` ACK reply<br>- 1s/1OID fast polling (128 sets)<br>- 10min BulkGet (jittered)<br>- `gosnmp` connection pool | **Prevents Trap floods or UDP packet bursts from affecting other services** |

#### 2. Fault Isolation Matrix

```
[ During Trap Storm (512 traps/s) / UDP Packet Flood ]
   │
   ▼
┌──────────────────────┐  (Isolated)  ┌────────────────────────┐
│   Collector Module   │ ────────────►│  State Service Module  │
│ (UDP 162 / FastPoll) │              │ (Sharded Lock Update)  │
└──────────────────────┘              └───────────┬────────────┘
        │ (No Impact)                             │ (StateChangedNotice)
        ▼                                         ▼
┌──────────────────────┐              ┌────────────────────────┐
│    Gateway Module    │              │  Orchestrator Module   │
│ (REST / Web UI / SSE)│              │ (Scenario Step Engine) │
└──────────────────────┘              └────────────────────────┘
```

#### 3. Dual Deployment Strategy

1. **Embedded Mode (Modular Monolith — Laptop Default)**:
   - Runs all 4 modules inside a single Go binary (`cmd/app/main.go`).
   - Inter-module calls use direct Go interfaces (zero network latency, RAM < 850 MB).
   - Self-contained in a single container, enabling instant local execution via Docker Compose or `go run`.
2. **Distributed Mode (Microservices — Production / Scale-Out)**:
   - Builds each module as an independent binary/container (`musubi-gateway`, `musubi-orchestrator`, `musubi-collector`, `musubi-state`).
   - Modules communicate via gRPC and Valkey / Redis PubSub.
   - Allows independent horizontal scaling of Collector or Orchestrator across multiple replicas.

---

### 4.11. Operations, Backup & Restore Design

To ensure safe operations, maintenance, and disaster recovery (DR) in air-gapped environments, the following operational features are built in.

#### 1. Full-System Backup & Transactional Restore (`musubi-cli` Integration)
- **Backup Command**:
  ```bash
  musubi-cli backup create --output /var/backups/musubi-20260914.tar.gz
  ```
  - Archives all entities (scenario definitions, version histories, targets, credential profiles, job execution histories, step results, state transition logs, and audit logs) into a `.tar.gz` with a SHA-256 checksum.
  - Fully supported via REST API `POST /v1/system/backups` and download endpoint `GET /v1/system/downloads/:filename`.
- **Restore Command**:
  ```bash
  musubi-cli backup restore --archive /var/backups/musubi-20260914.tar.gz
  ```
  - Verifies SHA-256 checksums beforehand and safely replaces/restores existing data within a single transaction. Automatically rolls back immediately on any error.

#### 2. GitOps Bulk Export & Import of Scenario Definitions
- **REST API / CLI Integration**:
  - `GET /api/v1/scenarios/export`: Exports all scenarios as a single YAML bundle or zip archive.
  - `POST /api/v1/scenarios/import`: Bulk-imports scenarios (supports overwrite or new-version numbering on version conflicts).
- **Air-Gap Migration**: Easily transfer and bulk-load scenario YAMLs authored and verified in a staging environment into an air-gapped production network.

#### 3. Health Checks & Fault Detection (Liveness & Readiness)
- `GET /healthz`: Process liveness check
- `GET /readyz`: Dependency health check (PostgreSQL connectivity, UDP 162 socket binding, Poller operational status)

---

### 4.12. Per-Service Performance Metrics & VictoriaMetrics Integration

Musubi adopts **VictoriaMetrics (OSS)**—which consumes dramatically fewer resources than Prometheus (1/5 the RAM, 1/7 the disk)—to collect and visualize performance metrics for each independent module and the system as a whole.

#### Per-Service Metrics (`/metrics` Endpoint)

| Service / Module | Metric Name (PromQL Compatible) | Measured Target / Purpose |
| :--- | :--- | :--- |
| **`gateway`** | `musubi_http_request_duration_seconds`<br>`musubi_active_sse_connections_total`<br>`musubi_http_requests_total` | REST API latency, active SSE client count, HTTP request counts by status code |
---

### 4.13. Target & Resource Lifecycle Management

This subsystem systematically defines and manages network devices (`Target`) and SNMP authentication credentials (`CredentialProfile`), providing connectivity verification, bulk inventory synchronization, and runtime mutual exclusion (`Lease Lock`).

#### 1. Target & Credential Profile Data Model

```
┌────────────────────────────────────────────────────────────────────────┐
│ Target (Monitored & Controlled Network Device)                         │
├────────────────────────────────────────────────────────────────────────┤
│ - Basic Info   : id, name (unique: spine1), description, host, port    │
│ - Labels/Tags  : labels (role: spine, site: dc1, vendor: cisco, pod: a)│
│ - Auth Link    : credential_id (FK to CredentialProfile)               │
│ - Polling      : polling_profile (1s OID, 10min BulkGet MIBs, enabled) │
│ - Status       : status (ONLINE | OFFLINE | TESTING | MAINTENANCE)     │
└────────────────────────────────────┬───────────────────────────────────┘
                                     │ uses
┌────────────────────────────────────▼───────────────────────────────────┐
│ CredentialProfile (SNMP v1 / v2c / v3 Authentication Profile)          │
├────────────────────────────────────────────────────────────────────────┤
│ - Basic Info   : id, name (unique), version (v1 | v2c | v3)            │
│ - v1 / v2c     : community (community string: public / private)        │
│ - v3 USM       : sec_level (noAuthNoPriv | authNoPriv | authPriv)      │
│                  username (SecurityName), context_name                 │
│                  auth_protocol (MD5 | SHA | SHA224 | SHA256 | SHA512)  │
│                  auth_passphrase (stored encrypted)                    │
│                  priv_protocol (DES | AES | AES192 | AES256)           │
│                  priv_passphrase (stored encrypted)                    │
└────────────────────────────────────────────────────────────────────────┘
```

#### 2. Complete Change Audit Trail (Target & Credential Change Audit Trail)
All operations (Create / Update / Delete) on targets and credential profiles are automatically recorded in `audit_logs` with **Before/After Diffs** for internal control and audit compliance (360-day retention).

| Recorded Field | Description / Role |
| :--- | :--- |
| **Action** | `TARGET_CREATED`, `TARGET_UPDATED`, `TARGET_DELETED`, `CREDENTIAL_CREATED`, `CREDENTIAL_UPDATED` |
| **Actor** | Executing user ID (`user_id`), role (`admin`), source IP address |
| **Old Value** | JSON state before the change (secrets such as passwords are automatically masked with `***`) |
| **New Value** | JSON state after the change |
| **Field Diff** | Diff of changed fields only (e.g., `{"host": {"old": "192.168.1.1", "new": "192.168.1.2"}, "labels.role": {"old": "leaf", "new": "spine"}}`) |
| **Timestamp** | UTC ISO timestamp |

- **Web UI View**: Click the "History" button on any device row in the Target List screen to display a graphical diff timeline in a modal.
- **CLI View**: Run `musubi-cli target history spine1` to output the diff timeline in the terminal.

#### 3. Target Management API & CLI Specification
- **REST API Endpoints**:
  - `POST /api/v1/targets`: Register new device (shared by GUI/CLI)
  - `GET /api/v1/targets`: List devices (supports filtering by labels `?labels=role:spine` and status)
  - `GET /api/v1/targets/{id}`: Device details & SNMP liveness status
  - `PUT /api/v1/targets/{id}`: Update device configuration (automatically generates change history)
  - `DELETE /api/v1/targets/{id}`: Delete device (protected while used by an active scenario)
  - `GET /api/v1/targets/{id}/history`: **Fetch target change history (Diffs)**
  - `POST /api/v1/targets/{id}/ping`: Reachability & SNMP authentication test (immediate fetch of `sysUpTime`, etc.)
  - `POST /api/v1/targets/import` & `GET /api/v1/targets/export`: Bulk import/export of YAML inventory
  - `POST/GET/PUT/DELETE /api/v1/credentials`: Credential profile CRUD
  - `GET /api/v1/credentials/{id}/history`: **Fetch credential profile change history**
- **CLI Commands (`musubi-cli`)**:
  ```bash
  # Register a target
  musubi-cli target create --name spine1 --host 192.168.1.1 --cred v2-public --labels role=spine,vendor=cisco

  # View target change history
  musubi-cli target history spine1

  # Reachability & SNMP authentication test
  musubi-cli target ping spine1

  # Bulk import YAML inventory
  musubi-cli target import -f ./inventory/targets.yaml

  # Register an SNMPv3 credential profile
  musubi-cli cred create --name v3-prod-admin --version v3 --user admin \
    --auth SHA256 --auth-pass "AuthSecretKey" --priv AES128 --priv-pass "PrivSecretKey"
  ```

#### 4. YAML Inventory Format (`targets.yaml`)
Format for bulk provisioning and GitOps integration in air-gapped environments:
```yaml
apiVersion: v1alpha1
credentials:
  - name: v2-public
    version: v2c
    community: public
  - name: v3-spine-auth
    version: v3
    sec_level: authPriv
    username: netadmin
    auth_protocol: SHA256
    auth_passphrase: "${ENV_SPINE_AUTH_PASS}"
    priv_protocol: AES128
    priv_passphrase: "${ENV_SPINE_PRIV_PASS}"

targets:
  - name: spine1
    description: "Core Spine Switch 01"
    host: "192.168.10.1"
    port: 161
    credential: v3-spine-auth
    labels:
      role: spine
      site: lab-tokyo
      vendor: cisco
    polling:
      enabled: true
      fast_poll_oids: ["IF-MIB::ifOperStatus.1", "IF-MIB::ifOperStatus.2"]
      bulk_get_mibs: ["IF-MIB", "IP-MIB"]
```

#### 5. Runtime Target Mutual Exclusion (Target Lease Lock)
- When `target_locks: [spine1]` is specified in a scenario YAML, the Orchestrator acquires an exclusive lease (with TTL) on the target when the scenario starts.
- Other scenarios attempting to control the same device either wait for lock release or fail immediately, **preventing configuration conflicts and corruption during concurrent tests**.
- Locks are automatically released when the scenario ends (on success, failure, abort, or teardown completion).

#### 6. Target ↔ Scenario Integrity & Dependency Policy

To completely prevent lifecycle inconsistencies between targets and scenarios (zombie executions, orphaned resources) as well as **deletion starvation caused by continuous API execution requests (where ongoing runs prevent deletion indefinitely)**, the following integrity protection policies are enforced.

```
┌────────────────────────────────────────────────────────────────────────┐
│ 1. Target Deletion Integrity Protection (DELETE /api/v1/targets/{id})  │
├────────────────────────────────────────────────────────────────────────┤
│ - Normal Delete : Allowed only when no running jobs & no static refs   │
│ - Graceful Drain: [Stop new runs immediately -> Auto-delete on drain]  │
│                   Recommended mode; prevents deletion starvation       │
│ - Force-Abort   : [Force-abort running jobs (ABORT) -> Delete]         │
│                   Forcibly revokes lease locks and soft-deletes        │
├────────────────────────────────────────────────────────────────────────┤
│ 2. Target Validation on Scenario Registration & Execution              │
├────────────────────────────────────────────────────────────────────────┤
│ - Register (POST /scenarios): [Allow with Warnings (201 + Warnings)]   │
│                               Warn only so GitOps pre-import works     │
│ - Execute  (POST /jobs /run): [Strict Pre-flight Hard Block]           │
│                               Immediately REJECT (422) before Step 1   │
│                               if target is missing or OFFLINE          │
└────────────────────────────────────────────────────────────────────────┘
```

1. **Starvation Prevention Against Continuous Execution Requests**:
   Even when external CI/CD pipelines or loop scripts continuously issue `POST /run`, administrators can safely and reliably delete targets or scenarios using the following **2 deletion modes**:

   - **1. Graceful Drain Mode (Recommended)**:
     ```bash
     musubi-cli target drain spine1
     # Or REST API: POST /api/v1/targets/spine1/drain
     ```
     - **Behavior**:
       1. Immediately transitions the target to `status: DRAINING`.
       2. Any subsequent scenario execution requests (`POST /run`) are **immediately rejected (`422 Unprocessable Entity: Target 'spine1' is in draining state`)**.
       3. Existing jobs already in `RUNNING` state are allowed to finish normally (Drain).
       4. The moment active running jobs drop to zero, the target automatically and safely transitions to deleted (`status: DELETED`).
   - **2. Force Abort & Immediate Delete Mode (Emergency)**:
     ```bash
     musubi-cli target delete spine1 --force-abort
     # Or REST API: DELETE /api/v1/targets/spine1?force=true&force_abort=true
     ```
     - **Behavior**:
       1. Immediately blocks new execution requests for the target.
       2. Issues an **immediate cancellation signal (`context.Cancel`) to all running jobs using the target, forcibly aborting them (`status: ABORTED`)**.
       3. Forcibly revokes the target's exclusive lease lock.
       4. Immediately transitions the target to soft-deleted (`status: DELETED`).

2. **Scenario Deletion Starvation Prevention (Scenario Deprecation & Force Abort)**:
   - Scenarios similarly support draining via `enabled: false` (stop accepting new runs) or immediate forced termination and deletion via `DELETE /api/v1/scenarios/{id}?force_abort=true`.

3. **Adding & Executing Scenarios When Targets Do Not Yet Exist**:
   - **On Scenario Registration (`POST /api/v1/scenarios`)**:
     - After validating syntax and CEL expressions, registration is **allowed with warnings** even if statically referenced targets are not yet registered (`warnings: ["Target 'spine1' does not exist in inventory"]`). This enables GitOps workflows where scenarios are imported before inventory.
   - **On Scenario Execution (`POST /api/v1/scenarios/{id}/run`) — Pre-flight Check**:
     - Immediately before executing a scenario, Musubi strictly verifies that all resolved targets (including dynamic inputs) exist in the DB and have `status == ONLINE`.
     - If any target is unregistered or in `OFFLINE` / `MAINTENANCE` / `DRAINING` / `DELETED` state, the job is **immediately `REJECTED` (`422 Unprocessable Entity`) without executing a single step**, preventing wasted resources from invalid packet transmissions or timeout waits.

#### 7. Orphan Scenario Batch Cleanup

To prevent "Orphan Scenarios" (scenarios that depend exclusively on deleted/decommissioned targets and can no longer run) from accumulating in the system, Musubi provides a **batch cleanup feature**.

```
┌────────────────────────────────────────────────────────────────────────┐
│               ORPHAN SCENARIO CLEANUP WORKFLOW                         │
├────────────────────────────────────────────────────────────────────────┤
│ 1. Detection : Auto-detect scenarios referencing deleted/missing targets│
│ 2. Dry-Run   : Preview target scenarios and impact scope beforehand    │
│ 3. Archive   : Auto-backup scenario YAMLs prior to deletion            │
│ 4. Purge     : Bulk-delete orphan scenarios and unused versions        │
└────────────────────────────────────────────────────────────────────────┘
```

1. **CLI Batch Cleanup (`musubi-cli scenario cleanup`)**:
   ```bash
   # 1. Preview orphan scenarios to be deleted (Dry-Run)
   musubi-cli scenario cleanup --dry-run

   # 2. Bulk cleanup with automatic pre-deletion backup
   musubi-cli scenario cleanup --archive --output ./archived-scenarios.tar.gz

   # 3. Bulk cleanup only scenarios tied to a specific target (spine1)
   musubi-cli scenario cleanup --target spine1 --force
   ```
2. **REST API Endpoints**:
   - `GET /api/v1/scenarios/orphans`: Retrieve list of orphan scenarios
   - `POST /api/v1/scenarios/cleanup`: Bulk batch cleanup of orphan scenarios (supports `dry_run`, `archive`, `target_id` parameters)
3. **Cascading Cleanup Option on Target Deletion**:
   - `DELETE /api/v1/targets/spine1?force=true&cleanup_scenarios=true`
   - `musubi-cli target delete spine1 --force --cleanup-scenarios`
   - Automatically cleans up orphan scenarios that depend exclusively on the target when force-deleting it.
4. **Visual Cleanup in Web UI**:
   - Displays a `⚠️ BROKEN (Target missing)` badge on orphan scenarios in the Scenario List screen.
   - Provides a "Bulk Clean Orphan Scenarios" button at the top of the screen for one-click backup and purge.

---

## 5. Physical Database Model (PostgreSQL / Ent Schema)

```mermaid
erDiagram

    Scenario ||--o{ ScenarioVersion : "has versions"
    Scenario ||--o{ Job : "executes"
    Job ||--o{ JobStep : "contains"
    Target }o--|| CredentialProfile : "uses"
    Target ||--o{ PollingLog : "generates"
    Target ||--o{ TrapLog : "sends"
    Target ||--o{ InformLog : "sends"
    Target ||--o{ StateTransitionLog : "tracks"
    Target }o--o{ TargetGroup : "grouped in"
    User ||--o{ AuditLog : "acts"
    User }o--o{ Role : "assigned"

    Scenario {
        string id PK
        string name UK
        string description
        timestamp created_at
    }
    ScenarioVersion {
        string id PK
        string scenario_id FK
        int version
        string dsl_yaml
        timestamp created_at
    }
    Job {
        string id PK
        string scenario_id FK
        string status
        json dynamic_inputs
        json locked_targets
        timestamp started_at
        timestamp finished_at
    }
    JobStep {
        string id PK
        string job_id FK
        string step_id
        string status
        json result_output
        timestamp executed_at
    }
    Target {
        string id PK
        string name UK
        string description
        string host
        int port
        string status
        json labels
        string credential_id FK
        json polling_config
        timestamp created_at
        timestamp updated_at
    }
    CredentialProfile {
        string id PK
        string name UK
        string version
        string sec_level
        string community
        string username
        string auth_protocol
        string auth_passphrase
        string priv_protocol
        string priv_passphrase
        string context_name
        timestamp created_at
    }
    TargetGroup {
        string id PK
        string name UK
        string description
        json member_target_ids
    }
    StateTransitionLog {
        bigint id PK
        string target
        string state_key
        string state_type
        json old_value
        json new_value
        string trigger_type
        timestamp created_at
    }
```

---

## 6. OSS & Middleware Stack & Full Air-Gapped Network Support

Musubi is designed from the ground up for operation in **completely isolated, air-gapped network environments** (financial institutions, telecom carriers, defense, critical infrastructure) with zero external internet connectivity.

### 6.1. Licensing & Cost Policy (100% Free & Open Source)
- **Zero Cloud Service Dependencies**: No communication with or dependency on AWS, GCP, Azure, or external SaaS services.
- **No Proprietary Software**: Every component is built exclusively on free, commercially usable standard OSS licenses (MIT, Apache 2.0, BSD, PostgreSQL License, etc.).

### 6.2. OSS & Software Stack Inventory (SBOM)

| Category | Software / Library | License | Role / Purpose | Air-Gap Strategy |
| :--- | :--- | :--- | :--- | :--- |
| **Language / Runtime** | **Go 1.26** | BSD-3-Clause | Musubi core application runtime | Single static binary build |
| **Database** | **PostgreSQL 16+** | PostgreSQL License | Persistence for scenarios, job history, and logs | Self-contained on local Docker / VM |
| **Visualization** | **Grafana (OSS Edition)** | AGPLv3 | Standard operational, performance, and log dashboards | Self-contained on local Docker / VM |
| **Visualization Plugin** | **Grafana Infinity Plugin** | Apache 2.0 | MIB tree & state visualization from Musubi REST API | Offline placement in Grafana plugins directory |
| **Metrics TSDB** | **VictoriaMetrics (OSS)** | Apache 2.0 | Per-service performance metrics & PromQL storage | Self-contained local single binary / Docker |
| **CLI Framework** | `github.com/urfave/cli/v2` | MIT | Official CLI tool (`cmd/musubi-cli`) | Statically linked in binary |
| **SNMP Protocol** | `github.com/gosnmp/gosnmp` | BSD-3-Clause | Pure-Go SNMP v1/v2c/v3 client & UDP 162 receiver | Statically linked (no external C libs) |
| **Expression Engine** | `github.com/google/cel-go` | Apache 2.0 | Fast, safe expression evaluation for `wait.until` (AST cache) | Statically linked in binary |
| **Web / API** | `github.com/gin-gonic/gin` | MIT | OpenAPI 3.1 compliant REST API server | Statically linked in binary |
| **Real-Time Streaming** | **Server-Sent Events (SSE)** | Standard HTTP/1.1 | SSE state & event streamer (full proxy compatibility) | Go standard `http.Flusher` implementation |
| **DB ORM & Driver** | `entgo.io/ent`<br>`github.com/jackc/pgx/v5` | Apache 2.0<br>MIT | Type-safe ORM and high-speed pure-Go PostgreSQL driver | Statically linked in binary |
| **Authorization (RBAC)** | `github.com/casbin/casbin/v2` | Apache 2.0 | Role-Based Access Control (RBAC) policy enforcement | Local CSV / DB policy integration |
| **Auth & Crypto** | `github.com/golang-jwt/jwt/v5`<br>`golang.org/x/crypto/bcrypt` | MIT<br>BSD-3-Clause | Offline JWT verification & local password hashing | Local self-contained auth (no external IdP) |
| **Config & DSL Parsing** | `gopkg.in/yaml.v3` | Apache 2.0 / MIT | Scenario YAML (`v1alpha1`) & `config.yaml` parsing | Statically linked in binary |
| **Scheduler** | `github.com/robfig/cron/v3` | MIT | Daily log cleanup & jittered BulkGet scheduling | Statically linked in binary |
| **Testing & Quality** | `github.com/stretchr/testify`<br>`go.uber.org/goleak` | MIT<br>Apache 2.0 | Unit test assertions & goroutine leak detection | Used at test time only |

---

### 6.3. Four Guarantees for Air-Gapped Operation

1. **Zero External CDN Dependencies (Fully Embedded Frontend)**:
   - All HTML5, Vanilla CSS, JavaScript, SVG icons, and fonts required by the Web UI are embedded directly inside the single Musubi binary via Go 1.16+ `//go:embed`.
   - Zero external URL references (Google Fonts, unpkg, cdnjs, etc.); the browser UI runs 100% offline.
2. **Self-Contained Authentication & Authorization (Auth & Casbin RBAC)**:
   - Connects to no external identity providers (Auth0, Okta, Firebase, etc.); evaluates authentication and authorization locally against bcrypt-hashed users in the local DB and Casbin policies.
3. **Pure-Go Single Binary**:
   - Eliminates OS-level C dependencies such as `net-snmp`, enabling cross-compilation and static single-binary distribution with `CGO_ENABLED=0`.
4. **Offline Container Distribution**:
   - Docker images can be archived with `docker save` into a `.tar.gz`, transferred via USB media into the air-gapped network, and loaded immediately with `docker load`.

---

## 7. Implementation Roadmap

```
Phase 1: Core Foundations
 ├── NotificationHub & StateService (Raw/Derived)
 ├── Pure-Go Mock SNMP Agent (testutil/snmpmock)
 ├── Ent DB Schema & PostgreSQL Connection
 └── Casbin RBAC & JWT Authentication Foundation

Phase 2: SNMP Subsystem & Polling / Trap (Collector Module)
 ├── gosnmp Client Pool & CredentialProfile
 ├── Trap / InformReceiver (UDP 162 / Immediate 0xA2 ACK Reply)
 └── Polling Engine (1s/1OID Fast Polling & 10min Jitter BulkGet)

Phase 3: Scenario Engine & Action Plugins (Orchestrator Module)
 ├── YAML DSL Parser (v1alpha1)
 ├── CEL Evaluator (Pre-compiled AST Cache)
 ├── Action Plugins (snmp.get, set, bulkget, sleep, http, script)
 └── Step Executor (Parallel, Join, Loop, Retry)

Phase 4: API, CLI & Observability (Gateway Module, CLI & Observability)
 ├── OpenAPI 3.1 REST API & SSE Event Streamer (/events/stream)
 ├── Official CLI Tool (cmd/musubi-cli via urfave/cli)
 ├── State & Transition APIs (/states/raw, /derived, /transitions)
 ├── Backup & Restore Manager (musubi-cli backup / restore)
 ├── Log Retention & Cleaner Worker (Change-Only / Daily Auto-Purge)
 ├── Fully Offline Embedded Scenario Runner Web UI (embed.FS - SSE)
 └── VictoriaMetrics Performance Metrics & Grafana Infinity Dashboards
```

---

## 8. Comprehensive Test Strategy & E2E Coverage Guarantees

Because Musubi is a mission-critical testing platform handling network device faults and topology changes, it adopts a 3-tier test strategy spanning **Unit Tests (UT)**, **Multi-Agent Backend E2E**, and **Frontend E2E**.

```
┌────────────────────────────────────────────────────────────────────────┐
│ 1. Frontend E2E (Automated Browser Tests — Playwright / Headless Chrome)│
│    - Offline Web UI operation, dynamic forms, real-time SSE tracking   │
├────────────────────────────────────────────────────────────────────────┤
│ 2. Backend Multi-Agent E2E (Full Integration via Pure-Go Mock Agents)  │
│    - 4+ Spine/Leaf Mock Agents; SET -> Inform ACK -> CEL evaluation    │
│    - 128-set Polling, 48 concurrent scenarios, 512 traps/s burst load  │
├────────────────────────────────────────────────────────────────────────┤
│ 3. Unit Tests (UT) & State Transition Coverage (testify + goleak)      │
│    - Domain / UseCase unit tests, CEL AST parsing, goleak verification │
└────────────────────────────────────────────────────────────────────────┘
```

### 8.1. Unit Testing (UT)
- **Scope**: All Domain Entities, Value Objects, UseCases, Action Plugins, and CEL Evaluators.
- **Quality Standard**: **90%+** business logic coverage.
- **Leak Verification**: Integrates `go.uber.org/goleak` across all test suites to detect and block 100% of goroutine leaks.

### 8.2. Backend E2E Testing (Multi-Agent Pure-Go SNMP Mock Agent E2E)
- **Autonomous In-Process Test Agents**:
  - `internal/testutil/snmpmock` automatically launches 4 or more Mock SNMP Agents inside the test process on dynamic UDP ports (e.g., Spine1: `127.0.0.1:20162`, Spine2: `127.0.0.1:20163`, Leaf1: `127.0.0.1:20164`, Leaf2: `127.0.0.1:20165`).
- **End-to-End Scenario Sequence Verification**:
  1. Launch a test PostgreSQL container and the Musubi server.
  2. Execute the scenario (`spine-linkdown-recovery-test`).
  3. Musubi issues `snmp.set` (`ifAdminStatus=down`) to the Mock Agent.
  4. The Mock Agent updates its OID and sends an `InformRequest` (`0xA6`) to Musubi.
  5. Assert that Musubi's Collector **immediately replies with `0xA2 Response` (ACK) within 1ms**.
  6. Assert that Musubi's `StateService` updates Raw State, evaluates the CEL expression `raw['spine1']['IF-MIB::ifOperStatus.1'] == 'down'`, and immediately advances the step.
  7. After scenario completion, verify that the expected records are persisted in PostgreSQL's `statetransitionlog` and `job_steps` tables.

### 8.3. Frontend E2E Testing (Headless Browser)
- **100% Offline Verification**: Verify zero outbound CDN errors (no 404 or DNS errors).
- **User Flow Verification**:
  1. Load `http://localhost:8080` in a headless browser.
  2. Click a target scenario in the Scenario List and confirm input forms for YAML `inputs` (`target_spine`, `if_index`) are dynamically generated.
  3. Enter parameters and click the "Run Scenario" button.
  4. Verify real-time DOM updates over **SSE (`/api/v1/events/stream`)**: Step 1 (Running) -> Step 1 (Success) -> Step 2 (Waiting) -> Step 2 (Success) -> overall progress bar reaches 100% (Success).
  5. Verify data rendering on the MIB Tree Browser and State Inspector screens.

### 8.4. Lifecycle Combinations & Permutations Matrix

Automated tests exhaustively verify system integrity across all execution orders and state combinations of target definition, scenario registration, scenario execution, updates, deletions, and cleanup.

| ID | Action Sequence | Context / Precondition | Expected Behavior | Response / Result | Test Verification Focus (UT/E2E) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **C-01** | `S-ADD` ➔ `T-ADD` ➔ `J-RUN` | **Scenario Pre-Registration (GitOps)**<br>Register scenario before target exists, then add target and execute | **Normal**: `S-ADD` returns `201 Created` with warnings. After `T-ADD`, `J-RUN` passes Pre-flight Check and completes normally. | `201` ➔ `201` ➔ `200` (SUCCESS) | Warning on pre-import, runtime target resolution E2E |
| **C-02** | `S-ADD` ➔ `J-RUN` (Target Missing) | **Execute Without Target**<br>Request execution after registering scenario without creating target | **Error (Pre-flight Block)**: Pre-flight Check detects missing target; immediately `REJECTED` before executing Step 1. | `201` ➔ `422 Unprocessable Entity` | Verify zero invalid packets sent, Job status `REJECTED` |
| **C-03** | `T-ADD` ➔ `S-ADD` ➔ `J-RUN` | **Standard Flow**<br>Register target, then register and run scenario | **Normal (Golden Path)**: Auth, target resolution, lease lock acquisition, step execution, and lock release all succeed. | `201` ➔ `201` ➔ `200` (SUCCESS) | Full UT / Backend E2E pass |
| **C-04** | `T-ADD` ➔ `S-ADD` ➔ `T-DEL-NORMAL` | **Normal Delete of Referenced Target**<br>Attempt to delete a target statically referenced by a scenario | **Protected Block**: Rejects deletion and returns `referenced_scenarios`. Target remains protected. | `201` ➔ `201` ➔ `400 Bad Request` | Accidental deletion guard, reference list response check |
| **C-05** | `T-ADD` ➔ `S-ADD` ➔ `T-DEL-FORCE` ➔ `J-RUN` | **Execute After Force Delete**<br>Soft-delete target with `--force`, then attempt to run scenario | **Error (Pre-flight Block)**: `T-DEL-FORCE` transitions target to `status: DELETED`. Subsequent `J-RUN` detects `DELETED` in Pre-flight and rejects. | `201` ➔ `201` ➔ `200` ➔ `422 Unprocessable Entity` | Soft-delete persistence, Pre-flight exclusion of `DELETED` |
| **C-06** | `T-ADD` ➔ `S-ADD` ➔ `T-DEL-FORCE` ➔ `S-CLEANUP` | **Orphan Cleanup After Force Delete**<br>Batch-cleanup leftover orphan scenarios after force-deleting target | **Normal**: `S-CLEANUP` auto-detects orphan scenarios, archives YAML backup, and purges them. | `201` ➔ `201` ➔ `200` ➔ `200` (`deleted: 1`) | Orphan detection logic, backup `.tar.gz` creation check |
| **C-07** | `T-ADD` ➔ `S-ADD` ➔ `T-DEL-FORCE (--cleanup-scenarios)` | **Cascading Bulk Delete**<br>Delete dependent scenarios together with target deletion | **Normal (Cascade Cleanup)**: Soft-deletes target while automatically archiving and deleting dependent orphan scenarios. | `201` ➔ `201` ➔ `200` (Target+Scenario clean) | Cascading cleanup transaction verification |
| **C-08** | `J-RUN (Running)` ➔ `T-DEL` (Normal/Force) | **Delete Running Target**<br>Attempt deletion while a scenario holds a lock and is running | **Exclusion Block (Hard Block)**: Immediately rejects deletion regardless of `--force` while a job is running. | `409 Conflict` (`ErrTargetInUse`) | Active job lock protection check |
| **C-09** | `J-RUN (Running)` ➔ `T-UPDATE` (IP/Cred Change) | **Update Running Target Config**<br>Attempt to change IP or credentials during scenario execution | **Exclusion Protection**: Connection details are immutable while locked, or active job completes using its start-time snapshot. | `409 Conflict` or snapshot execution | Job execution context immutability verification |
| **C-10** | `J-RUN (Running)` ➔ `S-UPDATE` (New Version) | **Update Running Scenario Definition**<br>Update YAML to register new version (v2) while v1 is running | **Normal (Immutable Execution)**: Running job finishes on its launch version (v1); v2 applies starting with the next run. | `200 OK` (Job v1 finishes) & `201 Created` (Scenario v2) | Version immutability & history tracking check |
| **C-11** | `J-RUN (Running)` ➔ `S-DEL` | **Delete Running Scenario Definition**<br>Request deletion of scenario definition while job is executing | **Exclusion Block**: Blocks scenario deletion until all running jobs complete. | `409 Conflict` (`ErrScenarioInUse`) | Active scenario protection check |
| **C-12** | `J-RUN (Job-A: Lock spine1)` ➔ `J-RUN (Job-B: Lock spine1)` | **Concurrent Lock Contention on Same Target**<br>Job-B requests exclusive lock on `spine1` while Job-A holds it | **Mutual Exclusion**: Job-B detects lock contention and either enters wait queue or safely blocks with `409 Conflict`. | Job-A: `200` / Job-B: `409 Conflict` or Queued | Lease lock contention verification |
| **C-13** | `T-ADD` ➔ `T-STATUS (MAINTENANCE)` ➔ `J-RUN` | **Run Against Maintenance Target**<br>Request scenario execution while device is in maintenance mode | **Error (Pre-flight Block)**: Pre-flight Check detects `status: MAINTENANCE` and rejects before Step 1. | `422 Unprocessable Entity` | Maintenance mode guard verification |
| **C-14** | `S-ADD` ➔ `S-DEL` ➔ `J-RUN` | **Run Deleted Scenario**<br>Request execution using ID of a deleted scenario | **Error**: Scenario not found; returns `404 Not Found`. | `404 Not Found` | Existence check verification |

---

## 9. Air-Gapped Laptop Deployment Strategy

Musubi uses a packaging strategy that lets anyone **deploy and launch in 2 steps without a custom installer** on an air-gapped laptop (no internet access; no `curl`, `apt-get`, `npm`, or `docker pull`).

### 9.1. Pre-Downloaded Distribution Archive (`musubi-v1.0.0-bundle.tar.gz`)

A single archive built and packaged in an internet-connected staging environment or CI/CD pipeline is transferred via USB media to the air-gapped laptop.

```
musubi-v1.0.0-bundle/
├── bin/
│   ├── musubi                       # Static single binary (CGO_ENABLED=0 / Embedded Web UI)
│   └── musubi-cli                   # Official CLI tool binary
├── docker/
│   ├── docker-images.tar.gz         # All pre-saved container images via docker save
│   │                                # (PostgreSQL 16, VictoriaMetrics, Grafana+Infinity)
│   └── docker-compose.yml           # Compose file referencing locally loaded images
├── config/
│   ├── config.yaml                  # Default configuration file
│   ├── rbac_model.conf              # Casbin RBAC model
│   └── rbac_policy.csv              # Initial admin & operator policies
├── mibs/                            # Standard IETF/IANA MIB definition files
├── start.sh                         # ★ One-touch startup script
└── stop.sh                          # Shutdown script
```

### 9.2. Laptop Deployment & Startup Procedure (2 Steps)

#### Step 1: Extract the Archive
```bash
tar -zxvf musubi-v1.0.0-bundle.tar.gz
cd musubi-v1.0.0-bundle
```

#### Step 2: Run the Startup Script
```bash
./start.sh
```

**Automated Actions Performed by `start.sh`**:
1. Runs `docker load -i docker/docker-images.tar.gz` to load PostgreSQL, VictoriaMetrics, and Grafana images into local Docker.
2. Starts middleware services via `docker compose -f docker/docker-compose.yml up -d`.
3. Waits for PostgreSQL's Readiness health check to pass.
4. Launches `./bin/musubi --config config/config.yaml` in the background.
5. Prints a startup completion message and service URLs:
   - **Musubi Web UI**: `http://localhost:8080`
   - **Grafana Dashboard**: `http://localhost:3000` (`admin`/`admin`)
   - **VictoriaMetrics `/metrics`**: `http://localhost:8428`

#### Shutdown Procedure
```bash
./stop.sh
```
- Executes Graceful Shutdown of the Musubi process (SSE client drain & batch queue flush) followed by `docker compose down`.

---

## 10. Enterprise Operational Strategy

To guarantee long-term stability, internal controls, audit compliance, and disaster recovery (DR) in air-gapped environments, Musubi implements four built-in operational pillars: **DB Backup & Restore**, **Audit Evidence Submission**, **State Change History Extraction**, and **Routine Monitoring & Retention**.

```
┌────────────────────────────────────────────────────────────────────────┐
│                      ENTERPRISE OPERATIONAL STRATEGY                   │
├────────────────────────────────────────────────────────────────────────┤
│ 1. DB Backup & Restore  : Scheduled / Manual / Transactional Restore   │
│ 2. Audit Evidence       : Tamper-evident hashed evidence bundles       │
│ 3. State History Export : Before/After diff timelines in CSV / JSON    │
│ 4. Routine Ops & Purge  : 3-tier health checks & daily auto log purge  │
└────────────────────────────────────────────────────────────────────────┘
```

---

### 10.1. Database Backup & Restore Strategy

#### 1. Backup Scope & Data Format
- **Backed-Up Data**:
  - Complete JSON serialization of all 9 entities managed by Ent ORM (`Users`, `CredentialProfiles`, `Targets`, `Scenarios`, `ScenarioVersions`, `Jobs`, `JobSteps`, `StateTransitionLogs`, `AuditLogs`), including sensitive authentication passphrases.
  - Identical archive format across both SQLite and PostgreSQL deployments.
- **Integrity Guarantee**: Every backup archive (`.tar.gz`) includes `manifest.json`, `data.json`, and a SHA-256 checksum file (`checksum.sha256`), automatically verified on restore.

#### 2. Backup Execution Modes
- **1. On-Demand Backup (CLI & REST API)**:
  ```bash
  musubi-cli backup create --output /var/backups/musubi-20260914.tar.gz
  ```
  - REST API: `POST /v1/system/backups` (returns `download_url` upon creation)
  - Archive Download: `GET /v1/system/downloads/:filename` (with path traversal protection)
- **2. Scheduled Automatic Backup**:
  - Configured via `config.yaml` (`backup.enabled: true`, `backup.interval: 1h`, `backup.dir: ./backups`, `backup.max_keep: 7`), executed autonomously by `internal/database/backup.go:StartBackgroundBackup`.
  - **Retention Rotation Policy**: Automatically rotates and removes older archives exceeding `backup.max_keep`.

#### 3. Safe Transactional Restore Procedure
```bash
musubi-cli backup restore --archive /var/backups/musubi-20260914.tar.gz
```
- **Restore Verification Sequence**:
  1. **SHA-256 Checksum Verification**: Computes the SHA-256 hash of `data.json` inside the archive and verifies an exact match against `checksum.sha256` (fails immediately on mismatch or corruption).
  2. **Schema Version Compatibility Check**: Inspects schema version and metadata in `manifest.json`.
  3. **Single-Transaction Restore**: Cleans existing data and imports all entities within a single atomic transaction. Automatically rolls back on any error to prevent partial corruption or data loss.

---

### 10.2. Evidence Submission & Compliance Strategy

Fully automates **change evidence and operational audit trail submission** for internal audits and third-party compliance in financial institutions, telecom carriers, and critical infrastructure.

#### 1. Authenticity of Audit Logs (`audit_logs`)
- Automatically records the following fields for every REST API call and CLI operation (360-day retention):
  - Executing user ID, role, source IP address, HTTP method, request URL, parameters, result status, duration, and timestamp.

#### 2. Bulk Evidence Package Generation (`musubi-cli audit export`)
```bash
musubi-cli audit export \
  --from 2026-08-01T00:00:00Z \
  --to 2026-08-14T23:59:59Z \
  --format zip \
  --output audit-evidence-20260814.zip
```
- REST API: `GET /api/v1/audit/export?from=...&to=...&format=zip`
- **Contents of the Evidence Package**:
  ```
  audit-evidence-20260814.zip
  ├── manifest.json              # Extraction filters, record counts, actor, timestamp
  ├── audit_logs.csv             # Operational audit log table (CSV)
  ├── audit_logs.jsonl           # Detailed operational audit logs (JSONL)
  ├── scenario_executions/       # Execution evidence for all scenarios run in the window
  │   ├── job-spine-failover-001.json  # Input params, all step outputs, pass/fail verdict
  │   └── job-bgp-flap-002.json
  └── signature.sha256           # SHA-256 integrity hash of all evidence files
  ```

---

### 10.3. State Change History & Diff Extraction Strategy

Provides **State Transition Log extraction** capturing when each network device parameter changed, what its previous and new values were, and what triggered the change.

#### 1. Diff Log Extraction Command (`musubi-cli state export-transitions`)
```bash
musubi-cli state export-transitions \
  --target spine1 \
  --trigger inform \
  --since 2026-08-01 \
  --format csv \
  --output spine1_state_history.csv
```
- REST API: `GET /api/v1/states/transitions/export?target=spine1&trigger=inform&format=csv`

#### 2. Output Format & Diff Information
Extracted logs explicitly record both **Before (Old Value)** and **After (New Value)**:

| Timestamp | Target | State Key (OID / Key) | Old Value (Before) | New Value (After) | Trigger |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 2026-08-14 10:00:01.120 | `spine1` | `raw.spine1.IF-MIB::ifOperStatus.1` | `up (1)` | `down (2)` | `inform.received` |
| 2026-08-14 10:00:01.125 | `spine1` | `derived.bgp.session_active` | `true` | `false` | `scenario_step` |
| 2026-08-14 10:00:05.450 | `spine1` | `raw.spine1.IF-MIB::ifOperStatus.1` | `down (2)` | `up (1)` | `polling.diff` |

---

### 10.4. Routine Operations, Health Checks & Log Retention

#### 1. Three-Tier Health Check Architecture
- **`GET /healthz` (Liveness)**: Process liveness probe.
- **`GET /readyz` (Readiness)**: Verifies PostgreSQL connectivity, UDP 162 socket binding, and polling worker health.
- **`GET /api/v1/system/health` (Deep Health)**:
  - DB connection pool utilization
  - UDP 162 socket buffer packet drop count
  - Batch writer queue depth (backlog detection)
  - Disk usage warning (5 GB / 7 GB threshold monitoring)

#### 2. Automated Log Purge & Storage Optimization (`internal/logcleaner`)
- Runs in the background daily at 03:00 AM to automatically delete records exceeding retention thresholds defined in `config.yaml` (Audit 360d, Transition 90d, Polling 30d, Debug 5d, etc.).
- Triggers a lightweight `VACUUM` on PostgreSQL after purging to continuously prevent disk fragmentation and storage exhaustion.

---

## 11. User Experience (UX) & Interaction Design Guidelines

Because Musubi operates on complex network fault tests and high-frequency SNMP monitoring, it is designed to deliver an exceptional UX that is **unambiguous, reassuring, mistake-proof, and genuinely pleasant to use**.

```
┌────────────────────────────────────────────────────────────────────────┐
│                        MUSUBI 5-PILLAR UX FRAMEWORK                    │
├────────────────────────────────────────────────────────────────────────┤
│ 1. Live Transparency : Real-time SSE progress & "why it is waiting"    │
│ 2. Smart Forms       : Auto-generated UI from YAML & live target state │
│ 3. Actionable Errors : Concrete remediation steps & links, not raw IDs │
│ 4. Visual State Diff : Change-flash animations & Git-style diffs       │
│ 5. Terminal Delight  : Color progress, spinners & clean CI/CD piping   │
└────────────────────────────────────────────────────────────────────────┘
```

### 11.1. Real-Time Transparency ("What Is Happening Right Now")
- **Zero-Latency SSE Live Progress**:
  - No page reloads or polling delays. Transitions from Step 1 (Running) ➔ Step 1 (Success) ➔ Step 2 (Waiting) render in real time with smooth CSS transitions.
- **Intelligent Visualization of "Why It Is Waiting"**:
  - When a `wait.until` condition is waiting, instead of showing a generic "Waiting..." spinner, Musubi displays the **active CEL expression alongside its live current value**:
    ```
    ⏳ [Step 2: Wait for link-down detection] Waiting (Elapsed: 12s / Timeout: 30s)
       Expression : raw['spine1']['IF-MIB::ifOperStatus.1'] == 'down'
       Expected   : 'down' (2)
       Current    : 'up' (1)  <- Updated in real time on every poll / Trap
    ```
    Operators can tell at a glance whether the scenario is hung or legitimately waiting for a device transition.

### 11.2. Zero-Cognitive-Load Dynamic Forms & Intelligent Input Assistance (Smart Form UX)
- **Automatic Smart UI Generation from YAML `inputs`**:
  - Selecting a scenario automatically renders tailored UI controls based on the YAML schema:
    - `target_spine`: Dropdown of registered targets with live status badges (🟢 ONLINE / 🟡 LOCKED).
    - `if_index`: Range-constrained numeric slider or input field.
    - `vlan_id` / `ip_address`: Validated text inputs.
- **Real-Time Inline Pre-Flight Validation**:
  - Checks target status (`ONLINE` / `LOCKED` / `OFFLINE`) inline as the user fills out the form, immediately warning if locked (e.g., `⚠️ This device is currently locked by Job #001`).

### 11.3. Helpful Safeguards & Actionable Error Guidance
- **Present Root Causes and Remediation Actions, Not Cold Error Codes**:
  - ❌ *Bad*: `HTTP 422 Unprocessable Entity: Target 'spine1' not found.`
  - ✨ *Musubi UX*:
    ```
    ⚠️ Target 'spine1' is not registered in the inventory.
       - Option 1: Click [Register New Target] to add 192.168.10.1.
       - Option 2: Bulk-load devices via [Import Inventory targets.yaml].
    ```
- **Safe Destruction Dialogs**:
  - When deleting a target, displays a modal listing all scenarios that reference it:
    ```
    🚨 You are about to delete target 'spine1'.
       It is statically referenced by the following 2 scenarios:
       - spine-linkdown-failover (v2)
       - bgp-core-flap-test (v1)

       [ Cancel ]   [ Backup & Clean Up Dependent Scenarios and Delete ]
    ```

### 11.4. Distraction-Free State Visualization & Timeline Diffs (Visual State & Diff)
- **Live State Inspector (State Tree)**:
  - Displays per-device OID states in real time as a tree and table. The instant a value changes via polling or Inform, **the updated cell flashes emerald green (CSS Glow Animation)** so operators immediately spot what changed.
- **Timeline Diff Viewer (Git-Style Diff)**:
  - Visually renders state transitions and configuration audit trails in red (Before: old value) and green (After: new value).

### 11.5. Rich Terminal Experience (`urfave/cli`)
- **Live TUI Animations**:
  - Running `musubi-cli scenario run spine-test.yaml --follow` renders colored spinners, per-step progress bars, and live logs cleanly in the terminal.
- **CI/CD & Script-Friendly**:
  - Supports `--format json` and `--quiet` flags for seamless machine-readable integration in GitHub Actions, GitLab CI, and shell pipelines.

---

## 12. REST API Specification & RFC 9457 Error Handling Contract

Following OpenAPI 3.1-driven development, this section defines the **complete REST API specification** enabling frontends, CI/CD pipelines, and automation scripts to interact safely and predictably.

```
┌────────────────────────────────────────────────────────────────────────┐
│                        MUSUBI REST API SUITE                           │
├────────────────────────────────────────────────────────────────────────┤
│ 1. Target & Auth API    : /api/v1/targets, /credentials, /ping, /drain │
│ 2. Scenario & Jobs API  : /api/v1/scenarios, /jobs, /run, /cleanup     │
│ 3. State & Events API   : /api/v1/states, /transitions, /events/stream │
│ 4. Ops & Audit API      : /api/v1/audit/export, /backup, /healthz      │
├────────────────────────────────────────────────────────────────────────┤
│ 5. RFC 9457 Error Spec  : Problem Details (Code, Actionable Guidance)  │
└────────────────────────────────────────────────────────────────────────┘
```

---

### 12.1. API Design Principles & Common Conventions

1. **Resource-Oriented URLs**: Strictly uses plural nouns (`/targets`, `/scenarios`, `/jobs`) with standard HTTP methods (`GET`, `POST`, `PUT`, `DELETE`).
2. **Idempotency**: `POST /api/v1/scenarios/{id}/run` supports the `Idempotency-Key` header to prevent duplicate executions on transient network retries.
3. **Pagination & Filtering**: Unified query parameters (`?limit=50&cursor=xxx&sort=-created_at&labels=role:spine`).
4. **RFC 9457 (Problem Details for HTTP APIs) Error Responses**:
   All `4xx` and `5xx` errors return structured JSON containing machine-readable error codes and **Actionable Guidance** rather than plain text.

```json
{
  "type": "https://musubi.dev/errors/target-in-use",
  "title": "Target In Use",
  "status": 409,
  "detail": "Target 'spine1' is currently exclusively locked by Job #job-001 (spine-failover-test).",
  "code": "TARGET_IN_USE",
  "instance": "/api/v1/targets/spine1",
  "locked_by_job_id": "job-001",
  "actionable_guidance": {
    "suggestion": "Wait for Job #job-001 to finish, initiate graceful drain, or specify ?force_abort=true in an emergency.",
    "links": [
      { "rel": "drain", "href": "/api/v1/targets/spine1/drain", "method": "POST" },
      { "rel": "active_job", "href": "/api/v1/jobs/job-001", "method": "GET" }
    ]
  }
}
```

---

### 12.2. Complete REST API Endpoint Reference

#### 1. Target & Credential Profile Management API (`/api/v1/targets`, `/api/v1/credentials`)

| Method | Path | Role | Request / Response Overview | Key Status Codes |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/targets` | Register new target | `{ name, host, port, credential_id, labels, polling }` | **201 Created** / 400 / 409 |
| `GET` | `/api/v1/targets` | List targets | Query: `?labels=role:spine&status=ONLINE` | **200 OK** |
| `GET` | `/api/v1/targets/{id}` | Get target details & status | Target details and real-time SNMP reachability status | **200 OK** / 404 |
| `PUT` | `/api/v1/targets/{id}` | Update target config | Updates config (**auto-generates diff and records to audit log**) | **200 OK** / 400 / 409 |
| `DELETE` | `/api/v1/targets/{id}` | Delete target | Query: `?force=true&force_abort=true&cleanup_scenarios=true` | **200 OK** / 400 (Referenced) / 409 (In Use) |
| `POST` | `/api/v1/targets/{id}/drain` | Gracefully drain target | Stops new jobs; auto-deletes once running jobs finish | **202 Accepted** (`status: DRAINING`) |
| `POST` | `/api/v1/targets/{id}/ping` | Test target SNMP reachability | Immediately fetches `sysUpTime`, etc., to verify connectivity | **200 OK** (`{ reachable: true, rtt_ms: 1.2 }`) |
| `GET` | `/api/v1/targets/{id}/history` | Get target change history | Before/After Diff timeline of creates, updates, and deletes | **200 OK** |
| `POST` | `/api/v1/targets/import` | Bulk-import YAML inventory | Multipart or YAML body (`targets.yaml`) | **200 OK** (`{ imported: 4, errors: [] }`) |
| `GET` | `/api/v1/targets/export` | Bulk-export YAML inventory | Downloads all current target & credential definitions as YAML | **200 OK** (`Content-Type: application/yaml`) |
| `POST/GET/PUT/DELETE` | `/api/v1/credentials` | Credential profile CRUD | Manage SNMP v1/v2c/v3 credentials (automatic secret masking) | **201** / **200** / 400 / 409 |

---

#### 2. Scenario & Job Execution / Control API (`/api/v1/scenarios`, `/api/v1/jobs`)

| Method | Path | Role | Request / Response Overview | Key Status Codes |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/scenarios` | Register new scenario | YAML DSL body or JSON. Returns warnings for unregistered targets | **201 Created** (`{ id, version: 1, warnings: [] }`) |
| `GET` | `/api/v1/scenarios` | List scenarios | Registered scenarios (orphan scenarios flagged with `is_orphan: true`) | **200 OK** |
| `GET` | `/api/v1/scenarios/{id}` | Get scenario details & versions | Scenario definition, input parameter types, version history | **200 OK** / 404 |
| `PUT` | `/api/v1/scenarios/{id}` | Update scenario definition | Updates DSL (**automatically increments to new `version++`**) | **200 OK** (`{ version: 2 }`) |
| `DELETE` | `/api/v1/scenarios/{id}` | Delete scenario | Query: `?force_abort=true` (supports force-aborting active jobs) | **200 OK** / 409 (In Use) |
| `GET` | `/api/v1/scenarios/orphans` | List orphan scenarios | Detects orphan scenarios depending on deleted targets | **200 OK** (`{ orphans: [...] }`) |
| `POST` | `/api/v1/scenarios/cleanup` | Bulk-clean orphan scenarios | Query: `?dry_run=true&archive=true&target_id=xxx` | **200 OK** (`{ deleted: 3, archive_url: "..." }`) |
| `POST` | `/api/v1/scenarios/{id}/run` | **Start scenario run (Pre-flight)** | Input: `{ inputs: { target_spine: "spine1" } }` ➔ Acquires lease lock | **202 Accepted** (`{ job_id, status: "RUNNING", stream_url }`) / 422 (Target OFFLINE) / 409 (Locked) |
| `GET` | `/api/v1/jobs/{id}` | Get job status & step logs | Current step, all step outputs, pass/fail verdict, locked devices | **200 OK** |
| `POST` | `/api/v1/jobs/{id}/cancel` | **Force-abort running job (ABORT)** | Signals cancellation to running goroutines and releases locks | **200 OK** (`{ status: "ABORTED" }`) |

---

#### 3. State, Events & Real-Time Stream API (`/api/v1/states`, `/api/v1/events`)

| Method | Path | Role | Request / Response Overview | Key Status Codes |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/states/raw` | List Raw States | Query: `?target=spine1&oid_prefix=IF-MIB::` | **200 OK** |
| `GET` | `/api/v1/states/derived` | List Derived States | Query: `?namespace=bgp` | **200 OK** |
| `GET` | `/api/v1/states/transitions` | Get state transition history | Timeline list of state changes (Before/After Diffs) | **200 OK** |
| `GET` | `/api/v1/states/transitions/export` | Export state transitions (CSV/JSON) | File download of device parameter change diffs | **200 OK** (`Content-Type: text/csv`) |
| `GET` | `/api/v1/events/stream` | **SSE Real-Time Stream** | Header: `Accept: text/event-stream` (live progress & state changes) | **200 OK** (`text/event-stream`) |
| `GET` | `/api/v1/events/poll` | **Long Polling Fallback** | Query: `?since_id=123&timeout=30s` (for non-SSE environments) | **200 OK** / 304 Not Modified |
| `GET` | `/api/v1/mibs/tree` | Get MIB tree & OID lookup | MIB tree structure and OID symbol reverse-lookup data | **200 OK** |

---

#### 4. Operations, Audit & System Health API (`/api/v1/audit`, `/api/v1/system`, `/healthz`)

| Method | Path | Role | Request / Response Overview | Key Status Codes |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/audit/logs` | List operational audit logs | Query: `?from=...&to=...&user_id=...` | **200 OK** |
| `GET` | `/api/v1/audit/export` | **Download bulk audit evidence package** | Exports zip containing all audit logs, job evidence, and SHA-256 signature | **200 OK** (`Content-Type: application/zip`) |
| `POST` | `/v1/system/backups` | Create full-system backup | Archives all entities into `.tar.gz` and returns metadata & `download_url` | **200 OK** (`application/json`) |
| `GET` | `/v1/system/downloads/:filename` | Download backup archive | Gzip stream download protected against path traversal | **200 OK** (`Content-Type: application/gzip`) |
| `POST` | `/v1/system/restores` | Apply full-system restore | Verifies backup archive and restores atomically within a transaction | **200 OK** (`{ restored: true }`) |
| `GET` | `/healthz` | Process liveness probe | HTTP 200 confirming process is alive | **200 OK** |
| `GET` | `/readyz` | Dependency readiness probe | Verifies DB connectivity, UDP 162 bind, and Poller health | **200 OK** / 503 Service Unavailable |
| `GET` | `/api/v1/system/health` | System Deep Health | DB connection count, UDP drops, batch queue backlog rate | **200 OK** |
