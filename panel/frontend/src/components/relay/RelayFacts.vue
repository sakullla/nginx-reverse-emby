<template>
  <span class="relay-facts">
    <span>{{ row.transport }}</span>
    <span v-if="row.options">{{ row.options }}</span>
    <span>{{ row.trust }}</span>
    <RouterLink
      v-if="row.listener.certificate_id"
      :to="{ path: '/certs', query: { search: '#id=' + row.listener.certificate_id } }"
      @click.stop
    >{{ row.certificate }}</RouterLink>
    <span v-else>{{ row.certificate }}</span>
    <span>#{{ row.listener.id }}</span>
  </span>
</template>

<script setup>
import { RouterLink } from 'vue-router'

// Transport, trust, certificate and id of one listener (see presentListener).
defineProps({ row: { type: Object, required: true } })
</script>

<style scoped>
.relay-facts {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-4);
}

.relay-facts a { color: var(--color-primary); text-decoration: none; }
.relay-facts a:hover { text-decoration: underline; }
</style>
