# 节点管理（Agent）

Agent 是实际执行网站服务、端口服务、Relay 监听器与节点插件的工作节点。每台服务器运行一个 Agent，通过心跳主动连接控制面拉取 Snapshot v2 配置。

Docker Compose 默认自带一个内置 `local` 节点。单机使用时，所有服务选择 `local` 即可。

## 节点列表与详情

进入左侧导航 **节点**（`/agents`），可查看所有已注册节点的在线状态、服务数量（`services_count`：网站服务数 / 端口服务数）、流量与监控指标；点击任意节点进入详情页可查看 **该节点上的服务**（包含入口角色与服务侧角色）、运行日志、DDNS 与监控。

::: warning 节点版本门控（需升级）
远程 Agent 必须支持协议 v2 并上报 `service_snapshot_v2` 能力。旧版 Agent 接入控制面后，节点列表、详情页及关联服务会展示 **需升级（`config_blocked: "needs_upgrade"`）** 徽标：控制面暂停向其下发新配置，节点继续运行最后已生效配置；升级 Agent 后门控自动解除并同步最新服务。
:::

![节点管理列表](/screenshots/panel-agents.png)

## 锁定远程节点版本

在 **节点 → 编辑节点** 打开 **锁定版本** 并保存，面板会停止向这台节点下发新的 Agent 程序。服务配置仍会正常同步。内置节点随面板升级，没有这个开关。

- 面板用节点最近上报的完整 SHA-256 锁定程序。开关不可用时，先等节点上报运行包。保存时如果程序已经变化，请重新打开编辑窗口核对。
- 已指定版本的节点继续使用原来的版本策略。指定包缺失、平台不匹配或锁定后手动替换程序时，面板会提示固定包不可用，并暂停自动更新。
- 关闭开关并选择 **保存并解锁** 后，节点重新跟随面板。若运行包不同，节点会下载更新并热重启。

节点详情和 Telegram 卡片用短摘要标识运行包。安装时记录的版本号可能在热重启后保留。所有远程节点都跟随面板且运行同一份面板包时，卡片只在顶部显示一次共同的摘要。

## 通过 Relay 加速面板下载

如果节点能正常上报心跳，但下载插件或更新包很慢，可以为它单独指定一跳 [Relay](./relay.md)。

1. 在连接较好的另一台节点上启用独立的 Relay 监听器。确认慢节点能访问该监听器的对外地址和端口，中转节点能访问面板。
2. 在 **节点 → 编辑节点 → 下载中转** 中搜索节点、监听器名称或地址，选中后保存。服务自动管理的监听器不参与选择。
3. 新下载从下一次成功心跳开始使用所选路径。清除选择即可恢复 **直连控制面板**。

中转只用于从面板下载插件、数据集和 Agent 更新包。心跳、管理命令、业务流量和第三方下载地址保持原路径。带凭据的下载需要 HTTPS 或已启用的加密控制隧道。普通 HTTP 下只中转面板公开的 Agent 资源，更新包仍须通过摘要校验。

使用控制隧道时，Agent 通过独立的加密连接下载插件。首次下载至少 512 KiB 的插件文件时，面板和 Agent 会协商 gzip 压缩。传输中断后，Agent 从已保存的原始字节位置续传，校验完整文件后才应用。节点上的 Docker 镜像拉取仍由 Docker 自身的代理和镜像源设置决定。

连接中转失败时，Agent 尝试直连，并在 30 秒内跳过该中转。HTTP 拒绝、断点范围不符或文件校验失败会保留错误。停用监听器期间自动直连，重新启用后可继续使用。删除监听器或其所属节点会清除关联。

## 加入新节点

在 **节点** 页面点击 **加入节点**，获取对应平台的安装命令和一次性登记令牌。使用专用 TLS 入口时，按下文给安装命令补齐控制地址和 CA 指纹。

![加入节点](/screenshots/panel-join-agent.png)

### 兼容模式下通过面板接入

以下 Linux、macOS 和内网示例适用于 `NRE_CONTROL_TRANSPORT_MODE=compat` 下通过面板入口登记的节点。使用面板生成的一次性登记令牌。

#### Linux

```bash
curl -fsSL http://<面板地址>:8080/panel-api/public/join-agent.sh | sh -s -- \
  --register-token your-register-token \
  --install-systemd
```

#### macOS

```bash
curl -fsSL http://<面板地址>:8080/panel-api/public/join-agent.sh | sh -s -- \
  --register-token your-register-token \
  --install-launchd
```

脚本支持 `amd64` 和 `arm64` 架构。

Linux 安装会随 systemd 服务自动准备插件进程所需的 cgroup v2 子树。插件由 Agent 自身的内建启动器运行，不需要另外安装 bubblewrap、prlimit、Docker、虚拟机或 sidecar。

#### 内网 / NAT 环境

Agent 主动连接控制面，所以即使在内网或 NAT 后面，只要 Agent 能访问控制面就能工作。给 NAT 节点起个名字方便管理：

```bash
curl -fsSL http://<面板地址>:8080/panel-api/public/join-agent.sh | sh -s -- \
  --register-token your-register-token \
  --agent-name nat-edge-01 \
  --tags nat,edge \
  --install-systemd
```

### 自动迁移与受信登记

1. 已登记节点按 [远程 Agent 后量子切换](../operations/internal-pki.md#远程-agent-后量子切换) 自动迁移。首次登记和凭据恢复使用受信管理通道发放的一次性令牌。
2. 在启用了自动迁移的面板点 **加入节点**。一次性令牌附带当前 CA 指纹，使用控制面原地址与 `--control-ca-sha256`。HTTP 面板通过受信通道取得安装脚本、Agent 二进制与清单后，放在同一目录运行。
在 HTTP 面板的原地址登记时，使用本地取得的可信安装文件。

```bash
sudo sh ./join-agent.sh \
  --master-url 'http://panel.example.com:8080' \
  --register-token '<one-time-enrollment-token>' \
  --control-ca-sha256 '<ca_sha256>' \
  --install-systemd
```

已有专用 TLS 入口的部署可继续使用以下 systemd 安装命令。

```bash
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sudo sh -s -- \
  --master-url https://panel.example.com \
  --register-token '<one-time-enrollment-token>' \
  --control-url https://agent-control.example.com:8444 \
  --control-ca-sha256 '<ca_sha256>' \
  --control-transport-mode strict \
  --install-systemd
```

脚本和安装包仍从面板入口获取。登记、心跳、修订和任务通过专用 TLS 入口。迁移期间可使用相同命令并将 `--control-transport-mode` 设为 `compat`。macOS 安装去掉 `sudo`，将 `--install-systemd` 改为 `--install-launchd`。

恢复现有 Agent 时，在 **高级 → 内部 PKI** 生成绑定原 Agent ID 的一次性重登记令牌。沿用原数据目录，替换上例的令牌并加上 `--data-dir` 和 `--force-pki-reenroll`。

## join-agent.sh 参数

| 参数 | 说明 |
| --- | --- |
| `--register-token` | 必填。受信引导使用一次性登记或绑定重登记令牌 |
| `--master-url` | 面板 URL，可带原反代路径前缀。已有节点默认沿用保存的地址 |
| `--control-url` | Agent 专用 HTTPS 入口，使用与证书匹配的域名或 IP |
| `--control-ca-sha256` | 从受信面板取得的登记 CA 指纹。省略 `--control-url` 时沿用面板地址 |
| `--control-transport-mode` | 控制传输策略，默认 `compat`，严格模式设为 `strict` |
| `--force-pki-reenroll` | 在原数据目录用绑定令牌恢复现有 Agent 的 PKI 登记 |
| `--agent-name` | Agent 显示名称，默认主机名 |
| `--agent-token` | 心跳认证令牌，默认自动生成 |
| `--data-dir` | 数据存放目录。Linux 默认 `/var/lib/nre-agent` |
| `--tags` | 节点标签，逗号分隔，方便面板筛选 |
| `--install-systemd` | 注册为 systemd 服务（Linux） |
| `--install-launchd` | 注册为 launchd 服务（macOS） |

## Windows 节点（PowerShell 一键加入）

镜像内置编译了 `windows/amd64` 与 `windows/arm64` 的 `nre-agent.exe` 及 `.manifest.json` 校验清单，控制面直接托管 `/join-agent.ps1`（同时兼容 `/panel-api/public/join-agent.ps1` 与 `/api/public/join-agent.ps1`）。

在 **节点 → 加入节点** 切换到 **Windows** 标签页，可直接复制附带一次性登记令牌的 PowerShell 一键命令（支持 Windows PowerShell 5.1 与 PowerShell 7+）：

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
```

若启用了自动迁移 / 内部 PKI 受信登记（附带 CA 指纹），面板会自动补齐 `-MasterUrl` 与 `-ControlCaSha256` 参数：

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -MasterUrl 'https://panel.example.com' -ControlCaSha256 '<ca_sha256>' -RegisterToken '<one-time-enrollment-token>' -InstallService
```

脚本执行流程与安全特性：
- 自动识别架构（`amd64` / `arm64`），下载二进制与 `.manifest.json` 并严格校验文件大小与 SHA-256；
- 支持一次性 PKI 登记令牌（本地生成 ECDSA P-256 密钥与 PKCS#10 CSR）以及 `-FixedRegisterToken` 传统复用令牌模式；
- 使用受限 Windows ACL 保护配置与私钥目录（管理员权限默认 `%ProgramData%\nre-agent`，普通用户默认 `%LOCALAPPDATA%\nre-agent`）；
- `-InstallService` 会注册并启动后台服务（可用时使用 NSSM Windows Service，否则注册原生 Windows Scheduled Task `NRE-Agent`）；也可显式指定 `-InstallTask`。

常用 PowerShell 参数：

| 参数 | 说明 |
| --- | --- |
| `-RegisterToken` | 必填，一次性 PKI 登记令牌或传统复用令牌 |
| `-MasterUrl` | 控制面地址（通过面板托管脚本运行时会自动填充默认值） |
| `-ControlUrl` / `-ControlCaSha256` | 专用 Agent TLS 控制入口与受信任登记 CA 指纹 |
| `-AgentName` / `-Tags` / `-DataDir` | 节点名称（默认主机名）、标签、安装目录 |
| `-FixedRegisterToken` | 使用可复用的传统 `MASTER_REGISTER_TOKEN`（不启用 Relay mTLS） |
| `-InstallService` / `-InstallTask` | 注册并启动后台服务或原生计划任务 |
| `-Uninstall` | 停止并卸载本机 Windows Agent 运行时与任务 |

卸载 Windows Agent：

```powershell
.\join-agent.ps1 -Uninstall
```

## 升级远程 Agent {#升级远程-agent}

当节点显示 **需升级**（未上报 `service_snapshot_v2` 能力）或希望升级到最新 Agent 版本时：

- **Linux（systemd 推荐）**：执行一键修复/升级命令，保留原有数据目录与节点身份：
  ```bash
  curl -fsSL https://<面板地址>/panel-api/public/join-agent.sh | sudo sh -s -- repair-systemd
  ```
  也可通过控制面版本策略推送无停机热升级，详见 [独立 Agent 热升级](../operations/agent-hot-upgrade.md)。
- **macOS / Windows**：从控制面 `/panel-api/public/agent-assets/` 下载对应平台的最新二进制与 `.manifest.json`（核对 SHA-256），替换现有 `nre-agent` / `nre-agent.exe` 并重启 launchd / Windows 服务或计划任务。

升级后节点会在下次心跳上报 `service_snapshot_v2`，门控立即解除并应用最新服务配置。

## 从旧版 Agent 迁移

先在兼容模式下把旧版轻量 Agent 迁移到当前 Go Agent，再按 [远程 Agent 后量子切换](../operations/internal-pki.md#远程-agent-后量子切换) 启用自动迁移。

```bash
curl -fsSL http://<面板地址>:8080/panel-api/public/join-agent.sh | sh -s -- \
  migrate-from-main \
  --register-token your-register-token \
  --install-systemd
```

脚本会自动读取旧配置、复用 Agent Token、切换到新目录、验证连接，然后清理旧的运行时文件。详见 [数据迁移](../operations/migration.md)。

## 卸载 Agent

```bash
/usr/local/bin/nginx-reverse-emby-agent-uninstall.sh
```

或在线卸载：

```bash
curl -fsSL http://<面板地址>:8080/panel-api/public/join-agent.sh | sh -s -- uninstall-agent
```

卸载只清理本机文件，面板里的 Agent 记录需要手动删除。

## 配置变量

Agent 行为通过环境变量控制，完整列表见 [环境变量速查](../reference/environment-variables.md)。
