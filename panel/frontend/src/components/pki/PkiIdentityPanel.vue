<template>
  <PkiSection
    :title="t('infra.pki.identitiesTitle')"
    :description="t('infra.pki.identitiesDesc')"
    :aria-label="t('infra.pki.identitiesAria')"
    collapsible
    storage-key="nre.pki.section.identity"
  >
    <FilterToolbar
      class="identity-search"
      :search="query"
      :search-placeholder="t('infra.pki.identitiesSearchPlaceholder')"
      :search-label="t('infra.pki.identitiesSearchAria')"
      @update:search="emit('update:query', $event)"
    />

    <ResourceList v-if="identities.length" class="identity-catalog" :aria-label="t('infra.pki.identitiesTitle')">
      <ResourceRow
        v-for="row in identities"
        :key="row.id"
        data-test="identity-row"
        clickable
        class="identity-card"
        @open="inspect(row)"
      >
        <template #leading>
          <span :class="row.ownerKind === t('infra.pki.kinds.listener') ? 'i-ph-plugs-connected' : 'i-ph-hard-drives'" class="identity-card__icon"></span>
        </template>
        <template #title>
          <span class="identity-card__title" :title="row.ownerTitle">{{ row.ownerTitle || row.owner || '—' }}</span>
        </template>
        <template #badges>
          <PkiStatusBadge
            :status="identityBadge(row).status"
            :label="identityBadge(row).label"
            dot
          />
          <BaseBadge tone="neutral" subtone="secondary" size="sm">{{ row.ownerKind || t('infra.pki.kinds.agent') }}</BaseBadge>
        </template>
        <template #subtitle>
          <span v-if="readablePurpose(row)">{{ readablePurpose(row) }} · </span>
          <span>{{ rowValidityText(row) }}</span>
          <span v-if="row.nextActionLabel && row.nextActionLabel !== t('infra.pki.nextAction.none')"> · {{ row.nextActionLabel }}</span>
          <span v-if="row.revoked" class="danger-text" :title="identityFooter(row)"> · {{ identityFooter(row) }}</span>
        </template>
        <template #actions>
          <BaseButton
            variant="ghost"
            size="sm"
            data-test="identity-details"
            :aria-label="t('infra.pki.identityDetailsAria', { name: row.ownerTitle || row.owner || '—' })"
            @click="inspect(row)"
          >
            {{ t('infra.pki.identityDetailsBtn') }}
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            data-test="identity-force-rotate"
            :disabled="!row.canRotate"
            @click="emit('force-rotate', row)"
          >
            {{ t('infra.pki.identityRotateBtn') }}
          </BaseButton>
          <BaseButton
            variant="danger-soft"
            size="sm"
            data-test="identity-revoke"
            :disabled="!row.canRevoke"
            @click="emit('revoke', row)"
          >
            {{ t('infra.pki.identityRevokeBtn') }}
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
    />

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
      :subtitle="inspected ? `${inspected.ownerKind || t('infra.pki.kinds.agent')} · ${identityBadge(inspected).label}` : ''"
      data-test="identity-inspect"
      show-footer
      @update:model-value="onInspectChange"
    >
      <div v-if="inspected" class="identity-inspect">
        <p class="identity-inspect__lede">
          {{ purposeLabel(inspected.purpose) }}
          ·
          {{ rowValidityText(inspected) }}
        </p>
        <p class="identity-inspect__next">{{ inspected.nextActionLabel || t('infra.pki.nextAction.none') }}</p>
        <p v-if="inspected.latestError" class="danger-text">{{ inspected.latestError }}</p>
        <details class="identity-inspect__tech">
          <summary>{{ t('infra.pki.identityTechDetails') }}</summary>
          <dl>
            <div>
              <dt>{{ t('infra.pki.identityTechPurpose') }}</dt>
              <dd class="mono">{{ inspected.purpose }}</dd>
            </div>
            <div>
              <dt>{{ t('infra.pki.identityTechCaGen') }}</dt>
              <dd>{{ t('infra.pki.identityTechCaGenValue', { n: inspected.caGeneration }) }}</dd>
            </div>
            <div>
              <dt>{{ t('infra.pki.identityTechSerial') }}</dt>
              <dd class="mono">{{ inspected.serial }}</dd>
            </div>
            <div>
              <dt>{{ t('infra.pki.identityTechFingerprint') }}</dt>
              <dd class="mono identity-inspect__wrap">{{ inspected.fingerprint }}</dd>
            </div>
            <div>
              <dt>{{ t('infra.pki.identityTechValidity') }}</dt>
              <dd>{{ formatDate(inspected.notBefore) }} → {{ formatDate(inspected.notAfter) }}</dd>
            </div>
            <div>
              <dt>{{ t('infra.pki.identityTechNextRaw') }}</dt>
              <dd>{{ inspected.nextAction }}</dd>
            </div>
          </dl>
        </details>
      </div>
      <template #footer>
        <BaseButton variant="secondary" @click="inspected = null">{{ t('infra.common.close') }}</BaseButton>
        <BaseButton
          variant="secondary"
          :disabled="!inspected?.canRotate"
          @click="runInspectAction('force-rotate')"
        >{{ t('infra.pki.identityRotateBtn') }}</BaseButton>
        <BaseButton
          variant="danger"
          :disabled="!inspected?.canRevoke"
          @click="runInspectAction('revoke')"
        >{{ t('infra.pki.identityRevokeBtn') }}</BaseButton>
      </template>
    </BaseModal>
  </PkiSection>
</template>

<script setup>
import { ref } from 'vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import EmptyState from '../base/EmptyState.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import BaseModal from '../base/BaseModal.vue'
import ListPagination from '../common/ListPagination.vue'
import PkiSection from './PkiSection.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n/index.js'

const props = defineProps({
  identities: { type: Array, default: () => [] },
  query: { type: String, default: '' },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 5 },
  total: { type: Number, default: 0 },
  purposeLabel: { type: Function, required: true },
  formatDate: { type: Function, required: true },
})

const emit = defineEmits(['force-rotate', 'revoke', 'update:page', 'update:query'])
const { t } = useI18n()

const inspected = ref(null)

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
  if (row.canRotate) return { status: 'active', label: t('infra.pki.identityState.active') }
  return { status: 'warning', label: stateLabel(row.revocation) }
}

function identityFooter(row = {}) {
  if (row.revoked) return row.revocation || t('infra.pki.identityState.revoked')
  return stateLabel(row.revocation)
}

function rowValidityText(row = {}) {
  if (row.revoked) return t('infra.pki.identityRevoked')
  if (row.notAfter) return t('infra.pki.identityValidUntil', { date: row.notAfterLabel || props.formatDate(row.notAfter) })
  return t('infra.pki.identityNoCert')
}

function readablePurpose(row = {}) {
  const label = props.purposeLabel(row.purpose)
  if (!label || label === '—' || label === '-') return ''
  return label
}

function inspect(row) {
  inspected.value = row
}

function onInspectChange(open) {
  if (!open) inspected.value = null
}

function runInspectAction(kind) {
  const row = inspected.value
  if (!row) return
  inspected.value = null
  emit(kind, row)
}
</script>

<style scoped>
.identity-card__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.identity-card__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.identity-inspect {
  display: grid;
  gap: 0.75rem;
}

.identity-inspect__lede,
.identity-inspect__next {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.identity-inspect__next {
  color: var(--color-text-secondary);
}

.identity-inspect__tech {
  min-width: 0;
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.identity-inspect__tech summary {
  cursor: pointer;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: 600;
}

.identity-inspect__tech dl {
  display: grid;
  gap: 0.55rem;
  margin: 0.75rem 0 0;
}

.identity-inspect__tech dt {
  color: var(--color-text-tertiary);
  font-size: 0.7rem;
  font-weight: 650;
}

.identity-inspect__tech dd {
  margin: 0.15rem 0 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.identity-inspect__wrap {
  overflow-wrap: anywhere;
  word-break: break-all;
}

.mono {
  font-family: var(--font-mono);
}

/* Phone widths: the purpose, validity, next action and revocation reason
   wrap instead of being clipped. */
@media (max-width: 640px) {
  .identity-catalog :deep(.resource-row__subtitle) {
    display: block;
    overflow: visible;
    -webkit-line-clamp: unset;
  }

  .identity-card__title {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  /* Details / rotate / revoke move to their own line so the title and
     secondary text keep the full row width. */
  .identity-catalog :deep(.resource-row__actions) {
    order: 11;
    flex: 1 0 100%;
    justify-content: flex-start;
    flex-wrap: wrap;
    margin-left: var(--row-indent, 0px);
    max-width: calc(100% - var(--row-indent, 0px));
  }
}

.danger-text {
  color: var(--color-danger-text) !important;
  margin: 0;
}
</style>
