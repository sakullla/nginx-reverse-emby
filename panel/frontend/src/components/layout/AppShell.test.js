import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive } from 'vue'
import AppShell from './AppShell.vue'

const route = reactive({ path: '/', fullPath: '/', name: 'dashboard', meta: {} })
const push = vi.fn()
const startCreate = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
  RouterView: { name: 'RouterView', template: '<div data-test="router-view" />' },
}))

let wrapper

function mountShell() {
  wrapper = mount(AppShell, {
    global: {
      stubs: {
        RouterView: defineComponent({
          setup(_, { slots }) {
            const Component = defineComponent({
              setup(_, { expose }) {
                expose({ startCreate })
                return () => h('div')
              }
            })
            return () => slots.default({ Component })
          }
        }),
        TopBar: { name: 'TopBar', props: ['compact', 'scrolled'], template: '<header data-test="topbar" :data-scrolled="String(Boolean(scrolled))" />' },
        Sidebar: true,
        BottomNav: true,
        GlobalSearch: true,
        OperationTracker: true,
        OperationStatusList: { name: 'OperationStatusList', template: '<div data-test="global-operation-status-list" />' },
      },
    },
  })
  return wrapper
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  route.name = 'dashboard'
  route.path = '/'
  route.fullPath = '/'
  push.mockReset()
  startCreate.mockReset()
})

describe('AppShell global OperationStatusList mounting', () => {
  it('runs a requested creation once, preserves the current list and respects navigation guards', async () => {
    const shell = mountShell()
    const search = shell.findComponent({ name: 'GlobalSearch' })
    push.mockImplementation(async ({ name }) => { route.name = name })
    search.vm.$emit('create-resource', 'agents')
    await flushPromises()
    expect(push).toHaveBeenCalledWith({ name: 'agents' })
    expect(startCreate).toHaveBeenCalledTimes(1)
    search.vm.$emit('create-resource', 'agents')
    await flushPromises()
    expect(startCreate).toHaveBeenCalledTimes(2)
    expect(push).toHaveBeenCalledTimes(1)
    push.mockResolvedValueOnce(new Error('Navigation cancelled'))
    search.vm.$emit('create-resource', 'certs')
    await flushPromises()
    expect(startCreate).toHaveBeenCalledTimes(2)
    route.name = 'certs'
    await nextTick()
    expect(startCreate).toHaveBeenCalledTimes(2)
  })

  it('renders OperationStatusList on routes without a local OperationStatusList', async () => {
    const w = mountShell()

    for (const routeName of ['dashboard', 'services', 'service-detail', 'pki', 'egress-profiles', 'plugins', 'plugin-detail', 'plugin-marketplace', 'settings']) {
      route.name = routeName
      await nextTick()
      expect(w.find('[data-test="global-operation-status-list"]').exists(), routeName).toBe(true)
    }
  })

  it('omits global OperationStatusList on routes that already render a local one', async () => {
    const w = mountShell()

    for (const routeName of ['agents', 'agent-detail', 'certs', 'relay-listeners']) {
      route.name = routeName
      await nextTick()
      expect(w.find('[data-test="global-operation-status-list"]').exists(), routeName).toBe(false)
    }
  })

  it('lets a route opt out with meta.localOperationList', async () => {
    const w = mountShell()
    route.name = 'services'
    route.meta = { localOperationList: true }
    await nextTick()
    expect(w.find('[data-test="global-operation-status-list"]').exists()).toBe(false)
    route.meta = {}
  })

  it('passes scrolled state to TopBar as main content scrolls and resets on route change', async () => {
    const w = mountShell()
    const main = w.get('#main-content')
    const topBar = () => w.findComponent({ name: 'TopBar' })

    expect(topBar().props('scrolled')).toBe(false)

    main.element.scrollTop = 4
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(false)

    main.element.scrollTop = 12
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(true)

    main.element.scrollTop = 0
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(false)

    main.element.scrollTop = 48
    await main.trigger('scroll')
    expect(topBar().props('scrolled')).toBe(true)

    main.element.scrollTop = 0
    route.path = '/services'
    route.fullPath = '/services'
    route.name = 'services'
    await flushPromises()
    expect(topBar().props('scrolled')).toBe(false)
  })
})
