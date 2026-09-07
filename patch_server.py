import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

# Add the route
content = content.replace(
    'r.HandleFunc("/api/v1/recommendations/{id}/abandon", s.handleAbandon).Methods("POST")',
    'r.HandleFunc("/api/v1/recommendations/{id}/abandon", s.handleAbandon).Methods("POST")\n\tr.HandleFunc("/api/v1/recommendations/{id}/resolve-investigation", s.handleResolveInvestigation).Methods("POST")'
)

new_handler = """
func (s *Server) handleResolveInvestigation(w http.ResponseWriter, r *http.Request) {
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
	recID := vars["id"]

	var req struct {
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Outcome != "OUTCOME_MANUALLY_REMEDIATED" && req.Outcome != "OUTCOME_SAFE_TO_RETRY" {
		http.Error(w, "outcome must be OUTCOME_MANUALLY_REMEDIATED or OUTCOME_SAFE_TO_RETRY", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		http.Error(w, "reason is required", http.StatusBadRequest)
		return
	}

	err := s.approvals.ResolveInvestigation(r.Context(), recID, operatorID, req.Outcome, req.Reason)
	if err != nil {
		if strings.Contains(err.Error(), "only MANUAL_INVESTIGATION_REQUIRED") {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}
"""

content += new_handler

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)
