<template>
  <p class="svc-address">
    <span>{{ address.protocol.toUpperCase() }}</span>
    <bdi>{{ address.host }}</bdi>
    <span>{{ t('serviceFields.webEntry.port', { port: address.port }) }}</span>
    <bdi v-if="address.path && address.path !== '/'">{{ address.path }}</bdi>
  </p>
</template>

<script setup>
import { useI18n } from '../../../i18n'

defineProps({ address: { type: Object, required: true } })
const { t } = useI18n()
</script>

<style scoped>
.svc-address {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  min-width: 0;
  gap: var(--space-1) var(--space-3);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.svc-address bdi { user-select: all; }
</style>
