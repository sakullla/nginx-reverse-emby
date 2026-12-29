<template>
  <section class="identity-panel" :aria-label="t('infra.pki.identitiesAria')">
    <FilterToolbar
      v-if="identities.length || query"
      class="identity-search"
      :search="query"
      :search-placeholder="t('infra.pki.identitiesSearchPlaceholder')"
      :search-label="t('infra.pki.identitiesSearchAria')"
      @update:search="emit('update:query', $event)"
    />

    <ResourceList v-if="rows.length" class="identity-catalog" :aria-label="t('infra.pki.identitiesTitle')">
      <template #header>
        <div class="identity-catalog__head" aria-hidden="true">
          <span>{{ t('infra.pki.identityOwner') }}</span>
          <span>{{ t('infra.pki.identityPurpose') }}</span>
          <span>{{ t('infra.pki.identityStateTitle') }}</span>
        </div>
      </template>
      <ResourceRow
        v-for="row in rows"
        :key="row.id"
        data-test="identity-row"
        clickable
        @open="emit('inspect', row.id)"
      >
        <template #title>
          <strong class="identity-name">{{ row.ownerTitle || row.owner }}</strong>
        </template>
        <template #meta>
          <span class="identity-purpose">
            <template v-if="row.ownerKind === t('infra.pki.kinds.listener')">{{ row.ownerKind }} · </template>
            {{ purposeLabel(row.purpose) }}
          </span>
        </template>
        <template #status>
          <span class="identity-state" :title="row.notAfter ? formatDate(row.notAfter) : undefined">
            <PkiStatusBadge :status="row.badge.status" :label="row.badge.normal ? rowValidityText(row) : row.badge.label" />
            <span v-if="row.badge.normal" class="visually-hidden">{{ row.badge.label }}</span>
            <span v-else-if="row.notAfter && !row.revoked" class="identity-expiry">{{ rowValidityText(row) }}</span>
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
      :illustration="query.trim() ? 'search' : 'certs'"
      :title="query.trim() ? t('infra.pki.identitiesEmptySearch') : t('infra.pki.identitiesEmpty')"
      description=""
    >
      <template v-if="query.trim()" #action>
        <BaseButton variant="secondary" @click="emit('update:query', '')">{{ t('infra.common.clearFilters') }}</BaseButton>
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
        <dl>
          <dt>{{ t('infra.pki.identityId') }}</dt>
          <dd>
            <code>{{ inspected.id }}</code>
            <CopyButton :value="inspected.id" :label="t('infra.pki.copyId')" />
          </dd>
          <dt>{{ t('infra.pki.identityPurpose') }}</dt>
          <dd>{{ purposeLabel(inspected.purpose) }}</dd>
          <dt>{{ t('infra.pki.identityValidTo') }}</dt>
          <dd>{{ inspected.notAfter ? formatDate(inspected.notAfter) : t('infra.pki.identityNoCert') }}</dd>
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
            <dd><code>{{ inspected.serial }}</code></dd>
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
  inspected: { type: Object, default: null },
  identities: { type: Array, default: () => [] },
  query: { type: String, default: '' },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 5 },
  total: { type: Number, default: 0 },
  purposeLabel: { type: Function, required: true },
  formatDate: { type: Function, required: true },
})

const emit = defineEmits(['force-rotate', 'revoke', 'inspect', 'history', 'update:page', 'update:query'])
const { t } = useI18n()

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
  const phase = rotationLabel(row.rotationPhase)
  if (phase) return { status: row.rotationPhase, label: phase }
  if (row.canRotate) return { status: 'active', label: t('infra.pki.identityState.active'), normal: Boolean(row.notAfter) }
  return { status: row.state === 'expired' ? 'expired' : 'warning', label: stateLabel(row.state || row.revocation) }
}

function rowValidityText(row = {}) {
  if (row.revoked) return t('infra.pki.identityRevoked')
  if (row.notAfter) return t('infra.pki.identityValidUntil', { date: row.notAfterLabel || props.formatDate(row.notAfter) })
  return t('infra.pki.identityNoCert')
}
</script>

<style scoped>
.identity-panel {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.identity-catalog {
  container: identities / inline-size;
  --cols: minmax(12rem, 1.4fr) minmax(9rem, 1fr) minmax(11rem, 1.3fr) 2.25rem;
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
  grid-template-areas: 'owner purpose state actions';
}

.identity-catalog :deep(.resource-row__main) { grid-area: owner; }
.identity-catalog :deep(.resource-row__meta) { display: contents; }
.identity-catalog :deep(.resource-row__status) { grid-area: state; justify-content: start; }
.identity-catalog :deep(.resource-row__actions) { grid-area: actions; }
.identity-name { overflow-wrap: anywhere; font-size: var(--text-base); font-weight: var(--font-semibold); letter-spacing: -0.01em; }
.identity-purpose { grid-area: purpose; color: var(--color-text-secondary); font-size: var(--text-xs); overflow-wrap: anywhere; }
.identity-state {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 var(--space-3);
  font-variant-numeric: tabular-nums;
}
.identity-expiry { color: var(--color-text-tertiary); font-family: var(--font-mono); font-size: var(--text-xs); }

.identity-inspect {
  display: grid;
  gap: var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.identity-inspect dl {
  display: grid;
  grid-template-columns: fit-content(38%) minmax(0, 1fr);
  gap: var(--space-2-5) var(--space-4);
  align-items: baseline;
  margin: 0;
}
.identity-inspect dt { color: var(--color-text-secondary); }
.identity-inspect dd { margin: 0; display: flex; align-items: center; gap: var(--space-1); }
.identity-inspect code {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  padding: 0.0625rem 0.375rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}
.identity-inspect__tech summary {
  padding-block: var(--space-2);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
  cursor: pointer;
}
.identity-inspect__tech summary:hover { color: var(--color-primary); }
.identity-inspect__tech dl { padding-top: var(--space-2); }
.danger-text { color: var(--color-danger-text); margin: 0; }

@container identities (max-width: 40rem) {
  .identity-catalog :deep(.resource-list__header) { display: none; }
  .identity-catalog :deep(.resource-list__header + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .identity-catalog :deep(.resource-row) {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas:
      'owner state actions'
      'purpose purpose purpose';
    gap: 0 var(--space-2);
    padding-block: var(--space-2-5);
  }
  .identity-state { flex-direction: column; align-items: flex-end; }
}
</style>
