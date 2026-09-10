package main

import (
	"fmt"
	"github.com/pavanvanish/zeraxis/engines/correlation/internal/repository"
	"database/sql"
	"os"
)

func main() {
    dbURL := "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"
    db, _ := sql.Open("postgres", dbURL)
    db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
    db.Close()

    repo, err := repository.New(dbURL, "migrations")
    if err != nil {
        fmt.Println("Error:", err)
        os.Exit(1)
    }
    
    _, err = repo.DB().Exec("INSERT INTO incidents (incident_id, fingerprint, status, first_seen, last_seen) VALUES ('uuid1', 'fp1', 'OPEN', NOW(), NOW()) ON CONFLICT (fingerprint) DO NOTHING")
    fmt.Println("Exec:", err)
}
