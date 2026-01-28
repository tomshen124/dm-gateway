#!/bin/bash

# DM Gateway API 测试脚本

# BASE_URL 优先使用环境变量，否则默认本机回环
BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"

# 自动发现 API_KEY：优先 keys 文件，其次环境变量，最后兜底默认（仅开发）
if [ -z "${API_KEY:-}" ]; then
  if [ -f "./keys/dm-gateway.key" ]; then
    API_KEY="$(tr -d '\r\n' < ./keys/dm-gateway.key)"
  elif [ -n "${DM_API_KEY:-}" ]; then
    API_KEY="${DM_API_KEY}"
  else
    API_KEY="change-me-to-secure-key"
  fi
fi

echo "=== DM Gateway API 测试 ==="
echo

# 测试健康检查
echo "1. 测试健康检查 /health"
curl -X POST \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  "$BASE_URL/health" \
  -w "\nHTTP Status: %{http_code}\n" \
  -s
echo
echo "---"

# 测试数据库操作 - 查询
echo "2. 测试数据库查询 /db (SELECT)"
curl -X POST \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "sql": "SELECT 1 as test_col FROM DUAL",
    "options": {
      "timeout_ms": 5000
    }
  }' \
  "$BASE_URL/db" \
  -w "\nHTTP Status: %{http_code}\n" \
  -s
echo
echo "---"

# 测试数据库操作 - DDL
echo "3. 测试数据库DDL /db (CREATE TABLE)"
curl -X POST \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "sql": "CREATE TABLE IF NOT EXISTS test_users (id INT PRIMARY KEY, name VARCHAR(100))"
  }' \
  "$BASE_URL/db" \
  -w "\nHTTP Status: %{http_code}\n" \
  -s
echo
echo "---"

# 测试数据库初始化
echo "4. 测试数据库初始化 /init"
curl -X POST \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "init_type": "full",
    "schema_sql": "CREATE TABLE IF NOT EXISTS init_test (id INT, name VARCHAR(50))",
    "data_sql": "INSERT INTO init_test (id, name) VALUES (1, '\''test'\'')",
    "drop_existing": false
  }' \
  "$BASE_URL/init" \
  -w "\nHTTP Status: %{http_code}\n" \
  -s
echo
echo "---"

# 测试认证失败
echo "5. 测试认证失败 (错误API Key)"
curl -X POST \
  -H "X-API-Key: wrong-key" \
  -H "Content-Type: application/json" \
  "$BASE_URL/health" \
  -w "\nHTTP Status: %{http_code}\n" \
  -s
echo

echo "=== 测试完成 ==="
