<template>
  <header class="agent-detail-header" data-testid="detail-header">
    <div class="agent-detail-header__row">
      <ListBackLink to="/agents" :label="t('agents.detail.backToAgents')" />
      <h1 class="agent-detail-header__name" data-testid="detail-name">{{ agent.name || agent.id || t('agents.page.unnamed') }}</h1>
      <div class="agent-detail-header__actions">
        <BaseMenu
          data-testid="detail-action-more"
          variant="icon"
          :aria-label="t('common.moreActions')"
          :items="menuItems"
          @select="onMenuSelect"
        />
      </div>
    </div>

    <div class="agent-detail-header__meta" data-testid="detail-header-badges">
      <AgentStatusBadge :agent="agent" />
      <span v-if="agent.last_apply_status" class="visually-hidden" data-testid="detail-header-sync">{{ syncLabel }}</span>
      <span v-if="offline" class="agent-detail-header__quiet" data-testid="detail-header-lastseen">{{ lastSeenText }}</span>
      <span v-if="ipv4 || ipv6" class="agent-detail-header__addresses" data-testid="detail-info-ip">
        <span v-if="ipv4" class="agent-detail-header__address" data-testid="detail-header-ipv4">
          <span data-testid="detail-info-ipv4">{{ ipv4 }}</span>
          <CopyButton
            :value="ipv4"
            :label="t('agents.detail.metrics.copyIpv4')"
            :success-message="t('agents.detail.metrics.copiedIpv4')"
            data-testid="detail-copy-ipv4"
          />
        </span>
        <span v-if="ipv6" class="agent-detail-header__address">
          <span data-testid="detail-info-ipv6">{{ ipv6 }}</span>
          <CopyButton
            :value="ipv6"
            :label="t('agents.detail.metrics.copyIpv6')"
            :success-message="t('agents.detail.metrics.copiedIpv6')"
            data-testid="detail-copy-ipv6"
          />
        </span>
      </span>
      <span v-else-if="endpoint" class="agent-detail-header__address" :title="endpoint.full" data-testid="detail-header-endpoint">
        {{ endpoint.primary }}<template v-if="endpoint.extraCount"> +{{ endpoint.extraCount }}</template>
      </span>
      <button
        v-if="agent.ddns_domain && ddnsBadge.tone === 'danger'"
        type="button"
        class="agent-detail-header__ddns"
        data-testid="detail-ddns-status"
        :title="agent.ddns_domain"
        @click="$emit('ddns')"
      >DDNS {{ ddnsBadge.label }}</button>
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import { canDeleteAgent, getAgentEndpointDisplay, getAgentStatus } from '../../../utils/agentHelpers.js'
import AgentStatusBadge from '../../AgentStatusBadge.vue'
import BaseMenu from '../../base/BaseMenu.vue'
import CopyButton from '../../common/CopyButton.vue'
import ListBackLink from '../../common/ListBackLink.vue'

const props = defineProps({
  agent: { type: Object, required: true },
  syncLabel: { type: String, default: '—' },
  lastSeenText: { type: String, default: '' },
  ipv4: { type: String, default: '' },
  ipv6: { type: String, default: '' },
  ddnsBadge: { type: Object, default: () => ({ tone: 'neutral', label: '—' }) },
  refreshing: { type: Boolean, default: false },
})

const emit = defineEmits(['refresh', 'edit', 'ddns', 'delete'])
const { t } = useI18n()

const offline = computed(() => getAgentStatus(props.agent) === 'offline')
// Without a reported IP the node keeps the address shown in the list.
const endpoint = computed(() => {
  const display = getAgentEndpointDisplay(props.agent)
  return display.primary === '—' ? null : display
})
const menuItems = computed(() => [
  ...(props.agent.is_local ? [] : [{ id: 'edit', label: t('agents.detail.editAction') }]),
  { id: 'ddns', label: t('agents.ddns.configButtonTitle') },
  {
    id: 'refresh',
    label: props.refreshing ? t('agents.detail.refreshingTitle') : t('agents.detail.refreshTitle'),
    disabled: props.refreshing,
  },
  {
    id: 'delete',
    label: canDeleteAgent(props.agent) ? t('agents.detail.deleteAction') : t('agents.detail.localNodeProtected'),
    danger: true,
    separatorBefore: true,
    disabled: !canDeleteAgent(props.agent),
  },
])

function onMenuSelect(item) {
  if (item.id === 'delete' && !canDeleteAgent(props.agent)) return
  emit(item.id)
}
</script>

<style scoped>
.agent-detail-header { min-width: 0; display: grid; gap: var(--space-1-5); }

.agent-detail-header__row,
.agent-detail-header__actions,
.agent-detail-header__meta,
.agent-detail-header__addresses,
.agent-detail-header__address {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-detail-header__name {
  margin: 0;
  color: var(--color-text-primary);
  font-size: clamp(1.25rem, 1.75vw, 1.5rem);
  font-weight: var(--font-semibold);
  line-height: var(--leading-tight);
  letter-spacing: -0.025em;
  overflow-wrap: anywhere;
  min-width: 0;
}
.agent-detail-header__row { gap: var(--space-2); }
.agent-detail-header__actions { margin-left: auto; flex-shrink: 0; gap: var(--space-1); }
.agent-detail-header__meta,
.agent-detail-header__addresses {
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}
.agent-detail-header__quiet { color: var(--color-text-muted); }
.agent-detail-header__address { font-family: var(--font-mono); }
.agent-detail-header__address :deep(.copy-btn) {
  opacity: 0.56;
  transition: opacity var(--duration-fast) var(--ease-default);
}
.agent-detail-header__address:hover :deep(.copy-btn),
.agent-detail-header__address:focus-within :deep(.copy-btn) {
  opacity: 1;
}
.agent-detail-header__ddns {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-danger-text);
  font: inherit;
  text-align: left;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.agent-detail-header__ddns:hover { text-decoration: underline; }
@media (max-width: 640px) {
  .agent-detail-header__actions { gap: 0; margin-right: calc(-1 * var(--space-1-5)); }
  .agent-detail-header__row { gap: var(--space-1); }
  .agent-detail-header__ddns { min-height: 2rem; }
}
</style>
