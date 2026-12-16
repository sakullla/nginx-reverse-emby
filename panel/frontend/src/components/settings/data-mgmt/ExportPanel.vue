<template>
  <section class="export-panel">
    <div class="export-panel__toolbar-row">
      <div class="export-toolbar">
        <div class="export-toolbar__actions">
          <button class="text-button" @click="selectAll">全选</button>
          <button class="text-button" @click="deselectAll">取消全选</button>
        </div>
        <span class="export-toolbar__count">{{ selectedSummaryText }}</span>
      </div>
      <button
        class="btn btn--primary"
        :disabled="exporting || !hasAnySelection"
        @click="handleExport"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
          <polyline points="7 10 12 15 17 10"/>
          <line x1="12" y1="15" x2="12" y2="3"/>
        </svg>
        {{ exportButtonText }}
      </button>
    </div>

    <div class="resource-list">
      <label
        v-for="item in exportItems"
        :key="item.key"
        class="resource-list__item"
        :class="{ active: exportSelection[item.key] }"
      >
        <input
          v-model="exportSelection[item.key]"
          type="checkbox"
          class="resource-list__checkbox"
        >
        <span class="resource-list__icon">{{ item.icon }}</span>
        <span class="resource-list__name">{{ item.label }}</span>
        <span class="resource-list__count">{{ counts?.[item.key] ?? 0 }}</span>
      </label>
    </div>

    <p v-if="!hasAnySelection" class="export-hint">请至少选择一项资源</p>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { locale } from '../../../i18n/index.js'
import { exportBackup, exportBackupSelective } from '../../../api'
import { messageStore } from '../../../stores/messages'

defineProps({
  counts: { type: Object, default: () => ({}) }
})

const exportSelection = ref({
  agents: true,
  http_rules: true,
  l4_rules: true,
  relay_listeners: true,
  certificates: true,
  version_policies: true
})
const exporting = ref(false)

const exportItems = computed(() => {
  const en = locale.value === 'en-US'
  return [
    { key: 'agents', label: en ? 'Nodes' : '节点', icon: '🖥️' },
    { key: 'http_rules', label: en ? 'HTTP Rules' : 'HTTP 规则', icon: '🌐' },
    { key: 'l4_rules', label: en ? 'L4 Rules' : 'L4 规则', icon: '🔌' },
    { key: 'relay_listeners', label: en ? 'Relay Listeners' : '中继监听', icon: '📡' },
    { key: 'certificates', label: en ? 'Certificates' : '证书', icon: '🔒' },
    { key: 'version_policies', label: en ? 'Version Policies' : '版本策略', icon: '📋' }
  ]
})

const hasAnySelection = computed(() => Object.values(exportSelection.value).some(Boolean))
const selectedCount = computed(() => Object.values(exportSelection.value).filter(Boolean).length)
const selectedSummaryText = computed(() => (
  locale.value === 'en-US'
    ? `Selected ${selectedCount.value} / ${exportItems.value.length} items`
    : `已选 ${selectedCount.value} / 共 ${exportItems.value.length} 项`
))
const allSelected = computed(() => exportItems.value.every(item => exportSelection.value[item.key]))
const exportButtonText = computed(() => {
  const en = locale.value === 'en-US'
  if (exporting.value) return en ? 'Exporting...' : '导出中...'
  if (!hasAnySelection.value) return en ? 'Export Backup' : '导出备份'
  return allSelected.value
    ? (en ? 'Export All' : '导出全部备份')
    : (en ? 'Export Selected' : '导出选中备份')
})

function selectAll() {
  exportItems.value.forEach(item => { exportSelection.value[item.key] = true })
}
function deselectAll() {
  exportItems.value.forEach(item => { exportSelection.value[item.key] = false })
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
  const allSelected = selected.length === exportItems.value.length
  exporting.value = true
  try {
    const result = allSelected ? await exportBackup() : await exportBackupSelective(selected)
    downloadBlob(result.blob, result.filename)
    messageStore.success('配置已导出')
  } catch (error) {
    messageStore.error(error, '导出备份失败')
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
}

.resource-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.resource-list__item {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.resource-list__item:hover {
  border-color: var(--color-primary);
}

.resource-list__item.active {
  border-color: var(--color-primary);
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
  font-size: var(--text-lg);
  line-height: 1;
  flex-shrink: 0;
}

.resource-list__name {
  flex: 1;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.resource-list__count {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  background: var(--color-bg-subtle);
  padding: 0.15rem 0.5rem;
  border-radius: var(--radius-md);
  flex-shrink: 0;
}

.resource-list__item.active .resource-list__count {
  background: color-mix(in srgb, var(--color-primary) 15%, transparent);
  color: var(--color-primary);
}

.export-hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  text-align: right;
  margin: 0;
}

@media (max-width: 480px) {
  .export-panel__toolbar-row {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
