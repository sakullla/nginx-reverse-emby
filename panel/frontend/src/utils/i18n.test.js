import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  initLocale,
  locale,
  normalizeLocale,
  resolveInitialLocale,
  resolveLocale,
  setLocale,
  t,
  toggleLocale
} from '../i18n/index'
import { createDomTranslator, translateZhText } from '../i18n/domTranslator'
import { BRAND_NAME, BRAND_URLS, buildDocumentTitle, getBrandDocsUrl } from '../constants/brand'
import Sidebar from '../components/layout/Sidebar.vue'
import TopBar from '../components/layout/TopBar.vue'
import LoginPage from '../pages/LoginPage.vue'
import SetupWizardPage from '../pages/SetupWizardPage.vue'
import LogsPage from '../pages/LogsPage.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import SettingsAbout from '../components/settings/SettingsAbout.vue'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import InlinePluginCapabilityCard from '../components/plugins/InlinePluginCapabilityCard.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import RuleForm from '../components/RuleForm.vue'
import L4RuleForm from '../components/L4RuleForm.vue'
import CertificateForm from '../components/CertificateForm.vue'
import AgentDdnsForm from '../components/agent/AgentDdnsForm.vue'
import { ThemeProvider } from '../context/ThemeContext'

const CJK_RE = /[\u4e00-\u9fff]/

const routeState = reactive({
  name: 'dashboard',
  path: '/',
  query: {},
  meta: { title: '首页', titleKey: 'routes.dashboard' }
})

const mocks = vi.hoisted(() => ({
  routerPush: vi.fn(async () => undefined),
  routerReplace: vi.fn(async () => undefined),
  verifyToken: vi.fn(async () => true),
  fetchAgents: vi.fn(async () => [{ id: 'local', name: 'local', is_local: true, status: 'online' }]),
  fetchAgentAccessLogs: vi.fn(async () => ({ entries: [], enabled: true })),
  fetchAuditEventsPage: vi.fn(async () => ({ audit_events: [], total: 0, has_more: false, next_cursor: '' })),
  fetchSetupStatus: vi.fn(async () => ({ ok: true, setup_required: true })),
  completeSetup: vi.fn(async () => ({ panel_token: 'tok-1', register_token: 'reg-1' })),
  fetchAlertChannels: vi.fn(async () => [
    {
      id: 'ch-1',
      name: 'Ops Webhook',
      type: 'webhook',
      enabled: true,
      cooldown_seconds: 300,
      has_secret: true,
      events: ['node.offline', 'cert.renewal_failed'],
      config: { url: 'https://hooks.example.com/nre' }
    }
  ]),
  fetchAlertDeliveries: vi.fn(async () => [
    {
      id: 'del-1',
      channel_id: 'ch-1',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'node.offline',
      status: 'sent',
      attempts: 1,
      title: 'Node Offline',
      summary: 'edge-1 went offline',
      created_at: '2026-12-15T10:00:00Z'
    }
  ]),
  fetchPluginCapabilitiesStatus: vi.fn(async () => ({
    capabilities: [
      {
        plugin_id: 'waf',
        display_name: 'WAF',
        state: 'enabled',
        enabled: true,
        active_version: '1.2.0',
        ui_href: '/panel-api/plugins/waf/',
        detail_route: '/plugins/waf',
        policies: [{ policy_id: 'waf:default', label: 'Default WAF' }]
      },
      {
        plugin_id: 'ip-policy',
        display_name: 'IP Policy',
        state: 'installed_disabled',
        enabled: false,
        detail_route: '/plugins/ip-policy'
      },
      {
        plugin_id: 'rate-limit',
        display_name: 'Rate Limit',
        state: 'not_installed',
        enabled: false,
        marketplace_installable: true,
        marketplace_route: '/plugins/marketplace/rate-limit',
        install_candidate: {
          source_id: 'official',
          source_kind: 'official',
          plugin_id: 'rate-limit',
          version: '1.0.0',
          digest: 'sha256:abc'
        }
      }
    ]
  }))
}))

vi.mock('vue-router', () => ({
  routerKey: Symbol('router'),
  useRoute: () => routeState,
  useRouter: () => ({
    push: mocks.routerPush,
    replace: mocks.routerReplace,
    resolve: (path) => ({ href: path })
  }),
  RouterLink: {
    props: ['to'],
    template: '<a :href="typeof to === \'string\' ? to : to?.path"><slot /></a>'
  }
}))

vi.mock('@tanstack/vue-query', async () => {
  const { ref: vueRef } = await import('vue')
  return {
    useQuery: () => ({
      data: vueRef([]),
      isLoading: vueRef(false),
      isFetching: vueRef(false),
      isError: vueRef(false),
      isSuccess: vueRef(true),
      error: vueRef(null),
      refetch: vi.fn()
    })
  }
})

vi.mock('../api', () => ({
  verifyToken: mocks.verifyToken,
  fetchAgents: mocks.fetchAgents,
  fetchHTTPBackendProviders: vi.fn(async () => [])
}))
vi.mock('../api/access', () => ({
  logout: vi.fn(async () => undefined),
  fetchAuditEventsPage: mocks.fetchAuditEventsPage
}))
vi.mock('../api/logs', () => ({
  fetchAgentAccessLogs: mocks.fetchAgentAccessLogs
}))
vi.mock('../api/setup', () => ({
  fetchSetupStatus: mocks.fetchSetupStatus,
  completeSetup: mocks.completeSetup
}))
vi.mock('../api/alerts', async (importOriginal) => {
  const orig = await importOriginal()
  return {
    ...orig,
    fetchAlertChannels: mocks.fetchAlertChannels,
    fetchAlertDeliveries: mocks.fetchAlertDeliveries,
    createAlertChannel: vi.fn(async () => ({})),
    updateAlertChannel: vi.fn(async () => ({})),
    deleteAlertChannel: vi.fn(async () => undefined),
    testAlertChannel: vi.fn(async () => ({ status: 'sent' }))
  }
})
vi.mock('../api/plugins', () => ({
  fetchPluginCapabilitiesStatus: mocks.fetchPluginCapabilitiesStatus,
  fetchPluginPackageDetail: vi.fn(async () => ({ permissions: [] })),
  installPlugin: vi.fn(async () => ({})),
  enablePlugin: vi.fn(async () => ({}))
}))
vi.mock('../hooks/usePluginUIRoutes', () => ({
  usePluginUIRoutes: () => ({ routes: ref([]) }),
  pluginChildrenForGroup: () => []
}))
vi.mock('../context/useAccessControl', () => ({
  useAccessControl: () => ({
    actor: ref({ username: 'admin', display_name: 'Admin' }),
    refreshActor: vi.fn(async () => undefined)
  })
}))
vi.mock('../context/useAuthState', () => ({
  useAuthState: () => ({
    hasToken: ref(true),
    clearCredentials: vi.fn(),
    setToken: vi.fn()
  })
}))
vi.mock('../context/AgentContext', () => ({
  useAgent: () => ({ systemInfo: ref({}) })
}))
vi.mock('../hooks/useSystemInfo', () => ({
  useSystemInfo: () => ({
    data: ref({
      app_version: '2.0.0',
      build_time: '2026-12-16T00:00:00Z',
      local_apply_runtime: 'go',
      go_version: 'go1.25',
      role: 'master',
      local_agent_enabled: true,
      online_agents: 2,
      total_agents: 2,
      started_at: '2026-12-15T00:00:00Z',
      data_dir: '/data'
    }),
    isLoading: ref(false),
    isError: ref(false),
    error: ref(null),
    isFetching: ref(false),
    refetch: vi.fn()
  })
}))
vi.mock('../hooks/useRules', () => ({
  formatRuleMutationError: (e) => e,
  useCreateRule: () => ({ isPending: ref(false), mutateAsync: vi.fn() }),
  useUpdateRule: () => ({ isPending: ref(false), mutateAsync: vi.fn() })
}))
vi.mock('../hooks/useL4Rules', () => ({
  useCreateL4Rule: () => ({ isPending: ref(false), mutateAsync: vi.fn() }),
  useUpdateL4Rule: () => ({ isPending: ref(false), mutateAsync: vi.fn() })
}))
vi.mock('../hooks/useRelayListeners', () => ({
  useAllRelayListeners: () => ({ data: ref([]) })
}))
vi.mock('../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({ data: ref([]) })
}))
vi.mock('../hooks/useCertificates', () => ({
  useCreateCertificate: () => ({ isPending: ref(false), mutateAsync: vi.fn() }),
  useUpdateCertificate: () => ({ isPending: ref(false), mutateAsync: vi.fn() })
}))
vi.mock('../router', () => ({
  markSetupCompleted: vi.fn()
}))

const mountedWrappers = []

function trackMount(component, options = {}) {
  const wrapper = mount(component, options)
  mountedWrappers.push(wrapper)
  return wrapper
}

function collectLeakedChinese(rootEl) {
  const leaks = []
  if (!rootEl) return leaks

  const walk = (node) => {
    if (!node) return
    if (node.nodeType === 3) {
      const parent = node.parentElement
      // Allow the intentional "中文" label inside the language switcher button itself.
      if (parent && parent.closest('[data-locale="zh-CN"]')) return
      const text = (node.nodeValue || '').trim()
      if (text && CJK_RE.test(text)) {
        leaks.push(`text: ${text}`)
      }
      return
    }
    if (node.nodeType !== 1) return
    if (node.tagName === 'SCRIPT' || node.tagName === 'STYLE') return

    for (const attr of ['placeholder', 'title', 'aria-label', 'alt']) {
      if (node.getAttribute('data-locale') === 'zh-CN' && attr === 'title') continue
      const val = (node.getAttribute(attr) || '').trim()
      if (val && CJK_RE.test(val)) {
        leaks.push(`${attr}: ${val}`)
      }
    }
    for (const child of node.childNodes) {
      walk(child)
    }
  }

  walk(rootEl)
  return leaks
}

beforeEach(() => {
  localStorage.clear()
  setLocale('zh-CN', { persist: false })
  routeState.name = 'dashboard'
  routeState.path = '/'
  routeState.query = {}
  routeState.meta = { title: '首页', titleKey: 'routes.dashboard' }
})

afterEach(() => {
  while (mountedWrappers.length) {
    mountedWrappers.pop().unmount()
  }
  document.body.innerHTML = ''
  localStorage.clear()
  setLocale('zh-CN', { persist: false })
})

describe('Brand unification', () => {
  it('centralizes NRE brand constants and builds unified document titles', () => {
    expect(BRAND_NAME).toBe('NRE')
    expect(buildDocumentTitle('')).toBe('NRE')
    expect(buildDocumentTitle('Dashboard')).toBe('Dashboard · NRE')
    expect(buildDocumentTitle('首页')).toBe('首页 · NRE')
    expect(BRAND_URLS.repo).toBe('https://github.com/sakullla/nginx-reverse-emby')
    expect(getBrandDocsUrl('zh-CN')).toBe('https://sakullla.github.io/nginx-reverse-emby/')
    expect(getBrandDocsUrl('en-US')).toBe('https://sakullla.github.io/nginx-reverse-emby/en/')
  })

  it('keeps application-name meta for deploy-compose compatibility and removes Nginx Proxy in index.html', () => {
    const html = readFileSync(resolve('index.html'), 'utf8')
    expect(html).toContain('<meta name="application-name" content="Nginx Reverse Emby Panel">')
    expect(html).toContain('<title>NRE</title>')
    expect(html).not.toContain('Nginx Proxy')
  })
})

describe('i18n locale resolution & persistence', () => {
  it('normalizes zh and en variants and returns null for unknown values', () => {
    expect(normalizeLocale('en')).toBe('en-US')
    expect(normalizeLocale('en-GB')).toBe('en-US')
    expect(normalizeLocale('en_US')).toBe('en-US')
    expect(normalizeLocale('zh')).toBe('zh-CN')
    expect(normalizeLocale('zh-TW')).toBe('zh-CN')
    expect(normalizeLocale('fr-FR')).toBeNull()
    expect(normalizeLocale('')).toBeNull()
  })

  it('resolves localStorage.nre_locale first, then browser language, then zh-CN fallback', () => {
    localStorage.setItem(LOCALE_STORAGE_KEY, 'en-US')
    expect(resolveLocale({ browserLanguage: 'zh-CN', isTestEnv: false })).toBe('en-US')

    localStorage.removeItem(LOCALE_STORAGE_KEY)
    expect(resolveLocale({ browserLanguage: 'en-GB', isTestEnv: false })).toBe('en-US')
    expect(resolveLocale({ browserLanguage: 'zh-Hans-CN', isTestEnv: false })).toBe('zh-CN')
    expect(resolveLocale({ browserLanguage: 'ja-JP', isTestEnv: false })).toBe(DEFAULT_LOCALE)
    expect(resolveInitialLocale('en-AU')).toBe('en-US')
    expect(resolveInitialLocale('de-DE')).toBe('zh-CN')
  })

  it('setLocale persists localStorage.nre_locale and updates <html lang>', () => {
    expect(setLocale('en-US')).toBe('en-US')
    expect(locale.value).toBe('en-US')
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
    expect(t('nav.httpRules')).toBe('HTTP Rules')

    expect(toggleLocale()).toBe('zh-CN')
    expect(locale.value).toBe('zh-CN')
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('zh-CN')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(t('nav.httpRules')).toBe('HTTP 规则')
  })

  it('initLocale eagerly persists initial resolved locale for same-origin plugin iframes', () => {
    localStorage.removeItem(LOCALE_STORAGE_KEY)
    const resolved = initLocale({ persist: true, browserLanguage: 'en-US', isTestEnv: false })
    expect(resolved).toBe('en-US')
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
  })
})

describe('Sidebar group key migration & language toggles', () => {
  it('migrates legacy Chinese sidebar_open_groups keys to stable traffic/infra/plugins keys', async () => {
    localStorage.setItem('sidebar_open_groups', JSON.stringify(['流量管理', '插件']))
    const sidebar = trackMount(Sidebar)
    await flushPromises()

    expect(JSON.parse(localStorage.getItem('sidebar_open_groups'))).toEqual(['traffic', 'plugins'])

    const trafficBtn = sidebar.findAll('button.nav-group__header').find((b) => b.text().includes('流量管理'))
    const infraBtn = sidebar.findAll('button.nav-group__header').find((b) => b.text().includes('基础设施'))
    const pluginsBtn = sidebar.findAll('button.nav-group__header').find((b) => b.text().includes('插件'))
    expect(trafficBtn.attributes('aria-expanded')).toBe('true')
    expect(infraBtn.attributes('aria-expanded')).toBe('false')
    expect(pluginsBtn.attributes('aria-expanded')).toBe('true')

    // Toggling persists non-localized keys even after switching to en-US
    setLocale('en-US')
    await nextTick()
    const enTrafficBtn = sidebar.findAll('button.nav-group__header').find((b) => b.text().includes('Traffic'))
    expect(enTrafficBtn.attributes('aria-expanded')).toBe('true')
    await enTrafficBtn.trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_open_groups'))).toEqual(['plugins'])
  })

  it('switches language via TopBar language switcher', async () => {
    const wrapper = trackMount(TopBar, {
      props: { compact: true },
      global: { stubs: { ThemeSelector: true, BrandMark: true } }
    })

    expect(wrapper.find('.topbar__name').text()).toBe('NRE')
    await wrapper.get('[data-testid="lang-option-en-US"]').trigger('click')
    await nextTick()

    expect(locale.value).toBe('en-US')
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('switches language via SettingsGeneral preference section', async () => {
    const wrapper = trackMount(ThemeProvider, {
      slots: { default: SettingsGeneral }
    })

    await wrapper.get('[data-testid="settings-lang-en-US"]').trigger('click')
    await nextTick()

    expect(locale.value).toBe('en-US')
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
    expect(wrapper.text()).toContain('Interface Language')
    expect(wrapper.text()).toContain('Appearance Theme')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})

describe('DOM translator reversibility', () => {
  it('translates exact Chinese phrases and attributes in en-US and restores zh-CN cleanly', () => {
    const container = document.createElement('div')
    container.innerHTML = '<h2 title="规则配置分区">基础配置</h2><input placeholder="留空表示单端口" /><span>已选 3 项</span>'
    document.body.appendChild(container)

    const translator = createDomTranslator(container)
    translator.apply('en-US')
    expect(container.querySelector('h2').textContent).toBe('Basic')
    expect(container.querySelector('h2').getAttribute('title')).toBe('Rule configuration sections')
    expect(container.querySelector('input').getAttribute('placeholder')).toBe('Leave blank for a single port')
    expect(container.querySelector('span').textContent).toBe('3 selected')

    translator.apply('zh-CN')
    expect(container.querySelector('h2').textContent).toBe('基础配置')
    expect(container.querySelector('h2').getAttribute('title')).toBe('规则配置分区')
    expect(container.querySelector('input').getAttribute('placeholder')).toBe('留空表示单端口')
    expect(container.querySelector('span').textContent).toBe('已选 3 项')
    translator.disconnect()
  })

  it('does not partially rewrite unknown sentences into Chinglish', () => {
    const unknown = '某个未收录的自定义中文提示'
    expect(translateZhText(unknown)).toBe(unknown)
  })
})

describe('en-US rendering with zero leaked Chinese across key views', () => {
  beforeEach(() => {
    setLocale('en-US')
  })

  it('renders LoginPage in en-US with unified NRE brand and zero Chinese leaks', async () => {
    const wrapper = trackMount(LoginPage)
    await wrapper.find('.token-help__toggle').trigger('click')
    await nextTick()

    expect(wrapper.text()).toContain('Sign in to NRE')
    expect(wrapper.text()).not.toContain('Nginx Proxy')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders SetupWizardPage in en-US with zero Chinese leaks', async () => {
    const wrapper = trackMount(SetupWizardPage)
    await flushPromises()
    await wrapper.get('[data-testid="setup-mode-custom"]').setValue(true)
    await nextTick()

    expect(wrapper.text()).toContain('Initial Setup Wizard')
    expect(wrapper.text()).toContain('Complete Setup')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders Sidebar and TopBar in en-US with zero Chinese leaks', async () => {
    routeState.name = 'rules'
    routeState.path = '/rules'
    routeState.meta = { title: 'HTTP 规则', titleKey: 'routes.rules' }

    const sidebar = trackMount(Sidebar)
    const topbar = trackMount(TopBar, {
      global: { stubs: { ThemeSelector: true, BrandMark: true } }
    })
    await flushPromises()

    expect(sidebar.text()).toContain('NRE')
    expect(sidebar.text()).toContain('HTTP Rules')
    expect(sidebar.text()).toContain('Log Center'.replace('Log Center', 'Logs'))
    expect(sidebar.text()).not.toContain('Nginx Proxy')
    expect(topbar.text()).toContain('Traffic')
    expect(topbar.text()).toContain('HTTP Rules')
    expect(collectLeakedChinese(sidebar.element)).toEqual([])
    expect(collectLeakedChinese(topbar.element)).toEqual([])
  })

  it('renders LogsPage (access & audit tabs) in en-US with zero Chinese leaks', async () => {
    const wrapper = trackMount(LogsPage)
    await flushPromises()

    expect(wrapper.text()).toContain('Log Center')
    expect(wrapper.text()).toContain('Proxy Access Logs')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Global Audit Logs')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders SettingsAlerts and SettingsAbout in en-US with zero Chinese leaks', async () => {
    const alerts = trackMount(SettingsAlerts)
    await flushPromises()
    expect(alerts.text()).toContain('Alert Notifications')
    expect(alerts.text()).toContain('Delivery History')
    expect(collectLeakedChinese(alerts.element)).toEqual([])

    await alerts.get('[data-testid="alert-create-btn"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(document.body)).toEqual([])

    const about = trackMount(SettingsAbout)
    await flushPromises()
    expect(about.find('.about-identity__name').text()).toBe('NRE')
    expect(about.text()).not.toContain('Nginx Reverse Emby')
    expect(about.get('[data-testid="about-docs-link"]').attributes('href')).toBe('https://sakullla.github.io/nginx-reverse-emby/en/')
    expect(collectLeakedChinese(about.element)).toEqual([])
  })

  it('renders InlinePluginCapabilityCard, BulkActionBar, and ConfirmDialog in en-US with zero Chinese leaks', async () => {
    const cap = trackMount(InlinePluginCapabilityCard, {
      props: {
        pluginIds: ['waf', 'ip-policy', 'rate-limit'],
        bindable: true
      }
    })
    await flushPromises()
    expect(cap.text()).toContain('Official Plugin Capabilities')
    expect(cap.text()).toContain('One-Click Install')
    expect(cap.text()).toContain('One-Click Enable')
    expect(cap.text()).toContain('Bind Policy')
    expect(collectLeakedChinese(cap.element)).toEqual([])

    const bulk = trackMount(BulkActionBar, {
      props: { count: 3, showSelectAll: true }
    })
    expect(bulk.text()).toContain('3 selected')
    expect(collectLeakedChinese(bulk.element)).toEqual([])

    const dialog = trackMount(ConfirmDialog, {
      props: { modelValue: true, message: '确定要删除以下项目吗？' }
    })
    await nextTick()
    expect(collectLeakedChinese(document.body)).toEqual([])
    dialog.unmount()
  })

  it('renders RuleForm across all tabs in en-US with zero Chinese leaks', async () => {
    const wrapper = trackMount(RuleForm, {
      props: { agentId: 'local' }
    })
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('Basic')
    expect(wrapper.text()).toContain('Frontend URL')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-tab="headers"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('Proxy Behavior')
    expect(wrapper.text()).toContain('HTTP Basic Auth')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-tab="relay"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('Relay Chain')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders L4RuleForm across all tabs in en-US with zero Chinese leaks', async () => {
    const wrapper = trackMount(L4RuleForm, {
      props: { agentId: 'local' }
    })
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('Listen Entry')
    expect(wrapper.text()).toContain('Operating Mode')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-tab="protocol"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('Decode PROXY Protocol')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-tab="relay"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('Relay Chain')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders CertificateForm and AgentDdnsForm in en-US with zero Chinese leaks', async () => {
    const certForm = trackMount(CertificateForm, {
      props: { agentId: 'local' }
    })
    await flushPromises()
    await nextTick()
    expect(certForm.text()).toContain('Purpose Template')
    expect(certForm.text()).toContain('Domain / IP')
    expect(collectLeakedChinese(certForm.element)).toEqual([])

    const ddnsForm = trackMount(AgentDdnsForm, {
      props: {
        modelValue: {
          enabled: true,
          domain: 'edge.example.com',
          ipv4: { enabled: true, source: 'public_probe', interface: '' },
          ipv6: { enabled: false, source: 'public_probe', interface: '' }
        },
        status: null,
        saving: false
      }
    })
    await flushPromises()
    await nextTick()
    expect(ddnsForm.text()).toContain('Enable DDNS')
    expect(ddnsForm.text()).toContain('Multi-DNS Credential Center')
    expect(collectLeakedChinese(ddnsForm.element)).toEqual([])
  })
})
