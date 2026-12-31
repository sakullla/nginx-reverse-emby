import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import ComposerResult from './ComposerResult.vue'
import PortAccessModeCards from './PortAccessModeCards.vue'
import ServicePortEntryField from '../fields/ServicePortEntryField.vue'
import { createEmptyDraft, draftToServiceInput } from '../fields/serviceFormModel'
import { setLocale } from '../../../i18n'
import { collectLeakedChinese } from '../../../test/zeroLeak'

const retryService = vi.fn()
const previewService = vi.fn()

vi.mock('../../../api', () => ({
  previewService: (...args) => previewService(...args),
  retryService: (...args) => retryService(...args)
}))

vi.mock('../../../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

const mounted = []

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  retryService.mockReset().mockResolvedValue({ service: { id: 10 } })
  previewService.mockReset().mockResolvedValue({ valid: true, plan_token: 'retry-bound' })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  setLocale('zh-CN', { persist: false })
})

describe('ComposerResult live progress timeline & inline remediation', () => {
  it('keeps a loopback address local when the live web entry changes', async () => {
    const service = {
      id: 19, kind: 'web', status: 'active', entry_agent_id: 'home',
      entry: { frontend_url: 'https://app.example.com' },
      nodes: [{ agent_id: 'home', state: 'applied', applied_revision: 2, required_revision: 2 }],
      certificate: { state: 'ready' }
    }
    const wrapper = mount(ComposerResult, { props: { result: { service } } })
    mounted.push(wrapper)
    expect(wrapper.get('[data-testid="wizard-open-entry"]').attributes('href')).toBe(service.entry.frontend_url)
    await wrapper.setProps({ liveService: { ...service, entry: { frontend_url: 'http://localhost:8096' } } })
    expect(wrapper.find('[data-testid="wizard-open-entry"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('localhost:8096')
  })

  it('requires fresh client evidence and a current deployment even when an internal probe succeeds', async () => {
    const service = {
      id: 19, kind: 'web', status: 'active', entry_agent_id: 'home',
      entry: { frontend_url: 'https://app.example.com' },
      nodes: [{ agent_id: 'home', state: 'applied', applied_revision: 2, required_revision: 2 }],
      certificate: { state: 'ready' },
      checks: [{ kind: 'probe', agent_id: 'home', status: 'ok' }],
      client_check: { confirmed: true, stale: true }
    }
    const wrapper = mount(ComposerResult, { props: { result: { service } } })
    mounted.push(wrapper)
    const state = () => wrapper.get('[data-testid="composer-checklist-verify"]').attributes('data-checklist-state')
    expect(state()).toBe('ready')
    expect(wrapper.get('[data-testid="result-probe"]').text()).toContain('节点到应用')
    expect(wrapper.get('[data-testid="composer-checklist-verify"]').text()).toContain('浏览器')
    const current = { ...service, client_check: { confirmed: true } }
    await wrapper.setProps({ liveService: current })
    expect(state()).toBe('done')
    await wrapper.setProps({ liveService: { ...current, certificate: null } })
    expect(state()).toBe('pending')
    expect(wrapper.get('[data-testid="wizard-next-steps"]').text()).toContain('尚未收到证书状态')
    expect(wrapper.find('[data-testid="wizard-open-entry"]').exists()).toBe(false)
    await wrapper.setProps({ liveService: { ...current, nodes: [{ ...current.nodes[0], required_revision: 3 }] } })
    expect(state()).toBe('pending')
    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('active')
    await wrapper.setProps({ liveService: { ...current, nodes: [{ ...current.nodes[0], online: false }] } })
    expect(state()).toBe('failed')
    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('blocked')
  })

  it('switches verification and troubleshooting to the listener scope on refresh', async () => {
    const service = {
      id: 12, kind: 'port', status: 'active', entry_agent_id: 'local',
      entry: { protocol: 'tcp', listen_port: 8088, listen_host: '::1' },
      remediations: [{ id: 'copy_firewall_command', command: 'sudo ufw allow 8088/tcp' }]
    }
    const wrapper = mount(ComposerResult, {
      props: { result: { service }, agents: [{ id: 'local', public_host: 'entry.example.org' }] }
    })
    mounted.push(wrapper)
    await wrapper.get('[data-testid="composer-troubleshoot-toggle"]').trigger('click')
    expect(wrapper.text()).toContain('[::1]:8088')
    expect(wrapper.get('[data-testid="composer-checklist-verify"]').text()).toContain('回环地址')
    expect(wrapper.text()).not.toContain('安全组')
    expect(wrapper.find('[data-testid="composer-result-firewall"]').exists()).toBe(false)
    await wrapper.setProps({ liveService: { ...service, entry: { ...service.entry, listen_host: '::' } } })
    expect(wrapper.text()).toContain('entry.example.org:8088')
    expect(wrapper.get('[data-testid="composer-result-firewall"]').text()).toContain('8088/tcp')
    expect(wrapper.text()).not.toContain('回环地址')
  })

  it('explains the limits of a port probe and how to verify both protocols', async () => {
    const service = {
      id: 24, kind: 'port', status: 'active', entry_agent_id: 'edge',
      entry: { protocol: 'udp', listen_port: 25566, listen_port_end: 25570 }
    }
    const wrapper = mount(ComposerResult, {
      props: { result: { service }, agents: [{ id: 'edge', public_host: 'game.example.org' }] }
    })
    mounted.push(wrapper)
    expect(wrapper.text()).toContain('game.example.org:25566-25570')
    const verify = () => wrapper.get('[data-testid="composer-checklist-verify"]').text()
    expect(verify()).toContain('UDP')
    expect(verify()).toContain('起点和终点')
    await wrapper.setProps({ liveService: { ...service, entry: { protocol: 'tcp_udp', listen_port: 25566 } } })
    expect(verify()).toContain('TCP 连通不代表 UDP')
    expect(verify()).not.toContain('起点和终点')
  })

  it('keeps the last status on refresh failure and reviews a versioned retry before sending it', async () => {
    const service = {
      id: 12,
      version: 'failed-v2',
      kind: 'web',
      entry: { frontend_url: 'https://failed.example.com' },
      status: 'failed',
      nodes: [{ agent_id: 'local', state: 'failed', online: true }]
    }
    const wrapper = mount(ComposerResult, { props: { result: { service }, refreshFailed: true }, attachTo: document.body })
    mounted.push(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain('上次获取')
    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('failed')
    await wrapper.get('[data-testid="composer-refresh"]').trigger('click')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
    await wrapper.get('[data-testid="composer-result-edit-btn"]').trigger('click')
    expect(wrapper.emitted('view-service')).toEqual([[12, 'settings']])
    await wrapper.get('[data-testid="composer-result-retry-btn"]').trigger('click')
    await flushPromises()
    expect(previewService).toHaveBeenCalledWith({}, expect.objectContaining({ id: 12, version: 'failed-v2', action: 'retry' }))
    expect(retryService).not.toHaveBeenCalled()
    document.querySelector('[data-testid="apply-service-action"]').click()
    await flushPromises()
    expect(retryService).toHaveBeenCalledWith(12, expect.objectContaining({
      planToken: 'retry-bound', version: 'failed-v2', idempotencyKey: expect.any(String)
    }))
  })

  it('offers a return to the list when the response does not include a service', async () => {
    const wrapper = mount(ComposerResult, { props: { result: {} } })
    mounted.push(wrapper)
    expect(wrapper.find('[data-testid="wizard-submit-result"]').exists()).toBe(false)
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(wrapper.emitted('back-to-list')).toHaveLength(1)
  })

  it('progresses from pending to active and surfaces inline retry + listen error when blocked', async () => {
    const wrapper = mount(ComposerResult, {
      props: {
        result: {
          service: {
            id: 10,
            kind: 'web',
            name: 'Media',
            entry_agent_id: 'win-1',
            entry: { frontend_url: 'https://media.example.com' },
            status: 'pending',
            nodes: [{ agent_id: 'win-1', name: 'Win Node', roles: ['entry'], state: 'pending', online: true }],
            certificate: { state: 'pending', domain: 'media.example.com' },
            remediations: [
              { id: 'copy_firewall_command', action: 'copy_command', command: 'New-NetFirewallRule -LocalPort 443' }
            ]
          }
        }
      }
    })
    mounted.push(wrapper)

    expect(wrapper.get('[data-testid="composer-step-saved"]').attributes('data-step-state')).toBe('done')
    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('active')
    expect(wrapper.get('[data-testid="composer-step-cert"]').attributes('data-step-state')).toBe('active')
    expect(wrapper.get('[data-testid="composer-step-ready"]').attributes('data-step-state')).toBe('pending')

    // Simulate node failure with Windows listen error
    await wrapper.setProps({
      liveService: {
        id: 10,
        kind: 'web',
        name: 'Media',
        entry_agent_id: 'win-1',
        entry: { frontend_url: 'https://media.example.com' },
        status: 'failed',
        listen_error: {
          code: 'windows_port_in_use_http_sys',
          summary: 'Port 443 is already in use on Windows by HTTP.sys.',
          command: 'netstat -ano | findstr :443'
        },
        nodes: [{ agent_id: 'win-1', name: 'Win Node', roles: ['entry'], state: 'failed', online: true, message: 'WSAEADDRINUSE' }],
        certificate: { state: 'pending', domain: 'media.example.com' },
        remediations: [
          { id: 'copy_firewall_command', action: 'copy_command', command: 'New-NetFirewallRule -LocalPort 443' }
        ]
      }
    })
    await nextTick()

    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('failed')
    expect(wrapper.get('[data-testid="composer-result-listen-error"]').text()).toContain('HTTP.sys')
    expect(wrapper.get('[data-testid="composer-result-listen-error"]').text()).not.toContain('already in use on Windows')
    expect(wrapper.get('[data-testid="composer-step-nodes"]').text()).not.toContain('already in use on Windows')
    expect(wrapper.find('[data-testid="composer-result-firewall"]').exists()).toBe(false)
    await wrapper.get('[data-testid="composer-troubleshoot-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="composer-result-firewall"]').text()).toContain('New-NetFirewallRule')
    await wrapper.get('[data-testid="composer-troubleshoot-toggle"]').trigger('click')

    await wrapper.get('[data-testid="composer-result-retry-btn"]').trigger('click')
    await flushPromises()
    expect(retryService).toHaveBeenCalledWith(10)

    // Simulate live recovery to active + ready certificate
    await wrapper.setProps({
      liveService: {
        id: 10,
        kind: 'web',
        name: 'Media',
        entry_agent_id: 'win-1',
        entry: { frontend_url: 'https://media.example.com' },
        status: 'active',
        nodes: [{ agent_id: 'win-1', name: 'Win Node', roles: ['entry'], state: 'applied', online: true }],
        certificate: { state: 'ready', domain: 'media.example.com' }
      }
    })
    await nextTick()
    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('done')
    expect(wrapper.get('[data-testid="composer-step-cert"]').attributes('data-step-state')).toBe('done')
    expect(wrapper.get('[data-testid="composer-step-ready"]').attributes('data-step-state')).toBe('done')

    expect(wrapper.get('[data-testid="composer-checklist-verify"]').attributes('data-checklist-state')).toBe('ready')

    // "Can't open it?" quick help is collapsed by default and opens on click
    expect(wrapper.get('[data-testid="composer-troubleshoot-toggle"]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-testid="composer-troubleshoot-panel"]').exists()).toBe(false)
    await wrapper.get('[data-testid="composer-troubleshoot-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="composer-troubleshoot-toggle"]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[data-testid="composer-troubleshoot-panel"]').exists()).toBe(true)
    await wrapper.get('[data-testid="composer-troubleshoot-diagnostics-btn"]').trigger('click')
    expect(wrapper.emitted('view-service')).toEqual([[10, 'diagnostics']])
    await wrapper.get('[data-testid="result-details-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="composer-troubleshoot-panel"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="result-details-toggle"]').attributes('aria-expanded')).toBe('true')
    await wrapper.get('[data-testid="composer-troubleshoot-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="result-details-toggle"]').attributes('aria-expanded')).toBe('false')
  })

  it('renders ComposerResult timeline and troubleshooting cleanly in en-US without leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(ComposerResult, {
      props: {
        result: {
          service: {
            id: 12,
            kind: 'port',
            name: 'Game',
            entry_agent_id: 'local',
            entry: { protocol: 'tcp_udp', listen_port: 25565 },
            status: 'active',
            nodes: [{ agent_id: 'local', name: 'Local', roles: ['entry'], state: 'applied', online: true }]
          }
        }
      }
    })
    mounted.push(wrapper)

    expect(wrapper.find('[data-testid="composer-step-cert"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="composer-step-nodes"]').attributes('data-step-state')).toBe('done')
    await wrapper.get('[data-testid="composer-troubleshoot-toggle"]').trigger('click')
    expect(wrapper.text()).toContain('TCP+UDP')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})

describe('Port TCP+UDP support and incompatible mode switch confirmation', () => {
  it('navigates access modes from the keyboard and preserves later port edits on undo', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.protocol = 'udp'
    const wrapper = mount(PortAccessModeCards, { props: { draft }, attachTo: document.body })
    mounted.push(wrapper)
    await wrapper.get('summary').trigger('click')
    const single = wrapper.get('[data-testid="wizard-port-mode-single"]')
    const range = wrapper.get('[data-testid="wizard-port-mode-range"]')
    await single.trigger('keydown', { key: 'ArrowRight', isComposing: true })
    expect(draft.port_range_enabled).toBe(false)
    await single.trigger('keydown', { key: 'ArrowRight' })
    await nextTick()
    expect(draft.port_range_enabled).toBe(true)
    expect(document.activeElement).toBe(range.element)
    await range.trigger('keydown', { key: 'ArrowRight' })
    await nextTick()
    expect(draft.protocol).toBe('udp')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="port-mode-switch-cancel-btn"]').element)
    await wrapper.get('[data-testid="port-mode-switch-confirm-btn"]').trigger('click')
    expect(draft.protocol).toBe('tcp')
    expect(draft.listen_mode).toBe('tls_sni')
    draft.listen_port = '8443'
    await wrapper.get('[data-testid="port-mode-switch-undo-btn"]').trigger('click')
    expect(draft.protocol).toBe('udp')
    expect(draft.port_range_enabled).toBe(true)
    expect(draft.listen_port).toBe('8443')
  })

  it('supports tcp_udp for single port & range, prompts before switching to proxy, supports undo, and labels UDP accurately for tls_sni', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.protocol = 'tcp_udp'
    draft.listen_port = '25565'
    draft.port_backends = [{ host: '127.0.0.1', port: '25565' }]

    const input = draftToServiceInput(draft)
    expect(input.entry.protocol).toBe('tcp_udp')

    const entryWrapper = mount(ServicePortEntryField, { props: { draft } })
    mounted.push(entryWrapper)
    expect(entryWrapper.text()).toContain('TCP + UDP')

    const modesWrapper = mount(PortAccessModeCards, { props: { draft } })
    mounted.push(modesWrapper)
    await modesWrapper.get('[data-testid="wizard-port-modes-toggle"]').trigger('click')
    await modesWrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    await nextTick()

    // Prompt appears BEFORE mutating protocol or listen_mode
    expect(draft.listen_mode).toBe('tcp')
    expect(draft.protocol).toBe('tcp_udp')
    expect(modesWrapper.get('[data-testid="port-mode-switch-confirm"]').text()).toContain('TCP + UDP')

    // Cancel preserves tcp_udp
    await modesWrapper.get('[data-testid="port-mode-switch-cancel-btn"]').trigger('click')
    await nextTick()
    expect(draft.protocol).toBe('tcp_udp')
    expect(modesWrapper.find('[data-testid="port-mode-switch-confirm"]').exists()).toBe(false)

    // Re-click proxy and confirm -> mutates to proxy + tcp while keeping port
    await modesWrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    await nextTick()
    await modesWrapper.get('[data-testid="port-mode-switch-confirm-btn"]').trigger('click')
    await nextTick()

    expect(draft.listen_mode).toBe('proxy')
    expect(draft.protocol).toBe('tcp')
    expect(draft.listen_port).toBe('25565')
    expect(modesWrapper.get('[data-testid="port-mode-switch-notice"]').text()).toContain('TCP + UDP')

    // Undo restores previous tcp_udp + single mode
    await modesWrapper.get('[data-testid="port-mode-switch-undo-btn"]').trigger('click')
    await nextTick()
    expect(draft.listen_mode).toBe('tcp')
    expect(draft.protocol).toBe('tcp_udp')

    // Switching from UDP (not TCP+UDP) to TLS SNI labels UDP accurately
    draft.protocol = 'udp'
    await modesWrapper.get('[data-testid="wizard-port-mode-tlsSni"]').trigger('click')
    await nextTick()
    expect(draft.protocol).toBe('udp')
    const udpPrompt = modesWrapper.get('[data-testid="port-mode-switch-confirm"]').text()
    expect(udpPrompt).toContain('UDP')
    expect(udpPrompt).not.toContain('TCP + UDP')
  })
})
