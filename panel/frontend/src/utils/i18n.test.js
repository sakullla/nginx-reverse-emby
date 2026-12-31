import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { h, nextTick, reactive, ref } from 'vue'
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
import ShellLocation from '../components/layout/ShellLocation.vue'
import LoginPage from '../pages/LoginPage.vue'
import SetupWizardPage from '../pages/SetupWizardPage.vue'
import LogsPage from '../pages/LogsPage.vue'
import NotificationsPage from '../pages/NotificationsPage.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import SettingsAbout from '../components/settings/SettingsAbout.vue'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import InlinePluginCapabilityCard from '../components/plugins/InlinePluginCapabilityCard.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import CertificateForm from '../components/CertificateForm.vue'
import AgentDdnsForm from '../components/agent/AgentDdnsForm.vue'
import RelayListenerForm from '../components/RelayListenerForm.vue'
import ServiceSettingsEditor from '../components/service/editor/ServiceSettingsEditor.vue'
import ServiceCard from '../components/service/list/ServiceCard.vue'
import ServiceDeleteModal from '../components/service/list/ServiceDeleteModal.vue'
import ServiceOverviewTab from '../components/service/detail/ServiceOverviewTab.vue'
import PkiHealthOverview from '../components/pki/PkiHealthOverview.vue'
import PkiAuthorityPanel from '../components/pki/PkiAuthorityPanel.vue'
import ExportPanel from '../components/settings/data-mgmt/ExportPanel.vue'
import MigrationReportSection from '../components/settings/data-mgmt/MigrationReportSection.vue'
import { fetchSystemInfo as fetchDevMockSystemInfo } from '../api/devMocks/areas/system.js'
import TrafficBar from '../components/traffic/TrafficBar.vue'
import TrafficSummaryCards from '../components/traffic/TrafficSummaryCards.vue'
import { servicePathInfo, serviceCertificateInfo, formatTrafficDisplay } from '../components/service/list/servicePresenter.js'
import { buildDiagnosticConclusion } from './diagnosticConclusion.js'
import { timeAgoLong } from './agentHelpers.js'
import { cpuUsage } from './agentMetrics.js'
import { certExpiryInfo } from './certExpiry.js'
import { describePluginPermission } from './pluginPermissions.js'
import { pluginOperationKindLabel, pluginOperationStatusLabel } from './pluginOperationLabels.js'
import { repositorySourceStatus } from './pluginSourceStatus.js'
import { pluginRiskNotices } from '../api/pluginSecurity.js'
import { ThemeProvider } from '../context/ThemeContext'
import { CJK_RE, collectLeakedChinese } from '../test/zeroLeak'
import zhCNMessages, { localeModuleNames as zhModuleNames } from '../i18n/locales/zh-CN'
import enUSMessages, { localeModuleNames as enModuleNames } from '../i18n/locales/en-US'
import { PREFERENCE_DEFINITIONS, normalizeTrafficView } from '../preferences/definitions'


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
  fetchRules: vi.fn(async () => [{ id: 1, frontend_url: 'https://emby.example.com' }]),
  fetchL4Rules: vi.fn(async () => [{ id: 2, protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565 }]),
  fetchAgentAccessLogs: vi.fn(async () => ({
    entries: [
      {
        timestamp: '2026-12-16T10:00:00Z',
        protocol: 'http',
        rule_id: 1,
        client_ip: '203.0.113.10',
        method: 'GET',
        host: 'emby.example.com',
        path: '/System/Info',
        upstream: 'http://192.168.1.10:8096',
        status: 200,
        outcome: 'ok',
        duration_ms: 42,
        bytes_in: 512,
        bytes_out: 4096
      }
    ],
    enabled: true,
    total: 1,
    truncated: false
  })),
  fetchAgentRuntimeLogs: vi.fn(async () => ({
    entries: [
      {
        timestamp: '2026-12-16T10:01:00Z',
        level: 'error',
        source: 'http-proxy',
        message: 'upstream dial timeout after 5000ms'
      }
    ],
    enabled: true,
    total: 1,
    truncated: false
  })),
  fetchAuditEventsPage: vi.fn(async () => ({
    audit_events: [
      {
        id: 'evt-1',
        created_at: '2026-12-16T10:02:00Z',
        actor_id: 'admin',
        action: 'alert_delivery.clear',
        target_kind: 'alert_delivery',
        target_id: 'all',
        result: 'succeeded',
        metadata: { deleted: 2, source: 'panel' }
      }
    ],
    total: 1,
    page: 1,
    limit: 50,
    total_pages: 1,
    has_more: false,
    next_cursor: ''
  })),
  clearAuditEvents: vi.fn(async () => ({ ok: true, deleted: 1 })),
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
    },
    {
      id: 'del-2',
      channel_id: 'ch-1',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'cert.renewal_failed',
      status: 'failed',
      attempts: 3,
      title: 'Certificate Renewal Failed',
      summary: 'ACME challenge failed for media.example.com',
      error_message: 'HTTP 502 Bad Gateway from webhook endpoint',
      created_at: '2026-12-16T08:30:00Z'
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
        plugin_id: 'cloudflare-dns',
        display_name: 'DNS',
        state: 'installed_disabled',
        enabled: false,
        detail_route: '/plugins/cloudflare-dns'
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

vi.mock('@tanstack/vue-query', async (importOriginal) => {
  const { ref: vueRef } = await import('vue')
  const actual = await importOriginal()
  const pageState = () => ({
    data: vueRef({ pages: [], pageParams: [] }),
    isLoading: vueRef(false),
    isFetching: vueRef(false),
    isFetchingNextPage: vueRef(false),
    isError: vueRef(false),
    error: vueRef(null),
    hasNextPage: vueRef(false),
    fetchNextPage: vi.fn(),
    refetch: vi.fn()
  })
  return {
    // QueryClient stays real (TopBar's local client); hooks are inert.
    QueryClient: actual.QueryClient,
    useInfiniteQuery: pageState,
    useQueries: () => vueRef([]),
    useQueryClient: () => new actual.QueryClient(),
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
  // Node pickers and the logs page resolve nodes through /agents/options.
  fetchAgentOptions: vi.fn(async (params = {}) => {
    const rows = ((await mocks.fetchAgents()) || [])
      .filter((agent) => !Array.isArray(params.ids) || params.ids.includes(agent.id))
    return { items: rows.map((agent) => ({ id: agent.id, name: agent.name, status: agent.status, online: agent.status !== 'offline' })), total: rows.length }
  }),
  fetchRules: mocks.fetchRules,
  fetchL4Rules: mocks.fetchL4Rules,
  fetchHTTPBackendProviders: vi.fn(async () => [])
}))
vi.mock('../api/access', () => ({
  logout: vi.fn(async () => undefined),
  fetchAuditEventsPage: mocks.fetchAuditEventsPage,
  clearAuditEvents: mocks.clearAuditEvents
}))
vi.mock('../api/logs', () => ({
  fetchAgentAccessLogs: mocks.fetchAgentAccessLogs,
  fetchAgentRuntimeLogs: mocks.fetchAgentRuntimeLogs
}))
vi.mock('../api/setup', () => ({
  fetchSetupStatus: mocks.fetchSetupStatus,
  completeSetup: mocks.completeSetup
}))
vi.mock('../api/alerts', async (importOriginal) => {
  const orig = await importOriginal()
  return {
    ...orig,
    fetchAlertRules: vi.fn(async () => [
      {
        id: 'alr-1',
        name: 'Core CPU High',
        enabled: true,
        trigger_type: 'node.cpu_high',
        condition: { threshold_percent: 85, duration_seconds: 300, hysteresis_percent: 5 },
        scope: { mode: 'all' },
        severity: 'warning',
        channel_ids: ['ch-1'],
        cooldown_seconds: 600,
        notify_recovery: true,
        quiet_hours: { enabled: false },
        firing_count: 0
      }
    ]),
    createAlertRule: vi.fn(async () => ({})),
    updateAlertRule: vi.fn(async () => ({})),
    deleteAlertRule: vi.fn(async () => undefined),
    testAlertRule: vi.fn(async () => ({ rule_id: 'alr-1', rule_name: 'Core CPU High', deliveries: [] })),
    fetchAlertChannels: mocks.fetchAlertChannels,
    fetchAlertDeliveries: mocks.fetchAlertDeliveries,
    createAlertChannel: vi.fn(async () => ({})),
    updateAlertChannel: vi.fn(async () => ({})),
    deleteAlertChannel: vi.fn(async () => undefined),
    testAlertChannel: vi.fn(async () => ({ status: 'sent' })),
    clearAlertDeliveries: vi.fn(async () => ({ ok: true, deleted: 2 }))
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
vi.mock('../hooks/useRelayListeners', () => ({
  useCreateRelayListener: () => ({ isPending: ref(false), mutateAsync: vi.fn() }),
  useUpdateRelayListener: () => ({ isPending: ref(false), mutateAsync: vi.fn() })
}))
vi.mock('../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({ data: ref([]) })
}))
vi.mock('../hooks/useCertificates', () => ({
  useCertificates: () => ({ data: ref([]) }),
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

const zhModules = import.meta.glob('../i18n/locales/modules/*.zh-CN.js', { eager: true, import: 'default' })
const enModules = import.meta.glob('../i18n/locales/modules/*.en-US.js', { eager: true, import: 'default' })

// Paths are arrays: some keys contain dots (e.g. event ids like "node.offline").
function leafEntries(obj, prefix = []) {
  return Object.entries(obj || {}).flatMap(([key, value]) => {
    const path = [...prefix, key]
    return value && typeof value === 'object' && !Array.isArray(value) ? leafEntries(value, path) : [[path, value]]
  })
}

function lookup(messages, path) {
  return path.reduce((node, part) => (node == null ? undefined : node[part]), messages)
}

describe('locale modules are merged automatically', () => {
  it('discovers every module file for both locales without editing the locale entry files', () => {
    expect(zhModuleNames).toEqual(enModuleNames)
    expect(zhModuleNames).toEqual(expect.arrayContaining(['shell', 'alertsCenter', 'logsCenter']))
    expect(zhModuleNames).toHaveLength(Object.keys(zhModules).length)
  })

  it.each([
    ['zh-CN', zhModules, zhCNMessages],
    ['en-US', enModules, enUSMessages]
  ])('exposes each %s module leaf through the merged messages with no cross-module conflicts', (_, modules, merged) => {
    const owners = new Map()
    const conflicts = []
    for (const [file, module] of Object.entries(modules)) {
      for (const [path, value] of leafEntries(module)) {
        const key = JSON.stringify(path)
        if (owners.has(key) && owners.get(key).value !== value) {
          conflicts.push(`${path.join('.')}: ${owners.get(key).file} vs ${file}`)
        }
        owners.set(key, { file, value })
        expect(lookup(merged, path), path.join('.')).toBe(value)
      }
    }
    expect(conflicts).toEqual([])
  })

  it('lets the shell module refine base keys while keeping untouched base keys', () => {
    setLocale('zh-CN', { persist: false })
    expect(t('routes.dashboard')).toBe('概览')
    expect(t('shell.nav.services')).toBe('服务')
    expect(t('common.confirm')).toBe('确认')
    expect(t('settings.general.trafficViewRules')).toBe('按服务')
    expect(t('settings.general.trafficViewDesc')).toContain('按服务')
    expect(t('settings.general.trafficViewDesc')).not.toContain('按规则')
    setLocale('en-US', { persist: false })
    expect(t('shell.nav.advanced')).toBe('Advanced')
    expect(t('themes.accents.graphite')).toBe('Graphite')
    expect(t('settings.general.trafficViewRules')).toBe('By Service')
    expect(t('settings.general.trafficViewDesc')).toContain('by service')
    expect(t('settings.general.trafficViewDesc')).not.toContain('by rule')

    const trafficDef = PREFERENCE_DEFINITIONS.find((item) => item.key === 'dashboard.trafficView')
    expect(trafficDef?.description).toContain('按服务')
    expect(trafficDef?.options).toEqual([
      { value: 'nodes', label: '按节点' },
      { value: 'rules', label: '按服务' }
    ])
    expect(normalizeTrafficView('rules')).toBe('rules')
    expect(normalizeTrafficView('business')).toBe('rules')
    expect(normalizeTrafficView('services')).toBe('rules')
    expect(normalizeTrafficView('nodes')).toBe('nodes')
  })

  it('returns service_center_migration preview data from devMocks fetchSystemInfo and renders without Chinese leaks in en-US', async () => {
    const info = await fetchDevMockSystemInfo()
    expect(info.service_center_migration).toBeTruthy()
    expect(info.service_center_migration.report.services).toBeGreaterThan(0)
    expect(info.service_center_migration.backups.archive).toContain('pre-service-center')

    const zh = trackMount(MigrationReportSection, { props: { record: info.service_center_migration } })
    await flushPromises()
    expect(zh.find('[data-testid="migration-report-card"]').exists()).toBe(true)
    expect(zh.text()).toContain('服务中心升级迁移报告')

    setLocale('en-US', { persist: false })
    const en = trackMount(MigrationReportSection, { props: { record: info.service_center_migration } })
    await flushPromises()
    await en.get('[data-testid="migration-report-toggle"]').trigger('click')
    expect(collectLeakedChinese(en.element)).toEqual([])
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

describe('Sidebar group persistence & language toggles', () => {
  it('persists collapsed groups by stable keys independent of the active locale', async () => {
    const sidebar = trackMount(Sidebar)
    await flushPromises()

    const headers = sidebar.findAll('button.nav-section__header')
    expect(headers).toHaveLength(3)
    const pluginsBtn = sidebar.get('[data-nav-group-toggle="plugins"]')
    const infraBtn = sidebar.get('[data-nav-group-toggle="infrastructure"]')
    expect(pluginsBtn.text().trim()).toBe('扩展')
    expect(infraBtn.text()).toContain('基础设施')
    expect(pluginsBtn.attributes('aria-expanded')).toBe('true')
    expect(infraBtn.attributes('aria-expanded')).toBe('true')

    await pluginsBtn.trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups')).sort()).toEqual(['plugins'])

    setLocale('en-US')
    await nextTick()
    const enPlugins = sidebar.get('[data-nav-group-toggle="plugins"]')
    const enInfra = sidebar.get('[data-nav-group-toggle="infrastructure"]')
    expect(enPlugins.text()).toContain('Extensions')
    expect(enInfra.text()).toContain('Infrastructure')
    expect(enPlugins.attributes('aria-expanded')).toBe('false')
    expect(enInfra.attributes('aria-expanded')).toBe('true')

    await enInfra.trigger('click')
    expect(JSON.parse(localStorage.getItem('sidebar_collapsed_groups')).sort()).toEqual(['infrastructure', 'plugins'])
    expect(enInfra.attributes('aria-expanded')).toBe('false')
  })

  it('switches language via the TopBar account menu', async () => {
    const wrapper = trackMount(ThemeProvider, {
      slots: { default: () => h(TopBar) },
      attachTo: document.body,
      global: { stubs: { BrandMark: true } }
    })

    expect(wrapper.find('.topbar__name').text()).toBe('NRE')
    await wrapper.get('[data-testid="topbar-account"]').trigger('click')
    await flushPromises()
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
    expect(wrapper.get('[data-testid="pref-appearance"] h2').text()).toBe('Appearance')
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

  it('prunes removed and disconnected nodes while en-US stays active', async () => {
    const container = document.createElement('div')
    document.body.appendChild(container)
    const translator = createDomTranslator(container)
    translator.apply('en-US')

    const child = document.createElement('div')
    child.setAttribute('title', '基础配置')
    child.textContent = '基础配置'
    container.appendChild(child)
    await nextTick()
    translator.apply('en-US')

    expect(child.textContent).toBe('Basic')
    expect(translator.getTrackedCounts().textNodes).toBeGreaterThan(0)
    expect(translator.getTrackedCounts().elements).toBeGreaterThan(0)

    child.remove()
    await nextTick()
    translator.apply('en-US')

    expect(translator.getTrackedCounts()).toEqual({ textNodes: 0, elements: 0 })
    translator.disconnect()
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

    expect(wrapper.text()).toContain('Set up your console')
    expect(wrapper.text()).toContain('Create access tokens')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders Sidebar, TopBar and the announced location in en-US with zero Chinese leaks', async () => {
    routeState.name = 'relay-listeners'
    routeState.path = '/relay-listeners'
    routeState.meta = { title: 'Relay 监听器', titleKey: 'routes.relayListeners' }

    const sidebar = trackMount(Sidebar)
    const topbar = trackMount(TopBar, {
      global: { stubs: { ThemeSelector: true, BrandMark: true } }
    })
    const location = trackMount(ShellLocation)
    await flushPromises()

    expect(sidebar.text()).toContain('NRE')
    expect(sidebar.text()).toContain('Services')
    expect(sidebar.text()).toContain('Alerts')
    expect(sidebar.text()).toContain('Logs')
    expect(sidebar.text()).toContain('Network & Relay')
    expect(sidebar.text()).not.toContain('HTTP Rules')
    expect(sidebar.text()).not.toContain('Nginx Proxy')
    expect(location.text()).toContain('Infrastructure')
    expect(location.text()).toContain('Relay Listeners')
    expect(collectLeakedChinese(location.element)).toEqual([])
    expect(collectLeakedChinese(sidebar.element)).toEqual([])
    expect(collectLeakedChinese(topbar.element)).toEqual([])
  })

  it('renders 3-tab LogsPage (access, runtime, audit) and LogDetailDrawer in en-US with zero Chinese leaks', async () => {
    const wrapper = trackMount(LogsPage)
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('Log Center')
    expect(wrapper.findAll('[role="tab"]').map(tab => tab.text())).toEqual(['Access', 'Runtime', 'Audit'])
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Proxy Access Log Details')
    expect(collectLeakedChinese(document.body)).toEqual([])
    await document.body.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('upstream dial timeout')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="runtime-log-row"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Node Runtime Log Details')
    expect(collectLeakedChinese(document.body)).toEqual([])
    await document.body.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('alert_delivery.clear')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Audit Event Details')
    expect(collectLeakedChinese(document.body)).toEqual([])
  })

  it('renders NotificationsPage, SettingsAlerts (drawers & confirm), and SettingsAbout in en-US with zero Chinese leaks', async () => {
    const notifications = trackMount(NotificationsPage)
    await flushPromises()
    await nextTick()
    expect(notifications.text()).toContain('Alert Center')
    expect(notifications.get('[role="tab"][aria-selected="true"]').text()).toBe('Alert Rules')
    expect(collectLeakedChinese(notifications.element)).toEqual([])

    await notifications.get('[data-testid="alert-create-btn"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Live Rule Summary')
    expect(collectLeakedChinese(document.body)).toEqual([])
    notifications.unmount()

    const alerts = trackMount(SettingsAlerts, { props: { embedded: true } })
    await flushPromises()
    await nextTick()
    expect(alerts.text()).toContain('Alert Notifications')
    expect(alerts.get('[role="tab"][aria-selected="true"]').text()).toBe('Channels')
    await alerts.get('[data-testid="alert-create-btn"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Delivery rules')
    expect(collectLeakedChinese(document.body)).toEqual([])
    await alerts.get('[role="tab"][data-value="deliveries"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(alerts.element)).toEqual([])

    const deliveryRows = alerts.findAll('[data-testid="alert-delivery-row"]')
    expect(deliveryRows.length).toBeGreaterThanOrEqual(2)
    await deliveryRows[1].trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Delivery Details')
    expect(document.body.textContent).toContain('Error Diagnostics (Redacted)')
    expect(collectLeakedChinese(document.body)).toEqual([])
    alerts.unmount()

    const clearAlerts = trackMount(SettingsAlerts, { props: { initialView: 'deliveries' } })
    await flushPromises()
    await clearAlerts.get('[data-testid="list-more-trigger"]').trigger('click')
    await nextTick()
    document.body.querySelector('[data-testid="list-more-item-clear"]').click()
    await nextTick()
    expect(document.body.textContent).toContain('Clear Delivery History')
    expect(collectLeakedChinese(document.body)).toEqual([])
    clearAlerts.unmount()

    const about = trackMount(SettingsAbout)
    await flushPromises()
    expect(about.get('[data-testid="about-system"] h2').text()).toMatch(/^NRE\b/)
    expect(about.text()).not.toContain('Nginx Reverse Emby')
    expect(about.get('[data-testid="about-docs-link"]').attributes('href')).toBe('https://sakullla.github.io/nginx-reverse-emby/en/')
    expect(collectLeakedChinese(about.element)).toEqual([])
  })

  it('renders InlinePluginCapabilityCard, BulkActionBar, and ConfirmDialog in en-US with zero Chinese leaks', async () => {
    const cap = trackMount(InlinePluginCapabilityCard, {
      props: {
        pluginIds: ['waf', 'cloudflare-dns', 'rate-limit'],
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

  it('renders ServiceSettingsEditor across web and port services in en-US with zero Chinese leaks', async () => {
    const webService = {
      id: 1,
      kind: 'web',
      name: 'Emby Media',
      entry_agent_id: 'local',
      enabled: true,
      entry: { frontend_url: 'https://emby.example.com', redirect_http_to_https: true },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: {}
    }
    const webWrapper = trackMount(ServiceSettingsEditor, {
      props: { mode: 'edit', service: webService, agents: [{ id: 'local', name: 'local', status: 'online' }] }
    })
    await flushPromises()
    await nextTick()
    expect(webWrapper.text()).toContain('Advanced settings')
    expect(collectLeakedChinese(webWrapper.element)).toEqual([])

    const portService = {
      id: 2,
      kind: 'port',
      name: 'Game Server',
      entry_agent_id: 'local',
      enabled: true,
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' },
      backends: [{ host: '127.0.0.1', port: 25565 }],
      load_balancing: { strategy: 'round_robin' },
      routing: { path_mode: 'auto' },
      options: {}
    }
    const portWrapper = trackMount(ServiceSettingsEditor, {
      props: { mode: 'edit', service: portService, agents: [{ id: 'local', name: 'local', status: 'online' }] }
    })
    await flushPromises()
    await nextTick()
    expect(portWrapper.text()).toContain('Advanced settings')
    expect(collectLeakedChinese(portWrapper.element)).toEqual([])
  })

  it('renders CertificateForm and AgentDdnsForm in en-US with zero Chinese leaks', async () => {
    const certForm = trackMount(CertificateForm, {
      props: { agentId: 'local' }
    })
    await flushPromises()
    await nextTick()
    expect(certForm.text()).toContain('Issuance Mode')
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

  it('uses accurate context-sensitive labels in en-US (Services, Off, Enabled)', async () => {
    expect(t('nav.services')).toBe('Services')
    expect(t('common.enabled')).toBe('Enabled')
    expect(t('common.disabled')).toBe('Disabled')

    const relayForm = trackMount(RelayListenerForm, {
      props: { agentId: 'local' }
    })
    await flushPromises()
    await nextTick()
    const transportTab = relayForm.find('[data-tab="transport"]')
    if (transportTab.exists()) {
      await transportTab.trigger('click')
      await nextTick()
    }
    expect(relayForm.text()).toContain('Off')
    expect(relayForm.text()).not.toContain('Close')
    expect(collectLeakedChinese(relayForm.element)).toEqual([])
  })

  it('localizes reactive helper outputs in en-US with zero Chinese leaks', () => {
    expect(servicePathInfo({ path: { mode: 'relay' } }, t).label).toBe('Relay')
    expect(serviceCertificateInfo({ kind: 'web', entry: { frontend_url: 'https://emby.example.com' }, certificate: { state: 'ready', not_after: '2027-02-15' } }, t).label).toBe('Expires 2027-02-15')
    expect(formatTrafficDisplay({ state: 'no_data', bucket: null }, t)).toBe('No data')
    expect(formatTrafficDisplay({ state: 'ready', bucket: { accounted_bytes: 2048 } }, t)).toBe('2.00 KiB')

    const conclusion = buildDiagnosticConclusion({
      kind: 'http',
      state: 'completed',
      result: { summary: { sent: 4, succeeded: 4, failed: 0, avg_latency_ms: 18 } }
    })
    expect(conclusion.headline).toBe('HTTP Reverse Proxy link healthy: all 4 probes succeeded')
    expect(CJK_RE.test(conclusion.detail)).toBe(false)

    expect(timeAgoLong(new Date(Date.now() - 5 * 60 * 1000).toISOString())).toBe('5m ago')
    expect(cpuUsage({ cpu_used_cores: 1.4, cpu_total_cores: 8 }, { compact: true })).toBe('1.4/8c')
    expect(certExpiryInfo('2027-02-15T00:00:00Z', Date.parse('2027-02-01T00:00:00Z')).remainingLabel).toBe('14d left')
    expect(describePluginPermission('http.inspect')).toBe('Inspect HTTP requests')
    expect(pluginOperationKindLabel('upgrade')).toBe('Upgrade')
    expect(pluginOperationStatusLabel('running')).toBe('Running')
    expect(repositorySourceStatus({ current_resolved_oid: 'abc123', last_result: 'succeeded' }).label).toBe('Available')
    for (const notice of pluginRiskNotices({ permissions: ['docker'] }, { kind: 'custom' })) {
      expect(CJK_RE.test(notice)).toBe(false)
    }
  })

  it('renders ServiceCard, ServiceOverviewTab, ServiceDeleteModal, PKI panels, ExportPanel, and Traffic cards in en-US with zero Chinese leaks', async () => {
    const translator = createDomTranslator(document.body)
    translator.apply('en-US')
    try {
      const sampleService = {
        id: 1,
        kind: 'web',
        name: 'Emby Media',
        status: 'active',
        enabled: true,
        entry_agent_id: 'edge-01',
        service_agent_id: 'local',
        entry: { frontend_url: 'https://emby.example.com' },
        backends: [{ url: 'http://127.0.0.1:8096' }],
        path: { mode: 'relay', summary: 'edge-01 → local', determined: true },
        certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2027-02-15' },
        nodes: [{ agent_id: 'edge-01', name: 'edge-01', roles: ['entry'], state: 'applied', applied_revision: 2, required_revision: 2, online: true }],
        checks: [{ kind: 'probe', agent_id: 'local', target: 'http://127.0.0.1:8096', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: true }]
      }
      const pkiHealth = trackMount(PkiHealthOverview, {
        attachTo: document.body,
        props: {
          overview: { pki_domain_id: 'dom-1', security_revision: 3, identity_count: 4, certificate_count: 5, runtime_status: 'healthy' },
          runtimeStatusLabel: () => 'Healthy'
        }
      })
      const pkiAuth = trackMount(PkiAuthorityPanel, {
        attachTo: document.body,
        props: {
          authorities: [{ id: 'ca-1', generation: 2, status: 'active', not_after: '2028-01-01T00:00:00Z' }],
          authorityStatusLabel: () => 'Active',
          formatDate: (v) => v
        }
      })
      const svcCard = trackMount(ServiceCard, {
        attachTo: document.body,
        props: {
          service: sampleService,
          agents: [{ id: 'edge-01', name: 'edge-01', status: 'online' }, { id: 'local', name: 'local', status: 'online' }],
          trafficState: { state: 'ready', bucket: { accounted_bytes: 2048, rx_bytes: 1024, tx_bytes: 1024 }, nodeTotal: 4096 }
        }
      })
      const svcOverview = trackMount(ServiceOverviewTab, {
        attachTo: document.body,
        global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } },
        props: {
          service: sampleService,
          agents: [{ id: 'edge-01', name: 'edge-01', status: 'online' }, { id: 'local', name: 'local', status: 'online' }]
        }
      })
      const svcDelete = trackMount(ServiceDeleteModal, {
        attachTo: document.body,
        props: {
          services: [sampleService],
          agents: [{ id: 'edge-01', name: 'edge-01', status: 'online' }]
        }
      })
      const exportPanel = trackMount(ExportPanel, { attachTo: document.body })
      const trafficBar = trackMount(TrafficBar, {
        attachTo: document.body,
        props: { accounted: 1024, rx: 512, tx: 512, nodeTotal: 4096 }
      })
      const trafficSummary = trackMount(TrafficSummaryCards, {
        attachTo: document.body,
        props: {
          summary: { accounted_bytes: 1024, rx_bytes: 512, tx_bytes: 512, monthly_quota_bytes: 4096 }
        }
      })
      await flushPromises()
      await nextTick()
      translator.apply('en-US')

      expect(document.body.textContent).toContain('Generation 2')
      expect(document.body.textContent).toContain('Emby Media')
      // An expired node probe cannot establish current reachability.
      expect(svcOverview.find('[data-testid="overview-reachability"]').exists()).toBe(false)
      expect(document.body.textContent).toContain('Shared resources kept')
      expect(exportPanel.get('[data-testid="backup-export-btn"]').text()).toBe('Export All')
      await exportPanel.get('[data-resource="traffic_baselines"] input').setValue(false)
      expect(exportPanel.get('[role="status"]').text()).toBe('Selected 8 / 9 items')
      expect(exportPanel.get('[data-testid="backup-select-all"]').element.indeterminate).toBe(true)
      expect(document.body.textContent).toContain('Relay Listeners')
      expect(document.body.textContent).toContain('Version Policies')
      expect(collectLeakedChinese(document.body)).toEqual([])

      pkiHealth.unmount()
      pkiAuth.unmount()
      svcCard.unmount()
      svcOverview.unmount()
      svcDelete.unmount()
      exportPanel.unmount()
      trafficBar.unmount()
      trafficSummary.unmount()
    } finally {
      translator.disconnect()
    }
  })
})
