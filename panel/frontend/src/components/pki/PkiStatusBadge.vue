<template>
  <StatusPill :status="tone" :label="label" :size="size" />
</template>

<script setup>
import { computed } from 'vue'
import StatusPill from '../base/StatusPill.vue'

const props = defineProps({
  status: { type: [String, null], default: '' },
  label: { type: String, default: '' },
  size: {
    type: String,
    default: 'sm',
    validator: (v) => ['sm', 'md'].includes(v),
  },
})

const tone = computed(() => {
  const value = String(props.status || '').toLowerCase()
  if (['active', 'healthy', 'succeeded', 'success'].includes(value)) return 'success'
  if (['failed', 'revoked', 'critical', 'unavailable', 'failed_closed', 'rejected', 'expired'].includes(value)) return 'danger'
  if (['blocked', 'warning', 'degraded'].includes(value)) return 'warning'
  if (['primary', 'info', 'running', 'accepted', 'prepared', 'retiring', 'renewing', 'rotating', 'overlapping'].includes(value)) return 'info'
  return 'neutral'
})
</script>
