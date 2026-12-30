<template>
  <dl class="pki-health" :aria-label="t('infra.pki.healthAria')">
    <div>
      <dt>{{ t('infra.pki.statTrustLabel') }}</dt>
      <dd>{{ t(overview.pki_domain_id ? 'infra.pki.statTrustEnabled' : 'infra.pki.statTrustNotInit') }}</dd>
    </div>
    <div v-if="overview.pki_domain_id" class="pki-health__domain">
      <dt>{{ t('infra.pki.domainId') }}</dt>
      <dd>
        <span>{{ overview.pki_domain_id }}</span>
        <CopyButton :value="overview.pki_domain_id" :label="t('infra.pki.copyDomain')" />
      </dd>
    </div>
    <div>
      <dt>{{ t('infra.pki.statVersionLabel') }}</dt>
      <dd>{{ overview.security_revision ?? overview.pki_epoch ?? '—' }}</dd>
    </div>
    <div>
      <dt>{{ t('infra.pki.identityCount') }}</dt>
      <dd>{{ overview.identity_count ?? identityCount }}</dd>
    </div>
    <div>
      <dt>{{ t('infra.pki.statCertsLabel') }}</dt>
      <dd>{{ overview.certificate_count ?? certificateCount }}</dd>
    </div>
  </dl>
</template>

<script setup>
import CopyButton from '../common/CopyButton.vue'
import { useI18n } from '../../i18n'

defineProps({
  overview: { type: Object, default: () => ({}) },
  identityCount: { type: Number, default: 0 },
  certificateCount: { type: Number, default: 0 }
})

const { t } = useI18n()
</script>

<style scoped>
.pki-health {
  display: flex;
  align-items: start;
  gap: var(--space-4) var(--space-6);
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
  flex-wrap: wrap;
  margin: 0;
}

.pki-health > div { min-width: 0; }
.pki-health__domain { flex: 1 1 14rem; }
.pki-health dt { font-size: var(--text-xs); color: var(--color-text-tertiary); }
.pki-health dd {
  margin: var(--space-1) 0 0;
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.pki-health__domain dd {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  font-family: var(--font-mono);
  font-size: var(--text-sm);
}

@media (max-width: 640px) {
  .pki-health {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-3);
  }
  .pki-health__domain { grid-column: 1 / -1; order: 2; }
}
</style>
