// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import SettingsNetworkEgress from './SettingsNetworkEgress.vue'
import EgressProfileForm from '../egress/EgressProfileForm.vue'
import { getSelectOptions, selectOption } from '../../test/selectHelpers'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

// fetchAllServices holds each test's services; the page reads them only
// through one filtered /services?egress_profile_id= page per opened row.
const apiMocks = vi.hoisted(() => ({
  fetchAllServices: vi.fn(),
  fetchServicesPage: vi.fn()
}))

vi.mock('../../api', () => ({
  fetchServicesPage: apiMocks.fetchServicesPage,
  fetchAllServices: () => { throw new Error('egress must not load every service') }
}))

function serveServicesPage() {
  apiMocks.fetchServicesPage.mockImplementation(async (params = {}) => {
    const all = (await apiMocks.fetchAllServices()) || []
    const items = all.filter((svc) => String(svc?.routing?.egress_profile_id ?? svc?.egress_profile_id) === String(params.egressProfileId))
    return { items, total: items.length, page: 1, page_size: params.pageSize || 20 }
  })
}

async function openServiceRefs(wrapper) {
  await wrapper.get('[data-testid="lazy-service-refs-toggle"]').trigger('click')
  await flushPromises()
}

const egressState = vi.hoisted(() => ({
  data: null,
  isLoading: null,
  isError: null,
  error: null,
  isFetching: null,
  refetch: vi.fn(),
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  deleteMutate: vi.fn()
}))

vi.mock('../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: egressState.data,
    isLoading: egressState.isLoading,
    isError: egressState.isError,
    error: egressState.error,
    isFetching: egressState.isFetching,
    refetch: egressState.refetch
  }),
  useCreateEgressProfile: () => ({
    isPending: ref(false),
    mutateAsync: egressState.createMutateAsync
  }),
  useUpdateEgressProfile: () => ({
    isPending: ref(false),
    mutateAsync: egressState.updateMutateAsync
  }),
  useDeleteEgressProfile: () => ({
    isPending: ref(false),
    mutate: egressState.deleteMutate
  })
}))

const mountedWrappers = []
const queryClients = []

function mountEgress({ withQuery = false, stubActionMenu = false } = {}) {
  document.body.innerHTML = '<div id="app"></div>'
  const plugins = []
  if (withQuery) {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } }
    })
    queryClients.push(queryClient)
    plugins.push([VueQueryPlugin, { queryClient }])
  }
  const wrapper = mount(SettingsNetworkEgress, {
    attachTo: document.getElementById('app'),
    global: {
      plugins,
      stubs: {
        // BaseActionMenu (design-system component) carries a zh trigger title that the
        // runtime phrase dictionary translates; en-US checks stub it to cover this area's strings.
        ...(stubActionMenu ? { BaseActionMenu: { props: ['items'], template: '<button type="button" aria-label="More actions" />' } } : {}),
        EgressProfileForm: true,
        RouterLink: {
          props: ['to'],
          template: '<a :href="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>'
        }
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  document.body.innerHTML = ''
})

describe('SettingsNetworkEgress', () => {
  beforeEach(() => {
    egressState.data = ref([])
    egressState.isLoading = ref(false)
    egressState.isError = ref(false)
    egressState.error = ref(null)
    egressState.isFetching = ref(false)
    egressState.refetch.mockReset()
    egressState.createMutateAsync.mockReset()
    egressState.updateMutateAsync.mockReset()
    egressState.deleteMutate.mockReset()
    apiMocks.fetchAllServices.mockReset()
    apiMocks.fetchAllServices.mockResolvedValue([])
    serveServicesPage()
  })

  it('does not mount a duplicate OperationStatusList', () => {
    const wrapper = mountEgress()
    expect(wrapper.find('.operation-status-list').exists()).toBe(false)
  })

  it('shows SkeletonList while loading', () => {
    egressState.isLoading.value = true
    const wrapper = mountEgress()

    expect(wrapper.find('[data-testid="egress-loading"]').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)
    expect(wrapper.find('.task-header__stats').exists()).toBe(false)
  })

  it('renders ErrorState with retry on API failure', async () => {
    egressState.isError.value = true
    egressState.error.value = new Error('egress api offline')

    const wrapper = mountEgress()
    const errorEl = wrapper.get('[data-testid="egress-error"]')

    expect(errorEl.attributes('role')).toBe('alert')
    expect(errorEl.text()).toContain('网络出口加载失败')
    expect(errorEl.text()).toContain('egress api offline')
    expect(wrapper.find('.task-header__stats').exists()).toBe(false)

    await errorEl.get('button').trigger('click')
    expect(egressState.refetch).toHaveBeenCalledTimes(1)
  })

  it('displays delete errors inline inside DeleteConfirmDialog and clears them on close', async () => {
    egressState.data.value = [
      { id: 7, name: '日本出口', type: 'socks5', enabled: true, description: '东京节点' }
    ]
    egressState.deleteMutate.mockImplementation((_id, options) => {
      options?.onError?.({ response: { data: { message: '该出口正被规则 #3 引用' } } })
    })

    const wrapper = mountEgress()
    await flushPromises()

    const deleteBtn = wrapper.findAll('button').find((btn) => btn.text().trim() === '删除')
    await deleteBtn.trigger('click')
    await flushPromises()

    const confirmBtn = document.body.querySelector('.delete-dialog__btn--confirm')
    expect(confirmBtn).toBeTruthy()
    confirmBtn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    const dialogError = document.body.querySelector('.delete-dialog__error')
    expect(dialogError).toBeTruthy()
    expect(dialogError.textContent).toContain('该出口正被规则 #3 引用')

    const cancelBtn = document.body.querySelector('.delete-dialog__btn--cancel')
    cancelBtn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(document.body.querySelector('.delete-dialog')).toBeFalsy()

    await deleteBtn.trigger('click')
    await flushPromises()
    expect(document.body.querySelector('.delete-dialog__error')).toBeFalsy()
  })

  it('displays services referencing an egress profile and formats resource_in_use errors', async () => {
    egressState.data.value = [
      {
        id: 7,
        name: 'Japan Exit',
        type: 'socks',
        proxy_url: 'socks5://127.0.0.1:1080',
        enabled: true,
        description: 'Tokyo proxy'
      }
    ]
    apiMocks.fetchAllServices.mockResolvedValue([
      {
        id: 21,
        name: 'Emby Media',
        kind: 'web',
        routing: { egress_profile_id: 7 }
      },
      {
        id: 22,
        name: 'Other App',
        kind: 'port',
        routing: { egress_profile_id: 99 }
      }
    ])
    egressState.deleteMutate.mockImplementation((_id, options) => {
      options?.onError?.({
        response: {
          data: {
            code: 'resource_in_use',
            message: 'egress profile is still referenced',
            services: [{ id: 21, name: 'Emby Media', kind: 'web' }],
            hidden_services_count: 1
          }
        }
      })
    })

    const wrapper = mountEgress({ withQuery: true })
    await flushPromises()
    // No service request until the references are opened.
    expect(apiMocks.fetchServicesPage).not.toHaveBeenCalled()
    await openServiceRefs(wrapper)
    expect(apiMocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ egressProfileId: '7', pageSize: 20 }))

    const refsBlock = wrapper.find('[data-testid="egress-lazy-service-refs"]')
    expect(refsBlock.exists()).toBe(true)
    expect(refsBlock.text()).toContain('Emby Media')
    expect(refsBlock.text()).not.toContain('Other App')
    expect(refsBlock.find('a').attributes('href')).toBe('/services/21')

    const deleteBtn = wrapper.findAll('button').find((btn) => btn.text().trim() === '删除')
    await deleteBtn.trigger('click')
    await flushPromises()
    document.body.querySelector('.delete-dialog__btn--confirm').dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    const dialogError = document.body.querySelector('.delete-dialog__error')
    expect(dialogError?.textContent).toContain('Emby Media')
    expect(dialogError?.textContent).toContain('1')
  })
})

describe('SettingsNetworkEgress list pattern', () => {
  beforeEach(() => {
    egressState.data = ref([
      { id: 1, name: '日本 SOCKS5 出口', type: 'socks', proxy_url: 'socks5://jp:1080', enabled: true, description: '东京' },
      { id: 2, name: '香港直连备份', type: 'direct', enabled: false, description: '备用' }
    ])
    egressState.isLoading = ref(false)
    egressState.isError = ref(false)
    egressState.error = ref(null)
    egressState.isFetching = ref(false)
    apiMocks.fetchAllServices.mockResolvedValue([])
  })

  it('renders compact rows and filters by search and enabled status', async () => {
    const wrapper = mountEgress()
    await flushPromises()

    const names = () => wrapper.findAll('[data-testid="egress-card"]').map((row) => row.find('.resource-row__title').text())
    expect(names()).toEqual(['日本 SOCKS5 出口', '香港直连备份'])
    expect(wrapper.text()).toContain('socks5://jp:1080')

    await wrapper.get('.base-segmented [data-value="disabled"]').trigger('click')
    expect(names()).toEqual(['香港直连备份'])

    await wrapper.get('.base-segmented [data-value="all"]').trigger('click')
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('jp:1080')
    expect(names()).toEqual(['日本 SOCKS5 出口'])

    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('missing')
    expect(wrapper.text()).toContain('没有匹配的出口')
    await wrapper.get('[data-testid="egress-clear-filters"]').trigger('click')
    expect(names()).toHaveLength(2)
  })

  it('counts each status segment within the current search', async () => {
    const wrapper = mountEgress()
    await flushPromises()
    const segmentCount = (value) => wrapper.get(`.base-segmented [data-value="${value}"]`).text()

    expect(segmentCount('all')).toContain('2')
    expect(segmentCount('disabled')).toContain('1')
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('jp:1080')
    expect(segmentCount('all')).toContain('1')
    expect(segmentCount('enabled')).toContain('1')
    expect(segmentCount('disabled')).toContain('0')
  })
})

describe('SettingsNetworkEgress en-US zero-leak rendering', () => {
  useEnglishLocale()

  beforeEach(() => {
    egressState.data = ref([
      {
        id: 7,
        name: 'Office SOCKS',
        type: 'socks',
        proxy_url: 'socks5://127.0.0.1:1080',
        enabled: true,
        description: 'Tokyo proxy',
        revision: 3
      }
    ])
    egressState.isLoading = ref(false)
    egressState.isError = ref(false)
    egressState.error = ref(null)
    egressState.isFetching = ref(false)
    apiMocks.fetchAllServices.mockResolvedValue([
      { id: 21, name: 'Emby Media', kind: 'web', routing: { egress_profile_id: 7 } }
    ])
    serveServicesPage()
  })

  it('renders egress profiles page and form in en-US without Chinese leaks', async () => {
    const wrapper = mountEgress({ withQuery: true, stubActionMenu: true })
    await flushPromises()

    expect(wrapper.text()).toContain('Egress Profiles')
    expect(wrapper.text()).toContain('Office SOCKS')
    await openServiceRefs(wrapper)
    expect(wrapper.text()).toContain('Emby Media')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    const form = mount(EgressProfileForm, {
      attachTo: document.body,
      props: {
        initialData: {
          id: 7,
          name: 'Office SOCKS',
          type: 'socks',
          proxy_url: 'socks5://127.0.0.1:1080',
          enabled: true,
          description: 'Tokyo proxy'
        }
      }
    })
    mountedWrappers.push(form)
    const options = await getSelectOptions(form, '[data-name="type"]')
    expect(options.map((option) => option.label)).toEqual(['Direct', 'SOCKS', 'HTTP CONNECT'])
    await selectOption(form, '[data-name="type"]', 'direct')
    await form.get('form').trigger('submit')
    expect(form.emitted('submit')[0][0]).toMatchObject({
      name: 'Office SOCKS',
      type: 'direct',
      proxy_url: ''
    })
    expect(collectLeakedChinese(form.element)).toEqual([])
  })
})
