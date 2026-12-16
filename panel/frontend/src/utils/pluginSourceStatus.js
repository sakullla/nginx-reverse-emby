import { locale } from '../i18n/index.js'

// 仓库源状态视图：页面与市场弹窗共用，避免原始 API 结果枚举直接进入界面。
// 未知结果值不原样透出，统一回落到兜底文案。

const REFRESH_RESULT_VIEWS_ZH = {
  succeeded: { label: '刷新成功', tone: 'current' },
  success: { label: '刷新成功', tone: 'current' },
  failed: { label: '刷新失败', tone: 'error' },
  failure: { label: '刷新失败', tone: 'error' },
  error: { label: '刷新失败', tone: 'error' },
  running: { label: '刷新中', tone: 'pending' },
  pending: { label: '等待刷新', tone: 'pending' },
  cancelled: { label: '已取消', tone: 'pending' },
  canceled: { label: '已取消', tone: 'pending' },
  skipped: { label: '已跳过', tone: 'pending' }
}

const REFRESH_RESULT_VIEWS_EN = {
  succeeded: { label: 'Refresh Succeeded', tone: 'current' },
  success: { label: 'Refresh Succeeded', tone: 'current' },
  failed: { label: 'Refresh Failed', tone: 'error' },
  failure: { label: 'Refresh Failed', tone: 'error' },
  error: { label: 'Refresh Failed', tone: 'error' },
  running: { label: 'Refreshing', tone: 'pending' },
  pending: { label: 'Pending Refresh', tone: 'pending' },
  cancelled: { label: 'Cancelled', tone: 'pending' },
  canceled: { label: 'Cancelled', tone: 'pending' },
  skipped: { label: 'Skipped', tone: 'pending' }
}

export function refreshResultView(value) {
  const key = String(value || '').trim().toLowerCase()
  const views = locale.value === 'en-US' ? REFRESH_RESULT_VIEWS_EN : REFRESH_RESULT_VIEWS_ZH
  return views[key] || null
}

export function repositorySourceStatus(source, options = {}) {
  const en = locale.value === 'en-US'
  if (options.refreshing) return { label: en ? 'Refreshing' : '刷新中', tone: 'pending' }
  if (source?.last_error) return { label: en ? 'Refresh Failed' : '刷新失败', tone: 'error' }
  const result = refreshResultView(source?.last_result)
  if (source?.current_resolved_oid) {
    if (!result || result.tone === 'current') return { label: en ? 'Available' : '当前可用', tone: 'current' }
    return { label: en ? `Current · ${result.label}` : `当前 · ${result.label}`, tone: result.tone }
  }
  return result ? { ...result } : { label: en ? 'Awaiting First Refresh' : '等待首次刷新', tone: 'pending' }
}

export function repositoryStatusBadgeTone(status) {
  if (status?.tone === 'current') return 'success'
  if (status?.tone === 'error') return 'danger'
  if (status?.tone === 'pending') return 'warning'
  return 'neutral'
}
