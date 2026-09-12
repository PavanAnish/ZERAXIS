package main

import (
	"database/sql"
	"fmt"
	_ "github.com/lib/pq"
	"log"
)

func main() {
	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil { log.Fatal(err) }
	
	rows, err := db.Query(`
		SELECT conname, pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		JOIN pg_namespace n ON n.oid = c.connamespace
		WHERE conrelid = 'incident_recommendations'::regclass;
	`)
	if err != nil { log.Fatal(err) }
	defer rows.Close()
	
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil { log.Fatal(err) }
		fmt.Printf("%s: %s\n", name, def)
	}
}
