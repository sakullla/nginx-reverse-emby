<template>
  <section data-testid="telegram-audit-panel">
    <div class="tg-audit">
      <form class="tg-audit__filters" @submit.prevent="submitSearch">
        <div class="tg-search">
          <BaseInput
            :model-value="filters.q || ''"
            size="sm"
            input-type="search"
            :aria-label="t('telegramCenter.audit.keywordLabel')"
            :placeholder="t('telegramCenter.audit.keywordPlaceholder')"
            data-testid="telegram-audit-keyword-input"
            @update:model-value="updateFilter('q', $event)"
          />
          <BaseButton
            type="submit"
            variant="secondary"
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
            <span v-if="filterCount">({{ filterCount }})</span>
          </BaseButton>
        </div>
        <div v-show="showFilters" class="tg-audit__filter-grid">
          <div class="tg-audit__field">
            <label class="tg-audit__label">{{ t('telegramCenter.audit.botLabel') }}</label>
            <BaseSelect
              :model-value="filters.bot_id || ''"
              :options="botOptions"
              size="sm"
              :aria-label="t('telegramCenter.audit.botLabel')"
              data-testid="telegram-audit-bot-select"
              @update:model-value="updateFilter('bot_id', $event)"
            />
          </div>

          <div class="tg-audit__field">
            <label class="tg-audit__label">{{ t('telegramCenter.audit.actionLabel') }}</label>
            <BaseSelect
              :model-value="filters.action || ''"
              :options="actionOptions"
              size="sm"
              :aria-label="t('telegramCenter.audit.actionLabel')"
              data-testid="telegram-audit-action-select"
              @update:model-value="updateFilter('action', $event)"
            />
          </div>

          <div class="tg-audit__field">
            <label class="tg-audit__label">{{ t('telegramCenter.audit.resultLabel') }}</label>
            <BaseSelect
              :model-value="filters.result || ''"
              :options="resultOptions"
              size="sm"
              :aria-label="t('telegramCenter.audit.resultLabel')"
              data-testid="telegram-audit-result-select"
              @update:model-value="updateFilter('result', $event)"
            />
          </div>

          <div class="tg-audit__field">
            <label class="tg-audit__label">{{ t('telegramCenter.audit.timeRangeLabel') }}</label>
            <BaseSelect
              :model-value="filters.timeRange || ''"
              :options="timePresetOptions"
              size="sm"
              :aria-label="t('telegramCenter.audit.timeRangeLabel')"
              data-testid="telegram-audit-time-presets"
              @update:model-value="updateFilter('timeRange', $event)"
            />
          </div>
        </div>
        <div v-if="filterCount || filters.q" class="tg-audit__chosen">
          <span>{{ appliedLabels.join(' · ') }}</span>
          <BaseButton type="button" size="sm" variant="ghost" @click="$emit('reset')">
            {{ t('telegramCenter.audit.resetBtn') }}
          </BaseButton>
        </div>
      </form>

      <BaseCallout v-if="error" tone="danger" compact live>
        {{ error }}
        <BaseButton size="sm" variant="ghost" :loading="loading" @click="submitSearch">{{ t('common.retry') }}</BaseButton>
      </BaseCallout>

      <div v-if="totalPages > 1 && !error" class="tg-audit__bar">
        <span class="tg-audit__summary">
          {{ t('telegramCenter.audit.totalResults', { total }) }} · {{ t('telegramCenter.audit.pageInfo', { page, totalPages }) }}
        </span>
        <div class="tg-audit__pager">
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
      <div v-else-if="!error && events.length" class="tg-audit__list">
        <details
          v-for="item in events"
          :key="item.id || `${item.created_at}-${item.action}-${item.target_id}`"
          class="tg-audit__row"
          data-testid="telegram-audit-row"
        >
          <summary>
            <span class="tg-audit__row-head">
              <strong>{{ auditActionLabel(item.action, t) }}</strong>
              <span :data-tone="auditResultTone(item.result)">{{ auditResultLabel(item.result, t) }}</span>
              <time>{{ formatTelegramDateTime(item.created_at, locale) }}</time>
            </span>
            <span class="tg-audit__row-meta">
              {{ [botMap.get(item.target_id)?.name || item.target_id, item.actor_id, item.error_class].filter(Boolean).join(' · ') }}
            </span>
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <code>{{ item.action }}</code>
          <span v-if="item.metadata">{{ summarizeAuditMetadata(item.metadata) }}</span>
        </details>
      </div>
      <p v-else-if="!error" class="tg-audit__empty" role="status">{{ t('telegramCenter.audit.empty') }}</p>
    </div>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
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
  auditResultLabel,
  auditResultTone,
  formatTelegramDateTime,
  summarizeAuditMetadata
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

const emit = defineEmits(['update:filters', 'search', 'page', 'reset'])

const { locale, t } = useI18n()

const botMap = computed(() => {
  const map = new Map()
  for (const bot of props.bots || []) {
    if (bot?.id) map.set(bot.id, bot)
  }
  return map
})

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
const appliedLabels = computed(() => [
  ['bot_id', botOptions.value],
  ['action', actionOptions.value],
  ['result', resultOptions.value],
  ['timeRange', timePresetOptions.value]
].filter(([key]) => props.filters[key]).map(([key, options]) =>
  options.find(option => option.value === props.filters[key])?.label || props.filters[key]
))
const filterCount = computed(() => appliedLabels.value.length)

function updateFilter(key, value) {
  const next = { ...props.filters, [key]: value }
  emit('update:filters', next)
  if (key !== 'q' || !value) emit('search', next)
}

function submitSearch() {
  emit('search', { ...props.filters })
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

.tg-audit__field { display: grid; gap: var(--space-1); min-width: 0; }
.tg-audit__label,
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
.tg-audit__pager,
.tg-audit__row-head {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  flex-wrap: wrap;
}

.tg-audit__bar,
.tg-audit__chosen { justify-content: space-between; }
.tg-audit__row { border-top: 1px solid var(--color-border-subtle); }
.tg-audit__row summary {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  padding: var(--space-3) 0;
  list-style: none;
  cursor: pointer;
}

.tg-audit__row summary::-webkit-details-marker { display: none; }
.tg-audit__row summary > :last-child { grid-column: 2; grid-row: 1 / 3; }
.tg-audit__row[open] summary > :last-child { transform: rotate(180deg); }
.tg-audit__row[open] { padding-bottom: var(--space-3); }
.tg-audit__row code { display: block; }
.tg-audit__row-head strong { font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-text-primary); }
.tg-audit__row summary:hover strong { color: var(--color-primary); }
.tg-audit__row-head time { margin-inline-start: auto; }
[data-tone="danger"] { color: var(--color-danger-text); }
[data-tone="warning"] { color: var(--color-warning-text); }
[data-tone="success"] { color: var(--color-success-text); }

@container telegram (max-width: 655px) {
  .tg-audit__filter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@container telegram (max-width: 395px) {
  .tg-audit__row-head time { flex-basis: 100%; }
  .tg-search { gap: var(--space-1); }
  .tg-search > .btn { padding-inline: var(--space-2); }
}
</style>
