---
description: 在 VPS 上部署 Nginx-Reverse-Emby，通过服务中心向导发布第一个网站服务（HTTP/HTTPS）和第一个端口服务（TCP/UDP），并完成客户端连通性验证。
---

# 快速开始：发布第一个网站与端口服务

本指南带你完成最小闭环：部署控制面 → 登录面板 → 通过 **服务中心** 发布一个 **网站服务（HTTP/HTTPS）** 和一个 **端口服务（TCP/UDP）**。单机部署使用内置 `local` 节点即可开始；跑通后再按需加入远程节点、配置多跳 Relay 或安装官方插件。

如果你主要发布 Emby / Jellyfin，可配合 [Emby / Jellyfin 媒体服务指南](../guides/emby-jellyfin.md) 完成登录、播放和拖动进度验收。

## 准备清单

| 准备项 | 示例与要求 |
| --- | --- |
| 运行 Docker 的服务器 | Linux VPS（Host 网络）或支持 Docker Compose 的机器（Bridge 模式） |
| 网站入口域名 | 例如 `app.example.com`，DNS 已解析到入口节点；放行 TCP `80` / `443`（如需 HTTP/3 再放行 UDP `443`） |
| 后端服务地址 | 网站后端如 `http://127.0.0.1:8096` 或 `https://origin.example.net`；端口后端如 `127.0.0.1:25565` |

::: tip 私网与 `localhost` 地址说明
如果后端运行在家里内网（`192.168.x.x` 或 `127.0.0.1`）且公网 VPS 无法直连，请先在内网机器上接入一个 Agent，然后在向导里把 **服务侧节点** 选为该内网节点——系统会自动把 `127.0.0.1` / 私网地址解释为服务侧节点本地网络，并自动建立单跳 Relay，绝不会误接到入口节点自身的 localhost。
:::

## 第一步：部署并登录

### 方式 A：Linux VPS 一键脚本（推荐，Host 网络）

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

脚本会创建目录、生成随机令牌并启动控制面及内置 `local` 节点。提示填写的域名是 **面板域名**（如 `panel.example.com`），请与后续业务域名分开：

- 已有面板域名：确保 DNS 指向 VPS 后填入；Cloudflare Token 可选（跳过则使用 HTTP-01）。
- 暂时没有面板域名：直接回车，先按脚本提示的临时地址或 SSH 隧道登录，随后再为面板配置 HTTPS。

### 方式 B：Bridge 端口映射 + Web 初始化向导

适合 Docker Desktop（macOS / Windows）或不希望使用 `network_mode: host` 的环境：

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

当 `data/` 为空且未设置 `API_TOKEN` / `MASTER_REGISTER_TOKEN` 时，控制面会自动进入首次初始化向导，在容器日志打印一次性安装码：

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

访问 `http://<宿主机 IP>:8080`，输入一次性安装码即可生成登录令牌并完成 Secret Vault 初始化。更多部署选项见 [部署指南](./deploy.md)。

![登录面板](/screenshots/panel-login.png)

登录后会进入 **概览** 页；如果是全新安装，页面顶部会展示 **新手引导清单**（检查在线节点 → 发布第一个服务 → 验证访问），你可以直接按清单推进，也可以随时跳过并在帮助入口重新打开。

![仪表盘首页](/screenshots/panel-dashboard.png)

## 第二步：发布第一个网站服务（HTTP / HTTPS）

点击左侧导航 **服务 → 发布服务**（或访问 `/services/new`），进入全屏创建向导：

1. **类型与模板**：选择 **发布网站（HTTP / HTTPS）**，可按需点选场景模板（例如「Emby / Jellyfin 媒体库」「NAS / 内网 Web 后台」「网站 / 博客 / API」或「自定义网站服务」）。
2. **后端与节点**：
   - **入口节点**：单机选择 `local`（多节点选面向公网的入口节点）。
   - **服务侧节点**：单机留空（与入口节点相同）；跨节点访问内网后端时选择能访问后端的节点。
   - **后端地址**：填写完整协议和端口，例如 `http://127.0.0.1:8096`（Bridge 模式下访问宿主机可用 `http://host.docker.internal:8096`）。
3. **访问入口**：
   - **访问地址**：协议选 `https://`，域名填 `app.example.com`。
   - **服务名称**：可选，留空默认使用访问域名。
4. **路径与 HTTPS**：
   - 保持 **连接路径模式 = 自动判断**。系统会根据节点和可达性决定直连或自动创建/复用单跳 Relay 监听器。
   - 选择 `https://` 入口时，系统默认开启 **自动准备 HTTPS 证书** 与 **HTTP → HTTPS 自动跳转（301）**；`pass_proxy_headers` 默认关闭（如需向后端透传 `X-Forwarded-*` / `X-Real-IP`，可在高级设置或详情页的 **设置** 中开启）。
5. **确认计划**：点击 **预览计划并继续**。控制面会实时试算（不落库），展示将使用的访问路径、Relay 监听器计划（直连时不创建监听器）、证书复用/签发计划，并允许在确认页直接调整 **HTTP → HTTPS 跳转**。确认无误后点击 **确认并发布服务**。
6. **提交进度**：观察各节点从 **待生效** 变为 **运行中**。完成后点击 **查看服务详情**，在 **概览** 标签直接打开或复制访问地址。

![发布网站服务向导](/screenshots/panel-service-wizard-web.png)

![确认发布计划](/screenshots/panel-service-wizard-confirm.png)

### 从客户端验证网站服务

在浏览器打开 `https://app.example.com`，确认页面正常加载且证书有效；回到服务详情页 **概览**，可以点击 **我已从客户端确认可访问** 记录真实客户端验证结果（系统会将其与节点侧自动探测分开展示）。

如果打不开，可在入口节点执行只读连通性检查（不修改配置、不下载正文）：

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream http://127.0.0.1:8096 --frontend https://app.example.com
```

也可在服务详情页切到 **诊断** 标签运行在线诊断。

## 第三步：发布第一个端口服务（TCP / UDP）

端口服务用于转发 SSH、游戏服务器、数据库、TLS 按域名透传或代理入口等非 Web 流量。点击 **服务 → 发布服务**：

1. **类型与模板**：选择 **转发端口（TCP / UDP）**，例如点选 **游戏服务器（TCP 单端口）** 或 **SSH 远程管理（TCP）** 模板。
2. **后端与节点**：选择 **入口节点**（如 `local`）、**服务侧节点**（单机留空），填写后端主机与端口（例如 `127.0.0.1` 与 `25565`）。
3. **访问入口**：
   - 选择 **传输协议**（`TCP` 或 `UDP`）和 **接入模式**（新手选 **单端口转发**；也支持连续端口段、TLS 按域名分流和代理入口）。
   - 填写 **监听地址**（默认 `0.0.0.0`）与 **对外端口**（例如 `25565`）。
4. **路径与高级设置**：保持默认 **自动判断**（TCP 会执行真实连接探测决定直连或 Relay；UDP 无法自动探测，默认直连并给出明确提示，如需中继可手动选 Relay）。
5. **确认计划并发布**：核对预览计划后点击 **确认并发布服务**。

![发布端口服务向导](/screenshots/panel-service-wizard-port.png)

### 从外部客户端验证端口服务

::: warning 防火墙与端口映射
节点侧配置生效不代表公网防火墙已放行该端口。Host 模式下请确认云安全组和系统防火墙放行对应 TCP/UDP 端口；Bridge 模式下还需要在 `docker-compose.bridge.yaml` 的 `ports:` 中映射对应端口。
:::

在你的本地电脑用真实客户端测试（示例以 TCP `25565` 为例）：

```bash
nc -vz <入口节点公网 IP 或域名> 25565
```

对于 TCP 端口服务，也可以直接在服务详情页的 **诊断** 标签运行探测。

## 下一步

- [服务中心总览](../guides/services.md) — 了解服务状态、详情页各标签、入口切换与安全删除
- [网站服务指南](../guides/services-web.md) / [端口服务指南](../guides/services-port.md) — 深入场景配置
- [部署指南](./deploy.md#给面板自身启用-https) — 为面板自身发布 HTTPS 自代理服务
- [节点管理](../guides/agents.md) — 加入 Linux / macOS / Windows 远程节点
- [官方插件生态](../guides/plugins.md) — 安装 WAF、IP 策略、速率限制与多 DNS 凭证中心
- 正在从旧版规则体系升级？请先阅读 [服务中心升级与迁移指南](../operations/upgrade-service-center.md)
