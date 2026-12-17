---
description: 从旧版 HTTP/L4 规则体系升级到统一服务中心的完整指南：破坏性变更、一次性自动迁移、旧 API 映射表、远程 Agent 升级与版本门控、备份 v1 导入、Prometheus 标签改名与回滚恢复步骤。
---

# 服务中心升级与迁移指南

本次发布把原本分散的「HTTP 规则」「L4 规则」与「接入服务（Access Services）」合并为唯一的 **服务中心（Services）**。这是一个**包含破坏性变更的大版本升级**，同时确保升级前后节点的实际转发行为完全等价、既有规则 ID 与历史流量/策略/审计记录平滑延续。

升级前请花 5 分钟通读本页。

## 破坏性变更一览

| 变更领域 | 变更内容 | 影响与应对 |
| --- | --- | --- |
| **数据模型** | 新建 `services` 表作为唯一配置事实，保留原规则数字 ID；迁移完成后自动删除 `rules`、`l4_rules`、`access_services`、`access_service_operations` 四张旧表 | 控制面首次启动时自动先备份、再单事务转换与等价自检、最后删表；见下方 [自动迁移机制](#一次性自动数据迁移) |
| **控制面 API** | 删除全部旧规则与旧服务动作路由，统一改为 `/api/services` | 外部脚本或自动化集成需按下方 [新旧 API 映射表](#已删除的旧-api-与新旧映射表) 调整 |
| **Agent 同步协议 v2** | Snapshot 升级为 `schema_version: 2`（`services[]` 替代旧规则字段）；远程节点必须上报能力 `service_snapshot_v2` | 未升级的远程节点会被标记 `config_blocked="needs_upgrade"`，**继续运行最后已生效配置**但不接收新变更；升级 Agent 后立即解除 |
| **备份格式 v2** | 新导出备份采用 `package_version: 2`（`services.json`）；导入与预览同时兼容 v1 与 v2 | 旧备份（v1）可直接在 **设置 → 数据管理** 导入并自动转换 |
| **Prometheus 与访问日志** | 业务指标标签与访问日志字段由 `rule_id` 改名为 `service_id`（数值不变） | 更新 Grafana 仪表盘、告警 PromQL 规则与日志查询脚本 |
| **面板导航与 UI** | 移除旧的「流量管理 → HTTP / L4 规则」菜单，统一为「服务」；Relay 监听器、出口 Profile 与内部 PKI 归入 **高级** 分组 | 旧书签 `/rules` 和 `/l4` 会自动重定向到 `/services?kind=web` 和 `/services?kind=port` |

## 一次性自动数据迁移

控制面升级后首次启动时，会在数据库 Schema 初始化后自动执行受 `migration.service_center.v1` 标记保护的一次性迁移：

1. **迁移前强制自动备份（先备份，再迁移）**：
   - 逻辑备份：`data/backups/pre-service-center-<时间戳>.tar.gz`（v1 格式，可在任意版本导入）。
   - SQLite 额外生成物理快照：`VACUUM INTO data/backups/pre-service-center-<时间戳>.db`。
   - **任一备份失败都会立即中止迁移并拒绝启动**，原数据库保持完全不变。
2. **单事务转换与合并**：
   - 每条独立 HTTP / L4 规则转为同 ID、同节点的 `web` / `port` 服务，原有所有高级选项一一保留。
   - 原由 Access Service 管理的规则自动合并其名称、服务侧节点、路径模式、探测与专用监听器归属（`relay_listeners.managed_by_service_id`）；进行中的切流也会一并迁入。
   - 迁移不会把既有规则改成 `auto` 路径模式，确保直连与 Relay 行为与升级前一致。
   - 历史流量表中的 `http_rule` / `l4_rule` 作用域改写为 `service`（`scope_id` 保持不变）。
   - 若遇到极少数无法直接映射的旧字段，原值完整保存在 `options.legacy_unmapped` 并写入报告，绝不静默丢弃。
3. **下发投影等价自检**：
   - 在提交事务前，控制面会按每个 Agent 对比迁移前后的运行期编译投影；**发现任何差异都会整体回滚事务并报错退出**，输出备份路径。
4. **写入标记、报告与可重入删表**：
   - 事务提交后写入 `migration.service_center.v1` 与 JSON 报告 `migration.service_center.v1.report`（可在 **设置 → 数据管理** 查看成功数、合并情况与未映射项）。
   - 旧表删除在标记提交后独立执行且可重入：若进程在删表前中断，重启会自动完成剩余清理；重复启动绝不会重复迁移。

## 已删除的旧 API 与新旧映射表

以下旧路径（含 `/api` 与 `/panel-api` 两种前缀）已彻底移除并返回 `404`：

| 已删除旧接口 | 新服务中心接口 | 说明 |
| --- | --- | --- |
| `GET /api/http-rules`、`GET /api/agents/{id}/rules`、`GET /api/rules` | `GET /api/services?kind=web&agent_id={id}` | 按类型与节点筛选网站服务 |
| `GET /api/l4-rules`、`GET /api/agents/{id}/l4-rules` | `GET /api/services?kind=port&agent_id={id}` | 按类型与节点筛选端口服务 |
| `POST /api/agents/{id}/rules`、`POST /api/rules` | `POST /api/services`（`kind: "web"`） | 创建网站服务（返回 202 revision 信封） |
| `POST /api/agents/{id}/l4-rules` | `POST /api/services`（`kind: "port"`） | 创建端口服务（返回 202 revision 信封） |
| `PUT/DELETE /api/agents/{id}/rules/{ruleId}`、`.../l4-rules/{ruleId}` | `PUT/PATCH/DELETE /api/services/{id}` | 服务 ID 直接沿用原规则 ID |
| `POST /api/services/{id}/corrections` | `PUT /api/services/{id}` + `POST /api/services/{id}/retry` | 原地修改并重试下发 |
| `POST /api/services/{id}/client-confirmation` | `PATCH /api/services/{id}`（传 `client_check` 字段） | 仅记录用户客户端确认，不创建 revision |
| `POST /api/services/{id}/retire` | `POST /api/services/{id}/cutover/complete` | 仅 `parallel` 平滑切换需要手动完成；默认 `replace` 自动完成 |
| `POST /api/services/{id}/abandon` | `POST /api/services/{id}/cutover/cancel` | 撤销 `parallel` 平滑切换 |
| `GET /api/agents/{id}/access-logs?rule_id=...` | `GET /api/agents/{id}/access-logs?service_id=...` | 参数名由 `rule_id` 改为 `service_id` |
| `POST /api/plugins/{id}/publish` / `unpublish`（体字段 `rule_id`） | `POST /api/plugins/{id}/publish` / `unpublish`（体字段 `service_id`） | 将 `http.backend-provider` 插件实例发布/取消发布为网站服务时改用 `service_id`（`rule_id` 仅保留作弃用别名） |

完整新接口文档见 [服务与控制面 API 参考](../reference/api.md)。

## 远程 Agent 升级与版本门控

内置 `local` Agent 随控制面镜像同步升级，无需手动操作。

对于**远程 Agent**：

- 新版控制面要求远程节点上报 `service_snapshot_v2` 能力。
- 尚未升级的旧版远程 Agent 接入控制面后：
  - 节点列表、节点详情和涉及该节点的服务详情会显示 **需升级（`config_blocked: "needs_upgrade"` / `blocked`）**；
  - 控制面不会向该节点生成新的 desired revision，心跳返回 `has_update: false`，**节点继续运行最后已生效的配置，不会清空现有转发**；
  - 节点在服务中心保存的新变更会暂存，待节点升级完成并上报 `service_snapshot_v2` 后立即自动同步生效。

### 升级远程 Agent 的方式

1. **通过控制面版本策略自动热升级（Linux amd64 / arm64 推荐）**：
   - 版本门控期间，版本策略与升级包下发照常工作；按 [独立 Agent 热升级](./agent-hot-upgrade.md) 推送新版本即可无感完成升级并自动解除门控。
2. **Linux 手动 / 修复升级（推荐命令）**：
   ```bash
   curl -fsSL https://<面板地址>/panel-api/public/join-agent.sh | sudo sh -s -- repair-systemd
   ```
3. **macOS / Windows 二进制替换升级**：
   - 从控制面公共资源端点 `/panel-api/public/agent-assets/` 下载对应平台的最新二进制及 `.manifest.json`（校验 SHA-256），替换原 `nre-agent` / `nre-agent.exe` 并重启 launchd / Windows 服务或计划任务。
   - 详见 [节点管理（Agent）](../guides/agents.md#升级远程-agent)。

## 旧备份（v1）导入

- 新版 **设置 → 数据管理** 导出的备份包为 **v2**（`package_version: 2`，包含 `services.json` 与带 `managed_by_service_id` 的监听器）。
- 导入与预览同时接受 **v1**（升级前导出的备份）与 **v2**；导入 v1 时会自动调用与启动迁移相同的转换逻辑，保留 ID 重映射与冲突跳过规则，并在导入报告中新增 **转换项** 与 **无法转换项** 两节。
- 损坏的备份包或未知版本会被拒绝，且不会改动当前数据。详情见 [备份与恢复](./backup-restore.md)。

## Prometheus 指标与访问日志字段改名

以下业务指标的 `rule_id` 标签均已改名为 `service_id`（数值与原规则 ID 一致）：

- `nre_http_requests_total`
- `nre_http_active_requests`
- `nre_http_request_duration_seconds`（含 `_bucket` / `_sum` / `_count`）
- `nre_l4_active_connections`
- `nre_l4_connections_total`

PromQL 迁移示例：

```text
# 升级前
sum by (agent_id, rule_id) (rate(nre_http_requests_total[5m]))

# 升级后
sum by (agent_id, service_id) (rate(nre_http_requests_total[5m]))
```

Agent 输出的 JSON 访问日志同样使用 `service_id` 字段，日志中心查询参数同步改为 `service_id`。

## 失败排查与回滚恢复步骤

### 情况 A：升级启动时迁移失败

因为迁移在单事务中执行且配有投影自检，失败时数据库仍处于迁移前的完整状态，日志会明确打印失败阶段与备份路径：

1. 查看容器日志定位原因（例如磁盘空间不足导致备份失败、数据库连接中断或异常数据）。
2. 如需退回旧版镜像：直接把 `docker-compose.yaml` 镜像标签切回升级前版本并启动即可（因为失败事务已回滚，原数据库未被修改）。

### 情况 B：迁移已成功，但希望整体回滚到升级前版本

1. 停止新版本控制面容器：
   ```bash
   docker compose down
   ```
2. 切回升级前的旧版本控制面镜像标签。
3. **SQLite 部署**：将迁移前自动生成的数据库快照覆盖回 `data/panel.db`（建议先备份当前 `panel.db`）：
   ```bash
   mv ./data/panel.db ./data/panel.db.after-upgrade
   cp ./data/backups/pre-service-center-<时间戳>.db ./data/panel.db
   ```
4. **PostgreSQL / MySQL 部署**：使用升级前手工创建的 `pg_dump` / `mysqldump` 恢复数据库，或启动旧版本空库后在 **设置 → 数据管理** 导入 `data/backups/pre-service-center-<时间戳>.tar.gz`（v1 逻辑备份）。
5. 启动旧版控制面并核对运行状态：
   ```bash
   docker compose up -d
   ```
