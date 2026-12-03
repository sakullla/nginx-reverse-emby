# Nginx-Reverse-Emby

[![Docker Build](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml/badge.svg)](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/sakullla/nginx-reverse-emby?color=blue)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-brightgreen)](https://sakullla.github.io/nginx-reverse-emby/)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue)](./LICENSE)
[![GitHub Stars](https://img.shields.io/github/stars/sakullla/nginx-reverse-emby?style=social)](https://github.com/sakullla/nginx-reverse-emby/stargazers)

**通用 HTTP/HTTPS 反代 + L4 TCP/UDP 转发控制面板（纯 Go，不依赖 Nginx）——一台 VPS + 一个面板，把任意服务安全地转发到自己的域名，不用手写配置。**

* **优化线路中转加速** → 把已在用的优质线路 / 中转机变成入口，反代后端服务，电视、盒子等不便挂代理的设备也能直接走加速线路
* **免维护 HTTPS** → 规则选 HTTPS 即可 ACME 自动签发与续期（HTTP-01 / Cloudflare DNS-01），不用再折腾证书
* **安全 L4 转发** → 同一面板管理 TCP/UDP 端口转发，支持多后端负载均衡与 PROXY Protocol
* **反向 L4 内网穿透** → 多节点 Agent 统一管理，入口到内网不通时启用 Relay 加密隧道，没有公网 IP 也能安全接入

*Emby / Jellyfin 等媒体服务只是示例场景之一，规则模型对任意 HTTP 服务与 TCP/UDP 端口通用。*

### 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

📖 [完整文档](https://sakullla.github.io/nginx-reverse-emby/) · 🚀 [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) · 🐳 [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby) · ⭐ 觉得有用请 [给仓库点个 Star](https://github.com/sakullla/nginx-reverse-emby)

***

## 目录

* [它能做什么](#它能做什么)
* [5 分钟上手](#5-分钟上手)
* [手动部署](#手动部署)
* [加入更多节点](#加入更多节点)
* [安全须知](#安全须知)
* [文档导航](#文档导航)
* [本地开发](#本地开发)
* [参与贡献](#参与贡献)
* [许可证](#许可证)

## 它能做什么

| 能力                  | 说明                                                                                            |
| ------------------- | --------------------------------------------------------------------------------------------- |
| **HTTP / HTTPS 反代** | 按域名转发 Web 服务，支持 ACME 自动证书                                                                     |
| **L4 端口转发**         | 直接转发 TCP / UDP 端口                                                                             |
| **多节点 Agent**       | 本机 `local` 节点开箱即用；也可把远端机器加入面板统一管理（支持内网 / NAT 后的节点）                                            |
| **Relay 隧道**        | 入口节点到后端不通时，启用节点间中继                                                                            |
| **证书管理**            | HTTP-01 与 Cloudflare DNS-01 自动签发，或手动上传公网证书                                                    |
| **流量统计与额度**         | 按网卡统计流量，支持月度额度等（见 [流量额度](https://sakullla.github.io/nginx-reverse-emby/guides/traffic-quota)） |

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

## 手动部署

适合不想跑交互脚本、或需要自己改 Compose 的场景。

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

编辑 `docker-compose.yaml`（或写入 `.env`，参考 [`.env.example`](.env.example)），至少设置以下两个令牌——用 32 位以上随机字符串，且**互不相同**：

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

面板默认只监听本机 `127.0.0.1:8080`。首次访问用上面的 SSH 隧道打开，用 `API_TOKEN` 登录。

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
3. 选择 Linux / macOS，复制一键命令到目标机执行

Agent 会主动连接面板拉取配置，因此即使节点在内网或 NAT 后面也能工作。Windows 安装方式见 [Agent 指南](https://sakullla.github.io/nginx-reverse-emby/guides/agents)。

### 远程 Agent 专用 TLS 入口

1. Master 保持 `NRE_CONTROL_TRANSPORT_MODE=compat`，设置 `NRE_AGENT_CONTROL_LISTEN=0.0.0.0:8444` 和 `NRE_AGENT_CONTROL_HOSTNAME=agent-control.example.com`，然后重启。主机名可填写 DNS 名称或 IP，必须与 Agent 的 HTTPS 地址匹配。外部负载均衡器使用 TCP 四层透传，由 Master 校验客户端证书。
2. 通过已受信任的管理通道访问 `GET /panel-api/pki/agent-control`，记录 `ca_sha256`。把专用地址与此指纹写入已升级 Agent 的 `agent.env`，分别使用 `NRE_AGENT_CONTROL_URL=https://agent-control.example.com:8444` 和 `NRE_AGENT_CONTROL_CA_SHA256`，然后重启 Agent。正式请求使用已持久化的签名安全快照验证服务端。新节点安装时给现有加入命令加上 `--control-url` 和 `--control-ca-sha256`，并使用一次性注册令牌。凭据丢失时使用绑定 Agent 的重入网令牌和 `--force-pki-reenroll`。引导会先校验服务端，再提交 CSR 和注册授权，验证新证书能建立正常连接后才交给 Agent 激活。
3. 按内部 PKI 流程完成 ML-DSA-65 CA 和身份轮换。检查管理接口上的 CA 代际，以及每个远程节点近期记录的 TLS 版本、协商组、证书签名和 `strict_ready`。未观测到握手的节点会显示为未就绪。响应中的记录在 Master 重启后由节点重连刷新。
4. 明确切换时在 Master 和远程 Agent 配置 `NRE_CONTROL_TRANSPORT_MODE=strict`，新节点加入时传 `--control-transport-mode strict` 并使用当前 ML-DSA-65 CA 指纹。重启关闭旧会话，远程控制协议要求 TLS 1.3、混合 ML-KEM 和 ML-DSA-65 双向认证。面板入口会拒绝两种旧 Agent API 前缀的远程业务请求。内嵌 Agent 通过进程内接口运行。

首次以严格模式启动后，数据目录中的 `.strict-control-transport` 标记会阻止后续配置回退。保留该标记和 Agent 的 PKI 状态，切换后身份或握手失败时使用专用地址排查，必要时用绑定令牌恢复。

### 官方插件签名迁移

1. 先升级宿主。新版验证器按冻结的发布摘要识别已发布的 Ed25519 包，并支持 ML-DSA-65 包与发布来源。
2. 通过受信任的渠道取得发布方的公开信任锁，保留旧签名身份，配置 `post_quantum_signer.key_id` 和 `public_key`。公钥使用原始 ML-DSA-65 公钥的标准 Base64 编码。将锁挂载到容器内的固定路径，并设置 `PANEL_OFFICIAL_MARKET_LOCK_FILE` 为该绝对路径。
3. 全部需继续消费官方市场的宿主完成升级与信任配置后，发布方使用同一公开信任锁签发并发布新版本。先在隔离环境验证刷新、安装和启用。 [发布门禁与重放步骤](scripts/official-market-release/README.md)

遇到市场签名错误时检查已部署的信任锁与发布来源。控制面保留最后一次验证通过的市场快照。

## 安全须知

* **令牌要足够长且随机**：`API_TOKEN` 与 `MASTER_REGISTER_TOKEN` 用 32 位以上随机字符串，两者不能相同。
* **尽快启用 HTTPS**：临时 HTTP 的随机路径只能降低被扫到的概率，**不能替代 HTTPS 和足够长的随机令牌**。
* **不要提交敏感信息**：真实 token、证书、私钥以及 `./data` 运行数据目录，都不要上传到 Git 或网盘。
* **Cloudflare 用最小权限 API Token**，不要用 Global API Key。

## 文档导航

完整中文文档：**<https://sakullla.github.io/nginx-reverse-emby/>**

| 目标           | 文档                                                                               |
| ------------ | -------------------------------------------------------------------------------- |
| 跑通第一条反代      | [快速开始](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) |
| 部署细节与环境变量    | [部署指南](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy)     |
| 配置 HTTP 规则   | [HTTP 反向代理](https://sakullla.github.io/nginx-reverse-emby/guides/http-rules)     |
| 配置端口转发       | [L4 端口转发](https://sakullla.github.io/nginx-reverse-emby/guides/l4-rules)         |
| 申请 / 管理公网证书  | [证书与 HTTPS](https://sakullla.github.io/nginx-reverse-emby/guides/certificates)   |
| 多节点与加入 Agent | [Agent 指南](https://sakullla.github.io/nginx-reverse-emby/guides/agents)          |
| Relay 中继隧道   | [Relay 指南](https://sakullla.github.io/nginx-reverse-emby/guides/relay)           |
| 流量统计与额度      | [流量额度](https://sakullla.github.io/nginx-reverse-emby/guides/traffic-quota)       |
| 备份与恢复        | [备份恢复](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore)  |
| 故障排查         | [故障排查](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting) |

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
