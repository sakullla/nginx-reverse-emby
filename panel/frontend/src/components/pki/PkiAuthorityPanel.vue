<template>
  <PkiSection
    :title="t('infra.pki.authoritiesTitle')"
    :description="t('infra.pki.authoritiesDesc')"
    :aria-label="t('infra.pki.authoritiesAria')"
    collapsible
    storage-key="nre.pki.section.authority"
  >
    <ResourceList v-if="authorities.length" class="authority-catalog" :aria-label="t('infra.pki.authoritiesTitle')">
      <ResourceRow
        v-for="authority in authorities"
        :key="authority.id"
        data-test="authority-row"
        class="authority-card"
        :muted="!['active', 'prepared', 'retiring'].includes(String(authority.status || '').toLowerCase())"
      >
        <template #leading>
          <span class="i-ph-seal-check authority-card__icon"></span>
        </template>
        <template #title>
          <span class="authority-card__title">{{ t('infra.pki.authorityGeneration', { generation: authority.generation }) }}</span>
        </template>
        <template #badges>
          <PkiStatusBadge :status="authority.status" :label="authorityStatusLabel(authority.status)" />
        </template>
        <template #subtitle>
          {{ authority.status === 'active' ? t('infra.pki.authorityActiveHint') : t('infra.pki.authorityInactiveHint') }}
        </template>
        <template #meta>
          <span class="authority-card__meta">{{ t('infra.pki.authorityValidUntil', { date: formatDay(authority.not_after) }) }}</span>
        </template>
      </ResourceRow>
    </ResourceList>

    <EmptyState
      v-else
      compact
      illustration="certs"
      :title="t('infra.pki.authoritiesEmpty')"
      description=""
    />
  </PkiSection>
</template>

<script setup>
import EmptyState from '../base/EmptyState.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import PkiSection from './PkiSection.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  authorities: { type: Array, default: () => [] },
  authorityStatusLabel: { type: Function, required: true },
  formatDate: { type: Function, required: true },
})

const { locale, t } = useI18n()

function formatDay(value) {
  if (!value) return '—'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return props.formatDate(value)
  return parsed.toLocaleDateString(locale.value)
}
</script>

<style scoped>
.authority-card__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.authority-card__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.authority-card__meta {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  white-space: nowrap;
}
</style>
