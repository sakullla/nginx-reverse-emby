<template>
  <span class="delete-preview" data-testid="resource-delete-preview">
    <span v-for="item in items" :key="item.key" class="delete-preview__item">
      <strong class="delete-preview__name">{{ item.name }}</strong>
      <code v-if="item.detail" class="delete-preview__detail">{{ item.detail }}</code>
      <span v-if="item.owner" class="delete-preview__owner">
        <span class="i-ph-hard-drives" aria-hidden="true"></span>
        {{ item.owner }}
      </span>
      <span v-if="item.services?.length" class="delete-preview__services">
        {{ t('infra.certs.impactServices') }} · {{ displayServices(item.services) }}
      </span>
    </span>
    <span v-if="notice" class="delete-preview__notice">{{ notice }}</span>
  </span>
</template>

<script setup>
import { useI18n } from '../../i18n'
import { formatServiceDisplayName } from '../relay/serviceReferences.js'

defineProps({
  items: { type: Array, required: true },
  notice: { type: String, default: '' }
})

const { t, locale } = useI18n()
function displayServices(services) {
  const parts = services.slice(0, 4).map(service => formatServiceDisplayName(service, t))
  if (services.length > 4) parts.push(t('infra.certs.impactMore', { count: services.length - 4 }))
  return parts.join(locale.value === 'en-US' ? ', ' : '、')
}
</script>

<style scoped>
.delete-preview {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  margin-top: var(--space-3);
  text-align: left;
}
.delete-preview__item {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  line-height: 1.45;
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}
.delete-preview__name { font-size: var(--text-sm); color: var(--color-text-primary); font-weight: var(--font-semibold); }
.delete-preview__detail { font: inherit; font-family: var(--font-mono); }
.delete-preview__owner { display: flex; align-items: center; gap: var(--space-1); }
.delete-preview__owner > span { flex-shrink: 0; }
.delete-preview__services { color: var(--color-warning-text); }
.delete-preview__notice { color: var(--color-text-secondary); font-size: var(--text-sm); }
</style>
