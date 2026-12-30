<template>
  <div class="relay-endpoint" :class="{ 'relay-endpoint--card': card }">
    <div class="relay-endpoint__address">
      <code v-if="row.endpoint" :title="row.endpoint">{{ row.endpoint }}</code>
      <span v-else class="relay-endpoint__hint">{{ t('infra.relay.noEndpoint') }}</span>
      <CopyButton
        v-if="row.endpoint && !selectable"
        :value="row.endpoint"
        :label="t('infra.relay.copyEndpointLabel')"
        :success-message="t('infra.relay.copyEndpointSuccess')"
        data-testid="relay-copy-endpoint"
      />
    </div>
    <span v-if="row.portMapping" class="relay-endpoint__hint" data-testid="relay-listen-port">
      <span class="i-ph-arrow-elbow-down-right" aria-hidden="true"></span>
      {{ t('infra.relay.localPort', { port: row.portMapping }) }}
    </span>
  </div>
</template>

<script setup>
import CopyButton from '../common/CopyButton.vue'
import { useI18n } from '../../i18n'

defineProps({ row: { type: Object, required: true }, selectable: Boolean, card: Boolean })
const { t } = useI18n()
</script>

<style scoped>
.relay-endpoint { min-width: 0; display: grid; }
.relay-endpoint--card {
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}
.relay-endpoint__address,
.relay-endpoint__hint {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}
.relay-endpoint__address { min-height: 1.75rem; }
.relay-endpoint--card .relay-endpoint__address { justify-content: space-between; }
.relay-endpoint__address code {
  color: var(--color-text-primary);
  font: var(--text-sm)/1.5 var(--font-mono);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.relay-endpoint__hint { color: var(--color-text-secondary); font-size: var(--text-xs); line-height: 1.55; }
.relay-endpoint__hint span { flex-shrink: 0; }
</style>
