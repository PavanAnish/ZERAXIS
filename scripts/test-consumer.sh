#!/usr/bin/env bash
set -e

# Change to scripts directory to run the consumer
DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
cd "$DIR"

export NATS_URL="nats://127.0.0.1:4222"
echo "Starting NATS consumer test script..."
go run test-consumer.go "$@"
