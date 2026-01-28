#!/bin/bash

# Test script for v2 Time Travel API endpoints
# Make sure the server is running on http://127.0.0.1:8000

BASE_URL="http://127.0.0.1:8000"
RECORD_ID=100

echo "=== 1. Create a record via v1 API ==="
curl -X POST "${BASE_URL}/api/v1/records/${RECORD_ID}" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","department":"Engineering"}' \
  | jq .

echo -e "\n=== 2. Get latest version via v2 API ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}" | jq .

echo -e "\n=== 3. List all versions ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}/versions" | jq .

echo -e "\n=== 4. Update record via v2 (creates version 2) ==="
curl -X POST "${BASE_URL}/api/v2/records/${RECORD_ID}" \
  -H "Content-Type: application/json" \
  -d '{"department":"Product","location":"San Francisco"}' \
  | jq .

echo -e "\n=== 5. List versions again (should show 2 versions) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}/versions" | jq .

echo -e "\n=== 6. Get version 1 (time travel!) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=1" | jq .

echo -e "\n=== 7. Get version 2 (latest) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=2" | jq .

echo -e "\n=== 8. Update again via v2 (creates version 3) ==="
curl -X POST "${BASE_URL}/api/v2/records/${RECORD_ID}" \
  -H "Content-Type: application/json" \
  -d '{"email":"alice.updated@example.com","status":"active"}' \
  | jq .

echo -e "\n=== 9. List all versions (should show 3 versions) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}/versions" | jq .

echo -e "\n=== 10. Time travel: Get version 1 ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=1" | jq .

echo -e "\n=== 11. Time travel: Get version 2 ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=2" | jq .

echo -e "\n=== 12. Time travel: Get version 3 (latest) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=3" | jq .

echo -e "\n=== 13. Verify v1 backward compatibility (should return latest) ==="
curl -s "${BASE_URL}/api/v1/records/${RECORD_ID}" | jq .

echo -e "\n=== 14. Test delete field (null value) via v2 ==="
curl -X POST "${BASE_URL}/api/v2/records/${RECORD_ID}" \
  -H "Content-Type: application/json" \
  -d '{"status":null,"location":"New York"}' \
  | jq .

echo -e "\n=== 15. List versions after delete (should show 4 versions) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}/versions" | jq .

echo -e "\n=== 16. Time travel: Get version 3 (before delete) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=3" | jq .

echo -e "\n=== 17. Get version 4 (after delete) ==="
curl -s "${BASE_URL}/api/v2/records/${RECORD_ID}?version=4" | jq .

echo -e "\n=== Done! ==="
