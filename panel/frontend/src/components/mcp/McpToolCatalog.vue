<template>
  <div class="mcp-catalog" data-testid="mcp-tool-catalog">
    <SettingsListFilters
      v-if="tools.length"
      v-model="category"
      :options="categories"
      :label="t('mcpCenter.catalog.filterBy')"
      data-testid="mcp-catalog-categories"
    />
    <div class="catalog-search">
      <BaseInput
        v-model="search"
        input-type="search"
        :aria-label="t('mcpCenter.catalog.searchPlaceholder')"
        :placeholder="t('mcpCenter.catalog.searchPlaceholder')"
        data-testid="mcp-catalog-search"
      />
      <BaseSelect
        v-if="clientOptions.length > 1"
        v-model="clientId"
        class="catalog-client"
        :options="clientOptions"
        :aria-label="t('mcpCenter.audit.clientLabel')"
        data-testid="mcp-catalog-client"
      />
      <BaseButton
        v-if="promptStarters.length"
        size="sm"
        variant="ghost"
        :aria-expanded="showPrompts"
        data-testid="mcp-prompt-toggle"
        @click="showPrompts = !showPrompts"
      >
        {{ t('mcpCenter.catalog.promptTitle') }}
        <span :class="showPrompts ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </BaseButton>
    </div>

    <div v-show="showPrompts && promptStarters.length" class="prompt-starters">
      <article
        v-for="prompt in promptStarters"
        :key="prompt.id"
        class="prompt"
        :data-testid="'mcp-prompt-' + prompt.id"
      >
        <details>
          <summary>{{ prompt.title }}</summary>
          <p>{{ prompt.body }}</p>
        </details>
        <CopyButton
          :value="prompt.body"
          :label="t('mcpCenter.catalog.copyPrompt') + ' · ' + prompt.title"
          :data-testid="'mcp-prompt-copy-' + prompt.id"
          size="sm"
        />
      </article>
    </div>

    <p v-if="clientId && !tools.length" class="empty" role="status">
      {{ t('mcpCenter.clients.noEffectiveActions') }}
    </p>
    <p v-else-if="!filteredTools.length" class="empty" role="status">
      {{ t('mcpCenter.catalog.emptyTools') }}
      <BaseButton variant="ghost" size="sm" @click="resetCatalog">{{ t('mcpCenter.audit.resetBtn') }}</BaseButton>
    </p>
    <template v-for="tool in filteredTools" :key="tool.name">
      <details
        v-if="tool.operations.length"
        class="catalog-item"
        :data-testid="'mcp-tool-' + tool.name"
        :open="Boolean(search.trim())"
      >
        <summary class="tool-row">
          <code>{{ tool.name }}</code>
          <span>{{ description(tool) }}</span>
          <span class="tool-count">
            {{ t('mcpCenter.catalog.countOps', { count: tool.operations.length }) }}
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </span>
        </summary>
        <div class="operations">
          <p v-if="hasSiteOperations && (tool.name === 'preview' || tool.name === 'apply')" class="guide">
            {{ t('mcpCenter.catalog.' + tool.name + 'Hint') }}
          </p>
          <div
            v-for="op in tool.operations"
            :key="op.name"
            class="operation"
            :data-testid="'mcp-operation-' + tool.name + '-' + op.name"
          >
            <code>{{ op.name }}</code>
            <span>{{ description(op, true) }}</span>
            <small :title="t('mcpCenter.catalog.permissionLabel') + ' · ' + op.action">{{ permissionName(op.action, tool.name) }}</small>
          </div>
        </div>
      </details>
      <div v-else class="catalog-item tool-row" :data-testid="'mcp-tool-' + tool.name">
        <code>{{ tool.name }}</code>
        <span>{{ description(tool) }}</span>
        <small>{{ tool.name === 'operation_get' ? t('mcpCenter.catalog.receiptPermission') : permissionName(tool.actions[0]) }}</small>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseInput, BaseSelect } from '../base'
import CopyButton from '../common/CopyButton.vue'
import SettingsListFilters from '../settings/SettingsListFilters.vue'
import { useI18n } from '../../i18n'
import { ACTION_KEYS, OPS_ACTIONS, clientChoices, isInactiveClient, toolCatalogList } from '../settings/mcpModel'

const props = defineProps({
  settings: { type: Object, default: null },
  clients: { type: Array, default: () => [] },
  syncRevision: { type: Number, default: 0 },
  now: { type: Number, required: true }
})
const { t } = useI18n()
const clientId = defineModel('clientId', { type: String, default: '' })
const category = ref('all')
const showPrompts = ref(false)
const search = ref('')
function resetCatalog() {
  search.value = ''
  category.value = 'all'
  showPrompts.value = false
}
watch([search, category], () => { showPrompts.value = false })
watch(() => props.syncRevision, resetCatalog)
watch(clientId, () => { category.value = 'all' })
const active = client => !isInactiveClient(client, props.now)
const clientOptions = computed(() => [
  { value: '', label: t('mcpCenter.catalog.grantable') },
  ...clientChoices(props.clients.filter(client => active(client) || client.id === clientId.value))
])
watch(clientOptions, choices => {
  if (!choices.some(option => option.value === clientId.value)) clientId.value = ''
})
const tools = computed(() => {
  if (!clientId.value) return toolCatalogList(props.settings)
  const client = props.clients.find(item => item.id === clientId.value)
  if (!client || !props.settings?.enabled || !active(client)) return []
  return toolCatalogList(props.settings, client)
})
const hasSiteOperations = computed(() => tools.value.some(tool =>
  tool.name === 'apply' && tool.actions.some(action => OPS_ACTIONS.includes(action))
))
function hasOperation(name, operation) {
  return tools.value.some(tool => tool.name === name && (!operation || tool.operations.some(op => op.name === operation)))
}

function description(item, operation = false) {
  if (!operation) {
    if (item.name === 'services' && !hasOperation('services', 'list')) return t('mcpCenter.catalog.operations.logs')
    if (item.name === 'services' && !hasOperation('services', 'logs')) return t('mcpCenter.catalog.serviceRead')
    if (item.name === 'notifications' && !hasOperation('notifications', 'bots')) return t('mcpCenter.catalog.operations.alerts')
    if (item.name === 'diagnose' && !hasOperation('diagnose', 'telegram')) return t('mcpCenter.catalog.serviceProbe')
  }
  const key = 'mcpCenter.catalog.' + (operation ? 'operations.' : 'tools.') + item.name
  const localized = t(key)
  return localized !== key ? localized : (item.description || item.name)
}

function permissionName(action, tool) {
  const label = ACTION_KEYS.includes(action) ? t('mcpCenter.actions.' + action) : action
  return tool === 'preview' && action !== 'preview' ? t('mcpCenter.actions.preview') + ' + ' + label : label
}

const matchingTools = computed(() => {
  const needle = search.value.trim().toLowerCase()
  const matches = (...values) => values.some(value => String(value || '').toLowerCase().includes(needle))
  return tools.value.flatMap(tool => {
    if (!needle || matches(tool.name, tool.category, t('mcpCenter.catalog.categories.' + tool.category))) return [tool]
    const operations = tool.operations.filter(op =>
      matches(op.name, op.action, description(op, true), permissionName(op.action, tool.name))
    )
    if (operations.length) return [{ ...tool, operations }]
    if (matches(description(tool)) || tool.actions.some(action => matches(action, permissionName(action)))) return [tool]
    return []
  })
})

function byCategory(key) {
  return key === 'all' ? matchingTools.value : matchingTools.value.filter(tool => tool.category === key)
}

const categories = computed(() => [
  { key: 'all', icon: 'i-ph-toolbox' },
  { key: 'readonly', icon: 'i-ph-eye' },
  { key: 'diagnostics', icon: 'i-ph-pulse' },
  { key: 'mutations', icon: 'i-ph-pencil-simple', tone: 'warning' }
].map(item => ({
  ...item,
  label: t('mcpCenter.catalog.categories.' + item.key),
  count: byCategory(item.key).length
})))
const filteredTools = computed(() => byCategory(category.value))

const promptStarters = computed(() => {
  const ids = []
  if (hasOperation('ops_overview')) {
    if (hasSiteOperations.value) ids.push('managedOps')
    ids.push('inspectHealth')
    if (hasOperation('notifications', 'bots') && hasOperation('diagnose', 'telegram')) ids.push('inspectNotifications')
    if (hasOperation('services', 'logs') && hasOperation('diagnose', 'service')) ids.push('diagnoseBackend')
    if (hasOperation('preview', 'service_update') && hasOperation('apply', 'service_update')) ids.push('safeChange')
  }
  return ids.map(id => ({
    id,
    title: t('mcpCenter.catalog.prompts.' + id + '.title'),
    body: t('mcpCenter.catalog.prompts.' + id + '.body')
  }))
})
</script>

<style scoped>
.mcp-catalog {
  min-width: 0;
  scroll-margin-top: 3.75rem;
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

summary {
  cursor: pointer;
  font-weight: var(--font-medium);
  padding-block: var(--space-2);
}

summary:hover { color: var(--color-primary); }
.prompt {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: var(--space-2);
}

.prompt > button { margin-top: var(--space-1); }
.prompt p { margin: var(--space-1) 0 var(--space-3); user-select: all; }
.catalog-search {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  margin-block: var(--space-3) var(--space-2);
}
.catalog-search > * { min-width: 0; }
.catalog-search > :first-child { flex: 1; }
.catalog-client { width: 32%; }
.catalog-search > button { flex: none; }
.prompt-starters { margin-block: var(--space-3); }

p, .tool-row > span, .operation > span, small { margin: 0; color: var(--color-text-secondary); }
.empty { padding: var(--space-2) 0; }

.tool-row, .operation {
  display: grid;
  grid-template-columns: minmax(0, 10rem) minmax(0, 1fr) auto;
  align-items: baseline;
  gap: var(--space-1) var(--space-3);
  padding-block: var(--space-3);
}

.catalog-item + .catalog-item { border-top: 1px solid var(--color-border-subtle); }
summary.tool-row { list-style: none; }
summary.tool-row::-webkit-details-marker { display: none; }
.tool-row > span { font-weight: var(--font-normal); }
.tool-row > span:last-child { align-self: center; }
details[open] > .tool-row .i-ph-caret-down { transform: rotate(180deg); }
.catalog-item code { font: var(--font-medium) var(--text-sm)/1.6 var(--font-mono); }
.tool-count {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}
.operations {
  padding: var(--space-2) var(--space-3);
  margin-bottom: var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
}
.operation + .operation { border-top: 1px solid var(--color-border-subtle); }
.guide { margin-bottom: var(--space-3); }
.operation {
  grid-template-columns: minmax(0, 11rem) minmax(0, 1fr) minmax(0, 9rem);
  padding-block: var(--space-2);
}
.operation code, small { font-size: var(--text-xs); }
.operation code { user-select: all; }
small { text-align: end; }

@container mcp (max-width: 695px) {
  .tool-row, .operation {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0 var(--space-2);
  }
  .tool-row > :nth-child(2), .operation > :nth-child(2) {
    grid-column: 1 / -1;
    grid-row: 2;
    font-size: var(--text-xs);
  }
  .operation small { max-width: 8rem; }
}

@container mcp (max-width: 560px) {
  .catalog-search { flex-wrap: wrap; }
  .catalog-search > :first-child { flex: 1 1 100%; }
  .catalog-client { flex: 1; }
  .catalog-search > button { padding-inline: var(--space-1); }
}

@container mcp (max-width: 345px) {
  .operation small { max-width: 6rem; }
}
</style>
