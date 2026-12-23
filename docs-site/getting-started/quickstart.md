---
title: 5 分钟快速上手
description: 从零部署到成功发布你的第一个 Emby / Jellyfin 媒体库、HTTPS 网站或游戏端口，全程复制即用。
---

# 5 分钟快速上手

本页带你从 **零基础** 走到 **真实客户端成功访问**。无需安装 Nginx，也不用手写配置文件。

| 你想先完成什么？ | 预计耗时 | 跳转路径 |
| --- | --- | --- |
| 外出用域名看家里的 Emby / Jellyfin | ~5 分钟 | [Emby / Jellyfin 媒体反代实战](../guides/emby-jellyfin.md) |
| 给已有网站、NAS 或 API 配自动 HTTPS | ~5 分钟 | [路线 A · 发布网站](#website) |
| 转发游戏服、SSH 或自定义 TCP / UDP 端口（无需域名） | ~3 分钟 | [路线 B · 转发端口](#port) |

::: tip 已有旧版 NRE 实例？
升级前请先[备份数据](../operations/backup-restore.md)并查看[服务中心升级与迁移指南](../operations/upgrade-service-center.md)。
:::

---

## 第 1 步：启动并登录面板 {#login}

如果你还没有部署 NRE，选择最贴合你环境的一条命令（完整说明见 [安装与部署](./deploy.md)）：

::: code-group
```sh [Linux 一键脚本（推荐）]
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

```sh [Linux Docker Compose 手动启动]
mkdir -p nginx-reverse-emby/data && cd nginx-reverse-emby
curl -fsSLO https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
cat > .env <<EOF
API_TOKEN=$(openssl rand -hex 32)
MASTER_REGISTER_TOKEN=$(openssl rand -hex 32)
NRE_TIMEZONE=Asia/Shanghai
EOF
chmod 600 .env
docker compose up -d
grep '^API_TOKEN=' .env
```

```powershell [Windows 原生（管理员 PowerShell）]
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```
:::

启动后打开面板并登录：

- **看到首次设置向导**（Windows 原生 / Docker Bridge 空目录首次启动）：从安装摘要或 `docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"` 读取一次性安装码完成设置，妥善保存系统生成的访问令牌。
- **看到登录页**（Linux 一键脚本 / 手动 Compose）：输入你的 **`API_TOKEN`（Panel token）**。如果未配域名，先在本机执行 `ssh -L 8080:127.0.0.1:8080 user@服务器IP` 建立隧道，再打开脚本输出的完整本机网址（注意保留 `/panel-…` 随机路径）。
- **无法打开或令牌无效**：参见 [排障指南 · 登录与地址](../operations/troubleshooting.md#login)。切勿把令牌发到公开工单或截图中。

![登录页的访问令牌输入框](/screenshots/panel-login.png)

登录后进入 **概览**，确认内置节点 **`local`** 显示为 **在线**（单机使用无需额外安装 Agent）。如果还没有在线节点，先到 [多节点 Agent 接入](../guides/agents.md) 加入或恢复节点。

![概览展示节点和服务状态](/screenshots/panel-dashboard.png)

> *UI 截图槽位：以上截图位于 `docs-site/public/screenshots/`，面板大版本改版后可直接替换同名 PNG 更新展示。*

---

## 第 2 步：发布你的第一个服务

### 路线 A · 发布网站或 Emby / Jellyfin（自动 HTTPS） {#website}

假设 Linux 服务器上已经运行了一个 Web 应用（例如 Emby `http://127.0.0.1:8096` 或网站 `http://127.0.0.1:3000`），你希望通过 `https://app.example.com` 访问：

1. **解析域名并放行端口**：在 DNS 服务商处将 `app.example.com` 的 A（及已有 AAAA）记录指向入口服务器公网 IP；在云安全组与主机防火墙放行 **TCP 443**（默认 HTTP-01 证书验证还需 **TCP 80**；如需 HTTP/3 再放行 **UDP 443**）。请为管理面板和业务网站使用不同域名。
2. **进入发布向导**：点击左侧 **服务 → 发布服务**，选择 **网站服务（HTTP / HTTPS）**（Emby / Jellyfin 可直接点选对应场景模板）。
3. **填写两个核心网址**：
   - **应用现在的地址（后端）**：填写带协议的完整原地址，如 `http://127.0.0.1:3000` 或 `http://127.0.0.1:8096`。
   - **对外访问域名**：选择 `HTTPS` 并填写 `app.example.com`（切勿两处填同一个公网域名）。
4. **确认节点与探测**：单机 Host 网络保持入口节点为 `local`（容器或跨机部署请参考下方 [地址对照表](#address)）。点击后端/DNS 检查，确认无误。

![网站表单中的原网址和对外域名](/screenshots/panel-service-wizard-web.png)

5. **预览并确认发布**：核对「访问域名 → 节点路径 → 后端地址」及证书计划，点击 **确认发布**。如果证书正在签发，可前往 **证书** 查看进度；签发失败绝不会静默降级为明文 HTTP，可先按 [证书验证排障](../operations/troubleshooting.md#certificate) 修复后重试。

![发布前核对连接路径与证书](/screenshots/panel-service-wizard-confirm.png)

**✅ 验收标准**：等待服务状态变为 **运行中**，在手机上关闭 Wi-Fi 改用移动数据打开 `https://app.example.com`，确认浏览器显示有效 HTTPS 锁图标并能正常登录操作。如果是 Emby / Jellyfin，请继续按 [媒体库 5 步播放验收清单](../guides/emby-jellyfin.md#验证是否真正可用) 测试起播与拖动进度条。遇到超时或 502 请看 [网站排障](../operations/troubleshooting.md#website)。

---

### 路线 B · 转发游戏或自定义端口（TCP / UDP） {#port}

假设同一台 Linux 服务器上的游戏服监听在 TCP `25565`，你希望朋友直接通过 `公网IP:25566` 加入（无需域名）：

1. **确认原服务可用**：先用原地址测试游戏服正常，确认实际协议是 TCP、UDP 还是两者都需要。
2. **进入端口向导**：点击 **服务 → 发布服务** → **端口转发（TCP / UDP）**，选择 **单端口** 与 **TCP**：
   - **对外端口**：`25566`（任意空闲公网端口）
   - **目标地址**：`127.0.0.1:25565`（跨机或 Bridge 容器请见下方 [地址对照表](#address)）
3. **放行防火墙与端口映射**：在云安全组和主机放行 **TCP 25566**；如果使用 Docker Bridge 模式，还需在 `docker-compose.bridge.yaml` 的 `ports:` 中添加 `"25566:25566/tcp"` 并重新执行 `docker compose -f docker-compose.bridge.yaml up -d`。

![端口表单中的对外端口与目标主机](/screenshots/panel-service-wizard-port.png)

4. **核对并发布**：确认入口 `25566 → 后端 25565`，提交并等待节点同步变为 **运行中**。

**✅ 验收标准**：让朋友在另一网络用游戏客户端连接 `公网IP:25566` 并实际进入游戏。`nc -vz` 等 TCP 连通测试仅能确认端口已接受连接，UDP 服务务必用真实客户端验证收发。连不通请看 [端口排障](../operations/troubleshooting.md#port)。

---

## 后端地址怎么填？（新手必看对照表） {#address}

**铁律**：后端地址永远从 **「连接应用的那个节点（服务侧节点）」** 的视角解析。`127.0.0.1` 始终指发起连接的机器或容器本身。下面以媒体库端口 `8096` 为例：

| 你的应用运行在哪里？ | 后端地址怎么填 | 验证建议 |
| --- | --- | --- |
| 与 Linux Host 模式 NRE 或 Windows 原生 NRE **同一台机器** | `http://127.0.0.1:8096` | 先在该机执行 `curl -I http://127.0.0.1:8096` |
| 在 Docker Bridge 容器的 **宿主机** 上 | `http://host.docker.internal:8096` | 确认宿主机应用监听 `0.0.0.0` 并允许容器网段访问 |
| 与 NRE 位于 **同一 Docker 网络** 的另一容器 | `http://jellyfin:8096` | 把 `jellyfin` 替换为实际 Docker Compose 服务名 |
| 在 **家里内网**，云端入口 VPS 无法直连 | 先 [接入家庭节点](../guides/agents.md)，服务侧节点选家庭节点，后端填 `http://192.168.1.20:8096` | 确认入口能否连接家庭节点 [Relay 监听端口](../guides/relay.md)；纯出站 NAT 可评估 [`reverse-l4`](../guides/plugins.md#reverse-l4) |

---

## 接下来推荐阅读

- [核心概念（通俗图解）](./core-concepts.md) — 2 分钟搞懂控制面、Agent、入口/服务侧节点与自动 Relay
- [Emby / Jellyfin 媒体反代实战](../guides/emby-jellyfin.md) — 流媒体加速、断流续传与播放验收
- [自动 HTTPS 与 ACME 证书](../guides/certificates.md) — 通配符证书与 Cloudflare / 多 DNS 凭证中心
- [告警通知中心](../guides/alerts.md) — 3 分钟接通 Telegram Bot 实时感知节点离线与证书临期
