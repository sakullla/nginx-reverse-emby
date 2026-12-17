---
description: Nginx-Reverse-Emby 控制面与服务中心 REST API 参考：/api/services 全端点、干跑预览、202 revision 信封、幂等重放、批量操作、诊断以及关联模块接口。
---

# 服务与控制面 API 参考

控制面同时在 `/api` 和 `/panel-api` 两个等价前缀下暴露全部管理接口（下文统一以 `/api` 示例）。

## 认证、幂等与通用约定

- **认证方式**：通过请求头 `X-Panel-Token: <panel-token>`（或会话 `Authorization: Bearer <session>`）访问管理 API；Prometheus 指标端点 `/api/metrics` 额外支持只读 `NRE_METRICS_TOKEN`。
- **202 Revision 信封**：改变运行期配置的服务写操作（创建、更新、启用/停用、删除、重试、入口切换）返回 `202 Accepted` 及 `Location: /api/operations/{operation_id}`，同时附带 `service`、`operation_id`、`desired_revision`、`apply_status`、`agents` 与可选 `service_operation`、`plan`、`warnings`。
- **仅改元数据不产生 Revision**：通过 `PATCH /api/services/{id}` 仅更新 `name`、`tags` 或 `client_check` 时直接返回 `200 OK`，不会创建 revision。
- **幂等键（`Idempotency-Key`）**：所有写接口支持可选 `Idempotency-Key`（≤256 字节）；相同 key 与等价请求重放原响应并附带 `Idempotency-Replayed: true`，同 key 配不同载荷返回 `409 Conflict`。
- **校验与冲突错误**：
  - 字段校验失败返回 `400 Bad Request`，响应包含 `code: "validation_failed"` 和 `fields: [{field, code, message}]`。
  - 入口域名/端口/SNI 冲突返回 `409 Conflict`，响应包含 `code: "service_conflict"` 及冲突 `fields`。
- **审计与授权**：`requestResource` 使用资源类型 `service`（数字 ID），审计动作统一记录为 `service.create`、`service.update`、`service.delete`、`service.retry`、`service.diagnose`、`service.cutover`、`service.batch`。

::: tip 旧版规则 API 已删除
旧版规则类与旧服务动作端点均已移除并返回 `404`。如果你正在迁移外部脚本，请查阅 [服务中心升级与迁移指南 — 已删除接口与映射表](../operations/upgrade-service-center.md#已删除的旧-api-与新旧映射表)。
:::

## 服务中心端点（`/api/services`）

| 方法与路径 | 状态码 | 说明 |
| --- | --- | --- |
| `GET /api/services` | `200` | 分页列出服务，返回 `services`、`total`、`page`、`page_size`、`counts: {all, web, port}` |
| `POST /api/services/preview` | `200` | 干跑试算（不落库）；传 `?id=<service_id>` 可预览更新；返回 `valid`、`errors`、`plan` |
| `POST /api/services` | `202` / `201` | 创建网站服务或端口服务 |
| `GET /api/services/{id}` | `200` | 获取单个服务详情（含 `status`、`path`、`nodes`、`checks`、`certificate`、`cutover`、`deletion`、`client_check`） |
| `PUT /api/services/{id}` | `202` / `200` | 完整替换服务定义（跨节点入口变更按 `cutover_mode` 处理） |
| `PATCH /api/services/{id}` | `200` / `202` | 局部更新 `name`、`tags`、`enabled` 或 `client_check` |
| `DELETE /api/services/{id}` | `202` / `200` | 删除服务，保留共享资源并跟踪各节点移除进度 |
| `POST /api/services/{id}/retry` | `202` / `200` | 重新探测并重新下发失败或待生效的服务配置 |
| `POST /api/services/{id}/diagnose` | `202` | 向入口节点派发诊断任务（支持网站服务和 TCP 端口服务），返回 `task_id` 与 `task` |
| `POST /api/services/{id}/cutover/complete` | `202` / `200` | 完成 `parallel` 平滑切换并移除旧入口 |
| `POST /api/services/{id}/cutover/cancel` | `202` / `200` | 取消 `parallel` 平滑切换并撤销新入口 |
| `POST /api/services/batch` | `200` | 批量执行 `enable` / `disable` / `delete` |

### 1. 列出服务（`GET /api/services`）

支持查询参数：

| 参数 | 说明 |
| --- | --- |
| `kind` | `web` 或 `port`（留空返回全部） |
| `agent_id` | 按关联节点（入口或服务侧）筛选 |
| `status` | `active` / `pending` / `degraded` / `failed` / `disabled` / `blocked` / `deleting` |
| `tag` | 按标签精确筛选 |
| `q` | 关键字搜索（服务名、域名、端口、后端或 ID） |
| `page` / `page_size` | 分页页码与每页条数 |
| `sort` | 排序字段（可选 `-` 前缀表示降序：`id`、`-id`、`name`、`-name`、`updated_at`、`-updated_at`、`status`、`-status`；默认按 `id` 升序） |

### 2. 干跑预览（`POST /api/services/preview`）

供向导确认页或自动化脚本在写入前检查字段错误、路径决策、监听器复用/新建和证书计划，**不会修改数据库或创建任何资源**：

```bash
curl -sS -X POST http://127.0.0.1:8080/api/services/preview \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  --data '{
    "kind": "web",
    "name": "Emby",
    "entry_agent_id": "local",
    "entry": {
      "frontend_url": "https://emby.example.com",
      "redirect_http_to_https": true,
      "redirect_http_status": 301
    },
    "backends": [{ "url": "http://127.0.0.1:8096" }],
    "routing": { "path_mode": "auto" }
  }'
```

返回体中 `preview` 包含 `valid`、`errors` 与 `plan`（`plan.path`、`plan.listener`、`plan.certificate`、`plan.cutover`、`plan.probes`、`plan.warnings`）。

### 3. 创建网站服务（`POST /api/services`）

```bash
curl -i -X POST http://127.0.0.1:8080/api/services \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: web-emby-001' \
  --data '{
    "kind": "web",
    "name": "Emby",
    "entry_agent_id": "local",
    "enabled": true,
    "tags": ["media"],
    "entry": {
      "frontend_url": "https://emby.example.com",
      "redirect_http_to_https": true,
      "redirect_http_status": 301
    },
    "backends": [{ "url": "http://127.0.0.1:8096" }],
    "load_balancing": { "strategy": "adaptive" },
    "routing": { "path_mode": "auto" },
    "options": {
      "pass_proxy_headers": false,
      "proxy_redirect": true
    }
  }'
```

### 4. 创建端口服务（`POST /api/services`）

```bash
curl -i -X POST http://127.0.0.1:8080/api/services \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: port-mc-001' \
  --data '{
    "kind": "port",
    "name": "Minecraft",
    "entry_agent_id": "local",
    "enabled": true,
    "entry": {
      "protocol": "tcp",
      "listen_mode": "tcp",
      "listen_host": "0.0.0.0",
      "listen_port": 25565
    },
    "backends": [{ "host": "127.0.0.1", "port": 25565 }],
    "load_balancing": { "strategy": "adaptive" },
    "routing": { "path_mode": "auto" }
  }'
```

### 5. 局部更新与客户端确认（`PATCH /api/services/{id}`）

记录你在外部客户端验证可访问的结果（不产生新 revision）：

```bash
curl -sS -X PATCH http://127.0.0.1:8080/api/services/12 \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  --data '{
    "client_check": {
      "confirmed": true,
      "note": "Verified from home browser over HTTPS"
    }
  }'
```

### 6. 批量操作（`POST /api/services/batch`）

```bash
curl -sS -X POST http://127.0.0.1:8080/api/services/batch \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  --data '{"action":"disable","ids":[12,15]}'
```

`action` 支持 `enable`、`disable`、`delete`。返回 `batch.items` 逐项列出每条服务的 `ok`、更新后的 `service`、`operation` 或错误。

## 关联模块常用 API

| 模块 | 主要端点 | 服务中心变更要点 |
| --- | --- | --- |
| **节点（Agents）** | `GET /api/agents`、`GET/PUT/DELETE /api/agents/{id}`、`POST /api/agents/{id}/apply` | 摘要字段改为 `services_count: {web, port}`；未上报 `service_snapshot_v2` 的远程节点带有 `config_blocked: "needs_upgrade"` |
| **访问与运行日志** | `GET /api/agents/{id}/access-logs?service_id=...`、`GET /api/agents/{id}/logs`、`GET /api/audit-logs` | 访问日志筛选参数与输出字段均为 `service_id` |
| **流量与配额** | `GET /api/traffic-overview`、`GET /api/traffic-aggregate`、`GET /api/agents/{id}/traffic-trend` | 流量作用域改为 `service`（服务删除自动级联清理） |
| **Relay 监听器（高级）** | `GET /api/relay-listeners`、`POST /api/agents/{id}/relay-listeners`、`PUT/DELETE /api/agents/{id}/relay-listeners/{listenerId}` | 监听器携带 `managed_by_service_id`；禁用或删除仍被服务引用的监听器会拒绝并列出服务名 |
| **出口 Profile（高级）** | `GET/POST /api/egress-profiles`、`GET/PUT/DELETE /api/egress-profiles/{id}` | 被网站/端口服务通过 `egress_profile_id` 引用 |
| **证书与内部 PKI** | `GET/POST /api/certificates`、`POST /api/certificates/{id}/issue`、`/api/pki/*` | 证书使用关系列出引用该证书的服务 |
| **插件发布与策略** | `POST /api/plugins/{id}/publish`、`POST /api/plugins/{id}/unpublish`、`POST /api/plugins/{id}/configure` | `publish` / `unpublish` 将 `http.backend-provider` 插件实例发布为网站服务（`frontend_url`、`targets`、`policy_chains`、可选 `service_id`）或取消发布（`service_id`）；策略插件通过 `configure`（`bindings`）或服务 `policy_ref` 绑定到 `service_id` |
| **备份与导入（v2）** | `GET /api/system/backup/export`、`POST /api/system/backup/import/preview`、`POST /api/system/backup/import`、`GET /api/system/backup/counts` | 导出为 v2（`services.json`，支持可选 `?include=...`）；预览与导入同时兼容 v1 和 v2 并输出转换报告 |
| **操作与 Revision** | `GET /api/operations/{id}`、`GET /api/agents/{id}/revisions/{rev}`、`GET /api/revision-events` | 详见 [Agent 同步协议与 Revision](./agent-revisions.md) |
| **Prometheus 指标** | `GET /api/metrics`（支持只读 `NRE_METRICS_TOKEN`） | 业务指标标签统一为 `service_id`，详见 [日志与 Prometheus 监控](../guides/observability.md) |
