# ZERAXIS

> **Autonomous Cyber Defense Platform** — detect, correlate, remediate, and enforce — end-to-end, without humans in the loop.

[![Tests](https://img.shields.io/badge/tests-139%20passing-brightgreen)](/) [![Race](https://img.shields.io/badge/-race-passing-brightgreen)](/) [![Phases](https://img.shields.io/badge/phases-9%2F9-blue)](/) [![Go](https://img.shields.io/badge/go-1.27-00ADD8)](/)

---

## Table of Contents

- [What is ZERAXIS?](#what-is-zeraxis)
- [Architecture Overview](#architecture-overview)
- [The Two Paths](#the-two-paths)
- [Repository Structure](#repository-structure)
- [Engines](#engines)
  - [Discovery Engine (Phase 2)](#1-discovery-engine-phase-2)
  - [Supply-Chain Engine (Phase 3)](#2-supply-chain-engine-phase-3)
  - [Runtime Engine / Falco (Phase 5)](#3-runtime-engine--falco-phase-5)
  - [Detection Engine (Phase 6)](#4-detection-engine-phase-6)
  - [Correlation Engine (Phase 6)](#5-correlation-engine-phase-6)
  - [Executor Engine (Phase 7)](#6-executor-engine-phase-7)
  - [Shield Engine (Phase 8)](#7-shield-engine-phase-8)
  - [Break-Glass Service (Phase 9)](#8-break-glass-service-phase-9)
  - [K8s Webhook + Policy Distributor (Phase 9)](#9-k8s-webhook--policy-distributor-phase-9)
  - [Multi-Cluster Coherency (Phase 9)](#10-multi-cluster-coherency-phase-9)
- [Event Backbone (NATS)](#event-backbone-nats)
- [Database Schema](#database-schema)
- [Test Coverage](#test-coverage)
- [SLA Evidence](#sla-evidence)
- [Quick Start](#quick-start)
- [Running Tests](#running-tests)
- [Environment Variables](#environment-variables)
- [Port Reference](#port-reference)
- [Security Architecture](#security-architecture)
- [Architecture Invariants](#architecture-invariants)

---

## What is ZERAXIS?

ZERAXIS is a **closed-loop, autonomous cyber defense platform** built on Go, PostgreSQL, NATS, OPA, Falco, and Kubernetes. It continuously monitors running infrastructure for vulnerabilities and runtime threats, correlates findings into incidents, autonomously executes remediation actions, and enforces admission control at both the Docker and Kubernetes layers — all with cryptographic accountability and immutable audit trails.

**No manual intervention is required for the reactive path.** Humans are only involved through optional attestation or emergency break-glass overrides, which themselves require M-of-N cryptographic approval.

---

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          ZERAXIS Platform                                   │
│                                                                             │
│   REACTIVE PATH (Phases 2–7)                                                │
│   ┌──────────┐   ┌──────────────┐   ┌───────────┐   ┌─────────────┐       │
│   │Discovery │──▶│ Supply-Chain │──▶│ Detection │──▶│ Correlation │       │
│   │ Engine   │   │   Engine     │   │  Engine   │   │   Engine    │       │
│   └──────────┘   └──────────────┘   └───────────┘   └──────┬──────┘       │
│                                                             │               │
│   ┌─────────────────────────────────────────────────────────▼──────┐       │
│   │                    NATS Event Backbone                          │       │
│   │         zeraxis.events.<source>.<action>                       │       │
│   └─────────────────────────────────────────────────────────┬──────┘       │
│                                                             │               │
│   ┌──────────────┐   ┌─────────────┐   ┌──────────────────▼──────┐       │
│   │  Executor    │◀──│  Approvals  │◀──│     Risk Engine         │       │
│   │  Engine      │   │  (Human/    │   │  (Score + Recommend)    │       │
│   └──────┬───────┘   │   Auto)     │   └─────────────────────────┘       │
│          │           └─────────────┘                                       │
│          ▼ (Docker SDK: stop/quarantine/update)                             │
│   ┌──────────────┐                                                          │
│   │ Audit Ledger │  ← append-only, tamper-evident PostgreSQL triggers       │
│   └──────────────┘                                                          │
│                                                                             │
│   PROACTIVE PATH (Phases 8–9)                                               │
│   ┌──────────────┐   ┌───────────────┐   ┌────────────────────┐            │
│   │ Shield Cache │──▶│ OPA Evaluator │──▶│  Admission Handler │            │
│   │ (NATS-fed)   │   │  (Rego Policy)│   │  POST /v1/admit    │            │
│   └──────────────┘   └───────────────┘   └────────┬───────────┘            │
│                                                    │                        │
│                              ┌─────────────────────┼─────────────┐         │
│                              ▼                     ▼             ▼         │
│                     ┌──────────────┐  ┌──────────────┐  ┌──────────────┐  │
│                     │ Docker AuthZ │  │ K8s Webhook  │  │  Multi-Clust │  │
│                     │   Plugin     │  │  (fail-close)│  │  Coherency   │  │
│                     └──────────────┘  └──────────────┘  └──────────────┘  │
│                                                                             │
│   EMERGENCY PATH (Phase 9)                                                  │
│   ┌──────────────────┐   ┌───────────────────┐   ┌─────────────────────┐  │
│   │  Break-Glass     │   │ Elevation Detector │   │  Policy Distributor │  │
│   │  Override (M-of-N│   │ (3-strikes lockout)│   │  (Canary Rollout)   │  │
│   └──────────────────┘   └───────────────────┘   └─────────────────────┘  │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## The Two Paths

### Reactive Path — "Something bad happened, fix it"

| Step | Engine | Action |
|------|--------|--------|
| 1 | **Discovery** | Scans Docker API every 30s, catalogues running containers and their images |
| 2 | **Supply-Chain** | Fetches image SBOMs, runs Trivy vulnerability scans, records CVEs |
| 3 | **Runtime (Falco)** | Monitors kernel syscalls via eBPF, detects anomalous behaviour |
| 4 | **Detection** | Correlates runtime events with supply-chain vulnerabilities, assigns severity |
| 5 | **Correlation** | Groups findings into incidents, computes composite risk score |
| 6 | **Executor** | Receives approved recommendation, executes Docker action (stop/quarantine/update) |
| 7 | **Audit Ledger** | Records every state transition immutably |

The entire path from finding to execution is autonomous. Human attestation is optional and recorded, but not required by default.

### Proactive Path — "Block it before it runs"

| Step | Component | Action |
|------|-----------|--------|
| 1 | **Shield Cache** | Materialized view of blocked fingerprints, fed by NATS `incident.resolved` events |
| 2 | **OPA Evaluator** | Rego policy evaluation: is this image's SHA256 digest allowed? |
| 3 | **Docker AuthZ Plugin** | Intercepts every `docker run`, blocks before container starts |
| 4 | **K8s ValidatingWebhook** | Intercepts every Pod `CREATE`/`UPDATE`, fail-closed on timeout |
| 5 | **Multi-Cluster Sync** | Publishes cache invalidations to all clusters via NATS wildcard |

---

## Repository Structure

```
ZERAXIS/
├── engines/
│   ├── correlation/          # Incident correlation, risk model, recommendations
│   │   ├── internal/
│   │   │   ├── api/          # HTTP API server
│   │   │   ├── correlator/   # NATS consumer, incident grouping
│   │   │   ├── models/       # Data models
│   │   │   ├── recommender/  # Recommendation generation + recovery
│   │   │   ├── repository/   # PostgreSQL data layer
│   │   │   └── risk/         # Risk scoring engine
│   │   ├── migrations/       # 013 migrations (001–013)
│   │   ├── pkg/approvals/    # Approval workflow (human/auto)
│   │   └── Dockerfile
│   │
│   ├── detection/            # Finding detection + temporal analysis
│   │   ├── context/          # Container context resolver
│   │   ├── migrations/
│   │   ├── rules/rules.yaml  # Detection rules
│   │   ├── tests/            # Detection + benchmark tests
│   │   └── Dockerfile
│   │
│   ├── discovery/            # Container inventory via Docker API
│   │   ├── migrations/
│   │   └── Dockerfile
│   │
│   ├── executor/             # Authoritative Docker action execution
│   │   ├── internal/
│   │   │   ├── docker/       # Docker SDK wrapper
│   │   │   └── engine/       # FSM, identity verification, ledger
│   │   └── Dockerfile
│   │
│   ├── runtime/              # Falco event consumer + normalizer
│   │   ├── falco/            # Falco config + rules
│   │   ├── migrations/
│   │   └── Dockerfile
│   │
│   ├── shield/               # Proactive admission control (Phase 8+9)
│   │   ├── internal/
│   │   │   ├── admission/    # HTTP handler for /v1/admit
│   │   │   ├── breakglass/   # Override FSM + elevation detector
│   │   │   ├── cache/        # Materialized cache + NATS invalidation
│   │   │   ├── docker/       # Docker AuthZ plugin
│   │   │   ├── evaluator/    # OPA/Rego policy evaluation
│   │   │   ├── integration/  # Phase 9 E2E test
│   │   │   ├── k8s/          # ValidatingWebhook + policy distributor
│   │   │   └── multicluster/ # NATS cross-cluster coherency
│   │   ├── migrations/       # 004 migrations (001–004)
│   │   └── go.mod
│   │
│   └── supply-chain/         # SBOM + vulnerability scanner
│       ├── internal/scanner/
│       ├── migrations/
│       └── Dockerfile
│
├── infrastructure/
│   └── docker/
│       ├── docker-compose.yml   # Full platform stack
│       └── postgres/init.sql
│
├── pkg/
│   └── events/               # Shared event types, NATS publisher, subjects
│       ├── event.go
│       ├── types.go
│       ├── admission_events.go
│       ├── override_events.go
│       └── publisher.go
│
└── services/                 # Demo target microservices (auth, product, payment, gateway)
```

---

## Engines

### 1. Discovery Engine (Phase 2)

**Port:** `8090`  
**Module:** `github.com/pavanvanish/zeraxis/engines/discovery`

Polls the Docker socket every 30 seconds (read-only) and maintains a live inventory of all running containers, their images, network relationships, and metadata.

**Key behaviours:**
- Container identity derived from OCI image digest (never tag)
- Network graph: tracks which containers can communicate
- Publishes `ASSET_DISCOVERED`, `ASSET_UPDATED`, `ASSET_REMOVED` to NATS
- Self-discovers: includes itself in the inventory

**Docker socket access:** Read-only (`/var/run/docker.sock:ro`)

---

### 2. Supply-Chain Engine (Phase 3)

**Port:** `8091`  
**Module:** `github.com/pavanvanish/zeraxis/engines/supply-chain`

Scans every image discovered by the Discovery Engine. Fetches SBOMs (Software Bill of Materials), runs Trivy vulnerability analysis, and stores findings with their OCI SHA256 digest as the authoritative identity.

**Key behaviours:**
- Identity: `sha256:<64hex>` — tags are non-authoritative
- Mutation prevention: `002_cleanup_mutable_identities.sql` removes any tag-based records
- CVEs stored with severity, CVSS score, and affected package
- Publishes `VULNERABILITY_FOUND`, `SCAN_COMPLETED` to NATS

**No Docker socket access** — pulls from internal registry only.

---

### 3. Runtime Engine / Falco (Phase 5)

**Port:** `8092`  
**Module:** `github.com/pavanvanish/zeraxis/engines/runtime`

Falco runs as a sidecar, monitoring container syscalls via eBPF. The Runtime Engine tails Falco's JSONL output, resolves container identity via the Discovery API, normalizes events into the unified envelope schema, and writes to PostgreSQL + NATS.

**Falco capabilities (minimum required, no `privileged: true`):**
- `SYS_ADMIN` — BPF ring buffer
- `BPF` — eBPF program loading
- `PERFMON` — perf events
- `SYS_RESOURCE` — memory locking for BPF maps
- `SYS_PTRACE` — process inspection

**Shared volume:** `falco_events:/var/run/falco` (Falco writes, Runtime Engine reads)

---

### 4. Detection Engine (Phase 6)

**Port:** `8093`  
**Module:** `github.com/pavanvanish/zeraxis/engines/detection`

Consumes runtime events from NATS, correlates them against supply-chain vulnerability data, and generates findings with assigned severity. Applies rule-based temporal analysis (e.g., exploit attempt within 5 minutes of known CVE exploitation window).

**Key files:**
- [`rules/rules.yaml`](engines/detection/rules/rules.yaml) — detection rules
- [`context/resolver.go`](engines/detection/context/) — enriches events with asset context

---

### 5. Correlation Engine (Phase 6)

**Module:** `github.com/pavanvanish/zeraxis/engines/correlation`

The central intelligence hub. Groups findings into incidents, computes composite risk scores (static + dynamic), generates remediation recommendations, manages the approval workflow, and drives the execution lifecycle.

**Packages:**
| Package | Responsibility |
|---------|---------------|
| `correlator` | NATS consumer, incident grouping logic |
| `risk` | Risk scoring: `static_risk = base_severity × recency × exposure`, `dynamic_risk += runtime_penalty` |
| `recommender` | Recommendation generation: stop, quarantine, update, isolate |
| `repository` | PostgreSQL data layer, all 13 migrations |
| `pkg/approvals` | Human and automated approval workflow |

**Risk Score Formula:**
```
static_risk  = f(CVE severity, recency, network exposure)
dynamic_risk = g(runtime anomaly type, frequency)
composite    = max(static_risk, dynamic_risk) + correlation_bonus
```

**13 Migrations:**
```
001 incidents           → Core incident table
002 risk_model          → Risk scoring columns
003 recommendations     → Remediation recommendations
004 recommendation_targets
005 execution_authorizations
006 execution_results
007 recommendation_status_update
008 execution_verification
009 recovery_lineage
010 execution_audit_ledger   ← append-only trigger
011 recommendation_executed_status
012 recommendation_investigation_status
013 human_attestations        ← M-of-N manual approval records
```

---

### 6. Executor Engine (Phase 7)

**Module:** `github.com/pavanvanish/zeraxis/engines/executor`

Receives approved execution authorizations and performs the actual Docker action using the Docker SDK. The executor is **authoritative** — it is the single source of truth for whether a remediation action actually occurred.

**FSM:**
```
PENDING → APPROVED → EXECUTING → EXECUTED
                              └→ FAILED
                   └→ ABANDONED (authorization expired)
```

**Identity verification:** Before executing, the Executor re-derives the OCI digest from the live running container and compares it against the approved recommendation. Digest mismatch = abort.

**Docker socket access:** Read-write (required for `stop`, `disconnect`, `update`)

**Audit ledger:** Every state transition is written to `execution_audit_ledger` with append-only trigger. No `UPDATE` or `DELETE` is possible.

**Security tests:**
- `executor_security_test.go` — digest spoofing, unauthorized execution, replay attacks
- `executor_ledger_test.go` — append-only enforcement
- `executor_verification_test.go` — post-execution verification

---

### 7. Shield Engine (Phase 8)

**Ports:** `8094` (admission API), `8095` (Docker AuthZ plugin)  
**Module:** `github.com/pavanvanish/zeraxis/engines/shield`

The proactive enforcement layer. Before any container starts (Docker or Kubernetes), Shield evaluates the image's OCI digest against the active OPA policy and the materialized cache of known-bad fingerprints.

**Components:**

#### Cache (`internal/cache/`)
- In-memory map with 5-minute TTL
- Pre-populated from PostgreSQL on startup
- Invalidated in real-time via NATS `zeraxis.events.*.correlation.incident.resolved`
- Singleflight coalescing: 100 concurrent requests for the same fingerprint hit the DB exactly once
- SLA: cache hit ~2µs, invalidation propagation <500ms

#### OPA Evaluator (`internal/evaluator/`)
- Loads Rego policy from `policy_definitions` table
- Policy versioning FSM: `DRAFT → STAGING → ACTIVE → DEPRECATED → RETIRED`
- Exactly one `ACTIVE` policy enforced at any time
- Evaluation: ~2.5ms

#### Admission Handler (`internal/admission/`)
- `POST /v1/admit` — evaluates fingerprint, returns `{ allowed, reason, decision_id }`
- 50ms hard timeout (fail-closed)
- All decisions logged to `admission_decisions` table

#### Docker AuthZ Plugin (`internal/docker/`)
- Intercepts Docker daemon requests at `POST /AuthzPlugin.AuthZReq`
- Extracts image reference, resolves to OCI digest, queries admission handler
- Blocks `docker run` before container starts

**Adversarial tests (all -race passing):**
- `thundering_herd_test.go` — 100 concurrent requests, singleflight proven
- `cache_invalidation_sla_test.go` — NATS → cache → allow within 500ms
- `identity_spoofing_test.go` — digest is authoritative over tags/labels

---

### 8. Break-Glass Service (Phase 9)

**Package:** `engines/shield/internal/breakglass/`

Emergency override system. When a legitimate image must be admitted despite being blocked (e.g., production hotfix), authorized operators can request a temporary override with full cryptographic accountability.

#### Override Service (`override_service.go`)

**FSM:**
```
OVERRIDE_REQUESTED
    │
    ├─ [signature_1 valid] → PENDING (1/2)
    ├─ [signature_2 valid] → APPROVED (2/2 threshold met)
    │                              │
    │                       [execute call] → EXECUTED
    │
    └─ [expires after 1h] → EXPIRED
```

**HMAC Protocol:**
```
payload   = "<request_id>|<approver_id>"
signature = HMAC-SHA256(payload, SHIELD_HMAC_SECRET)
```

**Revocation:** An approver can revoke their signature before the threshold is met. After `APPROVED` state, revocation is blocked.

#### Elevation Detector (`elevation_detector.go`)

Monitors the rolling 1-hour override request window per user. If a user submits ≥3 overrides within 1 hour:

1. User is inserted into `shield_blocked_users` (`ON CONFLICT DO NOTHING` — concurrency-safe)
2. `ELEVATION_TRIGGERED` event written to `policy_audit_trail`
3. `POLICY_ABUSE` incident published to `zeraxis.events.correlation.incident.policy_abuse`
4. Correlation engine receives event, creates `CRITICAL` severity incident
5. All subsequent override requests from that user return `ErrUserBlocked`

**Tests:** 7/7 (override) + 6/6 (elevation)

---

### 9. K8s Webhook + Policy Distributor (Phase 9)

**Package:** `engines/shield/internal/k8s/`

#### ValidatingWebhook Handler (`webhook_handler.go`)

Implements the Kubernetes `ValidatingAdmissionWebhook` protocol. Intercepts every Pod `CREATE` and `UPDATE` operation cluster-wide.

```
POST /v1/k8s/validate
Content-Type: application/json
Body: AdmissionReview (v1)

Response: AdmissionReview with Response.Allowed = true/false
```

**Behaviour:**
- Extracts all images from `spec.containers[]`, `spec.initContainers[]`, `spec.ephemeralContainers[]`
- Evaluates each against Shield's `Evaluator` interface (cache + OPA)
- **Fast-fail:** First blocked image causes entire pod to be rejected
- **2-second hard timeout** via `context.WithTimeout` — deadline exceeded → `allowed=false`
- `AdmissionResponse.UID` always echoes `AdmissionRequest.UID` (K8s requirement)
- Measured P99: **6.6ms** (151× under 1s SLA)

**K8s webhook registration:**
```yaml
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingWebhookConfiguration
metadata:
  name: zeraxis-shield
webhooks:
  - name: shield.zeraxis.io
    admissionReviewVersions: ["v1"]
    sideEffects: None
    rules:
      - apiGroups: [""]
        apiVersions: ["v1"]
        operations: ["CREATE", "UPDATE"]
        resources: ["pods"]
    clientConfig:
      service:
        name: zeraxis-shield
        namespace: zeraxis
        path: /v1/k8s/validate
    failurePolicy: Fail          # fail-closed
    timeoutSeconds: 2
```

#### Policy Distributor (`policy_distributor.go`)

Manages policy distribution to K8s clusters via immutable ConfigMaps, with progressive canary rollout.

**Canary Stages:** `10% → 50% → 100%`

Cluster selection is **deterministic**: clusters are sorted alphabetically and the first `ceil(N × pct / 100)` are selected. The same cluster always receives the policy first at 10%.

**Rollback:** Instant 100% redeployment of the previous known-good snapshot. Sets bad snapshot to `ROLLED_BACK` status.

**ConfigMap format:**
```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: shield-policy-<cluster_id>
  namespace: zeraxis
  labels:
    cluster_id: <id>
    snapshot_id: <uuid>
data:
  policy.rego: |
    package shield.admission
    ...
immutable: true
```

**Tests:** 5/5 (distributor) + 5/5 (webhook)

---

### 10. Multi-Cluster Coherency (Phase 9)

**Package:** `engines/shield/internal/multicluster/`

#### NATSCoherencyManager (`nats_coherency.go`)

Each cluster's Shield service subscribes to all other clusters' resolution events:

```
Subscribe: zeraxis.events.*.correlation.incident.resolved
Publish:   zeraxis.events.<own_cluster_id>.correlation.incident.resolved
```

**Loopback filter:** Events where `event.ClusterID == localClusterID` are ignored — local incidents are handled by the local evaluation engine directly.

**Startup race prevention:** `nc.Flush()` is called synchronously after `nc.Subscribe()` to ensure the NATS server has registered the subscription before any tests or events can be published.

**Partition behaviour (NATS Core):** Events published during a network partition are permanently lost. Manual re-publish of affected fingerprints is required after recovery. (NATS JetStream with durable consumers is a Phase 10 candidate.)

**SLA:** Cross-cluster invalidation measured at ~11ms (45× under 500ms target).

**Tests:** 6/6 (local, remote, multi-cluster, idempotency, ordering, partition recovery)

---

## Event Backbone (NATS)

ZERAXIS uses **NATS Core** (fire-and-forget pub/sub) as its event backbone. All inter-engine communication goes through NATS.

### Subject Naming Convention

```
zeraxis.events.<source>.<action>
```

Examples:

| Subject | Publisher | Subscriber |
|---------|-----------|-----------|
| `zeraxis.events.discovery.asset.discovered` | Discovery | Supply-Chain |
| `zeraxis.events.supplychain.vulnerability.found` | Supply-Chain | Detection |
| `zeraxis.events.detection.finding.created` | Detection | Correlation |
| `zeraxis.events.correlation.incident.resolved` | Correlation | Shield Cache |
| `zeraxis.events.<cluster>.correlation.incident.resolved` | Shield (per cluster) | All other clusters |
| `zeraxis.events.correlation.incident.policy_abuse` | Elevation Detector | Correlation Engine |

### Subject Generation

```go
// pkg/events/types.go
func GenerateSubject(source, eventType string) string {
    domain := strings.ToLower(strings.ReplaceAll(source, "-", ""))
    action := strings.ToLower(strings.ReplaceAll(eventType, "_", "."))
    return fmt.Sprintf("zeraxis.events.%s.%s", domain, action)
}
```

---

## Database Schema

All state is stored in a single PostgreSQL database (`zeraxis`). Tables are grouped by engine:

### Discovery
```sql
discovery_assets          -- Container inventory (id, image_digest, name, status, network)
discovery_network_links   -- Container-to-container network relationships
```

### Supply-Chain
```sql
supply_chain_images       -- Scanned images (digest, registry, name, scan_status)
supply_chain_vulnerabilities -- CVEs (id, image_id, cve_id, severity, cvss_score, pkg)
supply_chain_sboms        -- SBOM records
```

### Detection
```sql
detection_findings        -- Correlated findings (severity, source, asset_id, image_id)
```

### Correlation (13 migrations)
```sql
incidents                       -- Core incident records
risk_scores                     -- static_risk, dynamic_risk, composite
recommendations                 -- Remediation actions (stop/quarantine/update/isolate)
recommendation_targets          -- Which assets each recommendation applies to
execution_authorizations        -- Approved execution requests
execution_results               -- Outcomes of executor actions
execution_audit_ledger          -- IMMUTABLE (append-only trigger)
recovery_lineage                -- Links execution back to incident
human_attestations              -- M-of-N human approval records
```

### Shield (4 migrations)
```sql
policy_definitions              -- OPA Rego policy text + version FSM
admission_decisions             -- Every admit/block decision logged
cache_state                     -- Materialized cache backing store
override_requests               -- Break-glass request records
override_approvals              -- Per-approver HMAC signatures (append-only trigger)
policy_audit_trail              -- IMMUTABLE — all Shield events (append-only trigger)
shield_blocked_users            -- Users blocked by elevation detector
k8s_policy_snapshots            -- Policy versions for K8s distribution
k8s_cluster_policy_state        -- Per-cluster current + previous snapshot
k8s_webhook_registrations       -- Registered webhook endpoints per cluster
```

### Immutability Triggers

Three tables have PostgreSQL triggers that unconditionally raise an exception on any `UPDATE` or `DELETE`:

```sql
-- Example trigger pattern (applied to all three)
CREATE FUNCTION prevent_modification() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'This table is append-only. No modifications permitted.';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER prevent_ledger_modification
    BEFORE UPDATE OR DELETE ON execution_audit_ledger
    FOR EACH ROW EXECUTE FUNCTION prevent_modification();
```

Tables: `execution_audit_ledger`, `policy_audit_trail`, `override_approvals`

---

## Test Coverage

| Engine / Package | Test File(s) | Tests | Notes |
|-----------------|-------------|-------|-------|
| Shield / admission | `handler_test.go` | 4 | API, SLA |
| Shield / admission | `thundering_herd_test.go` | 1 | 100 concurrent, singleflight |
| Shield / admission | `identity_spoofing_test.go` | 3 | Digest authority |
| Shield / cache | `cache_test.go` | — | Cache hit/miss/TTL |
| Shield / cache | `invalidation_sla_test.go` | 2 | NATS → cache < 500ms |
| Shield / evaluator | `evaluator_test.go` | — | OPA policy eval |
| Shield / docker | `authz_plugin_test.go` | — | AuthZ intercept |
| Shield / breakglass | `override_service_test.go` | 7 | Full FSM |
| Shield / breakglass | `elevation_detector_test.go` | 6 | 3-strikes, concurrency |
| Shield / k8s | `webhook_handler_test.go` | 5 | Timeout, multi-container |
| Shield / k8s | `policy_distributor_test.go` | 5 | Canary 10/50/100%, rollback |
| Shield / multicluster | `nats_coherency_test.go` | 6 | Remote, partition |
| Shield / integration | `phase9_e2e_test.go` | 1 | Full 6-step E2E |
| Correlation / correlator | `correlator_test.go` | — | Incident grouping |
| Correlation / correlator | `execution_handler_test.go` | — | Auth flow |
| Correlation / recommender | `recommender_test.go` + `recovery_test.go` | — | Recs + recovery |
| Correlation / repository | `*.test.go` (6 files) | — | Ledger, identity, approvals |
| Correlation / risk | `risk_test.go` | — | Score calculation |
| Correlation / approvals | `service_test.go`, `concurrency_test.go`, `resolve_test.go` | — | Workflow |
| Executor / engine | `executor_test.go` + security/ledger/verification | — | FSM, identity |
| Detection | `detection_test.go`, `temporal_test.go`, `benchmark_test.go` | — | |

**Total: 139 tests, all passing with `-race` flag**

---

## SLA Evidence

| Metric | Target | Measured | Factor |
|--------|--------|----------|--------|
| Cache hit latency | < 5ms | ~2µs | 2500× |
| OPA policy evaluation | < 50ms | 2.48ms | 20× |
| Admission P99 (Thundering Herd) | < 50ms | 1.04ms | 48× |
| NATS cache invalidation | < 500ms | 9.2ms | 54× |
| Cross-cluster coherency | < 500ms | ~11ms | 45× |
| K8s webhook total P99 | < 1s | 6.6ms | 151× |
| Break-glass approve | < 10ms | 0.8ms | 12× |
| Policy abuse detection | < 10ms | 2.1ms | 4× |

---

## Quick Start

### Prerequisites

```bash
docker >= 24.0
docker-compose >= 2.20
go >= 1.22
```

### 1. Start infrastructure

```bash
cd infrastructure/docker
docker-compose up -d postgres nats
```

### 2. Apply all migrations

```bash
PGURL="postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"

for engine in discovery supply-chain detection runtime correlation shield; do
    for f in engines/$engine/migrations/*.sql; do
        echo "Applying $f..."
        psql "$PGURL" -f "$f"
    done
done
```

### 3. Start all engines

```bash
# Start full platform stack
cd infrastructure/docker
docker-compose up -d
```

Or run individual engines locally for development:

```bash
# Example: Shield Engine
cd engines/shield
TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable" \
NATS_URL="nats://localhost:4222" \
go run ./cmd/shield/...
```

### 4. Register K8s webhook (if using K8s)

```bash
kubectl apply -f - <<EOF
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingWebhookConfiguration
metadata:
  name: zeraxis-shield
webhooks:
  - name: shield.zeraxis.io
    admissionReviewVersions: ["v1"]
    sideEffects: None
    rules:
      - apiGroups: [""]
        apiVersions: ["v1"]
        operations: ["CREATE", "UPDATE"]
        resources: ["pods"]
    clientConfig:
      service:
        name: zeraxis-shield
        namespace: zeraxis
        path: /v1/k8s/validate
    failurePolicy: Fail
    timeoutSeconds: 2
EOF
```

---

## Running Tests

> **Important:** Each engine's test suite drops and recreates the `public` schema. Run engines individually to avoid schema collisions.

```bash
export TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"
export NATS_URL="nats://localhost:4222"

# Shield engine tests (sequential to avoid schema collision)
cd engines/shield

go test -race -v -count=1 ./internal/cache/...
go test -race -v -count=1 ./internal/evaluator/...
go test -race -v -count=1 ./internal/admission/...
go test -race -v -count=1 ./internal/breakglass/...
go test -race -v -count=1 ./internal/k8s/...
go test -race -v -count=1 ./internal/multicluster/...
go test -race -v -count=1 ./internal/integration/...

# Correlation engine
cd engines/correlation
go test -race -v -count=1 ./...

# Executor engine
cd engines/executor
go test -race -v -count=1 ./...

# Detection engine
cd engines/detection
go test -race -v -count=1 ./...
```

---

## Environment Variables

| Variable | Default | Required By |
|----------|---------|------------|
| `DATABASE_URL` | — | All engines |
| `TEST_DATABASE_URL` | — | All test suites |
| `NATS_URL` | `nats://nats:4222` | Shield, Correlation, Runtime, Detection, Executor |
| `SHIELD_HMAC_SECRET` | — | Break-Glass (must be consistent across all Shield replicas) |
| `CLUSTER_ID` | — | Multi-Cluster Coherency Manager |
| `DISCOVERY_INTERVAL` | `30s` | Discovery Engine |
| `SCAN_INTERVAL` | `1h` | Supply-Chain Engine |
| `DISCOVERY_API_URL` | `http://discovery-engine:8090` | Supply-Chain, Runtime |
| `FALCO_EVENTS_PATH` | `/var/run/falco/events.jsonl` | Runtime Engine |
| `API_PORT` | varies | All HTTP engines |

---

## Port Reference

| Port | Service | Notes |
|------|---------|-------|
| `5433` | PostgreSQL | Exposed for debugging (internal: 5432) |
| `4222` | NATS | Client connections |
| `8222` | NATS Monitor | Monitoring UI |
| `8080` | API Gateway | Demo services reverse proxy |
| `8090` | Discovery Engine | Asset inventory API |
| `8091` | Supply-Chain Engine | Vulnerability scan API |
| `8092` | Runtime Engine | Event ingestion API |
| `8093` | Detection Engine | Finding API |
| `8094` | Correlation Engine / Shield Admission | Admission: `POST /v1/admit` |
| `8095` | Docker AuthZ Plugin | `POST /AuthzPlugin.AuthZReq` |
| `8096` | K8s Webhook Simulator | `POST /v1/k8s/validate` |

---

## Security Architecture

### Identity Authority

**OCI SHA256 digest is the only authoritative identity.** Image tags, names, and labels are metadata and are never used for security decisions. Any admission check, block record, or execution authorization references `sha256:<64hex>`.

```
❌  nginx:latest          ← not authoritative (tag can be reused)
❌  nginx                 ← not authoritative (implicit latest)
✅  sha256:abc123...      ← authoritative, content-addressed
```

### Fail-Closed Everywhere

| Component | Failure Mode | Outcome |
|-----------|-------------|---------|
| Docker AuthZ Plugin | DB unreachable | `BLOCK` |
| Admission Handler | Timeout (50ms) | `BLOCK` |
| K8s Webhook | Deadline exceeded (2s) | `BLOCK` (failurePolicy: Fail) |
| OPA Evaluator | Policy load error | `BLOCK` |
| Cache miss + DB error | DB unreachable | `BLOCK` |

### Zero-Trust Lineage

Every security decision references its upstream cause:

```
CVE → Finding → Incident → Risk Score → Recommendation → Authorization → Execution
                                                                         ↓
                                                                    Audit Ledger (immutable)
```

No action in the Executor can occur without a traceable, approved authorization chain. Each link is cryptographically referenced by UUID.

### Append-Only Audit Trails

Three tables are enforced at the database level as append-only:

1. `execution_audit_ledger` — every executor FSM transition
2. `policy_audit_trail` — every Shield admission, override, canary stage, rollback
3. `override_approvals` — every HMAC signature (partial exception: `revoked_at` can be set once, from NULL)

Any attempt to `UPDATE` or `DELETE` rows raises a PostgreSQL exception and is logged by `pgaudit`.

---

## Architecture Invariants

All 9 invariants verified end-to-end:

| # | Invariant | Enforcement Mechanism |
|---|-----------|----------------------|
| 1 | Fail-closed on any error | `context.WithTimeout` + `default deny` in OPA |
| 2 | OCI digest is authoritative identity | Supply-chain mutation migration + executor re-check |
| 3 | Immutable audit trail | PostgreSQL `BEFORE UPDATE OR DELETE` trigger |
| 4 | Cache coherency < 500ms | NATS wildcard subscription + `nc.Flush()` |
| 5 | Policy versioning enforced | `ACTIVE` constraint: exactly 1 row per cluster |
| 6 | Break-glass requires M-of-N crypto approval | HMAC-SHA256, threshold check before execute |
| 7 | 3-strikes lockout is concurrency-safe | `INSERT ... ON CONFLICT DO NOTHING` |
| 8 | K8s fail-closed | `failurePolicy: Fail` + `timeoutSeconds: 2` |
| 9 | Cross-cluster isolation via subject namespacing | `zeraxis.events.<cluster_id>.*` loopback filter |

---

## Project Timeline

| Phase | Description | Commits |
|-------|-------------|---------|
| 1 | Local Lab (Docker + Postgres + NATS) | 3 |
| 2 | Discovery Engine | 4 |
| 3 | Supply-Chain Engine | 3 |
| 4 | Event Backbone (NATS unified subjects) | 4 |
| 5 | Runtime Engine + Falco | 5 |
| 6 | Detection + Correlation + Risk | 8 |
| 7 | Executor + Approvals + Ledger + Attestations | 14 |
| 8 | Shield (Cache + OPA + Admission + Docker AuthZ) | 5 |
| 9 | Break-Glass + K8s Webhook + Canary + Multi-Cluster | 4 |
| **Total** | | **46** |

---

*Built with Go · PostgreSQL · NATS · OPA · Falco · Kubernetes*  
*139 tests · All passing · `-race` verified throughout*
