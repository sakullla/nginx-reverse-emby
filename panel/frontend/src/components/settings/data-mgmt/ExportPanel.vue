<template>
  <div class="backup-export">
    <p class="export-hint">
      <span class="i-ph-shield-check" aria-hidden="true" />
      {{ t('settings.backup.exportHint') }}
    </p>
    <div class="export-selection">
      <label>
        <input
          type="checkbox"
          :checked="allSelected"
          :indeterminate="selected.length > 0 && !allSelected"
          :disabled="exporting"
          data-testid="backup-select-all"
          @change="selected = $event.target.checked ? [...BACKUP_EXPORT_KEYS] : []"
        >
        {{ t('settings.backup.selectAll') }}
      </label>
      <span v-if="loading" role="status">{{ t('settings.backup.loadingCounts') }}</span>
      <span v-else-if="failed" role="alert">
        {{ t('settings.backup.countsFailed') }}
        <button type="button" @click="$emit('retry')">{{ t('common.retry') }}</button>
      </span>
      <button
        v-else-if="counts && nonempty.length && nonempty.length < BACKUP_EXPORT_KEYS.length"
        type="button"
        data-testid="backup-select-nonempty"
        :disabled="exporting"
        @click="selected = [...nonempty]"
      >{{ t('settings.backup.nonempty') }}</button>
    </div>
    <div class="resource-list">
      <label v-for="key in BACKUP_EXPORT_KEYS" :key="key" :data-resource="key" :class="{ 'is-selected': selected.includes(key) }">
        <input v-model="selected" type="checkbox" :value="key" :disabled="exporting">
        <span class="resource-list__icon" :class="icons[key]" aria-hidden="true" />
        <span>{{ t('settings.backup.resources.' + key) }}</span>
        <span class="resource-list__count">{{ counts ? resourceCount(key) : '—' }}</span>
      </label>
    </div>
    <p v-if="exportError" role="alert" class="export-error">{{ exportError }}</p>
    <div class="export-footer">
      <span role="status">
        {{ selected.length ? t('settings.backup.selectedSummary', { selected: selected.length, total: BACKUP_EXPORT_KEYS.length }) : t('settings.backup.selectAtLeastOne') }}
      </span>
      <span v-if="counts && selected.length" class="export-footer__records">{{ t('settings.backup.records', { count: selectedRecords }) }}</span>
      <BaseButton
        variant="primary"
        :loading="exporting"
        :disabled="!selected.length"
        data-testid="backup-export-btn"
        @click="handleExport"
      >
        <span class="i-ph-download-simple" aria-hidden="true"></span>
        {{ exportButtonText }}
      </BaseButton>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton } from '../../base'
import { useI18n } from '../../../i18n'
import { exportBackup, exportBackupSelective } from '../../../api'
import { BACKUP_EXPORT_KEYS } from '../../../api/serviceReferences'
import { messageStore } from '../../../stores/messages'
import { redactText } from '../../../utils/redactText'

const props = defineProps({
  counts: { type: Object, default: null },
  loading: Boolean,
  failed: Boolean
})
defineEmits(['retry'])

const { t } = useI18n()
const icons = {
  agents: 'i-ph-hard-drives', services: 'i-ph-stack', egress_profiles: 'i-ph-arrow-square-out',
  relay_listeners: 'i-ph-broadcast', certificates: 'i-ph-certificate', version_policies: 'i-ph-git-branch',
  traffic_policies: 'i-ph-gauge', traffic_baselines: 'i-ph-chart-line', alert_rules: 'i-ph-bell'
}
const selected = ref([...BACKUP_EXPORT_KEYS])
const exportError = ref('')
const nonempty = computed(() => BACKUP_EXPORT_KEYS.filter(key => resourceCount(key) > 0))
const selectedRecords = computed(() => selected.value.reduce((sum, key) => sum + resourceCount(key), 0))
const exporting = ref(false)
const allSelected = computed(() => selected.value.length === BACKUP_EXPORT_KEYS.length)
const exportButtonText = computed(() => {
  if (exporting.value) return t('settings.backup.exporting')
  if (!selected.value.length) return t('settings.backup.exportBtnEmpty')
  return allSelected.value ? t('settings.backup.exportBtnAll') : t('settings.backup.exportBtnSelected')
})

function resourceCount(key) {
  const counts = props.counts
  if (!counts) return 0
  if (key === 'services' && counts.services === undefined) {
    return (Number(counts.http_rules) || 0) + (Number(counts.l4_rules) || 0)
  }
  return Number(counts[key]) || 0
}

function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  try {
    link.click()
  } finally {
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}

async function handleExport() {
  if (exporting.value || !selected.value.length) return
  exportError.value = ''
  exporting.value = true
  try {
    const result = allSelected.value
      ? await exportBackup()
      : await exportBackupSelective(BACKUP_EXPORT_KEYS.filter(key => selected.value.includes(key)))
    downloadBlob(result.blob, result.filename)
    messageStore.success(t('settings.backup.exportSuccess'))
  } catch (error) {
    const reason = redactText(error?.response?.data?.message || error?.message || '')
    exportError.value = [t('settings.backup.exportFailed'), reason].filter(Boolean).join(' · ')
  } finally {
    exporting.value = false
  }
}
</script>

<style scoped>
.backup-export {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  container: backup-export / inline-size;
  gap: var(--space-3);
  font-size: var(--text-sm);
}

.export-hint, .export-error {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  overflow-wrap: anywhere;
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.export-hint > span { flex: none; color: var(--color-primary); font-size: 1.125rem; margin-top: 2px; }
.export-error { color: var(--color-danger-text); }

.export-selection, .export-footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--space-2);
}

.export-selection label { font-weight: var(--font-semibold); }

.export-selection > span,
.resource-list__count {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.export-selection button {
  background: none;
  border: 0;
  color: var(--color-primary);
  padding: var(--space-2) var(--space-1);
  font-size: var(--text-xs);
  cursor: pointer;
}

.resource-list {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
}

label {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-height: 2.25rem;
  cursor: pointer;
}

label:hover { color: var(--color-primary); }
label:has(:disabled) { cursor: wait; }
input {
  flex: none;
  width: 16px;
  height: 16px;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: inherit;
}

.export-selection button:hover { text-decoration: underline; text-underline-offset: 2px; }
.export-selection button:focus-visible, .resource-list label:has(:focus-visible) { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.resource-list label {
  padding: var(--space-3);
  gap: var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  min-height: 3.25rem;
  box-sizing: border-box;
  min-width: 0;
  line-height: 1.4;
  overflow-wrap: anywhere;
}
.resource-list label.is-selected { background: var(--color-primary-50); border-color: var(--color-primary-200); }
.resource-list label:hover { border-color: var(--color-primary); }
.resource-list__icon { flex: none; font-size: 1.125rem; color: var(--color-text-tertiary); }
.is-selected .resource-list__icon { color: var(--color-primary); }
.resource-list__count { flex: none; margin-inline-start: auto; font-size: var(--text-sm); }
.export-footer { padding-top: var(--space-2); font-variant-numeric: tabular-nums; }
.export-footer [role="status"] { font-weight: var(--font-medium); }
.export-footer__records { color: var(--color-text-secondary); font-size: var(--text-xs); margin-inline-end: auto; }
.export-footer > .btn { margin-inline-start: auto; }

@container backup-export (max-width: 45rem) {
  .resource-list { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@container backup-export (max-width: 29rem) {
  .resource-list__icon { display: none; }
  .resource-list label { gap: var(--space-1-5); padding: var(--space-2); font-size: var(--text-xs); min-height: 2.875rem; }
  .resource-list__count { font-size: var(--text-xs); }
  .export-footer > .btn { flex: 1 0 100%; justify-content: center; }
  .export-hint { font-size: var(--text-xs); }
}

@container backup-export (max-width: 17rem) {
  .resource-list label { display: grid; grid-template-columns: auto minmax(0, 1fr); align-content: center; row-gap: 0; }
  .resource-list input { grid-row: span 2; }
  .resource-list__count { margin-inline-start: 0; }
}
</style>
