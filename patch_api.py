import re

with open("engines/correlation/internal/api/server.go", "r") as f:
    content = f.read()

import_idx = content.find('"github.com/pavanvanish/zeraxis/engines/correlation/internal/correlator"')
content = content[:import_idx] + '"github.com/pavanvanish/zeraxis/engines/correlation/pkg/approvals"\n\t' + content[import_idx:]


struct_idx = content.find("correlator *correlator.Correlator")
content = content[:struct_idx] + "correlator *correlator.Correlator\n\tapprovalSvc *approvals.Service" + content[struct_idx+33:]

new_idx = content.find("func New(repo *repository.Repository, c *correlator.Correlator, port string) *Server {")
content = content.replace(
    "func New(repo *repository.Repository, c *correlator.Correlator, port string) *Server {",
    "func New(repo *repository.Repository, c *correlator.Correlator, approvalSvc *approvals.Service, port string) *Server {"
)

new_ret_idx = content.find("correlator: c,")
content = content[:new_ret_idx] + "correlator: c,\n\t\tapprovalSvc: approvalSvc," + content[new_ret_idx+14:]


# Add routes
routes_idx = content.find("s.mux.HandleFunc(\"/api/v1/incidents/\", s.handleIncidentRouter)")
routes_add = """
	s.mux.HandleFunc("/api/v1/recommendations/", s.handleRecommendationRouter)
"""
content = content[:routes_idx+63] + routes_add + content[routes_idx+63:]

# Add handlers
handlers = """

// ====== Recommendation Router ======

func (s *Server) handleRecommendationRouter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/v1/recommendations/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 || parts[0] == "" {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	recID := parts[0]
	action := parts[1]

	// Phase 7.7: Identity Trust Boundary
	// In a real environment this header is stripped by the proxy if absent from the trusted client.
	approverID := r.Header.Get("X-Forwarded-User")
	if strings.TrimSpace(approverID) == "" {
		http.Error(w, "Unauthorized: missing identity", http.StatusUnauthorized)
		return
	}

	switch action {
	case "approve":
		execID, err := s.approvalSvc.ApproveAndPublish(r.Context(), recID, approverID)
		if err != nil {
			if strings.Contains(err.Error(), "only PROPOSED") {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"execution_id": execID, "status": "APPROVED"})
	case "revoke":
		err := s.approvalSvc.Revoke(r.Context(), recID, approverID)
		if err != nil {
			if strings.Contains(err.Error(), "only APPROVED recommendations can be revoked") || strings.Contains(err.Error(), "authorization cannot be revoked") {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "REVOKED"})
	case "abandon":
		err := s.approvalSvc.Abandon(r.Context(), recID, approverID)
		if err != nil {
			if strings.Contains(err.Error(), "only APPROVED recommendations can be abandoned") || strings.Contains(err.Error(), "only EXECUTING authorizations can be abandoned") {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ABANDONED"})
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

"""
content += handlers

with open("engines/correlation/internal/api/server.go", "w") as f:
    f.write(content)

