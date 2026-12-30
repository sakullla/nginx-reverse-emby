<template>
  <svg
    v-if="paths"
    class="network-trend"
    viewBox="0 0 90 24"
    preserveAspectRatio="none"
    role="img"
    :aria-label="label"
    data-testid="agent-rate-trend"
  >
    <title>{{ label }}</title>
    <polyline :points="paths.rx" stroke="var(--color-chart-2)" />
    <polyline :points="paths.tx" stroke="var(--color-chart-3)" />
  </svg>
</template>

<script setup>
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from '../../i18n'
import { rate } from '../../utils/agentMetrics'
import { nextRateSamples, ratePaths } from './agentRateTrend'

const props = defineProps({ network: { type: Object, required: true } })
const { t } = useI18n()
const samples = shallowRef([])
watch(() => props.network, value => {
  samples.value = nextRateSamples(samples.value, value)
}, { immediate: true })

const paths = computed(() => ratePaths(samples.value))
const label = computed(() => paths.value ? t('agents.card.rateTrend', {
  seconds: paths.value.seconds,
  rx: rate(paths.value.peakRx),
  tx: rate(paths.value.peakTx)
}) : '')
</script>

<style scoped>
.network-trend {
  flex: 1 1 5rem;
  min-width: 2rem;
  max-width: 7.5rem;
  height: 1.5rem;
  overflow: visible;
  position: relative;
  z-index: 2;
}
.network-trend polyline {
  fill: none;
  stroke-width: 1.6;
  stroke-linecap: round;
  stroke-linejoin: round;
  vector-effect: non-scaling-stroke;
}
</style>
