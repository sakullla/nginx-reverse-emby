import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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

describe('SettingsDataMgmt', () => {
  beforeEach(() => {
    vi.clearAllMocks()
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
    delete window.__NRE_PANEL_BASE__
    delete window.__NRE_CAPTURE_MIGRATION_RECORD__
    setLocale('zh-CN', { persist: false })
  })

  it('renders backup/restore task chrome and tabbed import/export interface with v2 services resource', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    expect(wrapper.text()).toContain('备份恢复')
    expect(wrapper.text()).toContain('导出当前配置做备份')
    expect(wrapper.find('[data-testid="beginner-tip"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="backup-reassurance-strip"]').exists()).toBe(true)
    expect(wrapper.find('[aria-controls="panel-export"]').text()).toContain('导出备份')
    expect(wrapper.find('[aria-controls="panel-import"]').text()).toContain('导入恢复')
    expect(wrapper.find('[data-resource="services"]').exists()).toBe(true)
    expect(wrapper.find('[data-resource="egress_profiles"]').exists()).toBe(true)
    expect(wrapper.find('[data-resource="http_rules"]').exists()).toBe(false)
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
    expect(wrapper.get('[data-testid="preview-converted-list"]').text()).toContain('media.example.com')
    expect(wrapper.get('[data-testid="preview-unconvertible-list"]').text()).toContain('proxy_egress_mode')

    await wrapper.get('[data-testid="backup-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(apiMocks.importBackup).toHaveBeenCalledTimes(1)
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
    expect(card.text()).toContain('/data/backups/pre-service-center-20261217.tar.gz')
    expect(card.text()).toContain('/data/backups/pre-service-center-20261217.db')
    expect(card.get('[data-testid="migration-traffic-note"]').text()).toContain('42')

    await card.get('[data-testid="migration-report-toggle"]').trigger('click')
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
    expect(link.attributes('href')).toBe('/panel/sub/pki')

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
    expect(pushSpy).toHaveBeenCalledWith('/pki')
    expect(router.currentRoute.value.path).toBe('/pki')
  })
})
