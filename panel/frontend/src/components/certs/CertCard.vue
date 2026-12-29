<template>
  <BaseListCard
    class="cert-card"
    :status="certCardStatusTone(cert)"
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
      <strong class="cert-card__name">{{ cert.domain || `#${cert.id}` }}</strong>
      <CopyButton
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
      <CertStatus :row="row" />
      <span
        v-if="row.usageText"
        class="cert-card__kind"
        :data-cert-kind="row.category"
      >{{ row.usageText }}</span>
      <AgentBadge v-if="!agent" class="cert-card__agent" :item="cert" plain />
    </div>

    <CertProblem v-if="row.problem" :row="row" :readonly="selectable" @retry="$emit('issue', cert)" @replace="$emit('edit', cert)" />

    <dl
      v-if="row.showUsage"
      class="cert-card__facts"
      :class="{ 'visually-hidden': !row.services.length }"
      data-testid="cert-used-by-services"
    >
      <dt>{{ t('infra.certs.usedByLabel') }}</dt>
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
            <span v-if="cert.domain">#{{ cert.id }}</span>
            <span v-if="cert.scope === 'ip'">{{ t('infra.certs.scopeIp') }}</span>
            <span v-if="row.meta">{{ row.meta }}</span>
          </p>
          <div v-if="row.expiry || row.issued" class="cert-card__timestamps">
            <span v-if="row.expiry">{{ t('infra.certs.expiresAtLabel', { time: row.expiry.dateLabel }) }}</span>
            <span v-if="row.issued">{{ t('infra.certs.issuedAtLabel', { time: row.issued }) }}</span>
          </div>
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
import CertProblem from './CertProblem.vue'
import CertStatus from './CertStatus.vue'
import ServiceRefLinks from './ServiceRefLinks.vue'
import { presentCertificate } from './certificatePresentation'
import { certCardStatusTone } from '../../utils/resourceCardStatus'
import { useI18n } from '../../i18n'

const props = defineProps({
  cert: { type: Object, required: true },
  agent: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false }
})

defineEmits(['edit', 'delete', 'issue', 'select', 'select-tag'])
const { locale, t } = useI18n()
const row = computed(() => presentCertificate(props.cert, locale.value, t))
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
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  overflow-wrap: anywhere;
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

.cert-card__kind {
  display: inline-flex;
  align-items: center;
  padding: 0 0.5rem;
  height: 1.25rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
  white-space: nowrap;
}

.cert-card__kind[data-cert-kind='public'] {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}

.cert-card__kind[data-cert-kind='relay'] {
  background: var(--color-proto-relay-bg);
  border-color: var(--color-proto-relay-border);
  color: var(--color-proto-relay-text);
}

.cert-card__kind[data-cert-kind='mixed'] {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.cert-card__agent,
.cert-card__meta,
.cert-card__facts,
.cert-card__timestamps {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.cert-card__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 2px var(--space-2);
}

.cert-card__facts:not(.visually-hidden) {
  display: flex;
  align-items: baseline;
  gap: var(--space-2);
}

.cert-card__facts dt { flex-shrink: 0; }
.cert-card__facts dd { min-width: 0; margin: 0; }

.cert-card__details { width: 100%; }

.cert-card__details-summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-text-muted);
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
  gap: var(--space-1-5);
  padding-top: var(--space-2);
}

.cert-card__timestamps {
  display: grid;
  gap: 2px;
  font-variant-numeric: tabular-nums;
}
</style>
