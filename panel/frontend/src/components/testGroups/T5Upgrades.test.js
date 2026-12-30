import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { RouterLink } from 'vue-router'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import AgentDetailSystemTab from '../agent/detail/AgentDetailSystemTab.vue'
import PluginDeployModal from '../plugins/PluginDeployModal.vue'
import PluginInstanceConfigModal from '../plugins/PluginInstanceConfigModal.vue'
import ServiceOverviewTab from '../service/detail/ServiceOverviewTab.vue'
import ServiceDiagnosticsTab from '../service/detail/ServiceDiagnosticsTab.vue'
import ServiceHealthPanel from '../service/detail/ServiceHealthPanel.vue'
import OnboardingChecklist from '../dashboard/OnboardingChecklist.vue'
import SetupWizardPage from '../../pages/SetupWizardPage.vue'
import { createNodePickerStub, serveAgentOptions } from '../../test/nodePickerStub.js'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

let fleet = []
const NodePickerStub = createNodePickerStub(() => fleet)

const mocks = vi.hoisted(() => ({
  fetchAgentOptions: vi.fn(),
  fetchSystemInfo: vi.fn(),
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
  fetchSystemInfo: (...args) => mocks.fetchSystemInfo(...args),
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
  mocks.fetchSystemInfo.mockResolvedValue({ platform: 'linux/amd64', process_plugin_sandbox_available: true })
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
      global: { components: { RouterLink } },
      props: {
        agentId: 'win-1',
        agent: { id: 'win-1', name: 'Win Node', platform: 'windows/amd64', runtime_package_platform: 'windows' }
      }
    })
    mounted.push(win)
    expect(win.find('[data-testid="detail-windows-sandbox-notice"]').exists()).toBe(true)
    expect(win.get('[data-testid="detail-system-capabilities"]').text()).toContain('仅支持 Linux')

    const linux = mount(AgentDetailSystemTab, {
      global: { components: { RouterLink } },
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

  it('reactively blocks rpc-service control-plane plugins after async system-info resolves on Windows across both faces', async () => {
    let resolveInfo
    mocks.fetchSystemInfo.mockReturnValueOnce(new Promise((resolve) => { resolveInfo = resolve }))
    fleet = [{ id: 'linux-1', name: 'Linux Edge', platform: 'linux/amd64', status: 'online', online: true }]
    mocks.fetchAgentOptions.mockImplementation(serveAgentOptions(() => fleet))
    const qc = makeQueryClient()

    const wrapper = mount(PluginDeployModal, {
      props: {
        modelValue: false,
        pluginId: 'official.dual-rpc',
        document: { schema_version: 1, components: [] },
        formEmpty: true,
        resourceGroups: [{ id: 'default', name: 'Default' }],
        faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
        initialFace: 'agent-execution',
        targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true },
        packageDetail: {
          manifest: {
            runtime: { kind: 'rpc-service', host_scope: 'control-plane', host_scopes: ['control-plane', 'agent'] }
          }
        },
        currentLifecycle: 'active'
      },
      global: {
        plugins: [[VueQueryPlugin, { queryClient: qc }]],
        stubs: { BaseModal: BaseModalStub, NodePicker: NodePickerStub, PluginDeclarativeUI: true }
      }
    })
    mounted.push(wrapper)
    await wrapper.setProps({ modelValue: true })
    await flushPromises()

    // Before system-info resolves, not blocked yet by Windows control plane
    expect(wrapper.text()).not.toContain('当前控制面运行在 Windows')

    // Async system-info resolves indicating Windows control plane without process sandbox
    resolveInfo({ platform: 'windows/amd64', process_plugin_sandbox_available: false })
    await flushPromises()
    await nextTick()

    // Must block on agent-execution face as well because manifest declares control-plane host_scope
    expect(wrapper.get('[data-test="plugin-deploy-submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="plugin-deploy-disabled-reason"]').text()).toContain('Windows')

    // Also blocks on local-management face
    await wrapper.get('[data-test="plugin-deployment-face-local"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-test="plugin-deploy-submit"]').attributes('disabled')).toBeDefined()
  })

  it('disables Windows nodes in PluginInstanceConfigModal when editing execution targets of an rpc-service plugin', async () => {
    fleet = [
      { id: 'linux-1', name: 'Linux Edge', platform: 'linux/amd64', status: 'online', online: true },
      { id: 'win-1', name: 'Windows Home', platform: 'windows/amd64', status: 'online', online: true }
    ]

    const rpcCfg = mount(PluginInstanceConfigModal, {
      props: {
        modelValue: true,
        pluginId: 'official.rpc',
        instance: { id: 'official.rpc-default', resource_group_id: 'default', targets: ['linux-1'], policy_chains: [], bindings: [] },
        document: { schema_version: 1, components: [] },
        packageDetail: { manifest: { runtime: { kind: 'rpc-service', host_scope: 'agent' } } },
        agents: fleet,
        canWrite: true,
        targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true }
      },
      global: { stubs: { BaseModal: BaseModalStub, NodePicker: NodePickerStub, PluginDeclarativeUI: true } }
    })
    mounted.push(rpcCfg)
    await flushPromises()

    expect(rpcCfg.find('[data-test="plugin-config-windows-sandbox-notice"]').exists()).toBe(true)
    const cfgInputs = rpcCfg.findAll('[data-test="plugin-config-agent-target"]')
    expect(cfgInputs[0].attributes('disabled')).toBeUndefined()
    expect(cfgInputs[1].attributes('disabled')).toBeDefined()
  })
})

describe('Service overview transport/RTT/weak-network hint & diagnostics one-click remediations', () => {
  it('displays transport mode, backend probe latency, hides unknown cert noise, and switches relay to QUIC on click', async () => {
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
          // The probe that observed_rtt_ms was measured by.
          checks: [{ kind: 'probe', agent_id: 'local', target: 'http://127.0.0.1:8096', status: 'ok' }]
        },
        agents: [{ id: 'edge-1', name: 'Edge HK', status: 'online' }]
      },
      global: { components: { RouterLink }, plugins: [[VueQueryPlugin, { queryClient: qc }]] }
    })
    mounted.push(wrapper)

    expect(wrapper.get('[data-testid="overview-transport-badge"]').text()).toContain('TLS-TCP')
    expect(wrapper.get('[data-testid="overview-rtt-badge"]').text()).toContain('240 ms')
    // Localized Chinese performance hint (not raw English backend message)
    expect(wrapper.get('[data-testid="overview-performance-hint"]').text()).toContain('240ms')
    expect(wrapper.get('[data-testid="overview-performance-hint"]').text()).toContain('QUIC')
    expect(wrapper.get('[data-testid="overview-performance-hint"]').text()).not.toContain('High latency observed')
    // No certificate object -> do NOT show misleading "证书状态未知"
    expect(wrapper.find('[data-testid="overview-cert-status"]').exists()).toBe(false)

    await wrapper.get('[data-testid="overview-switch-quic-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.updateRelayListener).toHaveBeenCalledWith('local', 5, { transport_mode: 'quic' })
    expect(wrapper.emitted('refresh')).toBeTruthy()
  })

  it('renders localized remediations, Windows listen error, health panel listen error, and keeps Chinese TCP+UDP note after diagnostics run', async () => {
    mocks.diagnoseService.mockResolvedValueOnce({
      task_id: 'task-8',
      task: { id: 'task-8', agent_id: 'win-1', state: 'completed', result: { summary: { sent: 1, succeeded: 1, failed: 0, avg_latency_ms: 5 } } },
      udp_note: 'TCP side is actively probed; UDP is connectionless so only configuration sync and listener state are checked.',
      listen_error: {
        code: 'windows_port_reserved_or_denied',
        port: 25565,
        summary: 'Windows blocked listening on this port (WSAEACCES).',
        command: 'netsh interface ipv4 show excludedportrange protocol=tcp'
      },
      remediations: [
        { id: 'copy_firewall_command', action: 'copy_command', priority: 'primary', title: 'Copy firewall', description: 'Allow inbound traffic on the entry node firewall.', command: 'New-NetFirewallRule -LocalPort 25565' },
        { id: 'edit_listen_port', action: 'edit_service', priority: 'secondary', title: 'Change port', description: 'Edit the service entry port to avoid the occupied or reserved port.', target_field: 'entry.listen_port' }
      ]
    })
    mocks.fetchAgentTask.mockResolvedValue({
      task: { id: 'task-8', agent_id: 'win-1', state: 'completed', result: { summary: { sent: 1, succeeded: 1, failed: 0, avg_latency_ms: 5 } } }
    })

    const qc = makeQueryClient()
    const svc = {
      id: 8,
      kind: 'port',
      name: 'Game Dual',
      entry_agent_id: 'win-1',
      entry_agent_platform: 'windows/amd64',
      status: 'failed',
      enabled: true,
      entry: { protocol: 'tcp_udp', listen_port: 25565 },
      listen_error: {
        code: 'windows_port_reserved_or_denied',
        port: 25565,
        summary: 'Windows blocked listening on this port (WSAEACCES).',
        command: 'netsh interface ipv4 show excludedportrange protocol=tcp'
      },
      remediations: [
        { id: 'copy_firewall_command', action: 'copy_command', priority: 'primary', title: 'Copy firewall', description: 'Allow inbound traffic on the entry node firewall.', command: 'New-NetFirewallRule -LocalPort 25565' },
        { id: 'edit_listen_port', action: 'edit_service', priority: 'secondary', title: 'Change port', description: 'Edit the service entry port to avoid the occupied or reserved port.', target_field: 'entry.listen_port' }
      ],
      nodes: [{
        agent_id: 'win-1',
        name: 'Win Home',
        roles: ['entry'],
        state: 'failed',
        online: true,
        listen_error: {
          code: 'windows_port_reserved_or_denied',
          port: 25565,
          summary: 'Windows blocked listening on this port (WSAEACCES).'
        }
      }]
    }
    const wrapper = mount(ServiceDiagnosticsTab, {
      props: {
        service: svc,
        agents: [{ id: 'win-1', name: 'Win Home', status: 'online' }]
      },
      global: { plugins: [[VueQueryPlugin, { queryClient: qc }]] }
    })
    mounted.push(wrapper)

    expect(wrapper.find('[data-testid="diagnostic-udp-notice"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="diagnostic-tcp-udp-note"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-run-btn"]').attributes('disabled')).toBeUndefined()
    // Localized Chinese listen error & remediation description (not raw English)
    expect(wrapper.get('[data-testid="diagnostic-listen-error"]').text()).toContain('Hyper-V / WinNAT')
    expect(wrapper.get('[data-testid="diagnostic-listen-error"]').text()).toContain('25565')
    expect(wrapper.get('[data-testid="diagnostic-listen-error"]').text()).not.toContain('Windows blocked listening')
    expect(wrapper.get('[data-testid="diagnostic-remediation-edit_listen_port"]').text()).not.toContain('Edit the service entry port')
    expect(wrapper.get('[data-testid="diagnostic-remediation-copy_firewall_command"]').text()).not.toContain('Allow inbound traffic')

    // Running diagnostics must NOT overwrite localized zh-CN TCP+UDP note with backend English udp_note
    await wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.get('[data-testid="diagnostic-tcp-udp-note"]').text()).toContain('无连接协议')
    expect(wrapper.get('[data-testid="diagnostic-tcp-udp-note"]').text()).not.toContain('actively probed')

    await wrapper.get('[data-testid="diagnostic-remediation-btn-copy_firewall_command"]').trigger('click')
    await flushPromises()
    expect(mocks.copyText).toHaveBeenCalledWith('New-NetFirewallRule -LocalPort 25565')

    await wrapper.get('[data-testid="diagnostic-remediation-btn-edit_listen_port"]').trigger('click')
    expect(wrapper.emitted('edit-service')?.[0]).toEqual([{ field: 'entry.listen_port' }])

    // Health panel also localizes node.listen_error
    const health = mount(ServiceHealthPanel, {
      props: {
        service: svc,
        agents: [{ id: 'win-1', name: 'Win Home', status: 'online' }]
      }
    })
    mounted.push(health)
    expect(health.get('[data-testid="overview-node-win-1"]').text()).toContain('Hyper-V / WinNAT')
    expect(health.get('[data-testid="overview-node-win-1"]').text()).not.toContain('Windows blocked listening')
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

  it('moves the active onboarding step back to node setup when the last node goes offline', async () => {
    localStorage.clear()
    const wrapper = mount(OnboardingChecklist, {
      global: { components: { RouterLink } },
      props: {
        services: [],
        servicesTotal: 0,
        onlineAgentCount: 1,
        loaded: true
      }
    })
    mounted.push(wrapper)

    expect(wrapper.get('[data-testid="onboarding-step-label-1"]').text()).toContain('1 个节点在线')
    expect(wrapper.get('[aria-current="step"]').text()).toContain('发布服务')
    expect(wrapper.get('[data-testid="onboarding-step-label-2"]').text()).toContain('发布服务')
    expect(wrapper.get('[data-testid="onboarding-step-label-3"]').text()).toContain('外部验证')
    await wrapper.setProps({ onlineAgentCount: 0, agents: [{ id: 'edge', status: 'offline' }] })
    expect(wrapper.get('[aria-current="step"]').text()).toContain('节点就绪')
    expect(wrapper.getComponent('[data-testid="onboarding-add-node"]').props('to')).toBe('/agents?status=offline')
    expect(wrapper.find('[data-testid="onboarding-step-service"]').exists()).toBe(false)
  })
})
