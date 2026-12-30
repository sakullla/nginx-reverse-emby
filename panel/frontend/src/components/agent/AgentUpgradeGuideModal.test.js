// @vitest-environment-options { "url": "https://panel.example.com/" }
import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AgentUpgradeGuideModal, { buildWindowsUpgradeCommand } from './AgentUpgradeGuideModal.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const BaseModalStub = {
  name: 'BaseModal',
  props: ['modelValue', 'title', 'subtitle', 'size', 'showFooter', 'dataTest'],
  emits: ['update:modelValue'],
  template: `
    <div v-if="modelValue" class="modal-stub" :data-test="dataTest">
      <div class="modal-title">{{ title }}</div>
      <div v-if="subtitle" class="modal-subtitle">{{ subtitle }}</div>
      <slot />
      <div v-if="showFooter" class="modal-footer"><slot name="footer" /></div>
    </div>
  `
}

function mountModal(props = {}) {
  return mount(AgentUpgradeGuideModal, {
    props: {
      modelValue: true,
      agents: [
        {
          id: 'edge-old',
          name: 'HK Legacy',
          version: '0.9.4',
          runtime_package_platform: 'linux',
          runtime_package_arch: 'amd64',
          config_blocked: 'needs_upgrade'
        }
      ],
      showNodeLinks: true,
      ...props
    },
    global: {
      stubs: {
        BaseModal: BaseModalStub
      }
    }
  })
}

describe('AgentUpgradeGuideModal', () => {
  afterEach(() => {
    delete window.__NRE_PANEL_BASE__
  })

  it('renders real supported manual upgrade commands for Linux, macOS, and Windows without fabricated flags', async () => {
    window.__NRE_PANEL_BASE__ = '/panel-secret/'
    const wrapper = mountModal()
    const origin = window.location.origin.replace(/\/+$/, '')

    // Linux: official join-agent.sh repair-systemd subcommand
    const linuxCmd = wrapper.get('[data-testid="agent-upgrade-guide-command"] .copy-field__value').text()
    expect(linuxCmd).toBe(`curl -fsSL '${origin}/panel-api/public/join-agent.sh' | sh -s -- repair-systemd`)
    expect(linuxCmd).not.toContain('--upgrade')
    expect(wrapper.get('[data-testid="agent-upgrade-guide-hint"]').text()).toContain('/var/lib/nre-agent/agent.env')

    // macOS: downloads darwin binary from /panel-api/public/agent-assets/ and reloads launchd
    const tabs = wrapper.findAll('[role="tab"]')
    const macTab = tabs.find((tab) => tab.text() === 'macOS')
    await macTab.trigger('click')
    await nextTick()
    const macCmd = wrapper.get('[data-testid="agent-upgrade-guide-command"] .copy-field__value').text()
    expect(macCmd).toContain(`${origin}/panel-api/public/agent-assets/nre-agent-darwin-$ARCH`)
    expect(macCmd).toContain('com.nginx-reverse-emby.agent.plist')
    expect(macCmd).not.toContain('--upgrade')
    expect(wrapper.get('[data-testid="agent-upgrade-guide-hint"]').text()).toContain('--register-token')

    // Windows: verified join-agent.ps1 -Upgrade one-liner (with TLS 1.2 prefix on HTTPS,
    // works behind custom PanelPublicPath)
    const winTab = tabs.find((tab) => tab.text() === 'Windows')
    await winTab.trigger('click')
    await nextTick()
    const winCmd = wrapper.get('[data-testid="agent-upgrade-guide-command"] .copy-field__value').text()
    expect(winCmd).toBe(
      `[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; & ([scriptblock]::Create((irm '${origin}/panel-api/public/join-agent.ps1'))) -Upgrade -MasterUrl '${origin}' -AssetBaseUrl '${origin}/panel-api/public/agent-assets'`
    )
    expect(winCmd).not.toContain('Stop-ScheduledTask')
    const winHint = wrapper.get('[data-testid="agent-upgrade-guide-hint"]').text()
    expect(winHint).toContain(`${origin}/panel-api/public/join-agent.ps1`)
    expect(winHint).toContain('SHA-256')
    expect(winHint).toContain('原生 Windows 服务')
    expect(winHint).toContain('-RegisterToken')
    expect(winHint).toContain('-InstallService')

    wrapper.unmount()
  })

  it('omits the TLS 1.2 prefix for HTTP origins while adding it for HTTPS origins', () => {
    expect(buildWindowsUpgradeCommand('http://192.168.1.10:8080')).toBe(
      `& ([scriptblock]::Create((irm 'http://192.168.1.10:8080/panel-api/public/join-agent.ps1'))) -Upgrade -MasterUrl 'http://192.168.1.10:8080' -AssetBaseUrl 'http://192.168.1.10:8080/panel-api/public/agent-assets'`
    )
    expect(buildWindowsUpgradeCommand('https://panel.example.com/')).toBe(
      `[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; & ([scriptblock]::Create((irm 'https://panel.example.com/panel-api/public/join-agent.ps1'))) -Upgrade -MasterUrl 'https://panel.example.com' -AssetBaseUrl 'https://panel.example.com/panel-api/public/agent-assets'`
    )
  })

  it.each([
    ['windows-amd64', 'windows'],
    ['windows', 'windows'],
    ['darwin-arm64', 'macos'],
    ['macos', 'macos'],
    ['linux-arm64', 'linux'],
    ['', 'linux']
  ])('auto-selects the matching platform tab on open for %s -> %s', async (platform, expectedTab) => {
    const wrapper = mountModal({
      modelValue: false,
      agents: [],
      agent: {
        id: 'node-1',
        name: 'Target Node',
        version: '0.9.4',
        runtime_package_platform: platform
      }
    })
    await wrapper.setProps({ modelValue: true })
    await nextTick()

    expect(wrapper.get(`[data-testid="agent-upgrade-guide-platform-${expectedTab}"]`).attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

  it('scopes the command to matching platforms and preserves a manual choice on refresh', async () => {
    const agents = [
      { id: 'a', name: 'Lab', platform: 'linux/arm64' },
      { id: 'b', name: 'Office', platform: 'windows-amd64', desired_version: 'v1.0' }
    ]
    const wrapper = mountModal({ agents })
    const note = () => wrapper.get('[data-testid="upgrade-command-scope"]').text()
    expect(note()).toContain('Lab')
    expect(note()).not.toContain('Office')
    expect(wrapper.find('[data-testid="upgrade-check-lock"]').exists()).toBe(true)
    await wrapper.get('[data-testid="agent-upgrade-guide-platform-windows"]').trigger('click')
    expect(note()).toContain('Office')
    await wrapper.setProps({ agents: [agents[0]] })
    expect(note()).toContain('请核对')
    expect(wrapper.get('.copy-field__value').text()).toContain('-Upgrade')
    await wrapper.setProps({ modelValue: false })
    await wrapper.setProps({ modelValue: true })
    expect(wrapper.get('.copy-field__value').text()).toContain('repair-systemd')
    wrapper.unmount()
  })

  it('explains that restarting after upgrade automatically clears the config gate', () => {
    const wrapper = mountModal()
    const subtitle = wrapper.get('.modal-subtitle').text()
    expect(subtitle).toContain('重启')
    expect(subtitle).toContain('门控会自动解除')
    expect(subtitle).toContain('同步最新配置')
    wrapper.unmount()
  })

  it('emits view-node and closes when clicking a node link', async () => {
    const wrapper = mountModal()
    await wrapper.get('.upgrade-guide__node-link').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([false])
    expect(wrapper.emitted('view-node')?.[0]?.[0]).toMatchObject({ id: 'edge-old' })
    wrapper.unmount()
  })
})

describe('AgentUpgradeGuideModal en-US zero-leak', () => {
  useEnglishLocale()

  it('renders all three platform tabs without Chinese text', async () => {
    const wrapper = mountModal()
    expect(wrapper.get('.modal-subtitle').text()).toContain('gate clears automatically')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    for (const tab of wrapper.findAll('[role="tab"]')) {
      await tab.trigger('click')
      await nextTick()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }

    wrapper.unmount()
  })
})
