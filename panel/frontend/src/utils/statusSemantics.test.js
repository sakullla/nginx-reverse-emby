import { afterEach, describe, expect, it } from 'vitest'
import { setLocale, t } from '../i18n/index'
import { STATUS_TONES, isKnownStatus, nodeStatusId, nodeStatusTone, statusTone, toneShape } from './statusSemantics.js'

afterEach(() => setLocale('zh-CN', { persist: false }))

describe('statusSemantics', () => {
  it.each([
    ['danger', ['failed', 'offline', 'expired', 'traffic_blocked']],
    ['warning', ['degraded', 'blocked', 'sync_failed', 'needs_upgrade', 'expiring']],
    ['info', ['pending', 'syncing', 'issuing', 'running', 'switching', 'deleting']],
    ['success', ['active', 'online', 'healthy']],
    ['neutral', ['disabled', 'unknown', 'not-a-status', '', null, undefined, 'constructor', '__proto__']],
  ])('resolves %s statuses', (tone, statuses) => {
    for (const status of statuses) expect(statusTone(status), String(status)).toBe(tone)
  })

  it('treats a node sync failure as a warning while services and certificates stay danger', () => {
    expect(nodeStatusTone('failed')).toBe('warning')
    expect(nodeStatusId('failed')).toBe('sync_failed')
    expect(statusTone('failed')).toBe('danger')
    expect(nodeStatusTone('offline')).toBe('danger')
    expect(nodeStatusTone('pending')).toBe('info')
    expect(nodeStatusTone('online')).toBe('success')
    expect(nodeStatusId('constructor')).toBe('unknown')
    expect(nodeStatusTone(undefined)).toBe('neutral')
  })

  it('gives every tone its own shape', () => {
    expect(['danger', 'warning', 'info', 'success', 'neutral'].map(toneShape)).toEqual(['square', 'triangle', 'ring', 'dot', 'dash'])
    expect(toneShape('constructor')).toBe('dash')
  })

  it.each(['zh-CN', 'en-US'])('labels every known status in %s', (locale) => {
    setLocale(locale, { persist: false })
    for (const status of Object.keys(STATUS_TONES)) {
      expect(isKnownStatus(status)).toBe(true)
      if (status === 'healthy') continue // StatusPill shows it as `active`
      expect(t(`ui.status.${status}`), status).not.toBe(`ui.status.${status}`)
    }
  })
})
