---
description: Complete guide to the Nginx-Reverse-Emby Official Plugin Ecosystem — nine signed plugins across security policies, infrastructure, networking, and HTTP backend providers.
---

# Official Plugin Ecosystem

Nginx-Reverse-Emby features a signed plugin marketplace and sandboxed execution runtime. Every official plugin is verified against its signature and runs under strict resource budgets (on Linux, the sandbox automatically sets `GOMEMLIMIT` to 75% of the plugin's memory budget).

Plugins fall into three execution models:

- **Agent WASM Policy (`nre:policy/v1`)**: Runs directly inside the Agent request/connection hot path (per-plugin time and memory limits, fail-closed on error or budget exhaustion) with zero external process overhead.
- **Control-Plane / Agent RPC Service (`nre:rpc/v1`)**: Provides dedicated management pages (`ui.route`) and/or Agent execution faces (Docker Compose, Shadowsocks, managed networking).
- **HTTP Backend Provider (`http.backend-provider`)**: Selectable directly as a **Plugin Provider** backend inside any [Web Service](./services-web.md) — the host owns the private socket and public HTTPS listener so you never expose local plugin ports.

::: tip Service-Centered Plugin Management
Install official packages under **Extend → Plugins / Marketplace**. Choose `waf` or `rate-limit` in a Web service's security settings. Port services link directly to IP access control for the current node.
:::

## Nine Official Plugins

| Plugin ID | Name | Runtime & Extension Points | Summary |
| --- | --- | --- | --- |
| [`waf`](#waf) | WAF and IP access control | Control-plane RPC + Agent WASM (`ui.route`, `http.request`, `l4.accept`) | Web protection, IP and geographic rules, per-entry overrides and events |
| [`rate-limit`](#rate-limit) | Rate Limit | Agent WASM (`http.request`, `l4.accept`) | Fixed-capacity GCRA per-source and rule-global HTTP (429) & L4 new-connection rate limiter |
| [`cloudflare-dns`](#cloudflare-dns) | Multi-DNS Credential Center | Control-plane RPC (`dns.provider`, `ui.route`) | Per-domain-suffix Vault-backed credentials for 10 DNS providers feeding ACME DNS-01 & DDNS |
| [`docker-app`](#docker-app) | Docker App | Control-plane + Agent RPC (`ui.route`, `resource.group`) | Compose YAML & `.env` authoring, `docker run` converter, multi-node fleet view, workspace files, logs, and S3 Backup Center |
| [`reverse-l4`](#reverse-l4) | Reverse L4 Tunnel | Control-plane RPC (`ui.route`, `resource.group`) | Publish NAT/private TCP & UDP services to public entry Agents over host-PKI reverse channels |
| [`shadowsocks-server`](#shadowsocks-server) | Shadowsocks Server | Control-plane + Agent RPC (`ui.route`, `resource.group`) | Host-managed TCP/UDP Shadowsocks & SS2022 accounts, SIP002/QR sharing, and GeoSite/GeoIP/CIDR dataset routing |
| [`webdav`](#webdav) | File Sharing (WebDAV) | Agent RPC (`http.backend-provider`) | Web file manager and `/dav/` WebDAV endpoint with per-user Basic Auth isolation or Bearer shared access |
| [`doh`](#doh) | DNS over HTTPS | Agent RPC (`http.backend-provider`) | Zero-config RFC 8484 DoH (`/dns-query`) with optional custom upstreams |
| [`accelerator-sources`](#accelerator-sources) | Resource Accelerator | Agent RPC (`http.backend-provider`) | Zero-config Docker Registry, GitHub, Hugging Face, and npm proxy with offline Docker image pack export |

---

## Security Policy Plugins

### 1. `waf` (WAF and IP access control) {#waf}

Open **Extend → Plugins → WAF and IP access control**. On the overview, switch **Web protection** and **IP access control** independently. Confirm the change and check the node's applied state. Offline nodes keep their last applied version until they sync.

| Web | IP | Web requests | TCP, UDP and managed listeners |
| --- | --- | --- | --- |
| On | On | Check IP first, then Web | IP only |
| On | Off | Web only | Neither |
| Off | On | IP only, no WAF body read | IP only |
| Off | Off | Neither | Neither |

**Observe** runs the checks and records matches. **Off** removes the stage from the node policy, stopping inspection and observation. Saved rules, entry settings and dataset bindings are kept for later. Earlier events remain available. The table covers this package. A separate `rate-limit` policy remains independent.

New sites inherit the global Web mode. Existing explicit choices are preserved. Under Policy & Logging, a site can observe, block or turn off Web checks. Filter events by time and path to review a false positive and start an exclusion with the rule and path filled in.

#### IP access control {#ip-policy}

Set global rules or select a node and entry for a specific mode and rules. Each page shows up to 64 authorized entries. Earlier hosts return a single list of up to 64 entries across nodes. The page warns when this limit may have been reached.

- Match individual IPv4 or IPv6 addresses, CIDRs, countries or mainland Chinese provinces. Bind a dataset before using geographic rules.
- Set up to 256 global rules and 64 per-entry rules. Deny rules take priority. A configured province allowlist must also match.
- Enforced IP denials stop further checks. Observation lets the request continue.

#### Upgrade from a separate IP policy

Upgrade the control plane and all affected Agents first. Keep the old `ip-policy` instance installed until `waf` 0.5.0 activates successfully. The host needs verified official packages, one instance of each in the same resource group, a valid source mode and no pending source changes. It refuses to overwrite existing IP settings, overrides or dataset bindings on the target.

Successful activation transfers global settings, entry rules, modes and dataset bindings together. A disabled IP policy stays off. Bookmarks open the new IP tab. Writes to the old API return HTTP 410. Failed activation keeps the old instance. After migration the host refuses a rollback to a Web-only WAF package.

### 2. `rate-limit` (GCRA Rate Limiter) {#rate-limit}

Pure Agent `nre:policy/v1` WASM guest powered by the host's public `nre_host_monotonic_now` (`policy.monotonic-clock`) and `nre_host_state_cas` (`policy.atomic-state`) capabilities:

- **HTTP Admission**: Atomically checks a per-source bucket and an optional rule-global bucket using GCRA; rejections return HTTP `429 Too Many Requests` without consuming the other bucket.
- **L4 Admission**: Applies only to new TCP connections and new UDP flows; established sessions bypass admission.
- **Deterministic Isolation**: Counters are scoped to generation, policy, rule, and source, discarded deterministically on disable/generation rotation, and fail closed on capacity exhaustion or missing capability grants.

---

## Infrastructure & Networking Plugins

### 3. `cloudflare-dns` (Multi-DNS Credential Center) {#cloudflare-dns}

Control-plane RPC plugin (**Extend → Plugins → Multi-DNS Credentials**) keeping its canonical ID (`cloudflare-dns`) and Vault schema while supporting **10 DNS providers**: `cloudflare`, `aliyun`, `dnspod-cn`, `dnspod-com`, `tencent-dns`, `route53`, `digitalocean`, `hetzner`, `porkbun`, and SSRF-guarded HTTPS `webhook`. See [Multi-DNS & DDNS](./multi-dns-ddns.md) for full details.

### 4. `docker-app` (Docker Compose Management) {#docker-app}

Control-plane + Agent RPC plugin (**Extend → Plugins → Docker App**) managing Docker Compose stacks via the Agent's allowlisted local Compose proxy (no remote Docker socket exposure required):

- **Authoring & Conversion**: Built-in `docker run` → `compose.yaml` + `.env` converter (auto-extracting sensitive keys), dual-mode `.env` editor (Raw Text / Key-Value Table with `${VAR}` inspection), offline starter templates, pre-save Compose/`.env` diffs, and high-risk permission confirmation dialogs.
- **Fleet View & High-Latency Resilience**: Cross-node **All Nodes** fleet view, batch lifecycle actions, safe batch updates, visual 4-category disk cleanup (`docker system df`), and single-command batch runtime probing that preserves last-known running state with a neutral indicator if a transient probe times out.
- **Workspace Files & Logs**: Multi-language file editor (up to 1 MiB text), chunked binary upload/download (up to 32 MiB with SHA-256 verification), and an all-services merged log console with regex/level filtering.
- **S3 Backup Center**: Up to 16 named S3 repositories with scoped-secret credentials, zero-plaintext connection testing, remote `.meta.json` sync, and cross-node restore (including restoring deleted applications onto fresh nodes).

Cards, table and topology share searches and selections. Slow nodes appear in the authorized inventory first. Controls become available after verification. The log viewer displays 500 lines per page. Search and export span the entire buffered snapshot.

### 5. `reverse-l4` (Reverse L4 Tunnel) {#reverse-l4}

Control-plane RPC plugin (**Extend → Plugins → Reverse L4**) publishing internal TCP or UDP services behind NAT onto public entry nodes:

- Automatically provisions a host-managed port forwarding entry on the public entry Agent alongside an encrypted reverse channel (`channel.reverse`) dialed outbound by the private exit Agent using Internal PKI (no plaintext option).
- Optionally routes the reverse channel through user-managed Relay listeners.
- Management UI displays live channel health (`online`, `offline`, `unknown`) and handles idempotent create, toggle, update, and delete.

### 6. `shadowsocks-server` {#shadowsocks-server}

Control-plane + Agent RPC plugin (**Extend → Plugins → Shadowsocks Accounts**) running on the host's managed network runtime:

- **Protocols & Accounts**: Pure Go standard-library `aes-128-gcm`, `aes-256-gcm`, `2022-blake3-aes-128-gcm`, and `2022-blake3-aes-256-gcm`; per-user enable/disable/key rotation, automatic or custom share host, and SIP002 URI + QR sharing.
- **Dataset Routing**: Up to 16 scoped-secret upstreams and 64 ordered routing rules matching Host-managed GeoSite (including `category-ai-!cn`), GeoIP, CIDR, and custom HTTPS remote datasets to `direct`, `reject`, or an upstream. Includes TCP TLS SNI / HTTP `Host` sniffing, live upstream handshake testing, and secret-free JSON export/import.

---

## HTTP Backend Provider Plugins

Deploy any of the three plugins below to an Agent, then pick **Plugin Provider** as the backend inside a [Web Service](./services-web.md) to publish it on your HTTPS domain with zero local port exposure:

### 7. `webdav` (File Sharing) {#webdav}

Provides a modern web file browser and `/dav/` WebDAV server on your domain:
- Supports HTTP Basic Auth (each valid username gets its own isolated directory automatically) or `Authorization: Bearer <password>` (shared root access).
- Defaults to an instance-owned `share/` directory, or mounts an explicit absolute `root_path` into the Agent sandbox; stopping or closing never deletes user files.

### 8. `doh` (DNS over HTTPS) {#doh}

Open the site to copy the `/dns-query` endpoint, scan a QR code or test the connection. Custom `upstreams` are optional. Diagnostics support international domain names and PTR lookups. A combined A + AAAA query shows the first reply immediately. Retry just the failed lookup after a timeout or server failure.

### 9. `accelerator-sources` (Resource Accelerator) {#accelerator-sources}

Paste a link, command or image name into the converter. Batch results identify the lines to fix. The quick reference covers Docker, GitHub, Hugging Face, npm, PyPI, Go and Cargo.

Search Docker Hub, filter tags by architecture and package up to 16 images. Preparation reports the compressed size of distinct layers. The archive size may differ. A link is valid for one download within five minutes using the browser or the provided `curl` command. Prepare again after editing the list, changing the architecture or letting the link expire.
