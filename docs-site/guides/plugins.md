---
description: 了解 Nginx-Reverse-Emby 官方插件市场与全部 10 款 Ed25519 签名官方插件的架构、功能与典型用法。
---

# 官方插件生态

Nginx-Reverse-Emby 内置插件市场与沙箱运行时，所有官方插件均经过 Ed25519 签名校验与资源预算隔离（Linux 沙箱自动按内存预算的 75% 配置 `GOMEMLIMIT`）。插件按执行面分为三类：

- **Agent WASM 策略（`nre:policy/v1`）**：嵌入 Agent 请求/连接热路径执行（超时 20ms、内存 16 MiB 预算、故障默认 fail-closed），零外部进程开销。
- **控制面 / Agent RPC 服务（`nre:rpc/v1`）**：提供专用 Web 管理页（`ui.route`）或节点执行面（Docker Compose、Shadowsocks、受管网络等）。
- **HTTP 后端提供商（`http.backend-provider`）**：安装后直接在 **网站服务** 的后端类型中选择「插件提供者」，由宿主管理私有通信套接字与公网 HTTPS 入口，无需手填本地端口。

::: tip 服务与证书内联快捷入口
在 **扩展 → 插件 / 市场** 管理全部插件；部署策略插件（`waf`、`ip-policy`、`rate-limit`）时可直接选择目标 **服务（`service_id`）** 并写入 `service.policy_ref`，同时在服务高级设置、证书与节点 DDNS 中也能快速查看和绑定相关官方插件。
:::

## 官方插件总览（全部 10 款）

| 插件 ID | 名称 | 执行面与扩展点 | 核心能力 |
| --- | --- | --- | --- |
| [`waf`](#waf) | Web 防火墙 | 控制面 RPC + Agent WASM (`ui.route`, `http.request`) | HTTP 请求检测/拦截、内置编译规则、自定义字面量规则、白名单排除与安全事件 |
| [`ip-policy`](#ip-policy) | IP 策略 | 控制面 RPC + Agent WASM (`ui.route`, `http.request`, `l4.accept`) | CIDR、GeoIP 国家与中国大陆 31 省白名单/放行/拒绝，覆盖 HTTP/TCP/UDP/插件入口 |
| [`rate-limit`](#rate-limit) | 速率限制 | Agent WASM (`http.request`, `l4.accept`) | 固定容量 GCRA 限流，支持按来源与规则全局桶（HTTP 返回 429、L4 限制新建连接/UDP 流） |
| [`cloudflare-dns`](#cloudflare-dns) | 多 DNS 凭证中心 | 控制面 RPC (`dns.provider`, `ui.route`) | 按域名后缀绑定 10 种 DNS 服务商，Vault 加密凭据，服务 ACME DNS-01 与 DDNS |
| [`docker-app`](#docker-app) | Docker 应用 | 控制面 + Agent RPC (`ui.route`, `resource.group`) | Compose YAML 与 `.env` 编排、`docker run` 转换、跨节点舰队视图、文件管理、日志诊断与 S3 备份恢复 |
| [`reverse-l4`](#reverse-l4) | 四层反向穿透 | 控制面 RPC (`ui.route`, `resource.group`) | 将内网/NAT 后的 TCP/UDP 服务经宿主 PKI 反向通道发布到公网入口节点 |
| [`shadowsocks-server`](#shadowsocks-server) | Shadowsocks 服务 | 控制面 + Agent RPC (`ui.route`, `resource.group`) | 宿主受管 TCP/UDP Shadowsocks / SS2022 账号管理、SIP002/二维码分享与 GeoSite/GeoIP/CIDR 分流 |
| [`webdav`](#webdav) | 文件共享 | Agent RPC (`http.backend-provider`) | 自有域名网页文件管理 + `/dav/` WebDAV 共享，支持 Basic 分用户目录或 Bearer 共享目录 |
| [`doh`](#doh) | HTTPS 域名解析 | Agent RPC (`http.backend-provider`) | 零配置 RFC 8484 DNS over HTTPS（`/dns-query`），可自定义上游解析器 |
| [`accelerator-sources`](#accelerator-sources) | 资源加速 | Agent RPC (`http.backend-provider`) | 零配置 Docker Registry、GitHub、Hugging Face 与 npm 镜像加速，支持 Docker 离线镜像打包下载 |

---

## 安全策略类插件

### 1. `waf`（Web 防火墙） {#waf}

双执行面官方包：控制面 RPC 进程提供专用管理页（**扩展 → 插件 → Web 防火墙**），Agent 端运行 `nre:policy/v1` WASM 策略。

- **模式控制**：默认观察模式（`observe`，仅记录不拦截），可按入口或全局切换为拦截模式（`deny`）。
- **规则引擎**：内置构建期编译的有界字节码托管规则（覆盖路径遍历、注入、XSS 等常见攻击特征），并支持字面量 ASCII 自定义规则与按路径前缀排除（Exclusion）。
- **安全事件与误报排除**：通过心跳有界上报并入库，事件页面展示**发生时间（`created_at`）**、**请求路径（`path`）**、节点、命中规则与处置动作，并支持按时间/路径筛选；点击误报排除时会自动预填 WAF 命中规则 ID 与 `path_prefix`。策略发布与覆盖绑定到对应网站服务的 `service_id`。

### 2. `ip-policy`（IP 策略） {#ip-policy}

双执行面官方包：控制面 RPC 管理页（**扩展 → 插件 → IP 策略**）+ Agent 端 `nre:policy/v1` WASM 策略，对 **HTTP、TCP、UDP 与受管插件入口** 执行统一不可变策略，不改动宿主机防火墙。

- **多维选择器**：支持单 IP、CIDR、GeoIP 国家代码（V2Fly / Loyalsoldier GeoIP）以及基于 DB-IP City Lite 的**中国大陆 31 省白名单**（`cn-11` 至 `cn-65`）。
- **分层评估**：全局规则（最多 256 条）与入口专属叠加规则（最多 64 条）合并评估，拒绝优先于放行；配置省份白名单后成为放行前的硬门槛。
- **安全事件**：管理页展示事件时间戳、请求路径、匹配规则与拒绝原因，支持按条件筛选。

### 3. `rate-limit`（速率限制） {#rate-limit}

纯 Agent 端 `nre:policy/v1` WASM 策略插件，基于宿主公开能力 `nre_host_monotonic_now`（`policy.monotonic-clock`）与 `nre_host_state_cas`（`policy.atomic-state`）实现固定容量 **GCRA（通用信元速率算法）** 限流器：

- **HTTP 限流**：同时支持按客户端来源桶与可选的规则全局桶原子准入；任一桶超限即返回 HTTP `429 Too Many Requests` 且不错误消耗另一桶额度。
- **L4 限流**：仅作用于新建 TCP 连接与新 UDP 流，已建立连接不受影响。
- **确定性清理**：计数器作用域绑定到 generation、policy、rule 与来源，停用或切换 generation 时自动丢弃旧状态；容量耗尽或缺少所需权限时默认 fail-closed。

---

## 基础设施与网络类插件

### 4. `cloudflare-dns`（多 DNS 凭证中心） {#cloudflare-dns}

控制面 RPC 插件（**扩展 → 插件 → 多 DNS 凭证**），保留 `cloudflare-dns` 插件 ID 与既有 Vault 映射兼容性，支持 10 种 DNS 服务商（`cloudflare`、`aliyun`、`dnspod-cn`、`dnspod-com`、`tencent-dns`、`route53`、`digitalocean`、`hetzner`、`porkbun`、`webhook`）。

凭据全部加密存储在宿主 Secret Vault，统一服务于 ACME DNS-01 证书签发续期与节点 DDNS。完整配置说明见 [多 DNS 与 DDNS](./multi-dns-ddns.md)。

### 5. `docker-app`（Docker 应用） {#docker-app}

控制面 + Agent 双面 RPC 插件（**扩展 → 插件 → Docker 应用**），通过 Agent 私有白名单 Compose 代理直接管理远程节点上的 Docker Compose 应用，无需暴露远程 Docker Socket：

- **Compose 与 `.env` 编排**：内置 `docker run` 转 `compose.yaml` + `.env` 转换器（自动提取敏感变量）、原始文本/键值表格双模式 `.env` 编辑器、离线入门模板、保存前 Diff 与高风险权限确认。
- **跨节点舰队视图与实时状态**：多节点部署时支持「全部节点」聚合视图、单次批量容器探针与批量启停/安全更新；探针短暂超时时保留上次已知运行状态并显示中性提示，不会误报停止。
- **工作区文件与日志诊断**：支持在线浏览/高亮编辑工作区文件、分块上传下载（最高 32 MiB，SHA-256 校验）；日志终端支持多服务合并查看、正则/级别过滤与 4 秒轮询。
- **S3 备份中心**：全局管理最多 16 个 S3 仓库（凭据存放在宿主作用域密钥库），支持应用配置与命名卷打包归档、远程 `.meta.json` 同步与跨节点恢复（含已删除应用恢复）。

### 6. `reverse-l4`（四层反向穿透） {#reverse-l4}

控制面 RPC 插件（**扩展 → 插件 → 四层反向穿透**），把位于 NAT 或内网、只能出站连接的目标机器上的 TCP/UDP 服务发布到公网入口节点：

- 入口侧自动通过宿主管控能力在公网入口节点创建对应的端口转发入口（保留宿主端口转发全部特性）；
- 出口侧通过 `channel.reverse` 能力由内网 Agent 主动向入口 Agent 发起受宿主内部 PKI 加密认证的反向通道（无明文选项），并可选经过用户管理的 Relay 监听器链路；
- 管理页实时展示每条映射的通道连通状态（`online` / `offline` / `unknown`），支持一键启停与幂等清理。

### 7. `shadowsocks-server`（Shadowsocks 服务） {#shadowsocks-server}

控制面 + Agent 双面 RPC 插件（**扩展 → 插件 → Shadowsocks 账号**），使用宿主受管网络运行时承载 TCP/UDP 监听与出站：

- **协议支持**：内置 Go 标准库实现的 `aes-128-gcm`、`aes-256-gcm`、`2022-blake3-aes-128-gcm`、`2022-blake3-aes-256-gcm`，支持多用户管理、密钥轮换、自动/自定义分享主机以及 SIP002 URI 与二维码导出。
- **数据集路由**：支持配置最多 16 个出站上游（凭据存于作用域密钥库）与 64 条有序分流规则，按宿主托管的 GeoSite（含 `category-ai-!cn` 等分类）、GeoIP、CIDR 与自定义远程 HTTPS 规则集执行 `direct` / `reject` / 指定上游分流；支持 TCP TLS SNI / HTTP Host 嗅探、在线上游连通性测试以及配置导入导出。

---

## HTTP 后端提供商类插件

以下三款插件均运行于 Agent 端并声明 `http.backend-provider`，部署后在 [网站服务](./services-web.md) 的后端来源中选择 **插件提供者** 即可发布到自有 HTTPS 域名，无需暴露本地监听端口：

### 8. `webdav`（文件共享） {#webdav}

在自有域名同时提供现代化网页文件管理与 `/dav/` WebDAV 服务：

- 支持 HTTP Basic 认证（每个有效用户名自动隔离到专属子目录）或 `Authorization: Bearer <password>`（访问共享根目录）；
- 默认共享实例自有的 `share/` 目录，也可通过绝对路径 `root_path` 映射宿主机指定目录（Agent 沙箱仅按 JSON Pointer 挂载该显式目录），卸载或停止不会误删数据目录中的文件。

### 9. `doh`（HTTPS 域名解析） {#doh}

零配置 RFC 8484 DNS over HTTPS（DoH）服务：

- 在发布域名的 `/dns-query` 端点提供 DoH 解析，访问根路径 `/` 提供配置引导页与一键复制；
- 支持可选 `upstreams` 覆盖默认上游解析器。

### 10. `accelerator-sources`（资源加速） {#accelerator-sources}

零配置一站式开发资源镜像加速服务（内置纯静态自包含引导页，无外部依赖）：

- **Docker Registry 镜像代理** + **Docker Hub 搜索与离线打包导出**（单次最多选择 16 个镜像，生成支持无头服务器的 `curl` 下载命令）；
- **GitHub / Hugging Face 加速**（支持 raw/release 下载、`git clone`、Git LFS 与 `HF_ENDPOINT`）；
- **npm 镜像代理**（`npm config set registry https://<your-host>/npm/`）。
