<script setup>
import { computed, ref, watch } from 'vue'
import { fetchPluginDetail } from '../../api/plugins'
import { filterPluginDetailForActor, useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import { pluginImpact } from './pluginImpact'

const props = defineProps({
  detail: { type: Object, default: null },
  pluginId: { type: String, default: '' },
  instanceId: { type: String, default: '' },
  agentId: { type: String, default: '' },
  services: { type: Array, default: () => [] }
})

const { actor, can } = useAccessControl()
const allowed = computed(() => Boolean(actor.value && (can('*') || can('resource.read'))))
const { t } = useI18n()
const remote = ref(null)
const loading = ref(false)
const attempt = ref(0)
defineExpose({ loading })

// The installed plugin is fetched only while reviewing a marketplace upgrade.
// A new selection, closed dialog or account change invalidates the last read.
watch([() => props.pluginId, attempt, () => actor.value, allowed], async ([id], _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  remote.value = null
  loading.value = Boolean(id && allowed.value)
  if (!loading.value) return
  try {
    const data = await fetchPluginDetail(id)
    if (current && data?.plugin?.plugin_id === id) remote.value = data
  } catch {
    // The confirmation must distinguish a failed read from zero references.
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })

const scope = computed(() => {
  if (!allowed.value) return null
  const detail = filterPluginDetailForActor(props.detail || remote.value, actor.value)
  return pluginImpact(detail, {
    agentId: props.agentId,
    instanceId: props.instanceId,
    restricted: !can('*'),
    services: props.services
  })
})
</script>

<template>
  <div class="plugin-impact" data-test="plugin-impact">
    <strong>{{ t('plugins.impact.title') }}</strong>
    <span v-if="loading" role="status">{{ t('plugins.impact.loading') }}</span>
    <div v-else-if="!scope" role="alert">
      {{ t('plugins.impact.unavailable') }}
      <BaseButton v-if="pluginId && allowed" size="sm" variant="ghost" @click="attempt++">{{ t('plugins.common.retry') }}</BaseButton>
    </div>
    <template v-else>
      <details v-if="scope.instances.length || scope.nodes.length || scope.services.length">
        <summary>
          {{ t('plugins.impact.targets', { instances: scope.instances.length, nodes: scope.nodes.length }) }}
          <span v-if="scope.services.length || !scope.partial">{{ t('plugins.impact.services', { count: scope.services.length }) }}</span>
        </summary>
        <ul>
          <li v-for="id in scope.instances" :key="'instance:' + id">{{ t('plugins.impact.instance', { id }) }}</li>
          <li v-for="id in scope.nodes" :key="'node:' + id">{{ t('plugins.impact.node', { id }) }}</li>
          <li v-for="service in scope.services" :key="service.id">
            <RouterLink :to="'/services/' + service.id">{{ t('plugins.common.servicePrefix', { id: service.id }) }} {{ service.name }}</RouterLink>
          </li>
        </ul>
      </details>
      <span v-else-if="!scope.partial">{{ t('plugins.impact.empty') }}</span>
      <small v-if="scope.partial">{{ t('plugins.impact.partial') }}</small>
    </template>
  </div>
</template>

<style scoped>
.plugin-impact {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
  padding-block: var(--space-3);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
  border-block: 1px solid var(--color-border-subtle);
  overflow-wrap: anywhere;
}
.plugin-impact strong { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.plugin-impact summary { cursor: pointer; padding-block: var(--space-1); color: var(--color-primary); }
.plugin-impact summary:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.plugin-impact ul { margin: 0; padding: var(--space-1) 0; list-style: none; max-height: 11rem; overflow: auto; }
.plugin-impact li { padding-block: var(--space-1); }
.plugin-impact a { color: var(--color-primary); }
.plugin-impact small { color: var(--color-warning-text); font-size: var(--text-sm); }
</style>
