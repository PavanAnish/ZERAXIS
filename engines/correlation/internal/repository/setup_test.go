package repository

import (
	"testing"
	_ "github.com/lib/pq"
)

func SetupTestDB(t *testing.T) (*Repository, error) {
	return New("postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable", "")
}
