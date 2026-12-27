---
description: 使用服务中心发布与管理 HTTP/HTTPS 网站服务：向导模板、自动 HTTPS 与跳转、默认配置、多后端、插件后端、安全头、CORS、上游 TLS/超时、Rillight 加速与流式恢复。
---

# 网站服务（HTTP / HTTPS）

当你希望访客在浏览器打开 `https://app.example.com` 时，选择**网站服务**。需要游戏端口或 TLS 透传时，选择[端口转发](./services-port.md)。第一次使用可以先看[网站发布图解](../getting-started/quickstart.md#website)。

网站服务在 API 中使用 `kind: "web"`。同一服务的设置里可以继续配置多个后端、访问权限、转发路径和超时。

## 前置条件

- 已完成 [部署指南](../getting-started/deploy.md) 且至少有一个在线节点（单机默认自带 `local`）。
- 入口域名已解析到入口节点，并放行防火墙 TCP `80` / `443`（使用 HTTP/3 时还需放行 UDP `443`）。

## 通过向导发布网站服务

在**服务**中新建，或进入 `/services/new`，选择**网站服务**。确认下列信息即可，已自动选择的项目可以保留。

### 1. 类型与场景模板

根据实际需要选用场景模板。预填值仍可修改。

| 模板 | 适用场景 | 预填亮点 |
| --- | --- | --- |
| **Emby / Jellyfin 媒体库** | 家庭影院、媒体中心 | 默认指向 8096 端口，开启 HTTPS 自动跳转与 Rillight 播放加速 |
| **NAS / 内网 Web 后台** | 群晖、飞牛、路由器、管理后台 | 反向代理内网 HTTP 管理页，自动准备 HTTPS 证书 |
| **网站 / 博客 / API** | 标准网站与后端接口 | 标准 HTTPS 入口、自动跳转与 HTTP/3 支持 |
| **自定义网站服务** | 任意 Web 应用 | 空白起点，按实际需求填写 |

![发布网站服务向导](/screenshots/panel-service-wizard-web.png)

### 2. 后端与节点

- **入口节点（`entry_agent_id`）**：外部浏览器访问的目标节点（单机选 `local`）。
- **服务侧节点（`service_agent_id`）**：实际访问后端的节点；单机留空（与入口节点相同）。
- **后端地址（`backends`）**：支持两种来源，并可添加多个后端配合负载均衡（自适应 / 轮询 / 随机）：
  - **HTTP / HTTPS 地址**：例如 `http://127.0.0.1:8096` 或 `https://origin.example.net`。
  - **插件提供者（`plugin_provider`）**：安装 `webdav`、`doh`、`accelerator-sources` 等 `http.backend-provider` 插件后直接选择对应实例，无需手填本地端口。

::: tip 本机与内网后端地址
在“应用现在的地址”填服务侧节点能访问的完整网址。`127.0.0.1` 指该节点所在的机器或容器。若容器要连接宿主机，请参考[地址对照表](../getting-started/quickstart.md#address)。
:::

### 3. 访问入口

- **对外访问域名**（`entry.frontend_url`）选择 `https://`（推荐）或 `http://`，填写 `media.example.com` 等域名。
- **服务名称（`name`）**：可选，留空默认使用访问域名。

### 4. 路径与 HTTPS

- **连接路径模式（`routing.path_mode`）**：默认 `auto`（自动判断）。
  - 入口与服务侧为同一节点 → 直连，不创建 Relay 监听器。
  - 跨节点且后端为私网地址或入口不可直达 → 自动创建或复用单跳 Relay 监听器（从不修改已有共享监听器）。
- **HTTPS 自动准备**：选择 `https://` 入口时，控制面优先复用匹配域名的有效证书，或自动使用已配置的 HTTP-01 / DNS-01 签发。**证书签发失败时绝不会静默降级为 HTTP**，而是保留你的全部输入并在详情页展示具体失败原因与重试入口。
- **创建时的推荐默认值**：
  - `redirect_http_to_https`：HTTPS 入口默认 **开启**（状态码 `301`，可在确认页直接开关或改为 `308`）。
  - `pass_proxy_headers`：默认 **关闭（`false`）**；需要向上游传递 `X-Forwarded-*` / `X-Real-IP` 时，可在高级设置或服务详情的 **设置 → 上游与超时** 中开启。
  - `proxy_redirect`：默认 **开启（`true`）**，自动把上游返回的 302/307 跳转改写为入口域名。

### 5. 确认计划并发布

在预览中核对对外访问域名、应用地址、路径、监听器和证书。`POST /api/services/preview` 只做预演。若提示端口或域名冲突，修改后再确认发布。若提交超时，先在服务列表查找原域名，避免重复创建。

确认节点已应用，再从外部网络打开新网址，检查证书和登录等实际操作。出现错误时[排查域名、入口和后端](../operations/troubleshooting.md#website)。

![确认发布计划预览](/screenshots/panel-service-wizard-confirm.png)

## 网站服务核心能力速览

在向导高级折叠区或服务详情 **设置** 标签页中，可以配置原 HTTP 规则的全部能力（完整字段与约束见 [高级设置与字段参考](./services-advanced.md)）：

| 能力 | 所在分组 | 说明 |
| --- | --- | --- |
| **HTTP → HTTPS 跳转** | 入口设置 | 仅 HTTPS 非 80 端口可用，支持 `301` / `308`，自动检测同域名 `:80` 冲突 |
| **单服务 HTTP/3（QUIC）** | 性能与协议 | 仅 HTTPS 生效，自动下发 `Alt-Svc` 并在 UDP 443 提供 QUIC（Bridge 需映射 `443/udp`） |
| **HTTP Basic Auth** | 访问控制与安全 | 支持多账号 bcrypt 哈希存储（API 不回显哈希），在 WASM 策略之后执行 |
| **安全响应头预设** | 访问控制与安全 | 一键启用标准/严格预设（HSTS、`X-Frame-Options`、`Referrer-Policy`） |
| **自定义请求头 / 响应头** | 请求与响应 | 向上游附加请求头；对返回客户端的响应头执行 `set` / `add` / `delete` |
| **CORS 跨域** | 请求与响应 | 配置 `allow_origins`、`allow_methods`、`allow_headers`、`expose_headers`、`allow_credentials` 与 `max_age`，直接响应 `OPTIONS` 预检 |
| **上游 TLS / SNI / 超时** | 上游与超时 | `insecure_skip_verify`、`server_name` 覆盖以及 `dial_ms` / `tls_handshake_ms` / `response_header_ms` |
| **Rillight 播放加速** | 性能与协议 | 针对 Emby / Jellyfin 等长程大流量媒体优化播放与断流恢复 |
| **网站安全策略** | 访问控制与安全 / 策略与日志 | 选择 `waf` 或 `rate-limit`。合并版 WAF 可让本站跟随全局 Web 模式，或单独观察、拦截、关闭。关闭本站 Web 后，IP 规则仍按自身设置生效。单站 Web 覆盖上限为 32 KiB。 |
| **出口 Profile & 多跳 Relay** | 路由与 Relay | 指定 `direct`/`socks`/`http` 出口 Profile 或自定义多跳 `relay_layers`（≤32 路径） |
| **访问日志开关** | 策略与日志 | 单服务覆盖节点 `NRE_ACCESS_LOG_ENABLED` 默认值 |

## 给面板自身发布 HTTPS 自代理服务

手动 Host Compose 默认只监听 `127.0.0.1:8080`。通过 SSH 隧道登录后，按以下步骤用 `local` 节点为面板自身启用 HTTPS：

1. 进入 **服务 → 发布服务**，选择**网站服务**。
2. 入口节点选 `local`，后端地址填 `http://127.0.0.1:8080`，访问地址填 `https://panel.example.com`。
3. 确认 DNS 已指向 VPS 且 80/443 已放行，发布并等待状态变为 **运行中**。
4. 在 `docker-compose.yaml` 中补充并重启容器：

```yaml
environment:
  NRE_PUBLIC_URL: https://panel.example.com
  NRE_TRUST_FORWARDED_HEADERS: "true"
```

这样节点加入脚本和 Agent 更新包地址都会自动使用 HTTPS 面板地址。

## 流式恢复

网站服务内置中断恢复机制：大文件下载或视频播放中途断流时自动向后端续传。后端需支持 `Accept-Ranges: bytes` 并返回稳定的 `ETag` 或 `Last-Modified`。相关环境变量见 [环境变量速查](../reference/environment-variables.md#http-传输-控制面和-agent-共享)。
