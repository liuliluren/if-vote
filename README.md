# IF Voting App - 高并发投票系统

基于 **Go** + **gRPC** + **Redis** + **Kubernetes** 的在线投票系统。

## 架构

```
Browser ──HTTP──▶ HTTPServer ──gRPC──▶ gRPCServer ──Lua──▶ Redis
   ▲                  │                                      │
   └──────────── SSE 实时推送 ─────────── Redis Pub/Sub ◀─────┘
```

- **HTTPServer**（3 Pods）：HTTP 网关，接收前端请求，通过 gRPC 调用 gRPCServer
- **gRPCServer**（3 Pods）：业务处理，通过 Redis Lua 脚本原子操作数据
- **Redis**：存储投票状态，通过 Pub/Sub 广播变更
- **SSE 推送**：HTTPServer 订阅 Redis Pub/Sub，将结果实时推送给浏览器

## 快速启动

```bash
# Docker Compose 一键启动
make docker-up

# 访问 http://localhost:8080
```

## 项目结构

```
if-voting-app-main/
├── cmd/
│   ├── httpserver/       # HTTP 服务入口（无状态，接收前端请求）
│   └── grpcserver/       # gRPC 服务入口（处理数据读写）
├── internal/
│   ├── api/              # HTTP handler + gRPC service + Fallback handler
│   ├── config/           # 配置管理（环境变量驱动）
│   ├── middleware/       # HTTP 中间件（CORS、Metrics、Logging）
│   └── model/            # 数据模型定义
├── pkg/
│   ├── metrics/          # Prometheus 指标定义
│   ├── proto/            # gRPC protobuf 定义
│   └── redisutil/        # Redis 客户端 + Lua 原子脚本
├── web/                  # 前端静态文件（HTML/CSS/JS）
├── build/                # Dockerfile
├── deploy/               # 部署配置
│   ├── k8s/              # Kubernetes YAML
│   └── local/            # Prometheus/Grafana 本地配置
├── docs/                 # 文档
├── Makefile              # 构建/部署/测试
└── docker-compose.yml    # 本地 Docker Compose
```

## API

| Method | Path | 说明 |
|--------|------|------|
| GET | / | Web UI |
| GET | /login | 登录页 |
| GET | /api/health | 健康检查 |
| GET | /api/topics | 话题列表 |
| POST | /api/vote | 投票（Header: X-User-ID, X-Request-ID） |
| GET | /api/results | 投票结果 |
| GET | /api/results/stream | SSE 实时推送 |
| POST | /api/cancel-vote | 取消投票 |
| GET | /api/user/vote | 用户投票状态 |

## 并发控制

使用 **Redis Lua 脚本** 实现原子操作：

- **CastVote**：幂等性检查 → 读取当前投票 → 改票则原子增减 → 递增版本号 → 标记已处理
- **CancelVote**：幂等性检查 → 读取当前投票 → 减少计数 → 清除记录 → 递增版本号

Lua 脚本在 Redis 单线程中执行，保证原子性。`X-Request-ID` 实现幂等性，相同 ID 不重复处理。

## 部署

```bash
# Kind 本地集群一键部署（首次）
make kind-bootstrap

# 代码变更后重新部署
make kind-deploy

# 清理
make kind-destroy
```

## 测试

```bash
make test        # 运行测试
make test-cover  # 测试 + 覆盖率
```

## 可观测性

- Prometheus 指标：`GET /metrics`（端口 9090）
- Grafana：http://localhost:3000（admin/admin）
