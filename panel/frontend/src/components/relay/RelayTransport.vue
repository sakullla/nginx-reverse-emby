<template>
  <span class="relay-protocol" :data-transport="transport === 'QUIC' ? 'quic' : 'tls'">
    <span :class="transport === 'QUIC' ? 'i-ph-lightning-fill' : 'i-ph-lock-key-fill'" aria-hidden="true"></span>
    {{ transport }}
  </span>
</template>

<script setup>
defineProps({ transport: { type: String, required: true } })
</script>

<style scoped>
.relay-protocol {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  min-height: 1.25rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-sm);
  color: var(--color-info-text);
  background: var(--color-info-subtle);
  font: var(--font-semibold) 0.6875rem/1.4 var(--font-mono);
  white-space: nowrap;
}
.relay-protocol[data-transport="quic"] { color: var(--color-success-text); background: var(--color-success-subtle); }
.relay-protocol > span { font-size: 0.8125rem; }
</style>
