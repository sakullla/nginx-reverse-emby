# Nginx-Reverse-Emby

**简体中文** | [English](./README_EN.md)

[![Docker Build](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml/badge.svg)](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/sakullla/nginx-reverse-emby?color=blue)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-brightgreen)](https://sakullla.github.io/nginx-reverse-emby/)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue)](./LICENSE)
[![GitHub Stars](https://img.shields.io/github/stars/sakullla/nginx-reverse-emby?style=social)](https://github.com/sakullla/nginx-reverse-emby/stargazers)

**通用 HTTP/HTTPS 反代 + L4 TCP/UDP 转发控制面板（纯 Go，不依赖 Nginx）——一台 VPS + 一个面板，把任意服务安全地发布到自己的域名，支持多节点、插件生态、多 DNS、告警与可观测性，无需手写配置文件。**

* **全功能 HTTP/HTTPS 反代** → 自动 ACME 证书、HTTP/3 (QUIC)、HTTP→HTTPS 重定向（301/308）、Basic Auth、自定义响应头 / 安全预设 / CORS 预检、上游 TLS/SNI/超时精细控制与断流续传
* **增强 L4 端口转发** → TCP/UDP 单端口与端口段映射（`offset`/`fixed`，单规则最多 1000 端口）、TCP TLS SNI 透传分流、多后端负载均衡、PROXY Protocol（含 `trusted_peers`）与 Relay 加密中继
* **开箱即用的引导与跨平台节点** → 支持 Bridge 端口映射 Compose（`docker-compose.bridge.yaml`）、首次启动 Web 初始化向导（一次性 `setup_code` 保护），以及 Linux / macOS / Windows 一键接入 Agent
* **官方插件生态与可观测性** → 内置 10 个官方签名插件（WAF、IP 策略、速率限制、多 DNS 凭证中心、Docker 应用、四层反向穿透、Shadowsocks 服务、文件共享、DoH、资源加速），配套 Secret Vault 告警通知中心、访问/审计/节点运行日志与 Prometheus 业务指标（支持只读 `NRE_METRICS_TOKEN`）

*Emby / Jellyfin 等媒体服务只是示例场景之一，规则与服务模型对任意 HTTP/HTTPS Web 应用与 TCP/UDP 端口通用。*

### 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

📖 [中文文档](https://sakullla.github.io/nginx-reverse-emby/) · 🌐 [English Docs](https://sakullla.github.io/nginx-reverse-emby/en/) · 🚀 [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) · 🐳 [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby) · ⭐ 觉得有用请 [给仓库点个 Star](https://github.com/sakullla/nginx-reverse-emby)

***

## 目录

* [它能做什么](#它能做什么)
* [5 分钟上手](#5-分钟上手)
* [手动部署与首次启动向导](#手动部署与首次启动向导)
* [加入更多节点](#加入更多节点)
* [安全须知](#安全须知)
* [文档导航](#文档导航)
* [本地开发](#本地开发)
* [参与贡献](#参与贡献)
* [许可证](#许可证)

## 它能做什么

| 能力 | 说明 |
| --- | --- |
| **HTTP / HTTPS 反代** | 按域名转发 Web 服务，支持 HTTP/3 (QUIC + `Alt-Svc`)、HTTP→HTTPS 自动跳转（301/308）、bcrypt Basic Auth、自定义响应头 / 安全预设（HSTS、`X-Frame-Options`、`Referrer-Policy`）/ CORS 预检、上游 TLS/SNI/超时与断流续传 |
| **L4 端口转发** | TCP / UDP 单端口与端口段转发（`offset`/`fixed`，单规则最多 1000 端口）、TCP TLS SNI 透传（不终止 TLS，按 ClientHello 分流）、PROXY Protocol（含 `trusted_peers`）、多后端负载均衡与代理入口 |
| **统一服务（Services）** | 以服务为中心编排入口、探测、证书、直连或 Relay 切换与退役确认，简化跨节点发布流程 |
| **多节点 Agent** | 本机 `local` 节点开箱即用；支持 Linux、macOS 与 Windows（PowerShell 一键 `/join-agent.ps1`）远程节点主动连接控制面，NAT / 内网环境无需公网 IP |
| **出口 Profile 与 Relay** | 规则可绑定 `direct`/`socks`/`http` 出口 Profile，或多层加密 Relay mTLS 隧道（TLS/TCP 与 QUIC） |
| **多 DNS 与 ACME 证书** | 支持 HTTP-01、Cloudflare 环境变量兜底及 `cloudflare-dns` 多 DNS 凭证中心（Cloudflare、阿里云、DNSPod、腾讯云、Route 53、DigitalOcean、Hetzner、Porkbun、Webhook）驱动的 DNS-01 自动签发续期与 DDNS |
| **官方插件生态** | 10 个签名官方插件：`waf`（Web 防火墙）、`ip-policy`（IP/GeoIP 策略）、`rate-limit`（GCRA 速率限制）、`cloudflare-dns`（多 DNS 凭证中心）、`docker-app`（Docker Compose 管理）、`reverse-l4`（四层反向穿透）、`shadowsocks-server`（Shadowsocks 服务与数据集分流）、`webdav`（文件共享）、`doh`（DNS over HTTPS）、`accelerator-sources`（Docker/GitHub/HF/npm 加速） |
| **告警通知中心** | 支持 Webhook、Telegram、SMTP、Bark 四类渠道，凭据统一存放在 Secret Vault；覆盖节点离线/恢复、流量额度告警/阻断/恢复、证书临期/续签失败与内部 PKI 告警，支持冷却去重、异步重试与投递历史 |
| **日志与 Prometheus 监控** | 节点本地有界 HTTP/L4 访问日志与进程运行日志按需经任务通道拉取、控制面全局操作审计日志，以及 `/api/metrics` 业务指标（支持只读 `NRE_METRICS_TOKEN`） |
| **流量统计与额度** | 按网卡统计流量，支持月度额度、超额阻断与计费周期（见 [流量额度](https://sakullla.github.io/nginx-reverse-emby/guides/traffic-quota)） |

默认运行时是 **纯 Go 控制面容器**，控制面和 Agent 都由 Go 实现，**不再依赖 Nginx**（项目名沿用历史名称）。

Linux 插件沙箱根据插件内存预算自动设置 Go 的 `GOMEMLIMIT`（预算的 75%，例如
512 MiB 预算对应 384 MiB），为线程栈和映射等保留余量，无需用户配置。受管网络插件
的空闲读、普通操作和连接回收分别限流，文件描述符额度独立于生命周期回调并发数。
3000 条 Shadowsocks 连接的隔离容量验收命令见 [TESTING.md](TESTING.md)。

## 5 分钟上手

### 准备

1. 一台能装 Docker 的 Linux VPS
2. （推荐）一个域名，DNS 已解析到这台 VPS
3. 后端服务地址，例如 `https://origin.example.net` 或 `http://192.168.1.100:8096`

先确认 VPS 自己能访问后端——这一步不通，后面的反代也一定不通：

```bash
curl -I https://origin.example.net
```

### 第 1 步：一键部署（推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

脚本会创建目录、生成随机 token 并启动服务；如果系统还没有 Docker Compose，会询问后自动安装。交互通常只有两步：

1. **面板域名**：DNS 已指向本机则填入；直接回车 = 临时 HTTP
2. **Cloudflare Token**（可选）：粘贴后自动用 DNS-01 申请证书；回车跳过则用 HTTP-01

> Cloudflare Token 权限需包含：`区域 / 区域 / 读取`、`区域 / DNS / 读取`、`区域 / DNS / 编辑`。**不要使用 Global API Key。**

结束时会打印 **访问地址** 和 **Panel token**（登录用的访问令牌），请妥善保存。

### 第 2 步：用访问令牌登录

用脚本输出的地址打开面板，输入 **Panel token** 登录。全新部署没有用户名和密码，只用这一条令牌。

暂时没有公网域名？先在你的电脑上开 SSH 隧道，再访问 `http://127.0.0.1:8080`：

```bash
ssh -L 8080:127.0.0.1:8080 root@<服务器 IP>
```

### 第 3 步：添加第一条规则

进入 **流量管理 → HTTP 规则**，节点选 `local`，添加规则：

| 字段   | 示例                           | 说明                       |
| ---- | ---------------------------- | ------------------------ |
| 入口域名 | `https://emby.example.com`   | 你访问用的域名；选 HTTPS 时会自动申请证书 |
| 后端地址 | `https://origin.example.net` | 真正的服务地址，带协议和端口           |
| 启用规则 | 开                            | 只有开启才会生效                 |

确认 DNS 已指向 VPS、防火墙放行 `80` / `443`。保存后 `local` 节点会自动同步配置。浏览器打开入口域名能看到后端页面，就说明跑通了。

**打不开？按顺序检查：**

1. DNS 是否解析到 VPS
2. 防火墙是否放行了 80 / 443
3. VPS 能否访问后端（上面的 `curl -I`）
4. 规则是否选了 `local` 并且已启用

也可在运行规则的节点上进行只读连通性检查（不修改配置、不下载视频）：

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream https://origin.example.net --frontend https://emby.example.com
```

请替换为自己的服务首页地址，不要带 token、用户名密码或签名参数。工具只验证当前机器的直连 HEAD 响应，不代表客户端播放正常，也不模拟 Relay 或出口代理。媒体服务请继续完成 [Emby / Jellyfin 播放验收](https://sakullla.github.io/nginx-reverse-emby/guides/emby-jellyfin)。

更多见 [故障排查](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting)。

> 💡 节点上如果已安装加速源等插件，后端里可直接选「插件提供商」，不必手填插件端口。第一次上手建议先用普通后端地址把链路跑通。图文步骤见 [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart)。

## 手动部署与首次启动向导

适合不想跑交互脚本、需要 Bridge 端口映射，或需要自定义 Compose 的场景。

### 方式 A：Bridge 端口映射 + Web 初始化向导（推荐给不适合 host 网络的环境）

如果宿主机（如 macOS / Windows Docker Desktop 或受限容器环境）不适合 `network_mode: host`，可以使用仓库提供的 [`docker-compose.bridge.yaml`](docker-compose.bridge.yaml)（默认映射 `8080`、`80`、`443/tcp`、`443/udp` 并配置 `host.docker.internal`）：

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

当数据目录为空且 `API_TOKEN`、`MASTER_REGISTER_TOKEN` 均留空时，控制面会自动进入**首次启动 Setup Mode** 并在容器日志打印一次性 `setup_code`：

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

打开面板 Web UI 输入该一次性安装码即可生成或自定义令牌，初始化 `<dataDir>/bootstrap.json`（权限 `0600`）与 Secret Vault 主密钥；完成后 Setup Mode 永久锁定。如果数据目录中已存在既有实例数据，系统会拒绝进入 Setup Mode。

### 方式 B：Host 网络手动 Compose

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

编辑 `docker-compose.yaml`（或写入 `.env`，参考 [`.env.example`](.env.example)），必须设置以下两个令牌——用 32 位以上随机字符串，且**互不相同**（`docker-compose.yaml` 默认使用 `${API_TOKEN:?...}` 与 `${MASTER_REGISTER_TOKEN:?...}` 必填插值；如需零环境变量直接进入 Web 初始化向导，请使用上面的 [`docker-compose.bridge.yaml`](docker-compose.bridge.yaml)，或在自建 `docker-compose.yaml` 中将 `:?` 改为 `:-`）：

```yaml
environment:
  API_TOKEN: <面板登录令牌>
  MASTER_REGISTER_TOKEN: <远程节点注册令牌>
  NRE_TIMEZONE: Asia/Shanghai
```

启动：

```bash
docker compose up -d
```

Host 模式默认只监听本机 `127.0.0.1:8080`。首次访问用上面的 SSH 隧道打开，用 `API_TOKEN` 登录。

<details>
<summary><b>可选：Secret Vault 主密钥</b></summary>

Compose 中的 `PANEL_VAULT_MASTER_KEY` 留空时会从 `API_TOKEN` 派生。若之后可能更换 `API_TOKEN`，建议提前固定一个显式主密钥：

```yaml
environment:
  PANEL_VAULT_MASTER_KEY: <openssl rand -hex 32 的输出>
  PANEL_VAULT_KEY_ID: primary
```

把 token / key 放在 `.env` 时，请将文件权限设为 `0600`。细节见 [部署指南](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy)。

</details>

<details>
<summary><b>托管证书续签参数</b></summary>

托管证书默认每 24 小时扫描一次；单张 ACME 签发或续签默认最多运行 60 分钟，超时会记录失败并继续处理其他证书。可通过 `NRE_MANAGED_CERT_RENEW_INTERVAL` 和 `NRE_MANAGED_CERT_ACME_TIMEOUT` 调整。

</details>

### 给面板自身上 HTTPS

一键脚本填写域名后会尽量自动完成。手动部署时，登录后加一条自代理规则：

| 字段   | 示例                          |
| ---- | --------------------------- |
| 入口域名 | `https://panel.example.com` |
| 后端地址 | `http://127.0.0.1:8080`     |

确认防火墙放行 `80` / `443`。证书申请成功后，在 Compose 中设置并重新 `docker compose up -d`：

```yaml
environment:
  NRE_PUBLIC_URL: https://panel.example.com
  NRE_TRUST_FORWARDED_HEADERS: "true"
```

这样加入节点的命令和 Agent 更新地址都会走 HTTPS。

> `NRE_TRUST_FORWARDED_HEADERS` 仅在上游代理（如这里的 local Agent）会清洗并重写 `X-Forwarded-*` 时开启。

### 非交互部署

CI 或已知全部参数时：

```bash
# 已有 HTTPS 面板地址（外部反代）：
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | \
  sh -s -- --public-url https://panel.example.com --cf-token YOUR_CF_TOKEN --yes --non-interactive

# 由本机申请证书并自代理（DNS 已指向本机）：
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | \
  sh -s -- --domain panel.example.com --cf-token YOUR_CF_TOKEN --yes --non-interactive
```

也可用环境变量 `API_TOKEN`、`MASTER_REGISTER_TOKEN`、`CF_TOKEN`、`NRE_DOMAIN`、`NRE_NONINTERACTIVE=1` 达到同样效果。`--domain` / `NRE_DOMAIN` 与交互模式一样会执行部署前预检。

## 加入更多节点

面板所在机器默认已有 `local` 节点，单机使用时所有规则选 `local` 就够了。要在其它服务器上跑代理：

1. 打开面板 **节点管理**
2. 点击 **加入节点**
3. 选择 **Linux / macOS / Windows**，复制对应的一键命令到目标机执行

Agent 会主动连接面板拉取配置，因此即使节点在内网或 NAT 后面也能工作。Windows 节点支持 PowerShell 一键脚本 `/join-agent.ps1`（自动校验 `windows/amd64` 或 `windows/arm64` 二进制 SHA-256 清单、收紧 ACL 并注册后台计划任务 / 服务）：

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
```

详细参数与卸载命令见 [Agent 指南](https://sakullla.github.io/nginx-reverse-emby/guides/agents)。

### 远程 Agent 后量子自动迁移

升级控制面和 Agent 后，在 **证书中心 → 内部 PKI** 点击一次 **启用自动迁移**。已登记节点沿用原 HTTP 或 HTTPS 地址和身份。切换时，使用旧 Relay 会话的播放或长连接可能需要重连。见 [升级与恢复](docs-site/operations/internal-pki.md#远程-agent-后量子切换)。

## 安全须知

* **令牌要足够长且随机**：`API_TOKEN` 与 `MASTER_REGISTER_TOKEN` 用 32 位以上随机字符串，两者不能相同。
* **尽快启用 HTTPS**：临时 HTTP 的随机路径只能降低被扫到的概率，**不能替代 HTTPS 和足够长的随机令牌**。
* **不要提交敏感信息**：真实 token、证书、私钥以及 `./data` 运行数据目录，都不要上传到 Git 或网盘。
* **Cloudflare 用最小权限 API Token**，不要用 Global API Key。

## 文档导航

完整中文文档：**<https://sakullla.github.io/nginx-reverse-emby/>** · English Docs: **<https://sakullla.github.io/nginx-reverse-emby/en/>**

| 目标 | 中文文档 | English |
| --- | --- | --- |
| 跑通第一条反代 | [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) | [Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) |
| 部署指南（Bridge / 向导） | [部署指南](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy) | [Deployment](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy) |
| 统一服务接入 | [统一服务（Services）](https://sakullla.github.io/nginx-reverse-emby/guides/services) | [Services](https://sakullla.github.io/nginx-reverse-emby/en/guides/services) |
| 配置 HTTP / HTTPS 规则 | [HTTP 反向代理](https://sakullla.github.io/nginx-reverse-emby/guides/http-rules) | [HTTP Proxy](https://sakullla.github.io/nginx-reverse-emby/en/guides/http-rules) |
| 配置 L4 端口段与 SNI 转发 | [L4 端口转发](https://sakullla.github.io/nginx-reverse-emby/guides/l4-rules) | [L4 Forwarding](https://sakullla.github.io/nginx-reverse-emby/en/guides/l4-rules) |
| 官方插件生态（全部 10 款） | [官方插件生态](https://sakullla.github.io/nginx-reverse-emby/guides/plugins) | [Official Plugins](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins) |
| 出口 Profile 与 Relay 组网 | [出口 Profile 与 Relay](https://sakullla.github.io/nginx-reverse-emby/guides/egress-profiles) | [Egress & Relay](https://sakullla.github.io/nginx-reverse-emby/en/guides/egress-profiles) |
| 多 DNS、DDNS 与证书 | [多 DNS 与 DDNS](https://sakullla.github.io/nginx-reverse-emby/guides/multi-dns-ddns) / [证书与 HTTPS](https://sakullla.github.io/nginx-reverse-emby/guides/certificates) | [Multi-DNS & DDNS](https://sakullla.github.io/nginx-reverse-emby/en/guides/multi-dns-ddns) / [Certificates](https://sakullla.github.io/nginx-reverse-emby/en/guides/certificates) |
| 多节点与 Windows Agent | [Agent 指南](https://sakullla.github.io/nginx-reverse-emby/guides/agents) | [Agent Nodes](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) |
| 告警通知中心 | [告警通知中心](https://sakullla.github.io/nginx-reverse-emby/guides/alerts) | [Alert Center](https://sakullla.github.io/nginx-reverse-emby/en/guides/alerts) |
| 访问 / 审计日志与 Prometheus | [日志与监控](https://sakullla.github.io/nginx-reverse-emby/guides/observability) | [Observability](https://sakullla.github.io/nginx-reverse-emby/en/guides/observability) |
| 流量统计与额度 | [流量额度](https://sakullla.github.io/nginx-reverse-emby/guides/traffic-quota) | [Traffic Quota](https://sakullla.github.io/nginx-reverse-emby/en/guides/traffic-quota) |
| 备份恢复与排障 | [备份恢复](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore) / [故障排查](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting) | [Troubleshooting](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting) |

环境变量全表、内部 PKI、revision 异步生效、热升级等运维与内部机制内容均在文档站，本 README 不展开。

## 本地开发

```bash
# 前端
cd panel/frontend && npm ci && npm run dev

# 控制面
cd panel/backend-go && go test ./... && go run ./cmd/nre-control-plane

# Agent
cd go-agent && go test ./...

# 镜像
docker build -t nginx-reverse-emby .

# 文档站（源码在 docs-site/）
cd docs-site && npm ci && npm run dev
```

## 参与贡献

HTTP / L4 的本地 Docker 高延迟与多跳验证见 [转发测试说明](scripts/http-relay-perf/README.md)；测试专用 `HARNESS_VERIFY`、`HARNESS_DELAY_*`、`HARNESS_RELAY_TRANSPORT` 等参数及实测限制也在该目录，均不改变生产 Agent 配置。

* 遇到问题或有功能建议：请提交 [Issue](https://github.com/sakullla/nginx-reverse-emby/issues)（附上部署方式与相关日志，注意脱敏 token）
* 欢迎提交 [Pull Request](https://github.com/sakullla/nginx-reverse-emby/pulls) 改进代码或文档
* ⭐ 如果这个项目帮到了你，[点个 Star](https://github.com/sakullla/nginx-reverse-emby) 就是最好的支持，也能让更多人发现它

## 许可证

本项目基于 GNU General Public License v3.0 授权发布，详见 [LICENSE](./LICENSE)。
