<template>
  <span class="plugin-mark" :data-tone="visual.tone" aria-hidden="true">
    <span class="catalog-icon" :class="visual.icon" :data-tone="visual.tone"></span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { pluginVisual } from '../../utils/pluginPresentation.js'

const props = defineProps({ item: { type: Object, required: true } })
const visual = computed(() => pluginVisual(props.item))
</script>

<style scoped>
.plugin-mark {
  --ink: var(--color-primary);
  display: inline-grid;
  place-items: center;
  width: 100%;
  height: 100%;
  min-width: 0;
  border-radius: 28%;
  color: var(--ink);
  background: color-mix(in srgb, var(--ink) 9%, var(--color-bg-surface));
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.plugin-mark[data-tone="success"] { --ink: var(--color-success-text); }
.plugin-mark[data-tone="warning"] { --ink: var(--color-warning-text); }
.plugin-mark[data-tone="info"] { --ink: var(--color-info-text); }
.catalog-icon { font-size: 1.5rem; }
</style>
