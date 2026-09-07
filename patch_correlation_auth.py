import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

# Add X-Internal-Secret check
auth_check = """
	// Phase 7.7: Identity Trust Boundary Enforcement
	// Prevent spoofing by verifying the request originated from the trusted gateway.
	expectedSecret := os.Getenv("API_INTERNAL_SECRET")
	if expectedSecret != "" && r.Header.Get("X-Internal-Secret") != expectedSecret {
		http.Error(w, "Forbidden: Untrusted caller", http.StatusForbidden)
		return
	}

	approverID := r.Header.Get("X-Forwarded-User")
	if strings.TrimSpace(approverID) == "" {
		http.Error(w, "Unauthorized: missing identity", http.StatusUnauthorized)
		return
	}
"""

# Replace the old approverID check
old_check_start = content.find("// Phase 7.7: Identity Trust Boundary")
old_check_end = content.find("switch action {")
content = content[:old_check_start] + auth_check + "\n\t" + content[old_check_end:]

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)

