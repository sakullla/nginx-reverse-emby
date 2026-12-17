import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import BottomNav from './BottomNav.vue'

const route = reactive({ path: '/', fullPath: '/', name: 'dashboard' })
const pluginRoutes = ref([])

vi.mock('vue-router', () => ({
  useRoute: () => route,
  RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' }
}))
vi.mock('../../hooks/usePluginUIRoutes', () => ({
  usePluginUIRoutes: () => ({ routes: pluginRoutes })
}))
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ refreshActor: async () => undefined })
}))

let wrapper
afterEach(() => {
  wrapper?.unmount()
  route.path = '/'
  route.fullPath = '/'
  route.name = 'dashboard'
  pluginRoutes.value = []
})

function render() {
  wrapper = mount(BottomNav, { attachTo: document.body })
  return wrapper.get('button[aria-label="更多"]')
}

async function goTo(path, name) {
  route.path = path
  route.fullPath = path
  route.name = name
  await flushPromises()
}

describe('mobile navigation', () => {
  it('shows 概览、服务、节点、更多 as the fixed items', () => {
    render()
    const labels = wrapper.findAll('.bottom-nav > .nav-item, .nav-more > .nav-item').map((item) => item.text())
    expect(labels).toEqual(['概览', '服务', '节点', '更多'])
    expect(wrapper.findAll('.bottom-nav > a').map((a) => a.attributes('href'))).toEqual(['/', '/services', '/agents'])
    expect(wrapper.find('a[href="/rules"]').exists()).toBe(false)
  })

  it('moves through menu items and restores trigger focus with Escape', async () => {
    const trigger = render()
    trigger.element.focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    const items = wrapper.findAll('[role="menuitem"]')
    expect(document.activeElement).toBe(items[0].element)
    await items[0].trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(items.at(-1).element)
    await items.at(-1).trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(items[0].element)
    await items[0].trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    expect(trigger.attributes('aria-expanded')).toBe('false')
  })

  it('lists certificates, observe, extend, advanced and settings destinations under More', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    const hrefs = wrapper.findAll('[role="menuitem"]').map((item) => item.attributes('href'))
    expect(hrefs).toEqual([
      '/certs', '/logs', '/notifications', '/plugins', '/plugins/marketplace',
      '/relay-listeners', '/egress-profiles', '/pki', '/settings'
    ])
    expect(hrefs).not.toContain('/l4')
  })

  it('closes on keyboard focus leaving the menu and on navigation', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    wrapper.get('a[href="/agents"]').element.focus()
    await flushPromises()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    await trigger.trigger('click')
    await goTo('/certs', 'certs')
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('includes plugin links in keyboard navigation', async () => {
    pluginRoutes.value = [{ id: 'plugin-preview', label: '插件页面', href: '/plugin-ui/preview' }]
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    const link = wrapper.get('a[href="/plugin-ui/preview"]')
    expect(link.attributes('role')).toBe('menuitem')
    await link.trigger('click')
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })
})

describe('mobile navigation state semantics', () => {
  it('marks the active fixed item with aria-current, including service sub-pages', async () => {
    render()
    await goTo('/services/12', 'service-detail')
    expect(wrapper.get('a[href="/services"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('a[href="/"]').attributes('aria-current')).toBeUndefined()
    await goTo('/agents/local', 'agent-detail')
    expect(wrapper.get('a[href="/agents"]').attributes('aria-current')).toBe('page')
  })

  it('highlights More and the current item for pages inside the menu', async () => {
    const trigger = render()
    await goTo('/pki', 'pki')
    expect(trigger.attributes('class')).toContain('active')
    await trigger.trigger('click')
    await flushPromises()
    expect(wrapper.get('a[href="/pki"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('a[href="/certs"]').attributes('aria-current')).toBeUndefined()
  })

  it('keeps the marketplace item active on the repositories page', async () => {
    const trigger = render()
    await goTo('/plugins/repositories', 'plugin-repositories')
    await trigger.trigger('click')
    await flushPromises()
    expect(wrapper.get('a[href="/plugins/marketplace"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('a[href="/plugins"]').attributes('aria-current')).toBeUndefined()
  })
})
