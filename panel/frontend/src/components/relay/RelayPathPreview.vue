<template>
  <section class="relay-path" :aria-label="t('infra.relayForm.preview')" data-testid="relay-path-preview">
    <div class="relay-path__route">
      <div class="relay-path__step">
        <span><span class="i-ph-globe" aria-hidden="true"></span>{{ t('infra.relayForm.upstream') }}</span>
        <code>{{ endpoint }}</code>
      </div>
      <span class="i-ph-arrow-right-bold relay-path__arrow" aria-hidden="true"></span>
      <div class="relay-path__step">
        <span><span class="i-ph-hard-drives" aria-hidden="true"></span>{{ t('infra.relayForm.listenOn') }}</span>
        <code v-if="bindHosts.length === 1">{{ local }}</code>
        <code v-else>{{ t('infra.relayForm.bindCount', { count: bindHosts.length }) }} · {{ port }}</code>
      </div>
    </div>
    <div class="relay-path__summary">
      <RelayTransport :transport="quic ? 'QUIC' : 'TLS/TCP'" />
      <span v-if="quic">{{ t(allowFallback ? 'infra.relay.fallbackOnTitle' : 'infra.relay.fallbackOffTitle') }}</span>
      <span v-if="mapping">{{ mapping }}</span>
      <strong v-if="!enabled">{{ t('infra.relayForm.willDisable') }}</strong>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import { buildPublicEndpoint } from './endpointState.mjs'
import RelayTransport from './RelayTransport.vue'

const props = defineProps({
  endpoint: { type: String, required: true },
  bindHosts: { type: Array, required: true },
  port: { type: Number, required: true },
  transport: { type: String, required: true },
  mapping: { type: String, default: '' },
  allowFallback: Boolean,
  enabled: Boolean
})
const { t } = useI18n()
const local = computed(() => buildPublicEndpoint({ public_host: props.bindHosts[0], public_port: props.port }))
const quic = computed(() => props.transport === 'quic')
</script>

<style scoped>
.relay-path {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-2);
  padding: var(--space-3);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  overflow-wrap: break-word;
  word-break: normal;
}
.relay-path__route { display: grid; align-items: center; gap: var(--space-3); grid-template-columns: minmax(0, 1.25fr) auto minmax(0, 1fr); }
.relay-path__step { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); min-width: 0; }
.relay-path__step > span, .relay-path__summary { display: flex; align-items: center; gap: var(--space-1-5); min-width: 0; }
.relay-path__step > span > span { color: var(--color-text-secondary); font-size: 1rem; flex-shrink: 0; }
.relay-path__step code { min-width: 0; max-width: 100%; font: var(--font-medium) var(--text-sm)/1.5 var(--font-mono); color: var(--color-text-primary); }
.relay-path__arrow { color: var(--color-text-tertiary); font-size: 1.125rem; }
.relay-path__summary { flex-wrap: wrap; gap: var(--space-1) var(--space-2); }
.relay-path__summary strong { color: var(--color-warning-text); font-weight: var(--font-medium); }
@media (max-width: 540px) {
  .relay-path__route { grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
  .relay-path__arrow { display: none; }
  .relay-path__step { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); }
  .relay-path__step code { font-size: var(--text-xs); }
}
</style>
