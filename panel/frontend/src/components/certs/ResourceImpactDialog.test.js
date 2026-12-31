import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import ResourceImpactDialog from './ResourceImpactDialog.vue'

const api = vi.hoisted(() => ({
  fetchServicesPage: vi.fn(),
  fetchCertificatesPage: vi.fn()
}))
vi.mock('../../api', () => api)

const wrappers = []
let queryClient
beforeEach(() => {
  vi.resetAllMocks()
  queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
})
afterEach(() => {
  while (wrappers.length) wrappers.pop().unmount()
  queryClient.clear()
  document.body.innerHTML = ''
})

function render(component, props) {
  const wrapper = mount(component, {
    props,
    attachTo: document.body,
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' }
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

const confirm = () => document.querySelector('.delete-dialog__btn--confirm')
const dialog = () => document.querySelector('[role="alertdialog"]')
const review = (items, options = {}) => render(ResourceImpactDialog, {
  items, show: true, kind: 'relay', requireUnused: true, message: 'Check', ...options
})

describe('Resource impact and permission boundaries', () => {
  it('blocks an unverified deletion, retries a failed aggregate and keeps the block for an existing service', async () => {
    api.fetchServicesPage.mockRejectedValueOnce(new Error('forbidden'))
      .mockResolvedValueOnce({ total: 1, items: [{ id: 7, name: 'Media' }] })
    const wrapper = review([{ id: 1, name: 'Relay' }, { id: 2, name: 'Relay' }])
    expect(confirm().disabled).toBe(true)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(api.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ relayListenerIds: ['1', '2'] }), { requireComplete: true })
    expect(dialog().textContent).not.toContain('未发现可见服务引用')
    dialog().querySelector('.lazy-service-refs__retry').click()
    await flushPromises()
    expect(dialog().querySelector('[data-testid="service-ref-link"]').getAttribute('href')).toBe('/services/7')
    expect(dialog().querySelector('[data-testid="impact-in-use"]')).toBeTruthy()
    expect(confirm().disabled).toBe(true)
    confirm().click()
    expect(wrapper.emitted('confirm')).toBeUndefined()
  })

  it('never lets a cached zero authorize the next deletion while it is refreshing', async () => {
    let finish
    api.fetchServicesPage.mockResolvedValueOnce({ total: 0, items: [] })
      .mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = review([{ id: 14, name: 'West' }], { kind: 'egress' })
    await flushPromises()
    expect(confirm().disabled).toBe(false)
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect(confirm().disabled).toBe(true)
    expect(dialog().textContent).not.toContain('未发现可见服务引用')
    finish({ total: 1, items: [{ id: 9, name: 'Live' }] })
    await flushPromises()
    expect(confirm().disabled).toBe(true)
    expect(dialog().textContent).toContain('Live')
    expect(api.fetchServicesPage).toHaveBeenLastCalledWith(expect.objectContaining({ egressProfileId: '14' }), { requireComplete: true })
  })
})
