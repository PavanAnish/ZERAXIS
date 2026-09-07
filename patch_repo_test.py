import re

with open("engines/correlation/internal/repository/execution_identity_test.go", "r") as f:
    content = f.read()

get_db = """
import (
	"context"
	"database/sql"
	"os"
	"testing"
	
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/pavanvanish/zeraxis/engines/correlation/internal/repository"
)

func getDB2(t *testing.T) *sql.DB {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"
	}
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("Failed to connect to DB: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Skipf("DB not available: %v", err)
	}
	return db
}
"""
content = content.replace('import (\n\t"context"\n\t"testing"\n\t"github.com/google/uuid"\n\t"github.com/pavanvanish/zeraxis/engines/correlation/internal/repository"\n)', get_db)
content = content.replace("db := getDB(t)", "db := getDB2(t)")
content = content.replace("repo := repository.New(db)", "repo := repository.NewForTest(db)")

with open("engines/correlation/internal/repository/execution_identity_test.go", "w") as f:
    f.write(content)

