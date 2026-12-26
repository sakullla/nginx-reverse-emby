<script setup>
import { computed } from 'vue'
import { pluginRiskNotices } from '../../api/pluginSecurity'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  packageDetail: { type: Object, default: () => ({}) },
  source: { type: Object, default: () => ({}) }
})
const notices = computed(() => pluginRiskNotices(props.packageDetail, props.source))
</script>

<template>
  <aside class="plugin-risks" :aria-label="t('plugins.riskNotices.aria')">
    <strong>{{ t('plugins.riskNotices.title') }}</strong>
    <ul>
      <li v-for="notice in notices" :key="notice">{{ notice }}</li>
    </ul>
  </aside>
</template>

<style scoped>
.plugin-risks strong { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.plugin-risks ul {
  display: grid;
  gap: var(--space-1);
  padding-inline-start: 1.1rem;
  margin: var(--space-2) 0 0;
}
.plugin-risks li::marker { color: var(--color-warning); }
</style>
