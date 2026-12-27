---
description: 配置 Secret Vault 加密的告警通知中心（Webhook、Telegram、SMTP、Bark），实时感知节点离线、流量超额、证书临期与 PKI 告警。
---

# 告警通知中心

在 **通知 → 投递记录** 查看发送结果、重试失败通知，或打开受影响的服务排查。在 **设置 → 告警通知** 管理渠道和订阅事件。

## 用 Telegram 接收告警

1. 向 `@BotFather` 发送 `/newbot` 创建机器人。在 **设置 → Telegram Bot** 添加机器人，粘贴 Token，验证后保存。
2. 打开机器人的 **会话与权限**，生成配对码。在目标私聊或群组中向机器人发送完整的 `/bind` 指令。
3. 回面板核对申请人和会话，选择权限后批准。群组可指定运维成员，其他成员只读。重新配对时，未指定新资源范围会沿用已有范围。
4. 在 **设置 → 告警通知** 添加 Telegram 渠道，选择托管机器人和已绑定会话。启用消息操作按钮后，可从告警直接查看相关服务或节点列表。
5. 发送测试通知，到目标会话核对是否收到。未收到时在 **通知 → 投递记录** 查看原因。重试失败记录会再次实际发送消息。

发送 `/status` 看总览，`/services 关键词` 查找服务，`/nodes` 查看节点上报的运行版本和同步状态，`/certs` 查看到期时间，`/alerts` 筛选失败记录。消息中的时间跟随面板时区 `NRE_TIMEZONE`。

`/mute` 会暂停**所有渠道**的推送，期间仍记录告警。管理员可用 `/mcp` 查看客户端和审计。服务变更、全局静默和紧急撤销均需原发起人在 60 秒内确认。

## 支持的通知渠道（4 类）

所有渠道的敏感凭据（签名密钥、Bearer Token、Bot Token、SMTP 密码、Bark Device Key）在保存时都会加密写入宿主 **Secret Vault**，数据库与 API 响应中仅保留脱敏后的 `has_secret` 与 `secret_fields` 字段名列表，绝不回显明文。更新渠道时若未传入新密钥，会自动保留 Vault 中已有密钥。

| 渠道类型 (`type`) | 非敏感配置 (`config`) | Vault 密钥 (`secrets`) | 安全与说明 |
| --- | --- | --- | --- |
| **`webhook`** | `url`（必填）、`method`（`POST` 或 `PUT`，默认 `POST`）、`headers`（可选自定义头，禁止手填 `Authorization`） | `secret`（可选签名密钥）、`bearer_token`（可选 `Authorization: Bearer` 令牌） | 内置 SSRF 防护，拒绝私网/回环/链路本地/CGNAT/元数据地址及恶意重定向（最多 3 次安全跳转） |
| **`telegram`** | `chat_id`，托管模式填 `bot_id`，话题可填 `message_thread_id` | 独立模式需 `bot_token` | 消息操作按钮需要托管机器人和已授权会话 |
| **`smtp`** | `host`、`port`、`username`、`from`、`to`（收件人列表）、`use_tls`（隐式 TLS）、`starttls` | `password`（可选，按邮件服务器要求填写） | 支持标准 SMTP over TLS 与 STARTTLS |
| **`bark`** | `server_url`（可选，默认 `https://api.day.app`）、`group`（默认 `NRE`）、`sound`（可选铃声） | `device_key`（**必填**） | iOS / macOS Bark 推送，支持自建 Bark 服务端（需公网可达） |

## 订阅事件类型

每个渠道可独立勾选需要订阅的事件类型：

| 事件类型 (`event_type`) | 触发条件与巡检周期 |
| --- | --- |
| `node.offline` | Agent 节点失联进入离线状态（后台默认每 30 秒巡检一次） |
| `node.recovered` | 曾离线的 Agent 节点重新恢复在线 |
| `traffic.quota_warning` | 节点流量达到流量策略设置的预警阈值 |
| `traffic.quota_blocked` | 节点流量超出月度额度并触发超额阻断 |
| `traffic.quota_recovered` | 新计费周期开始或额度调整后，节点解除超额阻断 |
| `cert.expiring` | 托管公网证书剩余有效期进入 30 天窗口（后台默认每 6 小时巡检一次，单证书冷却 24 小时） |
| `cert.renewal_failed` | ACME 自动签发或续签任务失败 |
| `service.backend_unhealthy`、`service.backend_recovered` | 服务后端异常或恢复 |
| `mcp.service_changed` | MCP 客户端变更服务 |
| `mcp.client_rotated`、`mcp.client_revoked` | 客户端凭据轮换或撤销 |
| `pki.alert` | 内部 PKI 产生告警或告警级别升级（后台默认每 60 秒巡检一次） |

## 投递机制、冷却去重与历史记录

- **非阻塞异步队列**：告警事件进入有界异步队列（容量 256，2 个并发工作协程），绝不阻塞节点心跳、代理转发或证书主流程。
- **有界重试**：外部推送超时默认为 10 秒，失败时自动退避重试最多 2 次。
- **冷却去重 (`cooldown_seconds`)**：每个渠道可设置冷却时间（默认 `300` 秒，范围 `0`–`86400` 秒），结合事件 `dedup_key` 防止同一故障在短时间内刷屏。
- **一键测试与投递历史**：在面板点击渠道的 **测试发送** 会同步发送一条 `alert.test` 验证消息并即时返回结果；所有实际与测试投递都会记录到有界投递历史（含状态、尝试次数、错误信息与时间），方便排障。

## 控制面 API 速查

均需面板管理权限（前缀支持 `/api` 与 `/panel-api`）：

- `GET /api/alerts/channels` — 列出所有已配置渠道（脱敏）
- `POST /api/alerts/channels` — 创建告警渠道并加密写入 Vault 密钥
- `GET / PUT / DELETE /api/alerts/channels/{id}` — 查看、更新或删除渠道
- `POST /api/alerts/channels/{id}/test` — 同步发送测试告警
- `GET /api/alerts/deliveries?channel_id=&event_type=&status=&limit=50` — 查询告警投递历史
- `POST /api/alerts/deliveries/{id}/retry` — 重试失败投递
- `GET / PUT / DELETE /api/alerts/mute` — 查询、设置或解除全局静默


编辑会话或再次批准该会话配对时，从 `GET /panel-api/telegram/bots/{id}/bindings` 读取目标记录的 `version`，提交为 `binding_version`。首次配对省略该字段。收到 409 后刷新并重新核对授权和配对申请。编辑会话不会更换原授权者。
