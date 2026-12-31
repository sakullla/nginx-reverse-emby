<template>
  <BaseCallout v-if="!actor && accessError" tone="warning" role="alert">
    {{ t('settings.backup.permissionFailed') }}
    <BaseButton variant="secondary" size="sm" @click="checkAccess">{{ t('common.retry') }}</BaseButton>
  </BaseCallout>
  <p v-else-if="!actor" role="status">{{ t('settings.backup.checking') }}</p>
  <BaseCallout v-else-if="!canManage" tone="warning" data-testid="backup-denied">
    {{ t('settings.backup.denied') }}
  </BaseCallout>
  <SectionCard v-else :key="actor.id" data-testid="backup-card" :aria-label="t('settings.backup.title')">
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
        <span class="i-ph-download-simple" aria-hidden="true" />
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
        <span class="i-ph-upload-simple" aria-hidden="true" />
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
      <ExportPanel
        :counts="counts"
        :loading="loadingCounts"
        :failed="countsFailed"
        @retry="refreshCounts"
      />
    </div>
    <div
      id="panel-import"
      class="config-io-panel"
      role="tabpanel"
      aria-labelledby="tab-import"
      :hidden="activeTab !== 'import'"
    >
      <ImportWizard @imported="refreshCounts" @recheck="refreshCounts" />
    </div>

    <p class="pki-backup-boundary">
      <span>
        {{ t('settings.backup.pkiBoundaryPrefix') }}
        <a :href="pkiHref" class="pki-backup-boundary__link" @click="goToPki">
          {{ t('settings.backup.pkiBoundaryLink') }}
        </a>
      </span>
    </p>
    <MigrationReportSection
      v-if="props.migrationRecord || migrationLoaded"
      :record="resolvedMigrationRecord"
      :failed="migrationFailed"
      @retry="loadMigrationRecord"
    />
  </SectionCard>
</template>

<script setup>
import { computed, inject, onMounted, ref, watch } from 'vue'
import { routerKey } from 'vue-router'
import { BaseButton, BaseCallout, SectionCard } from '../base'
import { useAccessControl } from '../../context/useAccessControl'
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
const { actor, can, refreshActor, error: accessError } = useAccessControl()
const canManage = computed(() => Boolean(actor.value && can('system.admin')))
const counts = ref(null)
const loadingCounts = ref(true)
const countsFailed = ref(false)
const migrationLoaded = ref(false)
const migrationFailed = ref(false)
let countsRequest = 0
const loadedMigrationRecord = ref(null)
const activeTab = ref('export')

const resolvedMigrationRecord = computed(() => props.migrationRecord || loadedMigrationRecord.value)

const pkiHref = computed(() => {
  const configuredBase = typeof window !== 'undefined' ? window.__NRE_PANEL_BASE__ : ''
  let base = String(configuredBase || import.meta.env.BASE_URL || '/').trim()
  if (!base.startsWith('/')) base = `/${base}`
  if (!base.endsWith('/')) base = `${base}/`
  return `${base}pki?tab=backup`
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
  router.push('/pki?tab=backup')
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

async function refreshCounts() {
  const request = ++countsRequest
  loadingCounts.value = true
  countsFailed.value = false
  counts.value = null
  try {
    const result = await fetchBackupResourceCounts()
    if (request !== countsRequest) return
    if (!result?.counts || result.ok === false) {
      countsFailed.value = true
      return
    }
    counts.value = result.counts
  } catch {
    if (request === countsRequest) countsFailed.value = true
  } finally {
    if (request === countsRequest) loadingCounts.value = false
  }
}

// The migration record rides on the shared ['system-info'] query the shell
// already loaded, so the Settings first load does not send GET /info twice.
const queryClient = inject('VUE_QUERY_CLIENT', null)

let migrationRequest = 0
async function loadMigrationRecord() {
  const request = ++migrationRequest
  if (props.migrationRecord) return
  migrationLoaded.value = false
  migrationFailed.value = false
  try {
    const info = await (queryClient ? queryClient.fetchQuery(systemInfoQuery) : fetchSystemInfo())
    if (request !== migrationRequest) return
    if (info?.service_center_migration && typeof info.service_center_migration === 'object') {
      loadedMigrationRecord.value = info.service_center_migration
    } else if (import.meta.env.DEV && typeof window !== 'undefined' && window.__NRE_CAPTURE_MIGRATION_RECORD__) {
      loadedMigrationRecord.value = window.__NRE_CAPTURE_MIGRATION_RECORD__
    }
  } catch {
    if (request === migrationRequest) migrationFailed.value = true
  } finally {
    if (request === migrationRequest) migrationLoaded.value = true
  }
}

function checkAccess() {
  // The shared actor query exposes the failed state and de-duplicates reads.
  if (!actor.value) refreshActor().catch(() => {})
}

onMounted(checkAccess)
watch([canManage, () => actor.value?.id], ([allowed]) => {
  countsRequest++
  migrationRequest++
  loadedMigrationRecord.value = null
  counts.value = null
  activeTab.value = 'export'
  if (!allowed) return
  refreshCounts()
  loadMigrationRecord()
}, { immediate: true })
</script>

<style scoped>
.config-io-tabs {
  display: flex;
  gap: var(--space-1);
  border-bottom: 1px solid var(--color-border-subtle);
}

.config-io-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  padding: 0 var(--space-2-5);
  min-height: 2.375rem;
  margin-bottom: -1px;
  border: 0;
  border-bottom: 2px solid transparent;
  border-radius: var(--radius-sm) var(--radius-sm) 0 0;
  background: none;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.config-io-tab:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.config-io-tab.active {
  color: var(--color-text-primary);
  border-bottom-color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.config-io-tab.active:hover { background: transparent; }

.config-io-tab > span { font-size: 1rem; }
.config-io-tab.active > span { color: var(--color-primary); }
.config-io-tab:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: -2px; border-radius: var(--radius-sm); }

.config-io-panel { min-width: 0; }
.config-io-panel[hidden] { display: none; }

.pki-backup-boundary {
  margin: 0;
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  line-height: 1.65;
}

.pki-backup-boundary__link {
  color: var(--color-primary);
  text-decoration: none;
  font-weight: var(--font-medium);
}

.pki-backup-boundary__link:hover { text-decoration: underline; }

@media (max-width: 480px) {
  .config-io-tabs { gap: var(--space-2); }
  .config-io-tab { flex: 1; }
}
</style>
