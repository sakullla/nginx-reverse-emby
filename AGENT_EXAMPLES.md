# Agent Examples / 远程节点接入速查

当前执行面已全面切换为纯 Go `nre-agent`（支持 `linux`、`darwin`、`windows` 的 `amd64` 与 `arm64` 架构）。控制面默认监听 `8080`（或你的 HTTPS 面板域名），并直接托管 `join-agent.sh`、`join-agent.ps1` 与已编译的各平台 Agent 二进制及 `.manifest.json` 校验清单。

> **最简单的方式**：直接打开面板 **节点 → 加入节点**，选择平台并复制带一次性登记令牌的命令。完整文档见 [节点管理指南（中文）](https://sakullla.github.io/nginx-reverse-emby/guides/agents) · [Agent Nodes Guide (EN)](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents)。

---

## Linux（systemd 服务）

```sh
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sudo sh -s -- \
  --register-token '<one-time-enrollment-token>' \
  --agent-name edge-01 \
  --tags edge,emby \
  --install-systemd
```

如在临时 HTTP 面板（默认端口 `8080`）上接入，将 URL 替换为 `http://<面板地址>:8080/panel-api/public/join-agent.sh`。

## macOS（launchd 服务）

```sh
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
  --register-token '<one-time-enrollment-token>' \
  --agent-name mac-mini-home \
  --tags home,media \
  --install-launchd
```

## Windows（PowerShell 原生服务 / 计划任务）

控制面镜像已内置 `windows/amd64` 与 `windows/arm64` 的 `nre-agent.exe` 与 `.manifest.json`，并直接托管 `/join-agent.ps1`（等价路径 `/panel-api/public/join-agent.ps1`）。支持 Windows PowerShell 5.1 与 PowerShell 7+。

在**管理员 PowerShell** 中执行（安装为原生 Windows 服务，无需 NSSM；普通用户可用 `-InstallTask` 注册计划任务）：

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) `
  -RegisterToken '<one-time-enrollment-token>' `
  -AgentName 'win-home-01' `
  -Tags 'home,windows' `
  -InstallService
```

卸载 Windows Agent：

```powershell
.\join-agent.ps1 -Uninstall
```

---

## 内部 PKI 受信登记与专用 TLS 控制入口

启用内部 PKI 自动迁移或专用 Agent TLS 控制入口（`NRE_AGENT_CONTROL_LISTEN`）时，在面板 **节点 → 加入节点** 复制附带 `--control-ca-sha256`（以及可选 `--control-url`）的命令：

```sh
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sudo sh -s -- \
  --master-url https://panel.example.com \
  --register-token '<one-time-enrollment-token>' \
  --control-url https://agent-control.example.com:8444 \
  --control-ca-sha256 '<ca_sha256>' \
  --control-transport-mode strict \
  --install-systemd
```

Windows PowerShell 对应参数为 `-MasterUrl`、`-ControlUrl`、`-ControlCaSha256` 与 `-ControlTransportMode`。

---

## 常用参数对照

| 功能 | Linux / macOS (`join-agent.sh`) | Windows (`join-agent.ps1`) |
| :--- | :--- | :--- |
| 登记令牌（必填） | `--register-token` | `-RegisterToken` |
| 控制面地址 | `--master-url` | `-MasterUrl` |
| 节点名称 / 标签 | `--agent-name` / `--tags` | `-AgentName` / `-Tags` |
| 数据目录 | `--data-dir`（默认 `/var/lib/nre-agent`） | `-DataDir`（默认 `%ProgramData%\nre-agent`） |
| 专用控制 TLS / CA 指纹 | `--control-url` / `--control-ca-sha256` | `-ControlUrl` / `-ControlCaSha256` |
| 传统复用令牌模式 | *(兼容模式默认支持)* | `-FixedRegisterToken` |
| 安装后台服务 | `--install-systemd` / `--install-launchd` | `-InstallService` / `-InstallTask` |
| 升级 / 修复 | `join-agent.sh repair-systemd` | `-Upgrade` / `-Repair` |
| 卸载 | 停止并移除对应 systemd / launchd 单元 | `-Uninstall` |

---

## 脚本自动完成的工作

1. 自动识别操作系统与 CPU 架构（`amd64` / `arm64`），下载 `nre-agent` 与 `.manifest.json` 并校验文件大小与 SHA-256；
2. 生成并安全保存 `agent.env`（Linux/macOS 权限受限；Windows 应用受限 ACL）；
3. 完成节点注册与内部 PKI 身份签发（使用一次性登记令牌时）；
4. 注册并启动后台服务（Linux systemd / macOS launchd / Windows Service 或 Scheduled Task）。
