<template>
  <SectionCard
    :title="t('telegramCenter.audit.title')"
    :description="t('telegramCenter.audit.description')"
    data-testid="telegram-audit-panel"
  >
    <div class="tg-audit">
      <form class="tg-audit__filters" @submit.prevent="submitSearch">
        <div class="tg-audit__filter-grid">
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
            <label class="tg-audit__label">{{ t('telegramCenter.audit.keywordLabel') }}</label>
            <BaseInput
              :model-value="filters.q || ''"
              size="sm"
              :placeholder="t('telegramCenter.audit.keywordPlaceholder')"
              data-testid="telegram-audit-keyword-input"
              @update:model-value="updateFilter('q', $event)"
            />
          </div>
        </div>

        <div class="tg-audit__time-row">
          <div class="tg-audit__time-presets">
            <span class="tg-audit__label">{{ t('telegramCenter.audit.timeRangeLabel') }}</span>
            <BaseSegmented
              :model-value="filters.timeRange || ''"
              :options="timePresetOptions"
              size="sm"
              :aria-label="t('telegramCenter.audit.timeRangeLabel')"
              data-testid="telegram-audit-time-presets"
              @update:model-value="selectTimeRange"
            />
          </div>

          <div class="tg-audit__filter-actions">
            <BaseButton type="button" size="sm" variant="ghost" :disabled="loading" @click="$emit('reset')">
              {{ t('telegramCenter.audit.resetBtn') }}
            </BaseButton>
            <BaseButton
              type="button"
              size="sm"
              variant="secondary"
              :loading="loading"
              data-testid="telegram-audit-search-btn"
              @click="submitSearch"
            >
              {{ t('telegramCenter.audit.searchBtn') }}
            </BaseButton>
          </div>
        </div>
      </form>

      <BaseCallout v-if="error" tone="danger" compact live>
        {{ error }}
      </BaseCallout>

      <div class="tg-audit__bar">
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
      <div v-else-if="events.length" class="tg-audit__list">
        <article
          v-for="item in events"
          :key="item.id || `${item.created_at}-${item.action}-${item.target_id}`"
          class="tg-audit__row"
          data-testid="telegram-audit-row"
        >
          <div class="tg-audit__row-head">
            <strong class="tg-audit__action">{{ auditActionLabel(item.action, t) }}</strong>
            <code class="tg-audit__code">{{ item.action }}</code>
            <BaseBadge :tone="auditResultTone(item.result)" dot size="sm">
              {{ auditResultLabel(item.result, t) }}
            </BaseBadge>
            <BaseBadge v-if="item.error_class" tone="neutral" size="sm">
              {{ item.error_class }}
            </BaseBadge>
            <span class="tg-audit__time">{{ formatTelegramDateTime(item.created_at, locale) }}</span>
          </div>

          <div class="tg-audit__row-meta">
            <span v-if="item.target_id">{{ resolveBotName(item.target_id) }}</span>
            <span v-if="item.actor_id">· {{ item.actor_id }}</span>
            <span v-if="summarizeAuditMetadata(item.metadata)" class="tg-audit__meta-detail">
              · {{ summarizeAuditMetadata(item.metadata) }}
            </span>
          </div>
        </article>
      </div>
      <EmptyState v-else :title="t('telegramCenter.audit.empty')" description="" compact />
    </div>
  </SectionCard>
</template>

<script setup>
import { computed } from 'vue'
import { TELEGRAM_AUDIT_ACTIONS } from '../../api/telegram'
import {
  BaseBadge,
  BaseButton,
  BaseCallout,
  BaseInput,
  BaseSegmented,
  BaseSelect,
  EmptyState,
  SectionCard,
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

function resolveBotName(botId) {
  const found = botMap.value.get(botId)
  if (!found) return botId
  return found.bot_username ? `${found.name} (@${found.bot_username})` : found.name
}

function updateFilter(key, value) {
  emit('update:filters', { ...props.filters, [key]: value })
}

function selectTimeRange(rangeValue) {
  const next = { ...props.filters, timeRange: rangeValue }
  emit('update:filters', next)
  emit('search', next)
}

function submitSearch() {
  emit('search', { ...props.filters })
}
</script>

<style scoped>
.tg-audit {
  display: grid;
  gap: var(--space-3-5);
}

.tg-audit__filters {
  display: grid;
  gap: var(--space-3);
}

.tg-audit__filter-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.tg-audit__field {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.tg-audit__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.tg-audit__time-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.tg-audit__time-presets {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.tg-audit__filter-actions {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-left: auto;
}

.tg-audit__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
  flex-wrap: wrap;
}

.tg-audit__summary {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-audit__pager {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.tg-audit__list {
  display: grid;
  gap: var(--space-2);
}

.tg-audit__row {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.tg-audit__row-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
}

.tg-audit__action {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.tg-audit__code {
  font-family: var(--font-mono);
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
}

.tg-audit__time {
  margin-left: auto;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-audit__row-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  word-break: break-word;
}

.tg-audit__meta-detail {
  font-family: var(--font-mono);
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
}

@media (max-width: 900px) {
  .tg-audit__filter-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 540px) {
  .tg-audit__filter-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .tg-audit__time {
    margin-left: 0;
  }
}
</style>
