# DM Gateway（Go）- 部署说明

本文档描述如何在 Linux 环境部署达梦 DM8 网关服务。

## 1. 快速部署

### 解压部署包
```bash
# 上传并解压到目标目录（如 /opt/dm-gateway）
mkdir -p /opt/dm-gateway
tar -xzf dm-gateway-linux-amd64.tgz -C /opt/dm-gateway
cd /opt/dm-gateway
```

### 方式一：简单启动（推荐初次使用）
```bash
# 直接启动（首次会自动生成密钥）
./start.sh start

# 查看状态
./start.sh status

# 查看生成的 API Key
cat keys/dm-gateway.key
```

### 方式二：配置 systemd（推荐生产环境）
```bash
# 1. 安装为系统服务
sudo ./start.sh install

# 2. 启用开机自启
sudo systemctl enable dm-gateway

# 3. 启动服务
sudo systemctl start dm-gateway

# 4. 查看状态
sudo systemctl status dm-gateway
```

## 2. 脚本说明

部署包中包含以下脚本：

### start.sh - 主控制脚本
```bash
./start.sh start      # 后台启动
./start.sh stop       # 停止服务
./start.sh status     # 查看状态
./start.sh run        # 前台运行（调试）
sudo ./start.sh install    # 安装 systemd 服务
sudo ./start.sh uninstall  # 卸载 systemd 服务
```

### test_api.sh - API 测试脚本
```bash
./test_api.sh         # 测试所有接口
```

### analyze.sh - 日志分析脚本
```bash
./analyze.sh          # 分析运行日志
./analyze.sh logs/dm-gateway-20250911.log  # 分析指定日志
```

## 4. 使用 systemd 部署（推荐）

1) 环境变量文件 `/etc/dm-gateway.env`

```bash
sudo tee /etc/dm-gateway.env >/dev/null <<'EOF'
HOST=127.0.0.1
PORT=8080
ALLOWED_IPS=127.0.0.1/32
TRUST_PROXY=false

# 只读为默认行为，如需写操作请显式关闭
READ_ONLY=false

# 数据库（示例）
DM_HOST=<db-host>
DM_PORT=5237
DM_USER=<db-user>
DM_PASSWORD=<db-password>
DM_DATABASE=<db-name>

# 可选：数据库未通也先起服务
ALLOW_START_WITHOUT_DB=true
DB_AUTO_CREATE_TABLES=true
EOF
```

2) systemd 单元 `/etc/systemd/system/dm-gateway.service`

```ini
[Unit]
Description=DM Gateway (Go)
After=network.target

[Service]
Type=simple
WorkingDirectory=/opt/dm-gateway/release
ExecStart=/opt/dm-gateway/release/dm-gateway-linux
EnvironmentFile=/etc/dm-gateway.env
Restart=always
RestartSec=3
# User=dm
# Group=dm

[Install]
WantedBy=multi-user.target
```

首次启动后，Key 会自动持久化到 `./keys/dm-gateway.key`。如需固定到系统路径（便于升级）：

```bash
sudo mkdir -p /etc/dm-gateway/keys && sudo chmod 700 /etc/dm-gateway/keys
# 将现有 Key 迁移
sudo cp /opt/dm-gateway/release/keys/dm-gateway.key /etc/dm-gateway/keys/api.key
sudo chmod 600 /etc/dm-gateway/keys/api.key

# 在 /etc/dm-gateway.env 中加入（可选项）
# DM_API_KEY_FILE=/etc/dm-gateway/keys/api.key
# DM_API_KEY_WRITE_FILE=/etc/dm-gateway/keys/api.key   # 单 Key 读写时可与读 Key 相同

sudo systemctl daemon-reload
sudo systemctl enable dm-gateway
sudo systemctl restart dm-gateway
```

## 5. 升级/回滚

- 替换二进制并重启服务：
```bash
sudo systemctl stop dm-gateway
sudo cp dm-gateway-linux /opt/dm-gateway/release/dm-gateway-linux
sudo systemctl start dm-gateway
```
- 建议使用软链接管理版本目录：`/opt/dm-gateway/releases/<version>/`，当前指向 `current/`

## 6. 监控与日志

- 标准输出/错误输出由 systemd journal 接管：
```bash
journalctl -u dm-gateway -f
```
- 可在后续版本增加 Prometheus 指标或接入现有日志系统

### 日志字段速览

- 切换与格式：`REQUEST_LOG`（默认 true）、`LOG_LEVEL`、`LOG_FORMAT`、`LOG_SLOW_QUERY_MS`
- `/db`：`success`、`select`、`params_len`、`limit`、`count`、`affected`、`op`、`table`、`cols`、`duration_ms`、`remote`、`ua`、`key_id`、`key_type`
- `/init`：`success`、`ops`、`duration_ms`、`remote`、`ua`、`key_id`、`key_type`
- `/health`：`ok`、`duration_ms`、`remote`、`ua`、`key_id`、`key_type`
- 常见告警：`/db_invalid_json`、`/db_missing_sql`、`/db_write_forbidden_*`、`/init_*_forbidden`、`*_method_not_allowed`
- 慢查询：`db_query_slow`/`db_exec_slow`（附带 `duration_ms`）

## 7. 安全建议

- 仅监听本机（或内网）并启用 IP 白名单
- 默认单 Key 读写（`READ_ONLY=false` 时 `SINGLE_KEY=true`），后端在配置文件中使用该 Key
- 若需分离读写：设置 `SINGLE_KEY=false` 并提供 `DM_API_KEY_WRITE_FILE`
- 若在反代后面，可配合 Nginx 做 ACL/mTLS

## 8. 故障排查

- 401 Unauthorized：
  - 未提供 `X-API-Key`，或 Key 与 `./keys/dm-gateway.key` 不一致
- 403 Forbidden：
  - 不在 `ALLOWED_IPS` 白名单，或 `READ_ONLY=true` 拦截写操作，或未通过写权限校验
- `/health` 返回 ok=false：
  - 检查 DB 参数与网络连通（端口 5237）
  - 检查 `DM_DSN` 或分散参数是否正确
- `/db` 返回 `success=false`：
  - 查看 `error_detail` 具体信息（如语法错误、权限不足、表不存在）
  - 看 `journalctl -u dm-gateway` 日志
  - 如需 “第三方加密插件”，请确认使用了 CGO 构建并部署所需 `.so`

## 9. 构建（仅开发者）

- 一键打包（含版本信息注入）：
```bash
cd go-gateway
make package            # 生成 dist/dm-gateway-linux-amd64.tgz
make version            # 查看打包时的版本元数据
```

- 手动交叉编译（默认纯 Go）：
```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dm-gateway-linux cmd/gateway/main.go
```

- 若必须启用 CGO（需要本地库）：
```bash
# 在 Kylin/CentOS 上安装 gcc 等工具链后构建
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -o dm-gateway-linux-cgo cmd/gateway/main.go
# 并将厂商提供的 .so 放到合适位置，并设置 LD_LIBRARY_PATH
```

## 10. 附录：API 概览

- 所有接口需 `X-API-Key`
- `POST /health`：健康检查
- `POST /db`：统一 SQL（SELECT/INSERT/UPDATE/DELETE/DDL）
- `POST /init`：初始化（schema/data/full）

详细请求/响应示例见 `API.md`。
