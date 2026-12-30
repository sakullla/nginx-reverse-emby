import { agentTrafficBytes, formatBytes, quotaUsageBytes, usagePercent } from '../../utils/trafficStats'
import { runningPackageLabel } from './agentUpgrade'

export function agentVersionLabel(agent, t) {
  const raw = String(runningPackageLabel(agent, t)).trim()
  if (!raw || raw === '—') return ''
  return /^\d/.test(raw) ? 'v' + raw : raw
}

export function agentPlatform(agent) {
  const raw = String(agent.runtime_package_platform || agent.platform || '').trim()
  const [system, embeddedArch] = raw.replace(/^(windows|darwin|macos|linux)-/i, '$1/').split('/')
  const architecture = String(agent.runtime_package_arch || embeddedArch || '').trim()
  return [system, architecture].filter(Boolean).join('/')
}

export function agentOperatingSystem(agent) {
  const value = agentPlatform(agent).split('/')[0].toLowerCase()
  if (value.startsWith('windows') || value === 'win' || value === 'win32') return 'windows'
  if (value.startsWith('darwin') || value.startsWith('macos') || value === 'mac' || value === 'osx') return 'macos'
  if (value.startsWith('linux')) return 'linux'
  return ''
}

export function agentTrafficInfo(summary) {
  const used = agentTrafficBytes(summary)
  if (used == null) return null
  const value = summary.quota_bytes ?? summary.monthly_quota_bytes
  const percent = usagePercent(quotaUsageBytes(summary), value)
  const blocked = Boolean(summary.blocked || summary.quota_blocked)
  const tone = blocked || percent >= 95 ? 'danger' : (percent >= 80 ? 'warning' : 'success')
  return {
    usedLabel: formatBytes(used),
    hasQuota: percent != null,
    quotaLabel: percent == null ? '' : formatBytes(value),
    percentWidth: percent ?? 0,
    blocked,
    tone
  }
}
