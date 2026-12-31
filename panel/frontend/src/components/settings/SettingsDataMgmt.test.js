import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import SettingsDataMgmt from './SettingsDataMgmt.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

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

function createMigrationRecord() {
  return {
    version: 1,
    migrated_at: '2026-12-17T06:30:00Z',
    backups: {
      archive: '/data/backups/pre-service-center-20261217.tar.gz',
      database: '/data/backups/pre-service-center-20261217.db'
    },
    traffic_scopes_rewritten: 42,
    traffic_scopes_merged: 3,
    report: {
      version: 1,
      http_rules: 3,
      l4_rules: 2,
      access_services: 1,
      services: 4,
      web_services: 2,
      port_services: 2,
      converted: [
        {
          service_id: 11,
          kind: 'web',
          name: 'Emby Media',
          entry_agent_id: 'edge-hk',
          source_kind: 'http_rule',
          source_agent_id: 'edge-hk',
          source_id: 11,
          access_service_id: 'as-1',
          path_mode: 'relay'
        },
        {
          service_id: 12,
          kind: 'port',
          name: 'Minecraft',
          entry_agent_id: 'local',
          source_kind: 'l4_rule',
          source_agent_id: 'local',
          source_id: 12,
          path_mode: 'direct'
        }
      ],
      merged: [
        {
          access_service_id: 'as-1',
          name: 'Emby Media',
          service_id: 11,
          rule_ids: [11, 13],
          cutover: true,
          managed_listener_id: 7
        }
      ],
      managed_listeners: [{ listener_id: 7, service_id: 11 }],
      reassigned: [
        {
          source_kind: 'l4_rule',
          source_agent_id: 'edge-hk',
          source_id: 9,
          service_id: 15,
          reason: 'id already in use by existing service'
        }
      ],
      unmapped: [
        {
          service_id: 12,
          source: 'l4_rule:local:12',
          field: 'legacy_flag',
          value: '"custom"',
          reason: 'preserved in options.legacy_unmapped'
        }
      ],
      skipped: [
        {
          source: 'http_rule:local:99',
          reason: 'missing target agent'
        }
      ],
      warnings: [
        {
          source: 'relay_listener:8',
          field: 'public_host',
          reason: 'fallback public host inferred'
        }
      ]
    },
    increments: [
      {
        migrated_at: '2026-12-17T07:00:00Z',
        backups: { archive: '/data/backups/inc-1.tar.gz' },
        report: { services: 1 }
      }
    ]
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

  it('clears and restores the selection, and exports only the chosen traffic resources', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn(() => 'blob:backup')
      static revokeObjectURL = vi.fn()
    })
    const download = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    let finishExport
    apiMocks.exportBackupSelective.mockImplementationOnce(() => new Promise(resolve => { finishExport = resolve }))
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()
    const selectAll = wrapper.get('[data-testid="backup-select-all"]')
    const button = wrapper.get('[data-testid="backup-export-btn"]')
    expect(selectAll.element.checked).toBe(true)
    await selectAll.setValue(false)
    expect(button.element.disabled).toBe(true)
    await wrapper.get('[data-resource="traffic_baselines"] input').setValue(true)
    await wrapper.get('[data-resource="traffic_policies"] input').setValue(true)
    expect(selectAll.element.indeterminate).toBe(true)
    await button.trigger('click')
    await button.trigger('click')
    expect(apiMocks.exportBackupSelective).toHaveBeenCalledTimes(1)
    expect(apiMocks.exportBackupSelective).toHaveBeenCalledWith(['traffic_policies', 'traffic_baselines'])
    expect(apiMocks.exportBackup).not.toHaveBeenCalled()
    expect(selectAll.element.disabled).toBe(true)
    finishExport({ blob: new Blob(), filename: 'traffic.tar.gz' })
    await flushPromises()
    expect(download).toHaveBeenCalledOnce()
    vi.advanceTimersByTime(1000)
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:backup')
    await selectAll.setValue(true)
    expect(wrapper.findAll('[data-resource] input').every(item => item.element.checked)).toBe(true)
    apiMocks.exportBackup.mockRejectedValueOnce(new Error('offline'))
    await button.trigger('click')
    await flushPromises()
    expect(apiMocks.exportBackup).toHaveBeenCalledOnce()
    expect(button.element.disabled).toBe(false)
  })

  it('hides backup data and discards an unconfirmed preview if the account loses access', async () => {
    actor.value = { id: 'viewer', permissions: ['resource.read'] }
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-denied"]').exists()).toBe(true)
    expect(apiMocks.fetchBackupResourceCounts).not.toHaveBeenCalled()
    expect(apiMocks.fetchSystemInfo).not.toHaveBeenCalled()
    actor.value = { id: 'owner', permissions: ['system.admin'] }
    await flushPromises()
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(true)
    actor.value = { id: 'owner', permissions: [] }
    await flushPromises()
    expect(wrapper.find('#panel-import').exists()).toBe(false)
    actor.value = { id: 'other', permissions: ['system.admin'] }
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('selects nonempty resources, including alert rules, without downloading automatically', async () => {
    apiMocks.fetchBackupResourceCounts.mockResolvedValueOnce({ counts: { agents: 2, alert_rules: 3, services: 0 } })
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()
    await wrapper.get('[data-testid="backup-select-nonempty"]').trigger('click')
    const selected = wrapper.findAll('[data-resource] input').filter(row => row.element.checked)
    expect(selected.map(row => row.element.value)).toEqual(['agents', 'alert_rules'])
    expect(wrapper.get('#panel-export').text()).toContain('共 5 条记录')
    expect(apiMocks.exportBackupSelective).not.toHaveBeenCalled()
    expect(apiMocks.exportBackup).not.toHaveBeenCalled()
  })

  it('keeps export available when counts fail, and can reload counts without changing selection', async () => {
    apiMocks.fetchBackupResourceCounts.mockRejectedValueOnce(new Error('unavailable'))
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()
    expect(wrapper.get('[data-resource="services"]').text()).toContain('—')
    expect(wrapper.get('[data-testid="backup-export-btn"]').element.disabled).toBe(false)
    const services = wrapper.get('[data-resource="services"] input')
    await services.setValue(false)
    await wrapper.get('#panel-export [role=alert] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-resource="services"]').text()).toContain('5')
    expect(services.element.checked).toBe(false)
  })

  it('switches between export and import with the keyboard', async () => {
    const wrapper = mount(SettingsDataMgmt, { attachTo: document.body })
    await flushPromises()
    const start = wrapper.get('#tab-export')
    const end = wrapper.get('#tab-import')
    await start.trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(end.element)
    expect(end.attributes('aria-selected')).toBe('true')
    await end.trigger('keydown', { key: 'ArrowLeft' })
    expect(document.activeElement).toBe(start.element)
    expect(start.attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

  it('shows export panel by default', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    const exportPanel = wrapper.find('#panel-export')
    expect(exportPanel.exists()).toBe(true)
    expect(exportPanel.attributes('hidden')).toBeUndefined()
    expect(exportPanel.text()).toContain('导出全部备份')

    const importPanel = wrapper.find('#panel-import')
    expect(importPanel.attributes('hidden')).toBeDefined()
  })

  it('switches to import panel when import tab is clicked', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    const importTab = wrapper.find('[aria-controls="panel-import"]')
    await importTab.trigger('click')
    await wrapper.vm.$nextTick()

    expect(importTab.classes()).toContain('active')

    const exportPanel = wrapper.find('#panel-export')
    expect(exportPanel.attributes('hidden')).toBeDefined()

    const importPanel = wrapper.find('#panel-import')
    expect(importPanel.attributes('hidden')).toBeUndefined()
    expect(importPanel.text()).toContain('备份文件')
  })

  it('does not use a stale preview when a new file with the same name is selected', async () => {
    let finishOldPreview
    apiMocks.importBackupPreview.mockImplementationOnce(() => new Promise(resolve => { finishOldPreview = resolve }))
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    const oldFile = apiMocks.importBackupPreview.mock.calls[0][0]
    await attachBackupFile(wrapper)
    finishOldPreview(createV1ImportPayload())
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    const currentFile = apiMocks.importBackupPreview.mock.calls[1][0]
    expect(currentFile).not.toBe(oldFile)
    expect(currentFile.name).toBe(oldFile.name)
    let finishImport
    apiMocks.importBackup.mockImplementationOnce(() => new Promise(resolve => { finishImport = resolve }))
    const confirm = wrapper.get('[data-testid="backup-confirm-btn"]')
    await confirm.trigger('click')
    await confirm.trigger('click')
    expect(wrapper.get('[data-testid="backup-cancel-btn"]').element.disabled).toBe(true)
    expect(apiMocks.importBackup).toHaveBeenCalledOnce()
    expect(apiMocks.importBackup.mock.calls[0][0]).toBe(currentFile)
    finishImport(createV1ImportPayload())
    await flushPromises()
    await wrapper.get('[data-testid="backup-done-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="backup-selected-file"]').exists()).toBe(false)
  })

  it('does not submit an empty, oversized or ambiguous selection and clears an older file', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    const picker = wrapper.get('[data-testid="backup-dropzone"]')
    const file = new File(['archive'], 'archive.tgz')
    for (const files of [[file, file], [new File([], 'empty.tgz')], [{ size: 32 * 1024 * 1024 }]]) {
      await picker.trigger('drop', { dataTransfer: { files } })
      expect(wrapper.find('#panel-import [role=alert]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="backup-preview-btn"]').exists()).toBe(false)
    }
    expect(apiMocks.importBackupPreview).not.toHaveBeenCalled()
    await picker.trigger('drop', { dataTransfer: { files: [file] } })
    expect(wrapper.find('#panel-import [role=alert]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="backup-selected-file"]').text()).toBe('archive.tgz')
  })

  it('lets a user recheck a fully skipped archive without attempting a restore', async () => {
    const skipped = {
      ok: true, summary: { imported: { services: 0 }, skipped_conflict: { services: 2 } },
      report: { skipped_conflict: [
        { kind: 'service', reason: 'service conflict: listen tcp:127.0.0.1:8080 conflicts with service #31' },
        { kind: 'service', reason: 'service conflict: frontend_url conflicts with existing service #92' }
      ] }
    }
    apiMocks.importBackupPreview.mockResolvedValueOnce(skipped)
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="import-preview"]').text()).toContain('冲突')
    await wrapper.get('[data-testid="backup-review-skips"]').trigger('click')
    await flushPromises()
    const details = wrapper.get('[data-testid="backup-import-details"]')
    expect(details.text()).toContain('服务 #31 已占用 TCP 127.0.0.1:8080')
    expect(details.text()).toContain('服务 #92 已使用此入口地址')
    setLocale('en-US', { persist: false })
    await flushPromises()
    expect(details.text()).toContain('Service #31 already uses TCP 127.0.0.1:8080')
    await wrapper.get('[data-testid="backup-recheck-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.importBackupPreview).toHaveBeenCalledTimes(2)
    expect(apiMocks.importBackupPreview.mock.calls[1][0]).toBe(apiMocks.importBackupPreview.mock.calls[0][0])
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(true)
    await wrapper.get('[data-testid="backup-cancel-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="backup-selected-file"]').exists()).toBe(false)
  })

  it.each([{}, { services: -1 }, { agents: '1' }, { agents: 2.5 }])('blocks invalid preview counts %j before confirmation', async imported => {
    apiMocks.importBackupPreview.mockResolvedValueOnce({ ok: true, summary: { imported } })
    const wrapper = mount(SettingsDataMgmt, { attachTo: document.body })
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('#panel-import [role=alert]').element)
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('retains the file for another preview if the server response does not confirm a restore', async () => {
    apiMocks.importBackupPreview.mockResolvedValueOnce({ ok: true })
    apiMocks.importBackup.mockResolvedValueOnce({})
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    const preview = wrapper.get('[data-testid="backup-preview-btn"]')
    await preview.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    expect(wrapper.get('#panel-import [role=alert]').text()).toContain('预览失败')
    await preview.trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="backup-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="backup-confirm-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="backup-preview-btn"]').exists()).toBe(true)
    expect(wrapper.get('#panel-import [role=alert]').text()).toContain('未能确认')
    expect(wrapper.find('[data-testid="import-report"]').exists()).toBe(false)
  })

  it('reviews unsupported conversions and cancels the preview without making a write', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="import-preview"]').text()).toContain('不覆盖现有配置')
    await wrapper.get('[data-testid="backup-review-incompatible"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="import-preview-conversion"]').element.open).toBe(true)
    expect(wrapper.get('[data-testid="preview-unconvertible-list"]').text()).toContain('proxy_egress_mode')
    await wrapper.get('[data-testid="backup-cancel-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="import-preview"]').exists()).toBe(false)
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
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

  it('distinguishes a rejected file from a write attempt without exposing raw credentials', async () => {
    apiMocks.importBackupPreview.mockRejectedValueOnce({ response: { status: 400, data: { message: 'invalid token=private-value' } } })
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('private-value')
    expect(wrapper.get('[data-testid="backup-failure-report"]').text()).toContain('没有写入配置')
    expect(wrapper.get('[data-testid="backup-failure-report"]').text()).toContain('HTTP 400')
    await wrapper.get('[data-testid="backup-remove-file"]').trigger('click')
    expect(wrapper.find('[data-testid="backup-failure-report"]').exists()).toBe(false)
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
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

  it('lets the user inspect and search every skipped alert without importing or exposing private data', async () => {
    const data = createV1ImportPayload()
    data.summary.imported.alert_rules = 2
    data.summary.skipped_conflict.alert_rules = 61
    data.report.skipped_conflict = Array.from({ length: 61 }, (_, index) => ({
      key: 'rule-' + index, kind: 'alert_rule',
      reason: index === 0 ? 'alert rule name already exists' : 'Name taken. token=private-string'
    }))
    apiMocks.importBackupPreview.mockResolvedValueOnce(data)
    const wrapper = mount(SettingsDataMgmt)
    await wrapper.get('#tab-import').trigger('click')
    await attachBackupFile(wrapper)
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-preview-resource="alert_rules"]').text()).toContain('冲突 61')
    await wrapper.get('[data-testid="backup-review-skips"]').trigger('click')
    await flushPromises()
    const details = wrapper.get('[data-testid="backup-import-details"]')
    expect(details.get('[data-testid="backup-skipped-only"]').element.checked).toBe(true)
    expect(details.text()).not.toContain('rule-60')
    await details.get('[data-testid="backup-more-details"]').trigger('click')
    expect(details.text()).toContain('rule-60')
    const search = details.get('[data-testid="backup-report-search"]')
    await search.setValue('同名告警')
    expect(details.findAll('li')).toHaveLength(1)
    expect(details.text()).toContain('rule-0')
    await search.setValue('RULE-60')
    expect(details.findAll('li')).toHaveLength(1)
    expect(details.text()).not.toContain('private-string')
    await search.setValue('private-string')
    expect(details.findAll('li')).toHaveLength(0)
    expect(apiMocks.importBackup).not.toHaveBeenCalled()
  })

  it('imports a v1 backup and displays conversion report (converted, merged, unconvertible, notes)', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    await wrapper.get('[aria-controls="panel-import"]').trigger('click')
    await attachBackupFile(wrapper, 'nre-v1-legacy.tar.gz')

    expect(wrapper.get('[data-testid="backup-selected-file"]').text()).toBe('nre-v1-legacy.tar.gz')
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()

    expect(apiMocks.importBackupPreview).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="import-preview-conversion"]').text()).toContain('3')
    expect(wrapper.get('[data-testid="import-preview-note"]').text()).toContain('v1 备份包不包含旧版访问服务分组')
    await expand(wrapper, 'import-preview-conversion')
    expect(wrapper.get('[data-testid="preview-converted-list"]').text()).toContain('media.example.com')
    expect(wrapper.get('[data-testid="preview-unconvertible-list"]').text()).toContain('proxy_egress_mode')

    await wrapper.get('[data-testid="backup-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(apiMocks.importBackup).toHaveBeenCalledTimes(1)
    await expand(wrapper, 'backup-conversion-report')
    const conversionCard = wrapper.get('[data-testid="backup-conversion-report"]')
    expect(conversionCard.get('[data-testid="conversion-converted-section"]').text()).toContain('media.example.com')
    expect(conversionCard.get('[data-testid="conversion-converted-section"]').text()).toContain('tcp-25565')
    expect(conversionCard.get('[data-testid="conversion-merged-section"]').text()).toContain('Emby Media')
    const unconvertibleText = conversionCard.get('[data-testid="conversion-unconvertible-section"]').text()
    expect(unconvertibleText).toContain('proxy_egress_mode')
    expect(unconvertibleText).toContain('已保留至 legacy_unmapped')
    expect(unconvertibleText).toContain('未还原')
    expect(wrapper.get('[data-testid="backup-report-notes"]').text()).toContain('v1 备份包不包含旧版访问服务分组')
  })

  it('displays startup migration report from control-plane meta (systemInfo.service_center_migration)', async () => {
    apiMocks.fetchSystemInfo.mockResolvedValue({
      role: 'master',
      service_center_migration: createMigrationRecord()
    })

    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    const card = wrapper.get('[data-testid="migration-report-card"]')
    expect(card.text()).toContain('服务中心升级迁移报告')
    expect(card.text()).toContain('3 项需关注')
    expect(card.find('[data-testid="migration-report-details"]').exists()).toBe(false)
    await card.get('[data-testid="migration-report-toggle"]').trigger('click')
    expect(card.text()).toContain('/data/backups/pre-service-center-20261217.tar.gz')
    expect(card.text()).toContain('/data/backups/pre-service-center-20261217.db')
    expect(card.get('[data-testid="migration-traffic-note"]').text()).toContain('42')

    const details = card.get('[data-testid="migration-report-details"]')
    expect(details.get('[data-testid="migration-section-converted"]').text()).toContain('Emby Media')
    expect(details.get('[data-testid="migration-section-merged"]').text()).toContain('11, 13')
    expect(details.get('[data-testid="migration-section-listeners"]').text()).toContain('#7')
    expect(details.get('[data-testid="migration-section-reassigned"]').text()).toContain('#15')
    expect(details.get('[data-testid="migration-section-unmapped"]').text()).toContain('legacy_flag')
    expect(details.get('[data-testid="migration-section-skipped"]').text()).toContain('http_rule:local:99')
    expect(details.get('[data-testid="migration-section-warnings"]').text()).toContain('relay_listener:8')
    expect(details.get('[data-testid="migration-section-increments"]').text()).toContain('/data/backups/inc-1.tar.gz')
  })

  it('reads the migration record from the shared system-info query instead of a second GET /info', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000, retry: false } } })
    queryClient.setQueryData(['system-info'], { role: 'master', service_center_migration: createMigrationRecord() })

    const wrapper = mount(SettingsDataMgmt, { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
    await flushPromises()

    expect(apiMocks.fetchSystemInfo).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="migration-report-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="migration-report-card"]').text()).toContain('/data/backups/pre-service-center-20261217.tar.gz')
  })

  it('shows empty state for migration report when control-plane has no migration record', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    const empty = wrapper.get('[data-testid="migration-report-empty"]')
    expect(empty.text()).toContain('当前实例未记录旧版规则迁移')
  })

  it('renders export, v1 import preview/report, and migration report in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    apiMocks.fetchSystemInfo.mockResolvedValue({
      role: 'master',
      service_center_migration: createMigrationRecord()
    })

    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    await wrapper.get('[data-testid="migration-report-toggle"]').trigger('click')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[aria-controls="panel-import"]').trigger('click')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await attachBackupFile(wrapper, 'legacy-v1.tar.gz')
    await wrapper.get('[data-testid="backup-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Legacy v1 Conversion Preview')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="backup-confirm-btn"]').trigger('click')
    await flushPromises()
    await expand(wrapper, 'backup-conversion-report')
    expect(wrapper.text()).toContain('Conversion Report')
    expect(wrapper.text()).toContain('Preserved in legacy_unmapped')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('navigates to /pki via SPA router on normal click while keeping base-aware href', async () => {
    window.__NRE_PANEL_BASE__ = '/panel/sub/'
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/settings', name: 'settings', component: { template: '<div />' } },
        { path: '/pki', name: 'pki', component: { template: '<div />' } }
      ]
    })
    await router.push('/settings')
    await router.isReady()
    const pushSpy = vi.spyOn(router, 'push')

    const wrapper = mount(SettingsDataMgmt, {
      global: {
        plugins: [router],
        stubs: { ExportPanel: true, ImportWizard: true, MigrationReportSection: true }
      }
    })
    await flushPromises()

    const link = wrapper.get('.pki-backup-boundary a')
    expect(link.attributes('href')).toBe('/panel/sub/pki?tab=backup')

    let preventedOnCtrlClick = null
    const stopJsdomNav = (event) => {
      preventedOnCtrlClick = event.defaultPrevented
      event.preventDefault()
    }
    wrapper.element.addEventListener('click', stopJsdomNav, { once: true })
    await link.trigger('click', { button: 0, ctrlKey: true })
    expect(preventedOnCtrlClick).toBe(false)
    expect(pushSpy).not.toHaveBeenCalled()

    await link.trigger('click', { button: 0 })
    await flushPromises()
    expect(pushSpy).toHaveBeenCalledWith('/pki?tab=backup')
    expect(router.currentRoute.value.path).toBe('/pki')
    expect(router.currentRoute.value.query.tab).toBe('backup')
  })
})
