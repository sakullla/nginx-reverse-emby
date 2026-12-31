<template>
  <span class="plugin-mark" aria-hidden="true">
    <span class="catalog-icon" :class="visual.icon"></span>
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
  display: inline-grid;
  place-items: center;
  width: 100%;
  height: 100%;
  min-width: 0;
  border-radius: 26%;
  color: var(--color-text-secondary);
  background: var(--color-bg-sunken);
  border: 1px solid var(--color-border-subtle);
  box-sizing: border-box;
}
.catalog-icon { font-size: 1.5rem; }
</style>
