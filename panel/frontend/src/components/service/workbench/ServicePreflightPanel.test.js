import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import ServicePreflightPanel from './ServicePreflightPanel.vue'
import { createEmptyDraft, draftToServiceInput } from '../fields/serviceFormModel'
import { setLocale } from '../../../i18n'
import { collectLeakedChinese } from '../../../test/zeroLeak'

const preflightService = vi.fn()

vi.mock('../../../api', () => ({
  preflightService: (...args) => preflightService(...args)
}))

const mounted = []

function mountPanel({ draft, routeInfo = null, entryAgent = { id: 'local', name: 'Local', platform: 'linux/amd64' } }) {
  const wrapper = mount({
    components: { ServicePreflightPanel },
    setup() {
      return {
        draft,
        entryAgent,
        routeInfo,
        get input() {
          return draftToServiceInput(draft)
        }
      }
    },
    template: '<ServicePreflightPanel :draft="draft" :input="input" :entry-agent="entryAgent" :route-info="routeInfo" />'
  })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  preflightService.mockReset()
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  setLocale('zh-CN', { persist: false })
})

describe('ServicePreflightPanel', () => {
  it('tests backend reachability and DNS lookup, invalidates stale results on edit, and ignores out-of-order responses', async () => {
    let resolveSlow
    const slowPromise = new Promise((resolve) => { resolveSlow = resolve })
    preflightService
      .mockReturnValueOnce(slowPromise)
      .mockResolvedValueOnce({
        entry_agent_id: 'local',
        entry_agent_platform: 'linux/amd64',
        firewall_command: 'sudo ufw allow 443/tcp',
        backend: {
          checked: true,
          agent_id: 'local',
          agent_name: '本机 Agent',
          mode: 'http',
          target: 'http://127.0.0.1:8097',
          reachable: true,
          status: 'reachable',
          http_status_code: 200,
          latency_ms: 14,
          message: 'Backend responded with HTTP 200 in 14ms.'
        },
        dns: null,
        blocking: false
      })
      .mockResolvedValueOnce({
        entry_agent_id: 'local',
        entry_agent_platform: 'linux/amd64',
        firewall_command: 'sudo ufw allow 443/tcp',
        backend: null,
        dns: {
          checked: true,
          domain: 'app.example.com',
          status: 'mismatch',
          resolved_ips: ['203.0.113.99'],
          expected_ips: ['198.51.100.10'],
          suggested_type: 'A',
          suggested_value: '198.51.100.10',
          message: 'Mismatch'
        },
        blocking: false
      })

    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.frontend_host = 'app.example.com'
    draft.web_backends = [{ url: 'http://127.0.0.1:8096' }]

    const wrapper = mountPanel({ draft })
    // Only the combined check is offered at first; the separate ones are one click away.
    expect(wrapper.findAll('button').map((button) => button.text())).toEqual(['快速检查', '检测选项'])
    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    expect(preflightService).toHaveBeenCalledTimes(1)

    // Edit backend while first request is still in flight -> aborts/invalidates first request
    draft.web_backends = [{ url: 'http://127.0.0.1:8097' }]
    await nextTick()

    // Trigger second backend test
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('14ms')
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('HTTP 200')

    // Late resolution of the stale first request must NOT overwrite newer result
    resolveSlow({
      entry_agent_id: 'local',
      backend: { checked: true, agent_id: 'local', status: 'unreachable', reachable: false, message: 'stale error' },
      blocking: false
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('14ms')
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).not.toContain('stale error')

    // Check DNS mismatch with suggested A record (never blocks saving)
    await wrapper.get('[data-testid="preflight-check-dns-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="preflight-dns-result"]').text()).toContain('203.0.113.99')
    expect(wrapper.get('[data-testid="preflight-dns-suggestion"]').text()).toContain('198.51.100.10')
    expect(wrapper.find('[data-testid="preflight-nonblocking-note"]').exists()).toBe(true)
    await wrapper.get('[data-testid="preflight-locate-domain"]').trigger('click')
    expect(wrapper.getComponent(ServicePreflightPanel).emitted('locate')).toEqual([['entry.frontend_url']])

    // Editing domain immediately clears stale DNS result
    draft.frontend_host = 'next.example.com'
    await nextTick()
    expect(wrapper.find('[data-testid="preflight-dns-result"]').exists()).toBe(false)
  })

  it('only probes a chosen last-hop owner and leaves the custom route intact', async () => {
    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.path_mode = 'custom'
    draft.relay_layers = [[1], [2, 3]]
    draft.web_backends = [{ url: 'http://[fd00::2]:8080/app' }]
    const routeInfo = reactive({ viaRelay: true, entry: 'Local', nodes: [] })
    const wrapper = mountPanel({ draft, routeInfo })
    const check = '[data-testid="preflight-run-all-btn"]'
    expect(wrapper.get(check).attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="preflight-locate-route"]').trigger('click')
    expect(wrapper.getComponent(ServicePreflightPanel).emitted('locate')).toEqual([['routing.relay_layers']])
    routeInfo.nodes = [{ id: 'east', name: 'East' }, { id: 'west', name: 'West' }]
    await nextTick()
    expect(wrapper.get(check).attributes('disabled')).toBeDefined()
    expect(preflightService).not.toHaveBeenCalled()
    const original = draftToServiceInput(draft)
    await wrapper.get('[data-testid="preflight-node"]').setValue('west')
    let complete
    preflightService.mockReturnValueOnce(new Promise(resolve => { complete = resolve }))
    await wrapper.get(check).trigger('click')
    expect(preflightService.mock.calls[0][0]).toMatchObject({
      entry_agent_id: 'local',
      service_agent_id: 'west',
      routing: original.routing,
      backends: [{ url: 'http://[fd00::2]:8080/app' }],
      check_backend: true,
      check_dns: false
    })
    expect(wrapper.get('[data-testid="preflight-scope"]').text()).toContain('http://[fd00::2]:8080/app')
    expect(wrapper.get('[data-testid="preflight-scope"]').text()).toContain('不经过 Relay')
    await wrapper.get('[data-testid="preflight-node"]').setValue('east')
    complete({ backend: { checked: true, status: 'reachable', agent_id: 'west', latency_ms: 98 } })
    await flushPromises()
    expect(wrapper.find('[data-testid="preflight-backend-result"]').exists()).toBe(false)
    expect(draftToServiceInput(draft)).toEqual(original)
  })

  it('keeps DNS checks independent when a custom route has no confirmed dial node', async () => {
    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.frontend_host = 'files.example.com'
    draft.web_backends = [{ url: 'http://localhost:8080' }]
    preflightService.mockResolvedValueOnce({ dns: null })
    const wrapper = mountPanel({ draft, routeInfo: { viaRelay: true, entry: 'Local', nodes: [] } })
    await wrapper.get('[data-testid="preflight-run-all-btn"]').trigger('click')
    await flushPromises()
    expect(preflightService.mock.calls[0][0]).toMatchObject({ check_backend: false, check_dns: true, backends: [] })
    expect(wrapper.get('[data-testid="preflight-error"]').text()).toContain('DNS')
    expect(wrapper.find('[data-testid="preflight-dns-result"]').exists()).toBe(false)
  })

  it('explains a loopback proxy without exposing credentials or suggesting a public firewall command', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.listen_mode = 'proxy'
    draft.listen_port = '1080'
    draft.listen_host = '127.0.0.1'
    draft.proxy_entry_auth = { enabled: true, username: 'test', password: 'fixture-only' }
    const wrapper = mountPanel({ draft })
    expect(wrapper.get('[data-testid="preflight-proxy-scope"]').text()).toContain('无需开放外部端口')
    expect(wrapper.find('[data-testid="preflight-firewall-command"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="preflight-test-backend-btn"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('fixture-only')
    expect(preflightService).not.toHaveBeenCalled()
  })

  it('keeps the current public port if a previous backend check completes late and hides incomplete port ranges', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.listen_port = '25565'
    draft.port_backends = [{ host: '127.0.0.1', port: '25565' }]
    let complete
    preflightService.mockReturnValueOnce(new Promise(resolve => { complete = resolve }))
    const wrapper = mountPanel({ draft })
    const command = '[data-testid="preflight-firewall-command"]'
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    draft.listen_port = '25566'
    await nextTick()
    complete({
      firewall_command: 'sudo ufw allow 25565/tcp',
      backend: { index: 0, checked: true, reachable: true, status: 'reachable' }
    })
    await flushPromises()
    expect(wrapper.get(command).text()).toContain('25566/tcp')
    expect(wrapper.find('[data-testid="preflight-backend-result"]').exists()).toBe(true)
    draft.port_range_enabled = true
    await nextTick()
    expect(wrapper.find(command).exists()).toBe(false)
    draft.listen_port_end = '25568'
    await nextTick()
    expect(wrapper.get(command).text()).toContain('25566:25568/tcp')
  })

  it('drops public firewall suggestions when only the listener changes to loopback', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.listen_port = '7300'
    draft.port_backends = [{ host: '127.0.0.1', port: '8010' }]
    const wrapper = mountPanel({ draft })
    const command = '[data-testid="preflight-firewall-command"]'
    expect(wrapper.get(command).text()).toContain('7300/tcp')
    let finish
    preflightService.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    draft.listen_host = '127.0.0.1'
    await nextTick()
    finish({
      firewall_command: 'old firewall rule',
      backend: { index: 0, checked: true, reachable: true, status: 'reachable' }
    })
    await flushPromises()
    expect(wrapper.find(command).exists()).toBe(false)
    expect(wrapper.find('[data-testid="preflight-backend-result"]').exists()).toBe(true)
    draft.listen_host = '::1'
    await nextTick()
    expect(wrapper.find(command).exists()).toBe(false)
    draft.listen_host = '::'
    await nextTick()
    expect(wrapper.get(command).text()).toContain('7300/tcp')
  })

  it('shows OS-specific Windows Defender Firewall command for tcp_udp port services on Windows entry nodes', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'win-01' }))
    draft.protocol = 'tcp_udp'
    draft.listen_port = '25565'
    draft.port_backends = [{ host: '127.0.0.1', port: '25565' }]

    const wrapper = mountPanel({
      draft,
      entryAgent: { id: 'win-01', name: 'Win Home', platform: 'windows/amd64' }
    })

    // A port service has a single check, so there is nothing to open first.
    expect(wrapper.find('[data-testid="preflight-options-toggle"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="preflight-test-backend-btn"]').text()).toBe('测后端')
    const fw = wrapper.get('[data-testid="preflight-firewall-hint"]').text()
    expect(fw).toContain('Windows')
    expect(fw).toContain('New-NetFirewallRule')
    expect(fw).toContain('-Protocol TCP -LocalPort 25565')
    expect(fw).toContain('-Protocol UDP -LocalPort 25565')
  })

  it('renders non-blocking failure state in en-US without leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    preflightService.mockResolvedValueOnce({
      entry_agent_id: 'local',
      entry_agent_platform: 'linux/amd64',
      firewall_command: 'sudo ufw allow 8080/tcp',
      backend: {
        checked: true,
        agent_id: 'local',
        agent_name: 'Local Node',
        mode: 'tcp',
        target: '127.0.0.1:8080',
        reachable: false,
        status: 'unreachable',
        reason_code: 'connection_refused',
        message: 'Connection refused by backend host/port.'
      },
      dns: null,
      blocking: false
    })

    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.listen_port = '8080'
    draft.port_backends = [{ host: '127.0.0.1', port: '8080' }]

    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('Connection refused')
    expect(wrapper.find('[data-testid="preflight-nonblocking-note"]').exists()).toBe(true)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('localizes backend reason_code in zh-CN instead of rendering raw English backend message', async () => {
    preflightService
      .mockResolvedValueOnce({
        entry_agent_id: 'local',
        entry_agent_platform: 'linux/amd64',
        backend: {
          checked: true,
          agent_id: 'local',
          agent_name: '本机节点',
          mode: 'tcp',
          target: '127.0.0.1:8080',
          reachable: false,
          status: 'unreachable',
          reason_code: 'connection_refused',
          message: 'Connection refused by backend host/port; confirm the backend service is listening.'
        },
        dns: null,
        blocking: false
      })
      .mockResolvedValueOnce({
        entry_agent_id: 'local',
        entry_agent_platform: 'linux/amd64',
        backend: {
          checked: true,
          agent_id: 'local',
          agent_name: '本机节点',
          mode: 'udp',
          target: '127.0.0.1:51820',
          reachable: false,
          status: 'unsupported',
          reason_code: 'udp_connectionless',
          message: 'UDP is connectionless and cannot verify application liveness with a handshake.'
        },
        dns: null,
        blocking: false
      })

    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.listen_port = '8080'
    draft.port_backends = [{ host: '127.0.0.1', port: '8080' }]

    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()
    const refusedText = wrapper.get('[data-testid="preflight-backend-result"]').text()
    expect(refusedText).toContain('拒绝连接')
    expect(refusedText).not.toContain('Connection refused by backend')

    draft.protocol = 'udp'
    await nextTick()
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()
    const udpText = wrapper.get('[data-testid="preflight-backend-result"]').text()
    expect(udpText).toContain('无连接协议')
    expect(udpText).not.toContain('cannot verify application liveness')
  })

  it('counts UDP rows as unsupported, including results from an older server', async () => {
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.protocol = 'udp'
    draft.port_backends = [{ host: 'a', port: 53 }, { host: 'b', port: 53 }]
    preflightService.mockResolvedValueOnce({
      backends: [0, 1].map(index => ({
        index, checked: index === 0, mode: 'udp', status: 'unsupported', reason_code: 'udp_connectionless'
      }))
    })
    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()
    const summary = wrapper.get('[data-testid="preflight-coverage"]').text()
    expect(summary).toContain('已检查 0/2')
    expect(summary).toContain('不支持 2')
    expect(summary).not.toContain('未验证 2')
    expect(wrapper.text()).not.toContain('仅检查所示节点到后端的连接')
    expect(wrapper.findAll('[data-testid="preflight-backend-result"]')).toHaveLength(2)
  })

  it('distinguishes a running probe timeout from skipped, invalid and offline targets', async () => {
    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.web_backends = ['slow', 'queued', 'server-rejected', 'offline'].map(host => ({ url: 'https://' + host }))
    preflightService.mockResolvedValueOnce({
      backends: ['timeout', 'not_started', 'invalid_target', 'agent_offline'].map((reason_code, index) => ({
        index, checked: index === 0, mode: 'http', status: 'untested', reason_code
      }))
    }).mockResolvedValueOnce({
      backends: [{ index: 1, checked: true, mode: 'http', reachable: true, status: 'reachable', http_status_code: 200 }]
    })
    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()
    const summary = wrapper.get('[data-testid="preflight-coverage"]')
    expect(summary.text()).toContain('已检查 1/4 · 有响应 0 · 超时 1 · 未验证 3')
    expect(wrapper.text()).toContain('未启动')
    await wrapper.get('[data-testid="preflight-test-1"]').trigger('click')
    await flushPromises()
    expect(summary.text()).toContain('已检查 2/4 · 有响应 1 · 超时 1 · 未验证 2')
  })

  it('maps filtered Web probes and retries to the original rows, even when a skipped target changes during retry', async () => {
    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.frontend_host = 'media.example.com'
    draft.web_backends = ['http://[::]:80', 'http://origin.local:80', '', 'backup.local:8080', 'http://user:secret@private'].map(url => ({ url }))
    const backends = [{ url: 'http://origin.local:80' }, { url: 'http://backup.local:8080' }]
    const row = { checked: true, mode: 'http', reachable: true, status: 'reachable' }
    let finish
    preflightService.mockResolvedValueOnce({
      backends: [{ ...row, index: 1, http_status_code: 503 }, { ...row, index: 0, http_status_code: 200 }],
      dns: { status: 'matched', domain: draft.frontend_host }
    }).mockResolvedValueOnce({
      backends: [{ ...row, index: 1, http_status_code: 204 }]
    }).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-run-all-btn"]').trigger('click')
    await flushPromises()
    expect(preflightService.mock.calls[0][0]).toMatchObject({ check_backend: true, check_dns: true, backends })
    expect(preflightService.mock.calls[0][0].backends).toEqual(backends)
    expect(wrapper.get('[data-testid="preflight-coverage"]').text()).toContain('已检查 2/5 · 有响应 2 · 超时 0 · 未验证 3')
    const checked = () => wrapper.findAll('[data-testid="preflight-backend-result"]').map(item => item.text())
    expect(checked()).toEqual([expect.stringMatching(/#2 .*origin.local.*HTTP 200/), expect.stringMatching(/#4 .*backup.local.*HTTP 503/)])
    expect(wrapper.text()).not.toContain('secret')
    for (const index of [0, 2, 4]) {
      expect(wrapper.find(`[data-testid="preflight-test-${index}"]`).exists()).toBe(false)
      const locate = wrapper.get(`[data-testid="preflight-locate-${index}"]`)
      expect(locate.attributes('aria-label')).toContain(`#${index + 1}`)
      await locate.trigger('click')
    }
    expect(wrapper.getComponent(ServicePreflightPanel).emitted('locate')).toEqual([['backends[0].url'], ['backends[2].url'], ['backends[4].url']])
    await wrapper.get('[data-testid="preflight-test-3"]').trigger('click')
    await flushPromises()
    expect(preflightService.mock.calls[1][0]).toMatchObject({ backends, backend_index: 1, check_backend: true, check_dns: false })
    expect(checked()).toEqual([expect.stringContaining('HTTP 200'), expect.stringContaining('HTTP 204')])
    await wrapper.get('[data-testid="preflight-test-1"]').trigger('click')
    expect(preflightService.mock.calls[2][0].backend_index).toBe(0)
    draft.web_backends[0].url = 'https://corrected.example.com'
    await nextTick()
    expect(preflightService.mock.calls[2][1].signal.aborted).toBe(true)
    finish({ backends: [{ ...row, index: 0, http_status_code: 201 }] })
    await flushPromises()
    expect(checked()).toEqual([])
    expect(wrapper.get('[data-testid="preflight-dns-result"]').text()).toContain('media.example.com')
  })

  it('keeps a port binding and only probes usable port destinations, with fixes linked to the right input', async () => {
    setLocale('en-US', { persist: false })
    const draft = reactive(createEmptyDraft('port', { entryAgentId: 'local' }))
    draft.listen_host = '::'
    draft.listen_port = '8080'
    draft.port_backends = [
      { host: '0.0.0.0', port: '80' }, { host: '::ffff:0:0', port: '80' }, { host: 'nas', port: '65536' },
      { host: '[::1]:80', port: '' }, { host: 'nas:80', port: '81' }, { host: '*', port: '80' }
    ]
    let finish
    preflightService.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    expect(preflightService.mock.calls[0][0]).toMatchObject({ entry: { listen_host: '::' }, backends: [{ host: '::1', port: 80 }] })
    const loading = wrapper.get('[data-testid="preflight-scope"]').text()
    expect(loading).toContain('[::1]:80')
    expect(loading).not.toContain('0.0.0.0')
    finish({ backend: { index: 0, mode: 'tcp', checked: true, status: 'reachable', reachable: true } })
    await flushPromises()
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('#4 · [::1]:80')
    expect(wrapper.get('[data-testid="preflight-coverage"]').text()).toContain('Checked 1/6')
    expect(wrapper.findAll('[data-testid="preflight-unchecked"]')).toHaveLength(5)
    await wrapper.get('[data-testid="preflight-locate-1"]').trigger('click')
    await wrapper.get('[data-testid="preflight-locate-2"]').trigger('click')
    await wrapper.get('[data-testid="preflight-locate-4"]').trigger('click')
    expect(wrapper.getComponent(ServicePreflightPanel).emitted('locate')).toEqual([['backends[1].host'], ['backends[2].port'], ['backends[4].host']])
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    draft.port_backends[3].host = '[::]:80'
    await nextTick()
    expect(wrapper.find('[data-testid="preflight-backend-result"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="preflight-test-backend-btn"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="preflight-coverage"]').text()).toContain('Checked 0/6')
  })

  it('keeps all target results while retrying one and invalidates on expected status and path changes', async () => {
    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.web_backends = [{ url: 'https://ok' }, { url: 'https://fail' }, { url: 'https://slow' }]
    const row = { checked: true, mode: 'http', reachable: true, status: 'reachable', agent_id: 'local', latency_ms: 2 }
    preflightService.mockResolvedValueOnce({
      backends: [
        { ...row, index: 0, http_status_code: 200, healthy: true },
        { ...row, index: 1, http_status_code: 503, healthy: false },
        { index: 2, checked: true, status: 'unreachable', reason_code: 'timeout' }
      ]
    }).mockResolvedValueOnce({
      backends: [{ ...row, index: 1, http_status_code: 401, healthy: false }]
    })
    const wrapper = mountPanel({ draft })
    // Expected HTTP status input is collapsed by default behind the options toggle.
    expect(wrapper.find('[data-testid="preflight-expected"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="preflight-options-toggle"]').attributes('aria-expanded')).toBe('false')
    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="preflight-options-toggle"]').attributes('aria-expanded')).toBe('true')
    await wrapper.get('[data-testid="preflight-expected"]').setValue('200')
    // Collapsing preserves expected value and shows a compact indicator pill.
    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="preflight-expected"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="preflight-options-toggle"]').text()).toContain('HTTP 200')
    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    await wrapper.get('[data-testid="preflight-test-backend-btn"]').trigger('click')
    await flushPromises()
    expect(preflightService.mock.calls[0][0].expected_http_status).toBe(200)
    expect(wrapper.get('[data-testid="preflight-coverage"]').text()).toContain('有响应 2 · 超时 1')
    expect(wrapper.get('[data-testid="preflight-coverage"]').text()).toContain('符合预期 1')
    expect(wrapper.text()).toContain('HTTP 503')
    const rows = wrapper.findAll('[data-testid="preflight-backend-result"]')
    expect(rows[1].text()).not.toContain('后端可达')
    expect(rows[2].text()).toContain('超时')
    expect(rows[2].text()).not.toContain('不可达')
    await wrapper.get('[data-testid="preflight-locate-1"]').trigger('click')
    expect(wrapper.getComponent(ServicePreflightPanel).emitted('locate')).toEqual([['backends[1].url']])
    await wrapper.get('[data-testid="preflight-test-1"]').trigger('click')
    await flushPromises()
    expect(preflightService.mock.calls[1][0].backend_index).toBe(1)
    expect(wrapper.text()).toContain('需要认证')
    expect(wrapper.text()).not.toContain('HTTP 503')
    expect(wrapper.text()).toContain('HTTP 200')
    draft.path_mode = 'custom'
    await nextTick()
    expect(wrapper.find('[data-testid="preflight-backend-result"]').exists()).toBe(false)
    await wrapper.get('[data-testid="preflight-expected"]').setValue('700')
    expect(wrapper.get('[data-testid="preflight-test-backend-btn"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="preflight-run-all-btn"]').attributes('disabled')).toBeDefined()
  })

  it('runs one-click quick check for both backend and DNS together without blocking publish', async () => {
    setLocale('en-US', { persist: false })
    preflightService.mockResolvedValueOnce({
      entry_agent_id: 'local',
      entry_agent_platform: 'linux/amd64',
      backend: {
        checked: true,
        agent_id: 'local',
        agent_name: 'Local Node',
        mode: 'http',
        target: 'http://192.168.1.20:8096',
        reachable: true,
        status: 'reachable',
        http_status_code: 200,
        latency_ms: 9
      },
      dns: {
        checked: true,
        domain: 'media.example.com',
        status: 'matched',
        resolved_ips: ['198.51.100.10'],
        expected_ips: ['198.51.100.10']
      },
      blocking: false
    })

    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.frontend_host = 'media.example.com'
    draft.web_backends = [{ url: 'http://192.168.1.20:8096' }]

    const wrapper = mountPanel({ draft })
    expect(wrapper.find('[data-testid="preflight-expected"]').exists()).toBe(false)
    await wrapper.get('[data-testid="preflight-run-all-btn"]').trigger('click')
    await flushPromises()

    expect(preflightService).toHaveBeenCalledTimes(1)
    expect(preflightService.mock.calls[0][0]).toMatchObject({
      check_backend: true,
      check_dns: true
    })
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('HTTP 200')
    expect(wrapper.get('[data-testid="preflight-dns-result"]').text()).toContain('media.example.com')

    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="preflight-expected"]').exists()).toBe(true)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('tracks single-sided quick check loading state on the quick check button and blocks re-entry while in flight', async () => {
    let resolveDns
    const pendingDns = new Promise((resolve) => { resolveDns = resolve })
    preflightService.mockReturnValueOnce(pendingDns)

    const draft = reactive(createEmptyDraft('web', { entryAgentId: 'local' }))
    draft.frontend_host = 'only-domain.example.com'
    draft.web_backends = [{ url: '' }]

    const wrapper = mountPanel({ draft })
    await wrapper.get('[data-testid="preflight-options-toggle"]').trigger('click')
    await wrapper.get('[data-testid="preflight-run-all-btn"]').trigger('click')
    await nextTick()

    // Main quick-check button displays loading and is disabled even though only DNS is checked
    const quickBtn = wrapper.get('[data-testid="preflight-run-all-btn"]')
    const dnsBtn = wrapper.get('[data-testid="preflight-check-dns-btn"]')
    expect(quickBtn.attributes('disabled')).toBeDefined()
    expect(quickBtn.text()).toContain('检查中')
    expect(dnsBtn.attributes('disabled')).toBeDefined()
    expect(dnsBtn.text()).not.toContain('查询 DNS')

    resolveDns({
      entry_agent_id: 'local',
      dns: { checked: true, domain: 'only-domain.example.com', status: 'matched', resolved_ips: ['198.51.100.10'] }
    })
    await flushPromises()

    expect(quickBtn.attributes('disabled')).toBeUndefined()
    expect(quickBtn.text()).toContain('快速检查')
    expect(wrapper.get('[data-testid="preflight-dns-result"]').text()).toContain('only-domain.example.com')
  })
})
