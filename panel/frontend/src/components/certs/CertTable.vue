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
        <span class="cert-list__title" :title="row.cert.domain">
          <template v-for="(part, i) in row.nameParts" :key="i">{{ part }}<wbr v-if="i + 1 < row.nameParts.length" /></template>
        </span>
        <CopyButton
          v-if="!selectable && row.cert.domain"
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
      <template #status>
        <CertStatus :row="row" />
      </template>

      <template #meta>
        <div class="cert-list__origin">
          <span v-if="!agent" class="cert-list__node">
            <span class="i-ph-hard-drives" aria-hidden="true"></span>
            <AgentBadge :item="row.cert" plain />
          </span>
          <span class="cert-list__sub">
            <CertificateKind :row="row" data-testid="cert-row-kind" />
            <span v-if="row.sourceText" class="cert-list__source" data-testid="cert-row-source">{{ row.sourceText }}</span>
          </span>
        </div>
        <CertProblem
          v-if="row.problem"
          class="cert-list__problem"
          :row="row"
          :readonly="selectable"
          data-testid="cert-row-problem"
          @retry="$emit('issue', row.cert)"
          @replace="$emit('edit', row.cert)"
        />
        <div class="cert-list__services" :class="{ 'is-empty': !row.services.length }">
          <ServiceRefLinks v-if="row.services.length" :services="row.services" :max-visible="2" compact />
          <template v-else>
            <span class="cert-list__muted">{{ row.showUsage ? t('infra.certs.noLinkedServices') : '—' }}</span>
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
          <span class="cert-list__id">
            <span>{{ t('infra.certs.idLabel') }} #{{ row.cert.id }}</span>
            <CopyButton
              v-if="!selectable"
              :value="String(row.cert.id)"
              :label="t('infra.certs.idLabel')"
              data-testid="cert-id-copy"
            />
          </span>
          <span v-if="row.meta">{{ row.meta }}</span>
          <span v-if="!row.canDelete">{{ t('infra.certs.protectedHint') }}</span>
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
import CertificateKind from './CertificateKind.vue'
import CertProblem from './CertProblem.vue'
import CertStatus from './CertStatus.vue'
import RowDetailsToggle from './RowDetailsToggle.vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { presentCertificate } from './certificatePresentation'

const props = defineProps({
  certificates: { type: Array, default: () => [] },
  now: { type: Number, default: undefined },
  agent: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false }
})
const emit = defineEmits(['edit', 'delete', 'issue', 'select', 'select-all', 'select-tag'])
const { t } = useI18n()

const rows = computed(() => props.certificates.map(cert => presentCertificate(cert, t, props.now)))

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
.cert-list {
  container: certificates / inline-size;
  --columns: minmax(12rem, 1.5fr) minmax(8rem, 0.98fr) minmax(9.5rem, 1.15fr) minmax(7rem, 0.98fr) 2.25rem;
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
    'problem problem problem problem problem'
    'facts facts facts facts facts';
  min-height: 4.25rem;
  padding-block: var(--space-3);
}

.cert-list :deep(.resource-row--selectable) {
  grid-template-columns: 1rem var(--columns);
  grid-template-areas:
    'check main origin status services actions'
    '. problem problem problem problem problem'
    '. facts facts facts facts facts';
}

.cert-list :deep(.resource-row__select) { grid-area: check; }
.cert-list :deep(.resource-row__main) { grid-area: main; grid-template-columns: minmax(0, 1fr); }
.cert-list :deep(.resource-row__title-line) { flex-wrap: nowrap; gap: var(--space-1); align-items: center; }
.cert-list :deep(.row-details-toggle) { color: var(--color-text-secondary); font-size: var(--text-sm); }
.cert-list :deep(.resource-row--clickable:hover .cert-list__title) { color: var(--color-primary); }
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
  overflow-wrap: break-word;
  word-break: normal;
  white-space: normal;
  text-wrap: balance;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.cert-list__origin,
.cert-list__sub,
.cert-list__node,
.cert-list__id {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  min-width: 0;
  gap: var(--space-1) var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  overflow-wrap: break-word;
  word-break: normal;
}
.cert-list__origin { grid-area: origin; align-items: flex-start; flex-direction: column; }
.cert-list__origin > *, .cert-list__sub > *, .cert-list__facts > * { min-width: 0; max-width: 100%; }
.cert-list__node { gap: var(--space-1); flex-wrap: nowrap; font-weight: var(--font-medium); }
.cert-list__node > :first-child { flex-shrink: 0; }
.cert-list__node > :not(:first-child) { min-width: 0; }
.cert-list__source { color: var(--color-text-tertiary); }
.cert-list__problem {
  grid-area: problem;
  margin-top: var(--space-2);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  padding: var(--space-1-5) var(--space-2-5);
  font-size: var(--text-xs);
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
  gap: var(--space-1-5) var(--space-4);
  min-width: 0;
  margin-top: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  overflow-wrap: break-word;
  word-break: normal;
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

@media (pointer: coarse) {
  .cert-list :deep(.row-details-toggle),
  .cert-list :deep(.cert-list__copy) {
    height: 2.25rem;
    width: 2rem;
    flex-shrink: 0;
  }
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
      'problem problem'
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
      '. problem'
      '. facts';
  }
  .cert-list__origin { flex-direction: row; align-items: center; column-gap: var(--space-3); }
  .cert-list__title { flex: 1; }
  .cert-list__services.is-empty { display: none; }
  .cert-list__services:not(.is-empty) { margin-top: var(--space-2); }
  .cert-list :deep(.resource-row__title-line) { min-height: 2rem; }
  .cert-list :deep(.resource-row__select) { margin-top: var(--space-1); }
  .cert-list :deep(.resource-row__status) { padding-top: var(--space-2); }
  .cert-list :deep(.cert-status__row) { justify-content: space-between; }
  .cert-list :deep(.cert-status__track) { width: 100%; }
  .cert-list :deep(.resource-row__actions) { margin-top: -2px; }
  .cert-list :deep(.resource-row__meta) { margin: 0; }
}
@container certificates (29rem <= width <= 48rem) {
  .cert-list :deep(.resource-row:not(.resource-row--selectable)) {
    grid-template-columns: minmax(0, 1fr) minmax(9.5rem, 36%) auto;
    grid-template-areas:
      'main status actions'
      'origin status actions'
      'services services services'
      'problem problem problem'
      'facts facts facts';
    align-items: center;
  }
  .cert-list :deep(.resource-row__status) { padding-top: 0; }
}
</style>
