<template>
  <div v-if="services.length || emptyText" class="service-refs" :class="{ 'service-refs--compact': compact }">
    <span v-if="label" class="service-refs__label">{{ label }}</span>
    <div v-if="services.length" class="service-refs__list">
      <RouterLink
        v-for="svc in visibleServices"
        :key="svc.id"
        :to="`/services/${svc.id}`"
        class="service-refs__chip"
        :title="chipTitle(svc)"
        data-testid="service-ref-link"
        @click.stop
      >
        <span v-if="svc.kind" class="service-refs__kind">{{ kindShort(svc.kind) }}</span>
        <span class="service-refs__name">{{ displayName(svc) }}</span>
      </RouterLink>
      <span
        v-if="overflowCount > 0"
        class="service-refs__more"
        :title="overflowTitle"
        data-testid="service-ref-overflow"
      >
        {{ t('infra.common.moreServices', { count: overflowCount }) }}
      </span>
    </div>
    <span v-else class="service-refs__empty">{{ emptyText }}</span>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import { formatServiceDisplayName } from '../relay/serviceReferences.js'

const props = defineProps({
  services: { type: Array, default: () => [] },
  label: { type: String, default: '' },
  emptyText: { type: String, default: '' },
  maxVisible: { type: Number, default: 3 },
  compact: { type: Boolean, default: false }
})

const { t } = useI18n()

const visibleServices = computed(() => props.services.slice(0, Math.max(1, props.maxVisible)))
const overflowServices = computed(() => props.services.slice(Math.max(1, props.maxVisible)))
const overflowCount = computed(() => overflowServices.value.length)

function displayName(svc) {
  return formatServiceDisplayName(svc, t)
}

function kindShort(kind) {
  const normalized = String(kind || '').toLowerCase()
  if (normalized === 'web') return t('infra.common.serviceKindWeb')
  if (normalized === 'port') return t('infra.common.serviceKindPort')
  return ''
}

function chipTitle(svc) {
  const name = displayName(svc)
  const kind = kindShort(svc.kind)
  return kind ? `${kind} · ${name} (#${svc.id})` : `${name} (#${svc.id})`
}

const overflowTitle = computed(() => {
  const names = overflowServices.value.map((svc) => displayName(svc)).join(', ')
  return t('infra.common.moreServicesTitle', { names })
})
</script>

<style scoped>
.service-refs {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.3rem 0.45rem;
  min-width: 0;
}

.service-refs__label {
  flex-shrink: 0;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--color-text-muted);
  line-height: 1.3;
}

.service-refs__list {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.3rem;
  min-width: 0;
}

.service-refs__chip {
  display: inline-flex;
  align-items: center;
  gap: 0.28rem;
  max-width: 14rem;
  padding: 0.14rem 0.48rem;
  border-radius: var(--radius-full);
  border: 1px solid color-mix(in srgb, var(--color-primary) 22%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary) 7%, var(--color-bg-surface));
  color: var(--color-text-primary);
  font-size: 0.72rem;
  font-weight: 500;
  line-height: 1.35;
  text-decoration: none;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.service-refs__chip:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.service-refs__kind {
  flex-shrink: 0;
  padding: 0 0.25rem;
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: 0.625rem;
  font-weight: 600;
  line-height: 1.4;
}

.service-refs__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.service-refs__more {
  display: inline-flex;
  align-items: center;
  padding: 0.14rem 0.45rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-size: 0.6875rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.service-refs__empty {
  color: var(--color-text-muted);
  font-size: 0.72rem;
}

.service-refs--compact .service-refs__chip {
  max-width: 11rem;
  padding: 0.1rem 0.42rem;
  font-size: 0.6875rem;
}
</style>
