package main

import (
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("engines/correlation/internal/repository/repository.go")
	if err != nil {
		log.Fatal(err)
	}

	badSQL := `VALUES (,,,,,,,,,,NOW(),NOW())`
	goodSQL := `VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NOW(),NOW())`

	newContent := strings.Replace(string(content), badSQL, goodSQL, -1)

	// Also fix the other bad queries if any
	badSQL2 := `VALUES (, )`
	goodSQL2 := `VALUES ($1, $2)`
	newContent = strings.Replace(newContent, badSQL2, goodSQL2, -1)

	badSQL3 := `WHERE incident_id = `
	goodSQL3 := `WHERE incident_id = $1`
	newContent = strings.Replace(newContent, badSQL3, goodSQL3, -1)

	err = os.WriteFile("engines/correlation/internal/repository/repository.go", []byte(newContent), 0644)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Successfully fixed repository.go")
}
