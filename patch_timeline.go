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
	
	// We replace handleGetTimeline logic.
	oldTimeline := `func (s *Server) handleGetTimeline(w http.ResponseWriter, r *http.Request, id string) {
	inc, err := s.repo.GetIncidentByID(r.Context(), id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if inc == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	findings, err := s.repo.GetIncidentFindings(r.Context(), id)
	if err != nil {
		slog.Error("GetIncidentFindings DB error", "incident_id", id, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"incident": inc,
		"findings": findings,
	})
}`
	newTimeline := `type TimelineEvent struct {
	Timestamp   time.Time   ` + "`json:\"timestamp\"`" + `
	EventType   string      ` + "`json:\"event_type\"`" + `
	EventID     string      ` + "`json:\"event_id,omitempty\"`" + `
	FindingID   string      ` + "`json:\"finding_id,omitempty\"`" + `
	IncidentID  string      ` + "`json:\"incident_id,omitempty\"`" + `
	Severity    string      ` + "`json:\"severity,omitempty\"`" + `
	Details     interface{} ` + "`json:\"details,omitempty\"`" + `
}

func (s *Server) handleGetTimeline(w http.ResponseWriter, r *http.Request, id string) {
	timeline, err := s.repo.GetIncidentTimeline(r.Context(), id)
	if err != nil {
		slog.Error("GetIncidentTimeline DB error", "incident_id", id, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if timeline == nil {
		// Verify if incident exists
		inc, err2 := s.repo.GetIncidentByID(r.Context(), id)
		if err2 != nil || inc == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"incident_id": id,
		"timeline": timeline,
	})
}`

	s = strings.Replace(s, oldTimeline, newTimeline, 1)
	
	err = os.WriteFile("engines/correlation/internal/api/server.go", []byte(s), 0644)
	if err != nil {
		log.Fatal(err)
	}
}
