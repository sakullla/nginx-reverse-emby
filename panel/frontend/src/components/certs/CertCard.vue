<template>
  <BaseListCard
    class="cert-card"
    :status="tone"
    :aria-label="cert.domain || '#' + cert.id"
    data-testid="cert-card"
    :disabled="!cert.enabled"
    :class="{ 'cert-card--selected': selectable && selected }"
    @click="selectable ? $emit('select', cert) : $emit('edit', cert)"
  >
    <template #header-left>
      <input
        v-if="selectable"
        type="checkbox"
        class="cert-card__select"
        :checked="selected"
        :aria-label="t('infra.certs.selectCertAria', { id: cert.id })"
        @change="$emit('select', cert)"
      />
      <strong class="cert-card__name">
        <template v-for="(part, i) in row.nameParts" :key="i">{{ part }}<wbr v-if="i + 1 < row.nameParts.length" /></template>
      </strong>
      <CopyButton
        v-if="cert.domain && !selectable"
        :value="cert.domain"
        :label="t('infra.certs.copyDomainLabel')"
        :success-message="t('infra.certs.copyDomainSuccess')"
        class="cert-card__copy"
        data-testid="cert-copy-domain"
      />
    </template>
    <template v-if="!selectable" #header-right>
      <BaseActionMenu
        :items="row.actions"
        :label="`${t('common.moreActions')} · ${cert.domain || cert.id}`"
        @select="item => $emit(item.id, cert)"
      />
    </template>

    <div class="cert-card__state">
      <CertificateKind :row="row" />
      <span v-if="row.sourceText" class="cert-card__source">{{ row.sourceText }}</span>
      <span v-if="!agent && (cert.agent_name || cert.agent_id)" class="cert-card__node">
        <span class="i-ph-hard-drives" aria-hidden="true"></span>
        <AgentBadge class="cert-card__agent" :item="cert" plain />
      </span>
    </div>
    <CertStatus :row="row" />

    <CertProblem v-if="row.problem" :row="row" :readonly="selectable" @retry="$emit('issue', cert)" @replace="$emit('edit', cert)" />

    <dl
      v-if="row.showUsage"
      class="cert-card__facts"
      data-testid="cert-used-by-services"
    >
      <dt v-if="row.services.length">{{ t('infra.certs.usedByLabel') }}</dt>
      <dd>
        <ServiceRefLinks :services="row.services" :empty-text="t('infra.certs.unusedByServices')" compact />
      </dd>
    </dl>

    <template v-if="hasDetails" #footer>
      <details class="cert-card__details" @click.stop>
        <summary class="cert-card__details-summary">
          <span>{{ t('infra.certs.details') }}</span>
          <span class="i-ph-caret-down" aria-hidden="true" />
        </summary>
        <div class="cert-card__details-body">
          <p v-if="cert.domain || cert.scope === 'ip' || row.meta" class="cert-card__meta">
            <span class="cert-card__id">
              {{ t('infra.certs.idLabel') }} #{{ cert.id }}
              <CopyButton v-if="!selectable" :value="String(cert.id)" :label="t('infra.certs.idLabel')" data-testid="cert-id-copy" />
            </span>
            <span v-if="cert.scope === 'ip'">{{ t('infra.certs.scopeIp') }}</span>
            <span v-if="row.meta">{{ row.meta }}</span>
          </p>
          <div v-if="row.expiry || row.issued" class="cert-card__timestamps">
            <span v-if="row.expiry">{{ t('infra.certs.expiresAtLabel', { time: row.expiry.dateLabel }) }}</span>
            <span v-if="row.issued">{{ t('infra.certs.issuedAtLabel', { time: row.issued }) }}</span>
          </div>
          <span v-if="!row.canDelete" class="cert-card__meta">{{ t('infra.certs.protectedHint') }}</span>
          <ResourceTags v-if="row.tags.length && !selectable" :tags="row.tags" card @select="$emit('select-tag', $event)" />
        </div>
      </details>
    </template>
  </BaseListCard>
</template>

<script setup>
import { computed } from 'vue'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseListCard from '../base/BaseListCard.vue'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
import ResourceTags from '../common/ResourceTags.vue'
import CertificateKind from './CertificateKind.vue'
import CertProblem from './CertProblem.vue'
import CertStatus from './CertStatus.vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { presentCertificate } from './certificatePresentation'
import { certCardStatusTone } from '../../utils/resourceCardStatus'
import { useI18n } from '../../i18n'

const props = defineProps({
  cert: { type: Object, required: true },
  now: { type: Number, default: undefined },
  agent: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false }
})

defineEmits(['edit', 'delete', 'issue', 'select', 'select-tag'])
const { t } = useI18n()
const row = computed(() => presentCertificate(props.cert, t, props.now))
const tone = computed(() => ['danger', 'warning'].includes(row.value.status) ? row.value.status : certCardStatusTone(props.cert))
const hasDetails = computed(() => Boolean(
  props.cert.domain
  || props.cert.scope === 'ip'
  || row.value.meta
  || row.value.expiry
  || row.value.issued
  || (row.value.tags.length && !props.selectable)
))
</script>

<style scoped>
.cert-card { min-width: 0; }
.cert-card.cert-card--selected { box-shadow: 0 0 0 2px var(--color-primary); }
.cert-card__select {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.cert-card :deep(.base-list-card__header-left) { flex-wrap: nowrap; }

.cert-card__name {
  min-width: 0;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  text-wrap: balance;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  overflow-wrap: break-word;
  word-break: normal;
}

@media (hover: hover) {
  .cert-card:not(:hover, :focus-within) :deep(.cert-card__copy),
  .cert-card:not(:hover, :focus-within) :deep(.cert-problem__copy) { opacity: 0; }
}

.cert-card__state {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2-5);
  min-width: 0;
}

.cert-card__node,
.cert-card__id {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-1);
}
.cert-card__node { margin-left: auto; font-size: var(--text-sm); color: var(--color-text-secondary); }
.cert-card__node > :first-child { flex-shrink: 0; }
.cert-card :deep(.cert-status) { margin-block: var(--space-1); }
.cert-card :deep(.cert-status__row) { justify-content: space-between; }
.cert-card :deep(.cert-status__track) { width: 100%; }
.cert-card :deep(.cert-problem) {
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  padding: var(--space-1-5) var(--space-2);
}
.cert-card :deep(.base-list-card__footer) { border-top: 1px solid var(--color-border-subtle); }
.cert-card__source,
.cert-card__agent,
.cert-card__meta,
.cert-card__facts,
.cert-card__timestamps {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.55;
  overflow-wrap: break-word;
  word-break: normal;
}

.cert-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px var(--space-2);
}
.cert-card__meta > * { min-width: 0; max-width: 100%; }

.cert-card__facts {
  display: flex;
  align-items: baseline;
  gap: var(--space-2);
}

.cert-card__facts dt { flex-shrink: 0; }
.cert-card__facts dd { min-width: 0; margin: 0; }

.cert-card__details { width: 100%; }

.cert-card__details-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1);
  min-height: 1.75rem;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  list-style: none;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default);
}

.cert-card__details-summary::-webkit-details-marker { display: none; }
.cert-card__details-summary:hover { color: var(--color-text-primary); }
.cert-card__details-summary:focus-visible { outline: none; box-shadow: var(--shadow-focus); border-radius: var(--radius-xs); }
.cert-card__details[open] .cert-card__details-summary .i-ph-caret-down { transform: rotate(180deg); }

.cert-card__details-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-1-5);
  padding-top: var(--space-2);
}

.cert-card__timestamps {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: 2px;
  font-variant-numeric: tabular-nums;
}
@media (pointer: coarse) {
  .cert-card__details-summary { min-height: 2.375rem; }
  .cert-card :deep(.cert-card__copy) { height: 2.25rem; width: 2rem; flex-shrink: 0; }
}
</style>
