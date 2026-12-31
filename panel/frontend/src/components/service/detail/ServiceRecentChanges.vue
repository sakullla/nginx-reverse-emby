<template>
  <SectionCard :title="t('serviceCenter.overview.recentTitle')" heading-tag="h3" class="recent" data-testid="overview-recent-changes">
    <template v-if="entries.length" #actions>
      <BaseButton variant="ghost" size="sm" data-testid="overview-history-link" @click="$emit('open-history')">
        {{ t('serviceCenter.overview.recentAll') }}
      </BaseButton>
    </template>

    <BaseCallout v-if="query.isError.value" tone="warning" compact inline-actions data-testid="overview-history-error">
      {{ errorText }}
      <template v-if="!forbidden" #actions>
        <BaseButton size="sm" variant="secondary" :loading="query.isFetching.value" data-testid="overview-history-retry" @click="query.refetch()">
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>
    <SkeletonList v-else-if="query.isLoading.value" :rows="3" />
    <p v-else-if="!entries.length" class="recent__empty">{{ t('serviceCenter.overview.recentEmpty') }}</p>
    <ol v-else class="recent__list">
      <li v-for="entry in entries" :key="entry.version" class="recent__item" data-testid="overview-recent-change">
        <time :datetime="entry.created_at">{{ formatServiceTimestamp(entry.created_at, locale) }}</time>
        <span class="recent__what">
          <strong>{{ historyActionLabel(entry.action, t, isEnglish) }}</strong>
          <span v-if="entry.changed_fields?.length" class="recent__fields">{{ fieldsText(entry) }}</span>
        </span>
        <span class="recent__status" :data-tone="historyStatusTone(entry.status)">
          <StatusMark :tone="historyStatusTone(entry.status)" />
          {{ historyStatusLabel(entry.status, t) }}
        </span>
        <span class="recent__actor">{{ entry.actor || historySourceLabel(entry.source, t) }}</span>
      </li>
    </ol>
  </SectionCard>
</template>

<script setup>
// The latest changes of a service. Loaded on its own: a failure stays in this
// block and never holds back the rest of the overview.
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { fetchServiceHistory } from '../../../api'
import { useI18n } from '../../../i18n'
import { BaseButton, BaseCallout, SectionCard, SkeletonList, StatusMark } from '../../base'
import { formatServiceTimestamp } from '../list/servicePresenter.js'
import {
  historyActionLabel,
  historyFieldLabel,
  historySourceLabel,
  historyStatusLabel,
  historyStatusTone
} from './historyPresenter.js'

const LIMIT = 3
const MAX_FIELDS = 3

const props = defineProps({ service: { type: Object, required: true } })
defineEmits(['open-history'])
const { t, locale, isEnglish } = useI18n()

const query = useQuery({
  // A new version or status means a new or updated record.
  queryKey: computed(() => ['service-history', String(props.service.id), props.service.version || props.service.revision || '', props.service.status || '']),
  queryFn: () => fetchServiceHistory(props.service.id),
  retry: false,
  staleTime: 30_000
})
const entries = computed(() => (query.data.value?.items || []).slice(0, LIMIT))
const forbidden = computed(() => query.error.value?.status === 403)
const errorText = computed(() => t(forbidden.value ? 'serviceCenter.overview.recentForbidden' : 'serviceCenter.history.loadError'))

function fieldsText({ changed_fields: fields }) {
  const names = fields.slice(0, MAX_FIELDS).map(field => historyFieldLabel(field, t)).join(isEnglish.value ? ', ' : '、')
  return fields.length > MAX_FIELDS ? `${names} +${fields.length - MAX_FIELDS}` : names
}
</script>

<style scoped>
.recent {
  container: recent / inline-size;
  align-content: start;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
}
.recent :deep(.section-block__header) { align-items: center; }
.recent :deep(.section-block__actions) { margin-block: calc(-1 * var(--space-1-5)); margin-inline-end: calc(-1 * var(--space-2-5)); }
.recent__empty { margin: 0; color: var(--color-text-tertiary); }
.recent__list { margin: calc(-1 * var(--space-2)) 0; padding: 0; list-style: none; }

.recent__item {
  display: grid;
  grid-template-columns: 9.5rem minmax(0, 1fr) auto minmax(3rem, auto);
  align-items: baseline;
  gap: var(--space-1) var(--space-3);
  padding-block: var(--space-2-5);
}
.recent__item + .recent__item { border-top: 1px solid var(--color-border-subtle); }
.recent__item time,
.recent__actor { color: var(--color-text-tertiary); font-size: var(--text-xs); overflow-wrap: break-word; word-break: normal; }
.recent__actor { text-align: end; }
.recent__what { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--space-2); min-width: 0; overflow-wrap: break-word; word-break: normal; }
.recent__what strong { font-weight: var(--font-medium); color: var(--color-text-primary); }
.recent__fields { color: var(--color-text-secondary); }

.recent__status {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  white-space: nowrap;
}
.recent__status :deep(.status-mark) { --status-mark-size: 0.625rem; }
.recent__status[data-tone="danger"] { color: var(--color-danger-text); }
.recent__status[data-tone="warning"] { color: var(--color-warning-text); }

@container recent (max-width: 34rem) {
  .recent__item { grid-template-columns: minmax(0, 1fr) auto; }
  .recent__what { grid-area: 1 / 1; }
  .recent__status { grid-area: 1 / 2; }
  .recent__item time { grid-area: 2 / 1; }
  .recent__actor { grid-area: 2 / 2; }
}
</style>
