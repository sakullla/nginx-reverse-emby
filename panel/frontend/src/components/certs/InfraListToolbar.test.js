import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import InfraListToolbar from './InfraListToolbar.vue'
import InfraFilterFields from './InfraFilterFields.vue'
import { buildFilterChips, filterPunctuation, isFilterActive } from './infraFilters.js'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const fields = [
  {
    key: 'enabled',
    label: '启用状态',
    type: 'chip',
    options: [
      { value: '', label: '全部' },
      { value: 'true', label: '启用' },
      { value: 'false', label: '停用' }
    ]
  },
  { key: 'tags', label: '标签', type: 'multi', options: [{ value: 'edge', label: 'edge' }, { value: 'hk', label: 'hk' }] },
  {
    key: 'cert',
    label: '证书',
    type: 'select',
    options: [
      { value: '', label: '全部' },
      { value: '1', label: 'a.example.com' },
      { value: '2', label: 'b.example.com' }
    ]
  }
]

const NodePickerStub = {
  name: 'NodePicker',
  props: ['modelValue', 'placeholder', 'kind', 'ariaLabel'],
  emits: ['update:modelValue'],
  template: '<div class="node-picker-stub">{{ placeholder }}</div>'
}

const mounted = []
afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  document.body.innerHTML = ''
})

describe('infraFilters helpers', () => {
  it('builds one chip per active field with option labels', () => {
    const values = { enabled: 'false', tags: ['edge', 'hk'], cert: '' }
    expect(isFilterActive(fields[0], '')).toBe(false)
    expect(isFilterActive(fields[1], [])).toBe(false)
    expect(buildFilterChips(fields, values, filterPunctuation('zh-CN'))).toEqual([
      { key: 'enabled', label: '启用状态：停用' },
      { key: 'tags', label: '标签：edge、hk' }
    ])
    expect(buildFilterChips(fields, { cert: '2' }, filterPunctuation('en-US'))).toEqual([
      { key: 'cert', label: '证书: b.example.com' }
    ])
  })
})

describe('InfraFilterFields', () => {
  it('renders segments, multi chips and a select, emitting string or array values', async () => {
    const wrapper = mount(InfraFilterFields, {
      attachTo: document.body,
      props: { fields, values: { enabled: '', tags: ['edge'], cert: '' } }
    })
    mounted.push(wrapper)

    await wrapper.get('[data-group="enabled"] [data-value="false"]').trigger('click')
    expect(wrapper.emitted('update')[0][0]).toEqual({ key: 'enabled', value: 'false' })

    const edge = wrapper.get('[data-group="tags"] [data-value="edge"]')
    expect(edge.attributes('aria-pressed')).toBe('true')
    await edge.trigger('click')
    expect(wrapper.emitted('update')[1][0]).toEqual({ key: 'tags', value: [] })
    await wrapper.get('[data-group="tags"] [data-value="hk"]').trigger('click')
    expect(wrapper.emitted('update')[2][0]).toEqual({ key: 'tags', value: ['edge', 'hk'] })

    expect(wrapper.find('[data-group="cert"] .base-select__trigger').exists()).toBe(true)
  })
})

describe('InfraListToolbar', () => {
  it('keeps search, node scope and view visible and turns active filters into removable chips', async () => {
    const wrapper = mount(InfraListToolbar, {
      attachTo: document.body,
      props: {
        search: 'media',
        searchPlaceholder: '搜索证书',
        fields,
        values: { enabled: 'false', tags: ['hk'], cert: '' },
        agentId: '__all__',
        showViewToggle: true,
        view: 'list'
      },
      global: { stubs: { NodePicker: NodePickerStub } }
    })
    mounted.push(wrapper)

    expect(wrapper.get('[data-testid="filter-toolbar-search"]').element.value).toBe('media')
    const picker = wrapper.findComponent({ name: 'NodePicker' })
    expect(picker.props('modelValue')).toBe('')
    picker.vm.$emit('update:modelValue', 'edge-1')
    expect(wrapper.emitted('update:agentId').at(-1)).toEqual(['edge-1'])
    picker.vm.$emit('update:modelValue', '')
    expect(wrapper.emitted('update:agentId').at(-1)).toEqual(['__all__'])
    expect(wrapper.find('.view-toggle').exists()).toBe(true)
    expect(wrapper.get('[data-testid="filter-toolbar-trigger"]').text()).toContain('2')

    await wrapper.get('[data-testid="filter-chip-enabled"] button').trigger('click')
    expect(wrapper.emitted('update:filter')[0][0]).toEqual({ key: 'enabled', value: '' })
    await wrapper.get('[data-testid="filter-chip-tags"] button').trigger('click')
    expect(wrapper.emitted('update:filter')[1][0]).toEqual({ key: 'tags', value: [] })

    await wrapper.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    expect(wrapper.emitted('clear-filters')[0][0]).toEqual(['enabled', 'tags'])

    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('emby')
    expect(wrapper.emitted('update:search').at(-1)).toEqual(['emby'])

    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="filter-toolbar-panel"] [data-group="tags"]')).not.toBeNull()
    // Option lists load lazily once the panel shows the fields.
    expect(wrapper.emitted('filters-open')).toHaveLength(1)
  })

  describe('en-US', () => {
    useEnglishLocale()

    it('renders toolbar chrome without Chinese leaks', () => {
      const wrapper = mount(InfraListToolbar, {
        props: {
          searchPlaceholder: 'Search certificates',
          fields: [{ key: 'status', label: 'Status', type: 'chip', options: [{ value: '', label: 'All' }, { value: 'error', label: 'Failed' }] }],
          values: { status: 'error' },
          showAgentSelect: false,
          showViewToggle: true,
          view: 'card'
        }
      })
      mounted.push(wrapper)
      expect(wrapper.text()).toContain('Status: Failed')
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    })
  })
})
