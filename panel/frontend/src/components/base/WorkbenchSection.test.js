import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import WorkbenchSection from './WorkbenchSection.vue'
import zhCN from '../../i18n/locales/zh-CN'
import enUS from '../../i18n/locales/en-US'
import { setLocale, t } from '../../i18n'

const CJK_RE = /[\u4e00-\u9fff]/

function collectLeafPaths(obj, prefix = '') {
  const paths = []
  for (const [key, value] of Object.entries(obj)) {
    const nextPath = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      paths.push(...collectLeafPaths(value, nextPath))
    } else {
      paths.push([nextPath, value])
    }
  }
  return paths
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('WorkbenchSection', () => {
  it('renders collapsed by default with title and summary and toggles via click', async () => {
    const wrapper = mount(WorkbenchSection, {
      props: {
        title: '访问安全与防护',
        summary: '配置 HTTP Basic Auth 与安全防护插件',
        sectionId: 'security',
      },
      slots: {
        default: '<div class="inner-field">Basic Auth Settings</div>',
      },
    })

    const trigger = wrapper.get('button.workbench-section__trigger')
    const body = wrapper.get('.workbench-section__body')

    expect(wrapper.attributes('data-section-id')).toBe('security')
    expect(wrapper.get('.workbench-section__title').text()).toBe('访问安全与防护')
    expect(wrapper.get('.workbench-section__summary').text()).toBe('配置 HTTP Basic Auth 与安全防护插件')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(body.isVisible()).toBe(false)

    await trigger.trigger('click')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(body.isVisible()).toBe(true)
    expect(wrapper.emitted('update:modelValue')).toEqual([[true]])
    expect(wrapper.emitted('toggle')).toEqual([[true]])

    await trigger.trigger('click')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(body.isVisible()).toBe(false)
    expect(wrapper.emitted('update:modelValue')).toEqual([[true], [false]])
  })

  it('displays configured badge and error indicator states in zh-CN and en-US', async () => {
    const wrapper = mount(WorkbenchSection, {
      props: {
        title: 'Security',
        summary: 'Protection settings',
        configuredCount: 2,
        hasError: true,
      },
    })

    expect(wrapper.classes()).toContain('workbench-section--configured')
    expect(wrapper.classes()).toContain('workbench-section--error')
    expect(wrapper.get('[data-test="workbench-section-configured"]').text()).toBe('已改 2 项')
    expect(wrapper.get('[data-test="workbench-section-error"]').text()).toBe('存在错误')
    expect(wrapper.find('[data-test="workbench-section-error-dot"]').exists()).toBe(true)

    setLocale('en-US', { persist: false })
    await nextTick()
    expect(wrapper.get('[data-test="workbench-section-configured"]').text()).toBe('2 changed')
    expect(wrapper.get('[data-test="workbench-section-error"]').text()).toBe('Has errors')
    expect(wrapper.text()).not.toMatch(CJK_RE)

    await wrapper.setProps({ configuredCount: 0, configured: true })
    expect(wrapper.get('[data-test="workbench-section-configured"]').text()).toBe('Changed')
    setLocale('zh-CN', { persist: false })
    await nextTick()
    expect(wrapper.get('[data-test="workbench-section-configured"]').text()).toBe('已修改')
    setLocale('en-US', { persist: false })
    await nextTick()

    await wrapper.setProps({ configuredText: 'Basic Auth · WAF', errorCount: 3 })
    expect(wrapper.get('[data-test="workbench-section-configured"]').text()).toBe('Basic Auth · WAF')
    expect(wrapper.get('[data-test="workbench-section-error"]').text()).toBe('3 error(s)')
  })

  it('supports programmatic expand, collapse, toggle, scrollIntoView, and controlled modelValue', async () => {
    const wrapper = mount(WorkbenchSection, {
      props: {
        title: 'Upstream Tuning',
        modelValue: false,
      },
      slots: {
        default: '<input aria-invalid="true" />',
      },
    })

    const scrollSpy = vi.fn()
    wrapper.element.scrollIntoView = scrollSpy

    // Programmatic expand emits update:modelValue(true)
    wrapper.vm.expand()
    expect(wrapper.emitted('update:modelValue')).toEqual([[true]])

    // Controlled update from parent opens the section
    await wrapper.setProps({ modelValue: true })
    expect(wrapper.get('button.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('.workbench-section__body').isVisible()).toBe(true)

    wrapper.vm.scrollIntoView()
    expect(scrollSpy).toHaveBeenCalledWith({ behavior: 'smooth', block: 'nearest' })

    // Programmatic collapse emits update:modelValue(false)
    wrapper.vm.collapse()
    expect(wrapper.emitted('update:modelValue')).toEqual([[true], [false]])
  })

  it('respects disabled and keepMounted=false', async () => {
    const wrapper = mount(WorkbenchSection, {
      props: {
        title: 'Lazy Section',
        keepMounted: false,
        disabled: true,
      },
      slots: {
        default: '<div class="lazy-body">Body</div>',
      },
    })

    expect(wrapper.find('.lazy-body').exists()).toBe(false)
    await wrapper.get('button.workbench-section__trigger').trigger('click')
    expect(wrapper.find('.lazy-body').exists()).toBe(false)

    await wrapper.setProps({ disabled: false })
    await wrapper.get('button.workbench-section__trigger').trigger('click')
    expect(wrapper.find('.lazy-body').exists()).toBe(true)
  })
})

describe('Modular i18n locale deep-merge wiring', () => {
  it('merges all four modular locale modules without breaking existing keys', () => {
    // Existing base keys remain intact
    expect(t('routes.dashboard')).toBe('概览')
    expect(t('nav.httpRules')).toBe('HTTP 规则')
    expect(t('settings.tabs.alerts')).toBe('告警通知')
    expect(t('settings.alerts.vaultBadge')).toBe('密钥已加密存 Vault')
    expect(t('logs.tabAccess')).toBe('代理访问日志')

    // Newly merged modular keys resolve in zh-CN
    expect(t('serviceCenter.status.blocked')).toBe('需升级')
    expect(t('serviceCenter.portModes.tlsSni')).toBe('TLS SNI')
    expect(t('routes.notifications')).toBe('通知中心')
    expect(t('nav.notifications')).toBe('通知中心')
    expect(t('settings.alerts.clearHistoryBtn')).toBe('清空历史')
    expect(t('logs.tabRuntime')).toBe('节点运行日志')

    // Newly merged modular keys resolve in en-US
    setLocale('en-US', { persist: false })
    expect(t('serviceCenter.status.blocked')).toBe('Upgrade needed')
    expect(t('serviceCenter.portModes.tlsSni')).toBe('TLS SNI')
    expect(t('routes.notifications')).toBe('Notifications')
    expect(t('nav.notifications')).toBe('Notifications')
    expect(t('settings.alerts.clearHistoryBtn')).toBe('Clear History')
    expect(t('logs.tabRuntime')).toBe('Node Runtime Logs')
  })

  it('maintains 100% key symmetry between zh-CN and en-US with zero CJK leaks in en-US', () => {
    const zhEntries = collectLeafPaths(zhCN)
    const enEntries = collectLeafPaths(enUS)
    const zhKeys = zhEntries.map(([k]) => k).sort()
    const enKeys = enEntries.map(([k]) => k).sort()

    expect(enKeys).toEqual(zhKeys)

    const allowedZhLabelsInEn = new Set(['language.zhCN', 'language.zhCNFull'])
    const cjkLeaks = enEntries
      .filter(([key, val]) => !allowedZhLabelsInEn.has(key) && typeof val === 'string' && CJK_RE.test(val))
      .map(([key, val]) => `${key}: ${val}`)
    expect(cjkLeaks).toEqual([])
  })
})
