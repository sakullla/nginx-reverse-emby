import { isAllAgentsFilter, normalizeAgentFilter } from './agentFilter.js'
import { locale } from '../i18n/index.js'

function isEn() {
  return locale.value === 'en-US'
}

const PATH_SUMMARY_EN = {
  '本机直连': 'Local Direct',
  '单跳 Relay 转发': 'Single-Hop Relay',
  '跨节点 Relay': 'Cross-Node Relay',
  '自定义规则直连': 'Custom Rule Direct',
  '直连转发': 'Direct Forwarding',
  '等待路径规划': 'Pending Path Planning',
}

const TRAFFIC_LABEL_EN = {
  '近 24 小时': 'Last 24h',
  '今日': 'Today',
  '本月': 'This month',
  '当前周期': 'Current cycle',
}

const SERVICE_SUMMARY_EN = {
  '已就绪': 'Ready',
  '失败': 'Failed',
  '待确认': 'Pending confirmation',
  '处理中': 'Pending',
  '等待确认': 'Pending confirmation',
  '等待新入口生效': 'Waiting for new entry',
  '准备新入口': 'Preparing new entry',
  '退役旧入口': 'Retiring old entry',
}

export function localizeServiceText(value) {
  const text = String(value || '').trim()
  if (!text || !isEn()) return text
  return SERVICE_SUMMARY_EN[text] || text
}

export const ACCESS_SERVICE_TAG_PREFIX = 'nre-access-service:'

function getRetainedBeforeDelete() {
  if (isEn()) {
    return [
      { kind: 'certificate', reason: 'Shared certificates and certificates not exclusively owned by this service will be retained' },
      { kind: 'relay_listener', reason: 'Listeners still referenced or not created by this service will be retained' },
      { kind: 'agent', reason: 'Nodes will be retained' },
    ]
  }
  return [
    { kind: 'certificate', reason: '共享证书和不是本服务单独拥有的证书会保留' },
    { kind: 'relay_listener', reason: '仍被引用或不是本服务创建的监听器会保留' },
    { kind: 'agent', reason: '节点会保留' },
  ]
}

export function newIdempotencyKey() {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID()
  const bytes = new Uint8Array(16)
  if (globalThis.crypto?.getRandomValues) globalThis.crypto.getRandomValues(bytes)
  if (bytes.some((value) => value !== 0)) {
    return Array.from(bytes, (value) => value.toString(16).padStart(2, '0')).join('')
  }
  return `ui-${Date.now().toString(16)}-${Math.random().toString(16).slice(2)}`
}

export function reuseIdempotencyKey(session, operation, body) {
  const serialized = JSON.stringify(body ?? null)
  const current = session?.[operation]
  if (current?.key && current.body === serialized) return session
  return {
    ...(session || {}),
    [operation]: { key: newIdempotencyKey(), body: serialized },
  }
}

export function accessServiceIdFromTags(tags) {
  const list = Array.isArray(tags) ? tags : []
  const tag = list.find((item) => String(item).startsWith(ACCESS_SERVICE_TAG_PREFIX))
  return tag ? String(tag).slice(ACCESS_SERVICE_TAG_PREFIX.length) : ''
}

export function ruleServiceLink(rule) {
  const id = accessServiceIdFromTags(rule?.tags)
  if (!id) return null
  return { id, to: `/services?id=${encodeURIComponent(id)}` }
}

export function advancedRuleHref(rule) {
  const params = new URLSearchParams()
  if (rule?.agent_id) params.set('agentId', String(rule.agent_id))
  if (rule?.id != null && rule.id !== '') params.set('search', `#id=${rule.id}`)
  const query = params.toString()
  return query ? `/rules?${query}` : '/rules'
}

export function isHttpUrl(value) {
  try {
    const url = new URL(String(value || '').trim())
    return (url.protocol === 'http:' || url.protocol === 'https:') && Boolean(url.hostname)
  } catch {
    return false
  }
}

export function safeHttpHref(value) {
  const text = String(value || '').trim()
  return isHttpUrl(text) ? text : ''
}

function knownAgentIds(agents) {
  return new Set((Array.isArray(agents) ? agents : []).map((agent) => String(agent?.id ?? '')))
}

export function validateServiceDraft(draft, agents = []) {
  const errors = {}
  const en = isEn()
  if (!isHttpUrl(draft?.backend_url)) {
    errors.backend_url = en ? 'Backend URL must be an http or https URL with a hostname' : '后端 URL 必须是带主机名的 http 或 https 地址'
  }
  if (!isHttpUrl(draft?.entry_url)) {
    errors.entry_url = en ? 'Entry URL must be an http or https URL with a hostname' : '入口地址必须是带主机名的 http 或 https 地址'
  }
  const known = knownAgentIds(agents)
  if (!draft?.service_agent_id || !known.has(String(draft.service_agent_id))) {
    errors.service_agent_id = en ? 'Service node does not exist' : '服务侧节点不存在'
  }
  if (!draft?.entry_agent_id || !known.has(String(draft.entry_agent_id))) {
    errors.entry_agent_id = en ? 'Entry node does not exist' : '入口节点不存在'
  }
  const portText = draft?.relay_listen_port
  if (portText != null && String(portText).trim() !== '') {
    const port = Number(portText)
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      errors.relay_listen_port = en ? 'Invalid listen port' : '监听端口无效'
    }
  }
  return errors
}

export function servicePayload(draft) {
  const payload = {
    name: String(draft?.name || '').trim(),
    backend_url: String(draft?.backend_url || '').trim(),
    service_agent_id: String(draft?.service_agent_id || '').trim(),
    entry_agent_id: String(draft?.entry_agent_id || '').trim(),
    entry_url: String(draft?.entry_url || '').trim(),
  }
  const portText = draft?.relay_listen_port
  if (portText != null && String(portText).trim() !== '') {
    payload.relay_listen_port = Number(portText)
  }
  const host = String(draft?.relay_public_host || '').trim()
  if (host) payload.relay_public_host = host
  return payload
}

function forwardingSnapshot(value) {
  return {
    backend_url: String(value?.backend_url || '').trim(),
    entry_url: String(value?.entry_url || '').trim(),
    entry_agent_id: String(value?.entry_agent_id || '').trim(),
    service_agent_id: String(value?.service_agent_id || '').trim(),
    relay_listen_port: value?.relay_listen_port == null || String(value.relay_listen_port).trim() === ''
      ? ''
      : String(Number(value.relay_listen_port)),
    relay_public_host: String(value?.relay_public_host || '').trim(),
  }
}

export function forwardingChanged(before, draft) {
  return JSON.stringify(forwardingSnapshot(before)) !== JSON.stringify(forwardingSnapshot(draft))
}

export function simplifiedForwardingChanged(before, draft) {
  const left = forwardingSnapshot(before)
  const right = forwardingSnapshot(draft)
  return left.backend_url !== right.backend_url
    || left.entry_url !== right.entry_url
    || left.entry_agent_id !== right.entry_agent_id
    || left.service_agent_id !== right.service_agent_id
}

export function isNameOnlyChange(service, draft) {
  if (!service) return false
  const nameChanged = String(draft?.name || '').trim() !== String(service?.name || '').trim()
  return nameChanged && !forwardingChanged(service, draft)
}

export function errorRequestsRelayInput(message) {
  const text = String(message || '')
  return text.includes('relay_listen_port') || text.includes('relay_public_host')
}

export function pathText(path) {
  const en = isEn()
  const rawSummary = String(path?.summary || '').trim()
  const summary = en ? (PATH_SUMMARY_EN[rawSummary] || rawSummary) : rawSummary
  const mode = String(path?.mode || '').trim()
  if (summary && mode) return en ? `${summary} (${mode})` : `${summary}（${mode}）`
  return summary || mode || (en ? 'Path not yet returned by control plane' : '控制面尚未返回路径')
}

function formatPresentBytes(value) {
  const number = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(number) || number < 0) return isEn() ? 'No data' : '无数据'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let size = number
  let unitIndex = 0
  while (size >= 1024 && unitIndex < units.length - 1) {
    size /= 1024
    unitIndex += 1
  }
  if (unitIndex === 0) return `${Math.round(size)} ${units[unitIndex]}`
  return `${size.toFixed(size >= 10 ? 1 : 2)} ${units[unitIndex]}`
}

function hasPresentByte(value, key) {
  return value != null && Object.prototype.hasOwnProperty.call(value, key) && value[key] != null && value[key] !== ''
}

// Missing service bytes stay "无数据" / "No data". Do not call trafficStats formatters:
// those coerce a missing sample to 0.
export function serviceTrafficText(traffic) {
  const en = isEn()
  const noData = en ? 'No data' : '无数据'
  if (!traffic || typeof traffic !== 'object') return { text: noData, detail: '' }
  const state = String(traffic.state || '')
  if (state === '' || state === 'unavailable') return { text: noData, detail: '' }
  const rawDetail = String(traffic.label || '')
  const detail = en ? (TRAFFIC_LABEL_EN[rawDetail] || rawDetail) : rawDetail
  const hasAccounted = hasPresentByte(traffic, 'accounted_bytes')
  const hasRx = hasPresentByte(traffic, 'rx_bytes')
  const hasTx = hasPresentByte(traffic, 'tx_bytes')
  if (!hasAccounted && !hasRx && !hasTx) {
    return { text: noData, detail }
  }
  const parts = []
  if (hasAccounted) parts.push(formatPresentBytes(traffic.accounted_bytes))
  if (!hasAccounted && hasRx) parts.push(en ? `RX ${formatPresentBytes(traffic.rx_bytes)}` : `收 ${formatPresentBytes(traffic.rx_bytes)}`)
  if (!hasAccounted && hasTx) parts.push(en ? `TX ${formatPresentBytes(traffic.tx_bytes)}` : `发 ${formatPresentBytes(traffic.tx_bytes)}`)
  return { text: parts.join(' / '), detail }
}

export function certificateText(certificate) {
  const en = isEn()
  const state = String(certificate?.state || 'none')
  if (state === 'none') return { label: en ? 'No Cert' : '无证书', detail: '' }
  if (state === 'error') return { label: en ? 'Failed' : '失败', detail: String(certificate?.last_error || '') }
  if (state === 'ready') {
    const expiry = String(certificate?.not_after || '').trim()
    return { label: expiry ? (en ? `Expires ${expiry}` : `到期 ${expiry}`) : (en ? 'Ready' : '已就绪'), detail: '' }
  }
  if (state === 'issuing') return { label: en ? 'Issuing' : '签发中', detail: '' }
  return { label: en ? 'Not Ready' : '未就绪', detail: '' }
}

export function probeText(probe) {
  const status = String(probe?.status || 'untested')
  const code = Number(probe?.http_status_code)
  const withCode = status === 'http_status' && Number.isInteger(code) && code > 0
  return {
    status,
    text: withCode ? `${status} ${code}` : status,
    verification: String(probe?.verification || '').trim(),
    agentId: String(probe?.agent_id || ''),
    target: String(probe?.target || ''),
    checkedAt: String(probe?.checked_at || ''),
    purpose: String(probe?.purpose || ''),
    error: String(probe?.error || ''),
  }
}

function uniqueTexts(values) {
  const seen = new Set()
  const result = []
  for (const value of values) {
    const text = String(value || '').trim()
    if (!text || seen.has(text)) continue
    seen.add(text)
    result.push(text)
  }
  return result
}

export function incompleteSteps(service) {
  const en = isEn()
  const steps = []
  const summary = String(service?.summary || '').trim()
  if (summary && summary !== '已就绪' && summary !== 'Ready') steps.push(localizeServiceText(summary))
  if (service?.switch_phase) steps.push(localizeServiceText(service.switch_phase))
  if (service?.path?.pending || service?.path?.mode === 'pending') {
    steps.push(en ? `Path ${pathText(service.path)}` : `路径 ${pathText(service.path)}`)
  }
  if (service?.apply?.pending) steps.push(en ? 'Pending apply' : '待生效')
  if (service?.apply?.old_entry_may_receive) steps.push(en ? 'Old entry may still receive requests' : '旧入口仍可能接收新请求')
  const certState = String(service?.certificate?.state || 'none')
  const certificate = certificateText(service?.certificate)
  if (certState === 'error' || certState === 'issuing' || (certState !== 'none' && certState !== 'ready')) {
    steps.push(en ? `Certificate ${certificate.label}` : `证书${certificate.label}`)
  }
  if (service?.last_error) steps.push(service.last_error)
  return uniqueTexts(steps)
}

export function ruleBackendLabels(rule) {
  const backends = Array.isArray(rule?.backends) ? rule.backends : []
  return backends.map((backend) => {
    const provider = backend?.plugin_provider
    if (backend?.kind === 'plugin_provider' || provider) {
      const name = String(provider?.provider_id || (isEn() ? 'Plugin Backend' : '插件后端'))
      const instance = String(provider?.instance_id || '').trim()
      return instance ? `${name} · ${instance}` : name
    }
    return String(backend?.url || '').trim()
  }).filter(Boolean)
}

export function deletionImpact(service) {
  if (service?.deletion) {
    return {
      pending: Boolean(service.deletion.pending),
      stopped: Array.isArray(service.deletion.stopped_entries) ? service.deletion.stopped_entries : [],
      retained: Array.isArray(service.deletion.retained) ? service.deletion.retained : [],
      note: String(service.deletion.note || ''),
    }
  }
  const stopped = []
  const rules = Array.isArray(service?.rules) ? service.rules : []
  for (const rule of rules) {
    stopped.push({
      agent_id: rule.agent_id || service?.entry_agent_id || '',
      rule_id: rule.id,
      url: rule.frontend_url || service?.entry_url || '',
    })
  }
  if (service?.pending_rule_id && !stopped.some((entry) => entry.rule_id === service.pending_rule_id)) {
    stopped.push({
      agent_id: service.pending_rule_agent_id || '',
      rule_id: service.pending_rule_id,
      url: service.entry_url || '',
    })
  }
  if (!stopped.length && service?.entry_url) {
    stopped.push({
      agent_id: service.entry_agent_id || '',
      rule_id: service.rule_id || '',
      url: service.entry_url,
    })
  }
  return { pending: false, stopped, retained: getRetainedBeforeDelete(), note: '' }
}

export function accessErrorMessage(error) {
  return error?.response?.data?.message || error?.message || (isEn() ? 'Request failed' : '请求失败')
}

export function accessErrorService(error) {
  const service = error?.response?.data?.service
  return service && typeof service === 'object' ? service : null
}

export function draftFromService(service) {
  return {
    name: service?.name || '',
    backend_url: service?.backend_url || '',
    service_agent_id: service?.service_agent_id || '',
    entry_agent_id: service?.entry_agent_id || '',
    entry_url: service?.entry_url || '',
    relay_listen_port: service?.relay_listen_port ?? '',
    relay_public_host: service?.relay_public_host || '',
  }
}

export function serviceSummaryTone(summary) {
  const raw = summary && typeof summary === 'object' ? summary.summary : summary
  const text = String(raw || '').trim()
  if (text === '已就绪') return 'success'
  if (text === '失败') return 'danger'
  if (text && (text.includes('待') || text.includes('中'))) return 'warning'
  return 'neutral'
}

export function certificateTone(certificate) {
  const state = String(certificate?.state || 'none')
  if (state === 'ready') return 'success'
  if (state === 'error') return 'danger'
  if (state === 'issuing') return 'primary'
  if (state === 'none') return 'neutral'
  return 'warning'
}

export function probeTone(probe) {
  if (probe?.verification === 'expired') return 'warning'
  if (probe?.error) return 'danger'
  if (probe?.status === 'connected') return 'success'
  if (probe?.status === 'http_status') return 'primary'
  if (!probe?.status || probe.status === 'untested') return 'neutral'
  return 'warning'
}

export function retainedResourceKindLabel(kind) {
  const en = isEn()
  if (kind === 'certificate') return en ? 'Certificate' : '证书'
  if (kind === 'relay_listener') return en ? 'Listener' : '监听器'
  if (kind === 'agent') return en ? 'Node' : '节点'
  return kind || (en ? 'Resource' : '资源')
}

export function serviceStatusBucket(service) {
  const summary = String(service?.summary || '').trim()
  if (summary === '已就绪') return 'ready'
  if (summary === '失败') return 'failed'
  return 'pending'
}

export function summarizeServices(services) {
  const list = Array.isArray(services) ? services : []
  const counts = { total: list.length, ready: 0, pending: 0, failed: 0 }
  for (const service of list) {
    counts[serviceStatusBucket(service)] += 1
  }
  return counts
}

export function filterAccessServices(services, filters = {}) {
  const list = Array.isArray(services) ? services : []
  const normalizedAgent = normalizeAgentFilter(filters?.agentId)
  const filterByAgent = Boolean(normalizedAgent && !isAllAgentsFilter(normalizedAgent))
  const keyword = String(filters?.q || '').trim().toLowerCase()
  const status = String(filters?.status || '').trim()

  return list.filter((service) => {
    if (!service) return false
    if (filterByAgent) {
      const entryId = String(service.entry_agent_id || '').trim()
      const serviceId = String(service.service_agent_id || '').trim()
      if (entryId !== normalizedAgent && serviceId !== normalizedAgent) return false
    }
    if (status && status !== 'all') {
      if (serviceStatusBucket(service) !== status) return false
    }
    if (keyword) {
      const haystack = [
        service.name,
        service.entry_url,
        service.backend_url,
        service.id,
      ]
        .filter((item) => item != null && item !== '')
        .map((item) => String(item).toLowerCase())
      if (!haystack.some((text) => text.includes(keyword))) return false
    }
    return true
  })
}

export function resolveServiceSubmitAction(current, payload) {
  if (!current) return 'create'
  if (current.advanced === true) {
    return simplifiedForwardingChanged(current, payload) ? 'blocked_advanced' : 'update'
  }
  const before = forwardingSnapshot(current)
  const after = forwardingSnapshot(payload)
  if (JSON.stringify(before) === JSON.stringify(after)) {
    return 'update'
  }
  const relaySuppliedOrChanged = (
    (after.relay_listen_port !== '' && after.relay_listen_port !== before.relay_listen_port)
    || (after.relay_public_host !== '' && after.relay_public_host !== before.relay_public_host)
  )
  if (relaySuppliedOrChanged) {
    return 'correct'
  }
  const summary = String(current.summary || '').trim()
  const needsCorrection = summary === '失败' || summary === '待确认' || Boolean(current.last_error)
  return needsCorrection ? 'correct' : 'update'
}
