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
      <StatusPill :status="row.status" :label="row.label" size="sm" />
      <AgentBadge v-if="!agent" class="cert-card__agent" :item="cert" plain />
    </template>
    <template v-if="!selectable" #header-right>
      <BaseButton v-if="row.canIssue" variant="ghost" size="sm" @click="$emit('issue', cert)">
        {{ t('infra.certs.actionIssue') }}
      </BaseButton>
      <BaseActionMenu
        :items="row.actions.filter(item => item.id !== 'issue')"
        :label="`${t('common.moreActions')} · ${cert.domain || cert.id}`"
        @select="item => $emit(item.id, cert)"
      />
    </template>

    <div class="cert-card__name-group">
      <strong class="cert-card__name">{{ cert.domain || `#${cert.id}` }}</strong>
      <CopyButton
        :value="cert.domain"
        :label="t('infra.certs.copyDomainLabel')"
        :success-message="t('infra.certs.copyDomainSuccess')"
        class="cert-card__copy"
        data-testid="cert-copy-domain"
      />
    </div>

    <div v-if="cert.last_error || row.retry" class="cert-card__error">
      <div class="cert-card__error-text">
        <span v-if="cert.last_error" class="cert-card__error-reason">{{ cert.last_error }}</span>
        <span v-if="row.retry" class="cert-card__retry">{{ row.retry }}</span>
      </div>
      <CopyButton
        v-if="cert.last_error"
        :value="cert.last_error"
        :label="t('infra.certs.copyErrorLabel')"
        data-testid="cert-copy-error"
      />
    </div>

    <dl v-if="row.expiry || row.showUsage" class="cert-card__facts">
      <div v-if="row.expiry">
        <dt>{{ t('infra.certs.colExpiresAt') }}</dt>
        <dd :title="row.expiry.dateLabel">
          <span :data-tone="row.expiry.expired ? 'danger' : row.expiry.tone">{{ row.remaining || row.expiry.dateLabel }}</span>
        </dd>
      </div>
      <div v-if="row.showUsage" data-testid="cert-used-by-services">
        <dt>{{ t('infra.certs.usedByLabel') }}</dt>
        <dd>
          <ServiceRefLinks
            :services="row.services"
            :empty-text="t('infra.certs.unusedByServices')"
            compact
          />
        </dd>
      </div>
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
import BaseButton from '../base/BaseButton.vue'
import BaseListCard from '../base/BaseListCard.vue'
import StatusPill from '../base/StatusPill.vue'
import AgentBadge from '../common/AgentBadge.vue'
import CopyButton from '../common/CopyButton.vue'
import ResourceTags from '../common/ResourceTags.vue'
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

.cert-card__agent,
.cert-card__meta,
.cert-card__facts,
.cert-card__error,
.cert-card__timestamps {
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
  margin: 0;
}

.cert-card__name-group,
.cert-card__meta,
.cert-card__error {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.cert-card__name {
  font-size: var(--text-base);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  overflow-wrap: anywhere;
  letter-spacing: -0.015em;
}

.cert-card__copy {
  transition: opacity var(--duration-fast) var(--ease-default);
}

@media (hover: hover) {
  .cert-card:not(:hover, :focus-within) .cert-card__copy {
    opacity: 0.45;
  }
}

.cert-card__meta {
  flex-wrap: wrap;
  gap: 2px var(--space-2);
  color: var(--color-text-muted);
}

.cert-card__facts {
  display: grid;
  gap: var(--space-1-5);
  margin-top: var(--space-1);
  font-variant-numeric: tabular-nums;
}

.cert-card__facts > div {
  display: grid;
  grid-template-columns: 5.5em minmax(0, 1fr);
  gap: var(--space-2);
}

.cert-card__facts dt { color: var(--color-text-tertiary); }
.cert-card__facts dd {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 2px var(--space-2);
  margin: 0;
}

.cert-card__facts [data-tone="danger"],
.cert-card__error { color: var(--color-danger-text); }
.cert-card__facts [data-tone="warning"] { color: var(--color-warning-text); }
.cert-card__error { align-items: flex-start; }
.cert-card__error-text { flex: 1; min-width: 0; }
.cert-card__error-reason { white-space: pre-wrap; }
.cert-card__retry { display: block; color: var(--color-text-secondary); }

.cert-card__details {
  width: 100%;
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}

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
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}
</style>
