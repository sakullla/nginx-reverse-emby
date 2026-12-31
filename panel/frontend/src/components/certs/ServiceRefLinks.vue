<template>
  <div v-if="services.length || emptyText" class="service-refs" :class="{ 'service-refs--compact': compact }">
    <span v-if="label" class="service-refs__label">{{ label }}</span>
    <div v-if="services.length" class="service-refs__list" @keydown.esc="collapse">
      <RouterLink
        v-for="svc in visibleServices"
        :key="svc.id"
        :to="`/services/${svc.id}`"
        class="service-refs__chip"
        :title="chipTitle(svc)"
        data-testid="service-ref-link"
        @click.stop
      >
        <span v-if="svc.kind && !compact" class="service-refs__kind">{{ kindShort(svc.kind) }}</span>
        <span class="service-refs__name">{{ displayName(svc) }}</span>
        <span v-if="duplicates.has(displayName(svc))" class="service-refs__kind">#{{ svc.id }}</span>
        <span v-if="svc.hop" class="service-refs__hop">{{ svc.hop }}</span>
      </RouterLink>
      <button
        v-if="overflowCount > 0"
        ref="more"
        type="button"
        class="service-refs__more"
        :aria-expanded="expanded"
        :title="expanded ? t('infra.common.hideReferences') : overflowTitle"
        data-testid="service-ref-overflow"
        @click.stop="toggleReferences"
      >
        {{ expanded ? t('infra.common.hideReferences') : t('infra.common.moreServices', { count: overflowCount }) }}
      </button>
    </div>
    <span v-else class="service-refs__empty">{{ emptyText }}</span>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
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

const expanded = ref(false)
const more = ref(null)
const duplicates = computed(() => {
  const seen = new Set()
  const repeats = new Set()
  for (const service of props.services) {
    const name = displayName(service)
    if (seen.has(name)) repeats.add(name)
    seen.add(name)
  }
  return repeats
})

async function toggleReferences() {
  expanded.value = !expanded.value
  if (!expanded.value) return
  await nextTick()
  const next = more.value?.parentElement?.querySelectorAll('.service-refs__chip')[Math.max(1, props.maxVisible)]
  next?.focus()
}
const visibleServices = computed(() => expanded.value ? props.services : props.services.slice(0, Math.max(1, props.maxVisible)))
const overflowServices = computed(() => props.services.slice(Math.max(1, props.maxVisible)))
const overflowCount = computed(() => overflowServices.value.length)

function collapse(event) {
  if (!expanded.value) return
  event.stopPropagation()
  expanded.value = false
  more.value?.focus({ preventScroll: true })
}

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
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.service-refs__label {
  flex-shrink: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  line-height: 1.3;
}

.service-refs__list {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px var(--space-2);
  min-width: 0;
  max-width: 100%;
}

.service-refs__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: min(14rem, 100%);
  min-height: 1.875rem;
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.4;
  text-decoration: none;
  box-sizing: border-box;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.service-refs__chip:hover,
.service-refs__more:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.service-refs__chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.service-refs__kind {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-2xs, 0.6875rem);
  font-weight: var(--font-semibold);
}

.service-refs__name {
  min-width: 0;
  overflow-wrap: anywhere;
}

.service-refs__more {
  display: inline-flex;
  align-items: center;
  min-height: 1.875rem;
  padding: 0 var(--space-1);
  background: transparent;
  border: 0;
  cursor: pointer;
  font: inherit;
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  box-sizing: border-box;
}

.service-refs__empty {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.service-refs--compact .service-refs__chip {
  max-width: min(11rem, 100%);
}
.service-refs__hop {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  flex-shrink: 0;
  max-width: 60%;
  overflow-wrap: anywhere;
}
@media (max-width: 640px), (pointer: coarse) {
  .service-refs__chip, .service-refs__more { min-height: 2.5rem; }
}
</style>
