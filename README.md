# Nginx-Reverse-Emby

**简体中文** | [English](./README_EN.md)

[![Docker Build](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml/badge.svg)](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/sakullla/nginx-reverse-emby?color=blue)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-brightgreen)](https://sakullla.github.io/nginx-reverse-emby/)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue)](./LICENSE)
[![GitHub Stars](https://img.shields.io/github/stars/sakullla/nginx-reverse-emby?style=social)](https://github.com/sakullla/nginx-reverse-emby/stargazers)

**以服务中心为核心的纯 Go 反向代理与端口转发控制面板（不依赖 Nginx）——一台 VPS + 一个面板，按场景发布网站（HTTP/HTTPS）与端口（TCP/UDP）服务，自动处理直连/Relay 路径与 HTTPS 证书，同时保留完整高级能力、多节点、官方插件生态、多 DNS、告警与可观测性。**

* **统一服务中心（网站 + 端口）** → 从「发布网站」或「转发端口」出发，向导式一键发布并支持发布前后端测通、域名 DNS 预检与实时进度流；自动规划直连或单跳加密 Relay、自动复用/签发 ACME 证书；全部高级选项在同一服务内渐进展开且能力零丢失
* **全功能网站服务（HTTP / HTTPS）** → 自动 HTTPS 与 HTTP→HTTPS 跳转（默认开启）、单服务 HTTP/3 (QUIC)、bcrypt Basic Auth、自定义请求/响应头、安全头预设、CORS 预检、上游 TLS/SNI/超时、Rillight 媒体加速与流式恢复
* **全功能端口服务（TCP / UDP / TCP+UDP）** → 单端口与连续端口段（`offset`/`fixed`，单服务最多 1000 端口），支持 **TCP + UDP 同步发布**、TCP TLS SNI 共享 443 透传、SOCKS/HTTP 代理入口与鉴权、PROXY Protocol（含 `trusted_peers`）、多后端负载均衡与多跳加密 Relay
* **开箱即用与全原生跨平台** → Linux 一键 Host 脚本 / Bridge Compose（`docker-compose.bridge.yaml`），以及 **Windows 原生免 Docker 控制面**（零 CGO、内置前端与 `local` 节点、PowerShell 一键注册 Windows 服务）+ 一次性安装码 Web 初始化向导；支持 Linux / macOS / Windows 远程节点主动接入（NAT 后无需公网 IP）
* **官方插件生态与可观测性** → 10 款签名官方插件（WAF、IP 策略、速率限制、多 DNS 凭证中心、Docker 应用、四层反向穿透、Shadowsocks 服务、文件共享、DoH、资源加速），策略直接绑定服务；配套 Secret Vault 告警中心、按 `service_id` 检索的访问/运行/审计日志与 Prometheus 业务指标（只读 `NRE_METRICS_TOKEN`）

*Emby / Jellyfin 等媒体服务只是示例场景之一，服务中心模型对任意 HTTP/HTTPS Web 应用与 TCP/UDP 端口通用。*

> ⚠️ **从旧版升级？** 本版本将旧规则体系一次性自动迁移至统一服务中心（先自动备份、再事务转换与投影等价自检），并升级 Agent 同步协议至 v2。升级前请先阅读 [**服务中心升级与迁移指南**](https://sakullla.github.io/nginx-reverse-emby/operations/upgrade-service-center)。

### 一键安装

**Linux VPS（Docker）：**

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

**Windows 原生（免 Docker，PowerShell）：**

```powershell
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -InstallService -ConfigureFirewall
```

📖 [中文文档](https://sakullla.github.io/nginx-reverse-emby/) · 🌐 [English Docs](https://sakullla.github.io/nginx-reverse-emby/en/) · 🚀 [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) · 🔄 [升级指南](https://sakullla.github.io/nginx-reverse-emby/operations/upgrade-service-center) · 🐳 [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby) · ⭐ 觉得有用请 [给仓库点个 Star](https://github.com/sakullla/nginx-reverse-emby)

***

## 目录

* [界面预览](#界面预览)
* [它能做什么](#它能做什么)
* [5 分钟上手](#5-分钟上手)
* [Windows 原生部署（免 Docker）](#windows-原生部署免-docker)
* [手动部署与首次启动向导](#手动部署与首次启动向导)
* [加入与升级更多节点](#加入与升级更多节点)
* [安全须知](#安全须知)
* [文档导航](#文档导航)
* [本地开发](#本地开发)
* [参与贡献](#参与贡献)
* [许可证](#许可证)

## 界面预览

| 集群概览 | 统一服务中心（网站 + 端口） |
| --- | --- |
| ![集群概览](./docs-site/public/screenshots/panel-dashboard.png) | ![统一服务中心](./docs-site/public/screenshots/panel-services-list.png) |

| 场景化服务创建向导 | 服务详情与连通链路图 |
| --- | --- |
| ![服务创建向导](./docs-site/public/screenshots/panel-service-wizard-web.png) | ![服务详情与连通链路图](./docs-site/public/screenshots/panel-service-detail.png) |

## 它能做什么

| 能力 | 说明 |
| --- | --- |
| **统一服务中心（Services）** | 面板唯一业务入口（**服务**），统一承载网站服务与端口服务；提供全屏向导、干跑预览、连通链路图、检查项与客户端确认、自动替换/平滑切换入口以及共享资源保护删除 |
| **网站服务（HTTP / HTTPS）** | 按域名发布 Web 应用，自动 ACME 证书（签发失败不静默降级）、默认开启 HTTP→HTTPS 跳转（301/308）、单服务 HTTP/3 (QUIC)、bcrypt Basic Auth、响应头/安全头预设/CORS、上游 TLS/SNI/超时、Rillight 播放加速与流式恢复 |
| **端口服务（TCP / UDP）** | 单端口与连续端口段（`offset`/`fixed`，最多 1000 端口）、TCP TLS SNI 共享 443 透传、SOCKS/HTTP 代理入口与鉴权、PROXY Protocol（`decode`/`send`/`trusted_peers`）与多后端负载均衡 |
| **自动路径与 Relay（高级）** | 入口与服务侧节点自动判定直连或单跳 Relay（`127.0.0.1`/私网地址按服务侧节点解析）；专用监听器自动管理与清理，多跳 mTLS 隧道与出口 Profile 位于 **高级** 分组 |
| **多节点 Agent** | 本机 `local` 节点开箱即用；支持 Linux、macOS 与 Windows（PowerShell 一键 `/join-agent.ps1`）远程节点主动出站连接控制面；内置 Agent 协议 v2 版本门控，旧节点保留配置等待升级 |
| **多 DNS 与 ACME 证书** | 支持 HTTP-01、Cloudflare 环境变量兜底及 `cloudflare-dns` 多 DNS 凭证中心（10 种服务商）驱动的 DNS-01 自动签发续期与 DDNS；证书页直接展示关联服务 |
| **官方插件生态** | 10 款签名官方插件：`waf`、`ip-policy`、`rate-limit`（策略直接绑定服务 `service_id`）、`cloudflare-dns`、`docker-app`、`reverse-l4`、`shadowsocks-server`、`webdav`、`doh`、`accelerator-sources` |
| **告警通知与全链路观测** | Secret Vault 加密的 Webhook / Telegram / SMTP / Bark 告警（附带受影响服务）；按 `service_id` 过滤的节点本地有界访问日志、运行日志、控制面审计日志与 Prometheus 业务指标（只读 `NRE_METRICS_TOKEN`） |
| **流量统计与额度** | 节点级网卡流量额度/超额阻断 + 服务级流量趋势，支持计费周期与手动校准（见 [流量统计与额度](https://sakullla.github.io/nginx-reverse-emby/guides/traffic-quota)） |

默认运行时是 **纯 Go 控制面容器**，控制面和 Agent 都由 Go 实现，**不再依赖 Nginx**（项目名沿用历史名称）。

Linux 插件沙箱根据插件内存预算自动设置 Go 的 `GOMEMLIMIT`（预算的 75%，例如 512 MiB 预算对应 384 MiB），为线程栈和映射等保留余量，无需用户配置。受管网络插件的空闲读、普通操作和连接回收分别限流，文件描述符额度独立于生命周期回调并发数。3000 条 Shadowsocks 连接的隔离容量验收命令见 [TESTING.md](TESTING.md)。

## 5 分钟上手

### 准备

1. 一台能装 Docker 的 Linux VPS（或支持 Docker Compose 的机器）
2. （推荐）一个域名，DNS 已解析到入口节点，放行 TCP `80` / `443`
3. 后端服务地址，例如网站 `http://127.0.0.1:8096` 或端口服务 `127.0.0.1:25565`

### 第 1 步：一键部署（推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

脚本会创建目录、生成随机令牌并启动控制面及内置 `local` 节点。交互通常只有两步：

1. **面板域名**：DNS 已指向本机则填入；直接回车 = 临时 HTTP
2. **Cloudflare Token**（可选）：粘贴后自动用 DNS-01 申请证书；回车跳过则用 HTTP-01

> Cloudflare Token 权限需包含：`区域 / 区域 / 读取`、`区域 / DNS / 读取`、`区域 / DNS / 编辑`。**不要使用 Global API Key。**

结束时会打印 **访问地址** 和 **Panel token**，请妥善保存。

在同一安装目录重跑脚本时，默认沿用已保存的地址、镜像、时区和令牌。需要换域名时传入 `--domain panel.example.com`，使用外部反代时传入 `--public-url https://panel.example.com`。脚本会先校验 Compose 配置，下载或校验失败时保留原配置。域名无效会直接退出，留空才会在首次安装时启用临时 HTTP。

控制面镜像使用 Alpine，包含 CA 证书、时区数据和六个平台的压缩 Agent。自编译的进程插件建议使用静态链接。依赖 glibc 的程序需先确认与 Alpine 兼容。

### 第 2 步：用访问令牌登录

打开脚本输出的地址，输入 **Panel token** 登录。暂时没有公网域名时，可在本地开 SSH 隧道访问 `http://127.0.0.1:8080`：

```bash
ssh -L 8080:127.0.0.1:8080 root@<服务器 IP>
```

首次登录后，**概览** 页会展示数据驱动的 **新手引导清单**（检查在线节点 → 发布第一个服务 → 验证访问）。

### 第 3 步：发布第一个网站服务（HTTP / HTTPS）

进入左侧导航 **服务 → 发布服务**（`/services/new`）：

1. 选择 **发布网站（HTTP / HTTPS）**（可选 Emby / Jellyfin、NAS、网站/API 等模板）。
2. **入口节点** 选 `local`，**后端地址** 填 `http://127.0.0.1:8096`（或 `https://origin.example.net`）。
3. **访问地址** 选 `https://` 并填写 `app.example.com`。
4. **路径与 HTTPS** 保持默认（自动路径、自动准备 HTTPS 证书、默认开启 HTTP→HTTPS 跳转；`pass_proxy_headers` 默认关闭，可在高级设置按需开启）。
5. 点击 **预览计划并继续** 核对试算结果，点击 **确认并发布服务**。等待状态变为 **运行中** 后即可在浏览器打开访问。

### 第 4 步：发布第一个端口服务（TCP / UDP，可选）

同样在 **服务 → 发布服务** 中选择 **转发端口（TCP / UDP）**：选择模板（如 SSH、游戏服、端口段、TLS SNI 共享 443 或代理入口），填写入口节点、对外端口与后端 `host:port`，预览计划并发布。确认防火墙放行对应端口后，用外部客户端测试连通性（如 `nc -vz <服务器 IP> 25565`）。

**打不开？可在入口节点执行只读连通性检查（网站服务）或在服务详情页「诊断」标签直接在线诊断：**

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream https://origin.example.net --frontend https://app.example.com
```

媒体服务请继续完成 [Emby / Jellyfin 播放验收](https://sakullla.github.io/nginx-reverse-emby/guides/emby-jellyfin)；更多排障见 [排障指南](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting)。

## Windows 原生部署（免 Docker）

控制面（`nre-control-plane.exe`）支持在 **Windows（`amd64` / `arm64`）** 脱离 Docker 独立运行：纯 Go 无 CGO、内嵌生产前端与内置 `local` Agent，并使用纯 Go SQLite 存储，自动对数据目录与 `bootstrap.json` 施加受限 NTFS ACL 保护。

### 一键安装、升级与卸载

在 **管理员 PowerShell** 中运行（自动校验 SHA-256、注册开机自启原生 Windows 服务并可选放行面板防火墙端口）：

```powershell
# 1) 推荐：管理员安装为原生 Windows 服务并放行面板端口
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -InstallService -ConfigureFirewall

# 2) 仅本机访问 / 跳过自动防火墙配置
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -ListenAddr '127.0.0.1:8080' -SkipFirewall

# 3) 升级（保留数据与配置）
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -Upgrade

# 4) 卸载（默认保留数据库与 bootstrap.json，追加 -PurgeData 可彻底清理数据目录）
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -Uninstall
```

安装完成后终端会输出 **Web UI 访问地址**（默认 `http://127.0.0.1:8080`）与一次性 **Setup Code**，无需手写 `.env`；打开浏览器完成初始化即可直接用内置 `local` 节点发布服务。

> **离线 / 慢网安装**：从 [Releases](https://github.com/sakullla/nginx-reverse-emby/releases) 下载对应架构的 `nre-control-plane-windows-{amd64|arm64}.zip` 并对照 `SHA256SUMS.txt` 校验，解压后执行 `.\deploy-panel.ps1 -LocalBinaryPath .\nre-control-plane-windows-amd64.zip -InstallService`（或将脚本与解压出的 `.exe` / `.manifest.json` 置于同目录直接运行）。

### 运行模式与数据目录说明

| 模式 | 默认数据目录 | 开机常驻 | 防火墙与特权端口 |
| --- | --- | --- | --- |
| **管理员原生 Windows 服务**（`-InstallService`） | `%ProgramData%\nre-panel` | 系统开机即后台运行（SCM 管理，无需 NSSM） | 支持 `-ConfigureFirewall` 自动创建/卸载清理 `NRE-Panel-*` 规则，可绑定 `80`/`443` |
| **普通用户计划任务**（非管理员自动回退或 `-InstallTask`） | `%LOCALAPPDATA%\nre-panel` | 当前用户登录后启动 | 无法自动修改 Windows 防火墙，绑定 `80`/`443` 可能受权限限制 |

### Windows 防火墙、本地运维命令与常见排障

* **本地运维子命令**（控制面与 Agent 均内置）：
  ```powershell
  # 控制面（默认位于数据目录 bin\nre-control-plane.exe）
  & "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" status
  & "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" logs --lines 100
  & "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" diagnose

  # Windows 远程 Agent
  & "$env:ProgramData\nre-agent\bin\nre-agent.exe" --env-file "$env:ProgramData\nre-agent\agent.env" status
  & "$env:ProgramData\nre-agent\bin\nre-agent.exe" --env-file "$env:ProgramData\nre-agent\agent.env" logs --lines 100
  & "$env:ProgramData\nre-agent\bin\nre-agent.exe" --env-file "$env:ProgramData\nre-agent\agent.env" diagnose
  ```
* **防火墙规则管理**：安装脚本仅管理固定前缀的入站规则（控制面 `NRE-Panel-*`、Agent `NRE-Agent-*`），卸载时精准清理，不触碰其他已有规则。发布业务服务后，可在发布表单预检区或服务详情页一键复制针对 Windows 的放行命令，例如：
  ```powershell
  New-NetFirewallRule -DisplayName "NRE-Service-TCP-25565" -Direction Inbound -Protocol TCP -LocalPort 25565 -Action Allow
  ```
* **80 / 443 端口被占用（`WSAEADDRINUSE`）**：Windows 常见原因是 `HTTP.sys`（PID 4）、IIS 或 SQL Server Reporting Services 占用了 80/443。可执行 `netstat -ano | findstr :80`（或 `:443`）与 `netsh http show servicestate` 排查，停止占用服务或改用其他监听端口。
* **端口访问被拒绝（`WSAEACCES`）**：除权限不足外，常见原因是端口落入 Hyper-V / WSL2 / WinNAT 保留端口段。可执行 `netsh interface ipv4 show excludedportrange protocol=tcp` 查看排除段，更换业务端口或在面板诊断页查看提示。
* **Windows 插件能力边界**：核心 HTTP/HTTPS/TCP/UDP/Relay 转发与 `wasm-policy` 插件在 Windows 原生可用；依赖 Linux 进程沙箱的 `rpc-service` 插件仅支持 Linux 节点，面板会在部署前自动拦截并提示原因。

## 手动部署与首次启动向导

### 方式 A：Bridge 端口映射 + Web 初始化向导（推荐给不适合 host 网络的环境）

[`docker-compose.bridge.yaml`](docker-compose.bridge.yaml) 默认映射 `8080`、`80`、`443/tcp`、`443/udp` 并配置 `host.docker.internal`：

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

当 `./data` 为空且 `API_TOKEN`、`MASTER_REGISTER_TOKEN` 均留空时，控制面自动进入 **首次启动 Setup Mode** 并在日志打印一次性 `setup_code`：

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

打开面板 Web UI 输入该安装码即可生成令牌并初始化 `data/bootstrap.json`（`0600`）与 Secret Vault 主密钥；完成后 Setup Mode 永久锁定。

### 方式 B：Host 网络手动 Compose

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

在 `.env`（参考 [`.env.example`](.env.example)，执行 `chmod 600 .env`）中设置两个互不相同的 32 位以上随机令牌（`API_TOKEN`、`MASTER_REGISTER_TOKEN`），然后 `docker compose up -d`。Host 模式默认只监听 `127.0.0.1:8080`，首次通过 SSH 隧道登录。

### 给面板自身启用 HTTPS

登录后在 **服务 → 发布服务** 发布一条网站服务：入口节点 `local`，访问地址 `https://panel.example.com`，后端地址 `http://127.0.0.1:8080`。证书生效后在 Compose 中设置：

```yaml
environment:
  NRE_PUBLIC_URL: https://panel.example.com
  NRE_TRUST_FORWARDED_HEADERS: "true"
```

### 非交互部署

```bash
# 由本机申请证书并自代理（DNS 已指向本机）：
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | \
  sh -s -- --domain panel.example.com --cf-token YOUR_CF_TOKEN --yes --non-interactive
```

## 加入与升级更多节点

面板默认内置 `local` 节点。要在其他服务器上跑代理：

1. 打开左侧导航 **节点 → 加入节点**
2. 选择 **Linux / macOS / Windows**，复制附带一次性登记令牌的命令到目标机执行

Agent 主动出站连接控制面，NAT / 内网环境无需开放入站管理端口。Windows 节点支持 PowerShell 一键加入（管理员可追加 `-ConfigureFirewall` 自动创建 `NRE-Agent-*` 入站规则，或 `-SkipFirewall` 跳过；非管理员会自动回退当前用户计划任务）：

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService -ConfigureFirewall
```

若节点在升级控制面后显示 **需升级**（等待支持协议 v2 的 Agent）：
- **Linux**：运行 `curl -fsSL https://<面板地址>/panel-api/public/join-agent.sh | sudo sh -s -- repair-systemd` 或在面板通过版本策略热升级；
- **Windows** 可在原安装账户的 PowerShell 中运行以下命令。原生服务需管理员权限，计划任务安装请追加 `-InstallTask`，自定义目录请追加 `-DataDir 'D:\NRE Agent'`。

  ```powershell
  & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -Upgrade
  ```

- **macOS** 从 `/panel-api/public/agent-assets/` 下载对应架构的二进制和清单，核对 SHA-256 后替换并重启服务。

带宽受限时，可从 [Releases](https://github.com/sakullla/nginx-reverse-emby/releases) 选择匹配平台和架构的安装包。Windows 使用 `.zip`，Linux 和 macOS 使用 `.tar.gz`。对照 `SHA256SUMS.txt` 核验后解压，保留脚本、二进制和 `.manifest.json` 在同一目录。使用解压出的脚本并传入面板地址和登记参数即可复用本地二进制。节点登记仍需连接面板。

### 远程 Agent 后量子自动迁移

升级控制面和 Agent 后，在 **高级 → 内部 PKI** 点击一次 **启用自动迁移**。详见 [内部 PKI 运维](https://sakullla.github.io/nginx-reverse-emby/operations/internal-pki)。

## 服务健康、恢复与 MCP

在服务设置中为网站或 TCP 后端启用周期检查。先观察各目标的检查结果和耗时，再决定是否开启异常隔离。两项默认关闭。启用前请升级入口节点。编辑同一服务发生冲突时可比较双方改动，管理员也可从服务历史预览并恢复单项配置。

在设置中启用 MCP，给每个 AI 客户端单独签发凭据，先限定为测试服务和只读权限。在客户端配置 Streamable HTTP 地址 `https://panel.example.com/mcp`，将凭据作为 Bearer 令牌传递。授权写入后，AI 可以直接变更配置。可随时撤销凭据并在面板查询审计。升级脚本调用已有服务写接口时，请先读取版本并发送 `If-Match`。

参阅[接口、权限表和恢复演练](docs-site/reference/api.md)。

## 安全须知

* **令牌要足够长且随机**：`API_TOKEN` 与 `MASTER_REGISTER_TOKEN` 用 32 位以上随机字符串，两者不能相同。
* **尽快启用 HTTPS**：临时 HTTP 的随机路径不能替代 HTTPS 和强令牌。
* **不要提交敏感信息**：`.env`、`./data`、证书私钥与未加密备份不要上传到 Git 或公开网盘。
* **最小权限原则**：DNS 使用最小权限 API Token；Prometheus 使用只读 `NRE_METRICS_TOKEN`。

## 文档导航

完整中文文档：**<https://sakullla.github.io/nginx-reverse-emby/>** · English Docs: **<https://sakullla.github.io/nginx-reverse-emby/en/>**

| 目标 | 中文文档 | English |
| --- | --- | --- |
| 5 分钟发布网站与端口服务 | [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) | [Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) |
| 部署指南（Host / Bridge / 向导） | [部署指南](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy) | [Deployment](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy) |
| 服务中心总览与生命周期 | [服务中心总览](https://sakullla.github.io/nginx-reverse-emby/guides/services) | [Service Center](https://sakullla.github.io/nginx-reverse-emby/en/guides/services) |
| 发布网站服务（HTTP / HTTPS） | [网站服务指南](https://sakullla.github.io/nginx-reverse-emby/guides/services-web) | [Web Services](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-web) |
| 发布端口服务（TCP / UDP / SNI） | [端口服务指南](https://sakullla.github.io/nginx-reverse-emby/guides/services-port) | [Port Services](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-port) |
| 全部高级设置与字段约束 | [高级设置与字段参考](https://sakullla.github.io/nginx-reverse-emby/guides/services-advanced) | [Advanced Fields](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-advanced) |
| 从旧版升级与破坏性变更 | [服务中心升级指南](https://sakullla.github.io/nginx-reverse-emby/operations/upgrade-service-center) | [Upgrade Guide](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center) |
| REST API 完整参考 | [服务与控制面 API](https://sakullla.github.io/nginx-reverse-emby/reference/api) | [API Reference](https://sakullla.github.io/nginx-reverse-emby/en/reference/api) |
| 官方插件生态（全部 10 款） | [官方插件生态](https://sakullla.github.io/nginx-reverse-emby/guides/plugins) | [Official Plugins](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins) |
| Relay（高级）与出口 Profile | [Relay 隧道](https://sakullla.github.io/nginx-reverse-emby/guides/relay) / [出口 Profile](https://sakullla.github.io/nginx-reverse-emby/guides/egress-profiles) | [Relay Tunnels](https://sakullla.github.io/nginx-reverse-emby/en/guides/relay) / [Egress Profiles](https://sakullla.github.io/nginx-reverse-emby/en/guides/egress-profiles) |
| 节点、证书与多 DNS / DDNS | [节点管理](https://sakullla.github.io/nginx-reverse-emby/guides/agents) / [证书](https://sakullla.github.io/nginx-reverse-emby/guides/certificates) / [多 DNS](https://sakullla.github.io/nginx-reverse-emby/guides/multi-dns-ddns) | [Agents](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) / [Certificates](https://sakullla.github.io/nginx-reverse-emby/en/guides/certificates) / [Multi-DNS](https://sakullla.github.io/nginx-reverse-emby/en/guides/multi-dns-ddns) |
| 告警、日志与 Prometheus | [告警中心](https://sakullla.github.io/nginx-reverse-emby/guides/alerts) / [日志与监控](https://sakullla.github.io/nginx-reverse-emby/guides/observability) | [Alerts](https://sakullla.github.io/nginx-reverse-emby/en/guides/alerts) / [Observability](https://sakullla.github.io/nginx-reverse-emby/en/guides/observability) |
| 备份恢复与排障 | [备份与恢复](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore) / [排障指南](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting) | [Backup & Restore](https://sakullla.github.io/nginx-reverse-emby/en/operations/backup-restore) / [Troubleshooting](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting) |

## 本地开发

```bash
# 前端
cd panel/frontend && npm ci && npm run dev

# 控制面
cd panel/backend-go && go test -short ./... && go run ./cmd/nre-control-plane

# Agent
cd go-agent && go test -short ./...

# 镜像
docker build -t nginx-reverse-emby .

# 文档站（源码在 docs-site/）
cd docs-site && npm ci && npm run dev
```

## 参与贡献

HTTP / L4 的本地 Docker 高延迟与多跳验证见 [转发测试说明](scripts/http-relay-perf/README.md)；测试专用 `HARNESS_VERIFY`、`HARNESS_DELAY_*`、`HARNESS_RELAY_TRANSPORT` 等参数及实测限制也在该目录，均不改变生产 Agent 配置。

* 遇到问题或有功能建议：请提交 [Issue](https://github.com/sakullla/nginx-reverse-emby/issues)（附上部署方式与脱敏日志）
* 欢迎提交 [Pull Request](https://github.com/sakullla/nginx-reverse-emby/pulls) 改进代码或文档
* ⭐ 如果这个项目帮到了你，[点个 Star](https://github.com/sakullla/nginx-reverse-emby) 就是最好的支持

## 许可证

本项目基于 GNU General Public License v3.0 授权发布，详见 [LICENSE](./LICENSE)。
