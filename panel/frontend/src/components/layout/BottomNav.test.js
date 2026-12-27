import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import BottomNav from './BottomNav.vue'
import { hasOpenModal } from '../../composables/useModalStack'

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
  wrapper = null
  route.path = '/'
  route.fullPath = '/'
  route.name = 'dashboard'
  pluginRoutes.value = []
  document.body.innerHTML = ''
})

function render() {
  wrapper = mount(BottomNav, { attachTo: document.body })
  return wrapper.get('[data-testid="bottom-nav-more"]')
}

const drawer = () => document.body.querySelector('[data-testid="more-drawer"]')
const drawerLinks = () => [...document.body.querySelectorAll('[data-testid="more-drawer"] .more-sheet__item')]

async function openDrawer(trigger) {
  await trigger.trigger('click')
  await flushPromises()
}

async function goTo(path, name) {
  route.path = path
  route.fullPath = path
  route.name = name
  await flushPromises()
}

describe('mobile bottom navigation', () => {
  it('shows Overview, Services, Nodes and More', () => {
    render()
    const labels = wrapper.findAll('.nav-item').map((item) => item.text())
    expect(labels).toEqual(['概览', '服务', '节点', '更多'])
    expect(wrapper.findAll('a.nav-item').map((a) => a.attributes('href'))).toEqual(['/', '/services', '/agents'])
  })

  it('opens a bottom drawer mirroring the domain-grouped sidebar sections cleanly', async () => {
    const trigger = render()
    expect(trigger.attributes('aria-haspopup')).toBe('dialog')
    await openDrawer(trigger)
    expect(trigger.attributes('aria-expanded')).toBe('true')

    const dialog = drawer()
    expect(dialog.getAttribute('role')).toBe('dialog')
    expect(dialog.getAttribute('aria-modal')).toBe('true')
    const groups = [...dialog.querySelectorAll('[data-nav-section]')].map((el) => el.getAttribute('data-nav-section'))
    expect(groups).toEqual(['primary', 'network', 'observe', 'plugins', 'security', 'system'])
    expect(drawerLinks().map((a) => a.getAttribute('href'))).toEqual([
      '/', '/services',
      '/agents', '/certs',
      '/logs', '/notifications',
      '/plugins', '/plugins/marketplace',
      '/relay-listeners', '/egress-profiles', '/pki',
      '/settings'
    ])
    expect(dialog.querySelector('[data-nav-section="network"] .more-sheet__row')).toBeTruthy()
    expect(dialog.querySelector('[data-nav-section="security"] .more-sheet__row')).toBeTruthy()
    expect(dialog.querySelector('[data-nav-section="plugins"] .more-sheet__row')).toBeTruthy()
    expect(dialog.textContent).not.toContain('/l4')
  })

  it('focuses the current entry, moves with arrow keys and closes with Escape back to the trigger', async () => {
    const trigger = render()
    await openDrawer(trigger)
    const links = drawerLinks()
    expect(document.activeElement).toBe(links[0])

    links[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    expect(document.activeElement).toBe(links[1])
    links[1].dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }))
    expect(document.activeElement).toBe(links.at(-1))
    links.at(-1).dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    expect(document.activeElement).toBe(links[0])

    links[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    await nextTick()
    expect(drawer()).toBeNull()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
  })

  it('traps Tab inside the drawer', async () => {
    const trigger = render()
    await openDrawer(trigger)
    const close = document.body.querySelector('[data-testid="more-drawer-close"]')
    const last = drawerLinks().at(-1)
    last.focus()
    last.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement).toBe(close)
    close.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true }))
    expect(document.activeElement).toBe(last)
  })

  it('holds global shortcuts while open and only dismisses on a deliberate downward swipe', async () => {
    const trigger = render()
    await openDrawer(trigger)
    expect(hasOpenModal()).toBe(true)
    const header = drawer().querySelector('header')
    function swipe(start, end) {
      header.dispatchEvent(Object.assign(new Event('touchstart'), { touches: [{ clientY: start }] }))
      header.dispatchEvent(Object.assign(new Event('touchend'), { changedTouches: [{ clientY: end }] }))
    }
    swipe(140, 95)
    swipe(120, 125)
    await nextTick()
    expect(drawer()).toBeTruthy()
    swipe(120, 190)
    await flushPromises()
    expect(drawer()).toBeNull()
    expect(hasOpenModal()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    await openDrawer(trigger)
    wrapper.unmount()
    wrapper = null
    expect(hasOpenModal()).toBe(false)
  })

  it('closes from the close button, the backdrop and on navigation', async () => {
    const trigger = render()
    await openDrawer(trigger)
    document.body.querySelector('[data-testid="more-drawer-close"]').click()
    await flushPromises()
    expect(drawer()).toBeNull()

    await openDrawer(trigger)
    document.body.querySelector('[data-testid="more-sheet-backdrop"]').dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(drawer()).toBeNull()

    await openDrawer(trigger)
    await goTo('/certs', 'certs')
    expect(drawer()).toBeNull()
  })

  it('renders declared plugin pages in their own Plugin Apps section and closes after following one', async () => {
    pluginRoutes.value = [{ id: 'plugin-preview', label: 'Shadowsocks 账号管理', href: '/plugin-ui/preview' }]
    const trigger = render()
    await openDrawer(trigger)
    const groups = [...drawer().querySelectorAll('[data-nav-section]')].map((el) => el.getAttribute('data-nav-section'))
    expect(groups).toEqual(['primary', 'network', 'observe', 'plugins', 'security', 'pluginApps', 'system'])
    const appsGroup = drawer().querySelector('[data-nav-section="pluginApps"]')
    expect(appsGroup.textContent).toContain('插件应用')
    expect(appsGroup.querySelector('.more-sheet__group-count')).toBeNull()
    const link = drawerLinks().find((a) => a.getAttribute('href') === '/plugin-ui/preview')
    expect(appsGroup.contains(link)).toBe(true)
    expect(link.classList.contains('more-sheet__row--app')).toBe(true)
    expect(link.textContent).toContain('Shadowsocks 账号管理')
    link.click()
    await flushPromises()
    expect(drawer()).toBeNull()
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

  it('highlights More and the current entry for pages inside the drawer', async () => {
    const trigger = render()
    await goTo('/pki', 'pki')
    expect(trigger.classes()).toContain('active')
    await openDrawer(trigger)
    const pki = drawerLinks().find((a) => a.getAttribute('href') === '/pki')
    expect(pki.getAttribute('aria-current')).toBe('page')
    expect(document.activeElement).toBe(pki)
  })

  it('keeps the marketplace entry active on the repositories page', async () => {
    const trigger = render()
    await goTo('/plugins/repositories', 'plugin-repositories')
    await openDrawer(trigger)
    const find = (href) => drawerLinks().find((a) => a.getAttribute('href') === href)
    expect(find('/plugins/marketplace').getAttribute('aria-current')).toBe('page')
    expect(find('/plugins').getAttribute('aria-current')).toBeNull()
  })

  it('does not highlight More when the page is on the bar', async () => {
    const trigger = render()
    await goTo('/services', 'services')
    expect(trigger.classes()).not.toContain('active')
  })
})
