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

export function rebaseDraft(oldService, current, draft) {
  return overlay(draftFromServiceView(current), draftFromServiceView(oldService), draft)
}

export function writeOptions(service, token) {
  return service?.version
    ? { version: service.version, ...(token && { planToken: token }), idempotencyKey: newServiceIdempotencyKey() }
    : {}
}

export function serviceActionInput(service, token) {
  return service?.version ? { id: service.id, ...writeOptions(service, token) } : service.id
}

export function batchInput(action, services) {
  const ids = services.map(item => item.id)
  if (!services.some(item => item.version)) return { action, ids }
  const versions = Object.fromEntries(services.map(item => [item.id, item.version || '']))
  return { action, ids, versions, idempotencyKey: newServiceIdempotencyKey() }
}

export function protectionError(error, en) {
  if (error?.status === 403 || error?.forbidden) return en ? 'This account cannot make that change.' : '当前账户没有执行这项变更的权限。'
  if (error?.code === 'service_plan_conflict') return en ? 'The impact changed. Review the new preview.' : '影响范围已改变，请重新预览。'
  if (error?.status === 409 || error?.conflict || error?.status === 428) {
    return en ? 'Version or dependency conflict. Refresh and compare the latest settings.' : '版本或依赖冲突，请刷新并比较最新配置。'
  }
  return en ? 'Unable to verify this change. Check your connection and retry.' : '无法校验本次变更，请检查连接后重试。'
}
