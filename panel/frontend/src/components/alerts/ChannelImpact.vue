<template>
  <span v-if="unknown" class="channel-impact">{{ t('settings.alerts.channelImpactUnknown') }}</span>
  <span v-else-if="items.length" class="channel-impact" data-testid="alert-channel-impact">
    <strong>{{ dependent.length
      ? t('settings.alerts.impactTitle', { count: dependent.length })
      : t('settings.alerts.impactLinked', { count: items.length }) }}</strong>
    <span v-if="dependent.length">{{ t('settings.alerts.impactDescription') }}</span>
    <span class="channel-impact__names">
      <span v-for="rule in items" :key="rule.id">{{ rule.name || rule.id }}</span>
    </span>
    <span v-if="dependent.length && listed.length > dependent.length">
      {{ t('settings.alerts.impactLinked', { count: listed.length }) }}
    </span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  impact: { type: Object, default: null },
  unknown: Boolean
})
const { t } = useI18n()
const listed = computed(() => props.impact?.rules || [])
const dependent = computed(() => props.impact?.dependent || [])
const items = computed(() => dependent.value.length ? dependent.value : listed.value)
</script>

<style scoped>
.channel-impact {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  padding: var(--space-3);
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-md);
  background: var(--color-warning-50);
  font-size: var(--text-xs);
  text-align: left;
  color: var(--color-warning-text);
  overflow-wrap: break-word; word-break: normal;
}
.channel-impact__names { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; max-height: 8rem; gap: var(--space-1); overflow: auto; color: var(--color-text-primary); }
</style>
