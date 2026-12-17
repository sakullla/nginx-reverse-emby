---
description: Agent 同步协议 v2（Snapshot schema_version=2 与 service_snapshot_v2 版本门控）及配置异步生效（202 revision 信封、幂等、重试与回退）参考。
---

# Agent 同步协议与 Revision

配置写接口（`/api/services`、Relay 监听器、证书、出口 Profile、节点设置、版本策略与备份导入等）在静态校验和持久化成功后返回 `202 Accepted`。返回 202 表示配置已保存并创建了不可变 revision，不代表节点 runtime 已经完成生效。

面板请求使用 `X-Panel-Token`；远端 Agent 协议使用对应节点的 `X-Agent-Token`。`/panel-api` 与 `/api` 两个前缀完全等价。

## Snapshot v2 与版本门控

自服务中心重构起，Agent 同步快照升级为 **v2**：

- `schema_version: 2`
- `services: []ServiceEntry`（取代旧版 `rules` / `l4_rules` 字段）：每条 `ServiceEntry` 包含 `id`、`kind`（`"http"` | `"l4"`）、`revision`、`enabled`、`tags` 以及对应的 `http` 或 `l4` 规范体。
- `relay_listeners`、`egress_profiles`、`certificates` 等字段保持不变。
- `go-agent` 在入口处将 v2 `services[]` 投影为内部运行期结构，并向控制面上报能力 **`service_snapshot_v2`**；访问日志与 Prometheus 业务指标统一输出 `service_id`。

### 远程节点版本门控行为

控制面能力白名单包含 `service_snapshot_v2`。当远程 Agent 尚未上报该能力时：

1. 节点被标记为 `config_blocked = "needs_upgrade"`，关联服务状态显示 `blocked`（需升级）。
2. 控制面**不为该节点推进新的 `desired_revision`**，心跳响应 `has_update = false`，Agent 继续运行最后已应用的配置。
3. 版本策略与升级包下发不受门控阻断，节点仍可通过热升级或手工升级完成更新。
4. 节点升级并上报 `service_snapshot_v2` 后，门控自动解除并立即生成最新 revision。

内置 `local` Agent 随控制面同版本发布，直接运行进程内 Snapshot v2 投影，不受门控影响。

## 写入与 202 Revision 信封

建议所有可重试写请求携带不超过 256 字节的 `Idempotency-Key`：

```bash
curl -i -X POST http://127.0.0.1:8080/panel-api/services \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: service-create-20261217-01' \
  --data '{
    "kind": "web",
    "entry_agent_id": "local",
    "entry": { "frontend_url": "http://127.0.0.1:18080" },
    "backends": [{ "url": "http://127.0.0.1:8096" }],
    "routing": { "path_mode": "auto" }
  }'
```

典型响应：

```json
{
  "ok": true,
  "operation_id": "op-...",
  "agent_id": "local",
  "desired_revision": 42,
  "apply_status": "pending",
  "status_url": "/panel-api/operations/op-...",
  "no_op": false,
  "replayed": false,
  "agents": [
    {
      "agent_id": "local",
      "desired_revision": 42,
      "apply_status": "pending",
      "status_url": "/panel-api/agents/local/revisions/42",
      "snapshot_digest": "...",
      "no_op": false
    }
  ],
  "service": {}
}
```

- 响应头 `Location` 指向 `status_url`。
- 相同 `Idempotency-Key` 与等价请求返回原响应并设置 `Idempotency-Replayed: true`；同 key 配不同方法/路径/载荷返回 `409 Conflict`。
- 仅修改服务的 `name`、`tags` 或 `client_check`（`PATCH /api/services/{id}`）不产生新 revision，直接返回 `200 OK`。
- 静态校验、引用或冲突失败返回 4xx 且不创建 revision。保存后若节点 apply 失败，`desired_revision` 保留，旧的 last-known-good generation 继续服务。

## 查询状态与事件

```text
GET /panel-api/operations/{operation_id}
GET /panel-api/agents/{agent_id}/revisions/{revision}
GET /panel-api/revision-events?after={cursor}&limit={1..500}&operation_id={id}&agent_id={id}
```

- `apply_status`：`pending`、`applying`、`applied`、`failed`、`superseded`；跨节点部分失败时 operation 为 `degraded`。
- `drain_status`：`draining`、`drained`、`forced`。`applied + draining` 是正常状态（新连接已进入新 generation，旧会话正在排空）。
- 所有状态响应均设置 `Cache-Control: no-store`。

## 重试与回退

```text
POST /panel-api/agents/{agent_id}/revisions/{failed_revision}/retry
POST /panel-api/agents/{agent_id}/revisions/rollback
```

两者均支持 `Idempotency-Key` 并返回 202 信封。`retry` 仅重新调度失败 revision；`rollback` 将 last-known-good snapshot 复制成新的最高 `desired_revision`，不改写历史。服务层也可直接调用 `POST /api/services/{id}/retry`。

## 远端 Agent 拉取与上报协议

```text
POST /panel-api/agent-revisions/pull
POST /panel-api/agent-revisions/{revision}/start
POST /panel-api/agent-revisions/{revision}/report
```

`pull` 返回最高可执行 `desired_revision`、不可变 Snapshot v2、digest、目标 version 以及绑定 `agent_id/revision/retry_cycle/attempt/lease_id` 的 lease。Agent 完成 prepare 后通过 `start` 上报 generation ID，随后按单调状态上报 `applied` / `failed` / `drained` / `forced`。

## Revision 保留策略（Retention）

控制面启动后立即运行一次 retention 并每 24 小时重跑：每个节点保留最近 30 天且最多 500 个 revision，并永久固定当前 desired/applied、last-known-good 以及 active/draining generation 引用；`Idempotency-Key` 记录保留 24 小时。
