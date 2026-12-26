<template>
  <div class="backup-export">
    <p class="export-hint">{{ t('settings.backup.exportHint') }}</p>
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
      <span v-else-if="!allSelected" role="status">
        {{ selected.length ? t('settings.backup.selectedSummary', { selected: selected.length, total: BACKUP_EXPORT_KEYS.length }) : t('settings.backup.selectAtLeastOne') }}
      </span>
    </div>
    <div class="resource-list">
      <label v-for="key in BACKUP_EXPORT_KEYS" :key="key" :data-resource="key">
        <input v-model="selected" type="checkbox" :value="key" :disabled="exporting">
        <span>{{ t('settings.backup.resources.' + key) }}</span>
        <span class="resource-list__count">{{ counts ? resourceCount(key) : '—' }}</span>
      </label>
    </div>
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
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton } from '../../base'
import { useI18n } from '../../../i18n'
import { exportBackup, exportBackupSelective } from '../../../api'
import { BACKUP_EXPORT_KEYS } from '../../../api/serviceReferences'
import { messageStore } from '../../../stores/messages'

const props = defineProps({
  counts: { type: Object, default: null },
  loading: Boolean,
  failed: Boolean
})
defineEmits(['retry'])

const { t } = useI18n()
const selected = ref([...BACKUP_EXPORT_KEYS])
const exporting = ref(false)
const allSelected = computed(() => selected.value.length === BACKUP_EXPORT_KEYS.length)
const exportButtonText = computed(() => {
  if (exporting.value) return t('settings.backup.exporting')
  if (!selected.value.length) return t('settings.backup.exportBtnEmpty')
  return allSelected.value ? t('settings.backup.exportBtnAll') : t('settings.backup.exportBtnSelected')
})

function resourceCount(key) {
  const counts = props.counts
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
  exporting.value = true
  try {
    const result = allSelected.value
      ? await exportBackup()
      : await exportBackupSelective(BACKUP_EXPORT_KEYS.filter(key => selected.value.includes(key)))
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
.backup-export {
  display: grid;
  gap: var(--space-3);
  font-size: var(--text-sm);
}

.export-hint {
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.export-selection {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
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
  padding: var(--space-2);
  font: inherit;
  cursor: pointer;
}

.resource-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
  gap: 0 var(--space-5);
}

label {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-height: 42px;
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

.resource-list__count { margin-inline-start: auto; }
.backup-export > .btn { justify-self: start; }

@media (min-width: 560px) {
  .resource-list { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 var(--space-10); }
  .resource-list__count { margin-inline-start: 0; }
}

@media (max-width: 480px) {
  .backup-export > .btn { justify-self: stretch; }
}
</style>
