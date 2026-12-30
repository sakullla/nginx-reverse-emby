import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import TrafficBreakdownTable from './TrafficBreakdownTable.vue'

function services(count) {
  return Array.from({ length: count }, (_, index) => ({
    scope_type: 'service',
    scope_id: String(index + 1),
    label: 'Media ' + (index + 1),
    accounted_bytes: 100,
    rx_bytes: index,
    tx_bytes: 100 - index
  }))
}

describe('TrafficBreakdownTable', () => {
  it('keeps unfiltered shares, opens the requested row and recovers when data shrinks', async () => {
    const rows = services(25)
    const wrapper = mount(TrafficBreakdownTable, { props: { rows, clickable: true } })
    const first = () => wrapper.get('.traffic-breakdown__row')
    await wrapper.get('[data-testid="breakdown-sort-rx_bytes"]').trigger('click')
    expect(first().text()).toContain('Media 25')
    await wrapper.get('[data-testid="breakdown-next-page"]').trigger('click')
    expect(first().text()).toContain('Media 15')

    const search = wrapper.get('input[type=search]')
    await search.setValue('#id=2')
    expect(wrapper.findAll('.traffic-breakdown__row')).toHaveLength(1)
    expect(first().get('.traffic-breakdown__percent').text()).toBe('4%')
    await first().trigger('keydown.enter')
    expect(wrapper.emitted('click-row')).toEqual([[rows[1]]])
    await search.setValue('no such item')
    expect(wrapper.find('.traffic-breakdown__row').exists()).toBe(false)
    await search.setValue('')
    await wrapper.get('[data-testid="breakdown-next-page"]').trigger('click')
    await wrapper.setProps({ rows: rows.slice(0, 5) })
    expect(first().text()).toContain('Media 5')
    await wrapper.get('[data-testid="breakdown-sort-rx_bytes"]').trigger('click')
    expect(first().text()).toContain('Media 1')
    wrapper.unmount()
  })

  it('does not double-count the host or display missing counters as zero', async () => {
    const tabs = [
      { id: 'service', label: 'Services', rows: services(15) },
      { id: 'host', label: 'Host', rows: [
        { scope_type: 'host_total', accounted_bytes: 200, rx_bytes: 80, tx_bytes: 120 },
        { scope_type: 'host_interface', scope_id: 'eth0', accounted_bytes: 50, rx_bytes: 0, tx_bytes: null }
      ] }
    ]
    const wrapper = mount(TrafficBreakdownTable, { props: { tabs } })
    await wrapper.get('input[type=search]').setValue('media')
    await wrapper.findAll('.traffic-breakdown__tab')[1].trigger('click')
    expect(wrapper.findAll('.traffic-breakdown__percent').map(el => el.text())).toEqual(['100%', '25%'])
    const iface = wrapper.findAll('.traffic-breakdown__row')[1]
    expect(iface.findAll('.traffic-breakdown__io-value').map(el => el.text())).toEqual(['0 B', '—'])
    await wrapper.setProps({ tabs: [tabs[0]] })
    expect(wrapper.get('input[type=search]').element.value).toBe('')
    expect(wrapper.get('.traffic-breakdown__row').text()).toContain('Media 1')
    wrapper.unmount()
  })
})
