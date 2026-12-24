<template>
  <SectionCard
    :title="t('mcpCenter.catalog.title')"
    :description="t('mcpCenter.catalog.description')"
    data-testid="mcp-tool-catalog"
  >
    <template #actions>
      <BaseBadge tone="primary" size="md">{{ t('mcpCenter.catalog.countBadge', { count: tools.length }) }}</BaseBadge>
    </template>

    <div class="mcp-catalog">
      <div class="mcp-catalog__toolbar">
        <BaseSegmented
          v-model="category"
          :options="categoryOptions"
          size="sm"
          :aria-label="t('mcpCenter.catalog.title')"
        />
        <div class="mcp-catalog__search">
          <BaseInput
            v-model="search"
            input-type="search"
            size="sm"
            :placeholder="t('mcpCenter.catalog.searchPlaceholder')"
            data-testid="mcp-catalog-search"
          />
        </div>
      </div>

      <div v-if="filteredTools.length" class="mcp-catalog__grid">
        <article
          v-for="tool in filteredTools"
          :key="tool.name"
          class="mcp-catalog__item"
          :data-testid="'mcp-tool-' + tool.name"
        >
          <div class="mcp-catalog__item-head">
            <code class="mcp-catalog__tool-name">{{ tool.name }}</code>
            <BaseBadge :tone="riskTone(tool)" size="sm">{{ riskLabel(tool) }}</BaseBadge>
          </div>
          <p class="mcp-catalog__tool-desc">{{ toolDescription(tool) }}</p>
          <div class="mcp-catalog__item-foot">
            <span class="mcp-catalog__perm-label">{{ t('mcpCenter.catalog.permissionLabel') }}</span>
            <BaseBadge tone="neutral" mono size="sm">{{ tool.action }}</BaseBadge>
          </div>
        </article>
      </div>
      <EmptyState v-else :title="t('mcpCenter.catalog.emptyTools')" compact />

      <div class="mcp-catalog__prompts">
        <div class="mcp-catalog__prompts-head">
          <h3 class="mcp-catalog__prompts-title">{{ t('mcpCenter.catalog.promptTitle') }}</h3>
          <p class="mcp-catalog__prompts-desc">{{ t('mcpCenter.catalog.promptDesc') }}</p>
        </div>
        <div class="mcp-catalog__prompt-grid">
          <article
            v-for="prompt in promptStarters"
            :key="prompt.id"
            class="mcp-catalog__prompt-card"
            :data-testid="'mcp-prompt-' + prompt.id"
          >
            <div class="mcp-catalog__prompt-head">
              <strong class="mcp-catalog__prompt-name">{{ prompt.title }}</strong>
              <BaseButton
                size="sm"
                variant="secondary"
                :data-testid="'mcp-prompt-copy-' + prompt.id"
                @click="copyPrompt(prompt)"
              >
                {{ copiedPromptId === prompt.id ? t('mcpCenter.catalog.copiedPrompt') : t('mcpCenter.catalog.copyPrompt') }}
              </BaseButton>
            </div>
            <p v-if="failedPromptId === prompt.id" role="alert">{{ t('mcpCenter.copyError') }}</p>
            <p class="mcp-catalog__prompt-summary">{{ prompt.desc }}</p>
            <blockquote class="mcp-catalog__prompt-body">{{ prompt.body }}</blockquote>
          </article>
        </div>
      </div>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { BaseBadge, BaseButton, BaseInput, BaseSegmented, EmptyState, SectionCard } from '../base'
import { useI18n } from '../../i18n'
import { copyText } from '../../utils/clipboard.js'
import { PROMPT_STARTER_IDS } from '../settings/mcpModel'

const props = defineProps({
  tools: { type: Array, default: () => [] }
})

const { t } = useI18n()
const category = ref('all')
const search = ref('')
const copiedPromptId = ref('')
const failedPromptId = ref('')
let resetTimer = null

const counts = computed(() => {
  const stats = { all: props.tools.length, readonly: 0, diagnostics: 0, mutations: 0 }
  for (const tool of props.tools) {
    if (stats[tool.category] !== undefined) stats[tool.category] += 1
  }
  return stats
})

const categoryOptions = computed(() => [
  { value: 'all', label: t('mcpCenter.catalog.categories.all'), count: counts.value.all },
  { value: 'readonly', label: t('mcpCenter.catalog.categories.readonly'), count: counts.value.readonly },
  { value: 'diagnostics', label: t('mcpCenter.catalog.categories.diagnostics'), count: counts.value.diagnostics },
  { value: 'mutations', label: t('mcpCenter.catalog.categories.mutations'), count: counts.value.mutations }
])

function toolDescription(tool) {
  const key = `mcpCenter.catalog.tools.${tool.name}`
  const localized = t(key)
  return localized !== key ? localized : (tool.description || tool.name)
}

function riskTone(tool) {
  if (tool.write) return 'danger'
  if (tool.network) return 'warning'
  return 'success'
}

function riskLabel(tool) {
  if (tool.write) return t('mcpCenter.catalog.risk.write')
  if (tool.network) return t('mcpCenter.catalog.risk.network')
  return t('mcpCenter.catalog.risk.readonly')
}

const filteredTools = computed(() => {
  const needle = search.value.trim().toLowerCase()
  return props.tools.filter((tool) => {
    if (category.value !== 'all' && tool.category !== category.value) return false
    if (!needle) return true
    const haystack = `${tool.name} ${tool.action} ${toolDescription(tool)}`.toLowerCase()
    return haystack.includes(needle)
  })
})

const promptStarters = computed(() =>
  PROMPT_STARTER_IDS.map((id) => ({
    id,
    title: t(`mcpCenter.catalog.prompts.${id}.title`),
    desc: t(`mcpCenter.catalog.prompts.${id}.desc`),
    body: t(`mcpCenter.catalog.prompts.${id}.body`)
  }))
)

async function copyPrompt(prompt) {
  const result = await copyText(prompt.body).catch(() => null)
  failedPromptId.value = result?.ok ? '' : prompt.id
  copiedPromptId.value = ''
  if (result?.ok) {
    copiedPromptId.value = prompt.id
    clearTimeout(resetTimer)
    resetTimer = setTimeout(() => { copiedPromptId.value = '' }, 1600)
  }
}

onBeforeUnmount(() => clearTimeout(resetTimer))
</script>

<style scoped>
.mcp-catalog {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.mcp-catalog__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.mcp-catalog__toolbar :deep(.base-segmented) {
  flex-wrap: wrap;
  overflow-x: visible;
}

.mcp-catalog__search {
  flex: 1 1 200px;
  max-width: 300px;
  min-width: 0;
}

.mcp-catalog__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr));
  gap: var(--space-2-5);
  min-width: 0;
}

.mcp-catalog__item {
  display: grid;
  align-content: start;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid transparent;
  transition: border-color var(--duration-fast) var(--ease-default);
  min-width: 0;
}

.mcp-catalog__item:hover {
  border-color: var(--color-border-default);
}

.mcp-catalog__item-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-catalog__tool-name {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.mcp-catalog__tool-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.mcp-catalog__item-foot {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-top: auto;
}

.mcp-catalog__perm-label {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.mcp-catalog__prompts {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.mcp-catalog__prompts-head {
  display: grid;
  gap: var(--space-1);
}

.mcp-catalog__prompts-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-catalog__prompts-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.mcp-catalog__prompt-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.mcp-catalog__prompt-card {
  display: grid;
  align-content: start;
  gap: var(--space-2);
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.mcp-catalog__prompt-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.mcp-catalog__prompt-name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.mcp-catalog__prompt-summary {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.mcp-catalog__prompt-body {
  margin: 0;
  padding: var(--space-2-5) var(--space-3);
  border-left: 2px solid var(--color-primary);
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  line-height: 1.55;
  overflow-wrap: anywhere;
}

@media (max-width: 720px) {
  .mcp-catalog__prompt-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .mcp-catalog__toolbar :deep(.base-segmented) {
    display: flex;
    width: 100%;
  }

  .mcp-catalog__toolbar :deep(.base-segmented__item) {
    flex: 1 1 auto;
  }

  .mcp-catalog__search {
    max-width: none;
    flex-basis: 100%;
  }
}
</style>
