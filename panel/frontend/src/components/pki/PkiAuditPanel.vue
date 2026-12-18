<template>
  <div class="audit-panel">
    <div v-if="!hideHeader" class="audit-panel__head">
      <div>
        <div class="audit-panel__eyebrow">{{ t('infra.pki.auditSectionEyebrow') }}</div>
        <h2>{{ t('infra.pki.auditSectionAria') }}</h2>
        <p>{{ t('infra.pki.auditPanelDesc') }}</p>
      </div>
    </div>

    <form class="audit-toolbar" @submit.prevent="$emit('search')">
      <div class="audit-toolbar__grid">
        <label class="audit-field">
          <span class="audit-field__label">{{ t('infra.pki.auditFilterType') }}</span>
          <input
            :value="filters.type"
            class="audit-field__input"
            :placeholder="t('infra.pki.auditFilterTypePlaceholder')"
            @input="update('type', $event.target.value)"
          >
        </label>
        <label class="audit-field">
          <span class="audit-field__label">{{ t('infra.pki.auditFilterIdentity') }}</span>
          <input
            :value="filters.identity_id"
            class="audit-field__input"
            :placeholder="t('infra.pki.auditFilterIdentityPlaceholder')"
            @input="update('identity_id', $event.target.value)"
          >
        </label>
        <label class="audit-field">
          <span class="audit-field__label">{{ t('infra.pki.auditFilterSource') }}</span>
          <input
            :value="filters.source"
            class="audit-field__input"
            :placeholder="t('infra.pki.auditFilterSourcePlaceholder')"
            @input="update('source', $event.target.value)"
          >
        </label>
        <label class="audit-field">
          <span class="audit-field__label">{{ t('infra.pki.auditFilterResult') }}</span>
          <input
            :value="filters.result"
            class="audit-field__input"
            :placeholder="t('infra.pki.auditFilterResultPlaceholder')"
            @input="update('result', $event.target.value)"
          >
        </label>
        <div class="audit-toolbar__actions">
          <BaseButton type="submit" variant="secondary">{{ t('infra.common.search') }}</BaseButton>
          <BaseButton type="button" variant="ghost" @click="clearFilters">{{ t('infra.common.clear') }}</BaseButton>
        </div>
      </div>
    </form>

    <ResourceList v-if="events.length" class="audit-list" :aria-label="t('infra.pki.auditSectionAria')">
      <ResourceRow
        v-for="event in events"
        :key="event.id"
        data-test="event-row"
        class="audit-row"
      >
        <template #title>
          <strong class="audit-row__title">{{ eventTypeLabel(event.type) }}</strong>
        </template>
        <template #badges>
          <PkiStatusBadge
            :status="event.result === 'failed' || event.result === 'rejected' ? 'failed' : 'succeeded'"
            :label="eventResultLabel(event.result)"
          />
        </template>
        <template #subtitle>
          <span class="audit-row__object" :title="event.object_label || ''">{{ event.object_label || event.object_type_label || '—' }}</span>
          <span v-if="reasonLabel(event.reason)" class="audit-row__reason"> · {{ reasonLabel(event.reason) }}</span>
        </template>
        <template #meta>
          <span class="audit-row__source">{{ sourceLabel(event.source) }}<template v-if="event.operator_id"> · {{ event.operator_id }}</template></span>
          <time class="audit-row__time">{{ formatDate(event.occurred_at) }}</time>
        </template>
      </ResourceRow>
    </ResourceList>

    <EmptyState
      v-else
      compact
      illustration="logs"
      :title="t('infra.pki.auditEmpty')"
      description=""
    />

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
import BaseButton from '../base/BaseButton.vue'
import EmptyState from '../base/EmptyState.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import ListPagination from '../common/ListPagination.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  events: { type: Array, default: () => [] },
  filters: { type: Object, required: true },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 5 },
  total: { type: Number, default: 0 },
  formatDate: { type: Function, required: true },
  eventTypeLabel: { type: Function, default: (type) => type || '—' },
  eventResultLabel: { type: Function, default: (result) => result || '—' },
  sourceLabel: { type: Function, default: (source) => source || '—' },
  reasonLabel: { type: Function, default: (reason) => reason || '' },
  hideHeader: { type: Boolean, default: false },
})

const emit = defineEmits(['search', 'update:page', 'update:filters'])
const { t } = useI18n()

function update(key, value) {
  emit('update:filters', { ...props.filters, [key]: value })
}

function clearFilters() {
  emit('update:filters', { type: '', identity_id: '', source: '', result: '' })
  emit('search')
}
</script>

<style scoped>
.audit-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.audit-panel__eyebrow {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  margin-bottom: 0.2rem;
}

.audit-panel__head h2 {
  margin: 0 0 0.25rem;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
}

.audit-panel__head p {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.audit-toolbar__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(10.5rem, 1fr));
  gap: var(--space-3);
  align-items: end;
}

.audit-field {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  min-width: 0;
}

.audit-field__label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.audit-field__input {
  width: 100%;
  box-sizing: border-box;
  min-height: 2.5rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  padding: 0.5rem 0.75rem;
  font: inherit;
  font-size: var(--text-sm);
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.audit-field__input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.audit-field__input::placeholder {
  color: var(--color-text-muted);
}

.audit-toolbar__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  padding-bottom: 1px;
}

.audit-row__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.audit-row__source,
.audit-row__time {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: nowrap;
}

@media (max-width: 680px) {
  .audit-toolbar__grid {
    grid-template-columns: 1fr;
  }

  .audit-toolbar__actions {
    width: 100%;
  }

  .audit-toolbar__actions :deep(.btn) {
    flex: 1 1 auto;
    min-height: 2.35rem;
    justify-content: center;
  }
}
</style>
