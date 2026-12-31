import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import ResourceImpactDialog from './ResourceImpactDialog.vue'
import CertificateReferences from './CertificateReferences.vue'
import LazyServiceRefs from './LazyServiceRefs.vue'
import RelayTable from '../relay/RelayTable.vue'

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
  it.each(['relay', 'egress'])('keeps %s deletion blocked through malformed raw pages until the server explicitly reports zero', async kind => {
    const { api: client } = await import('../../api/client.js')
    const { fetchServicesPage } = await import('../../api/services.js')
    const get = vi.spyOn(client, 'get')
    try {
      for (const data of [{ ok: true }, { services: [], total: null }, { services: [], total: -1 }, { services: [], total: 0 }]) {
        get.mockResolvedValueOnce({ data })
      }
      api.fetchServicesPage.mockImplementation(fetchServicesPage)
      const wrapper = review([{ id: 6, name: 'Restricted' }], { kind })
      await flushPromises()
      for (let attempt = 0; attempt < 3; attempt++) {
        expect(confirm().disabled).toBe(true)
        expect(dialog().textContent).toContain('无法确认完整的服务依赖')
        expect(dialog().textContent).not.toContain('未发现可见服务引用')
        confirm().click()
        expect(wrapper.emitted('confirm')).toBeUndefined()
        dialog().querySelector('.lazy-service-refs__retry').click()
        await flushPromises()
      }
      const key = kind === 'relay' ? 'relay_listener_id' : 'egress_profile_id'
      expect(get).toHaveBeenCalledTimes(4)
      expect(get).toHaveBeenLastCalledWith('/services', { params: expect.objectContaining({ [key]: '6' }) })
      expect(confirm().disabled).toBe(false)
      confirm().click()
      expect(wrapper.emitted('confirm')).toHaveLength(1)
    } finally {
      get.mockRestore()
    }
  })

  it('queries only expanded rows, identifies same-name services by ID and continues beyond the first page', async () => {
    const services = Array.from({ length: 21 }, (_, index) => ({
      id: index + 1, name: index < 2 ? 'Edge' : 'App ' + (index + 1),
      routing: { relay_layers: index === 20 ? [[9]] : [[5], [9, 12], [9]] }
    }))
    api.fetchServicesPage.mockImplementation(({ page, pageSize }) => ({
      items: services.slice((page - 1) * pageSize, page * pageSize), total: services.length
    }))
    const wrapper = render(LazyServiceRefs, { relayListenerId: 9, count: 21 })
    expect(api.fetchServicesPage).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="lazy-service-refs-toggle"]').trigger('click')
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledWith({ relayListenerId: '9', page: 1, pageSize: 20, sort: 'name' }, { requireComplete: true })
    const links = () => wrapper.findAll('[data-testid="service-ref-link"]')
    expect(links()[0].text()).toContain('Edge#1')
    expect(links()[1].text()).toContain('Edge#2')
    expect(links()[1].text()).toContain('第 2 跳 · 第 3 跳')
    await wrapper.get('[data-testid="service-ref-overflow"]').trigger('click')
    expect(links()).toHaveLength(20)
    expect(document.activeElement).toBe(links()[3].element)
    await wrapper.get('[data-testid="service-refs-next"]').trigger('click')
    await flushPromises()
    expect(links()).toHaveLength(1)
    expect(links()[0].attributes('href')).toBe('/services/21')
    expect(links()[0].text()).toContain('第 1 跳')
    expect(api.fetchServicesPage).toHaveBeenLastCalledWith(expect.objectContaining({ relayListenerId: '9', page: 2 }), { requireComplete: true })
    await wrapper.get('[data-testid="service-refs-prev"]').trigger('click')
    await flushPromises()
    expect(links()[0].attributes('href')).toBe('/services/1')
  })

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

  it('does not issue an unfiltered lookup on a missing or malformed ID', async () => {
    review([{ id: 'bad-id', name: 'broken' }])
    await flushPromises()
    expect(api.fetchServicesPage).not.toHaveBeenCalled()
    expect(confirm().disabled).toBe(true)
    expect(dialog().textContent).toContain('引用加载失败')
  })

  it('uses the server visibility boundary for a managed listener whose owner is hidden', async () => {
    const listener = { id: 4, enabled: true, name: 'Shared', managed_by_service: true, related_services_count: 0 }
    const table = render(RelayTable, { listeners: [listener] })
    const row = table.get('[data-testid="relay-row"]')
    expect(row.text()).toContain('无权查看所属服务')
    expect(row.find('[role="switch"]').exists()).toBe(false)
    await row.trigger('click')
    expect(table.emitted('edit')).toBeUndefined()
    expect(table.findComponent({ name: 'BaseActionMenu' }).props('items').map(action => action.id)).toEqual(['traffic'])
    review([listener])
    expect(confirm().disabled).toBe(true)
    expect(api.fetchServicesPage).not.toHaveBeenCalled()
  })

  it('removes the missing-dependencies warning when the certificate retry resolves the affected set', async () => {
    const cert = { id: 15, agent_id: 'edge', domain: 'test.example' }
    api.fetchCertificatesPage.mockResolvedValueOnce({ items: [{ ...cert, related_services_count: 0 }], total: 1 })
    review([cert], { kind: 'cert', requireUnused: false })
    expect(dialog().textContent).toContain('无法确认完整的服务依赖')
    dialog().querySelector('[data-testid="certificate-impact-retry"]').click()
    await flushPromises()
    expect(dialog().textContent).toContain('未发现可见服务引用')
    expect(dialog().textContent).not.toContain('无法确认完整的服务依赖')
  })

  it('does not offer a non-working certificate retry when the ID was withheld', async () => {
    const wrapper = render(CertificateReferences, { cert: { domain: 'hidden.example' } })
    expect(wrapper.text()).toContain('未获取')
    expect(wrapper.find('button').exists()).toBe(false)
    expect(api.fetchCertificatesPage).not.toHaveBeenCalled()
  })

  it('keeps omitted counts unknown, retries only the requested certificate and rejects the wrong node', async () => {
    const cert = { id: 11, agent_id: 'edge', domain: 'web.example', used_by_services: [] }
    api.fetchCertificatesPage.mockResolvedValueOnce({ items: [{ ...cert, agent_id: 'other', related_services_count: 0 }], total: 1 })
      .mockResolvedValueOnce({ items: [{ ...cert, related_services_count: 1, used_by_services: [{ id: 7, name: 'Web' }] }], total: 1 })
    const wrapper = render(CertificateReferences, { cert })
    const retry = () => wrapper.get('[data-testid="certificate-impact-retry"]').trigger('click')
    expect(wrapper.text()).toContain('未获取')
    await retry()
    await flushPromises()
    expect(api.fetchCertificatesPage).toHaveBeenCalledWith({ agentId: 'edge', q: '#id=11', page: 1, pageSize: 1 })
    expect(wrapper.text()).toContain('引用加载失败')
    await retry()
    await flushPromises()
    expect(wrapper.get('[data-testid="service-ref-link"]').attributes('href')).toBe('/services/7')
    expect(wrapper.text()).toContain('1 个关联服务')
    expect(api.fetchServicesPage).not.toHaveBeenCalled()
  })
})
