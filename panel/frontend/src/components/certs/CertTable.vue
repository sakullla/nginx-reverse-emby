<template>
  <ResourceList class="cert-list" :aria-label="t('infra.certs.listAria')" data-testid="cert-list">
    <template #header>
      <label v-if="selectable" class="cert-list__select-all">
        <input
          type="checkbox"
          class="cert-list__checkbox"
          :aria-label="t('infra.common.selectAllPage')"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!certificates.length"
          data-testid="cert-table-select-all"
          @change="$emit('select-all')"
        />
        {{ t('infra.common.selectAllPage') }}
      </label>
      <div v-else class="cert-list__head" aria-hidden="true">
        <span>{{ t('infra.certForm.domainLabel') }}</span>
        <span>{{ !agent ? `${t('infra.certs.colNode')} / ${t('infra.certs.colType')}` : t('infra.certs.colType') }}</span>
        <span>{{ t('infra.certs.colStatus') }}</span>
        <span>{{ t('infra.certs.colServices') }}</span>
      </div>
    </template>

    <ResourceRow
      v-for="row in rows"
      :key="itemKey(row.cert)"
      :title="row.cert.domain || `#${row.cert.id}`"
      :selectable="selectable"
      :selected="selectable && isSelected(row.cert)"
      :select-label="t('infra.certs.selectCertAria', { id: row.cert.id })"
      :muted="!row.cert.enabled"
      clickable
      :class="{ 'cert-list__row--open': expanded.has(itemKey(row.cert)) }"
      data-testid="cert-row"
      @update:selected="$emit('select', row.cert)"
      @open="selectable ? $emit('select', row.cert) : $emit('edit', row.cert)"
    >
      <template #title>
        <span class="cert-list__title" :title="row.cert.domain">{{ row.cert.domain || `#${row.cert.id}` }}</span>
        <span
          v-if="row.usageText"
          class="cert-list__kind"
          :data-cert-kind="row.category"
          data-testid="cert-row-kind"
        >{{ row.usageText }}</span>
        <CopyButton
          v-if="!selectable"
          :value="row.cert.domain"
          :label="t('infra.certs.copyDomainLabel')"
          :success-message="t('infra.certs.copyDomainSuccess')"
          class="cert-list__copy"
          data-testid="cert-row-copy"
        />
        <RowDetailsToggle
          :open="expanded.has(itemKey(row.cert))"
          :controls="`${uid}-${itemKey(row.cert)}`"
          :name="row.cert.domain || `#${row.cert.id}`"
          @toggle="toggleDetails(row.cert)"
        />
      </template>
      <template v-if="row.problem" #subtitle>
        <CertProblem :row="row" :readonly="selectable" data-testid="cert-row-problem" @retry="$emit('issue', row.cert)" @replace="$emit('edit', row.cert)" />
      </template>

      <template #status>
        <CertStatus :row="row" />
      </template>

      <template #meta>
        <div class="cert-list__origin">
          <span v-if="!agent || row.sourceText" class="cert-list__sub">
            <AgentBadge v-if="!agent" :item="row.cert" plain />
            <span v-if="!agent && row.sourceText" class="cert-list__sep" aria-hidden="true">·</span>
            <span v-if="row.sourceText" class="cert-list__source" data-testid="cert-row-source">{{ row.sourceText }}</span>
          </span>
          <span v-else class="cert-list__muted" aria-hidden="true">—</span>
        </div>
        <div class="cert-list__services">
          <ServiceRefLinks v-if="row.services.length" :services="row.services" :max-visible="2" compact />
          <template v-else>
            <span class="cert-list__muted" aria-hidden="true">—</span>
            <span class="visually-hidden">{{ t('infra.certs.noLinkedServices') }}</span>
          </template>
        </div>
        <div
          v-show="expanded.has(itemKey(row.cert))"
          :id="`${uid}-${itemKey(row.cert)}`"
          class="cert-list__facts"
          data-testid="cert-row-details"
          @click.stop
        >
          <span class="cert-list__dates" data-testid="cert-row-dates">
            <span v-if="row.expiry">{{ t('infra.certs.expiresAtLabel', { time: row.expiry.dateLabel }) }}</span>
            <span v-if="row.issued">{{ t('infra.certs.issuedAtLabel', { time: row.issued }) }}</span>
          </span>
          <span>#{{ row.cert.id }}</span>
          <span v-if="row.meta">{{ row.meta }}</span>
          <ResourceTags v-if="row.tags.length && !selectable" :tags="row.tags" card @select="$emit('select-tag', $event)" />
        </div>
      </template>

      <template v-if="!selectable" #actions>
        <BaseActionMenu
          :items="row.actions"
          :label="`${t('common.moreActions')} · ${row.cert.domain || row.cert.id}`"
          data-testid="cert-row-menu"
          @select="onMenuSelect(row.cert, $event)"
        />
      </template>
    </ResourceRow>
  </ResourceList>
</template>

<script setup>
import { computed, reactive, useId } from 'vue'
import { useI18n } from '../../i18n'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
import ResourceTags from '../common/ResourceTags.vue'
import CertProblem from './CertProblem.vue'
import CertStatus from './CertStatus.vue'
import RowDetailsToggle from './RowDetailsToggle.vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { presentCertificate } from './certificatePresentation'

const props = defineProps({
  certificates: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false }
})
const emit = defineEmits(['edit', 'delete', 'issue', 'select', 'select-all', 'select-tag'])
const { locale, t } = useI18n()

const rows = computed(() => props.certificates.map(cert => presentCertificate(cert, locale.value, t)))

function itemKey(cert) {
  return `${cert?.agent_id ?? ''}:${cert?.id ?? ''}`
}

const uid = useId()
const expanded = reactive(new Set())
function toggleDetails(cert) {
  const key = itemKey(cert)
  if (!expanded.delete(key)) expanded.add(key)
}

function isSelected(cert) {
  const key = itemKey(cert)
  return props.selectedKeys instanceof Set ? props.selectedKeys.has(key) : props.selectedKeys.includes(key)
}

function onMenuSelect(cert, item) {
  if (!props.selectable && ['issue', 'edit', 'delete'].includes(item?.id)) emit(item.id, cert)
}
</script>

<style scoped>
/* Min track sum (37.25rem) + gaps (4rem normal / 5rem selectable + 1rem check) + row padding (2rem) + border (0.125rem)
   = 43.375rem normal / 45.375rem selectable <= 48rem @container collapse breakpoint. */
.cert-list {
  container: certificates / inline-size;
  --columns: minmax(11rem, 1.55fr) minmax(8rem, 1fr) minmax(8.5rem, 1fr) minmax(7.5rem, 1.05fr) 2.25rem;
}

.cert-list__head,
.cert-list :deep(.resource-row) {
  display: grid;
  gap: 0 var(--space-4);
  grid-template-columns: var(--columns);
  align-items: center;
}

.cert-list__head { width: 100%; }

.cert-list :deep(.resource-row) {
  grid-template-areas:
    'main origin status services actions'
    'facts facts facts facts facts';
  min-height: 3.5rem;
  padding-block: var(--space-2-5);
}

.cert-list :deep(.resource-row--selectable) {
  grid-template-columns: 1rem var(--columns);
  grid-template-areas:
    'check main origin status services actions'
    '. facts facts facts facts facts';
}

.cert-list :deep(.resource-row__select) { grid-area: check; }
.cert-list :deep(.resource-row__main) { grid-area: main; }
.cert-list :deep(.resource-row__title-line) { flex-wrap: nowrap; gap: var(--space-1); }
.cert-list :deep(.resource-row__subtitle) { display: grid; white-space: normal; overflow: visible; }
.cert-list :deep(.resource-row__status) { grid-area: status; justify-content: flex-start; }
.cert-list :deep(.resource-row__actions) { grid-area: actions; }
.cert-list :deep(.resource-row__meta) { display: contents; }

.cert-list__select-all {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  cursor: pointer;
}

.cert-list__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.cert-list__title {
  min-width: 0;
  margin-right: var(--space-1);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.cert-list__kind {
  display: inline-flex;
  align-items: center;
  padding: 0 0.4375rem;
  height: 1.25rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  letter-spacing: 0.01em;
  white-space: nowrap;
  flex-shrink: 0;
}

.cert-list__origin {
  grid-area: origin;
  min-width: 0;
}

.cert-list__sub {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.cert-list__sep {
  color: var(--color-text-muted);
}

.cert-list__source {
  color: var(--color-text-tertiary);
}

.cert-list__muted {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.cert-list__services {
  grid-area: services;
  min-width: 0;
  font-size: var(--text-xs);
}

.cert-list__facts {
  grid-area: facts;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-4);
  min-width: 0;
  padding-top: var(--space-2);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
  cursor: auto;
}

.cert-list__dates {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 0 var(--space-4);
}

@media (hover: hover) {
  .cert-list :deep(.resource-row:not(:hover, :focus-within) :is(.cert-list__copy, .cert-problem__copy)) { opacity: 0; }
}

/* Without hover the copy buttons come with the opened details, not on every row. */
@media (hover: none) {
  .cert-list :deep(.resource-row:not(.cert-list__row--open) :is(.cert-list__copy, .cert-problem__copy)) { display: none; }
}

@container certificates (max-width: 48rem) {
  .cert-list :deep(.resource-list__header:has(.cert-list__head)) { display: none; }
  .cert-list :deep(.resource-list__header:has(.cert-list__head) + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .cert-list :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'main actions'
      'origin origin'
      'status status'
      'services services'
      'facts facts';
    gap: 0 var(--space-2);
    align-items: start;
  }
  .cert-list :deep(.resource-row--selectable) {
    grid-template-columns: 1rem minmax(0, 1fr);
    grid-template-areas:
      'check main'
      '. origin'
      '. status'
      '. services'
      '. facts';
  }
  .cert-list__origin { padding-top: 2px; }
  .cert-list :deep(.resource-row__status) { padding-block: var(--space-1); }
  .cert-list :deep(.resource-row__actions) { margin-top: -4px; }
  .cert-list__title { white-space: normal; overflow-wrap: anywhere; }
}
</style>
