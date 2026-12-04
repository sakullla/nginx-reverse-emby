# Agent 节点管理

Agent 是执行代理规则的工作单元。每台 VPS 上运行一个 Agent，它们通过心跳主动连接控制面拉取配置。

Docker Compose 默认自带一个 `local` Agent。单机使用时所有规则选 `local` 即可。

## 节点列表

进入 **节点管理**，能看到所有已注册的 Agent 节点及其在线状态。

![节点管理列表](/screenshots/panel-agents.png)

## 加入新节点

在 **节点管理** 页面点击 **加入节点**，获取对应平台的安装命令和一次性登记令牌。使用专用 TLS 入口时，按下文给安装命令补齐控制地址和 CA 指纹。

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

恢复现有 Agent 时，在 **证书中心 → 内部 PKI** 生成绑定原 Agent ID 的一次性重登记令牌。沿用原数据目录，替换上例的令牌并加上 `--data-dir` 和 `--force-pki-reenroll`。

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

## Windows 节点

兼容模式下可通过 GitHub Releases 获取 Windows 客户端，在客户端填写面板 URL 和注册令牌。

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
