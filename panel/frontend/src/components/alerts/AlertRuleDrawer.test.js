// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AlertRuleDrawer from './AlertRuleDrawer.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

vi.mock('../../api', () => ({
  fetchAgentOptions: vi.fn(async () => ({
    items: [
      { id: 'local', name: 'Local Node', status: 'online' },
      { id: 'edge-1', name: 'HK Edge', status: 'online' }
    ],
    total: 2
  })),
  fetchServicesPage: vi.fn(async () => ({
    items: [
      { id: 1, name: 'Emby Media', frontend_url: 'https://emby.example.com' },
      { id: 2, name: 'Jellyfin', frontend_url: 'https://jf.example.com' }
    ],
    total: 2
  }))
}))

let wrapper

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

const channels = [
  { id: 'ch-webhook', name: 'Ops Feishu', type: 'webhook', enabled: true },
  { id: 'ch-tg', name: 'SRE Telegram', type: 'telegram', enabled: true }
]

describe('AlertRuleDrawer', () => {
  it('applies one-click scenario templates, updates live natural preview, and submits valid Go AlertRuleInput', async () => {
    wrapper = mount(AlertRuleDrawer, {
      props: {
        modelValue: true,
        channels
      },
      global: { stubs: { teleport: true } }
    })
    await flushPromises()

    const templateButtons = wrapper.findAll('[data-testid="rule-drawer-template"]')
    expect(templateButtons).toHaveLength(5)

    // Pick nodeResource template (CPU > 85% for 5 min)
    await wrapper.get('[data-testid="rule-drawer-template"][data-template-id="nodeResource"]').trigger('click')
    await nextTick()

    expect(wrapper.find('[data-testid="rule-condition-resource"]').exists()).toBe(true)
    const preview = wrapper.get('[data-testid="rule-natural-preview"]').text()
    expect(preview).toContain('85%')
    expect(preview).toContain('Ops Feishu')

    // Adjust threshold and verify live preview updates
    await wrapper.get('[data-testid="rule-threshold-input"] input').setValue('92')
    await nextTick()
    expect(wrapper.get('[data-testid="rule-natural-preview"]').text()).toContain('92%')

    // Switch scope to nodes and pick HK Edge
    await wrapper.get('[data-testid="rule-scope-mode"] button[data-value="nodes"]').trigger('click')
    await flushPromises()
    const checkboxes = wrapper.findAll('[data-testid="rule-scope-nodes"] input[type="checkbox"]')
    expect(checkboxes).toHaveLength(2)
    await checkboxes[1].setValue(true)

    // Enable quiet hours
    await wrapper.get('[data-testid="rule-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="rule-quiet-switch"] button[role="switch"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="rule-quiet-start"]').setValue('23:00')
    await wrapper.get('[data-testid="rule-quiet-end"]').setValue('07:00')

    await wrapper.get('form#alert-rule-form').trigger('submit')
    await flushPromises()

    const submitted = wrapper.emitted('submit')
    expect(submitted).toHaveLength(1)
    expect(submitted[0][0]).toMatchObject({
      name: '节点 CPU 持续超 85%',
      trigger_type: 'node.cpu_high',
      condition: {
        threshold_percent: 92,
        duration_seconds: 300,
        hysteresis_percent: 5
      },
      scope: { mode: 'nodes', node_ids: ['edge-1'] },
      severity: 'warning',
      channel_ids: ['ch-webhook'],
      notify_recovery: true,
      quiet_hours: expect.objectContaining({
        enabled: true,
        start: '23:00',
        end: '07:00'
      })
    })
  })

  it('guides user to create a notification channel when no channels exist and blocks empty submission', async () => {
    wrapper = mount(AlertRuleDrawer, {
      props: {
        modelValue: true,
        channels: []
      },
      global: { stubs: { teleport: true } }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="rule-drawer-no-channels"]').exists()).toBe(true)
    await wrapper.get('[data-testid="rule-drawer-add-channel-btn"]').trigger('click')
    expect(wrapper.emitted('request-create-channel')).toHaveLength(1)

    await wrapper.get('form#alert-rule-form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toBeFalsy()
  })

  it('renders in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    wrapper = mount(AlertRuleDrawer, {
      props: {
        modelValue: true,
        initialTemplate: 'nodeResource',
        channels
      },
      global: { stubs: { teleport: true } }
    })
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('New Alert Rule')
    expect(wrapper.get('[data-testid="rule-natural-preview"]').text()).toContain('Ops Feishu')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
