import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PkiAutomaticMigration from './PkiAutomaticMigration.vue'
import { api } from '../../api/client'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

vi.mock('../../api/client', () => ({
  api: { get: vi.fn(), post: vi.fn() }
}))

describe('automatic PKI migration', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('activates using the current address and identifies blocked nodes by name', async () => {
    api.get.mockResolvedValue({ data: { migration: { enabled: false, phase: 'disabled', mode: 'compat' } } })
    api.post.mockResolvedValue({
      data: {
        migration: {
          enabled: true,
          phase: 'verifying_links',
          mode: 'compat',
          required: 3,
          ready: 2,
          blockers: [{ agent_id: 'edge-2', kind: 'relay', code: 'relay_handshake_pending', resource: '9/quic' }]
        }
      }
    })
    const panel = mount(PkiAutomaticMigration, {
      props: {
        agentDisplayName: (id) => id === 'edge-2' ? '上海中转' : id,
        identities: [
          { agentId: 'edge-2', ownerTitle: '上海中转' },
          { agentId: 'edge-2', ownerTitle: '上海中转' },
          { agentId: 'edge-3', ownerTitle: '上海中转' },
          { agentId: 'edge-4', ownerTitle: '上海中转' },
          { isListener: true, listenerId: 7, agentId: 'edge-4' }
        ]
      }
    })
    try {
      await flushPromises()
      const enable = panel.get('button')
      expect(enable.text()).toBe('启用自动迁移')
      await enable.trigger('click')
      await flushPromises()
      expect(api.post).not.toHaveBeenCalled()
      const scope = document.querySelector('[data-test="pki-impact-scope"]')
      expect(scope.textContent).toContain('4 个可见对象')
      expect(scope.textContent).toContain('edge-2')
      expect(scope.textContent).toContain('edge-3')
      scope.querySelector('button').click()
      await flushPromises()
      expect(scope.textContent).toContain('监听器 #7')
      document.querySelector('[data-test="confirm-dialog-cancel"]').click()
      await flushPromises()
      expect(api.post).not.toHaveBeenCalled()
      await enable.trigger('click')
      await flushPromises()
      document.querySelector('[data-test="confirm-dialog-confirm"]').click()
      await flushPromises()
      expect(api.post).toHaveBeenCalledWith('/pki/control-migration/enable', {}, expect.any(Object))
      expect(panel.find('button').exists()).toBe(false)
      expect(panel.text()).toContain('2 / 3 个节点就绪')
      const node = panel.get('li strong')
      expect(node.text()).toBe('上海中转')
      expect(node.attributes('title')).toBe('edge-2')
      expect(panel.text()).toContain('等待 Relay 握手通过')
    } finally {
      panel.unmount()
    }
  })

  it('keeps a failed activation retryable and does not infer a readiness total', async () => {
    api.get.mockResolvedValue({ data: { migration: { enabled: false } } })
    api.post.mockRejectedValueOnce({ response: { data: { message: 'Needs attention' } } })
      .mockResolvedValueOnce({ data: { migration: { enabled: true, phase: 'verifying_links' } } })
    const panel = mount(PkiAutomaticMigration)
    try {
      await flushPromises()
      await panel.get('button').trigger('click')
      await flushPromises()
      const confirm = () => document.querySelector('[data-test="confirm-dialog-confirm"]').click()
      confirm()
      await flushPromises()
      expect(document.querySelector('[role="alertdialog"]').textContent).toContain('Needs attention')
      confirm()
      await flushPromises()
      expect(api.post).toHaveBeenCalledTimes(2)
      expect(panel.text()).toContain('尚未获取就绪节点数')
      expect(panel.text()).not.toContain('0 / 0')
    } finally {
      panel.unmount()
    }
  })

  it('shows live link issues instead of restarting migration on a fresh page in committed strict mode', async () => {
    api.get.mockResolvedValue({ data: { migration: {
      enabled: true, phase: 'applying_strict', mode: 'strict', strict_committed_at: '2026-12-18T11:20:00Z',
      ready: 9, required: 10,
      blockers: [
        { kind: 'channel', code: 'channel_peer_pending', resource: 'channel/a/b' },
        { agent_id: 'edge-2', kind: 'agent', code: 'task_stream_pending' }
      ]
    } } })
    const panel = mount(PkiAutomaticMigration)
    try {
      await flushPromises()
      expect(panel.text()).toContain('后量子传输状态')
      expect(panel.text()).not.toContain('迁移')
      expect(panel.text()).not.toContain('正在切换严格模式')
      expect(panel.text()).toContain('9 / 10 个节点就绪')
      expect(panel.text()).toContain('等待 Channel 对端就绪')
      expect(panel.text()).toContain('等待任务通道就绪')
    } finally {
      panel.unmount()
    }
  })

  it('retries the initial request and keeps completed status current', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    api.get.mockRejectedValueOnce(new Error('temporarily unavailable'))
      .mockResolvedValueOnce({ data: { migration: { enabled: true, phase: 'complete', mode: 'strict', ready: 1, required: 1 } } })
      .mockResolvedValueOnce({
        data: {
          migration: {
            enabled: true, phase: 'applying_strict', mode: 'strict', strict_committed_at: '2026-12-18T11:20:00Z',
            ready: 1, required: 2,
            blockers: [{ agent_id: 'edge-2', code: 'agent_offline' }]
          }
        }
      })
    const panel = mount(PkiAutomaticMigration)
    try {
      await flushPromises()
      expect(panel.get('[role="alert"]').text()).toContain('系统会重试')
      await vi.advanceTimersByTimeAsync(5000)
      expect(panel.text()).toContain('后量子传输状态')
      expect(panel.text()).toContain('1 / 1 个节点就绪')
      await vi.advanceTimersByTimeAsync(30000)
      expect(panel.text()).toContain('后量子传输状态')
      expect(panel.text()).not.toContain('正在切换严格模式')
      expect(panel.text()).toContain('等待节点上线')
      expect(panel.text()).toContain('edge-2')
    } finally {
      panel.unmount()
      vi.useRealTimers()
    }
  })
})

describe('automatic PKI migration en-US zero-leak rendering', () => {
  useEnglishLocale()

  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('renders migration controls and blockers in en-US without Chinese leaks', async () => {
    api.get.mockResolvedValue({
      data: {
        migration: {
          enabled: true,
          phase: 'verifying_links',
          mode: 'compat',
          required: 3,
          ready: 2,
          blockers: [{ agent_id: 'edge-2', kind: 'relay', code: 'relay_handshake_pending', resource: '9/quic' }]
        }
      }
    })

    const panel = mount(PkiAutomaticMigration, {
      props: { agentDisplayName: (id) => (id === 'edge-2' ? 'Edge Node 2' : id) }
    })
    try {
      await flushPromises()
      expect(panel.text()).toContain('Verifying Links')
      expect(panel.text()).toContain('2 / 3 nodes ready')
      expect(panel.text()).toContain('Edge Node 2')
      expect(collectLeakedChinese(panel.element)).toEqual([])
    } finally {
      panel.unmount()
    }
  })
})
