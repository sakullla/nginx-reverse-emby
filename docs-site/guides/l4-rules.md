# L4 端口转发与 TLS SNI

L4 规则直接转发 TCP 或 UDP 端口流量，支持单端口、连续端口段映射、TCP TLS SNI 透传分流、PROXY Protocol 与多跳 Relay。适合游戏服务器、数据库、SSH、多域名 TLS 透传与各类非 Web 服务。

## 和 HTTP 规则的区别

| | HTTP 规则 | L4 规则 |
|---|---|---|
| 处理方式 | 按域名、路径、HTTP 头 | 按 TCP/UDP 端口 |
| 适合 | 浏览器访问的 Web 服务 | 非 Web 服务的端口转发 |
| 自动 HTTPS | 支持 | 不支持，L4 只转发 TCP |

如果只是反代 Emby 或网站，用 [HTTP 规则](./http-rules.md) 更合适。

## 前置条件

- 控制面已 [部署](../getting-started/deploy.md) 并正常运行
- 面板中能看到 `local` 节点在线，或已接入远程 Agent
- L4 监听端口已在云防火墙和系统防火墙中放行

## 创建 L4 规则

进入 **流量管理 → L4 规则**，选好 Agent 节点，点击 **添加 L4 规则**。

### 基础配置与端口段映射

| 字段 | 示例 | 说明 |
| --- | --- | --- |
| 协议 | `TCP` | 选 `TCP` 或 `UDP` |
| 监听地址 | `0.0.0.0` | 对外监听的地址（支持 IPv4 / IPv6） |
| 监听端口 | `18096` | 单个监听端口，或端口段起始端口 `listen_port` |
| 结束端口 (`listen_port_end`) | `18195`（可选） | 填写大于起始端口的值即启用端口段转发，单条规则最多支持 **1000 个端口**；保存时会自动检测同协议同地址区间冲突并按端口数校验配额 |
| 后端端口模式 (`backend_port_mode`) | `offset` / `fixed` | 端口段模式下可选：`offset`（按偏移量 1:1 映射，例如入口 `10000-10009` 映射到后端 `20000-20009`）或 `fixed`（所有入口端口汇聚到后端固定端口） |
| 后端地址 | `origin.example.net:8096` | 最终要连接的后端服务，可添加多个 |
| 负载均衡 | 自适应 | 多后端时的调度策略：自适应、轮询、随机 |
| 启用规则 | 开 | 保存后下发到 Agent |

![L4 基础配置](/screenshots/panel-l4-form-basic.png)

### 协议、TLS SNI 透传与高级选项

| 字段 | 说明 |
| --- | --- |
| **监听模式** (`listen_mode`) | 支持 `tcp`（标准 TCP/UDP 转发）、`proxy`（SOCKS/HTTP 代理入口，支持 `proxy_entry_auth` 账号密码鉴权）与 **`tls_sni`**（仅 TCP：TLS SNI 透传模式） |
| **TCP TLS SNI 透传** (`sni_hosts` / `sni_default`) | 选择 `listen_mode=tls_sni` 后，多条规则可共享同一个监听端口（例如 `443`）。Agent 在**不终止 TLS** 的前提下窥探首包 `ClientHello` 中的 SNI 域名，按非冲突的 `sni_hosts` 将原始加密流路由到对应后端或 Relay；可指定一条 `sni_default` 作为未命中兜底路由 |
| **PROXY Protocol** | TCP 模式下支持 `decode`（接收上游 PROXY Protocol 头）、`send`（向后端发送 PROXY Protocol 头）以及 **`trusted_peers`**（显式信任可传递 PROXY Protocol 的来源 IP / CIDR 列表，防止未受信任客户端伪造源 IP） |
| **出口 Profile** | 出站经过的 Egress Profile（`direct` / `socks` / `http`），详见 [出口 Profile 与 Relay](./egress-profiles.md) |
| **策略绑定** (`policy_ref`) | 可绑定 `ip-policy` 或 `rate-limit` 对新建 L4 连接 / 新 UDP 流进行来源访问控制与限速 |
| **访问日志开关** (`access_log_enabled`) | 留空继承节点默认（`NRE_ACCESS_LOG_ENABLED`），也可按规则单独开关 |

### Relay 配置

如果需要流量经过中继节点再到后端，点击 **添加 Relay 层**。新手先配一层一个节点，跑通后再扩展。详见 [Relay 隧道](./relay.md)。

![L4 Relay 配置](/screenshots/panel-l4-relay-form.png)

## 验证规则

```bash
# TCP 端口测试
nc -vz <VPS_IP> 18096

# 如果后端是 HTTP 服务，直接浏览器打开
http://<VPS_IP>:18096
```

规则列表里能看到规则卡片即为保存成功。如果卡片带 `Relay` 标记，说明已关联 Relay 隧道。

![L4 Relay 规则](/screenshots/panel-l4-rule.png)

打不开？见 [排障指南](../operations/troubleshooting.md)。
