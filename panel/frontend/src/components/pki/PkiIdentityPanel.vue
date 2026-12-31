<template>
  <section class="identity-panel" :aria-label="t('infra.pki.identitiesAria')">
    <FilterToolbar
      v-if="identities.length || query || filtered"
      class="identity-search"
      :search="query"
      :search-placeholder="t('infra.pki.identitiesSearchPlaceholder')"
      :search-label="t('infra.pki.identitiesSearchAria')"
      @update:search="emit('update:query', $event)"
    >
      <template #actions>
        <span class="identity-search__count" role="status">{{ t('ui.pagination.count', { count: total }) }}</span>
        <BaseSelect
          size="sm"
          align="end"
          data-test="identity-sort"
          :aria-label="t('ui.listMore.sort')"
          :options="sortOptions"
          :model-value="sort"
          @update:model-value="emit('update:sort', $event)"
        />
      </template>
    </FilterToolbar>

    <ResourceList v-if="rows.length" class="identity-catalog" :aria-label="t('infra.pki.identitiesTitle')">
      <template #header>
        <div class="identity-catalog__head" aria-hidden="true">
          <span>{{ t('infra.pki.identityOwner') }}</span>
          <span>{{ t('infra.pki.identityPurpose') }}</span>
          <span>{{ t('infra.pki.identityStateTitle') }}</span>
          <span>{{ t('infra.pki.identityValidTo') }}</span>
        </div>
      </template>
      <ResourceRow
        v-for="row in rows"
        :key="row.id"
        data-test="identity-row"
        :title="row.ownerTitle || row.owner"
        clickable
        @open="emit('inspect', row.id)"
      >
        <template #title>
          <span class="identity-owner">
            <span class="identity-icon" :class="row.isListener ? 'i-ph-broadcast-duotone' : 'i-ph-hard-drives-duotone'" aria-hidden="true"></span>
            <strong class="identity-name">{{ row.ownerTitle || row.owner }}</strong>
          </span>
        </template>
        <template v-if="row.ownerSubtitle" #subtitle>
          <code class="identity-owner-id">{{ row.ownerSubtitle }}</code>
        </template>
        <template #meta>
          <span class="identity-purpose">
            <template v-if="row.ownerKind === t('infra.pki.kinds.listener')">{{ row.ownerKind }} · </template>
            {{ purposeLabel(row.purpose) }}
          </span>
          <span class="identity-expiry" :title="row.notAfter ? formatDate(row.notAfter) : undefined">
            <template v-if="row.expiry && !row.revoked">
              <time :datetime="row.notAfter">{{ row.notAfterLabel }}</time>
              <span class="identity-remaining" :data-tone="row.expiry.tone">{{ row.expiry.remainingLabel }}</span>
            </template>
            <template v-else-if="!row.revoked">
              {{ t(row.missing ? 'infra.pki.noCurrentCertificate' : row.canRotate ? 'infra.pki.expiryMissing' : 'infra.pki.identityNoCert') }}
            </template>
            <template v-else>—</template>
          </span>
          <span v-if="row.attention || row.rotating" class="identity-next" data-test="identity-next">
            <span v-if="row.latestError" class="identity-next__error">{{ row.latestError }}</span>
            <span>{{ row.nextAction !== '—' ? t('infra.trustReview.next', { next: row.nextActionLabel }) : t('infra.trustReview.inspect') }}</span>
          </span>
        </template>
        <template #status>
          <span class="identity-state">
            <PkiStatusBadge :status="row.badge.status" :label="row.badge.label" />
            <span v-if="row.hasAlert || row.latestError" class="i-ph-warning-circle-fill identity-warning"
              role="img" :title="warningLabel(row)" :aria-label="warningLabel(row)"></span>
          </span>
        </template>
        <template #actions>
          <BaseButton
            variant="ghost"
            size="sm"
            data-test="identity-details"
            :aria-label="t('infra.pki.identityDetailsAria', { name: row.ownerTitle || row.owner })"
            @click="emit('inspect', row.id)"
          >
            <span class="i-ph-caret-right" aria-hidden="true"></span>
          </BaseButton>
        </template>
      </ResourceRow>
    </ResourceList>

    <EmptyState
      v-else
      compact
      :illustration="narrowed ? 'search' : 'certs'"
      :title="narrowed ? t('infra.pki.identitiesEmptySearch') : t('infra.pki.identitiesEmpty')"
      description=""
    >
      <template v-if="narrowed" #action>
        <BaseButton variant="secondary" data-test="identity-clear" @click="emit('clear')">{{ t('infra.common.clearFilters') }}</BaseButton>
      </template>
    </EmptyState>

    <ListPagination
      v-if="total > pageSize"
      data-test="identity-pagination"
      :page="page"
      :page-size="pageSize"
      :total="total"
      @update:page="$emit('update:page', $event)"
    />

    <BaseModal
      :model-value="Boolean(inspected)"
      :title="inspected?.ownerTitle || t('infra.pki.identityInspectTitleFallback')"
      :subtitle="inspected ? inspected.ownerKind + ' · ' + identityBadge(inspected).label : ''"
      data-test="identity-inspect"
      show-footer
      fit-content-on-mobile
      @update:model-value="emit('inspect', '')"
    >
      <div v-if="inspected" class="identity-inspect">
        <div class="identity-inspect__bar">
          <RouterLink v-if="inspected.agentId" class="identity-inspect__node" :to="'/agents/' + encodeURIComponent(inspected.agentId)">
            <span class="i-ph-hard-drives" aria-hidden="true"></span>
            {{ t('infra.pki.openAgent') }}
            <span class="i-ph-arrow-up-right" aria-hidden="true"></span>
          </RouterLink>
          <div v-if="index >= 0 && inspectedIds.length > 1" class="identity-inspect__nav">
            <BaseButton variant="ghost" size="sm" data-test="identity-prev"
              :disabled="index === 0" :aria-label="t('infra.pki.previousIdentity')" :title="t('infra.pki.previousIdentity')"
              @click="emit('inspect', inspectedIds[index - 1])">
              <span class="i-ph-caret-left" aria-hidden="true"></span>
            </BaseButton>
            <span role="status">{{ index + 1 }} / {{ inspectedIds.length }}</span>
            <BaseButton variant="ghost" size="sm" data-test="identity-next"
              :disabled="index + 1 >= inspectedIds.length" :aria-label="t('infra.pki.nextIdentity')" :title="t('infra.pki.nextIdentity')"
              @click="emit('inspect', inspectedIds[index + 1])">
              <span class="i-ph-caret-right" aria-hidden="true"></span>
            </BaseButton>
          </div>
        </div>
        <dl>
          <dt>{{ t('infra.pki.identityId') }}</dt>
          <dd>
            <code>{{ inspected.id }}</code>
            <CopyButton :value="inspected.id" :label="t('infra.pki.copyId')" />
          </dd>
          <dt>{{ t('infra.pki.identityPurpose') }}</dt>
          <dd>{{ purposeLabel(inspected.purpose) }}</dd>
          <dt>{{ t('infra.pki.identityValidTo') }}</dt>
          <dd class="identity-inspect__expiry">
            <template v-if="inspected.expiry">
              {{ formatDate(inspected.notAfter) }}
              <span v-if="!inspected.revoked" class="identity-remaining" :data-tone="inspected.expiry.tone">{{ inspected.expiry.remainingLabel }}</span>
            </template>
            <template v-else>{{ t(inspected.missing ? 'infra.pki.noCurrentCertificate' : inspected.canRotate ? 'infra.pki.expiryMissing' : 'infra.pki.identityNoCert') }}</template>
          </dd>
          <template v-if="!inspected.revoked && inspected.renewDueAt">
            <dt>{{ t('infra.pki.dueTime') }}</dt>
            <dd>{{ formatDate(inspected.renewDueAt) }}</dd>
          </template>
          <dt v-if="!inspected.revoked">{{ t('infra.pki.identityNext') }}</dt>
          <dd v-if="!inspected.revoked">{{ inspected.nextActionLabel }}</dd>
        </dl>
        <p v-if="inspected.revoked" class="danger-text">{{ inspected.revocation }}</p>
        <p v-if="inspected.latestError" class="danger-text">{{ inspected.latestError }}</p>
        <details class="identity-inspect__tech">
          <summary>{{ t('infra.pki.identityTechDetails') }}</summary>
          <dl>
            <dt>{{ t('infra.pki.identityTechPurpose') }}</dt>
            <dd><code>{{ inspected.purpose }}</code></dd>
            <dt>{{ t('infra.pki.identityTechCaGen') }}</dt>
            <dd>{{ inspected.caGeneration === '—' ? '—' : t('infra.pki.identityTechCaGenValue', { n: inspected.caGeneration }) }}</dd>
            <dt>{{ t('infra.pki.identityTechSerial') }}</dt>
            <dd>
              <code>{{ inspected.serial }}</code>
              <CopyButton v-if="inspected.serial !== '—'" :value="inspected.serial" :label="t('infra.pki.copySerial')" />
            </dd>
            <dt>{{ t('infra.pki.identityTechFingerprint') }}</dt>
            <dd>
              <code>{{ inspected.fingerprint }}</code>
              <CopyButton v-if="inspected.fingerprint !== '—'" :value="inspected.fingerprint" :label="t('infra.pki.copyFingerprint')" />
            </dd>
            <dt>{{ t('infra.pki.identityTechValidity') }}</dt>
            <dd>{{ formatDate(inspected.notBefore) }} → {{ formatDate(inspected.notAfter) }}</dd>
            <dt>{{ t('infra.pki.identityTechNextRaw') }}</dt>
            <dd>{{ inspected.nextAction }}</dd>
          </dl>
        </details>
      </div>

      <template #footer>
        <BaseButton
          variant="ghost"
          data-test="identity-history"
          @click="emit('history', inspected.id)"
        >{{ t('infra.pki.recordHistory') }}</BaseButton>
        <BaseButton
          variant="secondary"
          data-test="identity-force-rotate"
          :disabled="!inspected?.canRotate"
          @click="emit('force-rotate', inspected)"
        >{{ t('infra.pki.identityRotateBtn') }}</BaseButton>
        <BaseButton
          variant="danger-soft"
          data-test="identity-revoke"
          :disabled="!inspected?.canRevoke"
          @click="emit('revoke', inspected)"
        >{{ t('infra.pki.identityRevokeBtn') }}</BaseButton>
      </template>
    </BaseModal>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import BaseSelect from '../base/BaseSelect.vue'
import CopyButton from '../common/CopyButton.vue'
import BaseButton from '../base/BaseButton.vue'
import EmptyState from '../base/EmptyState.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import BaseModal from '../base/BaseModal.vue'
import ListPagination from '../common/ListPagination.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n/index.js'

const props = defineProps({
  inspectedIds: { type: Array, default: () => [] },
  sort: { type: String, default: 'priority' },
  filtered: Boolean,
  inspected: { type: Object, default: null },
  identities: { type: Array, default: () => [] },
  query: { type: String, default: '' },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 5 },
  total: { type: Number, default: 0 },
  purposeLabel: { type: Function, required: true },
  formatDate: { type: Function, required: true },
})

const emit = defineEmits(['force-rotate', 'revoke', 'inspect', 'history', 'clear', 'update:sort', 'update:page', 'update:query'])
const { t } = useI18n()

const sortOptions = computed(() => [
  { value: 'priority', label: t('infra.pki.sortPriority') },
  { value: 'expiry', label: t('infra.pki.sortByExpiry') },
  { value: 'name', label: t('infra.pki.sortByName') }
])
const index = computed(() => props.inspectedIds.indexOf(props.inspected?.id))
const narrowed = computed(() => Boolean(props.filtered || props.query.trim()))
const rows = computed(() => props.identities.map(row => ({ ...row, badge: identityBadge(row) })))

function stateLabel(value) {
  const raw = String(value || '').trim().toLowerCase()
  if (!raw) return '—'
  const key = `infra.pki.identityState.${raw}`
  const translated = t(key)
  return translated === key ? (value || '—') : translated
}

function rotationLabel(value) {
  const raw = String(value || '').trim().toLowerCase()
  if (!raw || raw === '—' || raw === 'idle') return ''
  const key = `infra.pki.rotationPhase.${raw}`
  const translated = t(key)
  return translated === key ? value : translated
}

function identityBadge(row = {}) {
  if (row.revoked) return { status: 'revoked', label: t('infra.pki.identityState.revoked') }
  if (row.missing) return { status: 'warning', label: t('infra.pki.noCurrentCertificate') }
  const phase = rotationLabel(row.rotationPhase)
  if (phase) return { status: row.rotationPhase, label: phase }
  if (row.expiry?.expired) return { status: 'expired', label: t('infra.pki.identityState.expired') }
  if (row.canRotate) return { status: 'active', label: t('infra.pki.identityState.active') }
  return { status: row.state === 'expired' ? 'expired' : 'warning', label: stateLabel(row.state || row.revocation) }
}

function warningLabel(row) {
  return row.latestError || t('infra.pki.activeWithAlerts')
}
</script>

<style scoped>
.identity-panel {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.identity-search :deep(.base-select) { width: auto; min-width: 0; }
.identity-search__count { font-size: var(--text-xs); color: var(--color-text-secondary); font-variant-numeric: tabular-nums; }
.identity-catalog {
  container: identities / inline-size;
  --cols: minmax(10rem, 1.35fr) minmax(7rem, 0.95fr) minmax(7rem, 0.85fr) minmax(10rem, 1.15fr) 2.25rem;
}

.identity-catalog__head,
.identity-catalog :deep(.resource-row) {
  display: grid;
  grid-template-columns: var(--cols);
  gap: var(--space-4);
  align-items: center;
}

.identity-catalog__head { width: 100%; }
.identity-catalog :deep(.resource-row) {
  grid-template-areas: 'owner purpose state expiry actions' 'next next next next actions';
  row-gap: 0;
  padding-block: var(--space-2-5);
  min-height: 4rem;
}

.identity-catalog :deep(.resource-row__main) { grid-area: owner; grid-template-columns: minmax(0, 1fr); }
.identity-catalog :deep(.resource-row__meta) { display: contents; }
.identity-catalog :deep(.resource-row__status) { grid-area: state; justify-content: start; }
.identity-catalog :deep(.resource-row__actions) { grid-area: actions; }
.identity-owner-id {
  margin-inline-start: calc(1.125rem + var(--space-2));
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
  white-space: normal;
}
.identity-next {
  grid-area: next;
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  margin-inline-start: calc(1.125rem + var(--space-2));
  padding-block-start: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}
.identity-next__error { color: var(--color-danger-text); }
.identity-owner { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
.identity-icon { flex-shrink: 0; font-size: 1.125rem; color: var(--color-text-secondary); }
.identity-name { overflow-wrap: anywhere; font-size: var(--text-base); font-weight: var(--font-semibold); letter-spacing: -0.01em; }
.identity-purpose { grid-area: purpose; color: var(--color-text-secondary); font-size: var(--text-xs); overflow-wrap: anywhere; }
.identity-state {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  font-variant-numeric: tabular-nums;
}
.identity-warning { color: var(--color-warning-text); font-size: 1rem; }
.identity-expiry {
  grid-area: expiry;
  display: flex;
  align-items: baseline;
  gap: 2px var(--space-2-5);
  flex-wrap: wrap;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}
.identity-expiry time { color: var(--color-text-primary); }
.identity-remaining[data-tone="warning"] { color: var(--color-warning-text); }
.identity-remaining[data-tone="danger"] { color: var(--color-danger-text); }

.identity-inspect {
  display: grid;
  gap: var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.identity-inspect__bar,
.identity-inspect__node,
.identity-inspect__nav {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}
.identity-inspect__bar { flex-wrap: wrap; }
.identity-inspect__bar:empty { display: none; }
.identity-inspect__nav { margin-left: auto; color: var(--color-text-secondary); font-size: var(--text-xs); font-variant-numeric: tabular-nums; }
.identity-inspect__nav :deep(button) { padding: var(--space-1); min-width: 2rem; }
.identity-inspect__nav :deep(button > span) { font-size: 1rem; }
.identity-inspect__node { color: var(--color-primary); min-height: 2rem; text-decoration: none; }
.identity-inspect__node:hover { text-decoration: underline; }
.identity-inspect__node span { flex-shrink: 0; font-size: 1rem; }
.identity-inspect__expiry { flex-wrap: wrap; font-variant-numeric: tabular-nums; }
.identity-inspect dl {
  display: grid;
  grid-template-columns: fit-content(38%) minmax(0, 1fr);
  gap: var(--space-2-5) var(--space-4);
  align-items: baseline;
  margin: 0;
}
.identity-inspect dt { color: var(--color-text-secondary); }
.identity-inspect dd { min-width: 0; margin: 0; display: flex; align-items: center; gap: var(--space-1); }
.identity-inspect code {
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  padding: 0.0625rem 0.375rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}
.identity-inspect__tech { border-top: 1px solid var(--color-border-subtle); }
.identity-inspect__tech summary {
  padding-block: var(--space-2);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
  cursor: pointer;
}
.identity-inspect__tech summary:hover { color: var(--color-primary); }
.identity-inspect__tech dl { padding-top: var(--space-2); }
.danger-text {
  color: var(--color-danger-text);
  margin: 0;
  padding: var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-danger-subtle);
}

@container identities (max-width: 44rem) {
  .identity-catalog :deep(.resource-list__header) { display: none; }
  .identity-catalog :deep(.resource-list__header + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .identity-catalog :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) minmax(5rem, 40%) auto;
    grid-template-areas:
      'owner state actions'
      'purpose expiry actions'
      'next next next';
    gap: var(--space-1) var(--space-2);
    padding-block: var(--space-3);
  }
  .identity-catalog :deep(.resource-row__status) { justify-content: flex-end; }
  .identity-state, .identity-expiry { justify-content: flex-end; text-align: end; }
  .identity-expiry { margin: 0; }
  .identity-purpose { padding-left: calc(1.125rem + var(--space-2)); }
}

@container identities (max-width: 26rem) {
  .identity-catalog :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'owner actions'
      'purpose actions'
      'state expiry'
      'next next';
  }
  .identity-catalog :deep(.resource-row__status) { justify-content: flex-start; }
  .identity-expiry { max-width: 10rem; }
  .identity-next { margin-inline-start: 0; }
  .identity-state { justify-content: flex-start; }
  .identity-expiry, .identity-catalog :deep(.resource-row__status) { padding-top: var(--space-1); }
}

@media (max-width: 640px) {
  .identity-search :deep(.filter-toolbar__tools) { width: 100%; justify-content: space-between; }
  .identity-inspect dl { grid-template-columns: fit-content(32%) minmax(0, 1fr); gap: var(--space-2) var(--space-3); }
  .identity-inspect__nav :deep(button) { min-width: 2.375rem; }
  .identity-inspect__tech dl { grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
  .identity-inspect__tech dd + dt { margin-top: var(--space-2); }
}
</style>
