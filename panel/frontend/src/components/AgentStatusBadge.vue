<template>
  <StatusPill class="agent-status-badge" :class="`agent-status-badge--${tone}`" :status="status" />
</template>

<script setup>
import { computed } from 'vue'
import StatusPill from './base/StatusPill.vue'
import { getAgentStatus } from '../utils/agentHelpers.js'
import { nodeStatusId, statusTone } from '../utils/statusSemantics.js'

const props = defineProps({
  agent: { type: Object, required: true },
})

const status = computed(() => nodeStatusId(getAgentStatus(props.agent)))
const tone = computed(() => statusTone(status.value))
</script>

<style scoped>
.agent-status-badge { flex-shrink: 0; }
</style>
