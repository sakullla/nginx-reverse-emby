<template>
  <component :is="renderer" v-if="renderer" v-bind="$attrs" />
  <div v-else class="panel-chart-state" role="status" :style="placeholderSize" :data-testid="failed ? 'traffic-chart-error' : 'traffic-trend-loading'">
    <template v-if="failed">
      <span>{{ t('common.chartUnavailable') }}</span>
      <button type="button" @click="load">{{ t('common.retry') }}</button>
    </template>
    <template v-else>
      <span class="i-ph-chart-line" aria-hidden="true"></span>
      {{ t('common.loading') }}
    </template>
  </div>
</template>

<script setup>
import { onBeforeUnmount, ref, shallowRef, useAttrs } from 'vue'
import { useI18n } from '../../i18n'

defineOptions({ inheritAttrs: false })
const emit = defineEmits(['load-error'])
const { t } = useI18n()
const attrs = useAttrs()
const placeholderSize = Number(attrs.height) > 0 ? { height: Number(attrs.height) + 'px' } : {}
const renderer = shallowRef(null)
const failed = ref(false)
let disposed = false
onBeforeUnmount(() => { disposed = true })

async function load() {
  failed.value = false
  try {
    await Promise.all([
      import('apexcharts/area'),
      import('apexcharts/donut'),
      import('apexcharts/features/legend')
    ])
    if (disposed) return
    const { default: chart } = await import('vue3-apexcharts/core')
    if (!disposed) renderer.value = chart
  } catch {
    if (disposed) return
    failed.value = true
    emit('load-error')
  }
}

load()
</script>

<style scoped>
.panel-chart-state {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
}

.panel-chart-state button {
  cursor: pointer;
  color: var(--color-primary);
  font: inherit;
  padding: var(--space-1) var(--space-2);
  border: 0;
  background: transparent;
}
</style>
