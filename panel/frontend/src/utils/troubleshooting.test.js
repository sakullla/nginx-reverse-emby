import { describe, expect, it } from 'vitest'
import {
  COMMON_TROUBLESHOOTING_IDS,
  classifyTroubleshootingCategories,
  classifyTroubleshootingError,
  getTroubleshootingGuide,
  getTroubleshootingGuides,
  listCommonTroubleshootingGuides
} from './troubleshooting'
import { setLocale } from '../i18n'
import { CJK_RE } from '../test/zeroLeak'

describe('troubleshooting error mapper', () => {
  it('classifies port/firewall errors from strings and structured objects', () => {
    expect(classifyTroubleshootingError('dial tcp 10.0.0.5:8096: connect: connection refused')).toBe('port')
    expect(classifyTroubleshootingError('listen tcp :443: bind: address already in use')).toBe('port')
    expect(classifyTroubleshootingError('入口端口 25565 防火墙未放行')).toBe('port')
    expect(classifyTroubleshootingError({ message: 'i/o timeout reaching backend' })).toBe('port')
  })

  it('classifies DNS resolution errors', () => {
    expect(classifyTroubleshootingError('lookup media.example.com: no such host')).toBe('dns')
    expect(classifyTroubleshootingError('DNS resolution failed: NXDOMAIN')).toBe('dns')
    expect(classifyTroubleshootingError('域名未解析到当前入口节点')).toBe('dns')
  })

  it('classifies certificate issuance and renewal errors and surfaces secondary DNS match', () => {
    expect(classifyTroubleshootingError({
      event_type: 'cert.renewal_failed',
      title: '证书续签失败: media.example.com',
      summary: 'ACME DNS-01 校验超时'
    })).toBe('certificate')

    expect(classifyTroubleshootingCategories({
      event_type: 'cert.renewal_failed',
      summary: 'ACME DNS-01 challenge timed out'
    })).toEqual(expect.arrayContaining(['certificate', 'dns']))

    expect(classifyTroubleshootingError('x509: certificate has expired')).toBe('certificate')
  })

  it('classifies needs_upgrade version-gate errors with top priority', () => {
    expect(classifyTroubleshootingError({ config_blocked: 'needs_upgrade' })).toBe('needs_upgrade')
    expect(classifyTroubleshootingError({ needs_upgrade: true })).toBe('needs_upgrade')
    expect(classifyTroubleshootingError('entry node needs an upgrade (service_snapshot_v2 missing)')).toBe('needs_upgrade')
    expect(classifyTroubleshootingError('节点需升级后才能接收新配置')).toBe('needs_upgrade')
  })

  it('classifies offline and conflict errors and returns null for unknown errors', () => {
    expect(classifyTroubleshootingError({ event_type: 'node.offline' })).toBe('offline')
    expect(classifyTroubleshootingError({ code: 'service_conflict', message: 'already published' })).toBe('conflict')
    expect(classifyTroubleshootingError('everything looks completely fine')).toBeNull()
    expect(classifyTroubleshootingError('')).toBeNull()
    expect(classifyTroubleshootingError(null)).toBeNull()
  })

  it('returns localized guides with actionable steps and zero Chinese leaks in en-US', () => {
    setLocale('zh-CN', { persist: false })
    const zhGuide = getTroubleshootingGuide('needs_upgrade')
    expect(zhGuide.id).toBe('needs_upgrade')
    expect(zhGuide.title).toContain('升级')
    expect(zhGuide.steps.length).toBeGreaterThanOrEqual(3)
    expect(zhGuide.action.to).toBe('/agents')

    setLocale('en-US', { persist: false })
    const enCommon = listCommonTroubleshootingGuides()
    expect(enCommon.map((item) => item.id)).toEqual(COMMON_TROUBLESHOOTING_IDS)
    for (const guide of enCommon) {
      expect(guide.title).not.toMatch(CJK_RE)
      expect(guide.summary).not.toMatch(CJK_RE)
      expect(guide.action?.label || '').not.toMatch(CJK_RE)
      expect(guide.docUrl).toContain('/en/')
      for (const step of guide.steps) {
        expect(step).not.toMatch(CJK_RE)
        expect(step).not.toContain('troubleshooting.guides.')
      }
    }

    const multi = getTroubleshootingGuides({
      event_type: 'cert.renewal_failed',
      summary: 'ACME DNS-01 challenge failed'
    })
    expect(multi.length).toBeGreaterThanOrEqual(2)
    expect(multi[0].id).toBe('certificate')
    setLocale('zh-CN', { persist: false })
  })
})
