import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AgentJoinModal, { powershellRemoteInvoke } from './AgentJoinModal.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const createPkiEnrollmentToken = vi.fn()
const fetchSystemInfo = vi.fn()
const fetchAgentOptions = vi.fn()
const routerPush = vi.fn().mockResolvedValue()

vi.mock('../../api', () => ({
  fetchSystemInfo: (...args) => fetchSystemInfo(...args),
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

function commandText(wrapper) {
  return wrapper.find('.cmd-snippet__code').exists()
    ? wrapper.get('.cmd-snippet__code').text()
    : wrapper.get('.join-command-line').text()
}

beforeEach(() => {
  createPkiEnrollmentToken.mockReset()
  createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  fetchSystemInfo.mockReset()
  fetchSystemInfo.mockResolvedValue({ master_register_token: 'fixed-token' })
  fetchAgentOptions.mockReset()
  fetchAgentOptions.mockResolvedValue({ items: [{ id: 'local', name: 'Local', online: true, status: 'online' }], total: 1 })
  routerPush.mockReset().mockResolvedValue()
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
})

describe('AgentJoinModal', () => {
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

    const command = commandText(wrapper)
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

    const command = commandText(wrapper)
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
    expect(commandText(wrapper)).toContain('--install-launchd')
    expect(wrapper.findAll('.join-steps li')).toHaveLength(3)
  })

  it('registers with the script download origin when using a fixed token', async () => {
    const wrapper = mountModal()
    await open(wrapper)

    await wrapper.get('[data-testid="agents-join-one-time"]').setValue(false)
    await nextTick()
    expect(wrapper.get('[data-testid="agents-join-status"]').text()).toContain('不会签发 Relay mTLS')

    const linuxCommand = commandText(wrapper)
    expect(linuxCommand).toContain(`${window.location.origin}/panel-api/public/join-agent.sh`)
    expect(linuxCommand).toContain(`--master-url '${window.location.origin}'`)
    expect(linuxCommand).toContain("--register-token 'fixed-token' --fixed-register-token")
    expect(wrapper.find('[data-testid="agents-join-regenerate"]').exists()).toBe(false)

    await platformTab(wrapper, 'Windows').trigger('click')
    const command = commandText(wrapper)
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
    createPkiEnrollmentToken.mockRejectedValueOnce(new Error('内部 PKI 不可用'))
    const wrapper = mountModal()
    await open(wrapper)

    expect(wrapper.get('[data-testid="agents-join-status"]').text()).toContain('内部 PKI 不可用')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)

    createPkiEnrollmentToken.mockResolvedValueOnce({ token: 'retry-token', expires_at: '2030-01-01T00:00:00Z' })
    await wrapper.get('[data-testid="agents-join-regenerate"]').trigger('click')
    await flushPromises()
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(2)
    expect(commandText(wrapper)).toContain("--register-token 'retry-token'")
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

      expect(commandText(wrapper)).toContain('-ConfigureFirewall')
      expect(wrapper.find('[data-testid="agents-join-windows-modes"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="agents-join-offline-guide"]').exists()).toBe(true)

      await wrapper.get('[data-testid="agents-join-windows-firewall-checkbox"]').setValue(false)
      await nextTick()
      expect(commandText(wrapper)).toContain('-SkipFirewall')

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
