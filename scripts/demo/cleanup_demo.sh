#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/../.."

echo "Cleaning up ZERAXIS demo resources..."

docker rm -f payment-service-demo >/dev/null 2>&1 || true

export POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-postgres}"
export API_INTERNAL_SECRET="${API_INTERNAL_SECRET:-secret123}"
docker compose -f infrastructure/docker/docker-compose.yml up -d executor-engine >/dev/null 2>&1

echo "✅ Cleanup complete."
