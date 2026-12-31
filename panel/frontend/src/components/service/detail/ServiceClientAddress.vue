<template>
  <div class="service-access" :class="{ 'service-access--unknown': !access.copy, 'service-access--local': access.loopback }">
    <span v-if="service.kind === 'port'" class="service-access__protocol">{{ protocol.label }}</span>
    <CopyField
      v-if="access.copy"
      :value="access.copy"
      :label="t('serviceCenter.fields.entryAddress')"
      inline
      wrap
      mono
      :data-testid="prefix + '-entry-copy'"
    />
    <span v-else-if="service.kind === 'port'" class="service-access__port">
      <span>{{ access.display || t('serviceCenter.common.noAddress') }}</span>
      <CopyButton
        v-if="access.ports"
        :value="access.ports"
        :label="t('common.copyPort')"
        :success-message="t('common.portCopied')"
        :data-testid="prefix + '-port-copy'"
      />
      <RouterLink
        v-if="service.entry_agent_id"
        :to="serviceAgentRoute(service, service.entry_agent_id)"
        :data-testid="prefix + '-open-entry-node'"
      >{{ t('serviceCenter.healthStrip.openNode') }}</RouterLink>
    </span>
    <span v-if="access.loopback" class="service-access__scope" :title="t('serviceCenter.guide.loopbackHint')">
      {{ t('serviceCenter.guide.loopbackLabel') }}
    </span>
    <a
      v-if="openHref"
      class="service-access__open"
      :href="openHref"
      target="_blank"
      rel="noopener noreferrer"
      :data-testid="prefix + '-open-entry'"
    >
      {{ t('serviceCenter.actions.open') }}
      <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
    </a>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../../i18n'
import { CopyField } from '../../base'
import CopyButton from '../../common/CopyButton.vue'
import { serviceAgentRoute, serviceClientAddress, serviceProtocolBadge } from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  prefix: { type: String, required: true }
})

const { t } = useI18n()
const protocol = computed(() => serviceProtocolBadge(props.service, t))
const access = computed(() => serviceClientAddress(props.service, props.agents, t))
const openHref = computed(() => props.service.kind === 'web' && !access.value.loopback ? access.value.copy : '')
</script>

<style scoped>
.service-access {
  overflow-wrap: break-word;
  word-break: normal;
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  max-width: 100%;
  font-variant-numeric: tabular-nums;
}

.service-access--local { flex-wrap: wrap; }

.service-access :deep(.copy-field) {
  min-width: 0;
  max-width: 100%;
}

.service-access__protocol {
  flex-shrink: 0;
  white-space: nowrap;
  padding: 0.125rem var(--space-1-5);
  font: var(--font-medium) var(--text-xs)/1.4 var(--font-mono);
  border-radius: var(--radius-xs);
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
}

.service-access__scope {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.service-access--unknown .service-access__protocol {
  align-self: flex-start;
  margin-block-start: var(--space-1);
}

.service-access__port {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.service-access > span > a {
  display: inline-flex;
  margin-inline-start: var(--space-1);
  color: var(--color-primary);
  padding-block: var(--space-1-5);
}

.service-access__open {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  flex-shrink: 0;
  min-height: 1.75rem;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.service-access__open:hover {
  background: var(--color-primary-100);
}

.service-access :deep(.copy-field__value) {
  overflow-wrap: break-word;
  word-break: normal;
  white-space: normal;
  line-height: 1.5;
}

@media (max-width: 640px) {
  .service-access__open { min-height: 2.25rem; }
  .service-access { gap: var(--space-1); }
}
</style>
