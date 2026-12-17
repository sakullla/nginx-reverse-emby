---
description: 使用节点 HTTP/L4 访问日志、全局控制面审计日志、Agent 运行日志与 Prometheus 业务指标（含只读 NRE_METRICS_TOKEN）观测代理与节点运行状态。
---

# 日志与 Prometheus 监控

Nginx-Reverse-Emby 提供三类互不干扰的日志视图与标准 Prometheus 业务指标端点，既满足日常排障与安全审计，又避免在控制面 SQLite 中无限堆积高频访问日志。

## 1. HTTP / L4 访问日志（Agent 本地有界存储 + 按需拉取）

访问日志由每个 Agent 在本地以**内存环形缓冲 + 磁盘轮转归档**的方式有界保存，绝不写入控制面数据库；当你在面板 **观测 → 日志 → 访问日志**（或任意服务的 **详情 → 日志** 标签）查询时，控制面通过双向任务通道实时向目标节点拉取（支持嵌入式 `local` 节点与所有在线远程节点）。日志行直接显示**服务名称**并可点击跳转到服务详情。

### 默认容量与敏感字段脱敏

- **内存缓冲**：最近 `2000` 条记录；
- **本地磁盘限制**：单活动文件上限 `4 MiB`，总大小上限 `16 MiB`（最多保留 `3` 个归档文件），最长保留 `7` 天，并具备 `64 MiB` 磁盘剩余空间保护；
- **自动脱敏**：敏感认证头、令牌与查询参数在落盘与返回前自动脱敏；
- **全局与单服务开关**：
  - 节点全局默认由环境变量 `NRE_ACCESS_LOG_ENABLED` 控制（默认 `true`）；
  - 每个网站服务与端口服务都提供独立的 `access_log_enabled` 覆盖开关（留空继承节点默认，可对高流量流媒体或敏感服务按需关闭）。

### 查询 API 与过滤条件

```text
GET /api/agents/{agentID}/access-logs?protocol=&service_id=&status=&status_class=&q=&since=&until=&limit=200
```

| 参数 | 说明 |
| --- | --- |
| `protocol` | 按协议过滤（`http`、`tcp`、`udp` 等） |
| `service_id` | 按指定服务 ID 过滤（迁移后与原规则 ID 数值一致） |
| `status` / `status_class` | 精确 HTTP 状态码（`100`–`599`）或分类（`2xx`、`3xx`、`4xx`、`5xx`） |
| `q` | 关键字搜索（域名、路径、客户端 IP、上游地址等） |
| `since` / `until` | RFC3339 / RFC3339Nano 时间范围 |
| `limit` | 返回条数（默认 `200`，最大 `1000`） |

若节点当前离线或任务通道未连接，接口会返回明确的 `agent_offline` 状态（HTTP `503`），不影响控制面其他页面使用。

## 2. Agent 进程运行日志

在 **观测 → 日志 → 运行日志** 或 **节点 → 节点详情 → 运行日志** 中可直接查看任意在线 Agent（包括 `local` 节点）最近的进程日志，排查证书签发、Relay 握手、服务加载或插件启动问题，无需 SSH 登录目标机器。

查询端点：

```text
GET /api/agents/{agentID}/logs?level=&q=&since=&until=&limit=200
```

支持按日志级别（`level`）、关键字（`q`）与时间范围过滤。

## 3. 控制面全局操作审计日志

控制面中间件会自动记录对服务（`service.*`）、证书、节点、告警渠道、插件、密钥等资源的 CRUD 变更与安全鉴权事件，所有敏感请求体字段均自动脱敏。升级前的历史 `http_rule` / `l4_rule` 审计记录在界面中会自动解析为同 ID 的服务链接。

在 **观测 → 日志 → 审计日志**（或调用 `GET /api/audit-logs` / `GET /api/access/audit-events`）中可按操作人、动作、目标资源类型、结果状态与时间区间进行分页筛选，用于团队协作追溯与合规核查。

## 4. Prometheus 业务指标与只读 `NRE_METRICS_TOKEN`

控制面在 `GET /api/metrics`（同时支持 `/panel-api/metrics`）以标准 Prometheus 文本格式（`text/plain; version=0.0.4`）暴露控制面运行指标、嵌入式 `local` 节点实时指标，以及所有远程节点随心跳上报的业务指标快照（超过 2 分钟未更新的远程节点会自动将其活跃连接/活跃请求归零，避免产生陈旧高水位假象）。

### 核心业务指标列表

| 指标名 | 类型 | 标签 | 说明 |
| --- | --- | --- | --- |
| `nre_http_requests_total` | `counter` | `agent_id`, `service_id`, `status_class` | 按节点、服务与状态码分类（`2xx`/`3xx`/`4xx`/`5xx`/`other`）统计的 HTTP 请求总数 |
| `nre_http_active_requests` | `gauge` | `agent_id`, `service_id` | 当前处理中的 HTTP 并发请求数 |
| `nre_http_request_duration_seconds` | `histogram` | `agent_id`, `service_id`, `le` | HTTP 代理请求耗时直方图（秒），默认桶：`0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10` |
| `nre_l4_active_connections` | `gauge` | `agent_id`, `service_id`, `protocol` | 当前活跃 L4 TCP 连接或 UDP 会话数（`protocol`：`tcp`/`udp`/`tls_sni`/`proxy`） |
| `nre_l4_connections_total` | `counter` | `agent_id`, `service_id`, `protocol`, `outcome` | 已结束的 L4 连接/会话总数（`outcome`：`ok`/`error`/`denied`/`blocked`） |

::: info 标签改名说明
自服务中心重构起，上述业务指标标签已统一使用 `service_id`（数值与原规则 ID 一致）。如需更新现有 Grafana 看板或告警规则，请参考 [服务中心升级与迁移指南](../operations/upgrade-service-center.md#prometheus-指标与访问日志字段改名)。
:::

### 配置最小权限只读抓取令牌

**强烈建议**为 Prometheus 配置独立的只读令牌，不要把高权限的 `API_TOKEN` 写入监控系统配置：

- **方式 A（环境变量）**：在控制面设置 `NRE_METRICS_TOKEN=<随机 32+ 位字符串>`；
- **方式 B（Secret Vault）**：在面板密钥库创建名称为 `system.metrics_token`（或 `metrics_token`，或 purpose 为 `metrics_scrape`）的密钥，控制面按密钥版本缓存摘要，无需重启。

抓取时通过 `Authorization: Bearer <token>` 或 `X-Metrics-Token: <token>` 传递。**该令牌仅在 `GET` / `HEAD` `/api/metrics` 与 `/panel-api/metrics` 有效，在所有其他管理 API 上会被严格拒绝。**

### `prometheus.yml` 抓取示例

```yaml
scrape_configs:
  - job_name: nre
    scheme: https
    metrics_path: /api/metrics
    scrape_interval: 15s
    authorization:
      type: Bearer
      credentials: "<your-NRE_METRICS_TOKEN>"
    static_configs:
      - targets: ["panel.example.com"]
```

使用 `curl` 快速验证：

```bash
curl -fsS -H "Authorization: Bearer <your-NRE_METRICS_TOKEN>" \
  https://panel.example.com/api/metrics | grep "^nre_"
```
