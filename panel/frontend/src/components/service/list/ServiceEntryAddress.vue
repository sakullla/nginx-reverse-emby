<template>
  <div
    class="entry-address"
    :class="{ 'entry-address--card': card }"
    :data-testid="card ? 'service-card-entry' : 'service-row-entry'"
  >
    <span
      v-if="protocol.label"
      class="entry-address__mode"
      :class="[`entry-address__mode--${protocol.tone}`, `entry-address__mode--${protocol.proto}`]"
      :data-protocol="protocol.mode"
      :data-proto="protocol.proto"
      data-testid="service-protocol-badge"
    >{{ protocol.label }}</span><template v-if="protocol.label && address.display">{{ ' ' }}</template>
    <a
      v-if="isWeb && address.copy"
      class="entry-address__link"
      :href="address.copy"
      target="_blank"
      rel="noopener noreferrer"
      :title="address.display"
      :aria-label="`${t('serviceCenter.actions.openEntry')} · ${address.display}`"
      :data-testid="card ? 'service-card-open' : 'service-row-open'"
    >
      <span class="entry-address__text">{{ address.display }}</span>
      <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
    </a>
    <span v-else-if="address.display" class="entry-address__text" :title="address.portOnly ? t('serviceCenter.guide.hostHint') : address.display">{{ address.display }}</span>
    <span v-else class="visually-hidden">{{ t('serviceCenter.common.noAddress') }}</span>
    <CopyButton
      v-if="address.copy"
      class="entry-address__copy"
      :value="address.copy"
      :label="address.portOnly ? t('common.copyPort') : t('ui.copy.copyNamed', { name: t('serviceCenter.fields.entryAddress') })"
      :success-message="address.portOnly ? t('common.portCopied') : ''"
      :data-testid="card ? 'service-card-copy' : 'service-row-copy'"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import CopyButton from '../../common/CopyButton.vue'
import { useI18n } from '../../../i18n'
import { serviceListAccess, serviceProtocolBadge } from './servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  card: { type: Boolean, default: false }
})
const { t } = useI18n()
const isWeb = computed(() => props.service.kind === 'web')
const protocol = computed(() => serviceProtocolBadge(props.service, t))
const address = computed(() => serviceListAccess(props.service, props.agents))
</script>

<style scoped>
.entry-address {
  display: flex;
  align-items: center;
  min-width: 0;
  min-height: 1.25rem;
  gap: var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.25rem;
  font-variant-numeric: tabular-nums;
}

.entry-address__mode {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  height: 1.1875rem;
  padding: 0 0.375rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.015em;
  line-height: 1;
  color: var(--color-text-secondary);
}

.entry-address__mode--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

/* Unified Design System v7 protocol semantic palette */
.entry-address__mode--https {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}

.entry-address__mode--http {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
  color: var(--color-proto-http-text);
}

.entry-address__mode--tcp {
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
  color: var(--color-proto-tcp-text);
}

.entry-address__mode--udp {
  background: var(--color-proto-udp-bg);
  border-color: var(--color-proto-udp-border);
  color: var(--color-proto-udp-text);
}

.entry-address__mode--sni {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}

.entry-address__mode--proxy {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.entry-address__link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  border-radius: var(--radius-sm);
  min-width: 0;
  color: inherit;
  text-decoration: none;
}

.entry-address__link:hover,
.entry-address__link:focus-visible {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.entry-address__link .i-ph-arrow-square-out {
  font-size: 0.8125rem;
  flex-shrink: 0;
}

.entry-address__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
}

.entry-address :deep(.entry-address__copy) {
  height: 1.5rem;
  margin-block: -2px;
  flex-shrink: 0;
}

.entry-address--card {
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  padding: var(--space-1-5) var(--space-2);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  min-height: 2rem;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.entry-address--card:hover,
.entry-address--card:focus-within {
  border-color: var(--color-border-default);
  background: var(--color-bg-hover);
}

.entry-address--card .entry-address__text {
  overflow-wrap: anywhere;
  white-space: normal;
  color: var(--color-text-primary);
}

.entry-address--card :deep(.entry-address__copy) {
  width: 1.625rem;
  height: 1.625rem;
  margin: 0;
  margin-inline-start: auto;
}

@container svc-list (max-width: 42rem) {
  .entry-address {
    font-size: var(--text-xs);
    gap: var(--space-1-5);
    min-height: 1.75rem;
  }

  .entry-address__link { min-height: 2rem; }
  .entry-address__link .i-ph-arrow-square-out { display: none; }
  .entry-address :deep(.entry-address__copy) {
    height: 2rem;
    width: 2rem;
    margin-block: 0;
  }
}
</style>
