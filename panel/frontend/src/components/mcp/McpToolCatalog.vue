<template>
  <div class="mcp-catalog" data-testid="mcp-tool-catalog">
    <details class="prompt-starters">
      <summary data-testid="mcp-prompt-toggle">{{ t('mcpCenter.catalog.promptTitle') }}</summary>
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
    </details>

    <div class="catalog-search">
      <BaseInput
        v-model="search"
        input-type="search"
        :aria-label="t('mcpCenter.catalog.searchPlaceholder')"
        :placeholder="t('mcpCenter.catalog.searchPlaceholder')"
        data-testid="mcp-catalog-search"
      />
      <BaseSelect
        v-model="category"
        :options="categoryOptions"
        :aria-label="t('mcpCenter.catalog.title')"
        data-testid="mcp-catalog-category"
      />
    </div>

    <p v-if="!filteredTools.length" class="empty" role="status">
      {{ t('mcpCenter.catalog.emptyTools') }}
      <BaseButton variant="ghost" size="sm" @click="reset">{{ t('mcpCenter.audit.resetBtn') }}</BaseButton>
    </p>
    <p v-else-if="search || category !== 'all'" class="results" role="status">
      {{ t('mcpCenter.catalog.countBadge', { count: filteredTools.length }) }}
      <BaseButton variant="ghost" size="sm" @click="reset">{{ t('mcpCenter.audit.resetBtn') }}</BaseButton>
    </p>
    <article
      v-for="tool in filteredTools"
      :key="tool.name"
      class="catalog-item"
      :data-testid="'mcp-tool-' + tool.name"
    >
      <div class="tool-heading">
        <code>{{ tool.name }}</code>
        <span :class="{ danger: tool.write, warning: !tool.write && tool.network }">{{ riskLabel(tool) }}</span>
      </div>
      <p>{{ toolDescription(tool) }}</p>
      <small>{{ t('mcpCenter.catalog.permissionLabel') }} · {{ tool.action }}</small>
    </article>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton, BaseInput, BaseSelect } from '../base'
import CopyButton from '../common/CopyButton.vue'
import { useI18n } from '../../i18n'
import { PROMPT_STARTER_IDS } from '../settings/mcpModel'

const props = defineProps({ tools: { type: Array, default: () => [] } })
const { t } = useI18n()
const category = ref('all')
const search = ref('')
const categoryOptions = computed(() => ['all', 'readonly', 'diagnostics', 'mutations'].map(key => ({
  value: key,
  label: t('mcpCenter.catalog.categories.' + key)
})))

function toolDescription(tool) {
  const key = 'mcpCenter.catalog.tools.' + tool.name
  const localized = t(key)
  return localized !== key ? localized : (tool.description || tool.name)
}

function riskLabel(tool) {
  if (tool.write) return t('mcpCenter.catalog.risk.write')
  if (tool.network) return t('mcpCenter.catalog.risk.network')
  return t('mcpCenter.catalog.risk.readonly')
}

function reset() {
  search.value = ''
  category.value = 'all'
}

const filteredTools = computed(() => {
  const needle = search.value.trim().toLowerCase()
  return props.tools.filter(tool => {
    if (category.value !== 'all' && tool.category !== category.value) return false
    if (!needle) return true
    return [tool.name, tool.action, toolDescription(tool), riskLabel(tool)]
      .some(value => String(value || '').toLowerCase().includes(needle))
  })
})

const promptStarters = computed(() => PROMPT_STARTER_IDS.map(id => ({
  id,
  title: t('mcpCenter.catalog.prompts.' + id + '.title'),
  body: t('mcpCenter.catalog.prompts.' + id + '.body')
})))
</script>

<style scoped>
.mcp-catalog {
  min-width: 0;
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
  padding-inline-start: var(--space-4);
}

.prompt > button { margin-top: var(--space-1); }
.prompt p { margin: var(--space-1) 0 var(--space-3); user-select: all; }
.catalog-search {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(9rem, 23%);
  gap: var(--space-2);
  margin-block: var(--space-3);
}

.catalog-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  padding: var(--space-3) 0;
}

.catalog-item + .catalog-item { border-top: 1px solid var(--color-border-subtle); }
.tool-heading {
  grid-column: 1 / -1;
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  align-items: baseline;
  justify-content: space-between;
}

.tool-heading code {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  user-select: all;
}

p, small, .tool-heading span { margin: 0; color: var(--color-text-secondary); }
small, .tool-heading span { font-size: var(--text-xs); }
.tool-heading span.warning { color: var(--color-warning-text); }
.tool-heading span.danger { color: var(--color-danger-text); }
.empty, .results { padding: var(--space-2) 0; }
@container mcp (max-width: 560px) {
  .catalog-item { grid-template-columns: minmax(0, 1fr); }
  .catalog-search { grid-template-columns: minmax(0, 1fr) 7rem; }
  .catalog-search > * { min-width: 0; }
}

@container mcp (max-width: 345px) {
  .catalog-search { grid-template-columns: minmax(0, 1fr); }
}
</style>
