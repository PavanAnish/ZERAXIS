package main

import (
	"os"
	"strings"
)

func main() {
	path := "infrastructure/docker/docker-compose.yml"
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	s := string(b)
	
	if !strings.Contains(s, "volumes:\n      - /var/run/docker.sock:/var/run/docker.sock:ro") {
		s = strings.Replace(s,
			"    environment:\n      - DATABASE_URL=postgres://postgres:postgres@postgres:5432/zeraxis?sslmode=disable\n      - DISCOVERY_INTERVAL=30s\n      - API_PORT=8090",
			"    environment:\n      - DATABASE_URL=postgres://postgres:postgres@postgres:5432/zeraxis?sslmode=disable\n      - DISCOVERY_INTERVAL=30s\n      - API_PORT=8090\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock:ro",
			1)
	}

	err = os.WriteFile(path, []byte(s), 0644)
	if err != nil {
		panic(err)
	}
}
