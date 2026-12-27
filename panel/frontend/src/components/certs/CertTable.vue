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
        <span>{{ t('infra.certs.colStatus') }}</span>
        <span>{{ t('infra.certs.colExpiresAt') }}</span>
        <span>{{ t('infra.certs.colServices') }}</span>
        <span>{{ t('infra.certs.colActions') }}</span>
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
      data-testid="cert-row"
      @update:selected="$emit('select', row.cert)"
      @open="selectable ? $emit('select', row.cert) : $emit('edit', row.cert)"
    >
      <template #title>
        <span class="cert-list__title" :title="row.cert.domain">{{ row.cert.domain || `#${row.cert.id}` }}</span>
        <CopyButton
          v-if="!selectable"
          :value="row.cert.domain"
          :label="t('infra.certs.copyDomainLabel')"
          :success-message="t('infra.certs.copyDomainSuccess')"
          class="cert-list__copy"
          data-testid="cert-row-copy"
        />
      </template>
      <template v-if="!agent || row.cert.last_error || row.retry" #subtitle>
        <span v-if="!agent" class="cert-list__sub">
          <AgentBadge :item="row.cert" plain />
        </span>
        <span
          v-if="row.cert.last_error || row.retry"
          class="cert-list__problem"
          data-testid="cert-row-problem"
        >
          <span v-if="row.cert.last_error" class="cert-list__error" :title="row.cert.last_error">{{ row.cert.last_error }}</span>
          <CopyButton
            v-if="row.cert.last_error"
            :value="row.cert.last_error"
            :label="t('infra.certs.copyErrorLabel')"
            data-testid="cert-row-copy-error"
          />
          <span v-if="row.retry" class="cert-list__retry">{{ row.retry }}</span>
        </span>
      </template>

      <template #status>
        <StatusPill :status="row.status" :label="row.label" size="sm" />
      </template>

      <template #meta>
        <details class="cert-list__validity" @click.stop>
          <summary :title="row.expiry?.dateLabel">
            <span v-if="row.expiry" class="cert-list__remaining" :data-tone="row.expiry.expired ? '' : row.expiry.tone">
              {{ row.remaining }}
            </span>
            <span v-else>{{ t('infra.certs.details') }}</span>
            <span class="i-ph-caret-down" aria-hidden="true" />
          </summary>
          <div class="cert-list__facts">
            <span class="cert-list__dates" data-testid="cert-row-dates">
              <span v-if="row.expiry">{{ t('infra.certs.expiresAtLabel', { time: row.expiry.dateLabel }) }}</span>
              <span v-if="row.issued">{{ t('infra.certs.issuedAtLabel', { time: row.issued }) }}</span>
            </span>
            <span class="cert-list__tech">
              <span>#{{ row.cert.id }}</span>
              <span v-if="row.meta">{{ row.meta }}</span>
            </span>
            <ResourceTags v-if="row.tags.length && !selectable" :tags="row.tags" card @select="$emit('select-tag', $event)" />
          </div>
        </details>
        <div class="cert-list__services">
          <ServiceRefLinks v-if="row.services.length" :services="row.services" :max-visible="2" compact />
          <span v-else class="cert-list__muted">{{ row.showUsage ? t('infra.certs.noLinkedServices') : '—' }}</span>
        </div>
      </template>

      <template #actions>
        <BaseActionMenu
          class="cert-list__menu"
          :items="selectable ? [] : row.actions"
          :label="`${t('common.moreActions')} · ${row.cert.domain || row.cert.id}`"
          data-testid="cert-row-menu"
          @select="onMenuSelect(row.cert, $event)"
        />
        <BaseIconButton
          v-if="row.canIssue"
          class="cert-list__wide-action"
          tone="primary"
          :title="t('infra.certs.actionIssue')"
          :disabled="selectable"
          data-testid="cert-row-issue"
          @click="$emit('issue', row.cert)"
        >
          <span class="i-ph-seal-check" aria-hidden="true" />
        </BaseIconButton>
        <BaseIconButton
          class="cert-list__wide-action"
          :title="row.canDelete ? t('infra.common.edit') : t('infra.certs.details')"
          :disabled="selectable"
          data-testid="cert-row-edit"
          @click="$emit('edit', row.cert)"
        >
          <span :class="row.canDelete ? 'i-ph-pencil-simple' : 'i-ph-eye'" aria-hidden="true" />
        </BaseIconButton>
        <BaseIconButton
          v-if="row.canDelete"
          class="cert-list__wide-action"
          tone="danger"
          :title="t('infra.common.delete')"
          :disabled="selectable"
          data-testid="cert-row-delete"
          @click="$emit('delete', row.cert)"
        >
          <span class="i-ph-trash" aria-hidden="true" />
        </BaseIconButton>
      </template>
    </ResourceRow>
  </ResourceList>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseIconButton from '../base/BaseIconButton.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import StatusPill from '../base/StatusPill.vue'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
import ResourceTags from '../common/ResourceTags.vue'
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
  --columns: minmax(0, 1.65fr) minmax(6rem, .58fr) minmax(8.25rem, .9fr) minmax(7rem, 1fr) 6.5rem;
}

.cert-list__head,
.cert-list :deep(.resource-row) {
  display: grid;
  gap: var(--space-4);
  grid-template-columns: var(--columns);
  align-items: center;
}

.cert-list__head {
  width: 100%;
}

.cert-list__head span:last-child { text-align: end; }

.cert-list :deep(.resource-row) {
  grid-template-areas: 'main status validity services actions';
  min-height: 4rem;
  padding-block: var(--space-3-5);
}

.cert-list :deep(.resource-row--selectable) {
  grid-template-columns: 1rem var(--columns);
  grid-template-areas: 'check main status validity services actions';
}

.cert-list :deep(.resource-row__select) { grid-area: check; }
.cert-list :deep(.resource-row__main) { grid-area: main; }
.cert-list :deep(.resource-row__title-line) { flex-wrap: nowrap; gap: var(--space-1); }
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
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.cert-list__sub,
.cert-list__problem,
.cert-list__facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px var(--space-2);
  min-width: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: normal;
  overflow-wrap: anywhere;
}

.cert-list__sub:empty {
  display: none;
}

.cert-list__sub :deep(.agent-badge) {
  color: var(--color-text-tertiary);
  max-width: 100%;
}

.cert-list__problem { margin-top: var(--space-1); }
.cert-list__error {
  flex: 1 1 8rem;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-danger-text);
}

.cert-list__retry { flex-basis: 100%; }

.cert-list__validity {
  grid-area: validity;
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  cursor: auto;
}

.cert-list__validity summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  list-style: none;
  min-height: 2rem;
  cursor: pointer;
}

.cert-list__validity summary::-webkit-details-marker { display: none; }
.cert-list__validity summary:hover { color: var(--color-primary); }
.cert-list__validity summary:focus-visible { outline-offset: 3px; }
.cert-list__validity .i-ph-caret-down { color: var(--color-text-muted); font-size: var(--text-xs); }
.cert-list__validity[open] .i-ph-caret-down { transform: rotate(180deg); }
.cert-list__remaining[data-tone="danger"] { color: var(--color-danger-text); font-weight: var(--font-medium); }
.cert-list__remaining[data-tone="warning"] { color: var(--color-warning-text); font-weight: var(--font-medium); }
.cert-list__dates > span { display: block; }
.cert-list__facts {
  margin-block: var(--space-1-5) var(--space-1);
  padding-top: var(--space-1-5);
  border-top: 1px solid var(--color-border-subtle);
  align-items: start;
  flex-direction: column;
  gap: var(--space-1);
}

.cert-list__tech {
  display: flex;
  flex-wrap: wrap;
  gap: 2px var(--space-2);
  color: var(--color-text-muted);
}

.cert-list__services {
  grid-area: services;
  min-width: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.cert-list .cert-list__menu { display: none; }

@media (hover: hover) {
  .cert-list :deep(.resource-row:not(:hover, :focus-within) .cert-list__copy) { opacity: 0; }
}

@container certificates (max-width: 61rem) {
  .cert-list__head,
  .cert-list :deep(.resource-row) {
    --columns: minmax(0, 1.6fr) minmax(5.25rem, .6fr) minmax(7rem, .8fr) minmax(6rem, 1fr) 2.5rem;
  }
  .cert-list .cert-list__menu { display: inline-flex; }
  .cert-list .cert-list__wide-action { display: none; }
  .cert-list__head span:last-child { visibility: hidden; }
}

@container certificates (max-width: 44rem) {
  .cert-list :deep(.resource-list__header:has(.cert-list__head)),
  .cert-list__muted { display: none; }
  .cert-list :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas:
      'main status actions'
      'validity services services';
    gap: var(--space-1) var(--space-2);
    align-items: start;
  }
  .cert-list :deep(.resource-row--selectable) {
    grid-template-columns: 1rem minmax(0, 1fr) auto;
    grid-template-areas:
      'check main status'
      'check validity services';
  }
  .cert-list :deep(.resource-row__status) { padding-block: 2px; }
  .cert-list :deep(.resource-row__actions) { margin-top: -6px; }
  .cert-list :deep(.resource-row--selectable .resource-row__actions) { display: none; }
  .cert-list__services { padding-top: var(--space-1); max-width: 8.5rem; justify-self: end; }
  .cert-list__validity { font-size: var(--text-xs); }
  .cert-list__title { white-space: normal; overflow-wrap: anywhere; }
  .cert-list__error { white-space: normal; overflow-wrap: anywhere; }
  .cert-list__problem { white-space: normal; }
  .cert-list__dates { display: inline; }
}

@media (max-width: 640px) {
  .cert-list :deep(.resource-row__subtitle) {
    display: grid;
    gap: 2px;
    overflow: visible;
    -webkit-line-clamp: unset;
  }
}
</style>
