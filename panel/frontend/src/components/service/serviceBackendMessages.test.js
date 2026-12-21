import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { setLocale, t } from '../../i18n'
import {
  formatListenErrorSummary,
  formatPerformanceHintMessage,
  formatPreflightBackendReason,
  formatRemediationDescription,
  formatRemediationTitle
} from './serviceBackendMessages.js'

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
})

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('serviceBackendMessages localization helpers', () => {
  it('localizes all preflight backend reason codes in zh-CN and en-US with fallback for unknown codes', () => {
    const codes = [
      'connection_refused',
      'timeout',
      'dns_failed',
      'tls_error',
      'probe_unavailable',
      'unreachable',
      'agent_offline',
      'udp_connectionless',
      'proxy_mode',
      'plugin_backend',
      'invalid_target'
    ]
    for (const code of codes) {
      const zh = formatPreflightBackendReason({ reason_code: code, message: 'Raw English fallback' }, t)
      expect(zh).not.toContain('Raw English fallback')
      expect(/[\u4e00-\u9fff]/.test(zh)).toBe(true)
    }

    expect(formatPreflightBackendReason({ reason_code: 'future_code', message: 'Future message' }, t)).toBe('Future message')

    setLocale('en-US', { persist: false })
    for (const code of codes) {
      const en = formatPreflightBackendReason({ reason_code: code, message: 'Raw English fallback' }, t)
      expect(en).not.toContain('Raw English fallback')
      expect(/[\u4e00-\u9fff]/.test(en)).toBe(false)
    }
  })

  it('localizes listen_error structured codes with and without port in both locales', () => {
    const codes = [
      'windows_port_reserved_or_denied',
      'windows_port_in_use_http_sys',
      'windows_port_in_use',
      'port_in_use',
      'permission_denied'
    ]
    for (const code of codes) {
      const withPort = formatListenErrorSummary({ code, port: 443, summary: 'Raw English listen error' }, t)
      expect(withPort).toContain('443')
      expect(withPort).not.toContain('Raw English listen error')
      expect(/[\u4e00-\u9fff]/.test(withPort)).toBe(true)

      const withoutPort = formatListenErrorSummary({ code, summary: 'Raw English listen error' }, t)
      expect(withoutPort).not.toContain('Raw English listen error')
      expect(/[\u4e00-\u9fff]/.test(withoutPort)).toBe(true)
    }

    setLocale('en-US', { persist: false })
    for (const code of codes) {
      const withPort = formatListenErrorSummary({ code, port: 80, summary: 'Raw English listen error' }, t)
      expect(withPort).toContain('80')
      expect(withPort).not.toContain('Raw English listen error')
      expect(/[\u4e00-\u9fff]/.test(withPort)).toBe(false)
    }
  })

  it('localizes performance_hint codes and remediation titles/descriptions', () => {
    const relayTcp = formatPerformanceHintMessage({
      code: 'relay_tcp_weak_network',
      observed_rtt_ms: 280,
      recommended_mode: 'quic',
      message: 'High latency observed over TLS-TCP relay.'
    }, t)
    expect(relayTcp).toContain('280ms')
    expect(relayTcp).toContain('QUIC')
    expect(relayTcp).not.toContain('High latency observed')

    const relayAccel = formatPerformanceHintMessage({
      code: 'high_latency_relay',
      observed_rtt_ms: 190,
      recommended_mode: 'relay_acceleration',
      message: 'High latency observed on relay path.'
    }, t)
    expect(relayAccel).toContain('190ms')
    expect(relayAccel).toContain('多通道加速')

    const direct = formatPerformanceHintMessage({
      code: 'high_latency_direct',
      observed_rtt_ms: 310,
      message: 'High backend latency observed on direct path.'
    }, t)
    expect(direct).toContain('310ms')
    expect(direct).toContain('直连')

    const winFirewallTitle = formatRemediationTitle(
      { id: 'copy_firewall_command', action: 'copy_command', title: 'Copy Windows Defender Firewall command' },
      { service: { entry_agent_platform: 'windows/amd64' }, t }
    )
    expect(winFirewallTitle).toContain('Windows Defender')
    expect(/[\u4e00-\u9fff]/.test(winFirewallTitle)).toBe(true)

    const editDesc = formatRemediationDescription(
      { id: 'edit_backends', action: 'edit_service', description: 'Verify that the backend service is running.' },
      { t }
    )
    expect(editDesc).toContain('后端')
    expect(editDesc).not.toContain('Verify that')
  })
})
