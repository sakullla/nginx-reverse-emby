<template>
  <PageHeader
    class="agent-detail-header"
    :title="agentTitle"
    compact
    inline-actions
    data-testid="detail-header"
  >
    <template #leading>
      <ListBackLink to="/agents" :label="t('agents.detail.backToAgents')" />
    </template>

    <template #badge>
      <span class="agent-detail-header__badges" data-testid="detail-header-badges">
        <AgentStatusBadge :agent="agent" />
        <span v-if="['pending', 'failed'].includes(getAgentStatus(agent))" class="agent-detail-header__quiet">{{ t('agents.impact.online') }}</span>
        <span v-if="syncLabel && syncLabel !== '—'" :class="offline || getAgentStatus(agent) === 'online' ? 'agent-detail-header__quiet' : 'visually-hidden'" data-testid="detail-header-sync">{{ syncLabel }}</span>
      </span>
    </template>

    <template v-if="hasMeta" #meta>
      <div class="agent-detail-header__meta">
        <code v-if="agentTitle !== agent.id" class="agent-detail-header__id">{{ agent.id }}</code>
        <span v-if="offline" class="agent-detail-header__quiet" data-testid="detail-header-lastseen">{{ lastSeenText }}</span>
        <span v-if="ipv4 || ipv6" class="agent-detail-header__addresses" data-testid="detail-info-ip">
          <span v-if="ipv4" class="agent-detail-header__address" data-testid="detail-header-ipv4">
            <span class="agent-detail-header__addr-text" data-testid="detail-info-ipv4"><template v-for="(part, idx) in breakableUrl(ipv4)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            <CopyButton
              :value="ipv4"
              :label="t('agents.detail.metrics.copyIpv4')"
              :success-message="t('agents.detail.metrics.copiedIpv4')"
              data-testid="detail-copy-ipv4"
            />
          </span>
          <span v-if="ipv6" class="agent-detail-header__address">
            <span class="agent-detail-header__addr-text" data-testid="detail-info-ipv6"><template v-for="(part, idx) in breakableUrl(ipv6)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            <CopyButton
              :value="ipv6"
              :label="t('agents.detail.metrics.copyIpv6')"
              :success-message="t('agents.detail.metrics.copiedIpv6')"
              data-testid="detail-copy-ipv6"
            />
          </span>
        </span>
        <span v-else-if="endpoint" class="agent-detail-header__address" :title="endpoint.full" data-testid="detail-header-endpoint">
          <span class="agent-detail-header__addr-text"><template v-for="(part, idx) in breakableUrl(endpoint.primary)" :key="idx"><wbr v-if="idx" />{{ part }}</template><template v-if="endpoint.extraCount"> +{{ endpoint.extraCount }}</template></span>
        </span>
        <button
          v-if="ddnsFailed && canWrite"
          type="button"
          class="agent-detail-header__ddns"
          data-testid="detail-ddns-status"
          :title="agent.ddns_domain"
          @click="$emit('ddns')"
        >DDNS {{ ddnsBadge.label }}</button>
        <span v-else-if="ddnsFailed" class="agent-detail-header__ddns">DDNS {{ ddnsBadge.label }}</span>
      </div>
    </template>

    <template #actions>
      <BaseButton
        variant="ghost"
        size="sm"
        class="agent-detail-header__refresh"
        :disabled="refreshing"
        :loading="refreshing"
        :aria-label="refreshing ? t('agents.detail.refreshingTitle') : t('agents.detail.refreshTitle')"
        :title="refreshing ? t('agents.detail.refreshingTitle') : t('agents.detail.refreshTitle')"
        data-testid="detail-action-refresh"
        @click="$emit('refresh')"
      >
        <span v-if="!refreshing" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
      </BaseButton>
      <BaseMenu
        v-if="canWrite"
        data-testid="detail-action-more"
        variant="icon"
        :aria-label="t('common.moreActions')"
        :items="menuItems"
        @select="onMenuSelect"
      />
    </template>
  </PageHeader>
</template>

<script setup>
import { computed } from 'vue'
import { useResourceAccess } from '../../../context/resourceAccess.js'
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { useI18n } from '../../../i18n/index.js'
import { canDeleteAgent, getAgentEndpointDisplay, getAgentStatus } from '../../../utils/agentHelpers.js'
import AgentStatusBadge from '../../AgentStatusBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import BaseMenu from '../../base/BaseMenu.vue'
import PageHeader from '../../base/PageHeader.vue'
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
const { canWrite } = useResourceAccess()

const agentTitle = computed(() => props.agent.name || props.agent.id || t('agents.page.unnamed'))
const offline = computed(() => getAgentStatus(props.agent) === 'offline')
const ddnsFailed = computed(() => Boolean(props.agent.ddns_domain && props.ddnsBadge.tone === 'danger'))
// Without a reported IP the node keeps the address shown in the list.
const endpoint = computed(() => {
  const display = getAgentEndpointDisplay(props.agent)
  return display.primary === '—' ? null : display
})
const hasMeta = computed(() => Boolean(agentTitle.value !== props.agent.id || offline.value || props.ipv4 || props.ipv6 || endpoint.value || ddnsFailed.value))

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
  if (!canWrite.value) return
  if (item.id === 'delete' && !canDeleteAgent(props.agent)) return
  emit(item.id)
}
</script>

<style scoped>
.agent-detail-header__id {
  max-width: 100%;
  overflow-wrap: anywhere;
  user-select: all;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.agent-detail-header {
  margin-bottom: 0;
  row-gap: var(--space-2);
}

.agent-detail-header :deep(.page-header__main) {
  max-width: 100%;
}

.agent-detail-header :deep(.page-header__title-row) {
  flex-wrap: wrap;
}

.agent-detail-header :deep(.page-header__title) {
  max-width: calc(100% - 3rem);
}

.agent-detail-header :deep(.page-header__meta) {
  margin-top: 0;
}

.agent-detail-header__badges {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
  align-items: center;
  min-width: 0;
}

.agent-detail-header__meta,
.agent-detail-header__addresses,
.agent-detail-header__address {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-detail-header__meta,
.agent-detail-header__addresses {
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: break-word;
  word-break: normal;
}

.agent-detail-header__quiet {
  color: var(--color-text-muted);
}

.agent-detail-header__address {
  font-family: var(--font-mono);
}

.agent-detail-header__addr-text {
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}

.agent-detail-header__address :deep(.copy-btn) {
  opacity: 0.56;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.agent-detail-header__address:hover :deep(.copy-btn),
.agent-detail-header__address:focus-within :deep(.copy-btn) {
  opacity: 1;
}

.agent-detail-header__refresh {
  min-width: 2rem;
  padding-inline: var(--space-1-5);
  color: var(--color-text-secondary);
}

.agent-detail-header__refresh:hover:not(:disabled) {
  color: var(--color-text-primary);
}

.agent-detail-header__ddns {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-danger-text);
  font: inherit;
  text-align: left;
  overflow-wrap: break-word;
  word-break: normal;
  cursor: pointer;
}

.agent-detail-header__ddns:hover {
  text-decoration: underline;
}

@media (max-width: 640px) {
  .agent-detail-header :deep(.page-header__title-row) {
    gap: var(--space-1-5) var(--space-2);
  }

  .agent-detail-header__ddns {
    min-height: 2rem;
  }
}
</style>
