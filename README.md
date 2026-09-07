# ZERAXIS Autonomous Cyber Defense Platform

A local security platform that continuously discovers infrastructure, evaluates risk, monitors behavior, and performs policy-controlled automated responses.

## Architecture Evolution (Phases 1 to 7)

### Phase 1: Local Infrastructure Laboratory
Sets up the target infrastructure that the security platform will monitor and protect. Includes a microservices demo application with Gateway, Auth, Product, and Payment services alongside a PostgreSQL shared database and local OCI registry.

### Phase 2: Asset Discovery Engine
The Discovery Engine observes infrastructure via the Docker API (mounted read-only). It continuously monitors container lifecycles, parses network topologies, generates discovery events, and persists an authoritative infrastructure inventory to PostgreSQL. 

### Phase 3: Supply Chain Engine
Scans container images for vulnerabilities by integrating with Syft and Trivy. Generates SBOMs and maps vulnerabilities to specific OCI `image_digest`s. Makes automated policy decisions based on severity thresholds and exposes an internal API for resolving canonical security context.

### Phase 4: Unified Event Backbone
Introduces the central NATS messaging bus and standardized Event Envelopes. All telemetry, findings, and incidents are distributed asynchronously across engines through deterministic NATS subjects while adhering to strict at-least-once delivery boundaries backed by PostgreSQL.

### Phase 5: Runtime Detection Engine
Implements runtime monitoring using Falco's modern eBPF driver to capture raw kernel syscalls (process execution, network connections, file writes). 
- **Runtime Engine:** Normalizes Falco JSONL events, resolves canonical container identities via Discovery, and maps immutable OCI digests via Supply Chain.
- **Detection Engine:** Employs CEL (Common Expression Language) for dynamic stateless rule evaluation and maintains a robust temporal state machine to correlate multi-stage container lifecycles safely isolated by container boundaries.

### Phase 6: Analytical & Correlation Engine
Transforms raw findings into actionable security incidents.
- **Incident Correlation (6.2):** Deterministically aggregates identical findings into discrete, deduplicated incidents within a sliding window.
- **Risk Engine (6.3):** Implements dynamic and static risk scoring that strictly decays linearly over 24 hours. Tracks evidence-bound attack chains without assuming unverified impact.
- **Recommendation Engine (6.4):** Evaluates risk and confidence matrices to generate non-executable, idempotently upserted actionable recommendations (e.g., `QUARANTINE_ASSET`) for analysts via a read-only REST API.

### Phase 7: Closed-Loop Execution & Self-Healing
Transitions the platform from a read-only analytical tool to an active cyber defense system through strict zero-trust execution boundaries, deterministic verifications, and safe human-in-the-loop oversight.
- **Human Authorization Gateway (7.1):** Introduces a zero-trust proxy architecture and state machine (`PROPOSED` → `APPROVED` / `DISMISSED`) to control when automated responses are permitted.
- **Execution Engine (7.2 & 7.3):** The exclusive system authority capable of mutating infrastructure (e.g., `STOP_CONTAINER`, `QUARANTINE_ASSET`). Executions execute asynchronously and enforce **read-only verifiable integrity** (post-mutation inspections) to mathematically prove the security postcondition before yielding `VERIFIED`.
- **Audit Ledger & Crash Recovery (7.5):** Implements an append-only, immutable PostgreSQL ledger (`execution_state_transitions`) protected by DB-level triggers to guarantee a tamper-proof chain of custody for all system and human actor transitions.
- **Closed-Loop Resolution (7.6):** The Correlation engine autonomously closes the loop by consuming execution results over NATS, validating the cryptographic target binding, and transitioning incidents to `RESOLVED` when their responses are formally `VERIFIED`.
- **Human Quarantine Resolution & Boundary Hardening (7.7 & 7.8):** Safely handles deadlocked executions (e.g., crashes). Introduces the `ABANDONED` state, and exposes secure manual remediation paths (`MANUALLY_REMEDIATED` and `SAFE_TO_RETRY`). Ensures strict identity provenance (`X-Internal-Secret`) and isolates abandoned executions from poisoning new retry lifecycles.

## Running Locally

Prerequisites: Docker, Docker Compose, and Go 1.23+

```bash
# Start all services (Lab + ZERAXIS Engines)
cd infrastructure/docker
docker compose up -d

# Check status
docker compose ps

# Test Phase 1 health
make test-health

# Test Phase 2 discovery 
make test-discovery

# Test Phase 5 runtime behavior
make test-runtime

# Stop everything
make down
```
