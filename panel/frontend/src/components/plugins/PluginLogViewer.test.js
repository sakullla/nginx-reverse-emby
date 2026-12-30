// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginLogViewer from './PluginLogViewer.vue'
import { setPanelTimeZone } from '../../utils/panelDateTime.js'
import { selectOption } from '../../test/selectHelpers.js'
import { createNodePickerStub, enabledPickerChoices, pickStubNode } from '../../test/nodePickerStub.js'
import { chooseListMore, listMoreEntry, openFilterPanel } from './pluginTestHelpers.js'

// Nodes the server knows (NodePicker stub); the viewer limits picks to its scope.
const FLEET = [
  { id: 'edge-a', name: 'Edge A' },
  { id: 'edge-b', name: '' },
  { id: 'edge-c' },
  { id: 'edge-z' },
  { id: 'batch-old' },
  { id: 'ghost' },
  { id: '903d5dedb9b03336d0b37ce394a0e31b', name: 'zouter-hk' }
]
const NodePickerStub = createNodePickerStub(() => FLEET)

const mocks = vi.hoisted(() => ({ fetchPluginLogs: vi.fn(), copyText: vi.fn() }))
vi.mock('../../api/plugins', () => ({ fetchPluginLogs: mocks.fetchPluginLogs }))
vi.mock('../../utils/clipboard.js', () => ({ copyText: mocks.copyText }))

const searchInput = '[data-testid="filter-toolbar-search"]'

async function pickLevel(root, value) {
  await openFilterPanel(root)
  await selectOption(root, '[data-test="plugin-log-level-filter"]', value)
}

// Node filter: NodePicker (stubbed over the fleet) plus a control-plane toggle.
async function agentChoices(root) {
  await openFilterPanel(root)
  const choices = [
    { value: '', label: root.findComponent({ name: 'NodePicker' }).props('placeholder') },
    ...enabledPickerChoices(root, 'plugin-log-agent-option')
  ]
  const controlPlane = root.find('[data-test="plugin-log-control-plane"]')
  if (controlPlane.exists()) choices.push({ value: 'control-plane', label: '控制面' })
  return choices
}
async function pickAgent(root, id) {
  await openFilterPanel(root)
  if (id === 'control-plane') await root.get('[data-test="plugin-log-control-plane"]').setValue(true)
  else await pickStubNode(root, 'plugin-log-agent-option', id)
}
async function agentValue(root) {
  await openFilterPanel(root)
  const controlPlane = root.find('[data-test="plugin-log-control-plane"]')
  if (controlPlane.exists() && controlPlane.element.checked) return 'control-plane'
  return root.findComponent({ name: 'NodePicker' }).props('modelValue') || ''
}

describe('PluginLogViewer', () => {
  const wrappers = []
  const mountViewer = (props) => {
    const wrapper = mount(PluginLogViewer, { props, global: { stubs: { NodePicker: NodePickerStub } } })
    wrappers.push(wrapper)
    return wrapper
  }

  beforeEach(() => {
    mocks.fetchPluginLogs.mockReset()
    mocks.copyText.mockReset().mockResolvedValue({ ok: true })
    setPanelTimeZone('Asia/Shanghai')
  })
  afterEach(() => {
    while (wrappers.length) wrappers.pop().unmount()
    document.body.innerHTML = ''
    setPanelTimeZone('UTC')
    vi.useRealTimers()
  })

  it('filters and keeps the fifty newest host logs without credentials', async () => {
    mocks.fetchPluginLogs
      .mockResolvedValueOnce({
        entries: Array.from({ length: 52 }, (_, index) => ({
          agent_id: 'edge-a',
          level: index ? 'info' : 'warning',
          message: index ? `log-${index + 1}` : 'token=[REDACTED]',
          truncated: index === 0,
          created_at: `2026-08-01T00:${String(index).padStart(2, '0')}:00Z`
        })),
        next_cursor: 'cursor-2'
      })
      .mockResolvedValueOnce({ entries: [], next_cursor: '' })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: ['edge-a'] })
    await flushPromises()
    expect(wrapper.find('select').exists()).toBe(false)
    expect(mocks.fetchPluginLogs).toHaveBeenCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ agentID: '', limit: 50 }))
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(50)
    expect(wrapper.findAll('.plugin-log-list > li')[0].text()).toContain('log-52')
    expect(wrapper.text()).not.toContain('token=[REDACTED]')
    expect(wrapper.text()).not.toContain('plaintext-credential')
    const options = await agentChoices(wrapper)
    expect(options.some((option) => option.value === 'control-plane')).toBe(false)
    await pickAgent(wrapper, 'edge-a')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ agentID: 'edge-a', limit: 50 }))
  })

  it('resets the agent filter and batch ids when the instance changes', async () => {
    mocks.fetchPluginLogs
      .mockResolvedValueOnce({
        entries: [
          { agent_id: 'edge-a', level: 'info', message: 'from-a', created_at: '2026-08-02T00:00:00Z' },
          { agent_id: 'batch-old', level: 'info', message: 'old-batch', created_at: '2026-08-01T00:00:00Z' }
        ],
        next_cursor: ''
      })
      .mockResolvedValueOnce({
        entries: [{ agent_id: 'edge-a', level: 'info', message: 'filtered-a', created_at: '2026-08-02T00:00:00Z' }],
        next_cursor: ''
      })
    let resolveNext
    const next = new Promise((resolve) => { resolveNext = resolve })
    mocks.fetchPluginLogs.mockReturnValueOnce(next)

    const wrapper = mountViewer({
      pluginId: 'official.rpc',
      instanceId: 'rpc-a',
      agents: [{ id: 'edge-a', name: 'Edge A' }]
    })
    await flushPromises()
    expect((await agentChoices(wrapper)).some((option) => option.value === 'batch-old')).toBe(true)
    await pickAgent(wrapper, 'edge-a')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ agentID: 'edge-a', limit: 50 }))

    await wrapper.setProps({
      instanceId: 'rpc-b',
      agents: [{ id: 'edge-b', name: 'Edge B' }]
    })
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-b', expect.objectContaining({ agentID: '', limit: 50 }))
    expect(await agentValue(wrapper)).toBe('')
    let nextOptions = await agentChoices(wrapper)
    expect(nextOptions.map((option) => option.value)).toEqual(['', 'edge-b'])
    expect(nextOptions.some((option) => option.value === 'edge-a')).toBe(false)
    expect(nextOptions.some((option) => option.value === 'batch-old')).toBe(false)
    expect(wrapper.text()).not.toContain('from-a')
    expect(wrapper.text()).not.toContain('old-batch')
    expect(wrapper.text()).not.toContain('filtered-a')

    resolveNext({
      entries: [{ agent_id: 'edge-b', level: 'info', message: 'from-b', created_at: '2026-08-03T00:00:00Z' }],
      next_cursor: ''
    })
    await flushPromises()
    expect(await agentValue(wrapper)).toBe('')
    nextOptions = await agentChoices(wrapper)
    expect(nextOptions.map((option) => option.value)).toEqual(['', 'edge-b'])
    expect(wrapper.text()).toContain('from-b')
    expect(wrapper.get('li strong').text()).toBe('Edge B')
  })

  it('discards a deferred stale response after the selected instance changes', async () => {
    let resolveFirst
    const first = new Promise((resolve) => { resolveFirst = resolve })
    mocks.fetchPluginLogs.mockReturnValueOnce(first).mockResolvedValueOnce({ entries: [{ agent_id: 'edge-b', level: 'info', message: 'current', created_at: 'now' }], next_cursor: '' })
    const wrapper = mount(PluginLogViewer, { global: { stubs: { NodePicker: NodePickerStub } }, props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [] } })
    await wrapper.setProps({ instanceId: 'rpc-b' })
    await flushPromises()
    expect(wrapper.text()).toContain('current')
    resolveFirst({ entries: [{ agent_id: 'edge-a', level: 'error', message: 'stale', created_at: 'old' }], next_cursor: 'stale-cursor' })
    await flushPromises()
    expect(wrapper.text()).not.toContain('stale')
  })

  it('shows instance-related agent names plus this-batch ids without a default control-plane option', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'edge-a', level: 'info', message: 'hello', created_at: '2026-08-01T00:00:00Z' }],
      next_cursor: ''
    })
    const wrapper = mountViewer({
      pluginId: 'official.rpc',
      instanceId: 'rpc-a',
      agents: [
        { id: 'edge-a', name: 'Edge A' },
        { id: 'edge-b', name: '' },
        { id: 'edge-c' }
      ]
    })
    await flushPromises()
    const options = await agentChoices(wrapper)
    expect(options.map((option) => option.label)).toEqual(['全部节点', 'Edge A', 'edge-b', 'edge-c'])
    expect(options.map((option) => option.value)).toEqual(['', 'edge-a', 'edge-b', 'edge-c'])
    expect(options.some((option) => option.value === 'control-plane')).toBe(false)
    expect(wrapper.get('li strong').text()).toBe('Edge A')
    await pickAgent(wrapper, 'edge-a')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ agentID: 'edge-a', limit: 50 }))
  })

  it('falls back to the agent id when the name is missing', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'edge-z', level: 'info', message: 'solo', created_at: '2026-08-01T00:00:00Z' }],
      next_cursor: ''
    })
    const wrapper = mountViewer({
      pluginId: 'official.rpc',
      instanceId: 'rpc-a',
      agents: [{ id: 'edge-z' }]
    })
    await flushPromises()
    expect(wrapper.get('li strong').text()).toBe('edge-z')
    const options = await agentChoices(wrapper)
    expect(options.find((option) => option.value === 'edge-z')?.label).toBe('edge-z')
    expect(options.some((option) => option.value === 'control-plane')).toBe(false)
  })

  it('adds control-plane only when it is a target or appears in this batch', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({ entries: [], next_cursor: '' })
    const unrelated = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()
    expect((await agentChoices(unrelated)).some((option) => option.value === 'control-plane')).toBe(false)
    unrelated.unmount()

    const asTarget = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'control-plane' }] })
    await flushPromises()
    expect((await agentChoices(asTarget)).find((option) => option.value === 'control-plane')?.label).toBe('控制面')
  })

  it('lets the filter select control-plane logs by name and agent id', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'control-plane', level: 'info', message: 'http: Accept error', created_at: '2026-08-24T06:55:53Z' }],
      next_cursor: ''
    })
    const wrapper = mountViewer({
      pluginId: 'official.rpc',
      instanceId: 'rpc-a',
      agents: [{ id: '903d5dedb9b03336d0b37ce394a0e31b', name: 'zouter-hk' }]
    })
    await flushPromises()
    const options = await agentChoices(wrapper)
    expect(options.find((option) => option.value === '903d5dedb9b03336d0b37ce394a0e31b')?.label).toBe('zouter-hk')
    expect(options.find((option) => option.value === 'control-plane')?.label).toBe('控制面')
    expect(wrapper.get('li strong').text()).toBe('控制面')
    expect(wrapper.get('time').text()).toBe('2026/08/24 14:55:53')
    await pickAgent(wrapper, 'control-plane')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ agentID: 'control-plane', limit: 50 }))
  })

  it('re-renders host log stamps after /info applies NRE_TIMEZONE', async () => {
    setPanelTimeZone('UTC')
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'control-plane', level: 'info', message: '2026/08/24 06:55:53 http: Accept error', created_at: '2026-08-24T06:55:53Z' }],
      next_cursor: ''
    })
    const wrapper = mount(PluginLogViewer, {
      global: { stubs: { NodePicker: NodePickerStub } },
      props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [] }
    })
    await flushPromises()
    expect(wrapper.get('time').text()).toBe('2026/08/24 06:55:53')
    expect(wrapper.get('li > span').text()).toBe('http: Accept error')
    setPanelTimeZone('Asia/Shanghai')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('time').text()).toBe('2026/08/24 14:55:53')
    expect(wrapper.get('time').attributes('data-timezone')).toBe('Asia/Shanghai')
  })

  it('shows an explicit empty-body label when a log has no display message', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { agent_id: 'edge-a', level: 'info', message: '', created_at: '2026-08-03T00:00:00Z' },
        { agent_id: 'edge-a', level: 'warning', message: '   ', created_at: '2026-08-02T00:00:00Z' },
        { agent_id: 'edge-a', level: 'error', message: '2026/08/24 06:55:53 ', created_at: '2026-08-01T00:00:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = mount(PluginLogViewer, {
      global: { stubs: { NodePicker: NodePickerStub } },
      props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] }
    })
    await flushPromises()
    const rows = wrapper.findAll('.plugin-log-list > li')
    expect(rows).toHaveLength(3)
    expect(rows.map((row) => row.get('header + span').text())).toEqual(['无日志正文', '无日志正文', '无日志正文'])
    expect(rows[0].text()).toContain('info')
    expect(rows[0].get('strong').text()).toBe('Edge A')
    expect(wrapper.text()).not.toContain('暂无宿主持久化运行日志。')
  })

  it('keeps the empty-state copy when there are no host logs', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({ entries: [], next_cursor: '' })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a' }] })
    await flushPromises()
    expect(wrapper.text()).toContain('暂无宿主持久化运行日志。')
    expect(wrapper.find('li').exists()).toBe(false)
    expect((await agentChoices(wrapper)).some((option) => option.value === 'control-plane')).toBe(false)
  })

  it('filters loaded entries by level group without refetching', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { agent_id: 'edge-a', level: 'error', message: 'bootstrap failed', created_at: '2026-10-07T08:00:00Z' },
        { agent_id: 'edge-a', level: 'warn', message: 'retry scheduled', created_at: '2026-10-07T07:30:00Z' },
        { agent_id: 'edge-a', level: 'info', message: 'instance became ready', created_at: '2026-10-07T07:00:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()
    const callsBefore = mocks.fetchPluginLogs.mock.calls.length
    await pickLevel(wrapper, 'error')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('bootstrap failed')
    await pickLevel(wrapper, 'warning')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('retry scheduled')
    await pickLevel(wrapper, 'info')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('instance became ready')
    await pickLevel(wrapper, '')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(3)
    expect(mocks.fetchPluginLogs.mock.calls.length).toBe(callsBefore)
  })

  it('filters loaded entries by text across message and agent name', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { agent_id: 'edge-a', level: 'info', message: 'bootstrap failed', created_at: '2026-10-07T08:00:00Z' },
        { agent_id: 'edge-b', level: 'info', message: 'retry scheduled', created_at: '2026-10-07T07:30:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = mount(PluginLogViewer, {
      global: { stubs: { NodePicker: NodePickerStub } },
      props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }, { id: 'edge-b' }] }
    })
    await flushPromises()
    await wrapper.get(searchInput).setValue('edge a')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('bootstrap failed')
    await wrapper.get(searchInput).setValue('retry')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('retry scheduled')
    await wrapper.get(searchInput).setValue('no-such-text')
    expect(wrapper.find('.plugin-log-list').exists()).toBe(false)
    expect(wrapper.text()).toContain('没有匹配的日志条目')
  })

  it('reloads automatically while auto refresh is enabled and stops after it is turned off', async () => {
    vi.useFakeTimers()
    mocks.fetchPluginLogs.mockResolvedValue({ entries: [], next_cursor: '' })
    const wrapper = mount(PluginLogViewer, { global: { stubs: { NodePicker: NodePickerStub } }, props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [] } })
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(1)
    await chooseListMore(wrapper, 'item-auto')
    expect(wrapper.get('[data-test="plugin-log-auto-status"]').text()).toBe('自动刷新中')
    await vi.advanceTimersByTimeAsync(10000)
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(20000)
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(4)
    await chooseListMore(wrapper, 'item-auto')
    await vi.advanceTimersByTimeAsync(30000)
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(4)
  })

  it('stops auto refresh after consecutive load failures', async () => {
    vi.useFakeTimers()
    mocks.fetchPluginLogs.mockRejectedValue(new Error('log backend unreachable'))
    const wrapper = mount(PluginLogViewer, { global: { stubs: { NodePicker: NodePickerStub } }, props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [] } })
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(1)
    await chooseListMore(wrapper, 'item-auto')
    await vi.advanceTimersByTimeAsync(30000)
    await flushPromises()
    // Initial load + three failing polls turn the switch back off.
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(4)
    expect(wrapper.find('[data-test="plugin-log-auto-status"]').exists()).toBe(false)
    expect((await listMoreEntry(wrapper, 'item-auto')).getAttribute('aria-checked')).toBe('false')
    await vi.advanceTimersByTimeAsync(30000)
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(4)
    expect(wrapper.get('.plugin-log-viewer__error').attributes('role')).toBe('alert')
  })

  it('shows a sanitized error when loading fails', async () => {
    mocks.fetchPluginLogs.mockRejectedValue(new Error('log backend unreachable'))
    const wrapper = mount(PluginLogViewer, { global: { stubs: { NodePicker: NodePickerStub } }, props: { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [] } })
    await flushPromises()
    expect(wrapper.get('.plugin-log-viewer__error').attributes('role')).toBe('alert')
    expect(wrapper.text()).toContain('log backend unreachable')
  })

  it('loads older logs via next_cursor and resets cursor on agent or instance change', async () => {
    mocks.fetchPluginLogs
      .mockResolvedValueOnce({
        entries: [
          { id: 102, agent_id: 'edge-a', level: 'info', message: 'newest', created_at: '2026-08-03T00:00:00Z' },
          { id: 101, agent_id: 'edge-a', level: 'info', message: 'middle', created_at: '2026-08-02T00:00:00Z' }
        ],
        next_cursor: 'cursor-101'
      })
      .mockResolvedValueOnce({
        entries: [
          { id: 100, agent_id: 'edge-a', level: 'warning', message: 'older-entry', created_at: '2026-08-01T00:00:00Z' }
        ],
        next_cursor: ''
      })
      .mockResolvedValueOnce({
        entries: [
          { id: 201, agent_id: 'edge-a', level: 'info', message: 'filtered-latest', created_at: '2026-08-04T00:00:00Z' }
        ],
        next_cursor: 'cursor-201'
      })

    const wrapper = mountViewer({
      pluginId: 'official.rpc',
      instanceId: 'rpc-a',
      agents: [{ id: 'edge-a', name: 'Edge A' }]
    })
    await flushPromises()
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(2)
    expect(wrapper.find('[data-test="plugin-log-meta"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-log-load-more"]').exists()).toBe(true)

    await wrapper.get('[data-test="plugin-log-load-more"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenNthCalledWith(2, 'official.rpc', 'rpc-a', expect.objectContaining({
      agentID: '',
      cursor: 'cursor-101',
      limit: 50
    }))
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(3)
    expect(wrapper.text()).toContain('older-entry')
    expect(wrapper.find('[data-test="plugin-log-load-more"]').exists()).toBe(false)

    await pickAgent(wrapper, 'edge-a')
    await flushPromises()
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('filtered-latest')
    expect(wrapper.find('[data-test="plugin-log-load-more"]').exists()).toBe(true)
  })

  it('retries the failed cursor and keeps history until the reader returns to live logs', async () => {
    vi.useFakeTimers()
    const props = { pluginId: 'official.rpc', instanceId: 'rpc-a', agents: ['edge-a'] }
    const page = (id, cursor) => ({
      entries: [{ id, agent_id: 'edge-a', level: 'info', message: 'page-' + id }],
      next_cursor: cursor
    })
    mocks.fetchPluginLogs
      .mockResolvedValueOnce(page(3, 'before-3'))
      .mockResolvedValueOnce(page(2, 'before-2'))
      .mockRejectedValueOnce(new Error('older logs unavailable'))
      .mockResolvedValueOnce(page(1, ''))
      .mockResolvedValue(page(4, 'before-4'))
    const wrapper = mountViewer(props)
    await flushPromises()
    await chooseListMore(wrapper, 'item-auto')
    for (let i = 0; i < 2; i++) {
      await wrapper.get('[data-test="plugin-log-load-more"]').trigger('click')
      await flushPromises()
    }
    expect(wrapper.get('[data-test="plugin-log-older-error"]').text()).toContain('older logs unavailable')
    await wrapper.get('[data-test="plugin-log-retry-older"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ cursor: 'before-2' }))
    await vi.advanceTimersByTimeAsync(20000)
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(4)
    expect(wrapper.findAll('li > span').map(el => el.text())).toEqual(['page-3', 'page-2', 'page-1'])
    await wrapper.get('[data-test="plugin-log-latest"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('li > span').map(el => el.text())).toEqual(['page-4'])
    await vi.advanceTimersByTimeAsync(10000)
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(6)
  })

  it('copies the selected line with context and clears its manual fallback when the scope changes', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { id: 3, agent_id: 'edge-a', level: 'error', message: 'failed [dns] request', created_at: '2026-08-03T00:00:00Z' },
        { id: 2, agent_id: 'edge-b', level: 'info', message: 'other [dns]' }
      ]
    })
    mocks.copyText.mockResolvedValueOnce({ ok: false })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: FLEET })
    await flushPromises()
    await wrapper.get(searchInput).setValue('[DNS]')
    expect(wrapper.get('li mark').text()).toBe('[dns]')
    await wrapper.get('[data-test="plugin-log-copy-line"]').trigger('click')
    await flushPromises()
    const manual = wrapper.get('li textarea').element.value
    expect(manual).toContain('[error] [Edge A] failed [dns] request')
    expect(manual).not.toContain('other')
    expect(mocks.copyText).toHaveBeenCalledWith(manual)
    await wrapper.setProps({ instanceId: 'rpc-b' })
    await flushPromises()
    expect(wrapper.find('textarea').exists()).toBe(false)
  })

  it('does not misattribute the previous logs after a target change fails', async () => {
    mocks.fetchPluginLogs
      .mockResolvedValueOnce({ entries: [{ agent_id: 'edge-a', level: 'info', message: 'from node A' }], next_cursor: 'a' })
      .mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: ['edge-a', 'edge-b'] })
    await flushPromises()
    expect(wrapper.text()).toContain('from node A')
    await pickAgent(wrapper, 'edge-b')
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-log-error"]').text()).toContain('offline')
    expect(wrapper.text()).not.toContain('from node A')
    expect(wrapper.find('[data-test="plugin-log-load-more"]').exists()).toBe(false)
  })

  it('preserves existing entries when a manual refresh fails', async () => {
    mocks.fetchPluginLogs
      .mockResolvedValueOnce({
        entries: [{ id: 1, agent_id: 'edge-a', level: 'info', message: 'existing-log', created_at: '2026-08-03T00:00:00Z' }],
        next_cursor: ''
      })
      .mockRejectedValueOnce(new Error('temporary refresh timeout'))

    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()
    expect(wrapper.text()).toContain('existing-log')

    await chooseListMore(wrapper, 'item-refresh')
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-log-error"]').text()).toContain('temporary refresh timeout')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('existing-log')
  })

  it('clears active filters and copies visible logs to clipboard', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { id: 1, agent_id: 'edge-a', level: 'error', message: 'boom error', created_at: '2026-08-03T00:00:00Z' },
        { id: 2, agent_id: 'edge-a', level: 'info', message: 'normal info', created_at: '2026-08-02T00:00:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()

    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    await pickLevel(wrapper, 'error')
    await wrapper.get(searchInput).setValue('boom')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.get('[data-testid="filter-chip-level"]').text()).toContain('级别：错误')
    expect(wrapper.get('[data-test="plugin-log-meta"]').text()).toContain('匹配 1 / 2 条')

    await chooseListMore(wrapper, 'item-copy')
    await flushPromises()
    expect(mocks.copyText).toHaveBeenCalledTimes(1)
    expect(mocks.copyText.mock.calls[0][0]).toContain('boom error')
    expect(mocks.copyText.mock.calls[0][0]).not.toContain('normal info')

    await openFilterPanel(wrapper)
    await wrapper.get('[data-testid="filter-toolbar-clear"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(2)
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(wrapper.get(searchInput).element.value).toBe('')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
  })

  it('does not leave load-more stuck when auto-refresh ticks while load-more is in flight', async () => {
    vi.useFakeTimers()
    let resolveLoadMore
    const pendingMore = new Promise((resolve) => { resolveLoadMore = resolve })
    mocks.fetchPluginLogs
      .mockResolvedValueOnce({
        entries: [{ id: 10, agent_id: 'edge-a', level: 'info', message: 'page-1', created_at: '2026-08-03T00:00:00Z' }],
        next_cursor: 'cursor-10'
      })
      .mockReturnValueOnce(pendingMore)
      .mockResolvedValueOnce({
        entries: [{ id: 8, agent_id: 'edge-a', level: 'info', message: 'page-3', created_at: '2026-08-01T00:00:00Z' }],
        next_cursor: ''
      })

    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()
    await chooseListMore(wrapper, 'item-auto')

    await wrapper.get('[data-test="plugin-log-load-more"]').trigger('click')
    expect(wrapper.get('[data-test="plugin-log-load-more"]').attributes('disabled')).toBeDefined()

    // Auto-refresh interval fires while loadMore is still pending; it must skip instead of stranding loadingMore.
    await vi.advanceTimersByTimeAsync(10000)
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(2)

    resolveLoadMore({
      entries: [{ id: 9, agent_id: 'edge-a', level: 'info', message: 'page-2', created_at: '2026-08-02T00:00:00Z' }],
      next_cursor: 'cursor-9'
    })
    await flushPromises()
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(2)
    expect(wrapper.get('[data-test="plugin-log-load-more"]').attributes('disabled')).toBeUndefined()

    await wrapper.get('[data-test="plugin-log-load-more"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(3)
    expect(wrapper.text()).toContain('page-3')
  })

  it('keeps only search, filter and more in the toolbar and names a single node in hidden text', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ id: 1, agent_id: 'edge-a', level: 'info', message: 'ready', created_at: '2026-08-01T00:00:00Z' }],
      next_cursor: ''
    })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()
    const buttons = wrapper.get('[data-testid="filter-toolbar"]').findAll('button').map((button) => button.attributes('data-testid'))
    expect(buttons).toEqual(['filter-toolbar-trigger', 'list-more-trigger'])
    expect(wrapper.find('[data-test="plugin-log-meta"]').exists()).toBe(false)
    expect(wrapper.get('li strong').classes()).toContain('visually-hidden')

    await pickAgent(wrapper, 'edge-a')
    await flushPromises()
    expect(wrapper.get('[data-testid="filter-chip-agent"]').text()).toContain('节点：Edge A')
    await wrapper.get('[data-testid="filter-chip-agent"] button').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.rpc', 'rpc-a', expect.objectContaining({ agentID: '' }))
  })

  it('normalizes log levels onto data-level-group for consistent visual stripes', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { id: 5, agent_id: 'edge-a', level: 'ERROR', message: 'upper error', created_at: '2026-08-05T00:00:00Z' },
        { id: 4, agent_id: 'edge-a', level: 'panic', message: 'panic crash', created_at: '2026-08-04T00:00:00Z' },
        { id: 3, agent_id: 'edge-a', level: 'WARN', message: 'upper warn', created_at: '2026-08-03T00:00:00Z' },
        { id: 2, agent_id: 'edge-a', level: 'INFO', message: 'upper info', created_at: '2026-08-02T00:00:00Z' },
        { id: 1, agent_id: 'edge-a', level: 'DEBUG', message: 'upper debug', created_at: '2026-08-01T00:00:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()
    const groups = wrapper.findAll('.plugin-log-list > li').map((row) => row.attributes('data-level-group'))
    expect(groups).toEqual(['error', 'error', 'warning', 'info', 'debug'])
  })

  it('offers quick error/warning count pills and an inline search clear button', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { id: 3, agent_id: 'edge-a', level: 'error', message: 'boom error', created_at: '2026-08-03T00:00:00Z' },
        { id: 2, agent_id: 'edge-a', level: 'warn', message: 'slow warn', created_at: '2026-08-02T00:00:00Z' },
        { id: 1, agent_id: 'edge-a', level: 'info', message: 'healthy info', created_at: '2026-08-01T00:00:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = mountViewer({ pluginId: 'official.rpc', instanceId: 'rpc-a', agents: [{ id: 'edge-a', name: 'Edge A' }] })
    await flushPromises()

    await wrapper.get('[data-test="plugin-log-quick-error"]').trigger('click')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    expect(wrapper.text()).toContain('boom error')

    await wrapper.get('[data-test="plugin-log-quick-error"]').trigger('click')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(3)

    await wrapper.get(searchInput).setValue('warn')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(1)
    await wrapper.get('[data-testid="filter-toolbar-search-clear"]').trigger('click')
    expect(wrapper.findAll('.plugin-log-list > li')).toHaveLength(3)
  })
})
