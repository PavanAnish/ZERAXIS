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
	newContent := strings.Replace(string(content), "WHERE incident_id = $1$3", "WHERE incident_id = $3", -1)
	err = os.WriteFile("engines/correlation/internal/repository/repository.go", []byte(newContent), 0644)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Fixed $1$3")
}
