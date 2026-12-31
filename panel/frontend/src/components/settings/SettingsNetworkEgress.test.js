// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import SettingsNetworkEgress from './SettingsNetworkEgress.vue'
import EgressProfileForm from '../egress/EgressProfileForm.vue'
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
  await chooseRowAction(wrapper, 'services')
}

// Every row action is in the menu at the end of the row.
async function chooseRowAction(wrapper, id) {
  await wrapper.get('[data-testid="egress-card"] .base-action-menu__trigger').trigger('click')
  await flushPromises()
  document.body.querySelector(`[data-testid="base-action-menu-item-${id}"]`).click()
  await flushPromises()
}

const currentActor = ref(null)
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: currentActor })
}))
beforeEach(() => { currentActor.value = null })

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

function mountEgress({ withQuery = true } = {}) {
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
    apiMocks.fetchServicesPage.mockReset()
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

    await chooseRowAction(wrapper, 'delete')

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

    await chooseRowAction(wrapper, 'delete')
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
    expect(apiMocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ egressProfileId: '7', pageSize: 20 }), { requireComplete: true })

    const refsBlock = wrapper.find('[data-testid="egress-service-refs"]')
    expect(refsBlock.exists()).toBe(true)
    expect(refsBlock.text()).toContain('Emby Media')
    expect(refsBlock.text()).not.toContain('Other App')
    expect(refsBlock.find('a').attributes('href')).toBe('/services/21')

    // Collapsing removes the button that has the focus; the row menu gets it.
    document.body.appendChild(wrapper.element)
    refsBlock.get('.settings-egress__hide').element.focus()
    await refsBlock.get('.settings-egress__hide').trigger('click')
    expect(wrapper.find('[data-testid="egress-service-refs"]').exists()).toBe(false)
    expect(document.activeElement?.closest('[data-testid="egress-card"]')?.textContent).toContain(wrapper.get('[data-testid="egress-card"]').text().slice(0, 4))
    expect(document.activeElement?.classList.contains('base-action-menu__trigger')).toBe(true)

    await chooseRowAction(wrapper, 'delete')
    expect(document.body.querySelector('.delete-dialog__btn--confirm').disabled).toBe(true)
    expect(document.body.querySelector('[data-testid="impact-in-use"]')).toBeTruthy()
    expect(egressState.deleteMutate).not.toHaveBeenCalled()
    document.body.querySelector('.delete-dialog__btn--cancel').click()
    await flushPromises()

    // The server can discover a new or hidden consumer after a clean preview.
    egressState.data.value = [{ ...egressState.data.value[0], related_services_count: 0 }]
    await flushPromises()
    await chooseRowAction(wrapper, 'delete')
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

  it('keeps service inspection for readers but withdraws the editor, row and address when access is lost', async () => {
    const wrapper = mountEgress()
    await flushPromises()
    await chooseRowAction(wrapper, 'edit')
    expect(wrapper.findComponent(EgressProfileForm).exists()).toBe(true)
    currentActor.value = { permissions: ['resource.read'] }
    await flushPromises()
    expect(wrapper.findComponent(EgressProfileForm).exists()).toBe(false)
    expect(wrapper.find('.settings-egress__create-btn').exists()).toBe(false)
    expect(wrapper.find('.base-action-menu__trigger').exists()).toBe(false)
    serveServicesPage()
    await wrapper.get('[data-testid="egress-toggle-services"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="egress-service-refs"]').exists()).toBe(true)
    egressState.error.value = { status: 403 }
    egressState.isError.value = true
    await flushPromises()
    expect(wrapper.text()).not.toContain('socks5://jp:1080')
    expect(wrapper.get('[data-testid="egress-error"]').text()).toContain('已无法访问')
  })

  it('lets a reader reset search, status and type when the combination matches nothing', async () => {
    currentActor.value = { permissions: ['resource.read'] }
    const wrapper = mountEgress()
    await wrapper.get('[data-testid="egress-quick-socks"]').trigger('click')
    await wrapper.get('.base-segmented [data-value="disabled"]').trigger('click')
    const search = wrapper.get('[data-testid="filter-toolbar-search"]')
    await search.setValue('jp:1080')
    expect(wrapper.findAll('[data-testid="egress-card"]')).toHaveLength(0)
    await wrapper.get('[data-testid="egress-clear-filters"]').trigger('click')
    expect(search.element.value).toBe('')
    expect(wrapper.findAll('[data-testid="egress-card"]')).toHaveLength(2)
    expect(wrapper.find('.settings-egress__create-btn').exists()).toBe(false)
    expect(wrapper.find('.base-action-menu__trigger').exists()).toBe(false)
  })

  it('renders compact rows and filters by search and enabled status', async () => {
    const wrapper = mountEgress()
    await flushPromises()

    const names = () => wrapper.findAll('[data-testid="egress-card"]').map((row) => row.find('.resource-row__title').text())
    expect(names()).toEqual(['日本 SOCKS5 出口', '香港直连备份'])
    expect(wrapper.findAll('[data-testid="egress-type-badge"]').map((badge) => badge.attributes('data-egress-type'))).toEqual(['socks', 'direct'])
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

  it('filters and pages a large list, resetting the page when the user changes protocol or search', async () => {
    egressState.data.value = Array.from({ length: 45 }, (_, index) => ({
      id: index + 1, type: index % 2 ? 'socks' : 'direct', name: 'Exit ' + (index + 1)
    }))
    const wrapper = mountEgress()
    const rows = () => wrapper.findAll('[data-testid="egress-card"]')
    expect(rows()).toHaveLength(20)
    await wrapper.get('[data-testid="egress-next-page"]').trigger('click')
    expect(rows()[0].text()).toContain('Exit 21')
    await wrapper.get('[data-testid="egress-quick-socks"]').trigger('click')
    expect(rows()[0].text()).toContain('Exit 2')
    await wrapper.get('[data-testid="egress-next-page"]').trigger('click')
    expect(rows()).toHaveLength(2)
    await wrapper.get('[data-testid="egress-quick-direct"]').trigger('click')
    expect(rows()[0].text()).toContain('Exit 1')
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('#id=1')
    expect(rows()).toHaveLength(1)
    expect(rows()[0].text()).toContain('Exit 1')
  })

  it('sanitizes pasted proxy URLs and hides credentials inside descriptions, delete previews and errors', async () => {
    const raw = 'socks5://demo:secret@host:8888/hidden?token=hidden'
    egressState.data.value = [{ id: 4, name: 'Team', type: 'socks', description: 'Use ' + raw, proxy_url: raw }]
    const wrapper = mountEgress()
    const field = wrapper.get('[data-testid="filter-toolbar-search"]')
    await field.setValue(raw)
    await flushPromises()
    expect(field.element.value).toBe('socks5://host:8888')
    expect(wrapper.get('[data-testid="egress-card"]').text()).not.toContain('secret')
    egressState.deleteMutate.mockImplementationOnce((_id, options) => options?.onError?.(new Error('Cannot use ' + raw)))
    await chooseRowAction(wrapper, 'delete')
    document.body.querySelector('.delete-dialog__btn--confirm').click()
    await flushPromises()
    const text = document.body.querySelector('.delete-dialog').textContent
    expect(text).toContain('socks5://host:8888')
    for (const part of ['demo', 'secret', 'hidden']) expect(text).not.toContain(part)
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

  it('shows a usable endpoint without exposing account, password, path or query in the list or search', async () => {
    egressState.data.value = [
      { id: 9, name: 'Office', type: 'http', proxy_url: 'http://alice:xxxxx@[::1]:80/path?token=demo' },
      { id: 10, name: 'Remote', type: 'socks', proxy_url: 'socks5://bob:xxxxx@bad:99999' }
    ]
    const wrapper = mountEgress()
    const rows = wrapper.get('[data-testid="egress-list"]')
    expect(rows.text()).toContain('http://[::1]:80')
    for (const value of ['alice', 'xxxxx', 'path?', 'token=demo', 'bob']) {
      expect(rows.html()).not.toContain(value)
    }
    const search = wrapper.get('[data-testid="filter-toolbar-search"]')
    await search.setValue('alice')
    expect(wrapper.find('[data-testid="egress-card"]').exists()).toBe(false)
    await search.setValue('[::1]:80')
    expect(wrapper.findAll('[data-testid="egress-card"]')).toHaveLength(1)
  })

  it('preserves existing rows on refresh failure and lets users retry in place', async () => {
    const wrapper = mountEgress()
    egressState.refetch.mockReset()
    egressState.isError.value = true
    egressState.error.value = new Error('offline')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('offline')
    expect(wrapper.findAll('[data-testid="egress-card"]')).toHaveLength(2)
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(egressState.refetch).toHaveBeenCalledOnce()
  })

  it('opens the row from the keyboard, protects changes on exit and clears the discarded draft', async () => {
    const wrapper = mountEgress()
    await wrapper.get('[data-testid="egress-card"]').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    const form = wrapper.getComponent(EgressProfileForm)
    await form.get('[name="name"]').setValue('Unpublished')
    document.body.querySelector('.modal__close').click()
    await flushPromises()
    expect(document.body.querySelector('[role="alertdialog"]')).toBeTruthy()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(form.get('[name="name"]').element.value).toBe('Unpublished')
    await form.get('button.btn--secondary').trigger('click')
    await flushPromises()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    await wrapper.get('.settings-egress__create-btn').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(EgressProfileForm).get('[name="name"]').element.value).toBe('')
    document.body.querySelector('.modal__close').click()
    await flushPromises()
    expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
  })

  it('keeps failed submissions editable and saves the corrected profile without a discard warning', async () => {
    egressState.updateMutateAsync.mockReset().mockRejectedValueOnce(new Error('Name already exists')).mockResolvedValueOnce({})
    const wrapper = mountEgress()
    await chooseRowAction(wrapper, 'edit')
    const form = wrapper.getComponent(EgressProfileForm)
    await form.get('[name="name"]').setValue('Draft')
    await form.get('form').trigger('submit')
    await flushPromises()
    expect(form.get('[role="alert"]').text()).toContain('Name already exists')
    expect(form.get('[name="name"]').element.value).toBe('Draft')
    await form.get('[name="name"]').setValue('Corrected')
    await flushPromises()
    expect(form.find('[role="alert"]').exists()).toBe(false)
    await form.get('form').trigger('submit')
    await flushPromises()
    expect(egressState.updateMutateAsync).toHaveBeenLastCalledWith(expect.objectContaining({ id: 1, name: 'Corrected' }))
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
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
    const wrapper = mountEgress({ withQuery: true })
    await flushPromises()

    expect(wrapper.text()).toContain('Egress Profiles')
    expect(wrapper.get('[data-testid="network-center-tab-egress"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('[data-testid="network-center-tab-relays"]').attributes('href')).toBe('/relay-listeners')
    expect(wrapper.text()).toContain('Office SOCKS')
    await openServiceRefs(wrapper)
    expect(wrapper.text()).toContain('Emby Media')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    const form = mount(EgressProfileForm, {
      attachTo: document.body,
      props: {
        initialData: {
          id: 7,
          related_services_count: 0,
          name: 'Office SOCKS',
          type: 'socks',
          proxy_url: 'socks5://127.0.0.1:1080',
          enabled: true,
          description: 'Tokyo proxy'
        }
      }
    })
    mountedWrappers.push(form)
    const options = form.findAll('[role="radio"]')
    expect(options.map((option) => option.text())).toEqual(['Direct', 'SOCKS', 'HTTP CONNECT'])
    await form.get('[data-value="direct"]').trigger('click')
    await form.get('form').trigger('submit')
    expect(form.emitted('submit')).toBeUndefined()
    expect(collectLeakedChinese(document.querySelector('[role="alertdialog"]'))).toEqual([])
    document.querySelector('.delete-dialog__btn--confirm').click()
    await flushPromises()
    expect(form.emitted('submit')[0][0]).toMatchObject({
      name: 'Office SOCKS',
      type: 'direct',
      proxy_url: ''
    })
    expect(collectLeakedChinese(form.element)).toEqual([])
  })
})
