with open("README.md", "r") as f:
    content = f.read()

# Replace the note about Phase 7
old_note = "*Note: The platform is structurally prepared for Phase 7 (Self-Healing / Execution). The current Phase 6 boundary is strictly read-only and analytical.*"

new_phase7 = """### Phase 7: Closed-Loop Execution & Self-Healing
Transitions the platform from a read-only analytical tool to an active cyber defense system through strict zero-trust execution boundaries, deterministic verifications, and safe human-in-the-loop oversight.
- **Human Authorization Gateway (7.1):** Introduces a zero-trust proxy architecture and state machine (`PROPOSED` → `APPROVED` / `DISMISSED`) to control when automated responses are permitted.
- **Execution Engine (7.2 & 7.3):** The exclusive system authority capable of mutating infrastructure (e.g., `STOP_CONTAINER`, `QUARANTINE_ASSET`). Executions execute asynchronously and enforce **read-only verifiable integrity** (post-mutation inspections) to mathematically prove the security postcondition before yielding `VERIFIED`.
- **Audit Ledger & Crash Recovery (7.5):** Implements an append-only, immutable PostgreSQL ledger (`execution_state_transitions`) protected by DB-level triggers to guarantee a tamper-proof chain of custody for all system and human actor transitions.
- **Closed-Loop Resolution (7.6):** The Correlation engine autonomously closes the loop by consuming execution results over NATS, validating the cryptographic target binding, and transitioning incidents to `RESOLVED` when their responses are formally `VERIFIED`.
- **Human Quarantine Resolution & Boundary Hardening (7.7 & 7.8):** Safely handles deadlocked executions (e.g., crashes). Introduces the `ABANDONED` state, and exposes secure manual remediation paths (`MANUALLY_REMEDIATED` and `SAFE_TO_RETRY`). Ensures strict identity provenance (`X-Internal-Secret`) and isolates abandoned executions from poisoning new retry lifecycles."""

content = content.replace(old_note, new_phase7)

with open("README.md", "w") as f:
    f.write(content)
