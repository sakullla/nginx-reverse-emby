import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginAgentPicker from './PluginAgentPicker.vue'

const sampleAgents = [
  { id: 'edge-c', name: 'Edge Gamma', status: 'online', last_apply_status: 'failed' },
  { id: 'edge-a', name: 'Edge Alpha', status: 'online' },
  { id: 'edge-b', name: 'Edge Beta', status: 'offline' },
  { id: 'edge-d', name: 'Edge Delta', status: 'online' },
]

describe('PluginAgentPicker', () => {
  it('supports multi-select checkboxes, sorting, status dots, and selected count feedback', async () => {
    const wrapper = mount(PluginAgentPicker, {
      props: {
        agents: sampleAgents,
        modelValue: ['edge-a'],
        multiple: true,
      },
    })

    const items = wrapper.findAll('[data-test="plugin-agent-picker-item"]')
    expect(items).toHaveLength(4)
    expect(items.every((item) => item.attributes('type') === 'checkbox')).toBe(true)
    // Sorted by name: Alpha, Beta, Delta, Gamma
    expect(items.map((item) => item.element.value)).toEqual(['edge-a', 'edge-b', 'edge-d', 'edge-c'])
    expect(wrapper.findAll('.plugin-agent-picker__dot--online')).toHaveLength(2)
    expect(wrapper.findAll('.plugin-agent-picker__dot--offline')).toHaveLength(1)
    expect(wrapper.findAll('.plugin-agent-picker__dot--failed')).toHaveLength(1)
    expect(wrapper.get('[data-test="plugin-agent-picker-summary"]').text()).toContain('已选 1 / 4 个节点')

    await items[2].setValue(true)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([['edge-a', 'edge-d']])
    expect(wrapper.emitted('change')?.at(-1)).toEqual([['edge-a', 'edge-d']])

    await wrapper.setProps({ modelValue: ['edge-a', 'edge-d'] })
    expect(wrapper.get('[data-test="plugin-agent-picker-summary"]').text()).toContain('已选 2 / 4 个节点')
    wrapper.unmount()
  })

  it('supports single-select radio mode without select-all button', async () => {
    const wrapper = mount(PluginAgentPicker, {
      props: {
        agents: sampleAgents,
        modelValue: [],
        multiple: false,
      },
    })

    const items = wrapper.findAll('[data-test="plugin-agent-picker-item"]')
    expect(items).toHaveLength(4)
    expect(items.every((item) => item.attributes('type') === 'radio')).toBe(true)
    expect(wrapper.find('[data-test="plugin-agent-picker-select-all"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugin-agent-picker-summary"]').text()).toContain('未选择节点（共 4 个）')

    await items[1].setValue(true)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([['edge-b']])

    await wrapper.setProps({ modelValue: ['edge-b'] })
    expect(wrapper.get('[data-test="plugin-agent-picker-summary"]').text()).toContain('已选 1 个节点 · Edge Beta')
    wrapper.unmount()
  })

  it('filters by search query (name or id) and online/offline/failed statuses', async () => {
    const wrapper = mount(PluginAgentPicker, {
      props: {
        agents: sampleAgents,
        modelValue: [],
      },
    })

    await wrapper.get('[data-test="plugin-agent-picker-filter-online"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]').map((i) => i.element.value)).toEqual(['edge-a', 'edge-d'])

    await wrapper.get('[data-test="plugin-agent-picker-filter-offline"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]').map((i) => i.element.value)).toEqual(['edge-b'])

    await wrapper.get('[data-test="plugin-agent-picker-filter-failed"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]').map((i) => i.element.value)).toEqual(['edge-c'])

    await wrapper.get('[data-test="plugin-agent-picker-filter-all"]').trigger('click')
    await wrapper.get('[data-test="plugin-agent-picker-search"]').setValue('edge-d')
    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]').map((i) => i.element.value)).toEqual(['edge-d'])

    await wrapper.get('[data-test="plugin-agent-picker-search"]').setValue('gamma')
    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]').map((i) => i.element.value)).toEqual(['edge-c'])
    wrapper.unmount()
  })

  it('selects and deselects visible agents without dropping hidden selections', async () => {
    const wrapper = mount(PluginAgentPicker, {
      props: {
        agents: sampleAgents,
        modelValue: ['edge-b'],
        multiple: true,
      },
    })

    // Filter to online agents (edge-a, edge-d); hidden edge-b stays selected.
    await wrapper.get('[data-test="plugin-agent-picker-filter-online"]').trigger('click')
    const selectAllBtn = wrapper.get('[data-test="plugin-agent-picker-select-all"]')
    expect(selectAllBtn.text()).toBe('全选')

    await selectAllBtn.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([['edge-b', 'edge-a', 'edge-d']])

    await wrapper.setProps({ modelValue: ['edge-b', 'edge-a', 'edge-d'] })
    expect(selectAllBtn.text()).toBe('取消全选')

    await selectAllBtn.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([['edge-b']])
    wrapper.unmount()
  })

  it('renders a one-click clear-filters button when filters yield no matches', async () => {
    const wrapper = mount(PluginAgentPicker, {
      props: {
        agents: sampleAgents,
        modelValue: [],
      },
    })

    await wrapper.get('[data-test="plugin-agent-picker-filter-failed"]').trigger('click')
    await wrapper.get('[data-test="plugin-agent-picker-search"]').setValue('nonexistent-node')

    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]')).toHaveLength(0)
    expect(wrapper.get('[data-test="plugin-agent-picker-no-match"]').text()).toContain('没有匹配的节点')
    const clearBtn = wrapper.get('[data-test="plugin-agent-picker-clear-filters"]')
    expect(clearBtn.text()).toContain('清除筛选')

    await clearBtn.trigger('click')
    expect(wrapper.findAll('[data-test="plugin-agent-picker-item"]')).toHaveLength(4)
    expect(wrapper.get('[data-test="plugin-agent-picker-search"]').element.value).toBe('')
    expect(wrapper.get('[data-test="plugin-agent-picker-filter-all"]').attributes('aria-pressed')).toBe('true')
    wrapper.unmount()
  })

  it('supports empty state and custom data-test hooks for modal consumers', () => {
    const emptyWrapper = mount(PluginAgentPicker, {
      props: {
        agents: [],
        emptyText: '当前没有可选择的 Agent。',
      },
    })
    expect(emptyWrapper.get('[data-test="plugin-agent-picker-empty"]').text()).toBe('当前没有可选择的 Agent。')
    emptyWrapper.unmount()

    const customWrapper = mount(PluginAgentPicker, {
      props: {
        agents: sampleAgents,
        itemTestId: 'plugin-config-agent-target',
        searchTestId: 'plugin-config-agent-search',
        filterTestIdPrefix: 'plugin-config-agent-filter',
        selectAllTestId: 'plugin-config-agent-select-all',
      },
    })
    expect(customWrapper.findAll('[data-test="plugin-config-agent-target"]')).toHaveLength(4)
    expect(customWrapper.find('[data-test="plugin-config-agent-search"]').exists()).toBe(true)
    expect(customWrapper.find('[data-test="plugin-config-agent-filter-offline"]').exists()).toBe(true)
    expect(customWrapper.find('[data-test="plugin-config-agent-select-all"]').exists()).toBe(true)
    customWrapper.unmount()
  })
})
