import { serviceInputFromView, newServiceIdempotencyKey } from '../../../api/serviceModel'
import { draftFromServiceView, draftToServiceInput } from '../fields/serviceFormModel'

const equal = (a, b) => JSON.stringify(a) === JSON.stringify(b)
const copy = value => value === undefined ? undefined : JSON.parse(JSON.stringify(value))
const record = value => value && typeof value === 'object' && !Array.isArray(value)

// Only replace fields actually edited. This also keeps server options that
// this editor does not yet understand and preserves omitted authentication.
function overlay(current, base, edited) {
  if (equal(base, edited)) return copy(current)
  if (!record(base) || !record(edited)) return copy(edited)
  const result = copy(current || {})
  for (const key of new Set([...Object.keys(base), ...Object.keys(edited)])) {
    if (equal(base[key], edited[key])) continue
    if (!(key in edited)) delete result[key]
    else result[key] = overlay(current?.[key], base[key], edited[key])
  }
  return result
}

export function prepareServiceEdit(view, draft, diff) {
  const edited = draftToServiceInput(draft, { includeCutover: diff.hasNodeMove })
  const input = view?.version
    ? overlay(serviceInputFromView(view), draftToServiceInput(draftFromServiceView(view)), edited)
    : edited
  const patch = diff.isMetaOnly ? { name: input.name, tags: input.tags } : null
  return { input, diff, isMetaOnly: diff.isMetaOnly, patch }
}

// Targets have no stable IDs. Positions are only safe when both lists keep
// their shape, no item moved and the combined list has no duplicates.
function mergeTargets(base, remote, local, choice) {
  const seen = new Map(base.map((row, i) => [JSON.stringify(row), i]))
  if (seen.size !== base.length || [remote, local].some(rows => rows.length !== base.length ||
    rows.some((row, i) => (seen.get(JSON.stringify(row)) ?? i) !== i))) return null
  const merged = []
  for (const [i, original] of base.entries()) {
    const useRemote = equal(original, local[i])
    const conflict = !useRemote && !equal(original, remote[i]) && !equal(local[i], remote[i])
    if (conflict && !choice) return null
    merged.push(copy(useRemote || (conflict && choice === 'latest') ? remote[i] : local[i]))
  }
  return new Set(merged.map(row => JSON.stringify(row))).size === merged.length ? merged : null
}

export function rebaseDraft(oldService, current, draft, choice) {
  const base = draftFromServiceView(oldService)
  const remote = draftFromServiceView(current)
  const result = overlay(remote, base, draft)
  const web = base.kind === 'web'
  const list = web ? 'web_backends' : 'port_backends'
  const mode = web ? 'web_backend_mode' : 'listen_mode'
  const keys = [list, mode, web ? 'plugin_provider' : 'proxy_entry_auth']
  const same = (a, b) => keys.every(key => equal(a[key], b[key]))
  if (same(base, draft) || same(base, remote) || same(remote, draft)) return result
  if (base[mode] === remote[mode] && base[mode] === draft[mode] &&
      (web ? base[mode] === 'url' : base[mode] !== 'proxy')) {
    const merged = mergeTargets(base[list], remote[list], draft[list], choice)
    if (merged) {
      result[list] = merged
      return result
    }
  }
  if (!choice) return null
  const selected = choice === 'latest' ? remote : draft
  for (const key of keys) result[key] = copy(selected[key])
  return result
}

export function writeOptions(service, token) {
  return service?.version
    ? { version: service.version, ...(token && { planToken: token }), idempotencyKey: newServiceIdempotencyKey() }
    : {}
}

export function serviceActionInput(service, token) {
  return service?.version ? { id: service.id, ...writeOptions(service, token) } : service.id
}

export function batchInput(action, services, planTokens) {
  const ids = services.map(item => item.id)
  if (!services.some(item => item.version)) return { action, ids }
  const versions = Object.fromEntries(services.map(item => [item.id, item.version || '']))
  return { action, ids, versions, ...(planTokens && { planTokens }), idempotencyKey: newServiceIdempotencyKey() }
}

// Preview returns errors with HTTP 200. A rejected write carries fields.
// Only project known paths, never a server message or a submitted value.
function conflictHint(field, en) {
  const hints = [
    [/^entry\.listen_port/, '监听端口不可用，请检查端口占用或范围，释放冲突端口后重新预览。', 'The listen port is unavailable. Check the range and free conflicting ports before previewing again.'],
    [/^entry\.(frontend_url|redirect_http|sni_)/, '入口地址不可用，请检查域名、证书或重复的入口，再重新预览。', 'Check the domain, certificate and conflicting entries before previewing again.'],
    [/^(routing|egress_profile_id)/, '检查中继监听器和出口配置是否仍存在、已启用且允许访问。', 'Check that relay listeners and egress profiles still exist, are enabled and accessible.'],
    [/^(entry_agent_id|service_agent_id)/, '请检查服务节点是否可用，并确认节点访问权限。', 'Check node availability and your permission to use the selected nodes.'],
    [/^(options\.basic_auth|entry\.proxy_entry_auth)/, '请由有权限的管理员在设置中重新配置认证信息。', 'Ask an authorized administrator to reconfigure credentials in Settings.'],
    [/^backends/, '请检查后端地址、端口和插件绑定是否仍然可用。', 'Check backend addresses, ports and plugin bindings.'],
    [/^options\.health_check/, '请检查健康策略与节点能力是否兼容。', 'Check that the health policy is supported by the target nodes.']
  ]
  return hints.find(([pattern]) => pattern.test(field))?.[en ? 2 : 1]
}

export function protectionError(error, en) {
  if (error?.status === 403 || error?.forbidden) return en ? 'This account cannot make that change.' : '当前账户没有执行这项变更的权限。'
  if (error?.code === 'service_plan_conflict') return en ? 'The impact changed. Review the new preview.' : '影响范围已改变，请重新预览。'
  const fields = error?.errors || error?.fields
  if (Array.isArray(fields) && fields.length) {
    const hints = fields.map(item => conflictHint(item?.field, en)).filter(Boolean)
    return [...new Set(hints)].join(' ') || (en ? 'Check the configuration and dependencies, then preview again.' : '配置校验未通过，请核对配置与依赖后重新预览。')
  }
  if (error?.status === 409 || error?.conflict || error?.status === 428) {
    return en ? 'Version or dependency conflict. Refresh and compare the latest settings.' : '版本或依赖冲突，请刷新并比较最新配置。'
  }
  return en ? 'Unable to verify this change. Check your connection and retry.' : '无法校验本次变更，请检查连接后重试。'
}
