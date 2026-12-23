# 安装与部署

NRE 默认运行在 **纯 Go 控制面 + 内置 `local` Agent** 架构下，**不需要额外安装 Nginx**。先根据你的机器与场景选定最合适的一种安装方式：

| 使用场景与环境 | 推荐路线 | 首次进入方式 | 适合人群 |
| --- | --- | --- | --- |
| **Linux 服务器**，支持 Docker Host 网络 | [一键脚本安装](#linux)（推荐） | 用脚本输出的 `Panel token` 登录 | 绝大多数 VPS / 家庭 Linux 服务器新手 |
| **Linux 服务器**，希望自己掌控 Compose 与 `.env` | [手动 Host Compose](#manual) | 使用自备 `API_TOKEN` + SSH 隧道 | 熟悉 Docker Compose / 运维自动化 |
| **Docker Desktop（macOS/Windows）** 或需要显式限定开放端口 | [Bridge Compose](#bridge) | 容器日志一次性 `Setup Code` 进入 Web 初始化向导 | 本地试用、NAS 桥接网络或严格端口映射环境 |
| **Windows 电脑或服务器**，不想装 Docker | [Windows 原生服务](#windows) | 终端 `Setup Code` 进入 Web 初始化向导 | Windows 宿主机直接部署 |

::: info 关于旧版独立 Nginx 模式（Legacy）
仓库根目录保留的 `deploy.sh`、`legacy/conf.d/` 与 `nginx.conf` 仅服务于传统宿主机独立 Nginx 工作流，不属于本文介绍的纯 Go 控制面运行时。新用户无需接触它们。
:::

已有运行中的实例请先[备份](../operations/backup-restore.md)，并核对[升级说明](../operations/upgrade-service-center.md)。首次安装与升级使用不同步骤。以下示例域名、IP 和主机账户都要替换为自己的值。

## Linux 服务器安装 {#linux}

在服务器的 SSH 终端执行。没有面板域名时，先用云防火墙限制公网访问 TCP `8080`，脚本的临时 HTTP 模式会监听 `0.0.0.0:8080`。已占用 TCP 80 或 443 的机器请先核对现有服务和入口安排。

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

1. **域名**。有域名时填写已指向入口机器的管理域名，如 `panel.example.com`。发布媒体库时另用 `media.example.com`。脚本会尝试创建面板自己的 HTTPS 服务，因此首次登录可能已有一条服务。没有域名可留空，临时地址含随机路径。
2. **签发证书**。跳过 Cloudflare 凭据时使用 HTTP-01，入口需能接收公网 TCP 80，访问 HTTPS 需要 TCP 443。使用 Cloudflare 时，给对应区域的 API Token 授予区域读取、DNS 读取和编辑权限，避免使用 Global API Key。
3. **保存结果**。安装完成后妥善保存完整地址和 `Panel token`。后者是管理登录凭据。`MASTER_REGISTER_TOKEN` 用于节点注册，请勿发给访客。
4. **打开面板**。证书有效时直接打开打印的 HTTPS 地址。若显示临时 HTTP、证书等待或 HTTP 后备，请先用下方的 SSH 隧道。

在**自己的电脑**上按安装输出建立 SSH 隧道。下例将 `user@server.example.com` 换成你的 SSH 登录目标。

```sh
ssh -L 8080:127.0.0.1:8080 user@server.example.com
```

保持终端打开，复制“本机备用”下的完整网址。若有 `/panel-…` 路径，访问根目录可能打不开。SSH 隧道不会关闭外部监听，仍应限制公网 HTTP 访问。进入概览后[发布一个服务](./quickstart.md)。

::: details 安装目录与无人值守参数
脚本默认在 `nginx-reverse-emby/` 下保存 `docker-compose.yaml`、`.env` 和 `data/`。同目录再次执行前先核对原配置，脚本会复用已保存的设置和令牌。交互提示优先使用 `/dev/tty`。

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh -s -- --domain panel.example.com --yes --non-interactive
```

`--domain` 用于面板自代理。已有外部 HTTPS 反代时，改用 `--public-url https://panel.example.com`，外部反代需转到本机 `127.0.0.1:8080`。其他参数包括 `--dir`、`--image`、`--timezone`、`--cf-token`、`--non-interactive` 和 `--yes`。可通过运行环境提供 `API_TOKEN`、`MASTER_REGISTER_TOKEN`、`CF_TOKEN`、`ACME_DNS_PROVIDER`、`NRE_DOMAIN`、`NRE_NONINTERACTIVE=1`，避免把凭据直接写入命令历史。
:::

## Windows 原生安装 {#windows}

支持 amd64 和 arm64。在新的工作目录中打开管理员 PowerShell。以下命令下载脚本并安装开机启动的服务，管理端口仅本机可直接访问。

```powershell
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```

若系统阻止运行脚本，先检查来源和脚本内容，按所在环境的脚本执行策略操作。也可以使用 [Bridge 方案](#bridge)。

1. 在这台 Windows 机器上打开打印的 **Web UI URL**，通常是 `http://127.0.0.1:8080`。
2. 在首次设置输入 **Setup Code**。若终端没有显示，查看安装摘要中 **Log File** 指向的日志。已有实例用保存在本机的面板令牌登录。
3. 保存生成的访问令牌，进入概览，[选择要发布的服务](./quickstart.md)。需要外部访问时单独放行业务端口。`-SkipFirewall` 不会添加入站规则，管理端口和服务端口相互独立。

::: details 服务、计划任务与升级
管理员服务默认数据目录为 `%ProgramData%\nre-panel`。普通用户会使用登录后启动的计划任务，默认目录为 `%LOCALAPPDATA%\nre-panel`。安装时也可指定 `-InstallTask`。实际值以 **Data Dir** 为准。已有 `panel.env` 的安装会沿用原配置。

在原安装账户和目录中运行 `.\deploy-panel.ps1 -Upgrade` 升级。卸载使用 `.\deploy-panel.ps1 -Uninstall`，默认保留数据。`-PurgeData` 会清除数据，请先备份。网速受限时从 [Releases](https://github.com/sakullla/nginx-reverse-emby/releases) 下载对应架构的压缩包，对照 `SHA256SUMS.txt` 核验后解压，保留脚本、程序和清单在同一目录，再运行上面的安装命令第二行。

本地运维可用安装摘要列出的命令。以下示例适用于默认管理员目录，`status` 可替换成 `logs` 或 `diagnose`。

```powershell
& "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" status
```

`-ConfigureFirewall` 允许管理员创建 `NRE-Panel-*` 入站规则，不能与 `-SkipFirewall` 同用。若端口被占用，使用 `Get-NetTCPConnection -State Listen` 或 `netsh http show servicestate` 检查。若端口拒绝绑定，检查 `netsh interface ipv4 show excludedportrange protocol=tcp` 中的保留端口。需要 Linux 进程沙箱的插件请使用 Linux 节点。
:::

## Bridge 端口映射 {#bridge}

下面的命令在装有 Docker Compose 的主机上用 POSIX shell 执行。请使用新目录。Windows 可在配置好 Docker Desktop 集成的 WSL 终端运行。

```sh
mkdir nginx-reverse-emby && cd nginx-reverse-emby
curl -fsSLO https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir data
```

**启动前编辑 `docker-compose.bridge.yaml`**。把 `ports` 下的第一条面板端口映射改为 `"127.0.0.1:8080:8080"`，容器内仍监听 `0.0.0.0`。保留 HTTP 80 和 HTTPS 443 的映射。若要发布示例游戏端口，在同一个 `ports` 列表新增 `- "25566:25566/tcp"`，UDP 游戏按需另加 UDP 映射。映射的目标是入口监听端口，不是游戏进程端口。

```sh
docker compose -f docker-compose.bridge.yaml config -q
docker compose -f docker-compose.bridge.yaml up -d
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

配置检查报错时先修复缩进或映射。启动后在宿主机打开 `http://127.0.0.1:8080`，远程主机请用上述 SSH 隧道。输入最新安装码，保存生成的访问令牌。[接着发布第一个服务](./quickstart.md)。

内置 `host.docker.internal:host-gateway` 映射可用于访问宿主应用。应用必须允许来自容器的连接。每次添加业务端口或 Relay 监听端口后，重新执行 `docker compose -f docker-compose.bridge.yaml up -d`，并核对主机和云防火墙。

### 首次启动 Web 初始化向导（Setup Mode）

当以下两个条件同时满足时，控制面会自动进入受保护的 **Setup Mode**：

1. 未通过环境变量设置 `API_TOKEN`（`NRE_PANEL_TOKEN`）和 `MASTER_REGISTER_TOKEN`（`NRE_REGISTER_TOKEN`）；
2. 数据目录 `./data` 为空（既无 `bootstrap.json`，也不存在既有控制面数据库/状态）。

启动后控制面会在日志中打印一次性 32 位十六进制 `setup_code`：

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

在浏览器打开面板，向导会调用 `/api/setup/status` 并在提交时向 `POST /api/setup/complete` 发送：

- `setup_code`：从日志获取的一次性安装码（每客户端每分钟最多 5 次失败尝试，全局每分钟最多 20 次，超出返回 `429`）；
- `panel_token` / `register_token`：留空自动生成强随机令牌，或自定义 16 位以上非占位值。

向导完成后会原子写入 `<dataDir>/bootstrap.json`（权限 `0600`），自动初始化并持久化 Secret Vault 主密钥（若未设置 `PANEL_VAULT_MASTER_KEY`），并热切换至正常控制面路由，Setup Mode 永久锁定。已存在数据目录的实例若漏设环境变量令牌，控制面会直接拒绝进入 Setup Mode 并报错退出，防止误重置。

::: tip `docker-compose.yaml` 与零环境变量启动
仓库自带的 `docker-compose.yaml`（Host 模式）默认对 `API_TOKEN` 与 `MASTER_REGISTER_TOKEN` 使用 `${VAR:?...}` 必填插值，直接留空会被 Docker Compose 拒绝启动。希望零环境变量进入 Web 初始化向导的用户请直接使用 `docker-compose.bridge.yaml`（使用 `${VAR:-}`），或在自行维护的 Host Compose 中将 `:?` 改为 `:-`。
:::

## Host 网络手动部署 {#manual}

### 创建目录和下载配置

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

最终目录结构：

```text
nginx-reverse-emby/
├── docker-compose.yaml
└── data/                  # 数据持久化目录
```

### 配置环境变量

在同目录新建 `.env`，分别用 `openssl rand -hex 32` 生成两个不同的随机值写入 `API_TOKEN` 和 `MASTER_REGISTER_TOKEN`，再执行 `chmod 600 .env`。以下为 `docker-compose.yaml` 中的配置示例，按需调整。

```yaml
environment:
  API_TOKEN: ${API_TOKEN:?set API_TOKEN to a random 32+ character token}
  MASTER_REGISTER_TOKEN: ${MASTER_REGISTER_TOKEN:?set MASTER_REGISTER_TOKEN to a random 32+ character token}
  PANEL_VAULT_MASTER_KEY: ${PANEL_VAULT_MASTER_KEY:-}
  PANEL_VAULT_KEY_ID: ${PANEL_VAULT_KEY_ID:-primary}
  NRE_TIMEZONE: Asia/Shanghai            # 时区，国内用户建议填这个
  NRE_PANEL_PUBLIC_PATH: /panel-a1b2c3d4  # 无域名 HTTP 临时部署时可选
  NRE_PKI_MASTER_KEY_FILE: /run/nre-pki/master.key  # 使用独立 PKI key 目录时可选
```

| 变量 | 必填 | 说明 |
| --- | --- | --- |
| `API_TOKEN` | 是 | 登录面板和调用 API 的访问令牌。用 32 位以上随机字符串，包含大小写字母和数字 |
| `MASTER_REGISTER_TOKEN` | 是 | 远程 Agent 注册时用的独立令牌。仓库附带的 Compose 强制要求设置，且不能与 `API_TOKEN` 相同 |
| `PANEL_VAULT_MASTER_KEY` | 否 | 通用 secret vault 的 32-byte envelope key；留空时从 `API_TOKEN` 确定性派生。已有 ciphertext 后不能单独更换 key 来源 |
| `PANEL_VAULT_KEY_ID` | 否 | 当前 vault key 的稳定 ID；Compose 默认 `primary`。轮换 key 时新旧 ID 必须不同 |
| `NRE_TIMEZONE` | 否 | 面板时区，影响流量统计和计费周期的分界点。Compose 默认 `Asia/Shanghai`；直接运行二进制默认 `UTC` |
| `NRE_PANEL_PUBLIC_PATH` | 否 | 无域名 HTTP 临时部署时的随机面板入口路径，例如 `/panel-a1b2c3d4` |
| `NRE_PKI_MASTER_KEY_FILE` | 否 | 内部 tunnel-PKI master key 的**容器内绝对路径**。使用时挂载私有且可写的父目录；受保护恢复需要在其中原子轮换 key。留空则使用 data 目录内的默认 key。 |

更多配置项见 [环境变量速查](../reference/environment-variables.md)。

手动部署建议先用 `openssl rand -hex 32` 生成并持久保存 `PANEL_VAULT_MASTER_KEY`。若使用 `.env` 保存 token 和 key，请执行 `chmod 600 .env`，并把实际 secret 配置纳入受控、加密的恢复材料。若现有部署使用从 `API_TOKEN` 派生的 key，迁移到显式 key 时必须同时设置新的 key/新 ID，以及 `PANEL_VAULT_PREVIOUS_API_TOKEN`/旧 ID；不能只填新 key。控制面成功启动并确认既有 secret 可读取后，才删除 `PANEL_VAULT_PREVIOUS_*`。完整变量见[环境变量速查](../reference/environment-variables.md#通用-secret-vault)。

外部 secret 的 Compose 示例：

```yaml
environment:
  NRE_PKI_MASTER_KEY_FILE: /run/nre-pki/master.key
volumes:
  - ./data:/opt/nginx-reverse-emby/panel/data
  - ./secrets/nre-pki:/run/nre-pki
```

先执行 `mkdir -p ./secrets/nre-pki && chmod 700 ./secrets/nre-pki`；若已有 key，再执行 `chmod 600 ./secrets/nre-pki/master.key`。目录必须对容器进程可写，不能改成 `:ro` 单文件挂载或不可变 secret projection，因为 protected restore 会暂存并原子替换 key。恢复后不要让外部同步器回写旧 key。默认兼容模式允许旧 Agent 继续访问 8080 上的控制 API。启用后量子自动迁移时，Agent 沿用现有面板地址。 [内部 PKI 升级与运维](../operations/internal-pki.md#远程-agent-后量子切换)

### 启动服务

```bash
docker compose up -d      # 启动
docker compose ps          # 看运行状态
docker compose logs -f     # 实时日志（Ctrl+C 退出）
```

默认 Compose 只监听 `127.0.0.1:8080`。首次登录从本机开一条 SSH 隧道：

```bash
ssh -L 8080:127.0.0.1:8080 user@server.example.com
```

将上面的 SSH 目标换成自己的用户名和服务器地址。然后浏览器访问 `http://127.0.0.1:8080`，输入 `API_TOKEN` 登录后即可使用面板。

健康检查接口：`http://127.0.0.1:8080/panel-api/health`

## 给面板自身启用 HTTPS

面板可以给自己提供 HTTPS。首次通过 SSH 隧道登录后，进入 **服务 → 发布服务**，选择 **发布网站（HTTP / HTTPS）**：

| 字段 | 示例 |
| --- | --- |
| 入口节点 | `local` |
| 后端地址 | `http://127.0.0.1:8080` |
| 访问地址 | `https://panel.example.com` |

确认 DNS 已把 `panel.example.com` 指向 VPS，且防火墙放行 80/443。服务生效后，local Agent 会自动申请证书并把公网 HTTPS 流量转回本机控制面。

完成后建议在 `docker-compose.yaml` 中设置：

```yaml
environment:
  NRE_PUBLIC_URL: https://panel.example.com
  NRE_TRUST_FORWARDED_HEADERS: "true"
```

这样 join script 和 Agent 更新包 URL 会使用 HTTPS 面板地址。bundled local Agent 会清洗并重写 `X-Forwarded-*` 头，因此该自代理可以开启信任；若改用其它上游反代，只有在它会丢弃客户端伪造值并写入自身值时才开启。

## 出站代理（可选）

市场仓库刷新和其它控制面 HTTP 客户端遵循 `HTTP_PROXY`、`HTTPS_PROXY` 与 `NO_PROXY`。host 网络不会让容器里的 `127.0.0.1` 自动指向 Docker Desktop 宿主代理；可按实际环境使用 `http://192.168.65.254:<端口>`，Linux 服务器则填写宿主机可达地址。把控制面、数据库、Agent 和其它内网目标加入 `NO_PROXY`，避免本地控制流量绕到出站代理。

```yaml
environment:
  HTTP_PROXY: http://192.168.65.254:7890
  HTTPS_PROXY: http://192.168.65.254:7890
  NO_PROXY: localhost,127.0.0.1,::1,10.0.0.0/8
```

如果你配置了 Cloudflare API Token：

```yaml
environment:
  ACME_DNS_PROVIDER: cf
  CF_TOKEN: <Cloudflare API Token>
```

创建 HTTPS 网站服务时会优先使用 DNS-01 申请证书，不要求 80 端口先能完成 HTTP-01 校验。Token 建议只授予 `区域 / 区域 / 读取`、`区域 / DNS / 读取`、`区域 / DNS / 编辑`，并限制到当前域名。

## 为什么默认推荐 host 网络？何时选 bridge？

- **`docker-compose.yaml`（`network_mode: host`）**：你在服务中心随时新增任意端口的端口服务或 Relay 监听器时，Agent 可直接监听宿主机端口，无需重启容器改端口映射。
- **`docker-compose.bridge.yaml`（bridge 端口映射）**：适合 Docker Desktop（macOS/Windows）、无法使用 host 网络或只开放固定端口（80/443/指定端口段）的环境。

::: warning
Host 模式下服务中配置的端口会直接占用宿主机端口；Bridge 模式下所有对外监听端口都必须在 `ports:` 中显式映射，并在宿主机/云防火墙放行。
:::

## 数据目录

Compose 把所有数据保存在宿主机的 `./data` 目录（容器内路径是 `/opt/nginx-reverse-emby/panel/data`）。

::: warning 不要提交 data 目录
`./data` 包含 Agent Token、证书私钥等敏感信息。不要提交到 Git 仓库，不要上传到公共网盘。
:::

## 切换数据库（可选）

默认 SQLite，零配置开箱即用。需要 PostgreSQL 或 MySQL 时：

**PostgreSQL：**

```yaml
environment:
  NRE_DATABASE_DRIVER: postgres
  NRE_DATABASE_DSN: "postgres://nre:nre@postgres:5432/nre?sslmode=disable"
```

**MySQL：**

```yaml
environment:
  NRE_DATABASE_DRIVER: mysql
  NRE_DATABASE_DSN: "nre:nre@tcp(mysql:3306)/nre?parseTime=true&charset=utf8mb4"
```

MySQL 需要 8.0.17 或更高版本（推荐 8.4），不支持 MariaDB。控制面板启动时会把表统一为 `utf8mb4` + 区分大小写的 `utf8mb4_0900_bin` 排序规则；已有 MySQL 库首次升级时会对仍使用其他排序规则的表做一次转换，请先备份。如需在 DSN 中自定义 `sql_mode`，请不要包含 `NO_ZERO_DATE` 和 `NO_ZERO_IN_DATE`。

已有 SQLite 数据需要迁移？见 [数据迁移](../operations/migration.md)。

## 关闭不需要的模块（可选）

```yaml
environment:
  NRE_TRAFFIC_STATS_ENABLED: "false"
```

## 下一步

- [服务中心总览](../guides/services.md)
- [网站服务（HTTP / HTTPS）](../guides/services-web.md)
- [端口服务（TCP / UDP）](../guides/services-port.md)
- [证书与 HTTPS](../guides/certificates.md)
- [节点管理（Agent）](../guides/agents.md)
