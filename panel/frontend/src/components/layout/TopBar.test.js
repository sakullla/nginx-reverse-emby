import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import TopBar from './TopBar.vue'
import { BRAND_NAME } from '../../constants/brand'

const route = reactive({ name: 'dashboard', path: '/', meta: { title: '概览', titleKey: 'routes.dashboard' } })

vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal()),
  useRoute: () => route,
  useRouter: () => ({ replace: vi.fn() }),
  RouterLink: { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : to?.path"><slot /></a>' }
}))

vi.mock('../../api', () => ({ verifyToken: vi.fn() }))
vi.mock('../../api/access', () => ({ logout: vi.fn(async () => undefined) }))
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: ref({ username: 'admin' }) })
}))

const mounted = []

function mountTopBar(props = {}) {
  const wrapper = mount(TopBar, {
    props,
    global: {
      stubs: { ThemeSelector: true, BrandMark: true },
      components: { RouterLink: { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : to?.path"><slot /></a>' } }
    }
  })
  mounted.push(wrapper)
  return wrapper
}

function setRoute(next) {
  route.name = next.name
  route.path = next.path
  route.meta = next.meta
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  setRoute({ name: 'dashboard', path: '/', meta: { title: '概览', titleKey: 'routes.dashboard' } })
})

describe('TopBar', () => {
  it('shows the page title instead of the brand on desktop', () => {
    const wrapper = mountTopBar()

    expect(wrapper.find('.topbar__brand').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Nginx Proxy')
    expect(wrapper.text()).not.toContain(BRAND_NAME)
    const current = wrapper.find('[aria-current="page"]')
    expect(current.text()).toBe('概览')
  })

  it('renders only the primary title segment for nested titles of top-level pages', () => {
    setRoute({ name: 'certs', path: '/certs', meta: { title: '证书中心 · 公网证书', titleKey: 'routes.certs' } })
    const wrapper = mountTopBar()

    expect(wrapper.find('.topbar__crumb--muted').exists()).toBe(false)
    expect(wrapper.find('[aria-current="page"]').text()).toBe('证书中心')
  })

  it.each([
    ['notifications', '/notifications', 'routes.notifications', '观测', '通知中心'],
    ['pki', '/pki', 'routes.pki', '高级', '内部 PKI'],
    ['egress-profiles', '/egress-profiles', 'routes.egressProfiles', '高级', '出口 Profile'],
    ['plugins', '/plugins', 'routes.plugins', '扩展', '已安装插件'],
  ])('renders the sidebar group as breadcrumb section for %s', (name, path, titleKey, section, title) => {
    setRoute({ name, path, meta: { title, titleKey } })
    const wrapper = mountTopBar()

    expect(wrapper.get('.topbar__crumb--muted').text()).toBe(section)
    expect(wrapper.find('[aria-current="page"]').text()).toBe(title)
  })

  it('links service sub-pages back to the service list', () => {
    setRoute({ name: 'service-detail', path: '/services/12', meta: { title: '服务详情', titleKey: 'routes.serviceDetail' } })
    const wrapper = mountTopBar()

    const section = wrapper.get('a.topbar__crumb--muted')
    expect(section.text()).toBe('服务')
    expect(section.attributes('href')).toBe('/services')
    expect(wrapper.find('[aria-current="page"]').text()).toBe('服务详情')
  })

  it('does not fall back to the brand name when a route has no title', () => {
    setRoute({ name: 'unknown', path: '/x', meta: {} })
    const wrapper = mountTopBar()

    expect(wrapper.find('.topbar__crumbs').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Nginx Proxy')
    expect(wrapper.text()).not.toContain(BRAND_NAME)
  })

  it('shows the brand only in compact (mobile) mode', () => {
    const wrapper = mountTopBar({ compact: true })

    expect(wrapper.find('.topbar__brand').exists()).toBe(true)
    expect(wrapper.find('.topbar__name').text()).toBe(BRAND_NAME)
    expect(wrapper.find('.topbar__crumbs').exists()).toBe(false)
  })

  it('every named app route defines a title for the breadcrumb', async () => {
    const { default: router } = await import('../../router/index.js')
    const named = router.getRoutes().filter((r) => r.name && r.name !== 'login')

    expect(named.length).toBeGreaterThan(0)
    for (const r of named) {
      expect(r.meta?.title, `route ${String(r.name)} needs meta.title`).toBeTruthy()
    }
    expect(router.getRoutes().find((r) => r.name === 'dashboard')?.meta?.title).toBe('概览')
  })
})
