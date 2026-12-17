<template>
  <section class="export-panel">
    <div class="export-panel__toolbar-row">
      <div class="export-toolbar">
        <div class="export-toolbar__actions">
          <button type="button" class="text-button" @click="selectAll">{{ t('settings.backup.selectAll') }}</button>
          <button type="button" class="text-button" @click="deselectAll">{{ t('settings.backup.deselectAll') }}</button>
        </div>
        <span class="export-toolbar__count">{{ selectedSummaryText }}</span>
      </div>
      <BaseButton
        variant="primary"
        :loading="exporting"
        :disabled="!hasAnySelection"
        data-testid="backup-export-btn"
        @click="handleExport"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
          <polyline points="7 10 12 15 17 10" />
          <line x1="12" y1="15" x2="12" y2="3" />
        </svg>
        <span>{{ exportButtonText }}</span>
      </BaseButton>
    </div>

    <div class="resource-list">
      <label
        v-for="item in exportItems"
        :key="item.key"
        class="resource-list__item"
        :class="{ active: exportSelection[item.key] }"
        :data-resource="item.key"
      >
        <input
          v-model="exportSelection[item.key]"
          type="checkbox"
          class="resource-list__checkbox"
        >
        <span class="resource-list__icon" aria-hidden="true">
          <svg v-if="item.key === 'agents'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="2" y="3" width="20" height="14" rx="2" /><path d="M8 21h8M12 17v4" /></svg>
          <svg v-else-if="item.key === 'services'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="6" rx="2" /><rect x="3" y="14" width="18" height="6" rx="2" /><circle cx="7" cy="7" r="1" fill="currentColor" /><circle cx="7" cy="17" r="1" fill="currentColor" /></svg>
          <svg v-else-if="item.key === 'egress_profiles'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M7 17 17 7" /><path d="M8 7h9v9" /></svg>
          <svg v-else-if="item.key === 'relay_listeners'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="2" /><path d="M16.24 7.76a6 6 0 0 1 0 8.49M7.76 16.24a6 6 0 0 1 0-8.49" /><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 19.07a10 10 0 0 1 0-14.14" /></svg>
          <svg v-else-if="item.key === 'certificates'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M12 3 4.5 6v5.5c0 4.6 3.2 8.4 7.5 9.5 4.3-1.1 7.5-4.9 7.5-9.5V6L12 3z" /><path d="m9 12 2 2 4-4" /></svg>
          <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2" /><rect x="9" y="3" width="6" height="4" rx="1" /><path d="M9 12h6M9 16h4" /></svg>
        </span>
        <span class="resource-list__name">{{ item.label }}</span>
        <BaseBadge :tone="exportSelection[item.key] ? 'primary' : 'neutral'" mono size="sm">
          {{ resourceCount(item.key) }}
        </BaseBadge>
      </label>
    </div>

    <p v-if="!hasAnySelection" class="export-hint">{{ t('settings.backup.selectAtLeastOne') }}</p>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseBadge, BaseButton } from '../../base'
import { useI18n } from '../../../i18n'
import { exportBackup, exportBackupSelective } from '../../../api'
import { messageStore } from '../../../stores/messages'

const props = defineProps({
  counts: { type: Object, default: () => ({}) }
})

const { t } = useI18n()

const EXPORT_KEYS = [
  'agents',
  'services',
  'egress_profiles',
  'relay_listeners',
  'certificates',
  'version_policies'
]

const exportSelection = ref({
  agents: true,
  services: true,
  egress_profiles: true,
  relay_listeners: true,
  certificates: true,
  version_policies: true
})
const exporting = ref(false)

const exportItems = computed(() => EXPORT_KEYS.map((key) => ({
  key,
  label: t(`settings.backup.resources.${key}`)
})))

function resourceCount(key) {
  const c = props.counts || {}
  if (key === 'services' && c.services === undefined && (c.http_rules !== undefined || c.l4_rules !== undefined)) {
    return (Number(c.http_rules) || 0) + (Number(c.l4_rules) || 0)
  }
  return Number(c[key]) || 0
}

const hasAnySelection = computed(() => Object.values(exportSelection.value).some(Boolean))
const selectedCount = computed(() => Object.values(exportSelection.value).filter(Boolean).length)
const selectedSummaryText = computed(() => t('settings.backup.selectedSummary', {
  selected: selectedCount.value,
  total: exportItems.value.length
}))
const allSelected = computed(() => exportItems.value.every((item) => exportSelection.value[item.key]))
const exportButtonText = computed(() => {
  if (exporting.value) return t('settings.backup.exporting')
  if (!hasAnySelection.value) return t('settings.backup.exportBtnEmpty')
  return allSelected.value ? t('settings.backup.exportBtnAll') : t('settings.backup.exportBtnSelected')
})

function selectAll() {
  exportItems.value.forEach((item) => { exportSelection.value[item.key] = true })
}
function deselectAll() {
  exportItems.value.forEach((item) => { exportSelection.value[item.key] = false })
}

function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function handleExport() {
  const selected = Object.entries(exportSelection.value).filter(([, v]) => v).map(([k]) => k)
  const isAll = selected.length === exportItems.value.length
  exporting.value = true
  try {
    const result = isAll ? await exportBackup() : await exportBackupSelective(selected)
    downloadBlob(result.blob, result.filename)
    messageStore.success(t('settings.backup.exportSuccess'))
  } catch (error) {
    messageStore.error(error, t('settings.backup.exportFailed'))
  } finally {
    exporting.value = false
  }
}
</script>

<style scoped>
.export-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.export-panel__toolbar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
}

.export-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex: 1;
  min-width: 0;
  padding: var(--space-1) 0;
}

.export-toolbar__actions {
  display: flex;
  gap: var(--space-3);
}

.text-button {
  background: none;
  border: none;
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  padding: 0;
  font-family: inherit;
}

.text-button:hover {
  text-decoration: underline;
}

.export-toolbar__count {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.resource-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.resource-list__item {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default);
}

.resource-list__item:hover {
  border-color: var(--color-border-strong);
}

.resource-list__item.active {
  border-color: color-mix(in srgb, var(--color-primary) 45%, var(--color-border-default));
  background: var(--color-primary-50);
}

.resource-list__checkbox {
  width: var(--space-4);
  height: var(--space-4);
  accent-color: var(--color-primary);
  cursor: pointer;
  flex-shrink: 0;
}

.resource-list__icon {
  display: inline-flex;
  align-items: center;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.resource-list__item.active .resource-list__icon {
  color: var(--color-primary);
}

.resource-list__name {
  flex: 1;
  min-width: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.export-hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  text-align: right;
  margin: 0;
}

@media (max-width: 640px) {
  .resource-list {
    grid-template-columns: 1fr;
  }

  .export-panel__toolbar-row {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
