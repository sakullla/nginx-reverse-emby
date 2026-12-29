// @vitest-environment node

import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  __resetAlertDevMocks,
  clearAlertDeliveries,
  clearAlertMute,
  createAlertChannel,
  createAlertRule,
  deleteAlertRule,
  fetchAlertChannels,
  fetchAlertDeliveries,
  fetchAlertMute,
  fetchAlertRules,
  retryAlertDelivery,
  testAlertRule,
  updateAlertMute,
  updateAlertRule
} from './alerts.js'

const CJK_RE = /[\u4e00-\u9fff]/

let timeoutSpy
let storageData = {}

beforeAll(() => {
  timeoutSpy = vi.spyOn(globalThis, 'setTimeout').mockImplementation((cb, _delay, ...args) => {
    cb(...args)
    return 0
  })
  vi.stubGlobal('localStorage', {
    getItem: vi.fn((k) => storageData[k] ?? null),
    setItem: vi.fn((k, v) => { storageData[k] = String(v) }),
    removeItem: vi.fn((k) => { delete storageData[k] })
  })
})

afterAll(() => {
  timeoutSpy.mockRestore()
  vi.unstubAllGlobals()
})

beforeEach(() => {
  storageData = {}
  __resetAlertDevMocks()
})

describe('devMocks/areas/alerts', () => {
  it('supports rule CRUD, test dry-run, delivery rule_id filtering, and global mute', async () => {
    const initialRules = await fetchAlertRules()
    expect(initialRules.length).toBeGreaterThanOrEqual(5)

    const channels = await fetchAlertChannels()
    expect(channels.length).toBeGreaterThanOrEqual(4)

    const created = await createAlertRule({
      name: 'Disk Space Critical',
      trigger_type: 'node.disk_high',
      condition: { threshold_percent: 90, duration_seconds: 300, hysteresis_percent: 5 },
      scope: { mode: 'all' },
      severity: 'critical',
      channel_ids: [channels[0].id],
      cooldown_seconds: 600,
      notify_recovery: true
    })
    expect(created.id).toBeTruthy()
    expect(created.name).toBe('Disk Space Critical')

    const updated = await updateAlertRule(created.id, { ...created, enabled: false })
    expect(updated.enabled).toBe(false)

    const testRes = await testAlertRule(created.id)
    expect(testRes.rule_id).toBe(created.id)
    expect(testRes.deliveries).toHaveLength(1)
    expect(testRes.deliveries[0].rule_id).toBe(created.id)

    const filteredDeliveries = await fetchAlertDeliveries({ rule_id: created.id })
    expect(filteredDeliveries).toHaveLength(1)
    expect(filteredDeliveries[0].rule_name).toBe('Disk Space Critical')

    await deleteAlertRule(created.id)
    const afterDelete = await fetchAlertRules()
    expect(afterDelete.some((r) => r.id === created.id)).toBe(false)

    const mute = await updateAlertMute({ duration_seconds: 3600, reason: 'upgrade' })
    expect(mute.active).toBe(true)
    expect((await fetchAlertMute()).active).toBe(true)
    expect((await clearAlertMute()).active).toBe(false)

    const failed = (await fetchAlertDeliveries({ status: 'failed' }))[0]
    expect(failed).toBeTruthy()
    const retried = await retryAlertDelivery(failed.id)
    expect(retried.status).toBe('sent')

    const newChannel = await createAlertChannel({ name: 'Extra Hook', type: 'webhook', config: { url: 'https://hooks.test/a' } })
    expect(newChannel.id).toBeTruthy()

    const cleared = await clearAlertDeliveries()
    expect(cleared.deleted).toBeGreaterThan(0)
    expect(await fetchAlertDeliveries()).toHaveLength(0)
  })

  it('produces English-only alert fixtures when nre_locale is en-US', async () => {
    storageData.nre_locale = 'en-US'
    __resetAlertDevMocks()
    const [rules, channels, deliveries] = await Promise.all([
      fetchAlertRules(),
      fetchAlertChannels(),
      fetchAlertDeliveries()
    ])
    const serialized = JSON.stringify({ rules, channels, deliveries })
    expect(CJK_RE.test(serialized)).toBe(false)
  })
})
