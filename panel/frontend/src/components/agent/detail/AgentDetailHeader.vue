<template>
  <header class="agent-detail-header" data-testid="detail-header">
    <div class="agent-detail-header__row">
      <ListBackLink to="/agents" :label="t('agents.detail.backToAgents')" />
      <h1 class="agent-detail-header__name" data-testid="detail-name">{{ agent.name || agent.id || t('agents.page.unnamed') }}</h1>
      <div class="agent-detail-header__actions">
        <BaseIconButton
          data-testid="detail-action-refresh"
          size="md"
          :title="refreshing ? t('agents.detail.refreshingTitle') : t('agents.detail.refreshTitle')"
          :disabled="refreshing"
          @click="$emit('refresh')"
        >
          <span class="i-ph-arrow-clockwise" :class="{ 'agent-detail-header__spin': refreshing }" aria-hidden="true" />
        </BaseIconButton>
        <BaseButton
          v-if="!agent.is_local"
          variant="ghost"
          class="agent-detail-header__edit"
          data-testid="detail-action-edit"
          :title="t('agents.detail.editAction')"
          :aria-label="t('agents.detail.editAction')"
          @click="$emit('edit')"
        >
          <span class="i-ph-pencil-simple" aria-hidden="true" />
          <span class="agent-detail-header__label">{{ t('agents.detail.editShort') }}</span>
        </BaseButton>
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
      <span v-if="agent.is_local" class="agent-detail-header__quiet">{{ t('agents.table.localBadge') }}</span>
      <span v-if="agent.last_apply_status" class="visually-hidden" data-testid="detail-header-sync">{{ syncLabel }}</span>
      <span class="agent-detail-header__quiet" data-testid="detail-header-lastseen">{{ lastSeenText }}</span>
      <span v-if="version && version !== '—' && !needsUpgrade" class="agent-detail-header__version agent-detail-header__quiet" data-testid="detail-header-version">{{ version }}</span>
      <span v-if="domain" class="agent-detail-header__domain">
        <button
          type="button"
          class="agent-detail-header__ddns"
          data-testid="detail-ddns-domain"
          :title="domain.full"
          :aria-label="`${t('agents.ddns.configButtonTitle')} · ${domain.full}`"
          @click="$emit('ddns')"
        >{{ domain.primary }}<template v-if="domain.extraCount"> +{{ domain.extraCount }}</template></button>
        <span
          v-if="ddnsBadge.label !== '—'"
          data-testid="detail-ddns-status"
          :class="['agent-detail-header__ddns-status', `is-${ddnsBadge.tone}`]"
        >{{ ddnsBadge.label }}</span>
      </span>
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
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import { canDeleteAgent, getAgentEndpointDisplay } from '../../../utils/agentHelpers.js'
import AgentStatusBadge from '../../AgentStatusBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import BaseIconButton from '../../base/BaseIconButton.vue'
import BaseMenu from '../../base/BaseMenu.vue'
import CopyButton from '../../common/CopyButton.vue'
import ListBackLink from '../../common/ListBackLink.vue'

const props = defineProps({
  agent: { type: Object, required: true },
  needsUpgrade: { type: Boolean, default: false },
  syncLabel: { type: String, default: '—' },
  lastSeenText: { type: String, default: '' },
  ipv4: { type: String, default: '' },
  ipv6: { type: String, default: '' },
  version: { type: String, default: '—' },
  ddnsBadge: { type: Object, default: () => ({ tone: 'neutral', label: '—' }) },
  refreshing: { type: Boolean, default: false },
})

const emit = defineEmits(['refresh', 'edit', 'ddns', 'delete'])
const { t } = useI18n()

const domain = computed(() => props.agent.ddns_domain?.trim() ? getAgentEndpointDisplay(props.agent) : null)
const menuItems = computed(() => [
  { id: 'ddns', label: t('agents.ddns.configButtonTitle') },
  {
    id: 'delete',
    label: canDeleteAgent(props.agent) ? t('agents.detail.deleteAction') : t('agents.detail.localNodeProtected'),
    danger: true,
    separatorBefore: true,
    disabled: !canDeleteAgent(props.agent),
  },
])

function onMenuSelect(item) {
  if (item.id === 'ddns') emit('ddns')
  else if (item.id === 'delete' && canDeleteAgent(props.agent)) emit('delete')
}
</script>

<style scoped>
.agent-detail-header { min-width: 0; display: grid; gap: var(--space-1-5); }

.agent-detail-header__row,
.agent-detail-header__actions,
.agent-detail-header__meta,
.agent-detail-header__domain,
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
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  line-height: 1.35;
  letter-spacing: -0.025em;
  overflow-wrap: anywhere;
  min-width: 0;
}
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
.agent-detail-header__version,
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
  color: var(--color-primary);
  font: inherit;
  text-align: left;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.agent-detail-header__ddns:hover { text-decoration: underline; }
.agent-detail-header__ddns-status { flex-shrink: 0; color: var(--color-text-muted); }
.agent-detail-header__ddns-status.is-warning { color: var(--color-warning-text); }
.agent-detail-header__ddns-status.is-danger { color: var(--color-danger-text); }
.agent-detail-header__spin { animation: agent-spin 900ms linear infinite; }
@keyframes agent-spin { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) {
  .agent-detail-header__spin { animation: none; }
}

@media (max-width: 640px) {
  .agent-detail-header__name { font-size: var(--text-xl); }
  .agent-detail-header__actions { gap: 0; margin-right: calc(-1 * var(--space-1-5)); }
  .agent-detail-header__row { gap: var(--space-1); }
  .agent-detail-header__edit { width: 2.5rem; padding-inline: 0; font-size: 1rem; }
  .agent-detail-header__label { display: none; }
  .agent-detail-header__ddns { min-height: 2rem; }
}
</style>
