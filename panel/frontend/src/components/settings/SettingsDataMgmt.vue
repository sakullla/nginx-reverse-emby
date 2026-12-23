<template>
  <div class="settings-panel settings-backup">
    <BeginnerTip
      :title="t('settings.backup.reassurance.tipTitle')"
      :description="t('settings.backup.reassurance.tipDesc')"
      :badge="true"
      icon="i-ph-shield-check"
      tone="accent"
      compact
      dismissible
      storage-key="nre:tip:backup"
    />

    <SectionCard
      :title="t('settings.backup.title')"
      :description="t('settings.backup.desc')"
      class="config-io-card"
      data-testid="backup-card"
    >
      <template v-if="totalResources > 0" #actions>
        <BaseBadge tone="neutral" size="md" mono data-testid="backup-total-resources">
          {{ t('settings.backup.totalResources') }} · {{ totalResources }}
        </BaseBadge>
      </template>

      <div class="settings-trust-pills backup-reassurance-strip" data-testid="backup-reassurance-strip">
        <span class="settings-trust-pill">
          <span class="settings-trust-pill__icon i-ph-check-circle" aria-hidden="true"></span>
          <span>{{ t('settings.backup.reassurance.readOnlyExport') }}</span>
        </span>
        <span class="settings-trust-pill">
          <span class="settings-trust-pill__icon i-ph-eye" aria-hidden="true"></span>
          <span>{{ t('settings.backup.reassurance.previewBeforeApply') }}</span>
        </span>
        <span class="settings-trust-pill">
          <span class="settings-trust-pill__icon i-ph-shield-check" aria-hidden="true"></span>
          <span>{{ t('settings.backup.reassurance.safeConflictSkip') }}</span>
        </span>
      </div>

      <div class="config-io-tabs" role="tablist" :aria-label="t('settings.backup.tabsAria')">
        <button
          id="tab-export"
          type="button"
          class="config-io-tab"
          :class="{ active: activeTab === 'export' }"
          role="tab"
          :aria-selected="activeTab === 'export'"
          :tabindex="activeTab === 'export' ? 0 : -1"
          aria-controls="panel-export"
          @click="activeTab = 'export'"
          @keydown="handleTabKeydown"
        >
          <span class="i-ph-download-simple" aria-hidden="true"></span>
          {{ t('settings.backup.tabExport') }}
        </button>
        <button
          id="tab-import"
          type="button"
          class="config-io-tab"
          :class="{ active: activeTab === 'import' }"
          role="tab"
          :aria-selected="activeTab === 'import'"
          :tabindex="activeTab === 'import' ? 0 : -1"
          aria-controls="panel-import"
          @click="activeTab = 'import'"
          @keydown="handleTabKeydown"
        >
          <span class="i-ph-upload-simple" aria-hidden="true"></span>
          {{ t('settings.backup.tabImport') }}
        </button>
      </div>

      <div
        id="panel-export"
        class="config-io-panel"
        role="tabpanel"
        aria-labelledby="tab-export"
        :hidden="activeTab !== 'export'"
      >
        <p class="config-io-hint">{{ t('settings.backup.exportHint') }}</p>
        <ExportPanel :counts="counts" />
      </div>
      <div
        id="panel-import"
        class="config-io-panel"
        role="tabpanel"
        aria-labelledby="tab-import"
        :hidden="activeTab !== 'import'"
      >
        <p class="config-io-hint">{{ t('settings.backup.importHint') }}</p>
        <ImportWizard @imported="refreshCounts" />
      </div>

      <p class="pki-backup-boundary">
        <span class="pki-backup-boundary__icon i-ph-info" aria-hidden="true"></span>
        <span>
          {{ t('settings.backup.pkiBoundaryPrefix') }}
          <a :href="pkiHref" class="pki-backup-boundary__link" @click="goToPki">
            {{ t('settings.backup.pkiBoundaryLink') }}
          </a>
        </span>
      </p>
    </SectionCard>

    <MigrationReportSection :record="resolvedMigrationRecord" />
  </div>
</template>

<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { routerKey } from 'vue-router'
import { BaseBadge, BeginnerTip, SectionCard } from '../base'
import ExportPanel from './data-mgmt/ExportPanel.vue'
import ImportWizard from './data-mgmt/ImportWizard.vue'
import MigrationReportSection from './data-mgmt/MigrationReportSection.vue'
import { fetchBackupResourceCounts, fetchSystemInfo } from '../../api'
import { systemInfoQuery } from '../../hooks/useSystemInfo'
import { useI18n } from '../../i18n'

const props = defineProps({
  migrationRecord: { type: Object, default: null }
})

const { t } = useI18n()
const router = inject(routerKey, null)
const counts = ref({
  agents: 0,
  services: 0,
  egress_profiles: 0,
  relay_listeners: 0,
  certificates: 0,
  version_policies: 0
})
const loadedMigrationRecord = ref(null)
const activeTab = ref('export')

const resolvedMigrationRecord = computed(() => props.migrationRecord || loadedMigrationRecord.value)

const pkiHref = computed(() => {
  const configuredBase = typeof window !== 'undefined' ? window.__NRE_PANEL_BASE__ : ''
  let base = String(configuredBase || import.meta.env.BASE_URL || '/').trim()
  if (!base.startsWith('/')) base = `/${base}`
  if (!base.endsWith('/')) base = `${base}/`
  return `${base}pki`
})

function goToPki(event) {
  if (
    !router?.push ||
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  ) {
    return
  }
  event.preventDefault()
  router.push('/pki')
}

function handleTabKeydown(event) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  activeTab.value = activeTab.value === 'export' ? 'import' : 'export'
  if (event.key === 'Home') activeTab.value = 'export'
  if (event.key === 'End') activeTab.value = 'import'
  const target = event.currentTarget?.parentElement?.querySelector(`#tab-${activeTab.value}`)
  target?.focus?.()
}

const totalResources = computed(() => {
  const c = counts.value || {}
  return Object.values(c).reduce((sum, n) => sum + (Number(n) || 0), 0)
})

function refreshCounts() {
  if (typeof fetchBackupResourceCounts !== 'function') return
  fetchBackupResourceCounts()
    .then((d) => {
      if (d?.counts) counts.value = d.counts
    })
    .catch(() => {})
}

// The migration record rides on the shared ['system-info'] query the shell
// already loaded, so the Settings first load does not send GET /info twice.
const queryClient = inject('VUE_QUERY_CLIENT', null)

function loadMigrationRecord() {
  if (props.migrationRecord) return
  const request = queryClient ? queryClient.fetchQuery(systemInfoQuery) : fetchSystemInfo()
  Promise.resolve(request)
    .then((info) => {
      if (info?.service_center_migration && typeof info.service_center_migration === 'object') {
        loadedMigrationRecord.value = info.service_center_migration
      } else if (import.meta.env.DEV && typeof window !== 'undefined' && window.__NRE_CAPTURE_MIGRATION_RECORD__) {
        loadedMigrationRecord.value = window.__NRE_CAPTURE_MIGRATION_RECORD__
      }
    })
    .catch(() => {})
}

onMounted(() => {
  refreshCounts()
  loadMigrationRecord()
})
</script>

<style scoped>
.backup-reassurance-strip {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-1);
}

.config-io-tabs {
  display: inline-flex;
  justify-self: start;
  align-self: flex-start;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-control-lg);
  background: var(--color-bg-hover);
  max-width: 100%;
}

.config-io-tab {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: calc(var(--control-height-md) - 8px);
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.config-io-tab:hover:not(.active) {
  color: var(--color-text-primary);
}

.config-io-tab:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.config-io-tab.active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-sm), 0 0 0 1px var(--color-border-subtle);
}

.config-io-panel[hidden] {
  display: none;
}

.config-io-hint {
  margin: 0 0 var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.pki-backup-boundary {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  margin: 0;
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.6;
}

.pki-backup-boundary__icon {
  flex-shrink: 0;
  margin-top: 2px;
  color: var(--color-info);
}

.pki-backup-boundary__link {
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.pki-backup-boundary__link:hover {
  text-decoration: underline;
}

@media (max-width: 480px) {
  .config-io-tabs {
    display: flex;
    justify-self: stretch;
    align-self: stretch;
  }

  .config-io-tab {
    flex: 1;
    justify-content: center;
  }
}
</style>
