---
description: 了解 Nginx-Reverse-Emby 官方插件市场与9 款签名官方插件的架构、功能与典型用法。
---

# 官方插件生态

Nginx-Reverse-Emby 内置插件市场与沙箱运行时，所有官方插件均经过签名校验与资源预算隔离（Linux 沙箱自动按内存预算的 75% 配置 `GOMEMLIMIT`）。插件按执行面分为三类：

- **Agent WASM 策略（`nre:policy/v1`）**：嵌入 Agent 请求/连接热路径执行（按插件声明的超时和内存预算执行，故障默认 fail-closed），零外部进程开销。
- **控制面 / Agent RPC 服务（`nre:rpc/v1`）**：提供专用 Web 管理页（`ui.route`）或节点执行面（Docker Compose、Shadowsocks、受管网络等）。
- **HTTP 后端提供商（`http.backend-provider`）**：安装后直接在 **网站服务** 的后端类型中选择「插件提供者」，由宿主管理私有通信套接字与公网 HTTPS 入口，无需手填本地端口。

::: tip 服务与证书内联快捷入口
在 **扩展 → 插件 / 市场** 安装官方插件。网站可在安全设置中选择 `waf` 或 `rate-limit`。端口服务可从当前节点直接打开 WAF 的 IP 访问控制。
:::

## 官方插件总览（共 9 款）

| 插件 ID | 名称 | 执行面与扩展点 | 核心能力 |
| --- | --- | --- | --- |
| [`waf`](#waf) | WAF 与 IP 访问控制 | 控制面 RPC + Agent WASM (`ui.route`, `http.request`, `l4.accept`) | 网站防护、来源 IP 与地区规则、入口例外和安全事件 |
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

### 1. `waf`（WAF 与 IP 访问控制） {#waf}

在 **扩展 → 插件 → WAF 与 IP 访问控制** 的概览页分别切换 **Web 防护** 和 **IP 访问控制**。确认后请查看节点的应用状态。离线节点在同步前沿用上次生效的版本。

| Web | IP | 网站请求 | TCP、UDP 和受管监听 |
| --- | --- | --- | --- |
| 开启 | 开启 | 先检查 IP，通过后再检查 Web | 仅检查 IP |
| 开启 | 关闭 | 仅检查 Web | 不检查 |
| 关闭 | 开启 | 仅检查 IP，无需为 WAF 读取正文 | 仅检查 IP |
| 关闭 | 关闭 | 两项均不执行 | 两项均不执行 |

**观察**会运行检查并记录命中。**关闭**会从节点策略中移除该项，停止检查和观察。重新开启时沿用已保存的规则、入口设置和数据绑定。历史事件仍可查询。表中仅列出 WAF 包的行为，独立绑定的 `rate-limit` 继续生效。

新网站默认跟随全局 Web 模式。已有站点的明确设置保留。在网站的策略与日志中可以单独切换为观察、拦截或关闭 Web。安全事件支持按时间和路径筛选，可根据误报预填规则和路径例外。

#### IP 访问控制 {#ip-policy}

在 **IP 访问控制** 中设置全局规则，也可以选择节点和入口单独调整模式和规则。每页最多 64 个有权限查看的入口。旧版主应用仅支持一次列出 64 个入口，达到上限时页面会提示。

- 支持单个 IPv4 或 IPv6、CIDR、国家和中国大陆省份。使用地理规则前要绑定对应数据源。
- 最多配置 256 条全局规则和 64 条入口规则。拒绝规则优先。配置省份白名单后，来源还须满足白名单条件。
- 拦截模式下 IP 拒绝会终止后续检测。观察模式会继续处理请求。

#### 从独立 IP 策略升级

先升级控制面和所有相关 Agent，再安装或升级到 `waf` 0.5.0。保留旧 `ip-policy` 实例，等待新版本应用成功。两边均须为验证通过的官方包，且各有一个实例，位于同一资源组。旧实例需有有效模式且没有待处理变更。目标已有 IP 配置、入口覆盖或数据绑定时，系统会拒绝覆盖。

应用成功后，全局配置、入口规则、模式和数据绑定一并转移。原先停用的 IP 策略仍然关闭。旧链接会转到 IP 页，旧接口的写入返回 410。激活失败时旧实例保留。迁移完成后，系统会阻止回退到无法承载 IP 规则的旧版 WAF。

### 2. `rate-limit`（速率限制） {#rate-limit}

纯 Agent 端 `nre:policy/v1` WASM 策略插件，基于宿主公开能力 `nre_host_monotonic_now`（`policy.monotonic-clock`）与 `nre_host_state_cas`（`policy.atomic-state`）实现固定容量 **GCRA（通用信元速率算法）** 限流器：

- **HTTP 限流**：同时支持按客户端来源桶与可选的规则全局桶原子准入；任一桶超限即返回 HTTP `429 Too Many Requests` 且不错误消耗另一桶额度。
- **L4 限流**：仅作用于新建 TCP 连接与新 UDP 流，已建立连接不受影响。
- **确定性清理**：计数器作用域绑定到 generation、policy、rule 与来源，停用或切换 generation 时自动丢弃旧状态；容量耗尽或缺少所需权限时默认 fail-closed。

---

## 基础设施与网络类插件

### 3. `cloudflare-dns`（多 DNS 凭证中心） {#cloudflare-dns}

控制面 RPC 插件（**扩展 → 插件 → 多 DNS 凭证**），保留 `cloudflare-dns` 插件 ID 与既有 Vault 映射兼容性，支持 10 种 DNS 服务商（`cloudflare`、`aliyun`、`dnspod-cn`、`dnspod-com`、`tencent-dns`、`route53`、`digitalocean`、`hetzner`、`porkbun`、`webhook`）。

凭据全部加密存储在宿主 Secret Vault，统一服务于 ACME DNS-01 证书签发续期与节点 DDNS。完整配置说明见 [多 DNS 与 DDNS](./multi-dns-ddns.md)。

### 4. `docker-app`（Docker 应用） {#docker-app}

控制面 + Agent 双面 RPC 插件（**扩展 → 插件 → Docker 应用**），通过 Agent 私有白名单 Compose 代理直接管理远程节点上的 Docker Compose 应用，无需暴露远程 Docker Socket：

- **Compose 与 `.env` 编排**：内置 `docker run` 转 `compose.yaml` + `.env` 转换器（自动提取敏感变量）、原始文本/键值表格双模式 `.env` 编辑器、离线入门模板、保存前 Diff 与高风险权限确认。
- **跨节点舰队视图与实时状态**：多节点部署时支持「全部节点」聚合视图、单次批量容器探针与批量启停/安全更新；探针短暂超时时保留上次已知运行状态并显示中性提示，不会误报停止。
- **工作区文件与日志诊断**：支持在线浏览/高亮编辑工作区文件、分块上传下载（最高 32 MiB，SHA-256 校验）；日志终端支持多服务合并查看、正则/级别过滤与 4 秒轮询。
- **S3 备份中心**：全局管理最多 16 个 S3 仓库（凭据存放在宿主作用域密钥库），支持应用配置与命名卷打包归档、远程 `.meta.json` 同步与跨节点恢复（含已删除应用恢复）。

卡片、表格和拓扑共用搜索与选择。节点响应较慢时会先显示已授权清单，校验完成后开放可用操作。日志每页显示 500 行，搜索和导出覆盖整个已缓冲快照。

### 5. `reverse-l4`（四层反向穿透） {#reverse-l4}

控制面 RPC 插件（**扩展 → 插件 → 四层反向穿透**），把位于 NAT 或内网、只能出站连接的目标机器上的 TCP/UDP 服务发布到公网入口节点：

- 入口侧自动通过宿主管控能力在公网入口节点创建对应的端口转发入口（保留宿主端口转发全部特性）；
- 出口侧通过 `channel.reverse` 能力由内网 Agent 主动向入口 Agent 发起受宿主内部 PKI 加密认证的反向通道（无明文选项），并可选经过用户管理的 Relay 监听器链路；
- 管理页实时展示每条映射的通道连通状态（`online` / `offline` / `unknown`），支持一键启停与幂等清理。

### 6. `shadowsocks-server`（Shadowsocks 服务） {#shadowsocks-server}

控制面 + Agent 双面 RPC 插件（**扩展 → 插件 → Shadowsocks 账号**），使用宿主受管网络运行时承载 TCP/UDP 监听与出站：

- **协议支持**：内置 Go 标准库实现的 `aes-128-gcm`、`aes-256-gcm`、`2022-blake3-aes-128-gcm`、`2022-blake3-aes-256-gcm`，支持多用户管理、密钥轮换、自动/自定义分享主机以及 SIP002 URI 与二维码导出。
- **数据集路由**：支持配置最多 16 个出站上游（凭据存于作用域密钥库）与 64 条有序分流规则，按宿主托管的 GeoSite（含 `category-ai-!cn` 等分类）、GeoIP、CIDR 与自定义远程 HTTPS 规则集执行 `direct` / `reject` / 指定上游分流；支持 TCP TLS SNI / HTTP Host 嗅探、在线上游连通性测试以及配置导入导出。

---

## HTTP 后端提供商类插件

以下三款插件均运行于 Agent 端并声明 `http.backend-provider`，部署后在 [网站服务](./services-web.md) 的后端来源中选择 **插件提供者** 即可发布到自有 HTTPS 域名，无需暴露本地监听端口：

### 7. `webdav`（文件共享） {#webdav}

在自有域名同时提供现代化网页文件管理与 `/dav/` WebDAV 服务：

- 支持 HTTP Basic 认证（每个有效用户名自动隔离到专属子目录）或 `Authorization: Bearer <password>`（访问共享根目录）；
- 默认共享实例自有的 `share/` 目录，也可通过绝对路径 `root_path` 映射宿主机指定目录（Agent 沙箱仅按 JSON Pointer 挂载该显式目录），卸载或停止不会误删数据目录中的文件。

### 8. `doh`（HTTPS 域名解析） {#doh}

打开网站首页复制 `/dns-query` 地址、扫码配置或测试连接。支持自定义 `upstreams`。诊断工具支持国际化域名和 PTR 反查。选择 A + AAAA 时先展示已返回的结果，超时或服务器失败后可以只重试失败项。

### 9. `accelerator-sources`（资源加速） {#accelerator-sources}

在 **转换** 中粘贴链接、命令或镜像名。批量转换会指出出错的行。常用速查按 Docker、GitHub、Hugging Face、npm、PyPI、Go 和 Cargo 分组。

在 **镜像** 中搜索 Docker Hub，按架构筛选标签，每次可打包最多 16 个镜像。校验后页面显示去重后的压缩层大小，实际归档大小可能不同。下载链接五分钟内有效，只可下载一次。更换架构、编辑清单或链接过期后请重新生成。可用浏览器或页面提供的 `curl` 命令下载。
