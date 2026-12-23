import { describe, expect, it } from 'vitest'
import {
  packageSizeBytes,
  pluginCategory,
  pluginCategoryLabel,
  pluginVisual,
  repositoryRowRiskLabel
} from './pluginPresentation.js'
import { t } from '../i18n/index.js'

describe('pluginPresentation', () => {
  it('classifies HTTP, security, control-plane, network, and generic plugins with static icons', () => {
    const httpPkg = { plugin: { id: 'media', name: 'Media', capabilities: ['http.backend-provider'] } }
    const wafPkg = { plugin: { id: 'waf', name: 'WAF', runtime: { kind: 'wasm-policy' }, capabilities: ['http.waf'] } }
    const uiPkg = { plugin: { id: 'console', name: 'Console', capabilities: ['ui.route'], runtime: { host_scope: 'control-plane' } } }
    const dnsPkg = { plugin: { id: 'cloudflare-dns', name: 'Cloudflare DNS' } }
    const otherPkg = { plugin: { id: 'misc', name: 'Misc' } }

    expect(pluginCategory(httpPkg)).toBe('http')
    expect(pluginVisual(httpPkg)).toEqual({ icon: 'i-ph-globe-simple', tone: 'primary' })
    expect(pluginCategoryLabel(httpPkg, t)).toBe('入口服务')

    expect(pluginCategory(wafPkg)).toBe('security')
    expect(pluginVisual(wafPkg)).toEqual({ icon: 'i-ph-shield-check', tone: 'warning' })
    expect(pluginCategoryLabel(wafPkg, t)).toBe('安全策略')

    expect(pluginCategory(uiPkg)).toBe('control')
    expect(pluginVisual(uiPkg)).toEqual({ icon: 'i-ph-sliders-horizontal', tone: 'success' })
    expect(pluginCategoryLabel(uiPkg, t)).toBe('控制面扩展')

    expect(pluginCategory(dnsPkg)).toBe('other')
    expect(pluginVisual(dnsPkg)).toEqual({ icon: 'i-ph-broadcast', tone: 'info' })
    expect(pluginCategoryLabel(dnsPkg, t)).toBe('网络与 DNS')

    expect(pluginCategory(otherPkg)).toBe('other')
    expect(pluginVisual(otherPkg)).toEqual({ icon: 'i-ph-puzzle-piece', tone: 'primary' })
    expect(pluginCategoryLabel(otherPkg, t)).toBe('')
  })

  it('computes package size from blob_size or summed artifacts', () => {
    expect(packageSizeBytes({ plugin: { blob_size: 2048 } })).toBe(2048)
    expect(packageSizeBytes({ plugin: { artifacts: [{ size: 100 }, { size: 250 }] } })).toBe(350)
    expect(packageSizeBytes({ plugin: {} })).toBe(0)
  })

  it('suppresses duplicate official risk label while preserving custom risk labels', () => {
    expect(repositoryRowRiskLabel({ kind: 'official', risk_label: 'official' }, t)).toBe('')
    expect(repositoryRowRiskLabel({ kind: 'custom', risk_label: 'community' }, t)).toBe('社区维护')
    expect(repositoryRowRiskLabel({ kind: 'custom', risk_label: 'untrusted' }, t)).toBe('未验证')
    expect(repositoryRowRiskLabel({ kind: 'custom', risk_label: 'custom-review-required' }, t)).toBe('custom-review-required')
  })
})
