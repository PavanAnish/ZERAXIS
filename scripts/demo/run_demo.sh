#!/bin/bash
set -eo pipefail

cd "$(dirname "$0")/../.."

echo "╔════════════════════════════════════════════════════╗"
echo "║              ZERAXIS SECURITY OPS                  ║"
echo "╠════════════════════════════════════════════════════╣"
echo "║ DEMO TARGET : payment-demo-v17                 ║"
echo "║ STATUS      : MONITORING                           ║"
echo "╚════════════════════════════════════════════════════╝"
echo ""

if ! docker ps >/dev/null 2>&1; then
    echo "❌ Pre-flight check failed: Docker is not accessible."
    exit 1
fi

PG_CONTAINER=$(docker ps --format '{{.Names}}' | grep postgres | head -n 1)
if [ -z "$PG_CONTAINER" ]; then
    echo "❌ Pre-flight check failed: ZERAXIS environment is not running."
    exit 1
fi

NETWORK=$(docker network ls --format '{{.Name}}' | grep zeraxis-lab | head -n 1)
if [ -z "$NETWORK" ]; then
    echo "❌ Pre-flight check failed: ZERAXIS network not found."
    exit 1
fi

export POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-postgres}"
export API_INTERNAL_SECRET="${API_INTERNAL_SECRET:-secret123}"
docker compose -f infrastructure/docker/docker-compose.yml -f scripts/demo/docker-compose.demo.yml up -d executor-engine >/dev/null 2>&1

docker rm -f payment-demo-v17 >/dev/null 2>&1 || true
docker run -d --name payment-demo-v17 --network "$NETWORK" alpine:latest sleep 3600 >/dev/null 2>&1

echo -e "\033[36m[01] Waiting for suspicious behavior...\033[0m"

sleep 32

for i in {1..5}; do
    docker exec payment-demo-v17 sh -c "echo 'hack$i' > /etc/hack$i.txt" >/dev/null 2>&1
    sleep 1
done

while true; do
    CONTAINER_12=$(docker inspect --format='{{.Id}}' payment-demo-v17 | cut -c 1-12 2>/dev/null || echo "")
    ASSET_ID=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "SELECT asset_id FROM discovery_assets WHERE container_id = '$CONTAINER_12' LIMIT 1" 2>/dev/null || echo "")
    
    if [ -n "$ASSET_ID" ]; then
        FINDING_JSON=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "
            SELECT json_build_object('rule_id', rule_id, 'asset_id', asset_id, 'finding_id', finding_id)
            FROM findings 
            WHERE status IN ('OPEN', 'UPDATED') AND asset_id = '$ASSET_ID'
            ORDER BY updated_at DESC LIMIT 1;
        " 2>/dev/null)
        
        if [ -n "$FINDING_JSON" ] && [ "$FINDING_JSON" != "null" ]; then
            RULE_ID=$(echo "$FINDING_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('rule_id', ''))")
            FINDING_ID=$(echo "$FINDING_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('finding_id', ''))")
            break
        fi
    fi
    sleep 2
done

echo -e "\n\033[31m[02] ⚠ SUSPICIOUS BEHAVIOR DETECTED\033[0m"
echo "     Rule: $RULE_ID"
echo "     Asset: payment-demo-v17"

while true; do
    INCIDENT_JSON=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "
        SELECT json_build_object('incident_id', i.incident_id, 'risk_level', i.risk_level, 'confidence', i.confidence, 'status', i.status)
        FROM incidents i
        JOIN incident_findings f ON i.incident_id = f.incident_id
        WHERE f.finding_id = '$FINDING_ID'
          AND i.status IN ('OPEN', 'ACTIVE')
        LIMIT 1;
    " 2>/dev/null)
    
    if [ -n "$INCIDENT_JSON" ] && [ "$INCIDENT_JSON" != "null" ]; then
        INCIDENT_ID=$(echo "$INCIDENT_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('incident_id', ''))")
        RISK_LEVEL=$(echo "$INCIDENT_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('risk_level', ''))")
        CONFIDENCE=$(echo "$INCIDENT_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('confidence', ''))")
        if [ "$RISK_LEVEL" == "CRITICAL" ]; then
            break
        fi
    fi
    sleep 2
done

echo -e "\n\033[33m[03] 🔗 BEHAVIOR CORRELATED\033[0m"
echo "     Evidence: Multiple critical system file modifications"

echo -e "\n\033[35m[04] 🚨 INCIDENT CREATED\033[0m"
echo "     Incident: $INCIDENT_ID"
echo "     Risk: $RISK_LEVEL"
echo "     Confidence: $CONFIDENCE"

while true; do
    REC_JSON=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "
        SELECT json_build_object('recommendation_id', recommendation_id, 'action', action)
        FROM incident_recommendations
        WHERE incident_id = '$INCIDENT_ID' AND action = 'QUARANTINE_ASSET' AND status = 'PROPOSED'
        ORDER BY created_at DESC LIMIT 1;
    " 2>/dev/null)
    
    if [ -n "$REC_JSON" ] && [ "$REC_JSON" != "null" ]; then
        REC_ID=$(echo "$REC_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('recommendation_id', ''))")
        ACTION=$(echo "$REC_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('action', ''))")
        break
    fi
    sleep 2
done

echo -e "\n\033[34m[05] 🛡 RESPONSE RECOMMENDED\033[0m"
echo "     Action: $ACTION"

sleep 2

HTTP_STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "http://localhost:8080/api/v1/recommendations/$REC_ID/approve" -u admin:admin || echo "000")

if [ "$HTTP_STATUS" != "200" ]; then
    echo -e "\n\033[31m[06] ❌ HUMAN AUTHORIZATION FAILED\033[0m"
    echo "     HTTP Status: $HTTP_STATUS"
    exit 1
fi

echo -e "\n\033[32m[06] 👤 HUMAN AUTHORIZATION\033[0m"
echo "     Status: APPROVED"
echo "     Target validation: PASSED"

while true; do
    EXEC_JSON=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "
        SELECT json_build_object('execution_id', er.execution_id, 'status', ea.status, 'verification_status', er.verification_status)
        FROM execution_results er
        JOIN execution_authorizations ea ON er.execution_id = ea.execution_id
        WHERE ea.recommendation_id = '$REC_ID'
        LIMIT 1;
    " 2>/dev/null)
    
    if [ -n "$EXEC_JSON" ] && [ "$EXEC_JSON" != "null" ]; then
        EXEC_ID=$(echo "$EXEC_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('execution_id', ''))")
        EXEC_STATUS=$(echo "$EXEC_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('status', ''))")
        
        if [ "$EXEC_STATUS" == "EXECUTED" ]; then
            break
        fi
        if [ "$EXEC_STATUS" == "FAILED" ]; then
            echo -e "\n\033[31m[07] ❌ RESPONSE EXECUTION FAILED\033[0m"
            echo "     Execution: $EXEC_ID"
            echo "     Reason: Executor rejected or failed to process"
            exit 1
        fi
    fi
    sleep 2
done

echo -e "\n\033[36m[07] ⚙ RESPONSE EXECUTED\033[0m"
echo "     Execution: $EXEC_ID"

while true; do
    VERIFY_JSON=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "
        SELECT json_build_object('verification_status', verification_status)
        FROM execution_results
        WHERE execution_id = '$EXEC_ID'
        LIMIT 1;
    " 2>/dev/null)
    
    if [ -n "$VERIFY_JSON" ] && [ "$VERIFY_JSON" != "null" ]; then
        VER_STATUS=$(echo "$VERIFY_JSON" | python3 -c "import sys, json; print(json.load(sys.stdin).get('verification_status', ''))")
        if [ "$VER_STATUS" == "VERIFIED" ]; then
            break
        fi
        if [ "$VER_STATUS" == "FAILED" ]; then
            echo -e "\n\033[31m[08] ❌ POST-EXECUTION VERIFICATION FAILED\033[0m"
            exit 1
        fi
    fi
    sleep 2
done

echo -e "\n\033[35m[08] 🔍 POST-EXECUTION VERIFICATION\033[0m"
echo "     Postcondition: CONFIRMED"

while true; do
    INC_FINAL_STATUS=$(docker exec "$PG_CONTAINER" psql -U postgres -d zeraxis -tAc "
        SELECT status FROM incidents WHERE incident_id = '$INCIDENT_ID';
    " 2>/dev/null)
    
    if [ "$INC_FINAL_STATUS" == "RESOLVED" ]; then
        break
    fi
    sleep 2
done

echo -e "\n\033[32m[09] ✅ INCIDENT RESOLVED\033[0m"
echo ""
echo "╔════════════════════════════════════════════════════╗"
echo "║             ZERAXIS LOOP COMPLETE                  ║"
echo "║       DETECT → UNDERSTAND → RESPOND → VERIFY       ║"
echo "╚════════════════════════════════════════════════════╝"
