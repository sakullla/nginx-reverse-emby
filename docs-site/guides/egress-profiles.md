---
description: 在「高级 → 出口 Profile」中配置 Direct / SOCKS / HTTP 出站代理，并与服务中心及多层加密 Relay 组合组网。
---

# 出口 Profile（高级）

在复杂网络环境中，服务连接上游后端时可以组合使用两种出站能力：**出口 Profile（Egress Profile）** 与 **Relay 隧道**。

## 出口 Profile（Egress Profile）

在侧边栏展开 **高级 → 出口 Profile**（`/egress-profiles`，API：`/api/egress-profiles`）统一管理全局出站代理配置，并在任意 **网站服务** 或 **端口服务** 的 **设置 → 路由与 Relay** 中通过 `egress_profile_id` 引用。

### 支持的 Profile 类型

| 类型 (`type`) | `proxy_url` 格式示例 | 说明 |
| --- | --- | --- |
| `direct` | （留空） | 直接从目标节点网卡出站，不经过上游代理 |
| `socks` | `socks5://user:pass@127.0.0.1:1080` | 通过 SOCKS 代理出站（支持 `socks://`、`socks5://`、`socks5h://` 及可选账号密码认证） |
| `http` | `http://user:pass@127.0.0.1:8080` | 通过 HTTP 代理（`http://` scheme，支持 `CONNECT` 隧道及可选账号密码认证）出站 |

::: tip 凭据脱敏与引用保护
- 读取出口 Profile 时，`proxy_url` 中的密码会自动脱敏为 `xxxxx`；仅修改名称或描述时会保留原密码。
- 更新或禁用出口 Profile 时，控制面会自动识别所有依赖该 Profile 的节点（包含经 Relay 链间接关联的节点），通过 revision 机制一致性下发。
- 若仍有网站服务或端口服务引用某个 Profile，删除或禁用前需先在对应服务中解除引用。
:::

## 与 Relay 隧道组合使用

出口 Profile 与 [Relay 隧道](./relay.md) 解决不同层次的问题：

| 维度 | 出口 Profile | Relay 隧道 |
| --- | --- | --- |
| 通信对象 | Agent → 外部 SOCKS / HTTP 代理 | Agent → 另一个 NRE Agent 上的 Relay 监听器 |
| 加密与身份 | 依赖外部代理自身协议 | 由控制面内部 PKI 强制执行双向 TLS（mTLS），支持 TLS/TCP 与 QUIC |
| 典型场景 | 节点本机已有代理客户端或需要接入上游代理池 | 多台服务器中继穿透不可直达网络或优化跨区线路 |

### 典型组合链路

```text
客户端 → 入口节点 A ──(Relay mTLS 隧道)──→ 服务侧节点 B ──(Egress Profile / 直连)──→ 上游后端
```

更多多跳配置与协议细节见 [Relay 隧道（高级）](./relay.md) 与 [Relay 协议内幕](../reference/relay-internals.md)。
