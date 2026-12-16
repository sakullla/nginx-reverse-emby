---
description: 通过多 DNS 凭证中心（cloudflare-dns 插件）与内置 DDNS 对账器，支持 10 种 DNS 服务商驱动 ACME DNS-01 证书签发与节点动态域名更新。
---

# 多 DNS 与 DDNS

控制面将 **ACME DNS-01 证书验证** 与 **节点 DDNS 动态域名解析** 统一接入多 DNS 路由层：无论使用哪家 DNS 服务商，都只需在 **多 DNS 凭证中心** 按域名后缀配置一次凭据，证书中心与节点 DDNS 即可直接复用。

## 多 DNS 凭证中心（`cloudflare-dns` 插件）

官方插件 `cloudflare-dns` 保留了原有的插件 ID（`cloudflare-dns`）、资源组（`resource-group/cloudflare-dns`）与 Vault `secret_ref` 映射结构以保证老版本零破坏升级，同时全面扩展为 **多 DNS 凭证中心**。

### 支持的 DNS 服务商（10 种）

每个域名后缀绑定一个服务商（查询域名与配置后缀统一转小写并去除末尾 `.`，遵循**最长后缀优先匹配**）：

| Provider ID | 服务商 | 接口端点 | 说明 |
| --- | --- | --- | --- |
| `cloudflare` | Cloudflare | `api.cloudflare.com` | 历史映射未填 `provider` 时的默认值；支持细粒度 Scoped API Token |
| `aliyun` | 阿里云 DNS (AliDNS) | `alidns.aliyuncs.com` | 使用 AccessKey ID / Secret 管理解析记录 |
| `dnspod-cn` | DNSPod 国内版 | `dnsapi.cn` | DNSPod Token 认证 |
| `dnspod-com` | DNSPod 国际版 | `api.dnspod.com` | DNSPod International 认证 |
| `tencent-dns` | 腾讯云 DNS | `dnspod.tencentcloudapi.com` | 腾讯云 SecretId / SecretKey (TC3-HMAC-SHA256) |
| `route53` | AWS Route 53 | `route53.amazonaws.com` | 原生 AWS SigV4 签名，支持 Hosted Zone 记录管理 |
| `digitalocean` | DigitalOcean DNS | `api.digitalocean.com` | DigitalOcean Personal Access Token |
| `hetzner` | Hetzner DNS | `dns.hetzner.com` | Hetzner DNS API Token |
| `porkbun` | Porkbun | `api.porkbun.com` | Porkbun API Key / Secret Key |
| `webhook` | 通用 HTTPS Webhook / ACME-DNS | 自定义 HTTPS URL | 强制仅允许 `https://`，内置私网/回环/链路本地/元数据 IP SSRF 拦截、拨号时 IP 复检与重定向阻断 |

::: tip 凭据安全存储
所有 DNS API 凭据在创建或轮换时都会一次性加密写入宿主 **Secret Vault**，绝不存入插件明文状态，也不会在列表接口、错误日志、UI 展示或审计日志中回显。
:::

### 统一路由机制

- **Cloudflare 映射**与 **环境变量兜底（`CF_TOKEN` 等）**：通过 `POST /.nre/providers/dns/token` 解析 Token 或回退使用控制面环境变量 `CLOUDFLARE_DNS_API_TOKEN` / `CF_DNS_API_TOKEN` / `CF_TOKEN` / `CF_Token`。注意：使用 Cloudflare 进行 **ACME DNS-01** 时（无论是插件中的 `cloudflare` 映射还是 `CF_TOKEN` 环境变量兜底），控制面都仍需设置 `ACME_DNS_PROVIDER=cf`。
- **所有非 Cloudflare 服务商**（`aliyun`、`dnspod-cn`、`dnspod-com`、`tencent-dns`、`route53`、`digitalocean`、`hetzner`、`porkbun`、`webhook`）：控制面不再限制于旧白名单，ACME DNS-01（`TXT` 记录）与 DDNS（`A`/`AAAA` 记录）统一通过插件托管记录接口 `POST /.nre/providers/dns/records/ensure` 与 `POST /.nre/providers/dns/records/delete` 执行增删改，**无需**设置 `ACME_DNS_PROVIDER`。

## 节点 DDNS（动态域名更新）

当节点处于家宽、移动网络或公网 IP 会定期变化的环境时，可以给节点开启 DDNS，让控制面自动把节点公网 IPv4 / IPv6 同步到 DNS `A` / `AAAA` 记录。

### 工作流程

1. **公网 IP 探测**：Agent 在心跳同步时按最小间隔（`NRE_DDNS_IP_PROBE_INTERVAL`，默认 `5m`）探测本机公网 IPv4 / IPv6 并随心跳上报控制面。
2. **异步对账与兜底扫描**：
   - 收到节点心跳后，控制面异步入队触发 DDNS 对账（不阻塞心跳主路径）；
   - 同时运行后台定时兜底扫描（间隔由 `NRE_DDNS_INTERVAL_MS` 控制，默认 `300000` ms 即 5 分钟），处理临时失败重试。
3. **凭据不落地到 Agent**：DNS API 凭据始终只留在控制面（Vault 或环境变量），永远不会下发给远程 Agent。

### 配置步骤

1. 安装并启用官方 `cloudflare-dns` 插件，在 **基础设施 → 多 DNS 凭证** 为你的根域名后缀添加服务商映射（或仅使用 Cloudflare 环境变量 `CF_TOKEN`）。
2. 进入 **节点管理 → 目标节点 → DDNS 配置**，填写需要更新的域名（例如 `home-node.example.com`）并启用 IPv4 / IPv6 更新。
3. 保存后可在节点详情中查看最新的 DDNS 同步状态、已写入 IP 与更新时间。

### 相关环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `ACME_DNS_PROVIDER` | 空 | 设为 `cf` 时启用 Cloudflare ACME DNS-01 生命周期（无论是 `cloudflare-dns` 插件的 `cloudflare` 映射还是 `CF_TOKEN` 环境变量兜底均需要设置；非 Cloudflare 插件服务商不需要设置此项） |
| `CLOUDFLARE_DNS_API_TOKEN`（别名 `CF_DNS_API_TOKEN`、`CF_TOKEN`、`CF_Token`） | 空 | 仅作为未命中插件映射时的 Cloudflare 全局兜底 Token |
| `NRE_DDNS_IP_PROBE_INTERVAL` | `5m` | Agent 探测公网 IP 的最小间隔 |
| `NRE_DDNS_TTL`（别名 `DDNS_TTL`） | `120` | DDNS 记录 TTL（秒） |
| `NRE_DDNS_TIMEOUT_MS`（别名 `DDNS_TIMEOUT_MS`） | `15000` | 单次 DNS API 请求超时（毫秒） |
| `NRE_DDNS_INTERVAL_MS`（别名 `DDNS_INTERVAL_MS`） | `300000` | 控制面 DDNS 后台兜底对账间隔（毫秒） |
| `NRE_DDNS_API_BASE`（别名 `DDNS_API_BASE`） | `https://api.cloudflare.com/client/v4` | Cloudflare API 基址覆盖 |
