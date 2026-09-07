import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

old_handler = """func (s *Server) handleResolveInvestigation(w http.ResponseWriter, r *http.Request) {
	// 1. Trust boundary: Enforce X-Internal-Secret (Zero Trust Proxy Architecture)
	if err := s.requireInternalSecret(r); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}

	operatorID := r.Header.Get("X-Forwarded-User")
	if operatorID == "" {
		http.Error(w, "Missing X-Forwarded-User header", http.StatusUnauthorized)
		return
	}

	vars := mux.Vars(r)
	recID := vars["id"]"""

new_handler = """func (s *Server) handleResolveInvestigation(w http.ResponseWriter, r *http.Request) {
	expectedSecret := os.Getenv("API_INTERNAL_SECRET")
	if expectedSecret != "" && r.Header.Get("X-Internal-Secret") != expectedSecret {
		http.Error(w, "Forbidden: Untrusted caller", http.StatusForbidden)
		return
	}

	operatorID := r.Header.Get("X-Forwarded-User")
	if operatorID == "" {
		http.Error(w, "Missing X-Forwarded-User header", http.StatusUnauthorized)
		return
	}

	parts := strings.Split(r.URL.Path, "/")
	recID := parts[len(parts)-2]""" # /api/v1/recommendations/{id}/resolve-investigation

content = content.replace(old_handler, new_handler)
content = content.replace("s.approvals.ResolveInvestigation", "s.approvalsService.ResolveInvestigation")

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)
