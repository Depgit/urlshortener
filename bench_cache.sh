#!/bin/bash
# =============================================================================
# Cache Impact Benchmark
# Compares performance with Redis ON vs Redis OFF to quantify the
# "Redis caching reduces database load by 70%" resume claim.
# =============================================================================

set -e

BASE_URL="${1:-http://localhost:8080}"
REQUESTS=5000
CONCURRENCY=100

echo "╔══════════════════════════════════════════════╗"
echo "║    Cache ON vs OFF Comparison Test           ║"
echo "╠══════════════════════════════════════════════╣"
echo "║  Requests:    $REQUESTS"
echo "║  Concurrency: $CONCURRENCY"
echo "╚══════════════════════════════════════════════╝"
echo ""

# Check hey is installed
if ! command -v hey &> /dev/null; then
    echo "❌ 'hey' not found. Install with:"
    echo "   go install github.com/rakyll/hey@latest"
    exit 1
fi

# Create test URL
echo "→ Creating test short URL..."
RESPONSE=$(curl -s -X POST "$BASE_URL/api/shorten" \
    -H "Content-Type: application/json" \
    -d '{"url": "https://www.google.com/search?q=cache-benchmark"}')

CODE=$(echo "$RESPONSE" | grep -o '"code":"[^"]*"' | cut -d'"' -f4)

if [ -z "$CODE" ]; then
    echo "❌ Failed to create short URL"
    exit 1
fi
echo "  ✅ Test code: $CODE"
echo ""

# ── TEST 1: Redis ENABLED ──────────────────────────────────────────────
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  TEST 1: Redis ENABLED (Cache ON)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

# Warm cache
curl -s -o /dev/null "$BASE_URL/$CODE" --max-redirs 0 2>/dev/null || true
sleep 0.5

echo ""
hey -n "$REQUESTS" -c "$CONCURRENCY" -disable-redirects "$BASE_URL/$CODE" \
    2>&1 | tee /tmp/bench_cache_on.txt
echo ""

echo "Cache metrics (ON):"
curl -s "$BASE_URL/api/metrics" | python3 -m json.tool 2>/dev/null || \
    curl -s "$BASE_URL/api/metrics"
echo ""

# ── TEST 2: Redis DISABLED ─────────────────────────────────────────────
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  TEST 2: Redis DISABLED (Cache OFF)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

echo "→ Stopping Redis container..."
docker compose stop redis 2>/dev/null || docker-compose stop redis 2>/dev/null
sleep 2
echo "  ✅ Redis stopped"
echo ""

hey -n "$REQUESTS" -c "$CONCURRENCY" -disable-redirects "$BASE_URL/$CODE" \
    2>&1 | tee /tmp/bench_cache_off.txt
echo ""

# ── Restart Redis ───────────────────────────────────────────────────────
echo "→ Restarting Redis..."
docker compose start redis 2>/dev/null || docker-compose start redis 2>/dev/null
sleep 2
echo "  ✅ Redis restarted"
echo ""

# ── Summary ─────────────────────────────────────────────────────────────
echo "╔══════════════════════════════════════════════╗"
echo "║              RESULTS SUMMARY                 ║"
echo "╠══════════════════════════════════════════════╣"
echo "║                                              ║"

RPS_ON=$(grep "Requests/sec" /tmp/bench_cache_on.txt | awk '{print $2}')
RPS_OFF=$(grep "Requests/sec" /tmp/bench_cache_off.txt | awk '{print $2}')
AVG_ON=$(grep "Average" /tmp/bench_cache_on.txt | head -1 | awk '{print $2}')
AVG_OFF=$(grep "Average" /tmp/bench_cache_off.txt | head -1 | awk '{print $2}')

echo "║  Cache ON:   $RPS_ON req/s  (avg ${AVG_ON}s)"
echo "║  Cache OFF:  $RPS_OFF req/s  (avg ${AVG_OFF}s)"
echo "║                                              ║"
echo "║  Compare Requests/sec and Average latency    ║"
echo "║  to quantify caching improvement.            ║"
echo "╚══════════════════════════════════════════════╝"
