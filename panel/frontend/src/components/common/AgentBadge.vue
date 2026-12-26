<template>
  <span v-if="label && plain" class="agent-badge" :title="titleText">{{ label }}</span>
  <BaseBadge
    v-else-if="label"
    class="agent-badge"
    tone="neutral"
    subtone="secondary"
    size="sm"
    :title="titleText"
  >
    {{ label }}
  </BaseBadge>
</template>

<script setup>
import { computed } from 'vue'
import BaseBadge from '../base/BaseBadge.vue'
import { locale } from '../../i18n/index.js'

const props = defineProps({
  plain: { type: Boolean, default: false },
  /** Resource item that may carry agent_name / agent_id from list APIs. */
  item: { type: Object, default: null },
  /** Optional page-selected agent fallback when item lacks ownership fields. */
  agent: { type: Object, default: null },
  agentName: { type: [String, Number], default: '' },
  agentId: { type: [String, Number], default: '' },
})

function firstNonEmpty(...values) {
  for (const value of values) {
    if (value == null) continue
    const text = String(value).trim()
    if (text) return text
  }
  return ''
}

const resolvedName = computed(() => firstNonEmpty(
  props.agentName,
  props.item?.agent_name,
  props.agent?.name,
))

const resolvedId = computed(() => firstNonEmpty(
  props.agentId,
  props.item?.agent_id,
  props.agent?.id,
))

const label = computed(() => resolvedName.value || resolvedId.value || '')

const titleText = computed(() => {
  const prefix = locale.value === 'en-US' ? 'Node' : '节点'
  if (resolvedName.value && resolvedId.value && resolvedName.value !== resolvedId.value) {
    return `${prefix} ${resolvedName.value} (${resolvedId.value})`
  }
  if (label.value) return `${prefix} ${label.value}`
  return prefix
})
</script>
