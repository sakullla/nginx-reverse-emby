import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PkiAutomaticMigration from './PkiAutomaticMigration.vue'
import { api } from '../../api/client'

vi.mock('../../api/client', () => ({
  api: { get: vi.fn(), post: vi.fn() }
}))

describe('automatic PKI migration', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('activates using the current address and displays observed blockers', async () => {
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
    const panel = mount(PkiAutomaticMigration)
    try {
      await flushPromises()
      const enable = panel.get('button')
      expect(enable.text()).toBe('启用自动迁移')
      await enable.trigger('click')
      await flushPromises()
      expect(api.post).toHaveBeenCalledWith('/pki/control-migration/enable', {}, expect.any(Object))
      expect(panel.find('button').exists()).toBe(false)
      expect(panel.text()).toContain('2 / 3 个节点就绪')
      expect(panel.text()).toContain('edge-2')
      expect(panel.text()).toContain('等待 Relay 握手通过')
    } finally {
      panel.unmount()
    }
  })
})
