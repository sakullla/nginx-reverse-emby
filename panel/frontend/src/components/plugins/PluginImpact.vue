<script setup>
import { computed, ref, watch } from 'vue'
import { fetchPluginDetail } from '../../api/plugins'
import { filterPluginDetailForActor, useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import BaseInput from '../base/BaseInput.vue'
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
const search = ref('')
defineExpose({ loading })

// Recheck the scope for marketplace upgrades, retries and limited accounts.
// A previous account's detail and service labels must not survive a change.
const id = computed(() => props.pluginId || props.detail?.plugin?.plugin_id)
const initialActor = actor.value
const useRemote = computed(() => Boolean(props.pluginId || attempt.value || !actor.value || !can('*') || actor.value !== initialActor))
watch([id, attempt, () => actor.value, allowed, useRemote], async ([id], _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  remote.value = null
  search.value = ''
  loading.value = Boolean(id && allowed.value && useRemote.value)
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
  const detail = filterPluginDetailForActor(useRemote.value ? remote.value : props.detail, actor.value)
  return pluginImpact(detail, {
    agentId: props.agentId,
    instanceId: props.instanceId,
    restricted: !can('*'),
    services: actor.value === initialActor ? props.services : []
  })
})

const references = computed(() => {
  const current = scope.value
  if (!current) return []
  return [
    ...current.instances.map(id => ({ key: 'instance:' + id, label: t('plugins.impact.instance', { id }) })),
    ...current.nodes.map(id => ({ key: 'node:' + id, label: t('plugins.impact.node', { id }) })),
    ...current.services.map(({ id, name }) => ({
      key: 'service:' + id, to: '/services/' + id,
      label: [t('plugins.common.servicePrefix', { id }), name].filter(Boolean).join(' ')
    }))
  ]
})
const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  return q ? references.value.filter(item => item.label.toLowerCase().includes(q)) : references.value
})
</script>

<template>
  <div class="plugin-impact" data-test="plugin-impact">
    <strong>{{ t('plugins.impact.title') }}</strong>
    <span v-if="loading" role="status">{{ t('plugins.impact.loading') }}</span>
    <div v-else-if="!scope" role="alert">
      {{ t('plugins.impact.unavailable') }}
      <BaseButton v-if="id && allowed" size="sm" variant="ghost" @click="attempt++">{{ t('plugins.common.retry') }}</BaseButton>
    </div>
    <template v-else>
      <details v-if="scope.instances.length || scope.nodes.length || scope.services.length">
        <summary>
          {{ t('plugins.impact.targets', { instances: scope.instances.length, nodes: scope.nodes.length }) }}
          <span v-if="scope.services.length || !scope.partial">{{ t('plugins.impact.services', { count: scope.services.length }) }}</span>
        </summary>
        <BaseInput
          v-if="references.length > 8"
          v-model="search"
          input-type="search"
          autocomplete="off"
          size="sm"
          :aria-label="t('plugins.impact.find')"
          :placeholder="t('plugins.impact.find')"
        />
        <span v-if="search.trim()" role="status">{{ t('plugins.impact.matches', { count: filtered.length }) }}</span>
        <ul v-if="filtered.length">
          <li v-for="item in filtered" :key="item.key">
            <RouterLink v-if="item.to" :to="item.to">{{ item.label }}</RouterLink>
            <template v-else>{{ item.label }}</template>
          </li>
        </ul>
      </details>
      <span v-else-if="!scope.partial">{{ t('plugins.impact.empty') }}</span>
      <small v-if="scope.partial">
        {{ t('plugins.impact.partial') }}
        <BaseButton v-if="id && allowed" size="sm" variant="ghost" @click="attempt++">{{ t('plugins.common.retry') }}</BaseButton>
      </small>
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
.plugin-impact :deep(.base-input) { margin-block: var(--space-2); }
.plugin-impact a:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: -1px; }
.plugin-impact a { color: var(--color-primary); }
.plugin-impact small { color: var(--color-warning-text); font-size: var(--text-sm); }
</style>
