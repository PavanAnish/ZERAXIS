# PHASE 7.5 ARCHITECTURE PROPOSAL — EXECUTION AUDITABILITY & LIFECYCLE INTEGRITY

## 1. Complete Execution State Machine
The execution lifecycle spans `execution_authorizations` and `execution_results`. Based on inspection of the actual existing schema and Phase 7.2 implementation, the correct strict state machine is as follows:

**Legal Transitions:**
1. `(NULL) → APPROVED` (Triggered by human approval via Correlation API)
2. `APPROVED → REVOKED` (Human revokes prior to execution, via Correlation API)
3. `APPROVED → EXECUTING` (Database Lock acquired by Executor in `Tx1`)
4. `EXECUTING → EXECUTED` (Mutation & Verification succeeded, written in `Tx2`)
5. `EXECUTING → FAILED` (Mutation or Verification failed, written in `Tx2`)
6. `APPROVED → FAILED` (Executor rejects stale context in `Tx1` before lock — e.g. Incident is RESOLVED)

**Illegal Transitions (Enforced by Database Constraints & Logic):**
- `EXECUTING → APPROVED` (No rollback, no retry)
- `EXECUTED → *` (Terminal states are immutable)
- `FAILED → *` (Terminal states are immutable)
- `REVOKED → *` (Terminal states are immutable)
- `APPROVED → EXECUTED/FAILED` (Must explicitly lock via `EXECUTING` first, except when intentionally rejected as stale in Tx1)

## 2. Immutable Execution History Requirements
The database is the solitary source of truth. NATS events are best-effort notifications. To provide cryptographic-ready auditability, an explicit, append-only ledger will be introduced.

**Ledger Schema (`execution_state_transitions`):**
*   `transition_id` (UUID, PK)
*   `execution_id` (UUID, FK to execution_authorizations)
*   `from_status` (TEXT, NULL for initial)
*   `to_status` (TEXT)
*   `actor_type` (TEXT - e.g., 'human', 'system')
*   `actor_id` (TEXT)
*   `timestamp` (TIMESTAMPTZ)
*   `reason` (TEXT)
*   `correlation_id` (TEXT)
*   `trace_id` (TEXT)

**Strict Repository Constraints:**
*   Explicitly prohibit `UPDATE` and `DELETE` operations on `execution_state_transitions`.
*   **Invariant:** No ledger transition may exist unless the corresponding authoritative state transition committed successfully. 
*   **Atomicity:** Every state transition and its corresponding ledger record MUST be committed atomically in the same PostgreSQL transaction.

## 3. Lineage (Approval → Execution → Recovery)
The database enforces strict backward traceability through foreign keys:
`Incident` ← `Incident Recommendation` ← `Execution Authorization` ← `Execution Result` ← `Recovery Recommendation`

Existing Phase 7.1–7.4 lineage invariants remain wholly unchanged.

## 4. Required Audit Events and Authoritative Sources
*   `EXECUTION_AUTHORIZED` (Correlation Engine, published after `APPROVED` Tx commits)
*   `EXECUTION_CLAIMED` **[NEW]** (Executor Engine, published *only* after `EXECUTING` Tx1 commits)
*   `EXECUTION_SUCCESS` / `EXECUTION_FAILED` (Executor Engine, published *only* after `EXECUTED`/`FAILED` Tx2 commits)
*   `EXECUTION_VERIFIED` / `EXECUTION_VERIFICATION_FAILED` (Executor Engine, accompanying Tx2)

## 5. Idempotency & NATS Semantics
*   Preserve the existing PostgreSQL-first / NATS-non-atomic architecture. We do NOT claim or implement exactly-once NATS delivery.
*   The Database Tx1 Lock acts as the idempotency boundary. The Executor's claim query must strictly specify `WHERE status = 'APPROVED'`. Concurrent duplicates will affect 0 rows, gracefully aborting and safely absorbing NATS redeliveries.

## 6. Crash Windows & Integrity Invariants
Distributed two-phase commit across systems is rejected. Crash scenarios strictly fail-closed:
*   **Crash Post-Claim, Pre-Mutation:** Auth stuck in `EXECUTING`. Target unmutated.
*   **Crash Post-Mutation, Pre-Tx2:** Auth stuck in `EXECUTING`. Target mutated.
*   **Crash Post-Tx2, Pre-NATS Publish:** DB records terminal state. NATS event lost. DB remains authoritative.

**Strict Invariant:** If Docker mutation succeeds but the process crashes before the result commit (`Tx2`), the execution remains `EXECUTING`. No automatic retry, rollback, or recovery may be introduced.

## 7. Handling Stale Approvals, Targets, and Incidents
*   **Stale Incident (Resolved):** Executor `Tx1` must join against the `incidents` table and assert `status = 'OPEN'`. If closed, `Tx1` directly records a `FAILED` result + ledger entry (`reason = 'DENY: Incident closed'`) without proceeding to Docker mutation.
*   **Stale Target (Missing/Changed):** Handled by existing Phase 7.3 `ContainerInspect` digest verification. Mismatches abort mutation and correctly log `TARGET_IDENTITY_MISMATCH` or `TARGET_MISSING`.

---

# PHASE 7.5 ARCHITECTURE GATE

**STATUS: APPROVED**

### Required Changes:
1. Implement Migration 010 (`execution_state_transitions`) matching the exact required schema.
2. Update Correlation API to atomically write `(NULL) -> APPROVED` and `APPROVED -> REVOKED` to the ledger within existing DB transactions.
3. Update Executor `Tx1` to atomically check `incidents.status = 'OPEN'`, enforce `WHERE status = 'APPROVED'`, set `status = 'EXECUTING'`, and write the ledger entry.
4. Update Executor `Tx2` to atomically record terminal state (`EXECUTED`/`FAILED`) and the ledger entry.
5. Publish `EXECUTION_CLAIMED` explicitly *only after* `Tx1` commits.

### Explicit Acceptance Criteria / Required Tests:
1. Valid state transitions create exactly one ledger row.
2. Invalid transitions create no ledger row and abort the operation.
3. Concurrent claims produce exactly one successful transition (preventing duplicate `EXECUTING` states).
4. A resolved incident definitively cannot transition an authorization to `EXECUTING`.
5. A simulated crash immediately after Docker mutation leaves NO fabricated completion ledger entry (auth remains permanently `EXECUTING`).
6. Ledger rows cannot be `UPDATE`d or `DELETE`d through application repositories.
7. Existing Phase 7.1–7.4 security invariants remain fully unchanged and verifiable.
