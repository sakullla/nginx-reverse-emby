// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AlertRuleDrawer from './AlertRuleDrawer.vue'
import { fetchAgentOptions, fetchServicesPage } from '../../api'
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

  it('uses real Base component contracts (FieldError slots, BaseInput input-type, BaseSegmented block) and keeps advanced details open', async () => {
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

    // BaseSegmented uses block prop -> base-segmented--block class, no full-width attr
    const severitySeg = wrapper.get('[data-testid="rule-severity-segmented"]')
    expect(severitySeg.classes()).toContain('base-segmented--block')
    expect(severitySeg.attributes('full-width')).toBeUndefined()

    const scopeSeg = wrapper.get('[data-testid="rule-scope-mode"]')
    expect(scopeSeg.classes()).toContain('base-segmented--block')
    expect(scopeSeg.attributes('full-width')).toBeUndefined()

    // BaseInput receives input-type="number" -> inner <input type="number">, wrapper div has no type attr
    const thresholdWrap = wrapper.get('[data-testid="rule-threshold-input"]')
    expect(thresholdWrap.attributes('type')).toBeUndefined()
    expect(thresholdWrap.get('input').attributes('type')).toBe('number')
    expect(wrapper.get('[data-testid="rule-hysteresis-input"] input').attributes('type')).toBe('number')
    expect(wrapper.get('[data-testid="rule-duration-input"] input').attributes('type')).toBe('number')

    // Uncheck default channel and set invalid quiet hours (start === end) -> FieldError renders non-empty text via slot
    const chCheckbox = wrapper.get('[data-testid="rule-channel-option"][data-channel-id="ch-webhook"] input[type="checkbox"]')
    await chCheckbox.setValue(false)

    const detailsEl = wrapper.get('details.rule-advanced').element
    detailsEl.open = true
    await wrapper.get('details.rule-advanced').trigger('toggle')
    await wrapper.get('[data-testid="rule-quiet-switch"] button[role="switch"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="rule-quiet-start"]').setValue('08:00')
    await wrapper.get('[data-testid="rule-quiet-end"]').setValue('08:00')

    await wrapper.get('form#alert-rule-form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toBeFalsy()
    expect(wrapper.get('[data-testid="rule-channels-error"]').text().trim()).toContain('通知渠道')
    expect(wrapper.get('[data-testid="rule-quiet-error"]').text().trim()).toContain('不能相同')

    // Disabling quiet hours and setting cooldown back to 300s must NOT snap the advanced <details> closed
    await wrapper.get('[data-testid="rule-quiet-switch"] button[role="switch"]').trigger('click')
    await nextTick()
    const cooldown5mBtn = wrapper.findAll('.rule-advanced__body .quick-chip').find((b) => b.text().includes('5 分钟'))
    await cooldown5mBtn.trigger('click')
    await nextTick()
    expect(detailsEl.open).toBe(true)
  })

  it('prunes deleted channel IDs when editing or cloning a rule so submission never fails with stale IDs', async () => {
    // Case 1: rule references 1 deleted channel + 1 active channel
    const partiallyBrokenRule = {
      id: 'alr_partial',
      name: 'Partial Deleted Channel Rule',
      enabled: true,
      trigger_type: 'service.backend_unhealthy',
      condition: {},
      scope: { mode: 'all' },
      severity: 'critical',
      channel_ids: ['ch-deleted', 'ch-webhook'],
      cooldown_seconds: 300,
      notify_recovery: true,
      quiet_hours: { enabled: false }
    }

    wrapper = mount(AlertRuleDrawer, {
      props: {
        modelValue: true,
        editingRule: partiallyBrokenRule,
        channels,
        channelsReady: true
      },
      global: { stubs: { teleport: true } }
    })
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="rule-pruned-channels-callout"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="rule-pruned-channels-callout"]').text()).toContain('ch-deleted')

    await wrapper.get('form#alert-rule-form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toHaveLength(1)
    expect(wrapper.emitted('submit')[0][0].channel_ids).toEqual(['ch-webhook'])

    wrapper.unmount()

    // Case 2: rule references ONLY a deleted channel -> cloning must require picking an existing channel
    const allDeletedRule = {
      ...partiallyBrokenRule,
      id: 'alr_all_deleted',
      channel_ids: ['ch-gone-1']
    }
    wrapper = mount(AlertRuleDrawer, {
      props: {
        modelValue: true,
        cloningFrom: allDeletedRule,
        channels,
        channelsReady: true
      },
      global: { stubs: { teleport: true } }
    })
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="rule-pruned-channels-callout"]').exists()).toBe(true)
    await wrapper.get('form#alert-rule-form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toBeFalsy()
    expect(wrapper.get('[data-testid="rule-channels-error"]').text().trim()).toContain('通知渠道')

    // Selecting an active channel allows submitting cleanly
    await wrapper.get('[data-testid="rule-channel-option"][data-channel-id="ch-tg"] input[type="checkbox"]').setValue(true)
    await wrapper.get('form#alert-rule-form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toHaveLength(1)
    expect(wrapper.emitted('submit')[0][0].channel_ids).toEqual(['ch-tg'])
  })

  it('closes cleanly via Cancel when untouched and triggers unsaved guard when dirty', async () => {
    wrapper = mount(AlertRuleDrawer, {
      props: {
        modelValue: true,
        initialTemplate: 'serviceUnhealthy',
        channels
      },
      global: { stubs: { teleport: true } }
    })
    await flushPromises()
    await nextTick()

    const cancelBtn = wrapper.findAll('.rule-drawer-footer button').find((b) => b.text().includes('取消'))
    await cancelBtn.trigger('click')
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])

    // Now dirty the form and click Cancel -> should open unsaved confirm instead of closing immediately
    await wrapper.get('[data-testid="rule-name-input"] input').setValue('Modified Rule Name')
    await nextTick()
    const emitCountBefore = (wrapper.emitted('update:modelValue') || []).length
    await cancelBtn.trigger('click')
    await flushPromises()
    expect((wrapper.emitted('update:modelValue') || []).length).toBe(emitCountBefore)
    expect(wrapper.find('[data-test="alert-rule-unsaved-confirm"]').exists()).toBe(true)
  })
})

it('keeps the cross-page selection when searching, retrying or switching scope and ignores late responses', async () => {
  wrapper = mount(AlertRuleDrawer, {
    props: { modelValue: true, channels, initialTemplate: 'nodeResource' },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()
  const by = id => wrapper.get('[data-testid="' + id + '"]')
  const mode = value => by('rule-scope-mode').get('button[data-value="' + value + '"]').trigger('click')
  const picker = () => by('rule-scope-nodes')
  const search = async text => {
    const input = picker().get('input[type="search"]')
    await input.setValue(text)
    await input.trigger('keydown.enter')
    await flushPromises()
  }
  let complete
  fetchAgentOptions
    .mockResolvedValueOnce({ items: [{ id: 'a', name: 'One' }], total: 120 })
    .mockResolvedValueOnce({ items: [{ id: 'b', name: 'Two' }], total: 120 })
    .mockReturnValueOnce(new Promise(resolve => { complete = resolve }))
    .mockRejectedValueOnce(new Error('Disconnected'))
    .mockResolvedValueOnce({ items: [{ id: 'c', name: 'Last node' }], total: 1 })
  await mode('nodes')
  await flushPromises()
  await picker().get('input[type="checkbox"]').setValue(true)
  await by('scope-next-page').trigger('click')
  await flushPromises()
  expect(fetchAgentOptions).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 }))
  await picker().get('input[type="checkbox"]').setValue(true)
  await search('slow')
  await search('last')
  expect(fetchAgentOptions).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, q: 'last' }))
  await picker().get('.base-callout button').trigger('click')
  await flushPromises()
  complete({ items: [{ id: 'late', name: 'Late' }], total: 1 })
  await flushPromises()
  expect(picker().text()).toContain('Last node')
  await by('scope-selected-only').trigger('click')
  expect(picker().text()).toContain('One')
  expect(picker().text()).toContain('Two')
  await picker().get('.scope-remove').trigger('click')
  await mode('services')
  await flushPromises()
  expect(fetchServicesPage).toHaveBeenCalled()
  await mode('nodes')
  await flushPromises()
  expect(by('rule-natural-preview').text()).toContain('Two')
  await wrapper.get('form').trigger('submit')
  expect(wrapper.emitted('submit')[0][0].scope).toEqual({ mode: 'nodes', node_ids: ['b'] })
})
