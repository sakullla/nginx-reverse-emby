import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { defineComponent, h, reactive, ref } from 'vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'
import { ThemeProvider } from '../../context/ThemeContext'
import Sidebar from './Sidebar.vue'
import BottomNav from './BottomNav.vue'
import ShellHelp from './ShellHelp.vue'
import TopBar from './TopBar.vue'
import ThemeSelector from '../base/ThemeSelector.vue'
import CommandSnippet from '../base/CommandSnippet.vue'
import BeginnerTip from '../base/BeginnerTip.vue'
import ServicesListPage from '../../pages/services/ServicesListPage.vue'
import ServiceCreatePage from '../../pages/services/ServiceCreatePage.vue'
import ServiceDetailPage from '../../pages/services/ServiceDetailPage.vue'
import DesignSystemPreview from '../../pages/DesignSystemPreview.vue'

const route = reactive({ name: 'services', path: '/services', fullPath: '/services', query: {}, params: { id: '12' }, meta: { title: '服务', titleKey: 'routes.services' } })
const replace = vi.fn()

vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal()),
  useRoute: () => route,
  useRouter: () => ({ replace, push: vi.fn() }),
  RouterLink: { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : (to?.path || to?.name)"><slot /></a>' }
}))
vi.mock('../../hooks/usePluginUIRoutes', () => ({ usePluginUIRoutes: () => ({ routes: ref([]) }) }))
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ refreshActor: async () => undefined, actor: ref({ username: 'admin' }) })
}))
vi.mock('../../api/access', () => ({ logout: vi.fn() }))

const RouterLinkStub = { props: ['to'], template: '<a :href="typeof to === \'string\' ? to : (to?.path || to?.name)"><slot /></a>' }
const mounted = []
const queryClients = []
function track(component, options = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false }
    }
  })
  queryClients.push(queryClient)
  const extraGlobal = options.global || {}
  const wrapper = mount(component, {
    attachTo: document.body,
    ...options,
    global: {
      ...extraGlobal,
      components: { RouterLink: RouterLinkStub, ...(extraGlobal.components || {}) },
      plugins: [[VueQueryPlugin, { queryClient }], ...(extraGlobal.plugins || [])]
    }
  })
  mounted.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  document.body.innerHTML = ''
  replace.mockClear()
})

describe('en-US shell, theme menu and service placeholders render with zero leaked Chinese', () => {
  useEnglishLocale()

  it('renders the sidebar, top bar avatar menu, help drawer, theme menu and mobile More drawer', async () => {
    const sidebar = track(Sidebar)
    const topbar = track(defineComponent({
      setup() {
        const open = ref(false)
        return () => h(ThemeProvider, null, {
          default: () => [
            h(TopBar, { helpOpen: open.value, onOpenHelp: () => { open.value = true } }),
            h(ShellHelp, { modelValue: open.value, 'onUpdate:modelValue': value => { open.value = value } })
          ]
        })
      }
    }), { global: { stubs: { BrandMark: true } } })
    await topbar.get('[data-testid="help-entry-btn"]').trigger('click')
    const bottom = track(BottomNav)
    await bottom.get('[data-testid="bottom-nav-more"]').trigger('click')
    const themed = track(defineComponent({ setup: () => () => h(ThemeProvider, null, { default: () => h(ThemeSelector) }) }))
    await themed.get('.theme-trigger').trigger('click')
    await flushPromises()
    expect(themed.text()).toContain('Colour theme')
    expect(collectLeakedChinese(themed.element)).toEqual([])
    await topbar.get('[data-testid="topbar-account"]').trigger('click')
    await flushPromises()

    expect(sidebar.text()).toContain('Overview')
    expect(sidebar.text()).toContain('Infrastructure')
    expect(sidebar.text()).toContain('Extensions')
    expect(sidebar.text()).toContain('Plugin Center')
    expect(sidebar.text()).toContain('Alert Center')
    expect(topbar.text()).toContain('Colour theme')
    expect(topbar.text()).toContain('Sign out')
    expect(document.body.querySelector('[data-testid="more-drawer"]').textContent).toContain('Network & Relay')
    expect(document.body.querySelector('[data-testid="more-drawer"]').textContent).toContain('Observe & Alerts')
    expect(document.body.querySelector('[data-testid="help-drawer"]')).toBeTruthy()
    for (const wrapper of [sidebar, topbar, bottom]) {
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }
    expect(collectLeakedChinese(document.body)).toEqual([])
  })

  it('renders the service list, wizard and detail pages with zero leaked Chinese', async () => {
    const list = track(ServicesListPage)
    expect(list.text()).toContain('Publish Service')
    await list.findAll('[role="radio"]')[2].trigger('click')
    expect(replace).toHaveBeenCalledWith({ query: { kind: 'port' } })

    const create = track(ServiceCreatePage)
    const detail = track(ServiceDetailPage)
    expect(detail.text()).toContain('Service #12')
    for (const wrapper of [list, create, detail]) {
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }
  })

  it('renders the design system preview and beginner primitives with zero leaked Chinese', async () => {
    const preview = track(defineComponent({ setup: () => () => h(ThemeProvider, null, { default: () => h(DesignSystemPreview) }) }))
    const snippet = track(CommandSnippet, { props: { command: 'docker logs nginx-reverse-emby', label: 'Logs' } })
    const tip = track(BeginnerTip, { props: { title: 'Auto HTTPS', description: 'Handled automatically.', badge: true, dismissible: true } })
    await flushPromises()
    await preview.get('[data-testid="ds-open-drawer"]').trigger('click')
    await flushPromises()
    expect(snippet.text()).toContain('Copy')
    expect(tip.text()).toContain('Quick Tip')
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
