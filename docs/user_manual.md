# Musubi User Manual

> **Language:** **English** | [日本語](user_manual.ja.md)

**SNMP Scenario Orchestrator (Musubi)** is an open-source network testing and operational automation platform that executes scenario-based automated tests, state monitoring, and event-driven control across multiple SNMP Agents (network devices).

This document is a comprehensive user manual covering everything from initial setup for first-time engineers to daily scenario authoring, execution, and system operations for operators.

---

## 📑 Table of Contents

1. [Musubi Overview & Core Concepts](#1-musubi-overview--core-concepts)
2. [Quick Start & Environment Setup](#2-quick-start--environment-setup)
   - 2.1 [Prerequisites](#21-prerequisites)
   - 2.2 [Instant Startup with Docker Compose (Recommended)](#22-instant-startup-with-docker-compose-recommended)
   - 2.3 [Standalone Startup in SQLite Mode & Configuration Management](#23-standalone-startup-in-sqlite-mode--configuration-management)
   - 2.4 [Running the Standalone E2E Verification Script](#24-running-the-standalone-e2e-verification-script)
   - 2.5 [One-Command Local Standalone Startup (make run)](#25-one-command-local-standalone-startup-make-run)
3. [Managing Credential Profiles & Target Devices](#3-managing-credential-profiles--target-devices)
4. [Complete Scenario Authoring Guide (DSL & CEL Specification)](#4-complete-scenario-authoring-guide-dsl--cel-specification)
5. [Scenario Registration, Execution, Progress Monitoring & Ad-hoc Execution](#5-scenario-registration-execution-progress-monitoring--ad-hoc-execution)
   - 5.1 [Registering a Scenario (Import)](#51-registering-a-scenario-import)
   - 5.2 [Executing a Scenario (Run Job)](#52-executing-a-scenario-run-job)
   - 5.3 [Checking Job Progress, Fetching Logs & Force Cancellation](#53-checking-job-progress-fetching-logs--force-cancellation)
   - 5.4 [Real-Time Stream Subscription via SSE (Server-Sent Events)](#54-real-time-stream-subscription-via-sse-server-sent-events)
   - 5.5 [On-Demand One-Shot Direct Scenario Execution (Ad-hoc Execution)](#55-on-demand-one-shot-direct-scenario-execution-ad-hoc-execution)
6. [Monitoring Dashboard & Visualization (Grafana & Standalone HTMX Web UI)](#6-monitoring-dashboard--visualization-grafana--standalone-htmx-web-ui)
   - 6.1 [Interactive Filters at the Top of the Dashboard (User-Specified)](#61-interactive-filters-at-the-top-of-the-dashboard-user-specified)
   - 6.2 [Smooth Display & Pagination for Large Record Sets (2000+ Records)](#62-smooth-display--pagination-for-large-record-sets-2000-records)
   - 6.3 [Available Panels](#63-available-panels)
   - 6.4 [Standalone HTMX Web Frontend (musubi-web)](#64-standalone-htmx-web-frontend-musubi-web)
7. [Operations, Maintenance & Lifecycle Management](#7-operations-maintenance--lifecycle-management)
   - 7.1 [Log Retention Operations (In-Process Cleaner Worker & Purging)](#71-log-retention-operations-in-process-cleaner-worker--purging)
   - 7.2 [Orphan Scenario Detection & Automatic Cleanup](#72-orphan-scenario-detection--automatic-cleanup)
   - 7.3 [Safe Target Device Deletion Workflow](#73-safe-target-device-deletion-workflow)
   - 7.4 [System Backup & Restore](#74-system-backup--restore)
8. [Troubleshooting & FAQ](#8-troubleshooting--faq)
9. [Best Practices for User Experience (UX/DX)](#9-best-practices-for-user-experience-uxdx)

---

## 1. Musubi Overview & Core Concepts

### 1.1 Problems Musubi Solves
* **Autonomous Testing in Air-Gapped Environments**: Runs completely self-contained with zero external dependencies (single binary or Docker container), even in secure, isolated lab environments without internet access.
* **Real-Time Trap/Inform-Driven Verification**: Eliminates the latency of periodic polling by detecting SNMP Trap / Inform messages sent from devices within milliseconds and advancing scenarios immediately.
* **Declarative State Evaluation with CEL (Common Expression Language)**: Evaluate pass/fail conditions using concise declarative expressions such as `raw['spine1']['IF-MIB::ifOperStatus.1'] == 'up'` instead of writing complex imperative scripts.
* **Exclusive Locking & Lifecycle Protection**: Prevents target device contention across multiple engineers and concurrent test runs via Lease Locks, protecting devices from misconfiguration or accidental disruption during changes.

### 1.2 Core Concept Glossary

```mermaid
graph LR
    Credential[CredentialProfile\nSNMP v2c/v3 Credentials] --> Target[Target Device\nNetwork Device]
    Target --> LeaseLock[Target Lease Lock\nExecution Mutual Exclusion]
    Scenario[Scenario DSL\nYAML Definition File] --> Job[Job Execution\nScenario Execution Instance]
    Job --> LeaseLock
    Target --> SNMPCollector[SNMP Collector\nTrap/Inform/Polling]
    SNMPCollector --> StateRepo[State Repository\nRaw / Derived State]
    StateRepo --> CELEvaluator[CEL Evaluator\nwait.until Evaluation]
    CELEvaluator --> Job
```

| Term | Description |
| :--- | :--- |
| **Target** | A network device under test or monitoring (router, switch, firewall, server, etc.). Stores hostname/IP, port, and operational status. |
| **CredentialProfile** | SNMP connection credential definition for v1, v2c (Community), or v3 (USM: MD5/SHA/SHA256, DES/AES). Can be shared across multiple targets. |
| **Scenario DSL** | A test procedure written in YAML. Defines required target locks, input parameters, execution steps, and teardown procedures. |
| **Job** | An execution instance of a scenario. Records execution status (`QUEUED`, `RUNNING`, `SUCCESS`, `FAILED`, `ABORTED`) and the outcome of each step. |
| **State Repository** | An in-memory indexed store managing the latest SNMP states collected from devices (`Raw State`) and aggregated/computed states (`Derived State`). |
| **CEL (Common Expression Language)** | A fast, safe expression evaluation language developed by Google, used for `wait.until` condition evaluation in scenarios. |
| **Notification Hub** | A Pub/Sub engine that streams state changes and job progress events in real time via SSE (Server-Sent Events) and Long-Polling. |

---

## 2. Quick Start & Environment Setup

### 2.1 Prerequisites
* **Docker & Docker Compose** (Recommended: Docker 24.0+, Docker Compose v2.20+)
* Or **Go 1.22+** (for local execution and development without Docker)
* Note: Even in isolated environments where Docker is unavailable, Musubi runs fully autonomously as a standalone process using embedded SQLite.

---

### 2.2 Instant Startup with Docker Compose (Recommended)

Run the following command from the repository root to automatically build and launch Musubi Server, Mock SNMP Agent, VictoriaMetrics (TSDB), and Grafana:

```bash
# Build containers and start them in the background
docker compose up -d --build
```

#### Service Port Reference

| Service Name | Port | Protocol | Purpose |
| :--- | :--- | :--- | :--- |
| **musubi-server** | `8080` | HTTP | Musubi REST API, SSE streams, `/metrics` endpoint |
| **musubi-server** | `162` | UDP | SNMP Trap / Inform receiver listener (port mapping: `162:162/udp`) |
| **mock-snmp-agent** | `161` | UDP | Pure-Go mock SNMP agent for testing |
| **victoriametrics** | `8428` | HTTP | High-performance TSDB (Prometheus-compatible metrics collection and storage) |
| **grafana** | `3000` | HTTP | Real-time visualization dashboard (`http://localhost:3000`) |
| **postgres** | `5432` | TCP | Relational persistence storage (`musubi/musubi_secret`) |

```bash
# Health check
curl -s http://localhost:8080/v1/system/healths | jq .
```

---

### 2.3 Standalone Startup in SQLite Mode & Configuration Management

In air-gapped or lightweight test environments without an external RDBMS or container runtime, Musubi can run as a single process backed by SQLite.

#### 1. Build & Prepare Configuration File
```bash
# Compile all binaries (outputs musubi-server, musubi-cli, mock-snmp-agent, musubi-web into bin/)
make build

# Copy the example configuration template
cp config.example.yaml config.yaml
```

#### 2. Key `config.yaml` Settings
```yaml
server:
  port: 8080             # HTTP REST / SSE API port
  snmp_trap_port: 162    # SNMP Trap / Inform listening port (can be changed to e.g. 1162 if non-root)

database:
  driver: "sqlite3"      # "sqlite3" or "postgres"
  dsn: "file:./data/musubi.db?cache=shared&_fk=1"

backup:
  enabled: true          # In-process scheduled automatic backup
  interval: "1h"         # Backup interval (e.g. 1h, 24h)
  dir: "./backups"       # Archive output directory
  max_keep: 7            # Maximum retained generations (older archives are rotated out automatically)

retention:
  enabled: true          # Scheduled log retention purge
  interval: "24h"
  days: 30
```

#### 3. Start the Server and Mock Agent
```bash
# Start Musubi Server (automatically loads config.yaml or falls back to defaults)
./bin/musubi-server

# In another terminal, start the Mock SNMP Agent for testing
./bin/mock-snmp-agent
```

> [!TIP]
> **Environment Variable Overrides**:
> You can inject configuration directly via environment variables without creating a config file:
> ```bash
> DATABASE_DRIVER=sqlite3 DATABASE_DSN="file:./data/musubi.db?cache=shared&_fk=1" PORT=8080 ./bin/musubi-server
> ```
> To switch to PostgreSQL, specify:
> ```bash
> DATABASE_DRIVER=postgres DATABASE_DSN="postgres://musubi:musubi_secret@localhost:5432/musubi?sslmode=disable" ./bin/musubi-server
> ```

---

### 2.4 Running the Standalone E2E Verification Script

Without relying on external containers, you can temporarily launch Musubi Server, Mock SNMP Agent, and the CLI locally to run a full end-to-end automated verification — covering target registration, Ping reachability, scenario execution, fault injection, backup creation, and restore recovery after simulated data corruption — with a single command:

```bash
make sqlite-e2e
```

When all steps complete successfully, `All SQLite E2E tests passed successfully!` is displayed.

---

### 2.5 One-Command Local Standalone Startup (make run)

To launch the Mock SNMP Agent, Musubi Server (SQLite), and the HTMX Web frontend all at once without a container stack and verify behavior immediately in your browser, run:

```bash
make run
```

This command automatically builds binaries into `bin/`, resolves port conflicts automatically (switching to port `18080` if `8080` is already in use by another process), seeds the initial target `spine1`, and serves the Web dashboard at `http://localhost:3001`. Press `Ctrl + C` to gracefully stop all processes.

---

## 3. Managing Credential Profiles & Target Devices

### 3.1 Creating a Credential Profile

Register the SNMP authentication credentials used to connect to target devices.

#### Creating via CLI
```bash
# Create an SNMP v3 (AuthPriv) credential profile
./bin/musubi-cli credentials create \
  --name "v3-core-admin" \
  --version "v3" \
  --sec-level "authPriv" \
  --username "snmpadmin" \
  --auth-proto "SHA256" \
  --auth-pass "AuthPassword123!" \
  --priv-proto "AES" \
  --priv-pass "PrivPassword123!"

# Create an SNMP v2c (Community) credential profile
./bin/musubi-cli credentials create \
  --name "v2c-public" \
  --version "v2c" \
  --community "public"
```

#### Creating via REST API
```bash
curl -X POST http://localhost:8080/v1/credentials \
  -H "Content-Type: application/json" \
  -d '{
    "name": "v3-core-admin",
    "version": "v3",
    "sec_level": "authPriv",
    "username": "snmpadmin",
    "auth_protocol": "SHA256",
    "auth_passphrase": "AuthPassword123!",
    "priv_protocol": "AES",
    "priv_passphrase": "PrivPassword123!"
  }'
```

---

### 3.2 Registering a Target Device

```bash
# Register a target via CLI
./bin/musubi-cli targets create \
  --name "spine1" \
  --host "192.168.10.1" \
  --port 161 \
  --credential "v3-core-admin" \
  --labels "role=spine,site=dc1,model=switch-x"

# Verify connectivity (SNMP Ping)
./bin/musubi-cli targets ping --name "spine1"
```

#### Registering a Target via REST API
```bash
curl -X POST http://localhost:8080/v1/targets \
  -H "Content-Type: application/json" \
  -d '{
    "name": "spine1",
    "description": "DC1 Core Spine Switch 1",
    "host": "192.168.10.1",
    "port": 161,
    "credential_id": "cred-v3-core-admin",
    "labels": {
      "role": "spine",
      "site": "dc1"
    }
  }'
```

---

### 3.3 Target Device Lifecycle & Draining

A target device transitions through the following statuses:

```
 ONLINE ──(Drain API)──> DRAINING ──(All Jobs Done)──> OFFLINE / DELETED
    │
    └──(Maintenance API)──> MAINTENANCE (Tests Suspended / Lock Rejected)
```

1. **ONLINE**: Normal operating state. New jobs can acquire locks and execute scenarios.
2. **DRAINING**: For planned maintenance. **Allows currently running jobs to finish while blocking new jobs from acquiring locks.**
   ```bash
   # Initiate drain via CLI
   ./bin/musubi-cli targets drain --name "spine1"
   ```
3. **MAINTENANCE**: Under maintenance. Pre-flight validation immediately rejects job submissions with `422 Unprocessable Entity`.
4. **OFFLINE / DELETED**: Stopped or deleted.

---

## 4. Complete Scenario Authoring Guide (DSL & CEL Specification)

In Musubi, test procedures are authored in a clean, readable **YAML DSL**.

### 4.1 Basic Scenario YAML Structure

```yaml
# ==============================================================================
# Scenario Metadata
# ==============================================================================
name: "spine-linkdown-failover-test"
description: "Verify BGP failover triggered by bringing down a Spine1 interface"
version: 1

# ==============================================================================
# Target Exclusive Locks (Required)
# Acquires exclusive lease locks at scenario start and releases them automatically upon completion.
# ==============================================================================
target_locks:
  - "spine1"
  - "spine2"

# ==============================================================================
# Dynamic Input Parameters (Overridable at runtime via CLI or API)
# ==============================================================================
inputs:
  target_interface:
    type: "string"
    description: "Target interface OID index under test"
    default: "1"
    required: true
  wait_timeout:
    type: "string"
    description: "Maximum timeout waiting for state convergence"
    default: "10s"

# ==============================================================================
# Main Test Steps (Executed sequentially from top to bottom)
# ==============================================================================
steps:
  # Step 1: Verify initial state (link is UP)
  - id: "step1_verify_initial_link_up"
    name: "Verify initial link operational status"
    target: "spine1"
    wait:
      until: "raw['spine1']['IF-MIB::ifOperStatus.' + inputs.target_interface] == 'up' || raw['spine1']['1.3.6.1.2.1.2.2.1.8.' + inputs.target_interface] == 1"
      timeout: "${inputs.wait_timeout}"
      interval: "200ms"

  # Step 2: Inject intentional link-down via SNMP SET (fault injection)
  - id: "step2_inject_link_down"
    name: "Intentionally shut down Spine1 interface (ifAdminStatus=down)"
    target: "spine1"
    action: "action.snmp_set"
    params:
      oid: "1.3.6.1.2.1.2.2.1.7.${inputs.target_interface}"  # IF-MIB::ifAdminStatus
      type: "int"
      value: 2                                               # 2 = down
    ignore_error: false

  # (Optional) Step 2.5: Bulk-fetch interface MIB table via SNMP Bulk-Get
  # - id: "step2_5_bulk_get_interfaces"
  #   name: "Bulk-fetch IF-MIB table"
  #   target: "spine1"
  #   action: "action.snmp_bulk_get"
  #   params:
  #     oid: "1.3.6.1.2.1.2.2.1"
  #     non_repeaters: 0
  #     max_repetitions: 10

  # Step 3: Wait for link-down detection via Trap or Polling
  - id: "step3_wait_for_oper_status_down"
    name: "Confirm link-down detection"
    target: "spine1"
    wait:
      until: "raw['spine1']['IF-MIB::ifOperStatus.' + inputs.target_interface] == 'down' || raw['spine1']['1.3.6.1.2.1.2.2.1.8.' + inputs.target_interface] == 2"
      timeout: "5s"
      interval: "100ms"

  # Step 4: Verify route failover to peer device (Spine2)
  - id: "step4_verify_failover_route"
    name: "Confirm Spine2 promotion to active route"
    target: "spine2"
    wait:
      until: "derived['cluster.primary_spine'] == 'spine2'"
      timeout: "10s"
      interval: "500ms"

# ==============================================================================
# Cleanup / Rollback Procedure (Teardown)
# Guaranteed to run at the end even if a step fails or times out.
# ==============================================================================
teardown:
  - id: "teardown_restore_link"
    name: "Restore Spine1 interface (ifAdminStatus=up)"
    target: "spine1"
    action: "action.snmp_set"
    params:
      oid: "1.3.6.1.2.1.2.2.1.7.${inputs.target_interface}"
      type: "int"
      value: 1                                               # 1 = up
    ignore_error: true
```

---

### 4.2 CEL (Common Expression Language) Expression Reference

`wait.until` conditions are evaluated using fast, type-safe Google CEL expressions.

#### Available Built-in Scopes

| Scope | Description | Example |
| :--- | :--- | :--- |
| `raw['<target>']['<oid_or_name>']` | Latest SNMP value for the specified target (updated via Trap/Inform/Get) | `raw['spine1']['IF-MIB::ifOperStatus.1'] == 'up'` |
| `derived['<key>']` | Aggregated or computed derived status maintained by the system | `derived['cluster.health'] == 'HEALTHY'` |
| `inputs['<key>']` or `inputs.<key>` | Dynamic input value passed when executing the scenario | `raw['spine1']['status'] == inputs.expected_val` |

#### Common CEL Operators & Functions

```javascript
// 1. Equality and comparison operators
raw['spine1']['status'] == 1
raw['spine1']['cpu_usage'] < 80.0
raw['spine1']['bgp_peer_count'] >= inputs.min_peers

// 2. Logical operators (AND / OR / NOT)
(raw['spine1']['link1'] == 'up') && (raw['spine2']['link1'] == 'up')
raw['spine1']['oper'] == 'down' || raw['spine1']['admin'] == 'down'
! (raw['spine1']['is_rebooting'] == true)

// 3. String operations & regular expressions
raw['spine1']['sysDescr'].contains("RouterOS")
raw['spine1']['hostname'].startsWith("tokyo-core-")
raw['spine1']['version'].matches("^v[0-9]+\\.[0-9]+")

// 4. Collection / list membership
raw['spine1']['active_vlan'] in [10, 20, 30]
```

---

### 4.3 Practical Scenario Templates

#### Template 1: BGP Peer State Monitoring & Route Convergence Test
```yaml
name: "bgp-neighbor-established-check"
description: "Verify BGP peer reaches ESTABLISHED state (6) and route count exceeds threshold"
target_locks: ["leaf1"]
inputs:
  peer_ip:
    type: "string"
    default: "192.168.100.1"
steps:
  - id: "check_bgp_state"
    target: "leaf1"
    wait:
      # 6 = Established (BGP4-MIB::bgpPeerState)
      until: "raw['leaf1']['1.3.6.1.2.1.15.3.1.2.' + inputs.peer_ip] == 6"
      timeout: "30s"
      interval: "1s"
```

#### Template 2: CPU & Memory High-Load Alert Verification Test
```yaml
name: "cpu-load-threshold-check"
description: "Verify CPU utilization remains stable below threshold"
target_locks: ["spine1"]
steps:
  - id: "check_cpu_utilization"
    target: "spine1"
    wait:
      until: "raw['spine1']['HOST-RESOURCES-MIB::hrProcessorLoad.1'] < 75"
      timeout: "15s"
      interval: "1s"
```

---

## 5. Scenario Registration, Execution, Progress Monitoring & Ad-hoc Execution

### 5.1 Registering a Scenario (Import)

Register your authored YAML file with Musubi Server.

```bash
# Register or update a scenario via CLI
./bin/musubi-cli scenarios import --file ./scenarios/linkdown.yaml
```

```bash
# Register a scenario via REST API
curl -X POST http://localhost:8080/v1/scenarios \
  -H "Content-Type: application/json" \
  -d '{
    "name": "spine-linkdown-failover-test",
    "description": "Spine1 Linkdown test",
    "dsl_yaml": "'"$(cat ./scenarios/linkdown.yaml | sed 's/"/\\"/g' | awk '{printf "%s\\n", $0}')"'"
  }'
```

---

### 5.2 Executing a Scenario (Run Job)

```bash
# Start execution via CLI
./bin/musubi-cli scenarios run --name "spine-linkdown-failover-test"
```

#### Executing via REST API with Input Parameters
```bash
curl -X POST http://localhost:8080/v1/scenarios/spine-linkdown-failover-test/runs \
  -H "Content-Type: application/json" \
  -d '{
    "inputs": {
      "target_interface": "2",
      "wait_timeout": "15s"
    }
  }'
```
**Example Response (`202 Accepted`):**
```json
{
  "job_id": "job-7b9a2c-174839201",
  "status": "QUEUED",
  "scenario_name": "spine-linkdown-failover-test",
  "scenario_version": 1,
  "created_at": "2026-08-22T14:30:00Z"
}
```

---

### 5.3 Checking Job Progress, Fetching Logs & Force Cancellation

```bash
# Inspect detailed job status
./bin/musubi-cli jobs status --id "job-7b9a2c-174839201"

# Fetch step execution logs for a job
./bin/musubi-cli jobs logs --id "job-7b9a2c-174839201"

# Safely force-cancel a running job (automatically executes Teardown)
./bin/musubi-cli jobs cancel --id "job-7b9a2c-174839201"
```

---

### 5.4 Real-Time Stream Subscription via SSE (Server-Sent Events)

Frontends and CI/CD scripts can subscribe to state transitions and step progress events in real time.

```bash
# Subscribe to the SSE stream
curl -N http://localhost:8080/v1/events/stream
```

**Example Received Events:**
```json
data: {"id":"evt-101","topic":"job.step_advanced","payload":{"job_id":"job-1","step_id":"step1_verify_initial_link_up","status":"SUCCESS"},"timestamp":"2026-08-22T14:30:02Z"}

data: {"id":"evt-102","topic":"state.transition","payload":{"target":"spine1","state_key":"IF-MIB::ifOperStatus.1","old_value":"up","new_value":"down","trigger":"TRAP"},"timestamp":"2026-08-22T14:30:05Z"}
```

---

### 5.5 On-Demand One-Shot Direct Scenario Execution (Ad-hoc Execution)

For **one-off, non-repeating tests** such as daily operational checks, temporary reachability verifications, or CI/CD patrol runs, you can execute an inline YAML definition in a single API call without pre-registering it in the scenario catalog.

#### 💡 Key Features & Benefits
1. **Zero Catalog Pollution**: Temporary one-shot scenarios are never registered or accumulated in `GET /v1/scenarios`.
2. **Complete Logging & Audit Trail**:
   - **Job History (`Job`)**: Persists execution status, inputs/outputs, start/end timestamps, and duration in the database.
   - **State Transition Logs (`StateTransitionLog`)**: Records MIB value changes from SNMP Get, BulkGet, Set, and Inform-Request in real time (searchable in Grafana).
   - **Audit Logs (`AuditLog`)**: Automatically records actor, client IP, target devices, and DSL structure as audit evidence.
   - **Metrics**: Automatically exports job execution metrics to Prometheus / VictoriaMetrics.
3. **Supports Both Synchronous (`wait=true`) & Asynchronous (`wait=false`) Modes**:
   - Use synchronous mode when calling from CLI scripts or `curl` to receive immediate pass/fail status and duration, or asynchronous mode for long-running scenarios.

#### REST API Endpoint
* **Path**: `POST /v1/scenarios/adhoc`
* **Auth**: Bearer JWT

#### Example 1: Synchronous Execution (Immediate One-Shot Result)
Setting `"wait": true` holds the HTTP connection open until all steps succeed (or fail) and returns the final status immediately.

```bash
curl -X POST http://localhost:8080/v1/scenarios/adhoc \
  -H "Content-Type: application/json" \
  -d '{
    "name": "adhoc-8step-linkdown-recovery",
    "wait": true,
    "inputs": {
      "target": "spine1"
    },
    "dsl_yaml": "'"$(cat examples/scenarios/adhoc_8step_linkdown_recovery.yaml | sed 's/"/\\"/g' | awk '{printf "%s\\n", $0}')"'"
  }'
```

**Example Synchronous Response (`200 OK`):**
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

#### Example 2: Asynchronous Execution (Long-Running Jobs & Progress Streaming)
With `"wait": false` (the default), the API immediately returns `202 Accepted` so you can track progress in real time via SSE.

```bash
curl -X POST http://localhost:8080/v1/scenarios/adhoc \
  -H "Content-Type: application/json" \
  -d '{
    "name": "adhoc-spine-check",
    "wait": false,
    "dsl_yaml": "'"$(cat examples/scenarios/adhoc_8step_linkdown_recovery.yaml | sed 's/"/\\"/g' | awk '{printf "%s\\n", $0}')"'"
  }'
```

**Example Asynchronous Response (`202 Accepted`):**
```json
{
  "job_id": "job-adhoc-1757112000000001",
  "scenario_id": "adhoc-spine-check",
  "status": "RUNNING",
  "locked_targets": ["spine1"],
  "stream_url": "/v1/events/streams?topics=job.step_advanced&job_id=job-adhoc-1757112000000001"
}
```

#### Sample Scenario Walkthrough (`examples/scenarios/adhoc_8step_linkdown_recovery.yaml`)
A realistic link-fault and recovery test sample containing **8+ requests (10 requests total)** including **SNMP Inform-Request waiting** is provided for this feature:
- **Steps 1–3**: Fetch system info (`sysDescr`, `sysName`) and Port 1 initial status (`ifAdminStatus.1`, `ifOperStatus.1`) (3 Get requests)
- **Steps 4–5**: Bulk-fetch all interface counters and Port 2 status (2 BulkGet requests)
- **Step 6**: Inject forced link-down on Port 1 (`action.snmp_set`, `ifAdminStatus.1 = 2`) (1 Set request)
- **Step 7**: **Wait for SNMP Inform-Request from the agent (`ifOperStatus.1 == 2`)** (Musubi automatically replies with an RFC 3416-compliant Response-PDU ACK)
- **Step 8**: Confirm Port 1 is down (1 Get request)
- **Step 9**: Administratively restore Port 1 (`action.snmp_set`, `ifAdminStatus.1 = 1`) (1 Set request)
- **Step 10**: **Wait for SNMP Inform-Request from the agent (`ifOperStatus.1 == 1`)**
- **Steps 11–12**: Confirm recovery and perform final verification of all interfaces (1 Get request, 1 BulkGet request)

---

## 6. Monitoring Dashboard & Visualization (Grafana & Standalone HTMX Web UI)

Musubi ships with an official Grafana dashboard (`deploy/grafana/dashboards/musubi_overview.json`) integrated with VictoriaMetrics (TSDB) and PostgreSQL.

* **Access URL**: `http://localhost:3000/d/musubi-overview`
* **Authentication**: Anonymous viewing enabled, or `admin / admin`

![Musubi Grafana Dashboard](images/grafana_dashboard.png)

### 6.1 Interactive Filters at the Top of the Dashboard (User-Specified)
Interactive filter controls are placed at the top of the Grafana dashboard to narrow down logs in real time:

| Filter Variable | Type | Description & Usage |
| :--- | :--- | :--- |
| **`Target Device` (`$target`)** | Dropdown | Select `All` or a registered target name (`spine1`, `spine2`, etc.) to filter immediately by device. |
| **`Trigger Source` (`$trigger`)** | Dropdown | Filter by data acquisition source (`All`, `TRAP`, `INFORM`, `BULK_GET`, `POLLING`, `SET`, `API`). |
| **`Job Status` (`$status`)** | Dropdown | Filter scenario execution history by job outcome (`All`, `SUCCESS`, `FAILED`, `RUNNING`, `QUEUED`, `ABORTED`). |
| **`Search Filter` (`$search`)** | Text input | Partial-match search across MIB names (e.g. `IF-MIB`), OIDs (e.g. `ifOperStatus`), scenario names, action names, and usernames. |
| **Time Range Selector (Timepicker)** | Standard UI | Adjust the top-right time range ("Last 15 minutes", "Last 1 hour", "Yesterday", custom range, etc.) to rapidly query logs within the selected window via `$__timeFilter`. |

### 6.2 Smooth Display & Pagination for Large Record Sets (2000+ Records)
* **Fast Pagination**: Table panels enable pagination at 25 rows per page, ensuring smooth browser rendering even when 2,000+ records accumulate.
* **In-Table Real-Time Search & Sorting**: Click any table header to sort ascending/descending, and use per-column instant filtering.

### 6.3 Available Panels
1. **Resource & Bandwidth Monitoring**: CPU utilization, memory consumption, network throughput (Rx/Tx).
2. **SNMP Telemetry**: Incoming Trap/Inform rate, SNMP Request processing rate, P95 latency.
3. **Latest MIB Data Cache (Panel 5)**: MIB transition history filterable by time range, device, trigger, and free-text search.
4. **Target Inventory & Status (Panel 6)**: Device status, port, credential profile, and last heartbeat.
5. **Scenario Job Execution History (Panel 8)**: Job outcomes, execution timestamps, and trigger sources over time.
6. **Admin & API Audit Logs (Panel 9)**: Audit trail of user actions, client IPs, and executed API operations.

### 6.4 Standalone HTMX Web Frontend (musubi-web)

For air-gapped or on-premises environments without Docker, Grafana, or VictoriaMetrics—or for developers wanting lightweight local verification—Musubi includes a standalone Web frontend (`cmd/musubi-web`) built with Go's standard HTTP server (`embed.FS`) and HTMX.

* **Access URL**: `http://localhost:3001` (default)
* **Design Specification & Rationale**: [ADR-0003: Standalone HTMX Frontend Architecture](adr/0003-standalone-htmx-frontend-architecture.md)

#### 1. Unified Monitoring Dashboard (`/`)
Displays the same core metrics provided in Grafana (CPU, memory, Goroutines, SNMP packet rates, target device inventory, MIB cache, scenario job history, and audit logs) in real time via HTML templates and HTMX polling (`hx-trigger="every 3s"`) with zero external network calls.

![Musubi Web Dashboard](images/frontend_dashboard.png)

* **System Metrics**: Real-time CPU, Go runtime memory (Heap/Sys), Goroutine count, and SNMP Request/Trap processing rates scraped from `/metrics` (Prometheus exporter).
* **Target Device Inventory**: Registered device status, IP address, port, credential profile, and latest health check state.
* **Real-Time MIB Cache**: Latest IF-MIB / IP-MIB values alongside previous values and update sources (`TRAP` / `INFORM` / `POLL`).
* **Job Execution History & Audit Logs**: Recent scenario execution statuses (`SUCCESS` / `FAILED`) and REST API operation audit trails.

#### 2. Interactive Scenario Studio & One-Shot Runner (`/scenarios`)
Supports direct YAML authoring, loading preset templates (link-down/recovery verification, bulk state inspection, etc.), one-click pre-flight syntax validation, and instant one-shot execution (`POST /v1/scenarios/adhoc`).

![Musubi Scenario Studio](images/frontend_scenarios.png)

* **Interactive YAML Editor**: Click preset buttons to insert ready-to-use scenario YAML templates.
* **Syntax Validation**: Click `"Validate Syntax"` to validate YAML syntax and required fields before submitting to the server.
* **Instant One-Shot Execution**: Click `"Run Ad-hoc Scenario"` to invoke `musubi-server`'s `/v1/scenarios/adhoc` API directly, immediately acquiring target exclusive locks and starting the test.
* **HTMX Real-Time Progress Tracking**: Automatically polls running job status every 2 seconds to reflect step progression and execution logs live in the browser.

#### 3. Launch Commands & Static Site Generation (SSG)

```bash
# 1. Start the entire stack (Mock Agent + Core Server + Web UI) with one command
make run
# -> Open http://localhost:3001 in your browser

# 2. Run the Web server standalone (default: port 3001, API endpoint http://localhost:8080)
./bin/musubi-web --port 3001 --api-endpoint http://localhost:8080

# 3. Export a completely offline HTML bundle via Static Site Generation (SSG)
./bin/musubi-web --ssg-export ./dist
# -> Generates dist/index.html, dist/scenarios.html, dist/static/

# 4. Automated E2E UI verification & snapshot generation via Headless Chrome
make frontend-e2e
# -> Outputs docs/images/frontend_dashboard.png, docs/images/frontend_scenarios.png, test_reports/frontend_e2e_report.html
```

---

## 7. Operations, Maintenance & Lifecycle Management

### 7.1 Log Retention Operations (In-Process Cleaner Worker & Purging)

Musubi requires no OS-dependent cron daemon (`crontab` or Task Scheduler). Instead, an **in-process, cross-platform Background Cleaner Worker** autonomously rotates and purges historical logs.

#### 1. Automatic Purge Configuration via Environment Variables
Simply set the following environment variables at server startup (or in `docker-compose.yml`), and the background worker will periodically delete expired `state_transition_logs`, `jobs`, and `audit_logs`:

```yaml
environment:
  - RETENTION_INTERVAL_HOURS=24   # Purge interval (default: every 24 hours)
  - RETENTION_DAYS=30             # Log retention period (default: 30 days; older records are purged)
```

#### 2. On-Demand Manual Purge via CLI
During maintenance or when disk space is tight, immediately purge logs older than a specified number of days:

```bash
# Purge all logs older than 30 days
./bin/musubi-cli maintenance purge --days 30

# Purge all logs older than 7 days
./bin/musubi-cli maintenance purge --days 7
```

#### 3. Purge via REST API
Trigger log purging over HTTP from external monitoring tools or CI/CD pipelines:

```bash
curl -X POST http://localhost:8080/v1/system/purge \
  -H "Content-Type: application/json" \
  -d '{"days": 30}'
```

#### 4. TSDB (VictoriaMetrics) & Docker Log Rotation
* **VictoriaMetrics**: Configured with `-retentionPeriod=1` (1 month) in `docker-compose.yml`, automatically expiring old TSDB metrics.
* **Docker Logs**: Configured with the `json-file` driver using `max-size: "10m"` and `max-file: "3"`, preventing unbounded container stdout log growth.

---

### 7.2 Orphan Scenario Detection & Automatic Cleanup

When target devices are deleted or decommissioned, Musubi can automatically detect and safely resolve scenarios that still reference those removed targets (orphan scenarios).

```bash
# 1. List orphan scenarios
curl -s http://localhost:8080/v1/scenarios/orphans | jq .

# 2. Bulk-cleanup orphan scenarios
curl -s -X POST http://localhost:8080/v1/scenarios/cleanups | jq .
```

---

### 7.3 Safe Target Device Deletion Workflow

```bash
# Step 1: Drain the target to stop assigning new jobs
./bin/musubi-cli targets drain --name "spine1"

# Step 2: Confirm active jobs have completed, then delete the target
./bin/musubi-cli targets delete --name "spine1"

# Note: For forced deletion (force-aborts running jobs and auto-cleans referencing scenarios)
curl -X DELETE "http://localhost:8080/v1/targets/spine1?force=true&force_abort=true&cleanup_scenarios=true"
```

---

### 7.4 System Backup & Restore

For reliable disaster recovery (DR) and environment cloning in air-gapped or mission-critical test labs, Musubi provides **full-entity backup and transactional restore using SHA-256 checksummed `.tar.gz` archives**.

#### 1. Backup Archive Specification & Contents
Each backup archive (`.tar.gz`) contains three files:
* `manifest.json`: Backup metadata (creation timestamp, schema version, record count per entity).
* `data.json`: Complete JSON-serialized dump of all 9 tables (`Users`, `CredentialProfiles`, `Targets`, `Scenarios`, `ScenarioVersions`, `Jobs`, `JobSteps`, `StateTransitionLogs`, `AuditLogs`), including sensitive SNMP passphrases.
* `checksum.sha256`: SHA-256 hash of `data.json`, verified before restore to detect tampering or corruption.

#### 2. Backup & Restore via CLI

##### Creating a Backup
```bash
# Create with default filename (musubi-backup-<TIMESTAMP>.tar.gz)
./bin/musubi-cli backup create

# Create at a specific output path
./bin/musubi-cli backup create --output /var/backups/musubi-full-20260914.tar.gz
```

##### Restoring from a Backup
```bash
# Safely restore from the specified archive
./bin/musubi-cli backup restore --archive /var/backups/musubi-full-20260914.tar.gz
```
> [!IMPORTANT]
> Restore runs inside a **single database transaction**. Existing data is cleared and restored only after SHA-256 verification succeeds; if any error occurs mid-restore, the transaction automatically rolls back to prevent data corruption.

#### 3. Backup & Download via REST API

##### Creating a Backup (`POST /v1/system/backups`)
```bash
curl -s -X POST http://localhost:8080/v1/system/backups | jq .
```
**Example Response (`200 OK`):**
```json
{
  "filename": "musubi-backup-20260914-120000.tar.gz",
  "file_size": 28410,
  "checksum_sha256": "3a7b8c...",
  "download_url": "/v1/system/downloads/musubi-backup-20260914-120000.tar.gz",
  "created_at": "2026-09-14T12:00:00Z"
}
```

##### Downloading a Backup (`GET /v1/system/downloads/:filename`)
```bash
# Secure download with built-in path-traversal protection
curl -O http://localhost:8080/v1/system/downloads/musubi-backup-20260914-120000.tar.gz
```

##### Restoring from a Backup (`POST /v1/system/restores`)
```bash
curl -s -X POST http://localhost:8080/v1/system/restores \
  -H "Content-Type: application/json" \
  -d '{
    "archive_path": "./backups/musubi-backup-20260914-120000.tar.gz"
  }' | jq .
```

#### 4. In-Process Scheduled Automatic Backup & Generation Rotation
Enabling scheduled backups in `config.yaml` activates an autonomous worker inside the Musubi process—without requiring OS cron—to periodically create archives and prune older generations.

```yaml
backup:
  enabled: true          # Enable scheduled backups
  interval: "1h"         # Backup execution interval (e.g. 1h, 12h, 24h)
  dir: "./backups"       # Directory for storing archives
  max_keep: 7            # Maximum retained generations (oldest archives removed automatically)
```

---

## 8. Troubleshooting & FAQ

### 8.1 Common Error Codes & Resolutions

| HTTP Status | Error Code (`Code`) | Primary Cause | Resolution |
| :--- | :--- | :--- | :--- |
| `404 Not Found` | `TARGET_NOT_FOUND` | A target referenced by the scenario is not registered | Create the target first or verify the target names in `target_locks`. |
| `409 Conflict` | `TARGET_IN_USE` | Target device is currently locked by another job | Wait for the active job to finish, or cancel it with `musubi-cli jobs cancel` if no longer needed. |
| `409 Conflict` | `SCENARIO_IN_USE` | Attempted to delete a scenario that has active jobs | Wait for running jobs to complete, or pass `?force_abort=true` when deleting. |
| `422 Unprocessable`| `TARGET_DRAINING` | Target is in draining state | Return the target status to `ONLINE` after maintenance completes. |
| `422 Unprocessable`| `TARGET_MAINTENANCE`| Target is in maintenance mode | Update the target status once maintenance is finished. |
| `400 Bad Request` | `INVALID_YAML` | Scenario YAML syntax error | Check indentation and required fields (`name`, `steps`). |
| `400 Bad Request` | `INVALID_CEL` | Invalid syntax in a `wait.until` CEL expression | Check matching parentheses and quotes around OID strings. |

---

### 8.2 Frequently Asked Questions (FAQ)

**Q. Does Musubi work with SNMP v1 and v2c devices?**  
A. Yes. Simply specify `version: "v1"` or `version: "v2c"` in your `CredentialProfile` and set the Community string.

**Q. Does Musubi scale to environments with 100+ target devices?**  
A. Yes. Musubi is engineered with a non-blocking internal Batcher and an efficient UDP Trap listener, designed to run stably with 128+ targets and tens of thousands of Traps per second.

**Q. If an error occurs midway through a scenario, are configuration changes rolled back?**  
A. Yes. By defining a `teardown` block in your scenario, rollback steps are guaranteed to execute even if an earlier step fails or times out.

**Q. Can I monitor devices and run scenarios in a browser in an air-gapped environment without Docker or Grafana?**  
A. Yes. The bundled pure-Go `musubi-web` binary lets you run the real-time monitoring dashboard and scenario authoring/execution studio (`http://localhost:3001`) via `make run` or `./bin/musubi-web` with no containers and zero external CDN requests.

**Q. What happens if port 8080 is already in use by another container or process?**  
A. `make run` (`scripts/run_local.sh`) includes automatic port-conflict avoidance: if port `8080` is occupied, it automatically switches `musubi-server` to port `18080` and configures `musubi-web` to connect to `18080` as well.

**Q. Do `musubi-web` and `make run` work on macOS and Windows?**  
A. Yes. Thanks to Go cross-compilation and the standard library (`embed.FS`), `musubi-web` runs natively as a single binary on both macOS (Darwin `arm64`/`amd64`) and Windows (`amd64`). On Windows, you can build an executable via `go build -o bin/musubi-web.exe ./cmd/musubi-web`.

---

## 9. Best Practices for User Experience (UX/DX)

### 9.1 Automated Testing Pipelines with GitOps
Manage scenario YAML files in a Git repository (e.g. `network-scenarios/`) and invoke `musubi-cli` from GitHub Actions or GitLab CI to run automated regression tests on every network change.

```yaml
# Example GitHub Actions workflow step
- name: Run Musubi Scenario Test
  run: |
    ./bin/musubi-cli scenarios import --file ./scenarios/bgp_check.yaml
    ./bin/musubi-cli scenarios run --name "bgp-neighbor-established-check"
```

### 9.2 Local Simulation with Mock Agent
Even without physical hardware on hand, running the bundled `./bin/mock-snmp-agent` lets you immediately run Trap emission and SNMP GET/SET/BulkGet integration tests on your local development machine.

### 9.3 End-to-End SNMP Packet Capture (PCAP) Verification
Capture the entire network traffic flow—from scenario submission through Bulk-Get, SET, Inform-Request receipt, and ACK response—in standard `.pcap` format for packet-level inspection in Wireshark or `tcpdump`.

```bash
# Run E2E packet capture and packet analysis
make pcap-verify
# or
python3 scripts/verify_snmp_pcap_flow.py

# Inspect the generated pcap file
tcpdump -r test_reports/snmp_scenario_flow.pcap -nn -v
```

---

*For more detailed internal architecture and extensibility design, see [docs/architecture.md](architecture.md) and [docs/maintenance_guide.md](maintenance_guide.md).*
