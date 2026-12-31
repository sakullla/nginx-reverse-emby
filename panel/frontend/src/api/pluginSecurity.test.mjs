import { describe, expect, it, vi } from 'vitest'
import { redactPluginData, safePluginExport, sanitizePluginText, stripHostInjectedConfigValues, stripReadOnlyConfigValues, stripWriteOnlyConfigValues } from './pluginSecurity'

describe('plugin UI security boundary', () => {
  it('redacts credentials from nested logs, errors and exports', () => {
    const payload = {
      token: 'raw-token',
      nested: { message: 'authorization=Bearer abc123', endpoint: 'https://user:pass@example.test/path' },
      list: [{ password: 'raw-password' }]
    }
    const redacted = redactPluginData(payload)
    expect(JSON.stringify(redacted)).not.toContain('raw-token')
    expect(JSON.stringify(redacted)).not.toContain('abc123')
    expect(JSON.stringify(redacted)).not.toContain('raw-password')
    expect(sanitizePluginText('cookie=session-secret')).toBe('cookie=[REDACTED]')
    expect(sanitizePluginText('failure {"password":"two word secret","token":"abc123"}')).not.toMatch(/two word secret|abc123/)
    vi.useFakeTimers().setSystemTime(new Date('2026-08-11T00:00:00Z'))
    expect(JSON.stringify(safePluginExport(payload, []))).not.toContain('raw-token')
    vi.useRealTimers()
  })

  it('strips hostInjected values from form models and submit payloads', () => {
    const schema = {
      type: 'object',
      required: ['generation', 'mode', 'upstreams'],
      properties: {
        generation: { type: 'string', hostInjected: true },
        secret_ref: { type: 'string', hostInjected: true },
        resource_group_ref: { type: 'string', hostInjected: true },
        mode: { type: 'string' },
        leftover: { type: 'string', hostInjected: false },
        mislabelled: { type: 'string', hostInjected: 'true' },
        token: { type: 'string', writeOnly: true },
        status: { type: 'string', readOnly: true },
        apps: {
          type: 'array',
          items: {
            type: 'object',
            required: ['id', 'image', 'generation'],
            properties: {
              id: { type: 'string', hostInjected: true },
              image: { type: 'string' },
              generation: { type: 'string', hostInjected: true },
              secret_refs: { type: 'array', hostInjected: true, items: { type: 'string' } }
            }
          }
        }
      }
    }
    const config = {
      generation: 'rpc-id-1',
      secret_ref: 'vault:secret',
      resource_group_ref: 'rg-1',
      mode: 'observe',
      leftover: 'keep-false',
      mislabelled: 'keep-string-true',
      token: 'plaintext-token',
      status: 'broker-owned',
      apps: [{ id: 'app-1', image: 'nginx', generation: 'rpc-id-1', secret_refs: ['vault:a'] }]
    }
    const withoutHost = {
      mode: 'observe',
      leftover: 'keep-false',
      mislabelled: 'keep-string-true',
      token: 'plaintext-token',
      status: 'broker-owned',
      apps: [{ image: 'nginx' }]
    }
    expect(stripHostInjectedConfigValues(schema, config)).toEqual(withoutHost)
    expect(stripWriteOnlyConfigValues(schema, config)).toEqual({
      mode: 'observe',
      leftover: 'keep-false',
      mislabelled: 'keep-string-true',
      status: 'broker-owned',
      apps: [{ image: 'nginx' }]
    })
    expect(stripReadOnlyConfigValues(schema, config)).toEqual({
      mode: 'observe',
      leftover: 'keep-false',
      mislabelled: 'keep-string-true',
      token: 'plaintext-token',
      apps: [{ image: 'nginx' }]
    })
  })
})
