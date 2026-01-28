#!/bin/bash

# Test script for DM Gateway Optimizations
# Requires the gateway to be running on localhost:8080

API_KEY="change-me"
HOST="http://localhost:8080"

echo "----------------------------------------"
echo "Testing Metadata API (/meta/tables)"
echo "----------------------------------------"

curl -s -X GET "$HOST/meta/tables" \
  -H "X-API-Key: $API_KEY" \
  -v

echo ""
echo "----------------------------------------"
echo "Testing Result Cache (/db)"
echo "----------------------------------------"

# 1. First Request (Cache Miss)
echo "1. Sending First Request (Should be Cache Miss)..."
START=$(date +%s%N)
curl -s -X POST "$HOST/db" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{"sql": "SELECT 1 FROM DUAL"}' \
  -v > /tmp/resp1.json 2>&1
END=$(date +%s%N)
DURATION=$((($END - $START)/1000000))
echo "Duration: ${DURATION}ms"
grep "X-Cache-Hit" /tmp/resp1.json || echo "Header X-Cache-Hit not found (Expected for first request)"

# 2. Second Request (Cache Hit)
echo ""
echo "2. Sending Second Request (Should be Cache Hit)..."
START=$(date +%s%N)
curl -s -X POST "$HOST/db" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{"sql": "SELECT 1 FROM DUAL"}' \
  -v > /tmp/resp2.json 2>&1
END=$(date +%s%N)
DURATION=$((($END - $START)/1000000))
echo "Duration: ${DURATION}ms"
grep "X-Cache-Hit: true" /tmp/resp2.json && echo "SUCCESS: Cache Hit!" || echo "FAILURE: Cache Miss!"

echo ""
echo "----------------------------------------"
echo "Done."
