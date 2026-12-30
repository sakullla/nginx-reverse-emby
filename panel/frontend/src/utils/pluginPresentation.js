import { redactText } from './redactText.js'

/**
 * Shared presentation helpers for installed plugins, marketplace packages,
 * plugin detail pages, and repository sources.
 *
 * All UnoCSS Phosphor icon classes are written as complete static string
 * literals so UnoCSS statically extracts them into the bundle.
 */

export function pluginLoadError(cause, fallback, t) {
  const raw = redactText(cause?.message || '').trim()
  if (/status code 5\d\d|network error|failed to fetch|\b502\b/i.test(raw)) {
    return t('plugins.common.serviceUnavailable')
  }
  return raw || fallback || t('plugins.common.loadFailed')
}

export function formatVersionTag(version) {
  const text = String(version || '').trim()
  if (!text || text === '—') return ''
  return /^v/i.test(text) ? text : `v${text}`
}

const ICON_MAP = {
  http: { icon: 'i-ph-globe-simple', tone: 'primary' },
  security: { icon: 'i-ph-shield-check', tone: 'warning' },
  network: { icon: 'i-ph-broadcast', tone: 'info' },
  control: { icon: 'i-ph-sliders-horizontal', tone: 'success' },
  default: { icon: 'i-ph-puzzle-piece', tone: 'primary' }
}

function collectTokens(item) {
  if (!item || typeof item !== 'object') return { caps: [], runtimeKind: '', hostScope: '', hintText: '', hasHttp: false, hasUi: false }

  // Support both marketplace package wrapper ({ plugin, source }),
  // installed plugin summary/detail item, and raw detail object ({ plugin, package }).
  const plugin = item.plugin || item
  const pkg = item.package || item.detail || null
  const manifest = pkg?.manifest || plugin.manifest || {}
  const runtime = pkg?.runtime || plugin.runtime || manifest.runtime || {}

  const rawCaps = [
    ...(Array.isArray(plugin.capabilities) ? plugin.capabilities : []),
    ...(Array.isArray(manifest.extension_points) ? manifest.extension_points : []),
    ...(Array.isArray(item.capabilities) ? item.capabilities : [])
  ]
  const caps = [...new Set(rawCaps.map((value) => String(value || '').trim().toLowerCase()).filter(Boolean))]

  const providers = manifest.http_backend_providers || pkg?.http_backend_providers || plugin.http_backend_providers
  const hasHttp = Boolean(
    item.has_http_backend
    || plugin.has_http_backend
    || caps.includes('http.backend-provider')
    || (Array.isArray(providers) && providers.some((provider) => String(provider?.id || '').trim()))
  )
  const hasUi = Boolean(
    item.ui_route_id
    || plugin.ui_route_id
    || manifest.ui_route_id
    || caps.includes('ui.route')
    || caps.includes('resource.group')
  )

  const runtimeKind = String(runtime.kind || plugin.runtime_kind || '').trim().toLowerCase()
  const hostScope = String(runtime.host_scope || plugin.runtime_host_scope || '').trim().toLowerCase()
  const hintText = [
    plugin.plugin_id,
    plugin.id,
    plugin.name,
    manifest.name,
    plugin.description,
    manifest.description
  ].filter(Boolean).join(' ').toLowerCase()

  return { caps, runtimeKind, hostScope, hintText, hasHttp, hasUi }
}

/**
 * Classify a plugin or marketplace package into a broad capability category:
 * 'http' | 'security' | 'control' | 'other'
 */
export function pluginCategory(item) {
  const { caps, runtimeKind, hostScope, hintText, hasHttp, hasUi } = collectTokens(item)

  if (
    runtimeKind === 'wasm-policy'
    || caps.some((cap) => cap.includes('waf') || cap.includes('policy') || cap.includes('auth') || cap.includes('rate'))
    || /\b(waf|firewall|shield|guard|policy)\b|防火墙|安全|策略/.test(hintText)
  ) {
    return 'security'
  }
  if (hasHttp || caps.some((cap) => cap.startsWith('http.'))) {
    return 'http'
  }
  if (hasUi || hostScope === 'control-plane') {
    return 'control'
  }
  return 'other'
}

// Hosting and capability are separate. A DNS provider can run on the
// control plane and still belongs in a search for network plugins.
export function pluginCatalogCategory(item) {
  const category = pluginCategory(item)
  if (category === 'security' || category === 'http') return category
  const { caps, hintText } = collectTokens(item)
  if (
    caps.some(cap => /(?:^|[.:-])(?:dns|ddns|net|network|proxy)(?:[.:-]|$)/.test(cap))
    || /\b(ddns|dns|cloudflare|cdn|proxy|tunnel|accel)\b|加速|解析/.test(hintText)
  ) return 'network'
  return category
}

export function pluginVisual(item) {
  return ICON_MAP[pluginCatalogCategory(item)] || ICON_MAP.default
}

export function pluginCategoryLabel(item, t) {
  const category = pluginCatalogCategory(item)
  return category === 'other' ? '' : t('plugins.marketplace.categories.' + category)
}

/**
 * Numeric package size in bytes for sorting marketplace packages.
 */
export function packageSizeBytes(item) {
  const blob = Number(item?.plugin?.blob_size)
  if (Number.isFinite(blob) && blob > 0) return blob
  const artifacts = Array.isArray(item?.plugin?.artifacts) ? item.plugin.artifacts : []
  const total = artifacts.reduce((sum, artifact) => sum + (Number(artifact?.size) || 0), 0)
  return total > 0 ? total : 0
}

/**
 * Format a repository risk_label for compact row badges without duplicating
 * "official" next to an Official badge, while preserving custom labels verbatim.
 */
export function repositoryRowRiskLabel(source, t) {
  const raw = String(source?.risk_label || '').trim()
  const normalized = raw.toLowerCase()
  if (source?.kind === 'official' && (!raw || normalized === 'official')) {
    return ''
  }
  if (!raw) return t('plugins.common.riskUnlabeled')
  if (normalized === 'community') return t('plugins.repositories.riskLabels.community')
  if (normalized === 'untrusted') return t('plugins.repositories.riskLabels.untrusted')
  if (normalized === 'unofficial_source_supply_chain_risk') return t('plugins.repositories.riskLabels.review')
  if (normalized === 'review') return t('plugins.repositories.riskLabels.review')
  return raw
}

export function publishedEntryHref(rawURL) {
  const raw = String(rawURL || '').trim()
  if (!raw || /[\s\\]/.test(raw) || raw.startsWith('/') || redactText(raw) !== raw || raw.includes('[REDACTED]')) return ''
  const href = /^https?:\/\//i.test(raw) ? raw : 'https://' + raw
  if (!/^https?:\/\/[^/]/i.test(href) || (!/^https?:\/\//i.test(raw) && /^[\w+.-]+:\/\//.test(raw))) return ''
  try {
    const url = new URL(href)
    return url.username || url.password ? '' : href
  } catch {
    return ''
  }
}

export function publishedEntryLabel(rawURL) {
  const href = publishedEntryHref(rawURL)
  return href ? new URL(href).host : ''
}
