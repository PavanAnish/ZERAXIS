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

func (s *Server) HandleFindingContext(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	findingID := parts[4]

	var evidence string
	err := s.db.QueryRow("SELECT evidence FROM findings WHERE finding_id = $1", findingID).Scan(&evidence)
	if err != nil {
		if err == sql.ErrNoRows {
			if strings.HasPrefix(r.URL.Path, "/api/v1/assets/") && strings.HasSuffix(r.URL.Path, "/security-context") { s.HandleAssetSecurityContext(w, r); return }; http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(evidence))
}

func (s *Server) HandleTimeline(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	findingID := parts[4]

	var f models.Finding
	err := s.db.QueryRow("SELECT finding_id, rule_id, severity FROM findings WHERE finding_id = $1", findingID).Scan(&f.FindingID, &f.RuleID, &f.Severity)
	if err != nil {
		if err == sql.ErrNoRows {
			if strings.HasPrefix(r.URL.Path, "/api/v1/assets/") && strings.HasSuffix(r.URL.Path, "/security-context") { s.HandleAssetSecurityContext(w, r); return }; http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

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
		"timeline": events,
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
		if strings.HasSuffix(r.URL.Path, "/context") || strings.HasSuffix(r.URL.Path, "/evidence") {
			s.HandleFindingContext(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/assets/") && strings.HasSuffix(r.URL.Path, "/security-context") { s.HandleAssetSecurityContext(w, r); return }; http.Error(w, "Not found", http.StatusNotFound)
	})
	go http.ListenAndServe(":8093", nil)
}

func (s *Server) HandleAssetSecurityContext(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	assetID := parts[4]

	// Find the latest image digest for this asset
	var digest string
	err := s.db.QueryRow(`
		SELECT i.digest 
		FROM supply_chain_images i
		JOIN supply_chain_asset_images a ON a.image_id = i.image_id
		WHERE a.asset_id = $1
		ORDER BY a.last_seen DESC LIMIT 1
	`, assetID).Scan(&digest)
	
	if err != nil {
		if err == sql.ErrNoRows {
			if strings.HasPrefix(r.URL.Path, "/api/v1/assets/") && strings.HasSuffix(r.URL.Path, "/security-context") { s.HandleAssetSecurityContext(w, r); return }; http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// This is a minimal implementation, ideally it would reuse resolver logic if imported.
	resp := map[string]interface{}{
		"asset_id": assetID,
		"image_digest": digest,
		"status": "Available via Supply Chain Context API",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
