<template>
  <div
    class="entry-address"
    :class="{ 'entry-address--card': card }"
    :data-testid="card ? 'service-card-entry' : 'service-row-entry'"
  >
    <span
      v-if="protocol.label"
      class="entry-address__mode"
      :class="`entry-address__mode--${protocol.tone}`"
      :data-protocol="protocol.mode"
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
  height: 1.0625rem;
  padding: 0 0.3125rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.02em;
  line-height: 1;
  color: var(--color-text-secondary);
}

.entry-address__mode--info {
  background: var(--color-info-soft);
  border-color: var(--color-info-border);
  color: var(--color-info-text);
}

.entry-address__mode--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.entry-address__mode--primary {
  background: var(--color-primary-50);
  border-color: var(--color-primary-200);
  color: var(--color-primary);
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
  padding: 0;
  background: transparent;
  border-radius: 0;
  min-height: 1.5rem;
}

.entry-address--card .entry-address__text {
  overflow-wrap: anywhere;
  white-space: normal;
}

.entry-address--card :deep(.entry-address__copy) {
  width: 1.75rem;
  height: 1.75rem;
  margin: 0;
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
