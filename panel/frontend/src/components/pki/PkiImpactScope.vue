<template>
  <span class="pki-impact-scope" data-test="pki-impact-scope">
    <span class="pki-impact-scope__summary">
      <span>{{ t('infra.trustReview.visible') }}</span>
      <strong v-if="resources.length">{{ t('infra.trustReview.affected', { count: resources.length }) }}</strong>
    </span>
    <span v-for="entry in visible" :key="entry.key" class="pki-impact-scope__row">
      <span :class="entry.icon" aria-hidden="true"></span>
      <bdi>{{ entry.label }}</bdi>
      <code v-if="entry.id">{{ entry.id }}</code>
    </span>
    <span v-if="!resources.length">{{ t('infra.trustReview.unknown') }}</span>
    <button
      v-else-if="resources.length > limit"
      type="button"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      {{ expanded ? t('infra.trustReview.less') : t('infra.trustReview.more', { count: resources.length - limit }) }}
    </button>
  </span>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({ identities: { type: Array, required: true } })
const { t } = useI18n()
const limit = 3
const expanded = ref(false)
const resources = computed(() => {
  const byId = new Map()
  for (const row of props.identities) {
    const listener = row.isListener
    const id = String(listener ? row.listenerId || '' : row.agentId || '')
    if (!id) continue
    const key = (listener ? 'listener:' : 'agent:') + id
    const label = listener ? t('infra.trustReview.listener', { id }) : row.ownerTitle || id
    byId.set(key, {
      key,
      label,
      id: listener ? row.agentId : label === id ? '' : id,
      icon: listener ? 'i-ph-broadcast' : 'i-ph-hard-drives'
    })
  }
  return [...byId.values()]
})
const visible = computed(() => expanded.value ? resources.value : resources.value.slice(0, limit))
</script>

<style scoped>
.pki-impact-scope {
  display: grid;
  gap: var(--space-1);
  margin-top: var(--space-2);
  min-width: 0;
  text-align: start;
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.pki-impact-scope__row, .pki-impact-scope__summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
}
.pki-impact-scope__summary { justify-content: space-between; }
.pki-impact-scope__row bdi { color: var(--color-text-primary); }
.pki-impact-scope__row code { font-size: var(--text-xs); }
.pki-impact-scope button {
  justify-self: start;
  min-height: 2.5rem;
  border: 0;
  background: none;
  font: inherit;
  color: var(--color-primary);
  cursor: pointer;
}
</style>
