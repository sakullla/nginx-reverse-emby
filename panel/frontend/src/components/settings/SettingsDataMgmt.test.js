import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsDataMgmt from './SettingsDataMgmt.vue'
import { setLocale } from '../../i18n'

const apiMocks = vi.hoisted(() => ({
  fetchBackupResourceCounts: vi.fn(),
  fetchSystemInfo: vi.fn(),
  exportBackup: vi.fn(),
  exportBackupSelective: vi.fn(),
  importBackupPreview: vi.fn(),
  importBackup: vi.fn()
}))

const actor = ref(null)
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({
    actor,
    can: permission => actor.value?.permissions.includes(permission)
  })
}))

vi.mock('../../api', () => ({
  fetchBackupResourceCounts: (...args) => apiMocks.fetchBackupResourceCounts(...args),
  fetchSystemInfo: (...args) => apiMocks.fetchSystemInfo(...args),
  exportBackup: (...args) => apiMocks.exportBackup(...args),
  exportBackupSelective: (...args) => apiMocks.exportBackupSelective(...args),
  importBackupPreview: (...args) => apiMocks.importBackupPreview(...args),
  importBackup: (...args) => apiMocks.importBackup(...args)
}))

vi.mock('../../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() }
}))

function createV1ImportPayload() {
  return {
    ok: true,
    package_version: 1,
    manifest: {
      package_version: 1,
      source_architecture: 'main-legacy',
      exported_at: '2026-12-16T08:00:00Z',
      includes_certificates: true,
      counts: {
        agents: 2,
        services: 0,
        http_rules: 2,
        l4_rules: 1,
        relay_listeners: 1,
        certificates: 1,
        version_policies: 1
      }
    },
    summary: {
      imported: { agents: 1, services: 3, relay_listeners: 1, certificates: 1, version_policies: 1 },
      skipped_conflict: { agents: 1, services: 0 },
      skipped_invalid: { http_rules: 1 },
      skipped_missing_material: { certificates: 0 },
      converted: 3,
      unconvertible: 2
    },
    report: {
      imported: [
        { kind: 'agent', key: 'edge-1' },
        { kind: 'service', key: 'https://media.example.com' }
      ],
      skipped_conflict: [
        { kind: 'agent', key: 'edge-2', reason: 'agent already exists' }
      ],
      skipped_invalid: [
        { kind: 'http_rule', key: 'http://bad', reason: 'invalid frontend_url' }
      ],
      skipped_missing_material: [],
      converted: [
        {
          source_kind: 'http_rule',
          source_key: 'https://media.example.com',
          source_agent_id: 'edge-1',
          source_id: 3,
          service_id: 3,
          service_kind: 'web',
          name: 'media.example.com',
          entry_agent_id: 'edge-1',
          path_mode: 'direct'
        },
        {
          source_kind: 'l4_rule',
          source_key: 'tcp/25565',
          source_agent_id: 'edge-1',
          source_id: 5,
          service_id: 5,
          service_kind: 'port',
          name: 'tcp-25565',
          entry_agent_id: 'edge-1',
          path_mode: 'relay'
        }
      ],
      merged: [
        {
          access_service_id: 'as-media',
          name: 'Emby Media',
          service_id: 3,
          rule_ids: [3, 4]
        }
      ],
      unconvertible: [
        {
          source_kind: 'l4_rule',
          source_key: 'tcp/25565',
          service_id: 5,
          field: 'proxy_egress_mode',
          value: '"socks"',
          reason: 'kept in options.legacy_unmapped',
          preserved: true
        },
        {
          source_kind: 'http_rule',
          source_key: 'http://bad',
          field: 'frontend_url',
          reason: 'validation rejected legacy rule',
          preserved: false
        }
      ],
      notes: [
        {
          code: 'v1_no_access_services',
          message: 'v1 backups carry no access service grouping'
        }
      ]
    }
  }
}

function attachBackupFile(wrapper, name = 'legacy-v1.tar.gz') {
  const input = wrapper.get('[data-testid="backup-file-input"]')
  const file = new File(['gzip-bytes'], name, { type: 'application/gzip' })
  Object.defineProperty(input.element, 'files', {
    value: [file],
    configurable: true
  })
  return input.trigger('change')
}

async function expand(wrapper, name) {
  const details = wrapper.get('[data-testid="' + name + '"]')
  details.element.open = true
  await details.trigger('toggle')
}

describe('SettingsDataMgmt', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    actor.value = { id: 'owner', permissions: ['system.admin'] }
    setLocale('zh-CN', { persist: false })
    apiMocks.fetchBackupResourceCounts.mockResolvedValue({
      counts: {
        agents: 2,
        services: 5,
        egress_profiles: 1,
        relay_listeners: 1,
        certificates: 2,
        version_policies: 1
      }
    })
    apiMocks.fetchSystemInfo.mockResolvedValue({
      role: 'master',
      service_center_migration: null
    })
    apiMocks.importBackupPreview.mockResolvedValue(createV1ImportPayload())
    apiMocks.importBackup.mockResolvedValue(createV1ImportPayload())
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    vi.useRealTimers()
    delete window.__NRE_PANEL_BASE__
    delete window.__NRE_CAPTURE_MIGRATION_RECORD__
    setLocale('zh-CN', { persist: false })
  })

  it('preserves a read-only preview but requires a fresh check after a lost write response', async () => {
    apiMocks.importBackup.mockRejectedValueOnce({ response: { status: 504, data: { message: 'Authorization=secret' } } })
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="backup-confirm-btn"]').trigger('click')
    await flushPromises()
    const attempt = wrapper.get('[data-testid="backup-failure-report"]')
    expect(attempt.text()).toContain('HTTP 504')
    expect(attempt.text()).toContain('上次预览')
    expect(attempt.text()).not.toContain('secret')
    expect(attempt.find('[data-testid="import-preview"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="import-report"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-failure-report"]').exists()).toBe(false)
    expect(apiMocks.importBackup).toHaveBeenCalledTimes(1)
    expect(apiMocks.importBackupPreview).toHaveBeenCalledTimes(2)
  })

  it('can inspect skipped resources and traffic before committing a v2 restore', async () => {
    const data = createV1ImportPayload()
    data.manifest.package_version = 2
    data.summary.imported.traffic_policies = 4
    data.summary.skipped_invalid.traffic_baselines = 1
    data.report.unconvertible[0].value = 'sensitive-raw-field'
    apiMocks.importBackupPreview.mockResolvedValueOnce(data)
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-preview-resource="traffic_policies"]').text()).toContain('4')
    expect(wrapper.get('[data-preview-resource="traffic_baselines"]').text()).toContain('无效 1')
    await expand(wrapper, 'backup-import-details')
    expect(wrapper.get('[data-testid="backup-import-details"]').text()).toContain('agent already exists')
    await expand(wrapper, 'import-preview-conversion')
    expect(wrapper.text()).not.toContain('sensitive-raw-field')
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
  })
})
