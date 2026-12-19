// Area: plugin capability status mocks for DEV mode (no Go backend).
import { isDev, sleep } from './_shared.js'

const OFFICIAL_CAPABILITY_ORDER = ['waf', 'ip-policy', 'rate-limit', 'cloudflare-dns']

function isEnglishLocale() {
  try {
    return typeof localStorage !== 'undefined' && localStorage.getItem('nre_locale') === 'en-US'
  } catch {
    return false
  }
}

function buildCapabilityCatalog() {
  const en = isEnglishLocale()
  return {
    waf: {
      plugin_id: 'waf',
      display_name: en ? 'Web Firewall (WAF)' : 'Web 防火墙 (WAF)',
      description: en
        ? 'Managed HTTP security rules, observe/block mode, and false-positive allowlists.'
        : '为网站服务提供托管安全规则、观察/拦截模式与误报放行。',
      state: 'enabled',
      installed: true,
      enabled: true,
      active_version: '1.2.0',
      detail_route: '/plugins/waf',
      marketplace_route: '/plugins/marketplace/waf',
      marketplace_available: true,
      marketplace_installable: false,
      extension_points: ['http.request', 'ui.route'],
      policies: [
        {
          policy_id: 'policy:official.waf:default',
          label: en ? 'Default Protection' : '默认防护策略',
          kind: 'http.request'
        },
        {
          policy_id: 'policy:official.waf:strict',
          label: en ? 'Strict Protection' : '严格拦截策略',
          kind: 'http.request'
        }
      ]
    },
    'ip-policy': {
      plugin_id: 'ip-policy',
      display_name: en ? 'IP Policy' : 'IP 访问策略',
      description: en
        ? 'Control HTTP and L4 access using CIDR ranges, GeoIP regions, and trusted sources.'
        : '使用 CIDR 网段、GeoIP 地区与可信来源控制网站与端口访问。',
      state: 'enabled',
      installed: true,
      enabled: true,
      active_version: '1.1.0',
      detail_route: '/plugins/ip-policy',
      marketplace_route: '/plugins/marketplace/ip-policy',
      marketplace_available: true,
      marketplace_installable: false,
      extension_points: ['http.request', 'l4.accept', 'ui.route'],
      policies: [
        {
          policy_id: 'policy:official.ip-policy:allow-lan',
          label: en ? 'Allow LAN & Trusted IPs' : '仅放行内网与可信 IP',
          kind: 'http.request'
        },
        {
          policy_id: 'policy:official.ip-policy:l4-lan-only',
          label: en ? 'LAN Only (L4)' : '仅限内网接入 (L4)',
          kind: 'l4.accept'
        }
      ]
    },
    'rate-limit': {
      plugin_id: 'rate-limit',
      display_name: en ? 'Rate Limit' : '速率限制',
      description: en
        ? 'Limit HTTP request rates and new L4 connections to absorb traffic spikes.'
        : '限制网站请求速率与新建端口连接速率，抵御突发与滥用。',
      state: 'not_installed',
      installed: false,
      enabled: false,
      detail_route: '/plugins/rate-limit',
      marketplace_route: '/plugins/marketplace/rate-limit',
      marketplace_available: true,
      marketplace_installable: true,
      install_candidate: {
        source_id: 'official',
        source_kind: 'official',
        plugin_id: 'rate-limit',
        version: '1.0.0',
        digest: 'sha256:dev-rate-limit-v1'
      },
      extension_points: ['http.request', 'l4.accept'],
      policies: []
    },
    'cloudflare-dns': {
      plugin_id: 'cloudflare-dns',
      display_name: en ? 'Multi-DNS Credential Hub' : '多 DNS 凭证中心',
      description: en
        ? 'Manage DNS-01 provider credentials for automatic HTTPS certificates.'
        : '统一管理 Cloudflare、阿里云、DNSPod 等 DNS-01 证书签发凭证。',
      state: 'enabled',
      installed: true,
      enabled: true,
      active_version: '1.0.0',
      detail_route: '/plugins/cloudflare-dns',
      marketplace_route: '/plugins/marketplace/cloudflare-dns',
      marketplace_available: true,
      marketplace_installable: false,
      extension_points: ['dns.provider', 'ui.route'],
      providers: ['cloudflare', 'alidns', 'dnspod'],
      policies: []
    }
  }
}

export async function fetchPluginCapabilitiesStatus({ ids = [], agentId = '', extensionPoint = '' } = {}) {
  if (isDev) await sleep(120)
  const catalog = buildCapabilityCatalog()
  const rawIds = Array.isArray(ids)
    ? ids.map((id) => String(id || '').trim()).filter(Boolean)
    : String(ids || '').split(',').map((id) => id.trim()).filter(Boolean)
  const requested = rawIds.length > 0 ? rawIds : OFFICIAL_CAPABILITY_ORDER
  const ext = String(extensionPoint || '').trim()
  void agentId

  const capabilities = []
  const seen = new Set()
  for (const id of requested) {
    if (seen.has(id) || !catalog[id]) continue
    seen.add(id)
    const entry = catalog[id]
    const policies = ext
      ? (entry.policies || []).filter((policy) => !policy.kind || policy.kind === ext)
      : (entry.policies || [])
    capabilities.push({
      ...entry,
      policies
    })
  }

  return {
    capabilities,
    marketplace_available: true
  }
}
