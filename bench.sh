#!/bin/bash
# =============================================================================
# URL Shortener Benchmark Script
# Measures: requests/sec, latency (p50/p95/p99), error rate
# Requires: curl, hey (go install github.com/rakyll/hey@latest)
# =============================================================================

set -e

BASE_URL="${1:-http://localhost:8080}"
REQUESTS="${2:-10000}"
CONCURRENCY="${3:-200}"

echo "╔══════════════════════════════════════════════╗"
echo "║       URL Shortener Load Test                ║"
echo "╠══════════════════════════════════════════════╣"
echo "║  Target:      $BASE_URL"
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

# Step 1: Health check
echo "→ Checking server health..."
HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/health")
if [ "$HTTP_CODE" != "200" ]; then
    echo "❌ Server not reachable at $BASE_URL (HTTP $HTTP_CODE)"
    exit 1
fi
echo "  ✅ Server is healthy"
echo ""

# Step 2: Create a short URL for testing
echo "→ Creating test short URL..."
RESPONSE=$(curl -s -X POST "$BASE_URL/api/shorten" \
    -H "Content-Type: application/json" \
    -d '{"url": "https://www.google.com/search?q=benchmark-test"}')

CODE=$(echo "$RESPONSE" | grep -o '"code":"[^"]*"' | cut -d'"' -f4)

if [ -z "$CODE" ]; then
    echo "❌ Failed to create short URL"
    echo "   Response: $RESPONSE"
    exit 1
fi
echo "  ✅ Created short URL: $BASE_URL/$CODE"
echo ""

# Step 3: Warm the Redis cache (first hit populates it)
echo "→ Warming Redis cache..."
curl -s -o /dev/null "$BASE_URL/$CODE" --max-redirs 0 2>/dev/null || true
sleep 0.5
echo "  ✅ Cache warm"
echo ""

# Step 4: Benchmark — redirect endpoint (cache hits)
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  BENCHMARK: Redirect Endpoint (GET /$CODE)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
hey -n "$REQUESTS" -c "$CONCURRENCY" -disable-redirects "$BASE_URL/$CODE"
echo ""

# Step 5: Benchmark — shorten endpoint (write path)
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  BENCHMARK: Shorten Endpoint (POST /api/shorten)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
hey -n 1000 -c 50 -m POST \
    -H "Content-Type: application/json" \
    -d '{"url": "https://www.example.com/page"}' \
    "$BASE_URL/api/shorten"
echo ""

# Step 6: Show cache metrics
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  CACHE METRICS"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
curl -s "$BASE_URL/api/metrics" | python3 -m json.tool 2>/dev/null || \
    curl -s "$BASE_URL/api/metrics"
echo ""

# Step 7: Show click analytics
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  CLICK ANALYTICS (code: $CODE)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
curl -s "$BASE_URL/api/stats/$CODE" | python3 -m json.tool 2>/dev/null || \
    curl -s "$BASE_URL/api/stats/$CODE"
echo ""

echo "╔══════════════════════════════════════════════╗"
echo "║          ✅ Benchmark Complete               ║"
echo "╚══════════════════════════════════════════════╝"
