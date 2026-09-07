import re

with open("engines/executor/internal/engine/executor.go", "r") as f:
    content = f.read()

old_verify = """	case "QUARANTINE_ASSET":
		// Phase 7.8 Technical Debt Fix: perform actual read-only network-state verification
		inspect, err := e.docker.ContainerInspect(ctx, targetContainerID)
		if err != nil {
			return verificationResult{
				status: "FAILED",
				reason: fmt.Sprintf("container inspect failed: %v", err),
			}
		}
		// If Networks is empty or nil, it is quarantined
		if inspect.NetworkSettings != nil && len(inspect.NetworkSettings.Networks) > 0 {
			return verificationResult{
				status: "FAILED",
				reason: "container is still connected to one or more networks",
			}
		}
	}

	return verificationResult{status: "VERIFIED"}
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
		if len(inspect.NetworkIDs) > 0 {
			return verificationResult{
				status: "FAILED",
				reason: "container is still connected to one or more networks",
			}
		}
	}

	return verificationResult{status: "VERIFIED"}
}"""

content = content.replace(old_verify, new_verify)

with open("engines/executor/internal/engine/executor.go", "w") as f:
    f.write(content)
