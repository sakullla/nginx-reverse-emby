import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import AppShell from './AppShell.vue'

const route = reactive({ path: '/', fullPath: '/', name: 'dashboard', meta: {} })

vi.mock('vue-router', () => ({
  useRoute: () => route,
  RouterView: { name: 'RouterView', template: '<div data-test="router-view" />' },
}))

let wrapper

function mountShell() {
  wrapper = mount(AppShell, {
    global: {
      stubs: {
        RouterView: { name: 'RouterView', template: '<div data-test="router-view" />' },
        TopBar: true,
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
})

describe('AppShell global OperationStatusList mounting', () => {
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
})
