package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/pavanvanish/zeraxis/engines/detection/models"
)

type Server struct {
	db *sql.DB
}

func New(db *sql.DB) *Server {
	return &Server{db: db}
}

func (s *Server) HandleTimeline(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	findingID := parts[4]

	// Query finding
	var f models.Finding
	err := s.db.QueryRow("SELECT finding_id, rule_id, severity FROM findings WHERE finding_id = $1", findingID).Scan(&f.FindingID, &f.RuleID, &f.Severity)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Query finding events
	rows, err := s.db.Query("SELECT event_id FROM finding_events WHERE finding_id = $1", findingID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var events []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			events = append(events, id)
		}
	}

	resp := map[string]interface{}{
		"finding": f,
		"timeline": events, // In reality, we'd join with the events table to get full payloads, but events table is in unified_events. For this service boundary, returning IDs is safe.
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (s *Server) Start() {
	http.HandleFunc("/api/v1/findings/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/timeline") {
			s.HandleTimeline(w, r)
			return
		}
		http.Error(w, "Not found", http.StatusNotFound)
	})
	go http.ListenAndServe(":8093", nil)
}
