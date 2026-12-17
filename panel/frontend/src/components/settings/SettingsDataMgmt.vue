<template>
  <div class="settings-backup">
    <header class="task-header">
      <div>
        <h2 class="task-header__title">{{ t('settings.backup.title') }}</h2>
        <p class="task-header__desc">{{ t('settings.backup.desc') }}</p>
      </div>
      <div v-if="totalResources > 0" class="task-header__meta">
        <span class="task-header__meta-label">{{ t('settings.backup.totalResources') }}</span>
        <strong class="task-header__meta-value">{{ totalResources }}</strong>
      </div>
    </header>

    <BaseCallout tone="neutral" compact class="pki-backup-boundary">
      <span>{{ t('settings.backup.pkiBoundaryPrefix') }}</span>
      <a :href="pkiHref" class="pki-backup-boundary__link" @click="goToPki">
        {{ t('settings.backup.pkiBoundaryLink') }}
      </a>
    </BaseCallout>

    <section class="settings-section config-io-card">
      <div class="config-io-tabs" role="tablist" :aria-label="t('settings.backup.tabsAria')">
        <button
          id="tab-export"
          type="button"
          class="config-io-tab"
          :class="{ active: activeTab === 'export' }"
          role="tab"
          :aria-selected="activeTab === 'export'"
          aria-controls="panel-export"
          @click="activeTab = 'export'"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="7 10 12 15 17 10" />
            <line x1="12" y1="15" x2="12" y2="3" />
          </svg>
          {{ t('settings.backup.tabExport') }}
        </button>
        <button
          id="tab-import"
          type="button"
          class="config-io-tab"
          :class="{ active: activeTab === 'import' }"
          role="tab"
          :aria-selected="activeTab === 'import'"
          aria-controls="panel-import"
          @click="activeTab = 'import'"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="17 8 12 3 7 8" />
            <line x1="12" y1="3" x2="12" y2="15" />
          </svg>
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
    </section>

    <MigrationReportSection :record="resolvedMigrationRecord" />
  </div>
</template>

<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { routerKey } from 'vue-router'
import { BaseCallout } from '../base'
import ExportPanel from './data-mgmt/ExportPanel.vue'
import ImportWizard from './data-mgmt/ImportWizard.vue'
import MigrationReportSection from './data-mgmt/MigrationReportSection.vue'
import { fetchBackupResourceCounts, fetchSystemInfo } from '../../api'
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

function loadMigrationRecord() {
  if (props.migrationRecord || typeof fetchSystemInfo !== 'function') return
  fetchSystemInfo()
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
.settings-backup {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.task-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
}

.task-header__title {
  margin: 0 0 var(--space-1);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  color: var(--color-text-primary);
}

.task-header__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.task-header__meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  padding: var(--space-2) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
}

.task-header__meta-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.task-header__meta-value {
  font-size: var(--text-lg);
  font-weight: var(--font-bold);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.pki-backup-boundary__link {
  margin-left: var(--space-2);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.pki-backup-boundary__link:hover {
  text-decoration: underline;
}

.config-io-card {
  display: flex;
  flex-direction: column;
  padding: 0;
  overflow: hidden;
}

.config-io-tabs {
  display: flex;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.config-io-tab {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3-5);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
  font-family: inherit;
}

.config-io-tab:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.config-io-tab:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.config-io-tab.active {
  background: var(--color-bg-surface);
  border-color: var(--color-border-default);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-xs);
}

.config-io-panel {
  padding: var(--space-5);
}

.config-io-panel[hidden] {
  display: none;
}

.config-io-hint {
  margin: 0 0 var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  line-height: 1.55;
}

@media (max-width: 640px) {
  .config-io-tabs {
    flex-direction: column;
  }

  .task-header__meta {
    align-items: flex-start;
  }
}
</style>
