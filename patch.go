package main

import (
	"os"
	"strings"
)

func main() {
	path := "/Users/pavanvanish/.gemini/antigravity/brain/65bebf54-207d-4851-a217-bd8f2ccfcd2c/phase5_stage2b_architecture_report.md"
	content, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	text := string(content)

	parts := strings.Split(text, "==================================================\nFINAL DECISION")
	if len(parts) != 2 {
		panic("Delimiter not found")
	}

	insertion := `
## 34. OUT-OF-ORDER EVENT SEMANTICS

**Algorithm:**
The engine uses a Watermark-based Late Event handling algorithm buffered per ` + "`" + `container_id` + "`" + `.

**Definitions:**
- **Watermark (W)**: The highest embedded timestamp seen for a specific ` + "`" + `container_id` + "`" + `, minus an ` + "`" + `allowed_lateness` + "`" + ` tolerance (e.g., 2 seconds).
- **Future Event**: Timestamp > Current System Time + ` + "`" + `max_clock_skew` + "`" + ` (e.g., 5 seconds). Discarded immediately.
- **Late Event**: Timestamp < Current Watermark. Discarded immediately.

**Pseudocode:**
` + "```" + `text
function receive(event):
    // 1. Clock skew validation
    if event.timestamp > system.time + 5s:
        drop("future_event")
        return

    // 2. Watermark check
    container_state = get_state(event.container_id)
    if event.timestamp < container_state.watermark:
        drop("late_event")
        return

    // 3. Update watermark
    if event.timestamp > container_state.highest_timestamp:
        container_state.highest_timestamp = event.timestamp
    container_state.watermark = container_state.highest_timestamp - 2s

    // 4. Buffer and sort
    container_state.buffer.add(event)
    container_state.buffer.sort_by(timestamp)

    // 5. Ordered Evaluation (only evaluate events strictly behind the watermark)
    while container_state.buffer[0].timestamp <= container_state.watermark:
        ready_event = container_state.buffer.pop(0)
        evaluate_state_machine(ready_event, container_state)

function evaluate_state_machine(event, state):
    // Find all active sequences this event matches
    for seq in state.active_sequences:
        if rule.matches(seq.current_step, event):
            seq.add(event)
            seq.current_step++
            
            if seq.is_complete():
                generate_finding(seq)
                state.active_sequences.remove(seq)

    // Check if event starts a NEW sequence
    for rule in temporal_rules:
        if rule.matches(rule.step[0], event):
            new_seq = start_sequence(rule, event)
            state.active_sequences.add(new_seq)

    // 6. Eviction of expired states
    for seq in state.active_sequences:
        if event.timestamp - seq.start_event.timestamp > rule.time_window:
            state.active_sequences.remove(seq)
` + "```" + `
*Note*: Once a sequence is completed and a finding generated, it is immutable. A late event cannot retroactively modify an already-completed sequence.

## 35. TEMPORAL RULE SCHEMA

The YAML schema remains declarative. CEL variables implicitly expose previously matched events in the sequence to allow cross-step assertions (e.g., ensuring the binary downloaded in Step 1 is the exact same binary executed in Step 2).

**Features:**
- Cross-step references via the ` + "`" + `sequence` + "`" + ` array (e.g., ` + "`" + `sequence[0].metadata.path` + "`" + `).
- Implicit AND condition between steps.
- No arbitrary loops or branching; linear deterministic sequences only.

**Example 1: Download & Execute**
` + "```" + `yaml
rules:
  - rule_id: download_execute
    rule_version: 1
    name: Download and Execute
    severity: HIGH
    confidence: HIGH
    enabled: true
    time_window: 10s
    correlation:
      fields:
        - asset_id
        - container_id

    sequence:
      - name: network
        event_type: NETWORK_CONNECTION
        condition: 'event.metadata.direction == "egress" && !event.metadata.destination_ip.startsWith("10.")'

      - name: download
        event_type: FILE_ACTIVITY
        condition: 'event.metadata.operation == "WRITE" && event.metadata.path.startsWith("/tmp/")'

      - name: execute
        event_type: PROCESS_EXECUTION
        # Cross-step reference: Executable must match the exact file written in the previous step
        condition: 'event.metadata.executable == sequence[1].metadata.path'
` + "```" + `

**Example 2: Shell Spawns External Connection**
` + "```" + `yaml
rules:
  - rule_id: shell_external_net
    rule_version: 1
    name: Shell External Network Connection
    severity: CRITICAL
    confidence: HIGH
    enabled: true
    time_window: 5s
    correlation:
      fields:
        - asset_id

    sequence:
      - name: shell
        event_type: PROCESS_EXECUTION
        condition: 'event.metadata.process in ["sh", "bash", "ash"]'

      - name: network
        event_type: NETWORK_CONNECTION
        # Ensure the network connection originated from the shell process
        condition: 'event.metadata.process == sequence[0].metadata.process && event.metadata.direction == "egress"'
` + "```" + `

## 36. MEMORY SAFETY BENCHMARK

To replace theoretical estimates with concrete measurements, a dedicated Go benchmark suite (` + "`" + `BenchmarkTemporalEngine_MemorySafety` + "`" + `) will be written before merging Stage 2B.

**Benchmark Design:**
- **Load Generation**: Synthetic injection of ` + "`" + `PROCESS_EXECUTION` + "`" + `, ` + "`" + `FILE_ACTIVITY` + "`" + `, and ` + "`" + `NETWORK_CONNECTION` + "`" + ` events directly into the Go engine (bypassing NATS/Postgres to isolate engine memory).
- **Scale Vectors**: 100, 500, and 1,000 distinct ` + "`" + `container_id` + "`" + ` streams concurrently.
- **Noise Vectors**: 90% background noise (events that match Step 1 but never complete Step 2) to force sequence tracking and eventual eviction.

**Hard Global Memory Safety Mechanism:**
Because Go does not natively support strict byte-limit enforcement on heap allocations (without aggressive manual ` + "`" + `runtime.GC()` + "`" + ` or ` + "`" + `SetMemoryLimit` + "`" + ` which impacts latency), the engine will implement a **Conservative State-Count Limit**:
- ` + "`" + `MAX_ACTIVE_CONTAINERS = 5000` + "`" + `
- ` + "`" + `MAX_SEQUENCES_PER_CONTAINER = 100` + "`" + `
*(Max active partial sequences globally = 500,000)*.

At roughly 500 bytes per partial sequence state (pointers + small structs), this guarantees the correlation heap cannot exceed ~250MB regardless of event burst size.
If a container exceeds ` + "`" + `100` + "`" + ` active partial sequences, new sequences for that container are dropped, and a ` + "`" + `correlation_dropped_dos` + "`" + ` metric is incremented.

**Metrics Measured During Benchmark:**
- ` + "`" + `runtime.ReadMemStats(&m)` + "`" + ` (HeapAlloc, HeapInuse)
- CPU ns/op
- Eviction triggers per second.

==================================================
FINAL DECISION`

	newContent := parts[0] + insertion + parts[1]
	err = os.WriteFile(path, []byte(newContent), 0644)
	if err != nil {
		panic(err)
	}
}
