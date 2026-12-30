<template>
  <div class="audit-panel">
    <FilterToolbar
      :search="query"
      :search-label="t('infra.pki.auditSearch')"
      :search-placeholder="t('infra.pki.auditSearch')"
      :chips="chips"
      compact
      @update:search="$emit('update:query', $event)"
      @remove-chip="update({ key: $event, value: '' })"
      @clear-all="clearFilters"
    >
      <template #filters>
        <InfraFilterFields :fields="fields" :values="filters" @update="update" />
      </template>
    </FilterToolbar>

    <div v-if="!filters.result && (matchingCount || failedOnly)" class="audit-panel__results">
      <span role="status">{{ t('ui.pagination.count', { count: total }) }}</span>
      <button
        type="button"
        :aria-pressed="failedOnly"
        :title="t('infra.pki.auditOnlyErrors')"
        data-test="event-failures"
        @click="emit('update:failedOnly', !failedOnly)"
      >
        <span class="i-ph-warning-circle" aria-hidden="true"></span>
        {{ t('infra.pki.auditFailures') }} · {{ failedCount }}
      </button>
    </div>

    <ErrorState
      v-if="error"
      :title="t('infra.pki.auditLoadFailed')"
      :message="error"
      compact
      @retry="$emit('search')"
    />
    <SkeletonList v-if="loading && !events.length" variant="rows" :count="3" :label="t('infra.pki.loadingLabel')" />

    <ul v-if="events.length" class="audit-list" :aria-label="t('infra.pki.auditSectionAria')" :aria-busy="loading">
      <li v-for="event in events" :key="event.id" data-test="event-row">
        <details>
          <summary>
            <span class="audit-row__event">
              <strong>{{ eventTypeLabel(event.type) }}</strong>
              <PkiStatusBadge :status="event.result" :label="eventResultLabel(event.result)" />
            </span>
            <span class="audit-row__object">{{ event.object_label || event.object_type_label || '—' }}</span>
            <span class="audit-row__source">{{ sourceLabel(event.source) }}<template v-if="event.operator_id"> · {{ event.operator_id }}</template></span>
            <time class="audit-row__time" :datetime="event.occurred_at">{{ formatDate(event.occurred_at) }}</time>
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <dl>
            <template v-if="event.reason">
              <dt>{{ t('infra.pki.actionDialogReasonLabel') }}</dt>
              <dd>{{ reasonLabel(event.reason) }}</dd>
            </template>
            <template v-if="event.object_id">
              <dt>{{ event.object_type_label || t('infra.pki.relatedObjectFallback') }} ID</dt>
              <dd>
                <code>{{ event.object_id }}</code>
                <button v-if="event.relatedIdentity" type="button" data-test="event-open-identity" @click="emit('inspect', event.relatedIdentity)">
                  {{ t('infra.certs.details') }}
                  <span class="i-ph-arrow-right" aria-hidden="true"></span>
                </button>
              </dd>
            </template>
            <dt>{{ t('infra.pki.auditSectionTitle') }} ID</dt>
            <dd>
              <code>{{ event.id }}</code>
              <CopyButton :value="event.id" :label="t('infra.pki.copyEvent')" />
            </dd>
          </dl>
        </details>
      </li>
    </ul>

    <EmptyState
      v-else-if="!loading && !error"
      compact
      :illustration="filtered ? 'search' : 'logs'"
      :title="t(filtered ? 'infra.pki.auditEmpty' : 'infra.pki.auditNone')"
      description=""
    >
      <template v-if="filtered" #action>
        <BaseButton variant="secondary" @click="reset">{{ t('infra.common.clearFilters') }}</BaseButton>
      </template>
    </EmptyState>

    <ListPagination
      v-if="total > pageSize"
      data-test="event-pagination"
      :page="page"
      :page-size="pageSize"
      :total="total"
      @update:page="$emit('update:page', $event)"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import CopyButton from '../common/CopyButton.vue'
import BaseButton from '../base/BaseButton.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import SkeletonList from '../base/SkeletonList.vue'
import ListPagination from '../common/ListPagination.vue'
import InfraFilterFields from '../certs/InfraFilterFields.vue'
import { buildFilterChips, filterPunctuation } from '../certs/infraFilters'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  failedOnly: Boolean,
  failedCount: { type: Number, default: 0 },
  matchingCount: { type: Number, default: 0 },
  events: { type: Array, default: () => [] },
  identities: { type: Array, default: () => [] },
  filters: { type: Object, required: true },
  query: { type: String, default: '' },
  choices: { type: Object, required: true },
  loading: Boolean,
  error: { type: String, default: '' },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 5 },
  total: { type: Number, default: 0 },
  formatDate: { type: Function, required: true },
  eventTypeLabel: { type: Function, required: true },
  eventResultLabel: { type: Function, required: true },
  sourceLabel: { type: Function, required: true },
  reasonLabel: { type: Function, required: true }
})

const emit = defineEmits(['search', 'inspect', 'update:failedOnly', 'update:query', 'update:page', 'update:filters'])
const { locale, t } = useI18n()

function options(key, label) {
  const values = new Set([...props.choices[key], props.filters[key]])
  return [...values].filter(Boolean).map(value => ({ value, label: label(value) }))
}

const fields = computed(() => {
  const identities = props.identities.map(row => ({ value: row.id, label: row.ownerTitle + ' · ' + row.id }))
  const all = { label: t('infra.common.all'), value: '' }
  return [
    { key: 'identity_id', label: t('infra.pki.auditFilterIdentity'), options: [all, ...identities] },
    { key: 'type', label: t('infra.pki.auditFilterType'), options: [all, ...options('type', props.eventTypeLabel)] },
    { key: 'source', label: t('infra.pki.auditFilterSource'), options: [all, ...options('source', props.sourceLabel)] },
    { key: 'result', label: t('infra.pki.auditFilterResult'), options: [all, ...options('result', props.eventResultLabel)] }
  ]
})

const chips = computed(() => buildFilterChips(fields.value, props.filters, filterPunctuation(locale.value)))
const filtered = computed(() => Boolean(props.failedOnly || props.query.trim() || chips.value.length))

function update({ key, value }) {
  emit('update:filters', { ...props.filters, [key]: value })
}

function clearFilters() {
  emit('update:failedOnly', false)
  if (chips.value.length) emit('update:filters', { type: '', identity_id: '', source: '', result: '' })
}

function reset() {
  emit('update:query', '')
  clearFilters()
}
</script>

<style scoped>
.audit-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  min-width: 0;
}

.audit-panel__results {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.audit-panel__results button,
.audit-list dd button:not(.copy-button) {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  background: none;
  border: 0;
  padding: var(--space-1) var(--space-2);
  border-radius: var(--radius-control);
  color: var(--color-primary);
  font: inherit;
  cursor: pointer;
  min-height: 2rem;
}
.audit-panel__results button {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}
.audit-panel__results button span { color: var(--color-danger-text); font-size: 1rem; }
.audit-panel__results button[aria-pressed=true] { background: var(--color-danger-subtle); color: var(--color-danger-text); border-color: currentColor; }
.audit-panel__results button:hover, .audit-list dd button:hover { text-decoration: underline; text-underline-offset: 3px; }
.audit-list {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  margin: 0;
  padding: 0;
  list-style: none;
}

.audit-list li { padding-inline: var(--space-4); }
.audit-list summary:focus-visible, .audit-panel__results button:focus-visible, .audit-list dd button:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 1px;
  border-radius: var(--radius-sm);
}
.audit-list li + li { border-top: 1px solid var(--color-border-subtle); }
.audit-list summary {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1.3fr) minmax(0, 1fr) auto 1rem;
  gap: var(--space-3);
  align-items: center;
  min-height: 3.875rem;
  padding-block: var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  cursor: pointer;
  overflow-wrap: anywhere;
  list-style: none;
}

.audit-list summary:hover strong { color: var(--color-primary); }
.audit-list summary::-webkit-details-marker { display: none; }
.audit-list summary strong { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.audit-list details[open] .i-ph-caret-down { transform: rotate(180deg); }
.audit-row__event { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); min-width: 0; }
.audit-row__source { color: var(--color-text-muted); font-size: var(--text-xs); }
.audit-row__time { font-size: var(--text-xs); color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
.audit-list dl {
  display: grid;
  grid-template-columns: fit-content(35%) minmax(0, 1fr);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  align-items: baseline;
  gap: var(--space-2) var(--space-4);
  margin: 0 0 var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.audit-list dd { display: flex; flex-wrap: wrap; min-width: 0; align-items: center; gap: var(--space-1-5); color: var(--color-text-primary); margin: 0; overflow-wrap: anywhere; }
.audit-list code { font-size: var(--text-xs); }

@media (max-width: 800px) {
  .audit-list summary {
    grid-template-columns: minmax(0, 1fr) auto 1rem;
    gap: var(--space-1) var(--space-2);
    padding-block: var(--space-3);
  }
  .audit-list .i-ph-caret-down { grid-area: 1 / 3; }
  .audit-row__event { grid-area: 1 / 1 / auto / 3; }
  .audit-row__object { grid-area: 2 / 1 / auto / -1; }
  .audit-row__time { grid-area: 3 / 2 / auto / 4; justify-self: end; }
  .audit-row__source { grid-area: 3 / 1; font-size: var(--text-xs); }
  .audit-list dl { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
  .audit-list dd + dt { margin-top: var(--space-1-5); }
}
</style>
