<template>
  <div class="export-panel">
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
        <span class="i-ph-download-simple" aria-hidden="true"></span>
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
        <span class="resource-list__icon" aria-hidden="true"><span :class="resourceIcon(item.key)"></span></span>
        <span class="resource-list__name">{{ item.label }}</span>
        <BaseBadge :tone="exportSelection[item.key] ? 'primary' : 'neutral'" mono size="sm">
          {{ resourceCount(item.key) }}
        </BaseBadge>
      </label>
    </div>

    <p v-if="!hasAnySelection" class="export-hint">{{ t('settings.backup.selectAtLeastOne') }}</p>
  </div>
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

const RESOURCE_ICONS = Object.freeze({
  agents: 'i-ph-hard-drives',
  services: 'i-ph-stack',
  egress_profiles: 'i-ph-arrow-square-out',
  relay_listeners: 'i-ph-plugs-connected',
  certificates: 'i-ph-shield-check',
  version_policies: 'i-ph-list-checks'
})

function resourceIcon(key) {
  return RESOURCE_ICONS[key] || 'i-ph-list-checks'
}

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

.text-button:focus-visible {
  outline: none;
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-focus);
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
  padding: var(--space-2-5) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.resource-list__item:hover {
  background: var(--color-bg-hover);
}

.resource-list__item:focus-within {
  box-shadow: var(--shadow-focus);
}

.resource-list__item.active {
  background: var(--color-primary-subtle);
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
  font-size: 1rem;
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
