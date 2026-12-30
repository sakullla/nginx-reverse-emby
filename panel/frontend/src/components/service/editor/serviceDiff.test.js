import { afterEach, describe, expect, it } from 'vitest'
import { setLocale, t } from '../../../i18n'
import { TRACKED_PATHS, buildHumanReadableChanges, computeServiceDiff } from './serviceDiff'

const CJK_RE = /[\u4e00-\u9fff]/

const AGENTS = [
  { id: 'local', name: 'Local Master' },
  { id: 'edge-1', name: 'Edge HK' }
]

const EGRESS_PROFILES = [
  { id: 7, name: 'Office Socks' }
]

function baseWebInput() {
  return {
    kind: 'web',
    name: 'Emby',
    tags: ['media'],
    enabled: true,
    entry_agent_id: 'local',
    service_agent_id: '',
    entry: { frontend_url: 'https://emby.example.com', redirect_http_to_https: true, redirect_http_status: 301 },
    backends: [{ url: 'http://127.0.0.1:8096' }],
    load_balancing: { strategy: 'adaptive' },
    routing: { path_mode: 'auto' },
    options: {
      pass_proxy_headers: false,
      proxy_redirect: true,
      rillight_acceleration: false
    },
    egress_profile_id: null,
    access_log_enabled: null
  }
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('serviceDiff', () => {
  it('exposes each changed target by index without leaking URL credentials or query strings', () => {
    const a = { url: 'https://a.example' }
    const before = { backends: [a, { url: 'https://one:private@b.example' }, { url: 'https://c.example?secret' }] }
    const after = { backends: [a, { url: 'https://new-b.example' }, { url: 'https://new-c.example' }] }
    const rows = buildHumanReadableChanges(computeServiceDiff(before, after), { t })
    expect(rows.map(row => row.label)).toEqual([expect.stringContaining('#2'), expect.stringContaining('#3')])
    expect(rows[0].afterText).toContain('new-b.example')
    expect(rows[1].beforeText).toContain('c.example')
    expect(JSON.stringify(rows)).not.toMatch(/private|secret/)
  })

  it('shows the listener scope on the correct side of a change and keeps IPv6 ports unambiguous', () => {
    const local = {
      kind: 'port',
      entry: { protocol: 'tcp_udp', listen_host: '::1', listen_port: 8080, listen_port_end: 8085 },
      backends: [{ host: '[2001:db8::8]', port: 443 }]
    }
    const shared = {
      kind: 'port',
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 9000 },
      backends: [{ host: '::1', port: 80 }]
    }
    const diff = computeServiceDiff(local, shared)
    expect(diff.requiresConfirm).toBe(true)
    setLocale('zh-CN', { persist: false })
    const [entry, backend] = buildHumanReadableChanges(diff, { t })
    expect(entry).toMatchObject({
      label: '服务入口',
      beforeText: 'TCP+UDP [::1]:8080-8085 · 仅入口节点',
      afterText: 'TCP 0.0.0.0:9000',
      highRisk: true
    })
    expect(backend).toMatchObject({ beforeText: '[2001:db8::8]:443', afterText: '[::1]:80' })

    setLocale('en-US', { persist: false })
    const [reverse] = buildHumanReadableChanges(computeServiceDiff(shared, local), { t })
    expect(reverse).toMatchObject({
      label: 'Service Entry',
      beforeText: 'TCP 0.0.0.0:9000',
      afterText: 'TCP+UDP [::1]:8080-8085 · Entry node only'
    })
  })

  it('classifies metadata-only edits, non-address entry tweaks, public address changes, and entry node moves accurately', () => {
    const before = baseWebInput()

    // 1. Metadata only
    const metaDiff = computeServiceDiff(before, { ...before, name: 'Emby Pro', tags: ['media', 'hdr'] })
    expect(metaDiff.isMetaOnly).toBe(true)
    expect(metaDiff.hasEntryChange).toBe(false)
    expect(metaDiff.hasNodeMove).toBe(false)
    expect(metaDiff.hasPublicAddressChange).toBe(false)
    expect(metaDiff.requiresConfirm).toBe(false)

    // 2. Toggle HTTP/3 on same domain: hasEntryChange stays true (backwards compat), but requiresConfirm is false
    const http3Diff = computeServiceDiff(before, {
      ...before,
      entry: { ...before.entry, http3_enabled: true }
    })
    expect(http3Diff.hasEntryChange).toBe(true)
    expect(http3Diff.hasNodeMove).toBe(false)
    expect(http3Diff.hasPublicAddressChange).toBe(false)
    expect(http3Diff.requiresConfirm).toBe(false)

    // 3. Public domain changed: requiresConfirm is true
    const domainDiff = computeServiceDiff(before, {
      ...before,
      entry: { ...before.entry, frontend_url: 'https://tv.example.com' }
    })
    expect(domainDiff.hasPublicAddressChange).toBe(true)
    expect(domainDiff.requiresConfirm).toBe(true)
    expect(domainDiff.hasNodeMove).toBe(false)

    // 4. Entry node moved: hasNodeMove & requiresConfirm are true
    const moveDiff = computeServiceDiff(before, { ...before, entry_agent_id: 'edge-1' })
    expect(moveDiff.hasNodeMove).toBe(true)
    expect(moveDiff.requiresConfirm).toBe(true)
  })

  it('converts all tracked fields into human-readable zh-CN and en-US changes with zero raw keys, JSON blobs, password leaks, or CJK leaks in en-US', () => {
    const before = baseWebInput()
    const after = {
      kind: 'web',
      name: 'Emby 4K',
      tags: ['media', '4k'],
      enabled: false,
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      entry: {
        frontend_url: 'https://tv.example.com',
        redirect_http_to_https: true,
        redirect_http_status: 308,
        http3_enabled: true
      },
      backends: [
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'acc-1', provider_id: 'default' } }
      ],
      load_balancing: { strategy: 'round_robin' },
      routing: { path_mode: 'custom', relay_layers: [[1], [2]], relay_obfs: true, relay_listen_port: 40001 },
      options: {
        health_check: { path: '/health', interval_seconds: 60, timeout_seconds: 4, failures: 2, recoveries: 1, isolate: true },
        basic_auth: { enabled: true, realm: 'Private', users: [{ username: 'alice', password: 'TOP-SECRET-PASSWORD' }] },
        custom_headers: [{ name: 'X-Tenant', value: 'alpha' }],
        response_headers: [{ name: 'X-Powered-By', value: '', operation: 'delete' }],
        security_headers: { hsts: true, hsts_preload: true, x_frame_options: 'DENY', referrer_policy: 'no-referrer' },
        cors: { enabled: true, allow_origins: ['https://app.example.com'] },
        upstream_tls: { insecure_skip_verify: true, server_name: 'origin.internal' },
        timeouts: { dial_ms: 4000, tls_handshake_ms: 5000, response_header_ms: 15000 },
        pass_proxy_headers: true,
        proxy_redirect: false,
        rillight_acceleration: true,
        user_agent: 'Emby/4.8.0',
        trusted_proxy_ranges: ['10.0.0.0/8', '192.168.0.0/16'],
        tuning: { proxy_protocol: { decode: true, send: true, trusted_peers: ['10.0.0.0/8'] } }
      },
      policy_ref: { id: 'policy:official.waf:default', overlay: { mode: 'block' } },
      egress_profile_id: 7,
      access_log_enabled: false
    }

    const diff = computeServiceDiff(before, after)
    expect(diff.changes.map((c) => c.key).sort()).toEqual(TRACKED_PATHS.map((p) => p.key).sort())

    // Check zh-CN
    setLocale('zh-CN', { persist: false })
    const zhItems = buildHumanReadableChanges(diff, { t, agents: AGENTS, egressProfiles: EGRESS_PROFILES })
    expect(zhItems).toHaveLength(TRACKED_PATHS.length)
    for (const item of zhItems) {
      expect(item.label).not.toContain('options.')
      expect(item.label).not.toContain('serviceFields.')
      expect(item.beforeText).not.toContain('{"')
      expect(item.afterText).not.toContain('{"')
      expect(item.afterText).not.toContain('TOP-SECRET-PASSWORD')
    }
    const zhByKey = Object.fromEntries(zhItems.map((i) => [i.key, i]))
    expect(zhByKey.entry_agent_id.beforeText).toBe('Local Master')
    expect(zhByKey.entry_agent_id.afterText).toBe('Edge HK')
    expect(zhByKey.egress_profile_id.afterText).toBe('Office Socks')
    expect(zhByKey['options.rillight_acceleration'].label).toBe('Rillight 媒体流式加速')
    expect(zhByKey['options.rillight_acceleration'].afterText).toBe('开启')

    // Check en-US with zero CJK leaks
    setLocale('en-US', { persist: false })
    const enItems = buildHumanReadableChanges(diff, { t, agents: AGENTS, egressProfiles: EGRESS_PROFILES })
    expect(enItems).toHaveLength(TRACKED_PATHS.length)
    for (const item of enItems) {
      expect(item.label).not.toMatch(CJK_RE)
      expect(item.beforeText).not.toMatch(CJK_RE)
      expect(item.afterText).not.toMatch(CJK_RE)
      expect(item.label).not.toContain('options.')
      expect(item.label).not.toContain('serviceFields.')
      expect(item.beforeText).not.toContain('{"')
      expect(item.afterText).not.toContain('{"')
      expect(item.afterText).not.toContain('TOP-SECRET-PASSWORD')
    }
    const enByKey = Object.fromEntries(enItems.map((i) => [i.key, i]))
    expect(enByKey['options.basic_auth'].afterText).toBe('Enabled (1 user(s))')
    expect(enByKey.policy_ref.afterText).toContain('policy:official.waf:default')
    expect(enByKey.policy_ref.afterText).toContain('with custom overlay')
  })
})
