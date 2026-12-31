import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import AgentJoinModal, { powershellRemoteInvoke } from './AgentJoinModal.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const actor = ref(null)
vi.mock('../../context/useAccessControl.js', () => ({
  useAccessControl: () => ({ actor })
}))

const createPkiEnrollmentToken = vi.fn()
const fetchSystemInfo = vi.fn()
const fetchAgentOptions = vi.fn()
const fetchAgent = vi.fn()
const routerPush = vi.fn().mockResolvedValue()

vi.mock('../../api', () => ({
  fetchSystemInfo: (...args) => fetchSystemInfo(...args),
  fetchAgent: (...args) => fetchAgent(...args),
  fetchAgentOptions: (...args) => fetchAgentOptions(...args)
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush })
}))

vi.mock('../../api/pki', () => ({
  createPkiEnrollmentToken: (...args) => createPkiEnrollmentToken(...args)
}))

vi.mock('../../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

const BaseModalStub = {
  name: 'BaseModal',
  props: ['modelValue', 'title', 'subtitle', 'closeOnClickModal'],
  emits: ['update:modelValue'],
  template: '<div v-if="modelValue" class="modal-stub"><div class="modal-title">{{ title }}</div><div class="modal-sub">{{ subtitle }}</div><slot /></div>'
}

const mounted = []

function mountModal(props = {}) {
  const wrapper = mount(AgentJoinModal, {
    props: { modelValue: false, ...props },
    global: { stubs: { BaseModal: BaseModalStub } }
  })
  mounted.push(wrapper)
  return wrapper
}

async function open(wrapper) {
  await wrapper.setProps({ modelValue: true })
  await flushPromises()
}

function platformTab(wrapper, label) {
  return wrapper.findAll('[role="tab"]').find((tab) => tab.text().includes(label))
}

async function commandText(wrapper) {
  if (!wrapper.find('.cmd-snippet__code').exists()) {
    await wrapper.get('[data-testid="command-snippet-toggle"]').trigger('click')
  }
  return wrapper.get('.cmd-snippet__code').text()
}

beforeEach(() => {
  actor.value = null
  createPkiEnrollmentToken.mockReset()
  createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  fetchSystemInfo.mockReset()
  fetchSystemInfo.mockResolvedValue({ master_register_token: 'fixed-token' })
  fetchAgent.mockReset().mockImplementation(async id => ({ id, status: 'online', current_revision: 1 }))
  fetchAgentOptions.mockReset()
  fetchAgentOptions.mockResolvedValue({ items: [{ id: 'local', name: 'Local', online: true, status: 'online' }], total: 1 })
  routerPush.mockReset().mockResolvedValue()
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
})

describe('AgentJoinModal', () => {
  it('requires admin to enroll and wildcard access for the fixed token, including in-flight changes', async () => {
    let finish
    fetchSystemInfo.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    createPkiEnrollmentToken.mockResolvedValue({ token: 'example-once' })
    actor.value = { permissions: ['resource.read', 'resource.write'] }
    const wrapper = mountModal()
    await open(wrapper)
    expect(createPkiEnrollmentToken).not.toHaveBeenCalled()
    expect(wrapper.find('.modal-stub').exists()).toBe(false)
    actor.value = { permissions: ['resource.read', 'system.admin'] }
    await flushPromises()
    expect(createPkiEnrollmentToken).toHaveBeenCalledOnce()
    expect(wrapper.find('[data-testid="agents-join-one-time"]').exists()).toBe(false)
    expect(fetchSystemInfo).not.toHaveBeenCalled()
    actor.value = { permissions: ['*'] }
    await nextTick()
    await wrapper.get('[data-testid="agents-join-one-time"]').setValue(false)
    await flushPromises()
    expect(fetchSystemInfo).toHaveBeenCalledOnce()
    actor.value = { permissions: ['resource.read', 'system.admin'] }
    await nextTick()
    finish({ master_register_token: 'example-fixed' })
    await flushPromises()
    expect(await commandText(wrapper)).toContain('example-once')
    expect(wrapper.html()).not.toContain('example-fixed')
    actor.value = { permissions: ['resource.read'] }
    await nextTick()
    expect(wrapper.find('.modal-stub').exists()).toBe(false)
  })

  it('issues a one-time token on open and can close while the request is pending', async () => {
    const wrapper = mountModal()
    expect(createPkiEnrollmentToken).not.toHaveBeenCalled()

    await open(wrapper)
    const modal = wrapper.findComponent(BaseModalStub)
    expect(modal.props('closeOnClickModal')).toBe(true)
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(1)
    expect(createPkiEnrollmentToken).toHaveBeenCalledWith({ scope: 'new_agent' })
    expect(wrapper.get('[data-testid="agents-join-command"]').text()).toContain('正在创建令牌')

    modal.vm.$emit('update:modelValue', false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])
  })

  it.each([
    ['http://panel.example:8080/edge', true],
    ['https://panel.example/edge', false]
  ])('uses the full trusted Agent address %s in the join command', async (master, localInstall) => {
    const fingerprint = 'a'.repeat(64)
    createPkiEnrollmentToken.mockResolvedValue({
      token: 'one-time-token',
      control_ca_sha256: fingerprint,
      control_master_url: master,
      expires_at: '2030-01-01T00:00:00Z'
    })
    const wrapper = mountModal()
    await open(wrapper)

    const command = await commandText(wrapper)
    // Explanations and rarely used switches wait behind "More options".
    const options = wrapper.get('[data-testid="agents-join-options"]')
    expect(options.element.open).toBe(false)
    for (const id of ['agents-join-one-time', 'agents-join-outbound-tip', 'agents-join-offline-guide']) {
      expect(options.find(`[data-testid="${id}"]`).exists()).toBe(true)
    }
    for (const id of ['agents-join-command', 'agents-join-status', 'agents-join-regenerate']) {
      expect(options.find(`[data-testid="${id}"]`).exists()).toBe(false)
      expect(wrapper.find(`[data-testid="${id}"]`).exists()).toBe(true)
    }
    expect(wrapper.find('[data-testid="command-snippet"]').exists()).toBe(true)
    expect(command).toContain("--master-url '" + master + "'")
    expect(command).toContain("--control-ca-sha256 '" + fingerprint + "'")
    expect(command).toContain('--install-systemd')
    if (localInstall) {
      expect(command).toMatch(/^sh \.\/join-agent\.sh /)
      expect(wrapper.get('[data-testid="agents-join-local-hint"]').text()).toContain('受信管理通道')
      expect(options.find('[data-testid="agents-join-local-hint"]').exists()).toBe(false)
    } else {
      expect(command).toContain("--proto '=https' --proto-redir '=https'")
      expect(command).toContain("--asset-base-url '" + master + "/panel-api/public/agent-assets'")
    }
    expect(wrapper.get('[data-testid="agents-join-status"]').text()).toContain('一次性令牌可用')
  })

  it.each([
    ['https://panel.example/edge', false],
    ['http://panel.example:8080/edge', true]
  ])('renders a one-line PowerShell join command on the Windows tab for %s', async (master, localInstall) => {
    const fingerprint = 'c'.repeat(64)
    createPkiEnrollmentToken.mockResolvedValue({
      token: "win-one-time'token",
      control_ca_sha256: fingerprint,
      control_master_url: master,
      expires_at: '2030-01-01T00:00:00Z'
    })
    const wrapper = mountModal()
    await open(wrapper)

    const windowsTab = platformTab(wrapper, 'Windows')
    expect(windowsTab).toBeTruthy()
    await windowsTab.trigger('click')
    await nextTick()
    expect(windowsTab.attributes('aria-selected')).toBe('true')

    const command = await commandText(wrapper)
    expect(command).toContain(`-MasterUrl '${master}'`)
    expect(command).toContain(`-ControlCaSha256 '${fingerprint}'`)
    expect(command).toContain("-RegisterToken 'win-one-time''token'")
    expect(command).toContain('-InstallService')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('复制令牌')

    if (localInstall) {
      expect(command).toMatch(/^\.\\join-agent\.ps1 /)
      expect(command).not.toContain('SecurityProtocol')
    } else {
      expect(command).toMatch(/^\[Net\.ServicePointManager\]::SecurityProtocol = \[Net\.SecurityProtocolType\]::Tls12; & \(\[scriptblock\]::Create\(\(irm 'https:\/\/panel\.example\/edge\/join-agent\.ps1'\)\)\)/)
      expect(command).toContain(`-AssetBaseUrl '${master}/panel-api/public/agent-assets'`)
    }

    const stepsText = wrapper.findAll('.join-steps li').map((li) => li.text()).join('\n')
    expect(stepsText).toContain('管理员身份')
    expect(wrapper.get('[data-testid="agents-join-admin-hint"]').text()).toContain('管理员身份')
    expect(wrapper.get('[data-testid="agents-join-options"]').find('[data-testid="agents-join-admin-hint"]').exists()).toBe(false)
    expect(stepsText).toContain('SHA-256')
    expect(stepsText).toContain('原生 Windows 服务')
  })

  it('uses launchd on the macOS tab', async () => {
    createPkiEnrollmentToken.mockResolvedValue({ token: 'mac-token', expires_at: '2030-01-01T00:00:00Z' })
    const wrapper = mountModal()
    await open(wrapper)
    await platformTab(wrapper, 'macOS').trigger('click')
    expect(await commandText(wrapper)).toContain('--install-launchd')
    expect(wrapper.findAll('.join-steps li')).toHaveLength(3)
  })

  it('registers with the script download origin when using a fixed token', async () => {
    const wrapper = mountModal()
    await open(wrapper)

    await wrapper.get('[data-testid="agents-join-one-time"]').setValue(false)
    await nextTick()
    expect(wrapper.get('[data-testid="agents-join-status"]').text()).toContain('不会签发 Relay mTLS')

    const linuxCommand = await commandText(wrapper)
    expect(linuxCommand).toContain(`${window.location.origin}/panel-api/public/join-agent.sh`)
    expect(linuxCommand).toContain(`--master-url '${window.location.origin}'`)
    expect(linuxCommand).toContain("--register-token 'fixed-token' --fixed-register-token")
    expect(wrapper.find('[data-testid="agents-join-regenerate"]').exists()).toBe(false)

    await platformTab(wrapper, 'Windows').trigger('click')
    const command = await commandText(wrapper)
    expect(command).toContain("/join-agent.ps1')))")
    expect(command).toContain(`-MasterUrl '${window.location.origin}'`)
    expect(command).toContain("-RegisterToken 'fixed-token'")
    expect(command).toContain('-FixedRegisterToken')
    expect(command).toContain('-InstallService')
  })

  it('prefixes remote PowerShell commands with TLS 1.2 only on HTTPS URLs', () => {
    expect(
      powershellRemoteInvoke('https://panel.example.com/join-agent.ps1', "-RegisterToken 'fixed-token' -InstallService")
    ).toBe(
      `[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'fixed-token' -InstallService`
    )
    expect(
      powershellRemoteInvoke('http://192.168.1.10:8080/join-agent.ps1', "-RegisterToken 'fixed-token' -InstallService")
    ).toBe(
      `& ([scriptblock]::Create((irm 'http://192.168.1.10:8080/join-agent.ps1'))) -RegisterToken 'fixed-token' -InstallService`
    )
  })

  it('shows token errors and regenerates on demand', async () => {
    createPkiEnrollmentToken.mockRejectedValueOnce(new Error('内部 PKI 不可用 credential=secret'))
    const wrapper = mountModal()
    await open(wrapper)

    expect(wrapper.get('[data-testid="agents-join-status"]').text()).toContain('内部 PKI')
    expect(wrapper.html()).not.toContain('credential=secret')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)

    createPkiEnrollmentToken.mockResolvedValueOnce({ token: 'retry-token', expires_at: '2030-01-01T00:00:00Z' })
    await wrapper.get('[data-testid="agents-join-regenerate"]').trigger('click')
    await flushPromises()
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(2)
    expect(await commandText(wrapper)).toContain("--register-token 'retry-token'")
  })

  it('reports an explicit error when enrollment API returns an empty token object', async () => {
    createPkiEnrollmentToken.mockResolvedValueOnce({ token: '' })
    const wrapper = mountModal()
    await open(wrapper)

    expect(wrapper.get('[data-testid="agents-join-status"]').classes()).toContain('join-status--error')
    expect(wrapper.get('[data-testid="agents-join-status"]').text()).toContain('空的登记令牌')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="agents-join-regenerate"]').text()).toContain('重试')
  })

  it('toggles Windows firewall flag, shows Service vs Task comparison & offline guide, and detects a new online node after copy', async () => {
    vi.useFakeTimers()
    try {
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: { writeText: vi.fn().mockResolvedValue() }
      })
      Object.defineProperty(window, 'isSecureContext', { configurable: true, value: true })

      createPkiEnrollmentToken.mockResolvedValue({
        token: 'win-tok-123',
        expires_at: '2030-01-01T00:00:00Z'
      })
      fetchAgentOptions
        .mockResolvedValueOnce({ items: [{ id: 'local', name: 'Local', online: true, status: 'online' }], total: 1 })
        .mockResolvedValueOnce({
          items: [
            { id: 'local', name: 'Local', online: true, status: 'online' },
            { id: 'win-home-01', name: '家庭 Windows 主机', online: true, status: 'online' }
          ],
          total: 2
        })

      const wrapper = mountModal()
      await open(wrapper)
      await platformTab(wrapper, 'Windows').trigger('click')
      await nextTick()

      expect(await commandText(wrapper)).toContain('-ConfigureFirewall')
      expect(wrapper.find('[data-testid="agents-join-windows-modes"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="agents-join-offline-guide"]').exists()).toBe(true)

      await wrapper.get('[data-testid="agents-join-windows-firewall-checkbox"]').setValue(false)
      await nextTick()
      expect(await commandText(wrapper)).toContain('-SkipFirewall')

      await wrapper.get('[data-testid="command-snippet-copy"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="agents-join-waiting"]').exists()).toBe(true)

      await vi.advanceTimersByTimeAsync(3100)
      await flushPromises()

      expect(wrapper.get('[data-testid="agents-join-online-success"]').text()).toContain('家庭 Windows 主机')
      await wrapper.get('[data-testid="agents-join-publish-btn"]').trigger('click')
      expect(routerPush).toHaveBeenCalledWith({ path: '/services/new', query: { entry_agent_id: 'win-home-01' } })
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('AgentJoinModal credential and discovery lifetime', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    createPkiEnrollmentToken.mockResolvedValue({ token: 'sample-only' })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  async function manualCheck(wrapper) {
    await wrapper.get('[data-testid="agents-join-start-waiting"]').trigger('click')
    await vi.advanceTimersByTimeAsync(3100)
    await flushPromises()
  }

  it('hides credential material, retires expired commands and reissues only on request', async () => {
    createPkiEnrollmentToken.mockResolvedValueOnce({
      token: 'first-test-token', expires_at: new Date(Date.now() + 2000).toISOString(),
      control_master_url: 'https://a:b@example.test/edge?token=other-test-token',
      control_ca_sha256: 'a'.repeat(64)
    })
    const wrapper = mountModal()
    await open(wrapper)
    expect(wrapper.html()).not.toContain('test-token')
    expect(wrapper.html()).not.toContain('a:b@')
    expect(wrapper.text()).toContain('https://example.test')
    expect(await commandText(wrapper)).toContain('first-test-token')
    await vi.advanceTimersByTimeAsync(2001)
    expect(wrapper.html()).not.toContain('test-token')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)
    expect(createPkiEnrollmentToken).toHaveBeenCalledOnce()
    await wrapper.get('[data-testid="agents-join-regenerate"]').trigger('click')
    await flushPromises()
    expect(await commandText(wrapper)).toContain('sample-only')
    await wrapper.setProps({ modelValue: false })
    expect(wrapper.html()).not.toContain('sample-only')
  })

  it('does not expose an expired token on resume while timers are still suspended', async () => {
    const now = Date.now()
    createPkiEnrollmentToken.mockResolvedValue({ token: 'resume-test', expires_at: new Date(now + 5000).toISOString() })
    const wrapper = mountModal()
    await open(wrapper)
    vi.setSystemTime(now + 6000)
    await wrapper.get('[data-testid="command-snippet-toggle"]').trigger('click')
    expect(wrapper.html()).not.toContain('resume-test')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)
  })

  it('allows a failed static token lookup to be retried without creating another enrollment', async () => {
    const wrapper = mountModal()
    await open(wrapper)
    expect(fetchSystemInfo).not.toHaveBeenCalled()
    fetchSystemInfo.mockRejectedValueOnce(new Error('secret-error-123'))
    await wrapper.get('[data-testid="agents-join-one-time"]').setValue(false)
    await flushPromises()
    expect(wrapper.html()).not.toContain('secret-error-123')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)
    await wrapper.get('[data-testid="agents-join-regenerate"]').trigger('click')
    await flushPromises()
    expect(await commandText(wrapper)).toContain('fixed-token')
    expect(createPkiEnrollmentToken).toHaveBeenCalledOnce()
  })

  it('never interprets an existing node as new when the initial ID list is incomplete', async () => {
    fetchAgentOptions.mockResolvedValueOnce({ ids: ['local'], truncated: true, total: 12345 })
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    expect(fetchAgentOptions).toHaveBeenCalledWith({ idsOnly: true })
    expect(fetchAgentOptions).toHaveBeenCalledOnce()
    expect(wrapper.emitted('node-joined')).toBeUndefined()
    expect(wrapper.get('[data-testid="agents-join-detection"]').text()).toContain('节点列表')
  })

  it('ignores a delayed discovery result after reopening and a delayed credential of the previous session', async () => {
    let resolvePoll
    let resolveCredential
    fetchAgentOptions
      .mockResolvedValueOnce({ ids: ['local'], total: 1 })
      .mockReturnValueOnce(new Promise(resolve => { resolvePoll = resolve }))
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    await wrapper.setProps({ modelValue: false })
    createPkiEnrollmentToken.mockReturnValueOnce(new Promise(resolve => { resolveCredential = resolve }))
    await open(wrapper)
    await wrapper.setProps({ modelValue: false })
    await open(wrapper)
    resolveCredential({ token: 'old-credential' })
    resolvePoll({ items: [{ id: 'stale', online: true }] })
    await flushPromises()
    expect(wrapper.emitted('node-joined')).toBeUndefined()
    expect(await commandText(wrapper)).toContain('sample-only')
    expect(wrapper.html()).not.toContain('old-credential')
  })

  it('retries transient failures, ignores returning nodes and allows a choice of multiple new nodes', async () => {
    const one = { id: 'a', online: true }
    const two = { id: 'b', online: true }
    fetchAgentOptions
      .mockResolvedValueOnce({ ids: ['old', 'local'], total: 2 })
      .mockRejectedValueOnce(new Error('temporary'))
      .mockResolvedValueOnce({ items: [{ id: 'old', online: true }, { id: 'offline', online: false }, one, two] })
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    expect(wrapper.get('[data-testid="agents-join-waiting"]').text()).toContain('重试')
    await vi.advanceTimersByTimeAsync(3000)
    const candidates = wrapper.findAll('[data-testid="agents-join-candidate"]')
    expect(candidates).toHaveLength(2)
    expect(wrapper.emitted('node-joined')).toBeUndefined()
    await candidates[1].trigger('click')
    expect(wrapper.emitted('node-joined')).toEqual([[two]])
    expect(wrapper.find('[data-testid="command-snippet"]').exists()).toBe(false)
    await wrapper.get('[data-testid="agents-join-another"]').trigger('click')
    await flushPromises()
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="agents-join-online-success"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(true)
  })

  it('checks the selected ID, waits for an applied revision and stops after confirmation', async () => {
    fetchAgentOptions.mockResolvedValueOnce({ ids: ['old'] }).mockResolvedValueOnce({ items: [{ id: 'new', online: true }] })
    fetchAgent.mockResolvedValueOnce({ id: 'new', status: 'online', current_revision: 0 })
      .mockResolvedValueOnce({ id: 'new', status: 'online', desired_revision: 4, current_revision: 2 })
      .mockResolvedValueOnce({ id: 'new', status: 'online', desired_revision: 4, current_revision: 4 })
    const wrapper = mountModal()
    await open(wrapper)
    expect(fetchAgent).not.toHaveBeenCalled()
    await manualCheck(wrapper)
    const sync = () => wrapper.get('[data-testid="agents-join-sync"]').text()
    expect(sync()).toContain('同步待确认')
    expect(fetchAgent).toHaveBeenCalledWith('new')
    await vi.advanceTimersByTimeAsync(3000)
    expect(sync()).toContain('配置待同步')
    await vi.advanceTimersByTimeAsync(3000)
    expect(sync()).toContain('配置已同步 · 版本 4')
    await vi.advanceTimersByTimeAsync(30000)
    expect(fetchAgent).toHaveBeenCalledTimes(3)
  })

  it('withdraws a discovered node after a denied sync check until a successful read', async () => {
    fetchAgentOptions.mockResolvedValueOnce({ ids: [] })
      .mockResolvedValueOnce({ items: [{ id: 'private-node', online: true }] })
    fetchAgent.mockRejectedValueOnce({ response: { status: 403 } })
      .mockRejectedValueOnce({ status: 503 })
      .mockResolvedValueOnce({ id: 'private-node', status: 'online', current_revision: 2 })
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    const retry = () => wrapper.get('[data-testid="agents-join-sync-retry"]').trigger('click')
    expect(wrapper.text()).not.toContain('private-node')
    expect(wrapper.find('[data-testid="agents-join-publish-btn"]').exists()).toBe(false)
    await retry()
    await flushPromises()
    expect(wrapper.text()).not.toContain('private-node')
    expect(wrapper.find('[data-testid="agents-join-view-node-btn"]').exists()).toBe(false)
    await retry()
    await flushPromises()
    expect(wrapper.text()).toContain('private-node')
    expect(wrapper.find('[data-testid="agents-join-publish-btn"]').exists()).toBe(true)
  })

  it('keeps the selected node during a transient read failure and distinguishes upgrade and apply blocks', async () => {
    fetchAgentOptions.mockResolvedValueOnce({ ids: ['old'] }).mockResolvedValueOnce({ items: [{ id: 'new', online: true }] })
    fetchAgent.mockRejectedValueOnce(new Error('private')).mockResolvedValueOnce({ id: 'new', status: 'online', config_blocked: 'needs_upgrade' })
      .mockResolvedValueOnce({ id: 'new', status: 'online', last_apply_status: 'failed', last_apply_message: 'port in use' })
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    expect(wrapper.text()).not.toContain('private')
    const retry = () => wrapper.get('[data-testid="agents-join-sync-retry"]').trigger('click')
    await retry()
    await flushPromises()
    expect(wrapper.text()).toContain('请先升级节点')
    expect(wrapper.get('[data-testid="agents-join-publish-btn"]').element.disabled).toBe(true)
    await retry()
    await flushPromises()
    expect(wrapper.text()).toContain('port in use')
    expect(fetchAgent).toHaveBeenCalledTimes(3)
  })

  it('can ignore unrelated new nodes and stop polling when the platform changes', async () => {
    const unrelated = [{ id: 'a', online: true }, { id: 'b', online: true }]
    fetchAgentOptions
      .mockResolvedValueOnce({ ids: [], total: 0 })
      .mockResolvedValue({ items: unrelated })
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    await wrapper.get('[data-testid="agents-join-skip-candidates"]').trigger('click')
    await vi.advanceTimersByTimeAsync(3100)
    expect(wrapper.find('[data-testid="agents-join-candidates"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agents-join-waiting"]').exists()).toBe(true)
    await platformTab(wrapper, 'Windows').trigger('click')
    await vi.advanceTimersByTimeAsync(30000)
    expect(fetchAgentOptions).toHaveBeenCalledTimes(3)
    expect(wrapper.emitted('node-joined')).toBeUndefined()
    expect(wrapper.find('[data-testid="agents-join-waiting"]').exists()).toBe(false)
  })
})

describe('AgentJoinModal en-US zero-leak', () => {
  useEnglishLocale()

  it('renders the join flow without Chinese', async () => {
    createPkiEnrollmentToken.mockResolvedValue({ token: 'tok', expires_at: '2030-01-01T00:00:00Z' })
    const wrapper = mountModal()
    await open(wrapper)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await platformTab(wrapper, 'Windows').trigger('click')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
