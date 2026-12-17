---
description: 服务中心全部高级设置与字段参考：覆盖网站服务与端口服务的每个可配置项、默认值、分组位置与严格校验约束。
---

# 高级设置与字段参考

服务详情页的 **设置** 标签（以及向导中的「展开高级设置」）按主题分组展示全部高级配置。未偏离默认值的分组默认折叠；一旦修改任意选项，对应分组标题会显示 **已自定义** 徽标与摘要，保存前还会弹出 **变更 Diff 确认**。

本页按 UI 分组完整列出网站服务（`web`）与端口服务（`port`）的所有字段、默认值及控制面校验规则（由 `servicespec` 统一执行）。

## 1. 基本信息与节点

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| 服务名称 | `name` | 留空取访问域名或协议端口 | 仅改名称不触发新 revision、不重载代理、不重签证书 |
| 启用状态 | `enabled` | `true` | 关闭后节点停止监听并立即断开该服务旧会话 |
| 入口节点 | `entry_agent_id` | 必填 | 对外监听的节点 ID；变更入口节点将触发跨节点入口切换 |
| 服务侧节点 | `service_agent_id` | 空（同入口节点） | 实际拨号后端的节点 ID；回环/私网后端按此节点解析 |
| 入口切换模式 | `cutover_mode` | `replace` | 仅跨节点迁移入口时有效：`replace`（自动替换）或 `parallel`（平滑并行切换） |
| 服务标签 | `tags` | `[]` | 仅改标签不触发新 revision，用于列表筛选 |

## 2. 访问入口（`entry`）

### 网站服务（`kind: "web"`）

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| 访问地址 | `entry.frontend_url` | 必填 | 合法 `http://` 或 `https://` URL，同节点同主机同端口不可冲突 |
| HTTP → HTTPS 跳转 | `entry.redirect_http_to_https` | 面板 HTTPS 向导默认 `true`（直调 API 省略时默认 `false`） | **仅限 `https://` 入口且非 80 端口**；开启时校验同域名 `:80` 无冲突 |
| 跳转状态码 | `entry.redirect_http_status` | `301` | 可选 `301` 或 `308` |
| HTTP/3（QUIC） | `entry.http3_enabled` | 留空继承节点全局 | **仅限 `https://` 入口**；为 `true` 时输出 `Alt-Svc` 并启用 UDP 443 QUIC |

### 端口服务（`kind: "port"`）

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| 传输协议 | `entry.protocol` | `tcp` | `tcp` 或 `udp` |
| 监听模式 | `entry.listen_mode` | `tcp` | `tcp`（标准转发）、`tls_sni`（**仅限 TCP**）、`proxy`（SOCKS/HTTP 代理入口） |
| 监听地址 | `entry.listen_host` | `0.0.0.0` | IPv4 / IPv6 绑定地址 |
| 起始 / 结束端口 | `entry.listen_port` / `entry.listen_port_end` | 必填 / 同起始端口 | `1–65535`，`listen_port_end >= listen_port`，**端口段上限 1000 个端口**；检测同节点同协议同地址区间冲突 |
| 后端端口映射 | `entry.backend_port_mode` | `offset` | 端口段模式可选 `offset`（偏移 1:1）或 `fixed`（固定后端端口） |
| SNI 匹配域名 | `entry.sni_hosts` | `[]` | 仅 `tls_sni`；精确域名或前导通配符（`*.example.com`），禁止 IP 字面量，同地址同端口不可冲突 |
| SNI 兜底路由 | `entry.sni_default` | `false` | 仅 `tls_sni`；同地址同端口最多允许一个服务为 `true`；至少填写一个 `sni_hosts` 或开启 `sni_default` |
| 代理入口鉴权 | `entry.proxy_entry_auth` | 关闭 | 仅 `proxy` 模式；含 `enabled`、`username`、`password`（更新时密码留空保留原值）；**UDP 代理入口要求同地址同端口已存在 TCP 代理入口** |

## 3. 后端与负载均衡（`backends` / `load_balancing`）

- **网站服务后端**：支持多个 `url`（`http://` / `https://`）或 `plugin_provider`（`{instance_id, provider_id}`）。
- **端口服务后端**：支持多个 `{host, port}`（`proxy` 模式无需固定后端）。
- **负载均衡策略（`load_balancing.strategy`）**：`adaptive`（默认推荐）、`round_robin`、`random`。

## 4. 访问控制与安全（仅网站服务，除策略绑定外）

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| Basic Auth | `options.basic_auth` | 关闭 | `enabled`、`realm`、`users[{username, password}]`；后端以 bcrypt 哈希存储，API 不回显；在 WASM 策略之后执行 |
| 安全响应头预设 | `options.security_headers` | 关闭 | 支持关闭 / 标准 / 严格预设；细分字段：`hsts`、`hsts_max_age`、`hsts_include_subdomains`、`hsts_preload`、`x_frame_options`（`SAMEORIGIN`/`DENY`）、`referrer_policy` |
| 受信任代理网段 | `options.trusted_proxy_ranges` | `[]` | 仅信任这些 IP / CIDR 传入的 `X-Forwarded-For`（如前置 CDN） |

## 5. 请求与响应（仅网站服务）

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| 自定义请求头 | `options.custom_headers` | `[]` | `[{name, value}]`，转发给后端时附加或覆盖 |
| 自定义响应头 | `options.response_headers` | `[]` | `[{operation: "set"\|"add"\|"delete", name, value}]`；省略 `operation` 默认 `set`，`delete` 无需填值 |
| CORS 跨域配置 | `options.cors` | 关闭 | `enabled`、`allow_origins`、`allow_methods`、`allow_headers`、`expose_headers`、`allow_credentials`、`max_age`；**开启 `allow_credentials` 时 `allow_origins` 不得包含 `*`** |

## 6. 性能、协议与上游（网站服务） / 传输调优（端口服务）

### 网站服务

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| 传递代理头 | `options.pass_proxy_headers` | 面板向导默认 `false`（直调 API 省略时跟随 `PROXY_PASS_PROXY_HEADERS`，未设时默认 `true`） | 控制是否向上游传递 `X-Forwarded-*` / `X-Real-IP` |
| 重写 302/307 重定向 | `options.proxy_redirect` | `true` | 将后端返回的跳转地址改写为入口域名；CDN 回源或 OAuth 回调可关闭 |
| Rillight 媒体加速 | `options.rillight_acceleration` | `false` | 针对 Emby / Jellyfin 等长程流式播放优化（仅 HTTPS 生效） |
| 自定义 User-Agent | `options.user_agent` | 空（透传客户端） | 留空透传原始 `User-Agent` |
| 上游 TLS / SNI | `options.upstream_tls` | 默认校验 | `insecure_skip_verify`（跳过内网自签证书校验）、`server_name`（覆盖上游 TLS SNI） |
| 上游超时（毫秒） | `options.timeouts` | 0（继承节点默认） | `dial_ms`、`tls_handshake_ms`、`response_header_ms` |

### 端口服务（`options.tuning`）

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| PROXY Protocol | `options.tuning.proxy_protocol` | 关闭 | **仅限 TCP**；包含 `decode`、`send` 与 `trusted_peers`（IP/CIDR 列表） |

## 7. 路由、Relay 与出口（`routing` / `egress_profile_id`）

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| 路径模式 | `routing.path_mode` | `auto` | `auto`（自动判断）、`direct`（强制直连）、`relay`（自动单跳 Relay）、`custom`（自定义多跳 Relay） |
| 首选 Relay 端口 / 公网地址 | `routing.relay_listen_port` / `routing.relay_public_host` | 自动分配 / 节点公网地址 | 仅在自动新建专用监听器时作为首选值 |
| 自定义多跳 Relay 层 | `routing.relay_layers` | `[]` | 二维监听器 ID 数组（每层内为高可用并行候选，层间串行）；**展开后的总路径数不超过 32 条** |
| Relay 流量混淆 | `routing.relay_obfs` | `false` | 仅在使用 Relay 路径且为网站或 TCP 端口服务时有效 |
| 出口 Profile | `egress_profile_id` | 空（直接出网） | 引用 **高级 → 出口 Profile** 中配置的 `direct` / `socks` / `http` 出口 |

## 8. 策略、日志与迁移保留字段

| 字段 | JSON 路径 | 默认值 | 说明与约束 |
| --- | --- | --- | --- |
| WASM / 插件策略绑定 | `policy_ref` | 空 | `{id, overlay}`；`overlay` 为局部 JSON 覆盖，**序列化大小不超过 128 KiB** |
| 访问日志开关 | `access_log_enabled` | 留空继承节点默认 | `true` / `false` / `null`（跟随节点 `NRE_ACCESS_LOG_ENABLED`） |
| 迁移保留字段 | `options.legacy_unmapped` | 只读（仅迁移产生） | 升级迁移或 v1 备份导入时若遇到无法直接映射的历史字段，系统会原样保存在此并以只读提示展示，绝不静默丢弃 |
