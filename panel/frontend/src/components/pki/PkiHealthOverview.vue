<template>
  <section class="pki-health" :aria-label="t('infra.pki.healthAria')">
    <StatCard
      :tone="domainTone"
      :value="domainValue"
      :label="t('infra.pki.statTrustLabel')"
      :sub-label="domainSub"
    >
      <template #icon>
        <span class="i-ph-shield-check pki-health__icon" aria-hidden="true"></span>
      </template>
    </StatCard>

    <StatCard
      tone="primary"
      :value="versionValue"
      :label="t('infra.pki.statVersionLabel')"
      :sub-label="t('infra.pki.statVersionSub')"
    >
      <template #icon>
        <span class="i-ph-arrows-clockwise pki-health__icon" aria-hidden="true"></span>
      </template>
    </StatCard>

    <StatCard
      tone="primary"
      :value="countsValue"
      :label="t('infra.pki.statCertsLabel')"
      :sub-label="countsSub"
    >
      <template #icon>
        <span class="i-ph-identification-badge pki-health__icon" aria-hidden="true"></span>
      </template>
    </StatCard>

    <StatCard
      :tone="runtimeTone"
      :value="runtimeLabel"
      :label="t('infra.pki.statRuntimeLabel')"
      :sub-label="t('infra.pki.statRuntimeSub')"
    >
      <template #icon>
        <span class="i-ph-pulse pki-health__icon" aria-hidden="true"></span>
      </template>
    </StatCard>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import StatCard from '../base/StatCard.vue'
import { useI18n } from '../../i18n/index.js'

const props = defineProps({
  overview: { type: Object, default: () => ({}) },
  identityCount: { type: Number, default: 0 },
  certificateCount: { type: Number, default: 0 },
  runtimeStatusLabel: { type: Function, required: true },
})

const { t } = useI18n()

const domainValue = computed(() => (
  props.overview.pki_domain_id ? t('infra.pki.statTrustEnabled') : t('infra.pki.statTrustNotInit')
))
const domainTone = computed(() => (props.overview.pki_domain_id ? 'success' : 'warning'))
const domainSub = computed(() => (
  props.overview.pki_domain_id ? t('infra.pki.statTrustEnabledSub') : t('infra.pki.statTrustNotInitSub')
))
const versionValue = computed(() => props.overview.security_revision ?? props.overview.pki_epoch ?? '—')
const identityTotal = computed(() => props.overview.identity_count ?? props.identityCount)
const certificateTotal = computed(() => props.overview.certificate_count ?? props.certificateCount)
const countsValue = computed(() => identityTotal.value ?? 0)
const countsSub = computed(() => t('infra.pki.statCertsSub', { count: certificateTotal.value ?? 0 }))
const runtimeLabel = computed(() => props.runtimeStatusLabel(props.overview.runtime_status))
const runtimeTone = computed(() => {
  const value = String(props.overview.runtime_status || '').toLowerCase()
  if (value === 'healthy') return 'success'
  if (value === 'degraded') return 'warning'
  if (value === 'unavailable') return 'danger'
  return 'primary'
})
</script>

<style scoped>
.pki-health {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.pki-health :deep(.stat-card) {
  min-width: 0;
}

.pki-health__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.pki-health :deep(.stat-card__value) {
  font-size: 1.35rem;
  overflow-wrap: anywhere;
  word-break: break-word;
  max-width: 100%;
}

@media (min-width: 1920px) {
  .pki-health {
    gap: var(--space-4);
  }

  .pki-health :deep(.stat-card) {
    padding: var(--space-6);
  }
}

@media (max-width: 960px) {
  .pki-health {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .pki-health {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-2);
  }

  .pki-health :deep(.stat-card) {
    padding: var(--space-3);
  }

  .pki-health :deep(.stat-card__icon) {
    width: 2rem;
    height: 2rem;
    margin-bottom: var(--space-2);
  }

  .pki-health :deep(.stat-card__value) {
    font-size: 1.05rem;
  }

  .pki-health :deep(.stat-card__label),
  .pki-health :deep(.stat-card__sub-label) {
    font-size: 0.7rem;
  }
}

@media (max-width: 380px) {
  .pki-health {
    grid-template-columns: 1fr;
  }
}
</style>
