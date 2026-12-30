import { locale } from '../i18n'
import { formatPanelDateTime } from './panelDateTime.js'

const DAY_MS = 24 * 60 * 60 * 1000
const HOUR_MS = 60 * 60 * 1000

function pluralDays(days, isEn) {
  return isEn ? `${days}d` : `${days} 天`
}

/**
 * Derive expiry presentation for a certificate `not_after` timestamp.
 * Returns null when the timestamp is missing/unparseable.
 *
 * @param {string|number|Date|null|undefined} notAfter
 * @param {number} [nowMs] injectable clock for tests
 * @returns {{ expired: boolean, daysLeft: number, remainingLabel: string, tone: string, dateLabel: string } | null}
 */
export function certExpiryInfo(notAfter, nowMs = Date.now()) {
  if (!notAfter) return null
  const ts = typeof notAfter === 'number' || notAfter instanceof Date ? new Date(notAfter).getTime() : Date.parse(notAfter)
  if (Number.isNaN(ts)) return null

  const activeLocale = locale.value || 'zh-CN'
  const isEn = activeLocale === 'en-US'

  const dateLabel = formatPanelDateTime(ts).slice(0, 16)
  const diffMs = ts - nowMs
  if (diffMs <= 0) {
    const daysAgo = Math.floor(-diffMs / DAY_MS)
    return {
      expired: true,
      daysLeft: 0,
      remainingLabel: daysAgo > 0
        ? (isEn ? `Expired ${pluralDays(daysAgo, true)} ago` : `已过期 ${pluralDays(daysAgo, false)}`)
        : (isEn ? 'Expired' : '已过期'),
      tone: 'danger',
      dateLabel,
    }
  }

  const daysLeft = Math.floor(diffMs / DAY_MS)
  let remainingLabel
  if (daysLeft >= 1) {
    remainingLabel = isEn ? `${pluralDays(daysLeft, true)} left` : `剩余 ${pluralDays(daysLeft, false)}`
  } else {
    const hoursLeft = Math.floor(diffMs / HOUR_MS)
    remainingLabel = hoursLeft >= 1
      ? (isEn ? `${hoursLeft}h left` : `剩余 ${hoursLeft} 小时`)
      : (isEn ? 'Expiring soon' : '即将到期')
  }

  // Only an expired certificate is a failure; the label tells how urgent the renewal is.
  const tone = daysLeft <= 30 ? 'warning' : 'success'

  return { expired: false, daysLeft, remainingLabel, tone, dateLabel }
}
