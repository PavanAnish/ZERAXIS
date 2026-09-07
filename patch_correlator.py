import re

with open("engines/correlation/internal/correlator/correlator.go", "r") as f:
    content = f.read()

# Update handleFinding:
old_code1 = """	if inc != nil {
		// Found in DB — check if still within correlation window
		if now.Sub(inc.LastSeen) <= correlationWindow {
			return c.addFindingToExisting(ctx, ref, inc, now)
		}"""

new_code1 = """	if inc != nil {
		// Phase 7.8 Technical Debt Fix: Never absorb into a RESOLVED incident
		if inc.Status == "RESOLVED" || inc.Status == "CLOSED" {
			// Do NOT mutate fingerprint. A new incident will be created with the exact same fingerprint.
			return c.createNewIncident(ctx, ref, fp, now)
		}

		// Found in DB — check if still within correlation window
		if now.Sub(inc.LastSeen) <= correlationWindow {
			return c.addFindingToExisting(ctx, ref, inc, now)
		}"""

content = content.replace(old_code1, new_code1)

# Update correlateViaDatabaseOnly:
old_code2 = """	if inc != nil && now.Sub(inc.LastSeen) <= correlationWindow {
		return c.addFindingToExisting(ctx, ref, inc, now)
	}
	fp = computeFingerprintWithBucket(ref.AssetID, ref.ImageDigest, ref.ContainerID, now)
	return c.createNewIncident(ctx, ref, fp, now)"""

new_code2 = """	if inc != nil && (inc.Status == "RESOLVED" || inc.Status == "CLOSED") {
		return c.createNewIncident(ctx, ref, fp, now)
	}
	if inc != nil && now.Sub(inc.LastSeen) <= correlationWindow {
		return c.addFindingToExisting(ctx, ref, inc, now)
	}
	fp = computeFingerprintWithBucket(ref.AssetID, ref.ImageDigest, ref.ContainerID, now)
	return c.createNewIncident(ctx, ref, fp, now)"""

content = content.replace(old_code2, new_code2)

with open("engines/correlation/internal/correlator/correlator.go", "w") as f:
    f.write(content)
