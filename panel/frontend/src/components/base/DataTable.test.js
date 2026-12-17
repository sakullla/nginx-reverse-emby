import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import DataTable from './DataTable.vue'

const columns = [
  { key: 'name', label: '名称', sortable: true },
  { key: 'port', label: '端口', sortable: true, align: 'end' },
  { key: 'node', label: '节点' },
]
const rows = [
  { id: 1, name: 'Jellyfin', port: 8096, node: 'edge-1' },
  { id: 2, name: 'Emby', port: 443, node: 'local' },
  { id: 3, name: 'Minecraft', port: 25565, node: '' },
]

const names = (wrapper) => wrapper.findAll('tbody tr').map((tr) => tr.find('td[data-label="名称"]').text())

describe('DataTable', () => {
  it('sorts by a column with aria-sort cycling ascending → descending → none', async () => {
    const wrapper = mount(DataTable, { props: { columns, rows } })
    const th = () => wrapper.findAll('th').find((cell) => cell.text().includes('端口'))
    expect(th().attributes('aria-sort')).toBe('none')
    expect(wrapper.findAll('th').find((cell) => cell.text().includes('节点')).attributes('aria-sort')).toBeUndefined()

    await wrapper.get('[data-sort-key="port"]').trigger('click')
    expect(th().attributes('aria-sort')).toBe('ascending')
    expect(names(wrapper)).toEqual(['Emby', 'Jellyfin', 'Minecraft'])

    await wrapper.get('[data-sort-key="port"]').trigger('click')
    expect(th().attributes('aria-sort')).toBe('descending')
    expect(names(wrapper)).toEqual(['Minecraft', 'Jellyfin', 'Emby'])

    await wrapper.get('[data-sort-key="port"]').trigger('click')
    expect(th().attributes('aria-sort')).toBe('none')
    expect(names(wrapper)).toEqual(['Jellyfin', 'Emby', 'Minecraft'])
    expect(wrapper.emitted('update:sort').map(([value]) => value)).toEqual([
      { key: 'port', dir: 'asc' }, { key: 'port', dir: 'desc' }, null,
    ])
  })

  it('leaves ordering to the caller in manual sort mode', async () => {
    const wrapper = mount(DataTable, { props: { columns, rows, manualSort: true, sort: { key: 'name', dir: 'asc' } } })
    expect(names(wrapper)).toEqual(['Jellyfin', 'Emby', 'Minecraft'])
    await wrapper.get('[data-sort-key="name"]').trigger('click')
    expect(wrapper.emitted('update:sort')[0]).toEqual([{ key: 'name', dir: 'desc' }])
  })

  it('selects rows with labelled checkboxes and a tri-state select-all', async () => {
    const wrapper = mount(DataTable, {
      props: { columns, rows, selectable: true, selected: [2], 'onUpdate:selected': (value) => wrapper.setProps({ selected: value }) },
    })
    await flushPromises()
    const selectAll = wrapper.get('thead input[type="checkbox"]')
    expect(selectAll.attributes('aria-label')).toBe('全选')
    expect(selectAll.element.indeterminate).toBe(true)
    expect(wrapper.get('[data-row-key="2"]').classes()).toContain('data-table__row--selected')
    expect(wrapper.get('[data-row-key="1"] input').attributes('aria-label')).toBe('选择 Jellyfin')

    await selectAll.trigger('change')
    expect(wrapper.emitted('update:selected').at(-1)).toEqual([[2, 1, 3]])
    expect(selectAll.element.indeterminate).toBe(false)

    await selectAll.trigger('change')
    expect(wrapper.emitted('update:selected').at(-1)).toEqual([[]])

    await wrapper.get('[data-row-key="3"] input').trigger('change')
    expect(wrapper.emitted('update:selected').at(-1)).toEqual([[3]])
  })

  it('emits row clicks except from interactive cells and shows the empty state', async () => {
    const wrapper = mount(DataTable, {
      props: { columns, rows, rowClickable: true, selectable: true },
      slots: { 'cell-node': '<button type="button" class="node-link">go</button>' },
    })
    await wrapper.get('[data-row-key="1"] td[data-label="名称"]').trigger('click')
    expect(wrapper.emitted('row-click')[0][0].id).toBe(1)
    await wrapper.get('[data-row-key="1"] .node-link').trigger('click')
    expect(wrapper.emitted('row-click')).toHaveLength(1)

    const empty = mount(DataTable, { props: { columns, rows: [] } })
    expect(empty.get('.data-table__empty').text()).toBe('暂无数据')
  })
})
