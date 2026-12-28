// @vitest-environment jsdom

import { mount, flushPromises } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { afterEach, expect, it, vi } from 'vitest'
import { fetchServiceHistory, restoreService } from '../../../api'
import ServiceHistory from './ServiceHistory.vue'

vi.mock('../../../api', () => ({ fetchServiceHistory: vi.fn(), restoreService: vi.fn() }))
let wrapper
let client

async function start(canRestore) {
  client = new QueryClient()
  fetchServiceHistory.mockResolvedValue({ current_version: 'B', can_restore: canRestore, items: [
    { version: 'B', config: { name: 'old' }, status: 'pending' },
    { version: 'A', config: { name: 'prior' }, status: 'saved', restorable: true }
  ] })
  wrapper = mount(ServiceHistory, {
    attachTo: document.body, props: { service: { id: 7, version: 'B', enabled: true } },
    global: { plugins: [[VueQueryPlugin, { queryClient: client }]] }
  })
  await flushPromises()
}

afterEach(() => {
  wrapper?.unmount()
  client?.clear()
  document.body.innerHTML = ''
  vi.resetAllMocks()
})

it('does not show recovery controls without restore access', async () => {
  await start(false)
  expect(wrapper.find('[data-testid="preview-restore"]').exists()).toBe(false)
  expect(wrapper.find('[data-testid="preview-unpublish"]').exists()).toBe(false)
  expect(wrapper.find('[aria-expanded]').exists()).toBe(false)
  expect(wrapper.find('details').exists()).toBe(false)
})

it('distinguishes pausing from restoring and submits only the explicitly previewed pause', async () => {
  await start(true)
  restoreService.mockResolvedValueOnce({ valid: true, plan_token: 'pause', impact: { before: { enabled: true }, after: { enabled: false } } })
  restoreService.mockResolvedValueOnce({ service: { version: 'C' } })
  await wrapper.get('[data-testid="preview-unpublish"]').trigger('click')
  await flushPromises()
  const confirm = document.querySelector('[data-testid="apply-restore"]')
  expect(confirm.textContent).toMatch(/暂停|pause/i)
  expect(restoreService).toHaveBeenCalledWith(7, 'unpublished', { version: 'B', preview: true })
  confirm.click()
  confirm.click()
  await flushPromises()
  expect(restoreService).toHaveBeenCalledTimes(2)
  expect(restoreService).toHaveBeenLastCalledWith(7, 'unpublished', expect.objectContaining({ version: 'B', planToken: 'pause' }))
  expect(wrapper.emitted('refresh')).toHaveLength(1)
  expect(wrapper.get('[role=status]').text()).toMatch(/暂停|pause/i)
})

it('keeps a late preview disabled if the service changed while it was loading', async () => {
  await start(true)
  let respond
  restoreService.mockReturnValueOnce(new Promise(resolve => { respond = resolve }))
  await wrapper.get('[data-testid="preview-restore"]').trigger('click')
  await wrapper.setProps({ service: { id: 7, enabled: true, version: 'C' } })
  respond({ valid: true, plan_token: 'obsolete' })
  await flushPromises()
  const confirm = document.querySelector('[data-testid="apply-restore"]')
  expect(confirm.disabled).toBe(true)
  expect(document.querySelector('[role=alert]').textContent).toMatch(/变化|changed/i)
  confirm.click()
  expect(restoreService).toHaveBeenCalledTimes(1)
})

it('compares on demand without requesting a restore preview or changing the current version', async () => {
  await start(true)
  const compare = wrapper.get('[data-testid="history-compare"][aria-expanded=false]')
  expect(wrapper.find('[data-testid="service-impact"]').exists()).toBe(false)
  await compare.trigger('click')
  expect(wrapper.get('[data-testid="service-impact"]').text()).toContain('prior')
  await compare.trigger('click')
  expect(wrapper.find('[data-testid="service-impact"]').exists()).toBe(false)
  expect(restoreService).not.toHaveBeenCalled()
})

it.each(['preview', 'submit'])('explains a listen port conflict at %s without echoing server details', async stage => {
  await start(true)
  const fields = [{ field: 'entry.listen_port', message: 'not for display: unsafe-value' }]
  if (stage === 'preview') restoreService.mockResolvedValueOnce({ valid: false, errors: fields })
  else restoreService.mockResolvedValueOnce({ valid: true, plan_token: 'accepted' }).mockRejectedValueOnce({ status: 409, fields })
  await wrapper.get('[data-testid="preview-restore"]').trigger('click')
  await flushPromises()
  const apply = document.querySelector('[data-testid="apply-restore"]')
  if (stage === 'submit') {
    apply.click()
    await flushPromises()
  }
  expect(document.body.textContent).toMatch(/监听端口|listen port/i)
  expect(document.body.textContent).not.toContain('unsafe-value')
  expect(apply.disabled).toBe(true)
  expect(wrapper.emitted('refresh')).toBeUndefined()
})

it('previews first, binds the restore to the displayed plan and blocks a stale retry', async () => {
  await start(true)
  restoreService.mockResolvedValueOnce({ valid: true, plan_token: 'token', impact: { before: { name: 'old' }, after: { name: 'prior' } } })
  await wrapper.get('[data-testid="preview-restore"]').trigger('click')
  await flushPromises()
  expect(restoreService).toHaveBeenCalledWith(7, 'A', { preview: true, version: 'B' })
  restoreService.mockRejectedValueOnce({ status: 409 })
  document.querySelector('[data-testid="apply-restore"]').click()
  await flushPromises()
  expect(restoreService).toHaveBeenLastCalledWith(7, 'A', expect.objectContaining({ version: 'B', planToken: 'token' }))
  expect(document.querySelector('[data-testid="apply-restore"]').disabled).toBe(true)
  expect(wrapper.emitted('refresh')).toBeUndefined()
})

it('keeps ids folded but shows a node that failed to apply the version', async () => {
  client = new QueryClient()
  fetchServiceHistory.mockResolvedValue({ current_version: 'B', can_restore: true, items: [
    { version: 'B', status: 'failed', operation_id: 'op-9', nodes: [{ agent_id: 'n1', state: 'applied', revision: 4 }, { agent_id: 'n2', state: 'failed', revision: 4 }] }
  ] })
  wrapper = mount(ServiceHistory, {
    attachTo: document.body, props: { service: { id: 7, version: 'B', enabled: true } },
    global: { plugins: [[VueQueryPlugin, { queryClient: client }]] }
  })
  await flushPromises()
  const issues = wrapper.findAll('[data-testid="history-node-issue"]')
  expect(issues).toHaveLength(1)
  expect(issues[0].text()).toContain('n2')
  expect(wrapper.text()).not.toContain('op-9')
  await wrapper.get('[data-testid="history-tech-toggle"]').trigger('click')
  const tech = wrapper.get('[data-testid="history-tech"]').text()
  for (const value of ['B', 'n1', 'r4', 'op-9']) expect(tech).toContain(value)
})
