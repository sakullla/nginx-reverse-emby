<template>
  <section data-testid="telegram-audit-panel">
    <div class="tg-audit">
      <form class="tg-audit__filters" @submit.prevent="submitSearch">
        <div class="tg-search">
          <BaseInput
            :model-value="keyword"
            size="sm"
            input-type="search"
            :aria-label="t('telegramCenter.audit.keywordLabel')"
            :placeholder="t('telegramCenter.audit.keywordPlaceholder')"
            data-testid="telegram-audit-keyword-input"
            @update:model-value="updateFilter('q', $event)"
          />
          <BaseButton
            type="submit"
            variant="ghost"
            size="sm"
            :aria-label="t('telegramCenter.audit.searchBtn')"
            :loading="loading"
            data-testid="telegram-audit-search-btn"
          >
            <span v-if="!loading" class="i-ph-magnifying-glass" aria-hidden="true"></span>
          </BaseButton>
          <BaseButton
            type="button"
            size="sm"
            variant="ghost"
            :aria-expanded="showFilters"
            data-testid="telegram-audit-filter-toggle"
            @click="showFilters = !showFilters"
          >
            <span class="i-ph-funnel" aria-hidden="true"></span>
            {{ t('telegramCenter.audit.filters') }}
          </BaseButton>
        </div>
        <div v-show="showFilters" class="tg-audit__filter-grid">
          <BaseSelect
            v-for="field in filterFields"
            :key="field.key"
            :model-value="filters[field.key] || ''"
            :options="field.options"
            size="sm"
            :aria-label="field.label"
            :data-testid="'telegram-audit-' + field.testId"
            @update:model-value="updateFilter(field.key, $event)"
          />
        </div>
        <div v-if="appliedFilters.length || keyword || filters.q" class="tg-audit__chosen">
          <div v-if="!showFilters" class="tg-audit__tags">
            <button
              v-for="filter in appliedFilters"
              :key="filter.key"
              type="button"
              :aria-label="t('telegramCenter.audit.clearFilter', { label: filter.label })"
              :data-testid="'telegram-clear-' + filter.key"
              @click="updateFilter(filter.key, '')"
            >
              {{ filter.label }}
              <span class="i-ph-x" aria-hidden="true"></span>
            </button>
          </div>
          <BaseButton type="button" size="sm" variant="ghost" data-testid="telegram-audit-reset" @click="$emit('reset')">
            {{ t('telegramCenter.audit.resetBtn') }}
          </BaseButton>
        </div>
      </form>

      <BaseCallout v-if="error" tone="danger" compact live>
        {{ error }}
        <BaseButton size="sm" variant="ghost" :loading="loading" data-testid="telegram-audit-retry" @click="$emit('retry')">{{ t('common.retry') }}</BaseButton>
      </BaseCallout>

      <div v-if="!error && (!loading || events.length)" class="tg-audit__bar">
        <span class="tg-audit__summary">
          {{ t('telegramCenter.audit.totalResults', { total }) }} · {{ panelTimeZone }}
          <span v-if="totalPages > 1"> · {{ t('telegramCenter.audit.pageInfo', { page, totalPages }) }}</span>
        </span>
        <div v-if="totalPages > 1" class="tg-audit__pager">
          <BaseButton
            size="sm"
            variant="ghost"
            :disabled="page <= 1 || loading"
            data-testid="telegram-audit-prev"
            @click="$emit('page', page - 1)"
          >
            {{ t('telegramCenter.audit.prev') }}
          </BaseButton>
          <BaseButton
            size="sm"
            variant="ghost"
            :disabled="page >= totalPages || loading"
            data-testid="telegram-audit-next"
            @click="$emit('page', page + 1)"
          >
            {{ t('telegramCenter.audit.next') }}
          </BaseButton>
        </div>
      </div>

      <SkeletonList v-if="loading && !events.length" :count="3" />
      <div v-else-if="!error && events.length" class="tg-audit__list" :aria-busy="loading">
        <details
          v-for="item in events"
          :key="item.id || `${item.created_at}-${item.action}-${item.target_id}`"
          class="tg-audit__row"
          data-testid="telegram-audit-row"
        >
          <summary>
            <strong>{{ auditEventTitle(item, t) }}</strong>
            <span class="tg-audit__row-meta">{{ auditContext(item) }}</span>
            <span class="tg-audit__result" :data-tone="auditResultTone(item.result)">
              <template v-if="item.action !== 'telegram.bot.confirm_cancelled' || auditResultTone(item.result) !== 'success'">
                {{ auditResultLabel(item.result, t) }}
              </template>
            </span>
            <time :datetime="item.created_at">{{ formatTelegramDateTime(item.created_at) }}</time>
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <div class="tg-audit__details">
            <code>{{ telegramDiagnostic([item.action, item.actor_id, item.error_class].filter(Boolean).join(' · ')) }}</code>
            <span v-if="item.metadata">{{ summarizeAuditMetadata(item.metadata) }}</span>
          </div>
        </details>
      </div>
      <p v-else-if="!error" class="tg-audit__empty" role="status">{{ t('telegramCenter.audit.empty') }}</p>
    </div>
  </section>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { panelTimeZone } from '../../utils/panelDateTime'
import { TELEGRAM_AUDIT_ACTIONS } from '../../api/telegram'
import {
  BaseButton,
  BaseCallout,
  BaseInput,
  BaseSelect,
  SkeletonList
} from '../base'
import { useI18n } from '../../i18n'
import {
  AUDIT_TIME_PRESETS,
  auditActionLabel,
  auditEventTitle,
  auditResultLabel,
  auditResultTone,
  formatTelegramDateTime,
  summarizeAuditMetadata,
  telegramDiagnostic
} from './telegramModel'

const props = defineProps({
  bots: { type: Array, default: () => [] },
  events: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  page: { type: Number, default: 1 },
  totalPages: { type: Number, default: 1 },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  filters: { type: Object, required: true }
})

const emit = defineEmits(['search', 'page', 'reset', 'retry'])

const { t } = useI18n()
// Only a submitted keyword participates in paging and retries.
const keyword = ref(props.filters.q || '')
watch(() => props.filters, filters => { keyword.value = filters.q || '' })

const botMap = computed(() => {
  const map = new Map()
  for (const bot of props.bots || []) {
    if (bot?.id) map.set(bot.id, bot)
  }
  return map
})

function auditContext(item) {
  const nodeTarget = item.target_kind === 'agent' || item.target_kind === 'node'
  const bot = nodeTarget ? '' : botMap.value.get(item.target_id)?.name || item.target_id
  const nodeId = nodeTarget ? item.target_id : item.metadata?.agent_id
  const name = String(item.agent_name || item.metadata?.agent_name || '').trim()
  return [bot, name !== nodeId ? name : ''].filter(Boolean).join(' · ')
}

const botOptions = computed(() => [
  { value: '', label: t('telegramCenter.audit.allBots') },
  ...(props.bots || []).map((bot) => ({
    value: bot.id,
    label: bot.bot_username ? `${bot.name} (@${bot.bot_username})` : bot.name
  }))
])

const actionOptions = computed(() => [
  { value: '', label: t('telegramCenter.audit.allActions') },
  ...TELEGRAM_AUDIT_ACTIONS.map((action) => ({
    value: action,
    label: auditActionLabel(action, t)
  }))
])

const resultOptions = computed(() => [
  { value: '', label: t('telegramCenter.audit.allResults') },
  { value: 'succeeded', label: t('telegramCenter.audit.results.succeeded') },
  { value: 'denied', label: t('telegramCenter.audit.results.denied') },
  { value: 'failed', label: t('telegramCenter.audit.results.failed') }
])

const timePresetOptions = computed(() =>
  AUDIT_TIME_PRESETS.map((preset) => ({
    value: preset.value,
    label: t(`telegramCenter.audit.${preset.key}`)
  }))
)

const showFilters = ref(false)
const filterFields = computed(() => [
  { key: 'bot_id', options: botOptions.value, label: t('telegramCenter.audit.botLabel'), testId: 'bot-select' },
  { key: 'action', options: actionOptions.value, label: t('telegramCenter.audit.actionLabel'), testId: 'action-select' },
  { key: 'result', options: resultOptions.value, label: t('telegramCenter.audit.resultLabel'), testId: 'result-select' },
  { key: 'timeRange', options: timePresetOptions.value, label: t('telegramCenter.audit.timeRangeLabel'), testId: 'time-presets' }
])
const appliedFilters = computed(() => filterFields.value
  .filter(({ key }) => props.filters[key])
  .map(({ key, options }) => ({
    key,
    label: options.find(option => option.value === props.filters[key])?.label || props.filters[key]
  }))
)

function updateFilter(key, value) {
  if (key === 'q') {
    keyword.value = value
    if (!value && props.filters.q) submitSearch()
    return
  }
  emit('search', { ...props.filters, q: keyword.value.trim(), [key]: value })
}

function submitSearch() {
  emit('search', { ...props.filters, q: keyword.value.trim() })
}
</script>

<style scoped>
.tg-audit,
.tg-audit__filters {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
}

.tg-search {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  align-items: center;
  gap: var(--space-2);
}

.tg-audit__filter-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.tg-audit__bar,
.tg-audit__row-meta,
.tg-audit__empty,
.tg-audit__row,
.tg-audit__chosen {
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.tg-audit__bar,
.tg-audit__chosen,
.tg-audit__pager {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  flex-wrap: wrap;
}

.tg-audit__bar,
.tg-audit__chosen { justify-content: space-between; }
.tg-audit__tags { display: flex; flex-wrap: wrap; gap: var(--space-1); min-width: 0; }
.tg-audit__tags button {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1) var(--space-2);
  border: none;
  border-radius: var(--radius-md);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
}
.tg-audit__tags button:hover { box-shadow: inset 0 0 0 1px currentColor; }
.tg-audit__tags button span { flex-shrink: 0; }
.tg-audit__list[aria-busy="true"] { opacity: 0.6; }
.tg-audit__details {
  background: var(--color-bg-subtle);
  padding: var(--space-3);
  border-radius: var(--radius-md);
}
.tg-audit__row summary {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) 7em 13em auto;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  min-height: var(--control-height-md);
  padding-block: var(--space-2);
  list-style: none;
  cursor: pointer;
}

.tg-audit__row + .tg-audit__row { border-top: 1px solid var(--color-border-subtle); }
.tg-audit__row summary::-webkit-details-marker { display: none; }
.tg-audit__row summary > :last-child { color: var(--color-text-muted); }
.tg-audit__row[open] summary > :last-child { transform: rotate(180deg); }
.tg-audit__row[open] { padding-bottom: var(--space-3); }
.tg-audit__row code { display: block; margin-bottom: var(--space-1); }
.tg-audit__row strong { font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-text-primary); }
.tg-audit__row summary:hover strong, .tg-audit__row[open] strong { color: var(--color-primary); }
.tg-audit__row time { justify-self: end; font-variant-numeric: tabular-nums; }
[data-tone="danger"] { color: var(--color-danger-text); }
[data-tone="warning"] { color: var(--color-warning-text); }
[data-tone="success"] { color: var(--color-success-text); }

@container telegram (max-width: 705px) {
  .tg-audit__filter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .tg-audit__row summary { grid-template-columns: minmax(0, 1fr) auto auto; gap: 0 var(--space-2); }
  .tg-audit__row-meta { grid-column: 1; grid-row: 2; }
  .tg-audit__result { grid-column: 2; grid-row: 1; justify-self: end; }
  .tg-audit__row time { grid-column: 2; grid-row: 2; }
  .tg-audit__row summary > :last-child { grid-column: 3; grid-row: 1 / 3; }
}

@container telegram (max-width: 480px) {
  .tg-audit__row summary { gap: var(--space-1) var(--space-2); }
  .tg-audit__row-meta { grid-column: 1 / 4; }
  .tg-audit__row time { grid-column: 1 / 4; grid-row: 3; justify-self: start; }
  .tg-audit__row summary > :last-child { grid-row: 1; }
  .tg-search { gap: var(--space-1); }
  .tg-search > .btn { padding-inline: var(--space-2); }
}
</style>
