package main

import (
	"log"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("engines/correlation/internal/api/server.go")
	if err != nil {
		log.Fatal(err)
	}
	s := string(content)
	
	// Update router to route to handleGetRecommendations
	s = strings.Replace(s, 
`	case "attack-chain":
		s.handleGetAttackChain(w, r, incidentID)
	default:`, 
`	case "attack-chain":
		s.handleGetAttackChain(w, r, incidentID)
	case "recommendations":
		s.handleGetRecommendations(w, r, incidentID)
	default:`, 1)

	// Add the actual handler function
	handlerCode := `
// ====== GET /api/v1/incidents/{id}/recommendations ======

func (s *Server) handleGetRecommendations(w http.ResponseWriter, r *http.Request, id string) {
	inc, err := s.repo.GetIncidentByID(r.Context(), id)
	if err != nil {
		slog.Error("GetIncident DB error", "incident_id", id, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if inc == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	recs, err := s.repo.GetIncidentRecommendations(r.Context(), id)
	if err != nil {
		slog.Error("GetRecommendations DB error", "incident_id", id, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"incident_id":     id,
		"recommendations": recs,
	})
}
`
	// Insert handler before helpers
	s = strings.Replace(s, `// ====== Helpers ======`, handlerCode+"\n// ====== Helpers ======", 1)
	
	err = os.WriteFile("engines/correlation/internal/api/server.go", []byte(s), 0644)
	if err != nil {
		log.Fatal(err)
	}
}
