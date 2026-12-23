# 证书与 HTTPS

要让访客通过 HTTPS 安全访问你的服务，你需要 TLS 证书。控制面可以自动申请、续期和管理证书，不需要手动操作命令行。

## 三种证书来源（如何选择）

```mermaid
flowchart TD
    Q1{"是否需要通配符证书 (*.example.com)<br/>或入口无法开放公网 TCP 80？"}
    Q1 -->|"否（常规单域名 + 80/443 可达）"| H1["✅ HTTP-01 自动签发（零配置首选）<br/>发布 HTTPS 网站时自动申请与续期"]
    Q1 -->|"是"| Q2{"是否已有商业 / 自签证书文件？"}
    Q2 -->|"否（希望自动续期）"| D1["✅ DNS-01 自动签发<br/>推荐安装 cloudflare-dns 多 DNS 插件<br/>或配置 ACME_DNS_PROVIDER=cf + CF_TOKEN"]
    Q2 -->|"是"| M1["📄 手动上传 PEM 证书<br/>需在到期前手动更新"]
```

| 方式 | 适合场景 |
| --- | --- |
| **自动签发（HTTP-01）** | 有域名、能开放 80/443 端口。推荐首选 |
| **DNS-01 验证** | 无法开放 80 端口，或需要通配符证书（`*.example.com`） |
| **手动上传** | 已有商业证书或自签证书 |

## 证书中心

进入左侧导航 **证书**（`/certs`）管理所有公网业务证书（ACME 自动签发与手动上传的 PEM 证书）。页面直接展示每张证书当前**被哪些服务使用**，支持批量操作；删除某个服务时，与其他服务共享的证书会自动保留。

| 模板 | 说明 |
| --- | --- |
| 网站 HTTPS | 给网站服务使用 |
| 手动上传证书 | 粘贴已有 PEM 证书、私钥和可选 CA 链 |

Relay 的 tunnel identity、内部 CA、轮转、撤销与受保护备份属于独立的内部安全域，位于侧边栏 **高级 → 内部 PKI**（`/pki`），与公网业务证书严格隔离。

![证书管理列表](/screenshots/panel-certificates.png)

![创建证书表单](/screenshots/panel-certificate-form.png)

## HTTP-01 自动签发（推荐）

Go 签发流程新建证书私钥时默认使用 RSA 3072 位。使用旧版 `deploy.sh` 新申请的 ECDSA 证书默认使用 P-384。复用已有私钥的续期继续沿用原密钥，ACME 账户也无需重新注册。 [Let’s Encrypt 算法建议](https://letsencrypt.org/2026/12/03/crypto-algorithms)

最简单的方式。在服务中心创建 `https://` 入口的网站服务后，控制面会自动复用匹配的已有证书或通过 HTTP-01 自动签发，无需单独打开证书页。

前置条件：
1. 域名已解析到入口节点
2. 入口节点 80 端口可访问（用于验证域名所有权）
3. 443 端口放行（提供 HTTPS 服务）

如果签发失败，服务不会静默降级为 HTTP；可在服务详情页或 **证书** 页面查看具体错误并点击重试。

## DNS-01 验证（Cloudflare 与多 DNS 凭证中心）

以下情况需要用 DNS-01：
- 节点无法开放 80 端口（内网、端口被占用）
- 需要通配符证书（`*.example.com`）
- 给内网域名签发证书

控制面支持两类 DNS-01 凭据与路由模式：

1. **多 DNS 凭证中心插件（推荐，`cloudflare-dns`）**：安装官方 `cloudflare-dns` 插件后，可按域名后缀绑定 10 种 DNS 服务商（Cloudflare、阿里云、DNSPod 国内/国际、腾讯云 DNS、AWS Route 53、DigitalOcean、Hetzner、Porkbun、HTTPS Webhook）。ACME DNS-01 与 Agent DDNS 会按最长后缀匹配自动路由：
   - **非 Cloudflare 服务商**（`aliyun`、`dnspod-cn`、`dnspod-com`、`tencent-dns`、`route53`、`digitalocean`、`hetzner`、`porkbun`、`webhook`）：统一通过插件记录接口 `/.nre/providers/dns/records/{ensure,delete}` 完成 DNS-01，**无需**设置 `ACME_DNS_PROVIDER` 环境变量；
   - **Cloudflare 映射**（`cloudflare`）：控制面仍需设置 `ACME_DNS_PROVIDER=cf` 以启用 Cloudflare ACME DNS-01 签发/续期流程，签发时优先使用 `cloudflare-dns` 插件中按域名后缀绑定的 Token。
2. **环境变量全局 Cloudflare Token 兜底**：未命中任何插件域名映射时，若控制面配置了 `ACME_DNS_PROVIDER=cf` 及 Cloudflare Token，则会回退使用该全局 Token：

```ini
ACME_DNS_PROVIDER=cf
CF_TOKEN=your-cloudflare-api-token
```

总结：非 Cloudflare 插件服务商配置好域名映射后即可直接用于 ACME DNS-01；而 Cloudflare DNS-01（无论通过 `cloudflare-dns` 插件的 `cloudflare` 映射还是 `CF_TOKEN` 环境变量兜底）都需要在控制面设置 `ACME_DNS_PROVIDER=cf`。某个域名既无有效插件映射又无环境变量 Token 时，该次签发或续期失败。详情见 [多 DNS 与 DDNS](./multi-dns-ddns.md)。

### 获取 Cloudflare API Token

1. 登录 [Cloudflare Dashboard](https://dash.cloudflare.com)
2. 进入 **My Profile → API Tokens → Create Token**，选 Custom Token
3. 配置权限：

| 权限 | 用途 |
| --- | --- |
| 区域 / 区域 / 读取 | 读取域名区域信息 |
| 区域 / DNS / 读取 | 读取现有 DNS 记录 |
| 区域 / DNS / 编辑 | 创建和删除验证用的临时记录 |

4. 区域资源选 **特定区域 / 你的域名**
5. 不限制客户端 IP

![Cloudflare API Token 权限](/screenshots/cloudflare-token-permissions.png)

环境变量全局 Token 只在解析未命中时作为兜底。支持多种名称，按优先级依次尝试：`CLOUDFLARE_DNS_API_TOKEN` > `CF_DNS_API_TOKEN` > `CF_TOKEN` > `CF_Token`。填任意一个即可，同时设置了多个时优先级高的生效。映射命中时不会再混用这份全局 Token。

::: warning Token 安全
CF_TOKEN 能操作 DNS 记录，不要提交到仓库。定期轮换 Token。更多安全建议见 [安全最佳实践](../reference/security.md)。
:::

## 手动上传证书

已有证书时直接上传：

1. 创建证书时把「证书来源」选为 **手动上传**
2. 填入证书 PEM、私钥 PEM，可选填 CA 链 PEM
3. 自签证书需勾选「标记为自签名证书」

::: tip 手动上传的证书不会自动续期
到期前需要手动更新。优先使用自动签发。
:::

## 内部 Relay PKI

生产 Relay mTLS 使用内部 PKI 签发的 Agent/listener tunnel identity，不从公网证书域创建，也不能用公网 ACME 或普通手动上传证书替代。请在 **高级 → 内部 PKI** 查看 identity、CA generation、有效期、轮转、撤销和受保护备份。既有 Relay CA/Pin 配置仅在维护升级激活前保留；完成激活后不能作为降级或恢复路径。详见 [内部 PKI 运维](../operations/internal-pki.md) 和 [Relay 协议内幕](../reference/relay-internals.md)。

## 自动续期

Let's Encrypt 证书有效期 90 天。控制面每 24 小时检查一次，对临近到期的证书自动续期。

DNS-01 续期需要该域名解析到的 Token（映射或环境变量兜底）持续有效。Token 过期会导致续期失败。

## HTTP/3

HTTP/3 支持两种控制粒度：

- **单服务开关（推荐）**：在 [网站服务](./services-web.md) 的入口/协议设置中按需开启 `http3_enabled`，生效后自动在响应中下发 `Alt-Svc` 并开启 QUIC 服务；
- **节点全局默认**：通过环境变量为节点设置默认状态：

```ini
NRE_HTTP3_ENABLED=true
```

开启后 HTTPS 入口同时支持 HTTP/3（QUIC，使用 UDP 443），不影响 HTTP/1.1 和 HTTP/2。若采用 Bridge Compose，请确保映射 `443/udp` 并在防火墙放行 UDP 443。
