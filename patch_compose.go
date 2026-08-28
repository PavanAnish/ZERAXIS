package main

import (
	"fmt"
	"log"
	"os"
)

func main() {
	content, err := os.ReadFile("infrastructure/docker/docker-compose.yml")
	if err != nil {
		log.Fatal(err)
	}

	newServices := `
  detection-engine:
    build:
      context: ../..
      dockerfile: engines/detection/Dockerfile
    ports:
      - "8093:8093"
    networks:
      - zeraxis-lab
    environment:
      - DATABASE_URL=postgres://postgres:postgres@postgres:5432/zeraxis?sslmode=disable
      - NATS_URL=nats://nats:4222
      - API_PORT=8093
    depends_on:
      postgres:
        condition: service_healthy
      nats:
        condition: service_started
    restart: unless-stopped

  correlation-engine:
    build:
      context: ../..
      dockerfile: engines/correlation/Dockerfile
    ports:
      - "8094:8094"
    networks:
      - zeraxis-lab
    environment:
      - DATABASE_URL=postgres://postgres:postgres@postgres:5432/zeraxis?sslmode=disable
      - NATS_URL=nats://nats:4222
      - MIGRATIONS_DIR=/migrations
      - API_PORT=8094
    depends_on:
      postgres:
        condition: service_healthy
      nats:
        condition: service_started
    restart: unless-stopped
`

	newContent := string(content) + newServices

	err = os.WriteFile("infrastructure/docker/docker-compose.yml", []byte(newContent), 0644)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Successfully patched docker-compose.yml")
}
