<template>
  <span v-if="row.usageText" class="cert-kind" :data-cert-kind="row.category">
    <span :class="icon" aria-hidden="true"></span>
    {{ row.usageText }}
  </span>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  row: { type: Object, required: true }
})

const icon = computed(() => {
  if (props.row.cert.usage === 'relay_ca') return 'i-ph-shield-check-duotone'
  if (props.row.category === 'relay') return 'i-ph-broadcast-duotone'
  if (props.row.category === 'mixed') return 'i-ph-intersect-duotone'
  return 'i-ph-lock-key-duotone'
})
</script>

<style scoped>
.cert-kind {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-primary);
  overflow-wrap: anywhere;
}
.cert-kind > span { flex-shrink: 0; font-size: 1rem; }
.cert-kind[data-cert-kind="relay"] { color: var(--color-info-text); }
.cert-kind[data-cert-kind="mixed"] { color: var(--color-success-text); }
</style>
