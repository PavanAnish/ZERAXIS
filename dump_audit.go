package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	rows, err := db.Query("SELECT event_type, details FROM policy_audit_trail ORDER BY created_at ASC LIMIT 10;")
	if err != nil {
		panic(err)
	}
	for rows.Next() {
		var et, det string
		rows.Scan(&et, &det)
		fmt.Printf("[AUDIT] %-20s %s\n", et, det)
	}
}
