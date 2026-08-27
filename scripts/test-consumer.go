package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
)

func main() {
	fmt.Println("========================================")
	fmt.Println("  ZERAXIS Phase 4 NATS Consumer Test  ")
	fmt.Println("========================================")

	url := "nats://127.0.0.1:4222" // Since we expose it internally, oh wait, I need to expose 4222 in docker-compose.yml for this host-level script to work!
	if envUrl := os.Getenv("NATS_URL"); envUrl != "" {
		url = envUrl
	}

	nc, err := nats.Connect(url, nats.Timeout(5*time.Second))
	if err != nil {
		log.Fatalf("Failed to connect to NATS at %s: %v", url, err)
	}
	defer nc.Close()

	fmt.Printf("✅ Connected to NATS: %s\n", nc.ConnectedUrl())

	subject := "zeraxis.events.>"
	sub, err := nc.Subscribe(subject, func(m *nats.Msg) {
		fmt.Printf("\n[Event Received] Subject: %s\n", m.Subject)
		fmt.Printf("Payload: %s\n", string(m.Data))
	})
	if err != nil {
		log.Fatalf("Failed to subscribe to %s: %v", subject, err)
	}
	defer sub.Unsubscribe()

	fmt.Printf("✅ Subscribed to: %s\n", subject)
	fmt.Println("Waiting for events... (Press Ctrl+C to exit)")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	fmt.Println("\nExiting.")
}
