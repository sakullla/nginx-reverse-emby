// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import SettingsDataMgmt from '../settings/SettingsDataMgmt.vue'

const actor = ref(null)
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({
    actor,
    can: permission => actor.value?.permissions.includes(permission)
  })
}))

vi.mock('../../api', () => ({
  fetchBackupResourceCounts: vi.fn(() => Promise.resolve({ counts: {} })),
  fetchSystemInfo: vi.fn(() => Promise.resolve({}))
}))

describe('Settings internal PKI navigation', () => {
  afterEach(() => {
    delete window.__NRE_PANEL_BASE__
  })

  it('limits the protected-backup link to administrators and keeps the panel base on role changes', async () => {
    actor.value = { id: 'restricted', permissions: [] }
    window.__NRE_PANEL_BASE__ = '/control-panel/random-base/'

    const wrapper = mount(SettingsDataMgmt, {
      global: {
        stubs: {
          ExportPanel: true,
          ImportWizard: true
        }
      }
    })

    expect(wrapper.find('[data-testid="backup-denied"]').exists()).toBe(true)
    expect(wrapper.find('.pki-backup-boundary a').exists()).toBe(false)
    actor.value = { id: 'admin', permissions: ['system.admin'] }
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.pki-backup-boundary a').attributes('href'))
      .toBe('/control-panel/random-base/pki?tab=backup')
    actor.value = null
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.pki-backup-boundary a').exists()).toBe(false)
    wrapper.unmount()
  })
})
