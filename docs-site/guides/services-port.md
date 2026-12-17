---
description: 使用服务中心发布与管理 TCP/UDP 端口服务：单端口、连续端口段（offset/fixed，上限 1000）、TCP TLS SNI 共享 443 透传、SOCKS/HTTP 代理入口、PROXY Protocol 与自动 Relay。
---

# 端口服务（TCP / UDP）

端口服务（`kind: "port"`）用于转发 SSH、游戏服务器、数据库、TLS 按域名透传分流以及 SOCKS/HTTP 代理入口等非 Web 流量。通过 **服务 → 发布服务** 即可在用户语言向导中完成配置，无需记住 `listen_mode`、`backend_port_mode` 等底层字段名。

## 网站服务 vs 端口服务

| 维度 | 网站服务（`web`） | 端口服务（`port`） |
| --- | --- | --- |
| 转发依据 | 域名、路径与 HTTP 协议 | TCP / UDP 监听端口（或 TCP TLS SNI 域名） |
| 自动 HTTPS 证书 | 支持（HTTP-01 / DNS-01） | 不终止 TLS（适合直传或由后端自行终止 TLS） |
| 适用场景 | Emby / Jellyfin、NAS、网站、API | SSH、游戏服、数据库、TLS SNI 共享 443、SOCKS/HTTP 代理入口 |

## 通过向导发布端口服务

打开 **服务 → 发布服务**（`/services/new`），选择 **转发端口（TCP / UDP）**：

### 1. 常用场景模板

可直接套用内置模板预填参数（每一步均可修改）：

- **SSH 远程管理（TCP）**：映射公网端口到内网 `22` 端口
- **游戏服务器（TCP 单端口）**：如 Minecraft `25565`
- **连续端口段转发**：一次转发一段连续端口（最多 1000 个）
- **数据库服务（MySQL / PostgreSQL）**：如 `3306` / `5432`
- **TLS 按域名分流（共享 443）**：不卸载证书，根据 ClientHello SNI 将流量透传到不同后端
- **代理入口（SOCKS / HTTP）**：在入口节点提供带账号密码认证的代理入口

![发布端口服务向导](/screenshots/panel-service-wizard-port.png)

### 2. 四种接入模式

#### 模式 A：单端口转发（默认）

将一个对外端口（TCP 或 UDP）转发到一个或多个后端 `host:port`，支持多后端负载均衡（自适应 / 轮询 / 随机）。

#### 模式 B：连续端口段（Port Range）

开启 **转发连续端口段** 并填写起始端口与结束端口（`listen_port` ~ `listen_port_end`）：

- **数量上限**：单条服务最多包含 **1000 个端口**（范围 `1–65535`）。
- **冲突与配额校验**：控制面会自动检测同节点、同协议、同监听地址上的端口区间重叠，并按端口数校验资源配额。
- **后端端口映射方式**：
  - **按偏移量递增映射（`offset`，推荐）**：例如入口 `10000–10009` 1:1 映射到后端 `20000–20009`。
  - **全部映射到同一固定后端端口（`fixed`）**：入口端口段内的所有连接都汇聚到同一个后端端口。

#### 模式 C：TLS 按域名分流（`tls_sni`，仅 TCP）

无需在入口节点配置或卸载 TLS 证书，Agent 仅读取首包 `ClientHello` 中的 SNI 域名，将原始加密流透传到对应后端或 Relay：

- **共享端口**：多个 `tls_sni` 服务可以共享同一个监听地址与端口（如 `0.0.0.0:443`）。
- **域名匹配**：支持精确域名（`stream.example.com`）与前导通配符（`*.media.example.com`），不能填写 IP 地址；同地址同端口下不同服务的 SNI 域名不可冲突。
- **兜底路由（`sni_default`）**：同一地址与端口下最多允许一个服务开启兜底路由，用于承接未匹配任何显式 SNI 域名的连接。
- **协议限制**：仅支持 `TCP`；选择 `UDP` 时会直接报错。

#### 模式 D：代理入口（`proxy`）

在入口节点直接开放 SOCKS / HTTP 代理入口，无需配置固定后端（Agent 按客户端请求动态连接目标地址）：

- **账号密码鉴权（`proxy_entry_auth`）**：可选开启用户名与密码认证；编辑服务时密码留空会保留已保存的密文。
- **UDP 代理依赖 TCP**：启用 UDP 代理入口前，同一节点、同一地址与端口上必须已存在对应的 TCP 代理入口。

## 自动路径与 Relay

端口服务同样支持 `auto` / `direct` / `relay` / `custom` 四种路径模式：

- **TCP 端口服务**：在 `auto` 模式下，控制面通过 `probe_backend_reachability`（`mode=tcp`）执行真实 TCP 建连探测，根据可达性决定直连或自动单跳 Relay。
- **UDP 端口服务**：由于 UDP 无法可靠探测端到端可达性，`auto` 模式默认采用直连，并在确认页与详情页明确提示「UDP 连通性无法自动探测」；如果入口节点无法直达后端，可在 **路径设置** 中手动切换为 **自动单跳 Relay** 或 **自定义多跳 Relay**。
- **本机与私网地址**：后端填写 `127.0.0.1` 或内网 IP 时，同样严格按 **服务侧节点** 解析。

![端口服务列表](/screenshots/panel-services-port.png)

## PROXY Protocol、策略与出口（高级设置）

在向导高级折叠区或详情页 **设置** 中可进一步配置：

- **PROXY Protocol（仅 TCP）**：
  - `decode`：解析前置负载均衡器传入的 PROXY Protocol 头以还原真实客户端 IP；
  - `send`：向后端发送 PROXY Protocol 头（要求后端显式支持）；
  - `trusted_peers`：显式列出允许携带 PROXY Protocol 头的来源 IP / CIDR，防止未受信任客户端伪造源地址。
- **WASM 策略绑定（`policy_ref`）**：绑定 `ip-policy` 或 `rate-limit` 对新建 TCP 连接与新 UDP 流执行访问控制或限速。
- **出口 Profile（`egress_profile_id`）**：指定出站经过 `direct` / `socks` / `http` 出口代理。
- **访问日志开关（`access_log_enabled`）**：单服务覆盖节点的 `NRE_ACCESS_LOG_ENABLED` 默认值。

## 外部验证与诊断

::: warning 确认公网防火墙放行
服务状态显示 **运行中** 表示 Agent 已成功绑定监听端口，但无法替你检查云安全组或宿主机防火墙。请确保对应 TCP / UDP 端口已在云防火墙放行（Bridge 部署还需在 Compose `ports:` 中映射）。
:::

在你的本地终端验证端口连通性：

```bash
# TCP 连通性检查
nc -vz <入口节点公网 IP 或域名> 25565

# UDP 探测（需后端有响应）
nc -vzu <入口节点公网 IP 或域名> 25565
```

对于 TCP 端口服务，也可以直接在详情页的 **诊断** 标签下发在线诊断任务，并在 **概览** 标签点击 **我已从客户端确认可访问** 记录真实客户端验证结果。

需要将无公网 IP 的内网 TCP/UDP 服务反向暴露到公网入口，且无需入口节点主动拨号？也可了解官方 [`reverse-l4` 插件](./plugins.md#reverse-l4)。
