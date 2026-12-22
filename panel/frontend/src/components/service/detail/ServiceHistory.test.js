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
  expect(wrapper.find('details').exists()).toBe(false)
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
