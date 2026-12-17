import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AgentUpgradeGuideModal from './AgentUpgradeGuideModal.vue'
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

    // Windows: downloads windows binary from /panel-api/public/agent-assets/, restarts service/task,
    // and hint uses /panel-api/public/join-agent.ps1 (works behind custom PanelPublicPath)
    const winTab = tabs.find((tab) => tab.text() === 'Windows')
    await winTab.trigger('click')
    await nextTick()
    const winCmd = wrapper.get('[data-testid="agent-upgrade-guide-command"] .copy-field__value').text()
    expect(winCmd).toContain(`${origin}/panel-api/public/agent-assets/nre-agent-windows-$arch.exe`)
    expect(winCmd).toContain("Stop-ScheduledTask -TaskName 'NRE-Agent'")
    expect(winCmd).toContain("Stop-Service -Name 'nre-agent'")
    expect(winCmd).not.toContain('-Upgrade')
    expect(winCmd).not.toMatch(/\/join-agent\.ps1/)
    const winHint = wrapper.get('[data-testid="agent-upgrade-guide-hint"]').text()
    expect(winHint).toContain(`${origin}/panel-api/public/join-agent.ps1`)
    expect(winHint).toContain('-RegisterToken')
    expect(winHint).toContain('-InstallService')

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
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    for (const tab of wrapper.findAll('[role="tab"]')) {
      await tab.trigger('click')
      await nextTick()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }

    wrapper.unmount()
  })
})
