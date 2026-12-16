---
description: 使用出口 Profile（Direct / SOCKS / HTTP）与多层加密 Relay 组网，灵活控制 HTTP 与 L4 规则的出站链路。
---

# 出口 Profile 与 Relay 组网

在多节点与复杂网络环境中，一条代理规则到达上游后端通常有两种出站增强能力：**出口 Profile（Egress Profile）** 与 **Relay 隧道（Relay Mesh）**。两者既可以单独使用，也可以组合协作。

## 出口 Profile（Egress Profile）

出口 Profile 是控制面全局管理的出站代理配置对象（API：`/api/egress-profiles`），支持被任意 **HTTP 规则** 或 **L4 规则** 通过 `egress_profile_id` 引用。

### 支持的 Profile 类型

| 类型 (`type`) | `proxy_url` 格式示例 | 说明 |
| --- | --- | --- |
| `direct` | （留空） | 直接从目标节点网卡出站，不经过上游代理 |
| `socks` | `socks5://user:pass@127.0.0.1:1080` | 通过 SOCKS 代理出站（支持 `socks://`、`socks5://`、`socks5h://` 及可选账号密码认证） |
| `http` | `http://user:pass@127.0.0.1:8080` | 通过 HTTP 代理（`http://` scheme，支持 `CONNECT` 隧道及可选账号密码认证）出站 |

::: tip 凭据脱敏与修订同步
- 在 API 与面板读取出口 Profile 时，`proxy_url` 中的密码会自动脱敏显示为 `xxxxx`；仅修改描述或名称时会自动保留原有密码。
- 更新或禁用出口 Profile 时，控制面会自动识别所有依赖该 Profile 的节点（包含经 Relay 链间接关联的节点），通过 revision 机制一致性下发。
- 若仍有 HTTP/L4 规则引用某个 Profile，删除或禁用前需先解除引用，防止运行中规则意外失效。
:::

## 与 Relay 隧道组合组网

出口 Profile 与 [Relay 隧道](./relay.md) 解决的是不同层次的问题：

| 维度 | 出口 Profile | Relay 隧道 |
| --- | --- | --- |
| 通信对象 | Agent → 外部 SOCKS / HTTP 代理 | Agent → 另一个 NRE Agent 上的 Relay 监听器 |
| 加密与身份 | 依赖外部代理本身协议 | 由控制面内部 PKI 强制执行双向 TLS（mTLS），支持 TLS/TCP 与 QUIC |
| 典型拓扑 | 节点本机已有代理客户端或需要接入上游代理池 | 多台 VPS 串联中继（`A → B → C → 后端`）、入口跨国优化或穿透不可直达网络 |

### 典型组合链路

```text
客户端 → 入口节点 A ──(Relay mTLS 隧道)──→ 出口节点 B ──(Egress Profile / 直连)──→ 上游后端
```

- **单跳 Relay + 直连**：在入口节点的 HTTP/L4 规则里添加一层 Relay 监听器，出口节点直连后端。
- **多层高可用 Relay（`relay_layers`）**：
  - **同一层放多个监听器**：作为并行候选节点，单点故障时可自动切换；
  - **添加多层**：按顺序逐跳转发（例如 入口 → 中转层 1 → 落地层 2 → 后端）。
- **节点间多连接加速**：在 Relay 监听器启用多连接加速后，上游节点可通过最多 4 条连接并发承载同一路 TCP 流（两端节点需升级至 v1.5.34+）。

更多监听器创建步骤、内部 PKI 激活与协议内幕请参阅 [Relay 隧道](./relay.md) 和 [Relay 协议内幕](../reference/relay-internals.md)。
