# Nginx-Reverse-Emby

**简体中文** · [English](./README_EN.md) · [帮助中心](https://sakullla.github.io/nginx-reverse-emby/) · [下载发行版](https://github.com/sakullla/nginx-reverse-emby/releases) · [升级前必读](https://sakullla.github.io/nginx-reverse-emby/operations/upgrade-service-center)

**给网站配上 HTTPS，把家里的媒体库连到手机，或者邀请朋友加入游戏。** NRE 是一个开源、自托管的反向代理和端口转发面板。用浏览器管理一台或多台机器，面板和转发程序都用 Go 编写，无需安装 Nginx。

| 我想做什么 | 准备好 | 从这里开始 |
| --- | --- | --- |
| 在外面看 Emby / Jellyfin | 能打开的媒体库、域名和公网入口 | [从域名登录到播放](https://sakullla.github.io/nginx-reverse-emby/guides/emby-jellyfin) |
| 发布博客、网站或 API | 已运行的网站、域名和公网入口 | [用 HTTPS 打开网站](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart#website) |
| 转发游戏端口 | 公网 IP、空闲端口和游戏协议 | [用 IP 加入游戏](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart#port) |

[**安装面板**](#安装面板) · [已经装好了](#发布一个服务) · [访问失败](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting)

[![面板中的服务列表，可查看每个服务的地址和当前状态](./docs-site/public/screenshots/panel-services-list.png)](./docs-site/public/screenshots/panel-services-list.png)

*实际界面使用示例数据。点击图片可看大图。*

## 安装面板

只选一种安装方式。面板自带 `local` 节点，同机运行的应用可以直接使用它。要从公网访问，入口机器必须能接收相应端口的连接。家里没有公网 IP 时，可用云服务器做入口，再[接入家庭节点](https://sakullla.github.io/nginx-reverse-emby/guides/agents)。管理连接和转发流量有各自的网络要求，发布前检查两端的连通性。

> 旧版用户请先[备份](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore)并查看[迁移与节点升级说明](https://sakullla.github.io/nginx-reverse-emby/operations/upgrade-service-center)。旧规则会迁移到服务中心，旧版节点可能需要升级。请保留原数据和凭据。

### Linux 服务器 · Docker

在服务器的 SSH 终端运行[部署脚本](./scripts/deploy-compose.sh)。如果还没有面板域名，先在云防火墙限制公网访问 TCP `8080`。暂时使用 HTTP 时，脚本会监听公网。

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

- **有面板域名**可填已解析到服务器的 `panel.example.com`，请替换为自己的域名。默认验证需要公网 TCP 80，HTTPS 访问需要 TCP 443。Cloudflare 凭据可选。
- **没有域名**可跳过，按输出的 SSH 隧道命令在自己电脑上连接。打开“本机备用”下的完整本地网址，保留随机路径。请勿通过公网明文 HTTP 发送令牌。
- 用脚本打印的 **Panel token** 登录，妥善保存。注册令牌留给节点接入使用。若证书尚未就绪，先用隧道登录。

### Windows · 免 Docker

在目标机器的管理员 PowerShell 运行[安装脚本](./scripts/deploy-panel.ps1)。以下命令注册开机启动的服务，仅允许从本机直接打开管理面板。

```powershell
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```

打开终端打印的 **Web UI URL**，在首次设置中输入 **Setup Code**，保存生成的访问令牌供以后登录。业务端口需要单独放行。[安装、升级、日志和卸载](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy#windows)

### Docker Desktop 或固定端口映射

使用 [Bridge 部署教程](https://sakullla.github.io/nginx-reverse-emby/getting-started/deploy#bridge)。先绑定本机管理端口，再启动容器，从日志读取一次性安装码。转发游戏时还要在 Compose 中映射对应协议的外部端口。

## 发布一个服务

登录后从概览开始，或进入**服务**新建。选一条路线，把示例地址换成自己的。

- **发布网站**。假设媒体库和 Linux Host 模式的面板在同一台机器，原地址是 `http://127.0.0.1:8096`，希望通过 `https://media.example.com` 访问。把域名指向入口节点，填写这两个网址，预览路径和证书，再确认发布。用手机切换到移动数据，登录并播放。管理面板和媒体库应使用不同域名。
- **转发游戏端口**。假设同机游戏服监听 TCP `25565`，选择单端口转发，对外端口填空闲的 `25566`，目标填 `127.0.0.1:25565`。放行入口 TCP `25566`，使用另一网络的游戏客户端连接 `公网IP:25566`。其他游戏请核对 TCP 或 UDP。

`127.0.0.1` 指实际连接应用的那台机器或容器。Bridge 容器要访问宿主机可用 `host.docker.internal`，前提是宿主应用允许该连接。节点生效后仍需用真实客户端验证。[逐步图解](https://sakullla.github.io/nginx-reverse-emby/getting-started/quickstart) · [排障清单](https://sakullla.github.io/nginx-reverse-emby/operations/troubleshooting)

## 接下来可以做什么

| 目标 | 帮助 |
| --- | --- |
| 管理多个应用 | [网站与访问控制](https://sakullla.github.io/nginx-reverse-emby/guides/services-web) · [端口段与 TLS 分流](https://sakullla.github.io/nginx-reverse-emby/guides/services-port) · [高级字段](https://sakullla.github.io/nginx-reverse-emby/guides/services-advanced) |
| 接入其他机器 | [Linux / macOS / Windows 节点](https://sakullla.github.io/nginx-reverse-emby/guides/agents) · [Relay](https://sakullla.github.io/nginx-reverse-emby/guides/relay) · [内部 PKI](https://sakullla.github.io/nginx-reverse-emby/operations/internal-pki) |
| 管理证书与策略 | [HTTPS](https://sakullla.github.io/nginx-reverse-emby/guides/certificates) · [DNS 与 DDNS](https://sakullla.github.io/nginx-reverse-emby/guides/multi-dns-ddns) · [插件](https://sakullla.github.io/nginx-reverse-emby/guides/plugins) |
| 维护服务 | [日志与 Prometheus](https://sakullla.github.io/nginx-reverse-emby/guides/observability) · [告警](https://sakullla.github.io/nginx-reverse-emby/guides/alerts) · [流量额度](https://sakullla.github.io/nginx-reverse-emby/guides/traffic-quota) · [恢复](https://sakullla.github.io/nginx-reverse-emby/operations/backup-restore) |
| 自动化 | [API、MCP 授权和单服务恢复](https://sakullla.github.io/nginx-reverse-emby/reference/api) · [环境变量](https://sakullla.github.io/nginx-reverse-emby/reference/environment-variables) |

网站和 TCP 后端的周期检查、异常隔离默认关闭。升级入口节点后可先开检查，观察结果再决定是否隔离。编辑冲突时可比较改动，从历史预览并恢复单项配置。调用写接口前读取版本并发送 `If-Match`。

使用 MCP 时为每个客户端单独签发凭据，先限制在测试服务和只读权限。将面板的 `/mcp` 地址配置为 Streamable HTTP，凭据通过 Bearer 传递。授予写权限后客户端可直接更改配置，管理员可查审计、撤销授权。

请保护 `.env`、`data/`、私钥和备份。手动部署时用两个独立的 32 位以上随机值设置 `API_TOKEN` 与 `MASTER_REGISTER_TOKEN`，给监控单独设置只读 `NRE_METRICS_TOKEN`。[安全与凭据](https://sakullla.github.io/nginx-reverse-emby/reference/security)

## 参与项目

[开发与构建](https://sakullla.github.io/nginx-reverse-emby/reference/development) · [测试分层](./TESTING.md) · [转发性能测试](./scripts/http-relay-perf/README.md) · [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby)

欢迎提交 [Issue](https://github.com/sakullla/nginx-reverse-emby/issues) 或 [Pull Request](https://github.com/sakullla/nginx-reverse-emby/pulls)。反馈时请提供版本、部署方式、复现步骤和脱敏日志。

本项目采用 [GNU GPL v3.0](./LICENSE) 许可。
