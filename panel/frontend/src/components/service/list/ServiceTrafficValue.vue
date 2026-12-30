<template>
  <button
    v-if="traffic"
    type="button"
    class="service-usage"
    :title="title"
    :aria-label="t('serviceCenter.traffic.openUsage', { name, amount })"
    :aria-description="title"
    @click="$emit('open')"
  >
    {{ amount }}
    <span
      v-if="peak && traffic.usedBytes > 0"
      class="service-usage__bar"
      aria-hidden="true"
      :style="{ width: `${Math.min(100, traffic.usedBytes / peak * 100)}%` }"
    ></span>
  </button>
  <span v-else class="service-usage__missing" :title="t('serviceCenter.traffic.noData')" :data-testid="missingTestId">
    <span aria-hidden="true">—</span>
    <span class="visually-hidden">{{ t('serviceCenter.traffic.noData') }}</span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import { formatBytes } from '../../../utils/trafficStats.js'

const props = defineProps({
  traffic: { type: Object, default: null },
  peak: { type: Number, default: null },
  title: { type: String, required: true },
  name: { type: String, required: true },
  missingTestId: { type: String, default: undefined }
})
defineEmits(['open'])
const { t } = useI18n()
const amount = computed(() => formatBytes(props.traffic?.usedBytes))
</script>

<style scoped>
.service-usage {
  position: relative;
  min-width: 5rem;
  min-height: 1.625rem;
  padding: 0;
  background: transparent;
  border: 0;
  border-radius: var(--radius-xs);
  color: var(--color-text-primary);
  font: var(--font-medium) var(--text-xs)/1.25 var(--font-mono);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
  cursor: pointer;
}

.service-usage__bar {
  position: absolute;
  right: 0;
  bottom: 0;
  height: 3px;
  border-radius: var(--radius-full);
  background: color-mix(in srgb, var(--color-primary) 50%, var(--color-primary-subtle));
}

.service-usage:is(:hover, :focus-visible) { color: var(--color-primary); }
.service-usage:is(:hover, :focus-visible) .service-usage__bar { background: var(--color-primary); }
.service-usage__missing { color: var(--color-text-muted); }

@container svc-list (max-width: 38rem) {
  .service-usage { text-align: left; color: var(--color-primary); }
  .service-usage__bar { left: 0; right: auto; }
}

@media (pointer: coarse) {
  .service-usage { min-height: 2rem; }
}
</style>
