import re

with open("engines/executor/internal/engine/executor.go", "r") as f:
    content = f.read()

# Replace the previous bad QUARANTINE_ASSET verify
old_verify = """	case "QUARANTINE_ASSET":
		// Phase 7.8 Technical Debt Fix: perform actual read-only network-state verification
		inspect, err := e.docker.InspectContainer(ctx, targetContainerID)
		if err != nil {
			return verificationResult{
				status: "FAILED",
				reason: fmt.Sprintf("container inspect failed: %v", err),
			}
		}
		if len(inspect.NetworkIDs) > 0 {
			return verificationResult{
				status: "FAILED",
				reason: "container is still connected to one or more networks",
			}
		}
	}"""

new_verify = """	case "QUARANTINE_ASSET":
		// Phase 7.8 Technical Debt Fix: perform actual read-only network-state verification
		inspect, err := e.docker.InspectContainer(ctx, targetContainerID)
		if err != nil {
			return verificationResult{
				status: "FAILED",
				reason: fmt.Sprintf("container inspect failed: %v", err),
			}
		}
		authNet := os.Getenv("AUTHORIZED_QUARANTINE_NETWORK")
		for _, net := range inspect.NetworkIDs {
			if net == authNet {
				return verificationResult{
					status: "FAILED",
					reason: fmt.Sprintf("container is still connected to authorized quarantine network %q", authNet),
				}
			}
		}
	}"""

content = content.replace(old_verify, new_verify)

with open("engines/executor/internal/engine/executor.go", "w") as f:
    f.write(content)
