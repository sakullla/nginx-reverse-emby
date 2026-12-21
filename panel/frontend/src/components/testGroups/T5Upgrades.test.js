import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import AgentDetailSystemTab from '../agent/detail/AgentDetailSystemTab.vue'
import PluginDeployModal from '../plugins/PluginDeployModal.vue'
import ServiceOverviewTab from '../service/detail/ServiceOverviewTab.vue'
import ServiceDiagnosticsTab from '../service/detail/ServiceDiagnosticsTab.vue'
import OnboardingChecklist from '../dashboard/OnboardingChecklist.vue'
import SetupWizardPage from '../../pages/SetupWizardPage.vue'
import { createNodePickerStub, serveAgentOptions } from '../../test/nodePickerStub.js'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

let fleet = []
const NodePickerStub = createNodePickerStub(() => fleet)

const mocks = vi.hoisted(() => ({
  fetchAgentOptions: vi.fn(),
  updateRelayListener: vi.fn(),
  issueCertificate: vi.fn(),
  diagnoseService: vi.fn(),
  retryService: vi.fn(),
  fetchAgentTask: vi.fn(),
  fetchSetupStatus: vi.fn(),
  copyText: vi.fn()
}))

vi.mock('../../api', () => ({
  fetchAgentOptions: (...args) => mocks.fetchAgentOptions(...args),
  fetchServicesPage: async () => ({ items: [], total: 0, page: 1, page_size: 20 }),
  updateRelayListener: (...args) => mocks.updateRelayListener(...args),
  issueCertificate: (...args) => mocks.issueCertificate(...args),
  diagnoseService: (...args) => mocks.diagnoseService(...args),
  retryService: (...args) => mocks.retryService(...args),
  fetchAgentTask: (...args) => mocks.fetchAgentTask(...args)
}))

vi.mock('../../api/setup', () => ({
  fetchSetupStatus: (...args) => mocks.fetchSetupStatus(...args),
  completeSetup: vi.fn()
}))

vi.mock('../../api/logs', () => ({
  fetchAgentRuntimeLogs: vi.fn().mockResolvedValue({ entries: [] })
}))

vi.mock('../../utils/clipboard', () => ({
  copyText: (...args) => mocks.copyText(...args),
  isCopyableText: (value) => Boolean(String(value ?? '').trim())
}))

vi.mock('../../utils/clipboard.js', () => ({
  copyText: (...args) => mocks.copyText(...args),
  isCopyableText: (value) => Boolean(String(value ?? '').trim())
}))

vi.mock('../../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

vi.mock('../../stores/messages.js', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  useRoute: () => ({ path: '/', query: {} }),
  RouterLink: { props: ['to'], template: '<a><slot /></a>' }
}))

vi.mock('../../router', () => ({
  markSetupCompleted: vi.fn()
}))

vi.mock('../../context/useAuthState', () => ({
  useAuthState: () => ({ setToken: vi.fn(), clearCredentials: vi.fn() })
}))

vi.mock('../../context/ThemeContext', () => ({
  useOptionalTheme: () => null
}))

const BaseModalStub = {
  props: ['modelValue', 'showFooter'],
  template: '<div v-if="modelValue"><slot /><slot name="footer" /></div>'
}

const mounted = []
const queryClients = []

function makeQueryClient() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  queryClients.push(qc)
  return qc
}

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  vi.clearAllMocks()
  mocks.fetchSetupStatus.mockResolvedValue({ ok: true, setup_required: true, completed: false })
  mocks.updateRelayListener.mockResolvedValue({ ok: true })
  mocks.issueCertificate.mockResolvedValue({ ok: true })
  mocks.retryService.mockResolvedValue({ service: { id: 1 } })
  mocks.copyText.mockResolvedValue({ ok: true })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  setLocale('zh-CN', { persist: false })
})

describe('Windows capability boundaries & plugin sandbox gating', () => {
  it('shows Windows process sandbox limitation in AgentDetailSystemTab for Windows nodes only', () => {
    const win = mount(AgentDetailSystemTab, {
      props: {
        agentId: 'win-1',
        agent: { id: 'win-1', name: 'Win Node', platform: 'windows/amd64', runtime_package_platform: 'windows' }
      }
    })
    mounted.push(win)
    expect(win.find('[data-testid="detail-windows-sandbox-notice"]').exists()).toBe(true)
    expect(win.get('[data-testid="detail-system-capabilities"]').text()).toContain('仅支持 Linux')

    const linux = mount(AgentDetailSystemTab, {
      props: {
        agentId: 'lin-1',
        agent: { id: 'lin-1', name: 'Linux Node', platform: 'linux/amd64', runtime_package_platform: 'linux' }
      }
    })
    mounted.push(linux)
    expect(linux.find('[data-testid="detail-windows-sandbox-notice"]').exists()).toBe(false)
  })

  it('disables Windows nodes for rpc-service plugins while allowing Windows nodes for wasm-policy plugins', async () => {
    fleet = [
      { id: 'linux-1', name: 'Linux Edge', platform: 'linux/amd64', status: 'online', online: true },
      { id: 'win-1', name: 'Windows Home', platform: 'windows/amd64', status: 'online', online: true }
    ]
    mocks.fetchAgentOptions.mockImplementation(serveAgentOptions(() => fleet))

    const rpcModal = mount(PluginDeployModal, {
      props: {
        modelValue: false,
        pluginId: 'official.rpc',
        document: { schema_version: 1, components: [] },
        formEmpty: true,
        resourceGroups: [{ id: 'default', name: 'Default' }],
        packageDetail: { runtime: { kind: 'rpc-service' } },
        currentLifecycle: 'active'
      },
      global: { stubs: { BaseModal: BaseModalStub, NodePicker: NodePickerStub, PluginDeclarativeUI: true } }
    })
    mounted.push(rpcModal)
    await rpcModal.setProps({ modelValue: true })
    await flushPromises()

    expect(rpcModal.find('[data-test="plugin-windows-sandbox-notice"]').exists()).toBe(true)
    const rpcInputs = rpcModal.findAll('[data-test="deployment-agent"]')
    expect(rpcInputs[0].attributes('disabled')).toBeUndefined()
    expect(rpcInputs[1].attributes('disabled')).toBeDefined()

    const wasmModal = mount(PluginDeployModal, {
      props: {
        modelValue: false,
        pluginId: 'official.waf',
        document: { schema_version: 1, components: [] },
        formEmpty: true,
        resourceGroups: [{ id: 'default', name: 'Default' }],
        packageDetail: { runtime: { kind: 'wasm-policy' } },
        currentLifecycle: 'active'
      },
      global: { stubs: { BaseModal: BaseModalStub, NodePicker: NodePickerStub, PluginDeclarativeUI: true } }
    })
    mounted.push(wasmModal)
    await wasmModal.setProps({ modelValue: true })
    await flushPromises()

    expect(wasmModal.find('[data-test="plugin-windows-sandbox-notice"]').exists()).toBe(false)
    const wasmInputs = wasmModal.findAll('[data-test="deployment-agent"]')
    expect(wasmInputs[1].attributes('disabled')).toBeUndefined()
  })
})

describe('Service overview transport/RTT/weak-network hint & diagnostics one-click remediations', () => {
  it('displays transport mode, observed RTT, hides unknown cert noise, and switches relay to QUIC on click', async () => {
    const qc = makeQueryClient()
    const wrapper = mount(ServiceOverviewTab, {
      props: {
        service: {
          id: 7,
          kind: 'web',
          name: 'Cross-Region Media',
          entry_agent_id: 'edge-1',
          service_agent_id: 'local',
          status: 'active',
          enabled: true,
          entry: { frontend_url: 'https://media.example.com' },
          backends: [{ url: 'http://127.0.0.1:8096' }],
          observed_rtt_ms: 240,
          path: {
            mode: 'relay',
            transport_mode: 'tls_tcp',
            relay_acceleration: false,
            observed_rtt_ms: 240,
            determined: true
          },
          performance_hint: {
            code: 'relay_tcp_weak_network',
            severity: 'warning',
            observed_rtt_ms: 240,
            recommended_mode: 'quic',
            listener_id: 5,
            listener_agent_id: 'local',
            message: 'High latency observed over TLS-TCP relay.'
          },
          nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true }],
          checks: []
        },
        agents: [{ id: 'edge-1', name: 'Edge HK', status: 'online' }]
      },
      global: { plugins: [[VueQueryPlugin, { queryClient: qc }]] }
    })
    mounted.push(wrapper)

    expect(wrapper.get('[data-testid="overview-transport-badge"]').text()).toContain('TLS-TCP')
    expect(wrapper.get('[data-testid="overview-rtt-badge"]').text()).toContain('240 ms')
    // No certificate object -> do NOT show misleading "证书状态未知"
    expect(wrapper.find('[data-testid="overview-cert-status"]').exists()).toBe(false)

    await wrapper.get('[data-testid="overview-switch-quic-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.updateRelayListener).toHaveBeenCalledWith('local', 5, { transport_mode: 'quic' })
    expect(wrapper.emitted('refresh')).toBeTruthy()
  })

  it('renders structured remediations, Windows listen error, and TCP+UDP diagnostics note', async () => {
    const qc = makeQueryClient()
    const wrapper = mount(ServiceDiagnosticsTab, {
      props: {
        service: {
          id: 8,
          kind: 'port',
          name: 'Game Dual',
          entry_agent_id: 'win-1',
          status: 'failed',
          enabled: true,
          entry: { protocol: 'tcp_udp', listen_port: 25565 },
          listen_error: {
            code: 'windows_port_reserved_or_denied',
            summary: 'Windows blocked listening on this port (WSAEACCES).',
            command: 'netsh interface ipv4 show excludedportrange protocol=tcp'
          },
          remediations: [
            { id: 'copy_firewall_command', action: 'copy_command', priority: 'primary', title: 'Copy firewall', command: 'New-NetFirewallRule -LocalPort 25565' },
            { id: 'edit_listen_port', action: 'edit_service', priority: 'secondary', title: 'Change port', target_field: 'entry.listen_port' }
          ],
          nodes: [{ agent_id: 'win-1', name: 'Win Home', roles: ['entry'], state: 'failed', online: true }]
        },
        agents: [{ id: 'win-1', name: 'Win Home', status: 'online' }]
      },
      global: { plugins: [[VueQueryPlugin, { queryClient: qc }]] }
    })
    mounted.push(wrapper)

    expect(wrapper.find('[data-testid="diagnostic-udp-notice"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="diagnostic-tcp-udp-note"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-run-btn"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-testid="diagnostic-listen-error"]').text()).toContain('WSAEACCES')

    await wrapper.get('[data-testid="diagnostic-remediation-btn-copy_firewall_command"]').trigger('click')
    await flushPromises()
    expect(mocks.copyText).toHaveBeenCalledWith('New-NetFirewallRule -LocalPort 25565')

    await wrapper.get('[data-testid="diagnostic-remediation-btn-edit_listen_port"]').trigger('click')
    expect(wrapper.emitted('edit-service')?.[0]).toEqual([{ field: 'entry.listen_port' }])
  })
})

describe('SetupWizardPage & OnboardingChecklist polish', () => {
  it('removes engineering jargon (BOOTSTRAP / 0600 VAULT / 32-hex) from SetupWizardPage in both zh-CN and en-US', async () => {
    const zh = mount(SetupWizardPage)
    mounted.push(zh)
    await flushPromises()
    const zhText = zh.text()
    expect(zhText).not.toContain('BOOTSTRAP')
    expect(zhText).not.toContain('0600 VAULT')
    expect(zhText).not.toContain('32 位十六进制')
    expect(zhText).not.toContain('Secret Vault')

    setLocale('en-US', { persist: false })
    const en = mount(SetupWizardPage)
    mounted.push(en)
    await flushPromises()
    const enText = en.text()
    expect(enText).not.toContain('BOOTSTRAP')
    expect(enText).not.toContain('0600 VAULT')
    expect(enText).not.toContain('32-char hex')
    expect(collectLeakedChinese(en.element)).toEqual([])
  })

  it('renders semantic step labels on OnboardingChecklist', () => {
    localStorage.clear()
    const wrapper = mount(OnboardingChecklist, {
      props: {
        services: [],
        servicesTotal: 0,
        onlineAgentCount: 1,
        loaded: true
      }
    })
    mounted.push(wrapper)

    expect(wrapper.get('[data-testid="onboarding-step-label-1"]').text()).toContain('节点就绪')
    expect(wrapper.get('[data-testid="onboarding-step-label-2"]').text()).toContain('发布服务')
    expect(wrapper.get('[data-testid="onboarding-step-label-3"]').text()).toContain('外部验证')
  })
})
