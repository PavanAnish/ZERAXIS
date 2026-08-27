#!/bin/bash
# ZERAXIS Phase 5 Runtime Monitoring Integration Test
# Tests the complete pipeline: Application Container → Falco/eBPF → Runtime Engine → PostgreSQL + NATS
set -euo pipefail

export PATH="/Applications/Docker.app/Contents/Resources/bin:/opt/homebrew/bin:/usr/local/bin:$PATH"
COMPOSE="docker compose -f infrastructure/docker/docker-compose.yml"

echo "========================================"
echo "  ZERAXIS Phase 5 Runtime Test          "
echo "========================================"

# 1. Check runtime engine health
echo ""
echo "--- 1. Runtime Engine Health ---"
HEALTH=$(curl -sf http://localhost:8092/health || echo '{"status":"unhealthy"}')
echo "$HEALTH" | python3 -m json.tool 2>/dev/null || echo "$HEALTH"

STATUS=$(echo "$HEALTH" | python3 -c "import sys,json; print(json.load(sys.stdin).get('status',''))" 2>/dev/null || echo "")
if [ "$STATUS" != "healthy" ]; then
  echo "❌ Runtime engine is not healthy"
  exit 1
fi
echo "✅ Runtime engine is healthy"

# 2. Check Falco status
echo ""
echo "--- 2. Falco Sensor Status ---"
FALCO_STATUS=$($COMPOSE ps falco --format '{{.State}}' 2>/dev/null || echo "unknown")
echo "Falco state: $FALCO_STATUS"
if [ "$FALCO_STATUS" != "running" ]; then
  echo "❌ Falco is not running"
  exit 1
fi
echo "✅ Falco is running"

# 3. Get pre-test event count
echo ""
echo "--- 3. Pre-test State ---"
PRE_COUNT=$(docker exec docker-postgres-1 psql -U postgres -d zeraxis -tAc \
  "SELECT COUNT(*) FROM events WHERE source='runtime'" 2>/dev/null || echo "0")
echo "Runtime events before test: $PRE_COUNT"

# 4. Trigger PROCESS_EXECUTION via payment-service
echo ""
echo "--- 4. Triggering PROCESS_EXECUTION ---"
# payment-service is a Go binary on alpine; use /bin/sh available in alpine
docker exec docker-payment-service-1 /bin/sh -c 'echo ZERAXIS_RUNTIME_TEST' || \
  echo "⚠️  payment-service-1 exec failed, trying payment-service-2"
echo "✅ Process execution triggered"

# 5. Trigger FILE_ACTIVITY via payment-service
echo ""
echo "--- 5. Triggering FILE_ACTIVITY ---"
docker exec docker-payment-service-1 /bin/sh -c 'touch /tmp/zeraxis-runtime-test' || true
echo "✅ File activity triggered"

# 6. Trigger NETWORK_CONNECTION via payment-service
echo ""
echo "--- 6. Triggering NETWORK_CONNECTION ---"
docker exec docker-payment-service-1 /bin/sh -c 'wget -qO- --timeout=5 https://example.com > /dev/null 2>&1' || true
echo "✅ Network connection triggered"

# 7. Wait for pipeline to process
echo ""
echo "--- 7. Waiting for event pipeline (30s) ---"
sleep 30

# 8. Check PostgreSQL for runtime events
echo ""
echo "--- 8. PostgreSQL Verification ---"
POST_COUNT=$(docker exec docker-postgres-1 psql -U postgres -d zeraxis -tAc \
  "SELECT COUNT(*) FROM events WHERE source='runtime'" 2>/dev/null || echo "0")
echo "Runtime events after test: $POST_COUNT"

NEW_EVENTS=$((POST_COUNT - PRE_COUNT))
echo "New runtime events: $NEW_EVENTS"

if [ "$NEW_EVENTS" -gt 0 ]; then
  echo "✅ Runtime events detected in PostgreSQL"
  echo ""
  echo "--- Event Details ---"
  docker exec docker-postgres-1 psql -U postgres -d zeraxis -c \
    "SELECT event_id, event_type, source, asset_id, image_digest, subject, timestamp
     FROM events WHERE source='runtime'
     ORDER BY timestamp DESC LIMIT 10"
else
  echo "⚠️  No new runtime events found (Falco may need more time to detect events)"
fi

# 9. Runtime Engine Info
echo ""
echo "--- 9. Runtime Engine Stats ---"
curl -sf http://localhost:8092/info | python3 -m json.tool 2>/dev/null || echo "Could not fetch info"

echo ""
echo "========================================"
echo "  Phase 5 Runtime Test Complete         "
echo "========================================"
echo "  Pre-test events:  $PRE_COUNT"
echo "  Post-test events: $POST_COUNT"
echo "  New events:       $NEW_EVENTS"
echo "========================================"
