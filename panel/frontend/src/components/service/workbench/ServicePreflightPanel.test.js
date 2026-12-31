import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import ServicePreflightPanel from './ServicePreflightPanel.vue'
import { createEmptyDraft, draftToServiceInput } from '../fields/serviceFormModel'
import { setLocale } from '../../../i18n'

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
})
