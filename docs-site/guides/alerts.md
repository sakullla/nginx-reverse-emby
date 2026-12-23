---
description: 配置 Secret Vault 加密的告警通知中心（Webhook、Telegram、SMTP、Bark），实时感知节点离线、流量超额、证书临期与 PKI 告警。
---

# 告警通知中心

控制面内置非阻塞 **告警通知中心**（配置渠道位于 **设置 → 告警通知**，告警事件与投递历史位于 **观测 → 通知**），支持主动监控节点在线状态、流量额度、公网证书有效期与内部 PKI 健康状态，并将告警通过 Webhook、Telegram、SMTP 或 Bark 推送到你的运维渠道。每条告警事件会自动关联并展示**受影响的服务**（按节点或证书域名匹配），方便直接跳转到对应服务排查。

## 3 分钟接入 Telegram 告警（新手实战）

最受欢迎的运维告警方式是 Telegram Bot，免费且秒级触达手机：

1. **创建机器人并获取 `bot_token`**：在 Telegram 中搜索官方 `@BotFather`，发送 `/newbot`，按提示起名后会收到形如 `123456:ABC-DEF...` 的 Bot Token。
2. **获取 `chat_id`**：先向刚创建的机器人发送任意一条消息（例如 `hi`），或在浏览器打开 `https://api.telegram.org/bot<你的Token>/getUpdates` 读取 `"chat":{"id": ...}` 中的数字（个人聊天为正数，群组为负数 `-100...`）。
3. **在面板添加渠道**：打开 **设置 → 告警通知 → 新建渠道**，类型选 **Telegram**：
   - 填入 **Bot Token**（加密保存在 Secret Vault，保存后不再回显明文）与 **Chat ID**；
   - 勾选需要关注的事件（新手推荐：`node.offline`、`node.recovered`、`cert.expiring`、`cert.renewal_failed`、`traffic.quota_warning`）；
   - 设置冷却时间（默认 `300` 秒避免故障刷屏）。
4. **一键测试**：保存后点击该渠道的 **测试发送**，手机收到 `alert.test` 推送即大功告成！可在 **观测 → 通知** 查看所有历史告警与受影响服务。

## 支持的通知渠道（4 类）

所有渠道的敏感凭据（签名密钥、Bearer Token、Bot Token、SMTP 密码、Bark Device Key）在保存时都会加密写入宿主 **Secret Vault**，数据库与 API 响应中仅保留脱敏后的 `has_secret` 与 `secret_fields` 字段名列表，绝不回显明文。更新渠道时若未传入新密钥，会自动保留 Vault 中已有密钥。

| 渠道类型 (`type`) | 非敏感配置 (`config`) | Vault 密钥 (`secrets`) | 安全与说明 |
| --- | --- | --- | --- |
| **`webhook`** | `url`（必填）、`method`（`POST` 或 `PUT`，默认 `POST`）、`headers`（可选自定义头，禁止手填 `Authorization`） | `secret`（可选签名密钥）、`bearer_token`（可选 `Authorization: Bearer` 令牌） | 内置 SSRF 防护，拒绝私网/回环/链路本地/CGNAT/元数据地址及恶意重定向（最多 3 次安全跳转） |
| **`telegram`** | `chat_id`（必填）、`api_base_url`（可选，默认 `https://api.telegram.org`） | `bot_token`（**必填**） | 通过 Telegram Bot API 推送格式化告警消息 |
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
