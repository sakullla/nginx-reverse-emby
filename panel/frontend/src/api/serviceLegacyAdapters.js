// @deprecated Temporary read-only bridge for pages that still render the
// rule-era shapes (HTTP rule / L4 rule). The rule APIs are gone; these
// helpers project /services views into the old shapes so the remaining
// consumers keep working until they move to services:
// - F3b removes RulesPage/L4RulesPage/ServicesPage/RuleForm/L4RuleForm
// - F4 GlobalSearch, F5 AgentDetailPage, F7 plugin pages, F8 LogsPage
// Delete this module together with the last consumer (F3b).

function text(value) {
  return value == null ? '' : String(value).trim()
}

function arrayOf(value) {
  return Array.isArray(value) ? value : []
}

function commonRuleFields(view = {}) {
  const routing = view.routing || {}
  const rule = {
    id: view.id,
    service_id: view.id,
    service_kind: view.kind,
    agent_id: text(view.entry_agent_id),
    name: text(view.name),
    enabled: view.enabled === true,
    tags: arrayOf(view.tags),
    status: text(view.status),
    load_balancing: { strategy: text(view.load_balancing?.strategy) || 'adaptive' },
    relay_layers: arrayOf(routing.relay_layers).map((layer) => arrayOf(layer).map(Number)),
    relay_obfs: routing.relay_obfs === true,
    revision: Number(view.revision) || 0
  }
  const egress = Number(view.egress_profile_id)
  if (Number.isInteger(egress) && egress > 0) rule.egress_profile_id = egress
  if (view.policy_ref) rule.policy_ref = view.policy_ref
  if (view.access_log_enabled != null) rule.access_log_enabled = view.access_log_enabled === true
  return rule
}

/** @deprecated Project a web service view into the HTTP rule shape. */
export function serviceToHttpRule(view = {}) {
  const entry = view.entry || {}
  const options = view.options || {}
  const rule = {
    ...commonRuleFields(view),
    frontend_url: text(entry.frontend_url),
    backends: arrayOf(view.backends).map((backend) => (backend?.kind === 'plugin_provider'
      ? { kind: 'plugin_provider', plugin_provider: { ...backend.plugin_provider } }
      : { url: text(backend?.url) })).filter((backend) => backend.url || backend.plugin_provider),
    redirect_http_to_https: entry.redirect_http_to_https === true,
    proxy_redirect: options.proxy_redirect === true,
    pass_proxy_headers: options.pass_proxy_headers === true,
    rillight_acceleration: options.rillight_acceleration === true,
    user_agent: text(options.user_agent),
    custom_headers: arrayOf(options.custom_headers),
    trusted_proxy_ranges: arrayOf(options.trusted_proxy_ranges)
  }
  if (entry.redirect_http_status) rule.redirect_http_status = entry.redirect_http_status
  if (entry.http3_enabled != null) rule.http3_enabled = entry.http3_enabled === true
  for (const key of ['basic_auth', 'response_headers', 'security_headers', 'cors', 'upstream_tls', 'timeouts']) {
    if (options[key] != null) rule[key] = options[key]
  }
  return rule
}

/** @deprecated Project a port service view into the L4 rule shape. */
export function serviceToL4Rule(view = {}) {
  const entry = view.entry || {}
  const listenMode = text(entry.listen_mode).toLowerCase() || 'tcp'
  const rule = {
    ...commonRuleFields(view),
    protocol: text(entry.protocol).toLowerCase() || 'tcp',
    listen_host: text(entry.listen_host) || '0.0.0.0',
    listen_port: Number(entry.listen_port) || 0,
    listen_mode: listenMode,
    sni_hosts: listenMode === 'tls_sni' ? arrayOf(entry.sni_hosts) : [],
    sni_default: listenMode === 'tls_sni' && entry.sni_default === true,
    proxy_entry_auth: listenMode === 'proxy'
      ? {
          enabled: entry.proxy_entry_auth?.enabled === true,
          username: text(entry.proxy_entry_auth?.username),
          password: ''
        }
      : { enabled: false, username: '', password: '' },
    backends: arrayOf(view.backends)
      .map((backend) => ({ host: text(backend?.host), port: Number(backend?.port) }))
      .filter((backend) => backend.host && Number.isInteger(backend.port) && backend.port > 0)
  }
  if (Number(entry.listen_port_end) > 0) rule.listen_port_end = Number(entry.listen_port_end)
  if (text(entry.backend_port_mode)) rule.backend_port_mode = text(entry.backend_port_mode)
  if (view.options?.tuning) rule.tuning = view.options.tuning
  return rule
}

/** @deprecated Group projected rules by entry agent: [{ agentId, [key]: rules }]. */
export function groupRulesByAgent(rules, agentIds, key) {
  const wanted = arrayOf(agentIds).map((id) => text(id)).filter(Boolean)
  return wanted.map((agentId) => ({
    agentId,
    [key]: rules.filter((rule) => rule.agent_id === agentId)
  }))
}

/** @deprecated Legacy (http_rules_count / l4_rules_count) sort and display aliases. */
export function legacyRuleCountAliases(servicesCount = {}) {
  return {
    http_rules_count: Number(servicesCount.web) || 0,
    l4_rules_count: Number(servicesCount.port) || 0
  }
}
