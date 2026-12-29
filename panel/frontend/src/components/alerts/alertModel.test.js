// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { setLocale, t } from '../../i18n'
import { CJK_RE } from '../../test/zeroLeak'
import {
  ALERT_RULE_TEMPLATES,
  applyRuleTemplate,
  buildChannelPayload,
  buildRuleNaturalSummary,
  buildRulePayload,
  buildRuleTogglePayload,
  createChannelFormState,
  createRuleFormState,
  formatRuleConditionSummary,
  formatRuleScopeSummary,
  normalizeViewMode,
  validateChannelForm,
  validateRuleForm,
  validateWebhookHeaders
} from './alertModel'

function smtpDraft() {
  const form = createChannelFormState(null, { initialType: 'smtp' })
  form.name = 'Operations'
  Object.assign(form.smtp, { host: 'mail.example.test', from: 'nre@example.test', to: 'alice@example.test，bob@example.test' })
  return form
}

describe('channel configuration', () => {
  it('checks header names before converting user entries to an object', () => {
    const header = { id: 'first', key: 'X-Tenant', value: 'A' }
    for (const key of ['x-tenant', ' X-Tenant ', 'Bad Header', 'X/Region', 'Authorization', 'X-Env\r\n']) {
      const result = validateWebhookHeaders([header, { id: 'second', key, value: 'B' }])
      expect(result).toMatchObject({ headers: null, rowId: 'second', field: 'key' })
    }
    expect(validateWebhookHeaders([{ ...header, value: '' }]).field).toBe('value')
    expect(validateWebhookHeaders([header, { key: '', value: '' }]).headers).toEqual({ 'X-Tenant': 'A' })
  })

  it('rejects invalid numeric fields without turning them into defaults and sends the selected boundary values', () => {
    const form = smtpDraft()
    for (const [port, interval] of [['', ''], ['0', -1], ['65536', 86401], [0.5, 1.5]]) {
      form.smtp.port = port
      form.cooldown_seconds = interval
      expect(validateChannelForm(form)).toMatchObject({ port: expect.any(String), cooldown: expect.any(String) })
      expect(buildChannelPayload(form).payload).toBeNull()
    }
    form.smtp.port = '65535'
    form.cooldown_seconds = '0'
    expect(buildChannelPayload(form).payload).toMatchObject({
      cooldown_seconds: 0,
      config: { port: 65535, to: ['alice@example.test', 'bob@example.test'] }
    })
  })

  it('measures name length in UTF-8 bytes, and requires a new device key for cloned Bark channels', () => {
    const original = { type: 'bark', name: '通'.repeat(40), secret_fields: ['device_key'] }
    const edit = createChannelFormState(original)
    const saved = buildChannelPayload(edit, { storedSecrets: original.secret_fields })
    expect(saved.payload.name).toBe(original.name)
    expect(saved.payload.secrets).toBeUndefined()
    const clone = createChannelFormState(original, { clone: true, cloneSuffix: ' copy' })
    expect(validateChannelForm(clone)).toMatchObject({ name: expect.any(String), deviceKey: expect.any(String) })
  })
})

describe('alert rules model', () => {
  it('normalizes 3-tab view modes cleanly', () => {
    expect(normalizeViewMode('rules')).toBe('rules')
    expect(normalizeViewMode('deliveries')).toBe('deliveries')
    expect(normalizeViewMode('channels')).toBe('channels')
    expect(normalizeViewMode('all')).toBe('')
    expect(normalizeViewMode('')).toBe('')
  })

  it('provides 5 scenario templates and builds valid Go AlertRuleInput payloads', () => {
    setLocale('zh-CN', { persist: false })
    expect(ALERT_RULE_TEMPLATES).toHaveLength(5)

    const form = createRuleFormState(null, { defaultChannelIds: ['ch-1'], t })
    expect(applyRuleTemplate(form, 'nodeResource', { t })).toBe(true)
    form.scope = { mode: 'nodes', node_ids: ['local', 'edge-1'], service_ids: [], tags: [] }
    form.quiet_hours = { enabled: true, start: '23:00', end: '07:00', timezone: 'Asia/Shanghai', days: [1, 2, 3, 4, 5] }

    const { error, payload } = buildRulePayload(form, { t })
    expect(error).toBe('')
    expect(payload).toEqual({
      name: '节点 CPU 持续超 85%',
      description: '',
      enabled: true,
      trigger_type: 'node.cpu_high',
      condition: {
        threshold_percent: 85,
        duration_seconds: 300,
        hysteresis_percent: 5
      },
      scope: { mode: 'nodes', node_ids: ['local', 'edge-1'] },
      severity: 'warning',
      channel_ids: ['ch-1'],
      cooldown_seconds: 600,
      notify_recovery: true,
      quiet_hours: {
        enabled: true,
        start: '23:00',
        end: '07:00',
        timezone: 'Asia/Shanghai',
        days: [1, 2, 3, 4, 5]
      }
    })
  })

  it('validates condition bounds, scope requirements, channels, and quiet hours', () => {
    setLocale('zh-CN', { persist: false })
    const form = createRuleFormState(null, { template: 'nodeResource', t })
    form.name = ''
    form.condition.threshold_percent = 150
    form.condition.duration_seconds = -1
    form.condition.hysteresis_percent = 25
    form.scope = { mode: 'nodes', node_ids: [], service_ids: [], tags: [] }
    form.channel_ids = []
    form.cooldown_seconds = 90000
    form.quiet_hours = { enabled: true, start: '23:00', end: '23:00', timezone: '', days: [] }

    const errors = validateRuleForm(form, { t })
    expect(errors.name).toBeTruthy()
    expect(errors.threshold_percent).toBeTruthy()
    expect(errors.duration_seconds).toBeTruthy()
    expect(errors.hysteresis_percent).toBeTruthy()
    expect(errors.scope).toBeTruthy()
    expect(errors.channel_ids).toBeTruthy()
    expect(errors.cooldown_seconds).toBeTruthy()
    expect(errors.quiet_hours).toBeTruthy()
    expect(buildRulePayload(form, { t }).payload).toBeNull()

    // Certificate expiry days validation
    const certForm = createRuleFormState(null, { template: 'certExpiring', defaultChannelIds: ['ch-1'], t })
    certForm.condition.days_before_expiry = 0
    expect(validateRuleForm(certForm, { t }).days_before_expiry).toBeTruthy()
    certForm.condition.days_before_expiry = 14
    const certBuilt = buildRulePayload(certForm, { t })
    expect(certBuilt.error).toBe('')
    expect(certBuilt.payload.condition).toEqual({ days_before_expiry: 14 })
    expect(certBuilt.payload.notify_recovery).toBe(false)
  })

  it('formats condition, scope, and natural language summary cleanly in zh-CN and en-US', () => {
    const channels = [{ id: 'ch-1', name: 'Ops Feishu' }]
    const rule = {
      name: 'CPU High',
      trigger_type: 'node.cpu_high',
      condition: { threshold_percent: 90, duration_seconds: 300, hysteresis_percent: 5 },
      scope: { mode: 'tags', tags: ['prod'] },
      severity: 'critical',
      channel_ids: ['ch-1'],
      cooldown_seconds: 600,
      notify_recovery: true,
      quiet_hours: { enabled: true, start: '23:00', end: '07:00' }
    }

    setLocale('zh-CN', { persist: false })
    expect(formatRuleConditionSummary(rule, t)).toContain('90%')
    expect(formatRuleScopeSummary(rule.scope, { triggerType: rule.trigger_type, t })).toContain('prod')
    const zhSummary = buildRuleNaturalSummary(rule, { t, channels })
    expect(zhSummary).toContain('Ops Feishu')
    expect(zhSummary).toContain('23:00–07:00')

    setLocale('en-US', { persist: false })
    const enSummary = buildRuleNaturalSummary(rule, { t, channels })
    expect(enSummary).toContain('Ops Feishu')
    expect(enSummary).toContain('90%')
    expect(enSummary).toContain('23:00–07:00')
    expect(CJK_RE.test(enSummary)).toBe(false)

    setLocale('zh-CN', { persist: false })
  })

  it('builds safe full toggle payloads without mutating the original rule', () => {
    const original = {
      id: 'alr_1',
      name: 'Offline',
      enabled: true,
      trigger_type: 'node.offline',
      condition: { duration_seconds: 120 },
      scope: { mode: 'all' },
      severity: 'critical',
      channel_ids: ['ch-1'],
      cooldown_seconds: 300,
      notify_recovery: true,
      quiet_hours: { enabled: false }
    }
    const payload = buildRuleTogglePayload(original, false)
    expect(payload.enabled).toBe(false)
    expect(payload.condition).toEqual({ duration_seconds: 120 })
    expect(original.enabled).toBe(true)
  })
})
