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
        data-testid="cert-copy-domain"
      />
    </div>
    <p class="cert-card__meta">
      <span v-if="cert.domain">#{{ cert.id }}</span>
      <span v-if="cert.scope === 'ip'">{{ t('infra.certs.scopeIp') }}</span>
      {{ row.meta }}
    </p>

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

    <dl v-if="row.issued || row.expiry || row.showUsage" class="cert-card__facts">
      <div v-if="row.expiry">
        <dt>{{ t('infra.certs.colExpiresAt') }}</dt>
        <dd>
          <span v-if="!row.expiry.expired" :data-tone="row.expiry.tone">{{ row.remaining }}</span>
          <time :datetime="cert.not_after">{{ row.expiry.dateLabel }}</time>
        </dd>
      </div>
      <div v-if="row.issued">
        <dt>{{ t('infra.certs.colIssuedAt') }}</dt>
        <dd><time :datetime="cert.last_issue_at">{{ row.issued }}</time></dd>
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
    <template v-if="row.tags.length && !selectable" #footer>
      <ResourceTags :tags="row.tags" card @select="$emit('select-tag', $event)" />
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
.cert-card__error {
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

.cert-card__meta {
  flex-wrap: wrap;
  color: var(--color-text-tertiary);
  margin-top: calc(-1 * var(--space-1));
}

.cert-card__facts {
  display: grid;
  gap: var(--space-1-5);
  margin-top: var(--space-2);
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
</style>
