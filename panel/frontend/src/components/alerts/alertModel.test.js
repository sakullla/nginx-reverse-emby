// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { buildChannelPayload, createChannelFormState, validateChannelForm, validateWebhookHeaders } from './alertModel'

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
