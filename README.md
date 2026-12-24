<div align="center">

# Nginx-Reverse-Emby (NRE)

**开源、轻量、纯 Go 驱动的反向代理与多节点端口转发面板**

5 分钟为 **Emby / Jellyfin 媒体库**、网站、API 或游戏服务器配上 **自动 HTTPS** 与 **多节点加密中继** —— 无需安装和手写 Nginx 配置。

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-2563eb.svg)](./LICENSE)
[![Runtime: Pure Go](https://img.shields.io/badge/Runtime-Pure%20Go-00ADD8.svg)](https://go.dev/)
[![Docker Hub](https://img.shields.io/docker/v/sakullla/nginx-reverse-emby?sort=semver&label=Docker%20Hub&color=2496ED)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Releases](https://img.shields.io/github/v/release/sakullla/nginx-reverse-emby?label=Release&color=16a34a)](https://github.com/sakullla/nginx-reverse-emby/releases)
[![Docs](https://img.shields.io/badge/Docs-帮助中心-7c3aed.svg)](https://sakullla.github.io/nginx-reverse-emby/)

**简体中文** · [English](./README_EN.md) · [在线文档](https://sakullla.github.io/nginx-reverse-emby/) · [5 分钟快速开始](#-5-分钟快速开始) · [场景选择](#-部署场景选择) · [常见问题](#-新手-faq-与排障)

<br />

<a href="./docs-site/public/screenshots/panel-services-list.png">
  <img src="./docs-site/public/screenshots/panel-services-list.png" alt="NRE 服务中心界面预览" width="920" />
</a>

<sub>*NRE 现代 Web 控制台（服务中心视图，使用示例数据；点击图片可查看大图）。*</sub>

</div>

---

## 架构一览

NRE 由 **纯 Go 控制面（Control Plane）** 与 **Go 转发节点（`go-agent`）** 组成。默认容器内置 `local` 节点，单机零配置即可开始反代；需要跨机器中继时，在远端或家庭设备一键接入更多节点即可。

```mermaid
flowchart LR
    Client["📱 手机 / 浏览器 / Emby / 游戏客户端"]
    subgraph CP["NRE 控制面容器（纯 Go · 默认端口 8080）"]
        UI["🖥️ Web 面板 & REST / MCP API"]
        Local["⚡ 内置 local Agent（单机即用）"]
        UI -.->|下发 Snapshot v2 配置| Local
    end
    subgraph Remote["远端 / 家庭 Agent（可选 · Linux / macOS / Windows）"]
        Agent["🛰️ nre-agent（主动出站连接控制面）"]
    end
    Backend1["🎬 同机 Emby / 网站 / 游戏服<br/>127.0.0.1:8096"]
    Backend2["🏠 家庭内网媒体库 / NAS<br/>192.168.1.20:8096"]

    Client -->|"HTTPS (443) / HTTP3 / TCP / UDP"| Local
    Local -->|"单机直连"| Backend1
    Local -->|"自动 / 多跳 mTLS Relay 隧道"| Agent
    Agent -->|"内网直达"| Backend2
    Agent -.->|"心跳 & 拉取配置（无需开放入站管理口）"| UI
```

---

## 为什么选择 NRE？

| 亮点 | 为你解决什么问题 |
| :--- | :--- |
| 🎬 **专为 Emby / Jellyfin 流媒体优化** | 内置 **Rillight 播放加速**、基于 `Range` 的**断流自动续传**、WebSocket 透传、302/307 重定向智能改写与 HTTP/3 (QUIC)，大幅减少外出看片卡顿与拖动进度失败。 |
| ⚡ **5 分钟 Docker / Windows 原生部署** | 单容器自带控制面 + 内置 `local` 节点 + SQLite，**无需安装 Nginx**；Windows 同样提供免 Docker 一键原生服务脚本。 |
| 🔒 **零门槛自动 HTTPS / ACME** | 填写域名自动复用或签发 Let's Encrypt 证书，支持 **HTTP-01** 与 **DNS-01**（Cloudflare 及 `cloudflare-dns` 插件覆盖 10 家 DNS 服务商），自动续期，签发失败绝不静默降级为明文 HTTP。 |
| 🖥️ **现代 Web UI 与统一服务中心** | 网站反代（HTTP/HTTPS）与 L4 端口转发（TCP/UDP/端口段/TLS SNI 共享 443）全部集中在**服务**页面：向导式创建、发布前预览、实时连通诊断、流量统计、Telegram/Webhook 告警与历史回滚。 |
| 🌐 **多节点编排与加密 Relay 中继** | 支持 Linux / macOS / Windows 远程节点，节点**主动出站**连接控制面（友好适配 NAT）；跨节点访问内网后端时自动建立或手动编排多跳 **内部 PKI mTLS Relay** 加密隧道。 |
| 🪶 **轻量纯 Go 运行时与插件生态** | 单静态二进制、低内存占用；支持 WASM 安全策略（WAF / IP 黑白名单 / 限速）、官方插件市场、Prometheus 指标、REST API 与 **MCP** 自动化授权。 |

---

## 🚀 5 分钟快速开始

> [!TIP]
> **旧版本用户升级前**：请先[备份数据](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore)并阅读[服务中心升级与迁移指南](https://sakullla.github.io/nginx-reverse-emby/operations/upgrade-service-center)。

### 第 1 步：启动 NRE 面板（三选一）

#### 方式 A：Linux 服务器一键脚本（推荐，自动准备 Docker 与 HTTPS）

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

- **已有面板域名**（如 `panel.example.com`）：提前把域名解析到本机，放行 TCP `80` / `443`，脚本会自动为面板配置 HTTPS 与随机令牌。
- **暂时没有域名**：直接回车跳过（建议先在云防火墙限制公网访问 TCP `8080`），安装完成后按输出命令建立 SSH 隧道访问本机地址。

#### 方式 B：复制粘贴 Docker Compose 手动启动（Linux Host 网络）

```sh
mkdir -p nginx-reverse-emby/data && cd nginx-reverse-emby
curl -fsSLO https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml

# 生成两个互不相同的 32+ 位随机令牌并写入 .env
cat > .env <<EOF
API_TOKEN=$(openssl rand -hex 32)
MASTER_REGISTER_TOKEN=$(openssl rand -hex 32)
NRE_TIMEZONE=Asia/Shanghai
EOF
chmod 600 .env

docker compose up -d
# 查看刚刚生成的面板登录令牌（请妥善保存，切勿泄露）
grep '^API_TOKEN=' .env
```

默认 `docker-compose.yaml` 仅监听本机 `127.0.0.1:8080`，请在**自己电脑的终端**打开 SSH 隧道后访问 `http://127.0.0.1:8080`：

```sh
ssh -L 8080:127.0.0.1:8080 user@your-server-ip
```

> 使用 **Docker Desktop（macOS / Windows）或受限端口映射**？请下载 [`docker-compose.bridge.yaml`](./docker-compose.bridge.yaml) 启动，空目录首次启动会自动进入 **Web 初始化向导**，执行 `docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"` 获取一次性安装码。详见 [Bridge 部署指南](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy#bridge)。

#### 方式 C：Windows 免 Docker 原生安装

在目标 Windows 机器的**管理员 PowerShell** 中运行：

```powershell
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```

打开终端输出的 **Web UI URL**（默认 `http://127.0.0.1:8080`），输入 **Setup Code** 完成初始化并保存生成的面板令牌。

---

### 第 2 步：登录面板

- **脚本 / 手动 Compose 部署**：在登录页粘贴你的 **`API_TOKEN`（Panel token）** 登录。
- **Windows 原生 / Bridge 首次启动**：在初始化向导输入终端或日志中的 **One-time Setup Code**，系统会自动生成并展示面板令牌（请立即保存）。
- 登录后进入 **概览**，确认内置节点 `local` 显示为 **在线**。

---

### 第 3 步：发布你的第一个 Emby / Jellyfin 反代服务

假设 Emby / Jellyfin 与 NRE 位于同一台 Linux 主机（原地址 `http://127.0.0.1:8096`），希望通过 `https://media.example.com` 外网访问：

1. **解析域名**：在 DNS 服务商处将 `media.example.com` 指向服务器公网 IP，并放行服务器/云安全组的 TCP `80` 和 `443`（如需 HTTP/3 再放行 UDP `443`）。
2. **打开向导**：在面板左侧点击 **服务 → 发布服务**，选择 **网站服务（HTTP / HTTPS）** → **Emby / Jellyfin 媒体库** 模板。
3. **填写两个地址**：
   - **应用现在的地址（后端）**：`http://127.0.0.1:8096`（Docker Bridge 模式连接宿主机填 `http://host.docker.internal:8096`；跨节点填服务侧节点能访问的内网地址）
   - **对外访问域名**：选择 `HTTPS`，填写 `media.example.com`（请勿与面板域名重复）
   - **入口节点**：单机保持 `local`；跨节点将入口选为公网 VPS、服务侧节点选为家庭节点。
4. **预览并发布**：保持路径模式为 **自动判断（`auto`）**，预览连接链路、HTTPS 跳转与证书计划后点击 **确认发布**。
5. **实测播放**：等待服务状态变为 **运行中**，手机断开 Wi-Fi 用移动数据访问 `https://media.example.com`，测试登录、起播与拖动进度条！

> 想转发 **Minecraft / 幻兽帕鲁等游戏端口** 或 **SSH / TCP / UDP**？在 **发布服务** 中选择 **端口转发（TCP / UDP）**，填入空闲公网端口与目标 `IP:端口` 即可，无需域名。详见 [5 分钟快速上手图解](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart)。

---

## 🧭 部署场景选择

| 你的场景 | 推荐架构 | 入口与节点 | 适用文档 |
| :--- | :--- | :--- | :--- |
| **单机新手（1 台 VPS 或家庭服务器）** | Docker Compose（Host / Bridge）或 Windows 原生 | 仅使用内置 `local` 节点直连同机应用 | [5 分钟快速上手](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) · [安装与部署](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy) |
| **云端公网入口 + 家庭内网媒体库（多节点中继）** | 云 VPS 部署控制面，家庭主机 / NAS 运行远程 `nre-agent` | 公网 VPS 为入口节点，家庭节点为服务侧节点，自动单跳或多跳 mTLS Relay（仅出站 NAT 可评估 `reverse-l4` 插件） | [多节点 Agent](https://sakullla.github.io/nginx-reverse-emby/guides/agents) · [Relay 隧道](https://sakullla.github.io/nginx-reverse-emby/guides/relay) · [Agent 示例](./AGENT_EXAMPLES.md) |
| **传统单机独立 Nginx 模式（Legacy）** | 仅保留给仍需宿主机直接管理 Nginx 的旧环境 | 使用仓库根目录下 [`deploy.sh`](./deploy.sh)、[`legacy/conf.d/`](./legacy/conf.d/) 与 [`nginx.conf`](./nginx.conf)（**非默认控制面运行时**） | — |

---

## ⚙️ 环境变量速查（基础 vs 高级）

> 完整示例见 [`.env.example`](./.env.example)，全部变量与默认值见 [环境变量完整参考](https://sakullla.github.io/nginx-reverse-emby/reference/environment-variables)。

### 基础变量（绝大多数用户只需关注这几项）

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `API_TOKEN`（别名 `NRE_PANEL_TOKEN`） | 条件必填 | 面板登录与 API 令牌（建议 32+ 位随机字符）。Bridge 空目录留空时自动进入 Web 初始化向导。 |
| `MASTER_REGISTER_TOKEN`（别名 `NRE_REGISTER_TOKEN`） | 条件必填 | 远程 Agent 注册令牌，**必须与 `API_TOKEN` 不同**。 |
| `PANEL_BACKEND_HOST` / `PANEL_BACKEND_PORT` | `127.0.0.1` / `8080`（Host Compose） | 控制面监听地址与端口（二进制默认 `0.0.0.0:8080`，可用 `NRE_CONTROL_PLANE_ADDR` 一步指定）。 |
| `NRE_PUBLIC_URL` | 空 | 面板公网 HTTPS 地址（如 `https://panel.example.com`），用于生成正确的 Agent 一键加入脚本地址。 |
| `NRE_PANEL_PUBLIC_PATH` | 空 | 无域名临时 HTTP 模式的随机路径前缀（如 `/panel-a1b2c3d4`），不可替代 HTTPS。 |
| `NRE_TIMEZONE` | `Asia/Shanghai`（Compose） / `UTC`（二进制） | 面板统一时区（IANA 格式），决定流量日/月汇总与计费周期边界。 |
| `ACME_DNS_PROVIDER` + `CF_TOKEN` | 空 | 填 `ACME_DNS_PROVIDER=cf` 与受限 Cloudflare API Token 可启用 DNS-01 证书验证（支持通配符证书与无 80 端口环境）。 |

### 高级变量（生产加固、多节点、数据库与传输调优）

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `PANEL_VAULT_MASTER_KEY` / `PANEL_VAULT_KEY_ID` | 留空由 `API_TOKEN` 派生 / `primary` | Secret Vault 32-byte 主密钥与稳定 Key ID（生产环境建议显式固定并独立备份）。 |
| `NRE_TRUST_FORWARDED_HEADERS` | `false` | 仅当面板前存在会清洗并重写 `X-Forwarded-*` 的受信任反代（包括 NRE 自代理）时设为 `true`。 |
| `NRE_METRICS_TOKEN` | 空 | 专用于 `/api/metrics` 的只读 Prometheus 抓取令牌，严格拒绝访问其他管理接口。 |
| `NRE_DATABASE_DRIVER` / `NRE_DATABASE_DSN` | `sqlite` / `<DataDir>/panel.db` | 支持切换 `postgres` 或 `mysql`（MySQL 8.0.17+，不支持 MariaDB）。 |
| `NRE_ENABLE_LOCAL_AGENT` | `true`（Compose 中 `"1"`） | 是否在控制面进程内运行内置 `local` 节点。 |
| `NRE_HTTP3_ENABLED` / `NRE_HTTP2_ENABLED` | `false` / `true` | 全局 HTTP/3 (QUIC) 默认开关（推荐在单个网站服务里按需开启）；`NRE_HTTP2_ENABLED=false` 强制上游回退 HTTP/1.1。 |
| `NRE_HTTP_STREAM_RESUME_ENABLED` / `..._MAX_ATTEMPTS` | `true` / `2` | 媒体流与大文件下载中断时的 Range 自动续传策略。 |
| `NRE_PKI_MASTER_KEY_FILE` | `<DataDir>/pki/master.key` | 外置内部 tunnel-PKI 主密钥的容器内绝对路径（父目录须私有可写，权限 `0700` / 文件 `0600`）。 |
| `NRE_AGENT_CONTROL_LISTEN` / `NRE_CONTROL_TRANSPORT_MODE` | 空 / `compat` | 可选的远程 Agent 专用 TLS 控制入口与传输策略（`compat` / `strict`）。 |
| `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY` | 空 / `localhost,127.0.0.1,::1` | 控制面出站代理（用于插件市场 Git 刷新等）。 |

---

## ❓ 新手 FAQ 与排障

<details>
<summary><strong>1. 项目名字叫 Nginx-Reverse-Emby，我还需要自己安装 Nginx 吗？</strong></summary>

**不需要！** 现在的默认运行时已经完全重写为 **纯 Go 控制面 + Go 转发节点（`go-agent`）**，一个容器或单二进制文件即可完成 HTTP/HTTPS 反代、HTTP/3、ACME 证书申请与 TCP/UDP 转发。仓库里的 `deploy.sh`、`legacy/conf.d/` 和根目录 `nginx.conf` 仅保留给旧版独立 Nginx 模式。
</details>

<details>
<summary><strong>2. 面板令牌（<code>API_TOKEN</code>）和注册令牌（<code>MASTER_REGISTER_TOKEN</code>）有什么区别？</strong></summary>

- `API_TOKEN`（Panel token）：用于登录 Web 面板与调用管理 API，权限最高，请严格保密。
- `MASTER_REGISTER_TOKEN`：用于远程节点注册，**不能与 `API_TOKEN` 相同**。生产推荐直接在面板 **节点 → 加入节点** 生成**一次性 PKI 登记令牌**。
</details>

<details>
<summary><strong>3. 为什么发布网站后出现 502 / 连接被拒绝？</strong></summary>

最常见原因是搞混了 `127.0.0.1` 的视角——**后端地址永远从「服务侧节点」出发解析**：
- 同机 Linux Host 网络 / Windows 原生：填 `http://127.0.0.1:8096`
- Docker Bridge 容器访问宿主机：填 `http://host.docker.internal:8096`（并确认宿主机应用允许容器网段连接）
- 同 Docker 网络另一容器：填 `http://<容器服务名>:8096`
- 跨节点访问家里的 NAS：先在家里接入 Agent，把**服务侧节点**选为家庭节点，再填家庭内网地址 `http://192.168.1.20:8096`。
</details>

<details>
<summary><strong>4. 为什么 HTTPS 证书一直显示等待或签发失败？</strong></summary>

NRE 在证书签发失败时**绝不会静默降级为明文 HTTP**。请检查：
1. 域名 DNS（A / AAAA 记录）是否已正确指向入口节点公网 IP；
2. 默认 **HTTP-01** 验证需要入口节点公网开放 **TCP 80**，HTTPS 访问需要 **TCP 443**；
3. 如果无法开放 80 端口或需要通配符证书（`*.example.com`），请使用 **DNS-01**（配置 Cloudflare Token 或安装 `cloudflare-dns` 多 DNS 插件）。
</details>

<details>
<summary><strong>5. 家里没有公网 IP，能用 NRE 在外面看家里的 Emby 吗？</strong></summary>

可以，但要注意两段网络：
- **管理连接**：家庭节点（`nre-agent`）主动出站连向云 VPS 上的控制面，无需公网 IP。
- **数据转发**：若云 VPS 能连到家庭节点的 Relay 端口，选择自动 Relay 即可；若家庭宽带**仅能向外发起连接**（严苛 NAT），可使用官方 [`reverse-l4`](https://sakullla.github.io/nginx-reverse-emby/guides/plugins#reverse-l4) 反向穿透插件。
</details>

<details>
<summary><strong>6. 面板打不开、忘记登录地址或遇到其他故障怎么办？</strong></summary>

- 先检查容器/服务状态：`docker compose ps` 或 `docker compose logs -f`。
- Linux 无域名临时模式生成的地址带有 `/panel-…` 随机路径，需保持 SSH 隧道并打开终端打印的**完整本地网址**。
- 可直接在服务详情页的 **诊断** 标签运行在线探测，或在入口节点执行只读检测脚本 [`scripts/check-proxy.sh`](./scripts/check-proxy.sh)。
- 更多症状排查见 [排障指南与新手 FAQ](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting)。
</details>

---

### 节点热更新后出现两个 Agent 进程，如何排查？

在 Linux 节点的仓库目录执行 `sh scripts/diagnose-agent.sh`。脚本只读，默认查找 `nre-agent.service`，也可在命令末尾指定一个 PID。建议在传输开始、持续播放、连接结束后各采样一次。

- 热更新时原主进程可能继续负责监督。结合 `tcp_listen`、`tcp_established` 与 `udp_sockets` 判断各进程的职责，避免单独结束主进程。
- `rss_kib` 按进程统计，`cgroup_v2` 按整个控制组统计，即使只指定一个 PID 也是如此。`sock_bytes` 为内核记账，收发队列为采样时各进程持有的套接字队列，多个进程可能共享套接字。请勿直接相加或用单次读数判断泄漏。缺少数据时显示 `n/a`。
- `task stream disconnected` 表示任务流断开，`recovered` 表示重连后已收到有效协议消息。`control sync ready` 单独表示配置同步就绪。实际任务执行情况可从面板的任务结果核对。

## 📚 文档地图与进阶能力

| 分类 | 直达文档 |
| :--- | :--- |
| **快速开始** | [5 分钟快速上手](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) · [安装与部署](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy) · [核心概念（图解）](https://sakullla.github.io/nginx-reverse-emby/getting-started/core-concepts) |
| **实战指南** | [Emby / Jellyfin 媒体反代](https://sakullla.github.io/nginx-reverse-emby/guides/emby-jellyfin) · [HTTP/HTTPS 网站服务](https://sakullla.github.io/nginx-reverse-emby/guides/services-web) · [L4 端口转发](https://sakullla.github.io/nginx-reverse-emby/guides/services-port) · [自动 HTTPS 与 ACME](https://sakullla.github.io/nginx-reverse-emby/guides/certificates) |
| **多节点与告警** | [多节点 Agent 接入](https://sakullla.github.io/nginx-reverse-emby/guides/agents) · [Relay 中继隧道](https://sakullla.github.io/nginx-reverse-emby/guides/relay) · [告警通知（Telegram / Webhook）](https://sakullla.github.io/nginx-reverse-emby/guides/alerts) · [多 DNS 与 DDNS](https://sakullla.github.io/nginx-reverse-emby/guides/multi-dns-ddns) |
| **运维与扩展** | [备份与恢复](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore) · [官方插件生态](https://sakullla.github.io/nginx-reverse-emby/guides/plugins) · [日志与 Prometheus](https://sakullla.github.io/nginx-reverse-emby/guides/observability) · [内部 PKI 运维](https://sakullla.github.io/nginx-reverse-emby/operations/internal-pki) |
| **开发与自动化** | [REST API 与 MCP 授权](https://sakullla.github.io/nginx-reverse-emby/reference/api) · [安全最佳实践](https://sakullla.github.io/nginx-reverse-emby/reference/security) · [开发与构建](https://sakullla.github.io/nginx-reverse-emby/reference/development) · [测试分层](./TESTING.md) |

---

## 安全提醒与参与贡献

- **请妥善保护敏感文件**：切勿将 `.env`、`data/`、私钥、备份包或面板令牌提交到 Git 或发布在工单中；监控采集请使用独立的只读 `NRE_METRICS_TOKEN`；MCP 客户端请按需发放独立凭据并从只读权限起步。
- **参与项目**：欢迎提交 [Issue](https://github.com/sakullla/nginx-reverse-emby/issues) 或 [Pull Request](https://github.com/sakullla/nginx-reverse-emby/pulls)（反馈问题请附版本号、部署方式、复现步骤与脱敏日志）。
- **开源协议**：本项目基于 [GNU GPL v3.0](./LICENSE) 开源发布。
