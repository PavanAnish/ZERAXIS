package main

import (
	"context"
	"fmt"
	"github.com/pavanvanish/zeraxis/engines/correlation/internal/repository"
	"os"
)

func main() {
    dbURL := "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"
    repo, err := repository.New(dbURL, "engines/correlation/migrations")
    if err != nil {
        fmt.Println("Error:", err)
        os.Exit(1)
    }
    
    // just test db
    err = repo.DB().Ping()
    fmt.Println("Ping:", err)
}
