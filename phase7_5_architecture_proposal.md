# PHASE 7.5 ARCHITECTURE PROPOSAL — EXECUTION AUDITABILITY & LIFECYCLE INTEGRITY

## 1. Complete Execution State Machine
The execution lifecycle spans `execution_authorizations` and `execution_results`.

**Legal Transitions:**
1. `(NULL) → PENDING` (Triggered by Human Approval via API)
2. `PENDING → EXECUTING` (Database Lock acquired by Executor in Tx1)
3. `EXECUTING → EXECUTED` (Mutation & Verification succeeded, written in Tx2)
4. `EXECUTING → FAILED` (Mutation or Verification failed, written in Tx2)
5. `PENDING → FAILED` (Executor rejects stale context in Tx1 before lock)

**Illegal Transitions (Enforced by Database Constraints & Logic):**
- `EXECUTING → PENDING` (No rollback, no retry)
- `EXECUTED → *` (Terminal states are immutable)
- `FAILED → *` (Terminal states are immutable)
- `PENDING → EXECUTED` (Must explicitly lock via `EXECUTING` first)

## 2. Immutable Execution History Requirements
The system currently tracks state destructively via `UPDATE execution_authorizations SET status = ...`. To provide true cryptographic-ready auditability, the transition history must be append-only.

**Proposed Rule:** 
The database is the solitary source of truth. NATS events are best-effort notifications. We will introduce an append-only `execution_state_transitions` table to immutably record exactly *when* an execution changed states, making the lifecycle reconstructable independent of NATS.

## 3. Lineage (Approval → Recovery)
The database enforces strict backward traceability:
`Incident` ← `Incident Recommendation` ← `Execution Authorization (Approver ID)` ← `Execution Result (Mutation/Verification)` ← `Recovery Recommendation (recovery_for_execution_id)`

No new lineage columns are required; the Phase 7.4 schema completes this graph.

## 4. Required Audit Events and Authoritative Sources
* `EXECUTION_AUTHORIZED` (Source: Correlation Engine, upon `PENDING` insert)
* `EXECUTION_CLAIMED` **[NEW]** (Source: Executor Engine, upon `EXECUTING` lock)
* `EXECUTION_SUCCESS` / `EXECUTION_FAILED` (Source: Executor Engine, upon Tx2 commit)
* `EXECUTION_VERIFIED` / `EXECUTION_VERIFICATION_FAILED` (Source: Executor Engine, accompanying Tx2)
* `RECOVERY_RECOMMENDATION_CREATED` (Source: Correlation Engine, upon deduplicated insert)

## 5. Idempotency & Duplicate-Message Behavior
NATS at-least-once delivery means multiple Executors might receive the same `EXECUTION_AUTHORIZED` event.
**Idempotency Boundary:** The Database Tx1 Lock.
The Executor's claim query must be strictly conditional:
`UPDATE execution_authorizations SET status = 'EXECUTING' WHERE execution_id = $1 AND status = 'PENDING'`
Concurrent duplicates will affect 0 rows and gracefully abort, treating duplicate delivery as a success.

## 6. Crash Windows (DB Commit vs Docker Mutation vs NATS)
As established in Phase 7.3, distributed two-phase commit is rejected.
*   **Crash Post-Claim, Pre-Mutation:** Auth permanently stuck in `EXECUTING`. Target unmutated.
*   **Crash Post-Mutation, Pre-Tx2:** Auth permanently stuck in `EXECUTING`. Target mutated.
*   **Crash Post-Tx2, Pre-NATS Publish:** DB records terminal state. NATS event lost. System remains perfectly consistent (DB authoritative).

**Invariant:** Orphaned `EXECUTING` states require human intervention. The system will **NEVER** autonomously retry them.

## 7. Handling Stale Approvals, Targets, and Incidents
An authorization may sit `PENDING` if Executors are offline. When they awaken:
1.  **Stale Incident (Resolved):** Executor Tx1 must join against the `incidents` table and assert `status = 'OPEN'`. If closed, Tx1 bypasses `EXECUTING` and directly writes a `FAILED` result with `error_log = 'DENY: Incident closed'`.
2.  **Stale Target (Missing/Changed):** Handled by Phase 7.3 pre-mutation verification (`ContainerInspect`). If the digest mismatches or the container is gone, mutation aborts, generating `TARGET_IDENTITY_MISMATCH` or `TARGET_MISSING`.

## 8. Required Schema Changes
**Migration 010: Execution Audit Ledger**
```sql
CREATE TABLE IF NOT EXISTS execution_state_transitions (
    transition_id UUID PRIMARY KEY,
    execution_id UUID NOT NULL REFERENCES execution_authorizations(execution_id) ON DELETE CASCADE,
    from_status TEXT, -- NULL for initial
    to_status TEXT NOT NULL,
    actor TEXT NOT NULL, -- 'system' or approver_id
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## 9. Required Tests
1.  **Concurrency Race Test:** 10 goroutines attempt to claim the same `PENDING` execution. Assert exactly 1 transitions to `EXECUTING` and 9 abort harmlessly.
2.  **Stale Incident Test:** Create an execution, set incident to `RESOLVED`, trigger Executor. Assert execution goes straight to `FAILED` (Incident Closed) without Docker interaction.
3.  **Crash Window Injection Test:** Mock a panic immediately following `ContainerStop()`. Assert the DB remains firmly in `EXECUTING` with no `execution_results` row and no retry attempt.

## 10. Security Invariants (Do Not Violate)
*   **No Autonomous Remediation / Retry:** A failed or orphaned execution must never automatically restart.
*   **Single Actor Mutation:** Only the Executor possesses Docker socket credentials. Correlation Engine only issues DB intents.
*   **Fail-Closed State Machine:** Any unrecognized state or missing prerequisite immediately halts the sequence.
*   **No Outbox Pattern:** We accept NATS message loss; the PostgreSQL database remains the solitary, authoritative ledger.

---

# PHASE 7.5 ARCHITECTURE GATE

**STATUS: PROPOSED**

### Required Changes (If Approved):
1. Implement Migration 010 (`execution_state_transitions`).
2. Update Correlation API to write `(NULL) -> PENDING` to the ledger.
3. Update Executor Tx1 to evaluate `incident.status = 'OPEN'` and enforce `WHERE status = 'PENDING'`.
4. Update Executor Tx1 and Tx2 to write to `execution_state_transitions`.
5. Implement the exact requested test matrix.

### Acceptance Criteria:
- No weakening of Phase 7.1-7.4 logic.
- Concurrent claim requests reliably deduplicate at the DB level.
- Stale authorizations for resolved incidents are safely rejected.
- Audit ledger accurately reconstructs the exact time of every transition.
