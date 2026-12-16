---
description: 使用统一服务（Services）以业务为中心编排入口域名、连通性探测、自动直连或 Relay 切换与旧入口安全退役。
---

# 统一服务（Services）

**统一服务（Services）** 面向「我想把一个后端服务安全发布到某个公网域名」的端到端场景，把原本分散在 HTTP 规则、Relay 监听器、证书状态、节点探测和流量统计之间的操作收敛为一个服务对象。

如果你习惯按节点分别管理底层的每条 HTTP 规则或 L4 规则，仍可继续使用 [HTTP / HTTPS 反向代理](./http-rules.md) 与 [L4 端口转发](./l4-rules.md)；当你希望减少多节点发布与迁移入口时的手工协调，**服务（Services）** 是更高层次的编排视图。

## 核心工作流

创建或编辑一条服务记录时，只需要声明几个核心事实：

| 字段 | 说明 |
| --- | --- |
| **服务名称 (`name`)** | 便于识别的业务名称 |
| **后端地址 (`backend_url`)** | 目标服务实际地址（带协议和端口） |
| **服务所在节点 (`service_agent_id`)** | 能直接访问该后端的节点（例如内网或源站侧 Agent） |
| **入口节点 (`entry_agent_id`)** | 对外承接用户访问的公网入口节点 |
| **入口域名 (`entry_url`)** | 用户访问的 HTTP/HTTPS 入口地址 |
| **Relay 监听端口 / 公网地址（可选）** | 当入口节点无法直连后端、需要经 Relay 中继时使用（`relay_listen_port`、`relay_public_host`） |

### 自动化编排与路径选择

1. **可达性探测（Probes）**：控制面通过任务通道向节点下发 `probe_backend_reachability` 探测任务，记录每个节点到目标后端的实际可达状态与 HTTP 状态码。
2. **直连 vs. Relay 路径 (`path.mode`)**：
   - 入口节点可直接访问后端 → `direct`
   - 入口节点无法直连，需要经由服务侧节点中继 → `relay`（自动协调所需 Relay 监听器与对应 HTTP 规则）
3. **证书与 HTTPS 状态 (`certificate` / `https_ready`)**：自动跟踪关联域名的证书状态、到期时间与错误信息，无需在证书页反复跳转核对。
4. **平滑入口切换（`switch_phase`）**：变更入口域名或入口节点时，服务会按阶段推进：
   - **准备新入口** → 创建待生效规则并下发对应节点；
   - **等待新入口生效** → 跟踪新入口规则、监听器与证书状态；
   - **客户端确认 (`client-confirmation`)** → 确认真实客户端已能通过新入口正常访问；
   - **退役旧入口 (`retire`)** → 安全停用旧入口并清理不再被引用的监听器，或通过 `abandon` 放弃切换。

## 常见操作与批量管理

服务列表页支持单条与**多选批量操作**：

- **修正配置 (`POST /api/services/{id}/corrections`)**：探测失败或参数填写有误时原地修正并重新推进；
- **重试推进 (`POST /api/services/{id}/retry`)**：节点恢复在线或 DNS 生效后重试未完成的下发/探测步骤；
- **客户端确认 (`POST /api/services/{id}/client-confirmation`)**：提交确认结果与备注，标志切换已通过人工验证；
- **退役旧入口 / 放弃切换 (`retire` / `abandon`)**：在入口变更完成后安全清理旧入口，或取消未完成的切换；
- **删除服务 (`DELETE /api/services/{id}`)**：跟踪各节点所需的生效 revision，明确列出已停止入口、已删除监听器和因仍被其他规则引用而保留的共享资源（`retained`）。

## 什么时候用 Services，什么时候直接用 HTTP / L4 规则？

| 场景 | 推荐方式 |
| --- | --- |
| 跨节点发布 Web 服务，自动决定直连或 Relay 并跟踪迁移退役 | **统一服务（Services）** |
| 精细配置单条 HTTP 规则（Basic Auth、CORS、自定义响应头、HTTP/3、WASM 策略） | [HTTP / HTTPS 反向代理](./http-rules.md) |
| 非 Web 端口转发、端口段映射或 TCP TLS SNI 透传 | [L4 端口转发与 SNI](./l4-rules.md) |
| 内网无公网 IP 的 TCP/UDP 反向穿透 | [`reverse-l4` 插件](./plugins.md#6-reverse-l4四层反向穿透) |
