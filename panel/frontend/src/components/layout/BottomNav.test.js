import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { parse } from '@vue/compiler-sfc'
import BottomNav from './BottomNav.vue'
import bottomNavSource from './BottomNav.vue?raw'
import bulkActionBarSource from '../common/BulkActionBar.vue?raw'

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
  pluginRoutes.value = []
})

function render() {
  wrapper = mount(BottomNav, { attachTo: document.body })
  return wrapper.get('button[aria-label="更多"]')
}

describe('mobile navigation', () => {
  it('offers direct access to nodes without opening More', () => {
    render()
    expect(wrapper.get('a[href="/agents"]').text()).toBe('节点')
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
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

  it('closes on keyboard focus leaving the menu and on navigation', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    wrapper.get('a[href="/agents"]').element.focus()
    await flushPromises()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    await trigger.trigger('click')
    route.path = '/rules'
    route.fullPath = '/rules'
    await flushPromises()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('lists services in the more menu', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    const link = wrapper.get('a[href="/services"]')
    expect(link.text()).toContain('服务')
    expect(link.attributes('role')).toBe('menuitem')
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
  it('marks the active main item with aria-current', async () => {
    render()
    route.path = '/rules'
    route.fullPath = '/rules'
    await flushPromises()
    expect(wrapper.get('a[href="/rules"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('a[href="/"]').attributes('aria-current')).toBeUndefined()
    expect(wrapper.get('a[href="/certs"]').attributes('aria-current')).toBeUndefined()
    expect(wrapper.get('a[href="/agents"]').attributes('aria-current')).toBeUndefined()
  })

  it('keeps /pki active on the certificate item', async () => {
    render()
    route.path = '/pki'
    route.fullPath = '/pki'
    await flushPromises()
    expect(wrapper.get('a[href="/certs"]').attributes('aria-current')).toBe('page')
  })

  it('offers relay listeners in the more menu with current state', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    const relayLink = wrapper.get('a[href="/relay-listeners"]')
    expect(relayLink.text()).toContain('Relay 监听器')
    expect(relayLink.attributes('aria-current')).toBeUndefined()
    route.path = '/relay-listeners'
    route.fullPath = '/relay-listeners'
    await flushPromises()
    // the menu closes on route change; reopen to inspect the updated state
    await trigger.trigger('click')
    await flushPromises()
    expect(wrapper.get('a[href="/relay-listeners"]').attributes('aria-current')).toBe('page')
    expect(trigger.attributes('class')).toContain('active')
  })

  it('offers notifications in the more menu and highlights More when active', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()
    const notifLink = wrapper.get('a[href="/notifications"]')
    expect(notifLink.text()).toContain('通知中心')
    expect(notifLink.attributes('role')).toBe('menuitem')
    expect(notifLink.attributes('aria-current')).toBeUndefined()

    route.path = '/notifications'
    route.fullPath = '/notifications'
    await flushPromises()
    await trigger.trigger('click')
    await flushPromises()
    expect(wrapper.get('a[href="/notifications"]').attributes('aria-current')).toBe('page')
    expect(trigger.attributes('class')).toContain('active')
  })

  it('renders intact settings gear SVG, distinct plugin vs marketplace icons, and sits above mobile BulkActionBar', async () => {
    const trigger = render()
    await trigger.trigger('click')
    await flushPromises()

    const pluginsSvg = wrapper.get('a[href="/plugins"] svg').html()
    const marketplaceSvg = wrapper.get('a[href="/plugins/marketplace"] svg').html()
    const settingsPath = wrapper.get('a[href="/settings"] svg path').attributes('d')

    expect(pluginsSvg).not.toBe(marketplaceSvg)
    expect(pluginsSvg).toContain('M21 8 12 3 3 8v8l9 5 9-5V8z')
    expect(marketplaceSvg).toContain('M4 9V19a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1V9')
    expect(settingsPath).toContain('H21a2 2 0 0 1 0 4')

    const navCss = parse(bottomNavSource).descriptor.styles.map((s) => s.content).join('\n')
    const bulkCss = parse(bulkActionBarSource).descriptor.styles.map((s) => s.content).join('\n')

    expect(navCss).toContain('z-index: var(--z-fixed);')
    expect(navCss).toContain('z-index: calc(var(--z-fixed) + 10);')
    expect(bulkCss).toContain('z-index: calc(var(--z-sticky, 200) + 10);')
  })
})
