# HTTP / HTTPS 反向代理

HTTP 规则按域名把请求转发到后端服务，支持自动 ACME HTTPS、单规则 HTTP/3 (QUIC)、HTTP→HTTPS 自动跳转、Basic Auth、自定义响应头 / 安全预设 / CORS 预检、上游 TLS/SNI/超时控制、WASM 安全策略与断流续传。适合 Emby、Jellyfin、API 网关与各类 Web 应用。

## 前置条件

- 已 [部署控制面](../getting-started/deploy.md) 并能正常打开面板
- 入口域名已解析到运行规则的 Agent 节点
- 了解 [核心概念](../getting-started/core-concepts.md) 中的域名、端口和证书

## 创建 HTTP 规则

进入 **流量管理 → HTTP 规则**，选好 Agent 节点（单机选 `local`），点击 **添加规则**。

![HTTP 规则页面](/screenshots/panel-http-rules.png)

### 基础配置

| 字段 | 示例 | 说明 |
| --- | --- | --- |
| 入口域名 | `app.example.com` | 选 `http://` 或 `https://`，填用户访问的域名 |
| 后端地址 | `http://192.168.1.100:8096` | 后端实际地址，带协议和端口 |
| 标签 | `emby` | 可选，方便在面板中筛选 |
| 启用规则 | 开 | 只有开启才会生效 |

![添加 HTTP 规则](/screenshots/panel-http-rule-form.png)

Agent 会在下次心跳同步时开始监听入口域名。如果你选了 HTTPS 入口，Agent 会自动申请证书（前提是 80 和 443 端口已放行）。

### 高级选项与通用代理能力

| 选项 | 说明 |
| --- | --- |
| **HTTP→HTTPS 自动跳转** (`redirect_http_to_https`) | 仅对 `https://` 入口规则生效。开启后自动在 `:80` 合成 HTTP 跳转路由，支持状态码 `301`（永久）或 `308`（保留请求方法）；若该域名在 `:80` 已有显式冲突规则，保存时会拒绝并提示冲突 |
| **单规则 HTTP/3 (QUIC)** (`http3_enabled`) | 可按规则显式开启或关闭 HTTP/3。生效后自动在响应头下发 `Alt-Svc` 并在 UDP 443 提供 QUIC 服务（Bridge 模式需映射 `443/udp`） |
| **HTTP Basic Auth** (`basic_auth`) | 支持配置 `realm` 与多用户账号密码，服务端使用 bcrypt 哈希存储，读取 API 时自动脱敏不回显哈希。执行顺序位于 WASM `policy_ref`（WAF / IP 策略 / 速率限制）之后，避免未授权暴力破解绕过策略防护 |
| **自定义响应头** (`response_headers`) | 支持对后端响应执行 `set`（覆盖）、`add`（追加）或 `delete`（删除）操作 |
| **安全响应头预设** (`security_headers`) | 一键配置 HSTS（`hsts`、`hsts_max_age`、`hsts_include_subdomains`、`hsts_preload`）、`X-Frame-Options` 与 `Referrer-Policy` |
| **CORS 跨域配置** (`cors`) | 支持 `allow_origins`、`allow_methods`、`allow_headers`、`expose_headers`、`allow_credentials`、`max_age`，并在代理层直接响应 `OPTIONS` 预检请求 |
| **上游 TLS 与 SNI** (`upstream_tls`) | 按规则独立配置 `insecure_skip_verify`（跳过自签名后端校验）与 `server_name`（覆盖上游 TLS 握手 SNI），底层使用按规则池化的 Transport |
| **单规则超时** (`timeouts`) | 按规则覆盖 `dial_ms`、`tls_handshake_ms`、`response_header_ms`，未填写时继承 Agent 全局 HTTP 传输超时 |
| **访问日志开关** (`access_log_enabled`) | 留空时继承节点全局默认（`NRE_ACCESS_LOG_ENABLED`，默认开启）；可针对高频或敏感规则单独开启/关闭，详见 [日志与监控](./observability.md) |
| **策略绑定** (`policy_ref`) | 绑定已安装的官方 WASM 安全策略（`waf`、`ip-policy`、`rate-limit`），详见 [官方插件生态](./plugins.md) |
| **Rillight 播放加速** | 默认关闭。允许支持此功能的 Rillight 通过多条连接接收同一路回源视频，适用于播放器到入口之间的长程线路 |
| **代理 302/307 重定向** | 默认开启，把后端返回的跳转地址改写为入口域名。CDN 回源或 OAuth 回调场景需要关闭 |
| **出口 Profile** | 出站流量经过的代理，默认 `Direct` 直连，可选 SOCKS / HTTP 代理，详见 [出口 Profile 与 Relay](./egress-profiles.md) |
| **自定义请求头** (`custom_headers`) | 自定义发送给后端的请求头，以及 `pass_proxy_headers` / `user_agent` / `trusted_proxy_ranges` |
| **Relay 配置** | 添加一层或多层 Relay 隧道，流量先经过中继节点再到后端。详见 [Relay 隧道](./relay.md) |

## 验证规则

浏览器打开入口域名。能正常看到后端页面就说明规则生效了。

打不开？按顺序查：
1. DNS 是否指向 Agent 节点
2. 节点端口是否放行（HTTP 80，HTTPS 443）
3. 节点能否访问后端（`curl -I <后端地址>`）
4. 规则是否选了正确的 Agent 且已启用

更多排查见 [排障指南](../operations/troubleshooting.md)。

## 启用 HTTPS

1. 把入口域名改成 `https://app.example.com`
2. 确认 80 和 443 端口已在防火墙放行
3. 保存规则，Agent 会在同步时自动申请证书

需要通配符证书或 80 端口不可用？见 [证书与 HTTPS](./certificates.md)。

## 给面板自身代理 HTTPS

默认控制面只监听 `127.0.0.1:8080`。首次通过 SSH 隧道登录后，可以创建一条 HTTP 规则让面板给自己提供 HTTPS：

| 字段 | 示例 |
| --- | --- |
| Agent | `local` |
| 入口域名 | `https://panel.example.com` |
| 后端地址 | `http://127.0.0.1:8080` |
| 启用规则 | 开 |

确认 `panel.example.com` 已解析到 VPS，并放行 80/443。规则生效后，访问 `https://panel.example.com` 就会由 local Agent 代理回控制面。

自代理 HTTPS 可用后，在 `docker-compose.yaml` 设置：

```yaml
environment:
  NRE_PUBLIC_URL: https://panel.example.com
```

## 流式恢复

HTTP 代理内置中断恢复机制：下载或播放中途断流时自动续传。后端需要支持 `Accept-Ranges: bytes` 并返回稳定的 `ETag` 或 `Last-Modified`。

相关环境变量见 [环境变量速查](../reference/environment-variables.md)。
