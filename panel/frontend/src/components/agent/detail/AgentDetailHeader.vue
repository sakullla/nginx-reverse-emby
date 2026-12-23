<template>
  <header class="agent-detail-header" data-testid="detail-header">
    <RouterLink to="/agents" class="agent-detail-header__back">
      <span class="i-ph-arrow-left" aria-hidden="true"></span>
      {{ t('agents.detail.backToAgents') }}
    </RouterLink>

    <div class="agent-detail-header__row">
      <div class="agent-detail-header__identity">
        <div class="agent-detail-header__title-row">
          <span class="agent-detail-header__icon" aria-hidden="true">
            <span :class="agent.is_local ? 'i-ph-house-line' : 'i-ph-hard-drives'"></span>
          </span>
          <h1 class="agent-detail-header__name" data-testid="detail-name">{{ agent.name }}</h1>
          <span class="agent-detail-header__badges" data-testid="detail-header-badges">
            <BaseBadge :tone="agent.is_local ? 'primary' : 'neutral'" subtone="secondary" size="sm">
              {{ agent.is_local ? t('agents.table.localBadge') : t('agents.table.remoteBadge') }}
            </BaseBadge>
            <AgentStatusBadge :agent="agent" />
            <StatusPill v-if="needsUpgrade" status="blocked" size="sm" data-testid="detail-needs-upgrade-badge" />
            <BaseBadge v-if="agent.last_apply_status" :tone="syncTone" size="sm" data-testid="detail-header-sync">{{ syncLabel }}</BaseBadge>
          </span>
        </div>
        <div class="agent-detail-header__meta">
          <span data-testid="detail-header-lastseen">{{ lastSeenText }}</span>
          <template v-if="agent.ddns_domain">
            <span class="agent-detail-header__sep" aria-hidden="true">·</span>
            <button
              type="button"
              class="agent-detail-header__ddns"
              data-testid="detail-ddns-domain"
              :title="t('agents.ddns.configButtonTitle')"
              @click="$emit('ddns')"
            >{{ agent.ddns_domain }}</button>
            <BaseBadge :tone="ddnsBadge.tone" size="sm" data-testid="detail-ddns-status">{{ ddnsBadge.label }}</BaseBadge>
          </template>
          <template v-if="ipv4">
            <span class="agent-detail-header__sep" aria-hidden="true">·</span>
            <span class="agent-detail-header__mono" data-testid="detail-header-ipv4">IPv4 {{ ipv4 }}</span>
          </template>
          <span class="agent-detail-header__sep" aria-hidden="true">·</span>
          <span class="agent-detail-header__mono" data-testid="detail-header-version">{{ version }}</span>
        </div>
      </div>

      <div class="agent-detail-header__actions">
        <BaseIconButton
          data-testid="detail-action-refresh"
          :title="refreshing ? t('agents.detail.refreshingTitle') : t('agents.detail.refreshTitle')"
          :disabled="refreshing"
          @click="$emit('refresh')"
        >
          <span class="i-ph-arrow-clockwise" :class="{ 'agent-detail-header__spin': refreshing }" aria-hidden="true" />
        </BaseIconButton>
        <BaseButton
          v-if="!agent.is_local"
          variant="secondary"
          size="sm"
          data-testid="detail-action-edit"
          :title="t('agents.detail.editAction')"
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
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import AgentStatusBadge from '../../AgentStatusBadge.vue'
import BaseBadge from '../../base/BaseBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import BaseIconButton from '../../base/BaseIconButton.vue'
import BaseMenu from '../../base/BaseMenu.vue'
import StatusPill from '../../base/StatusPill.vue'

// Node detail page header: name, status/upgrade/sync badges, a one-line meta
// summary and the node actions (refresh, edit, More: DDNS and delete — delete
// is disabled for the local node).
const props = defineProps({
  agent: { type: Object, required: true },
  needsUpgrade: { type: Boolean, default: false },
  syncTone: { type: String, default: 'neutral' },
  syncLabel: { type: String, default: '—' },
  lastSeenText: { type: String, default: '' },
  ipv4: { type: String, default: '' },
  version: { type: String, default: '—' },
  ddnsBadge: { type: Object, default: () => ({ tone: 'neutral', label: '—' }) },
  refreshing: { type: Boolean, default: false },
})

const emit = defineEmits(['refresh', 'edit', 'ddns', 'delete'])

const { t } = useI18n()

const menuItems = computed(() => [
  { id: 'ddns', label: t('agents.ddns.configButtonTitle') },
  {
    id: 'delete',
    label: props.agent?.is_local ? t('agents.detail.localNodeProtected') : t('agents.detail.deleteAction'),
    danger: true,
    separatorBefore: true,
    disabled: Boolean(props.agent?.is_local),
  },
])

function onMenuSelect(item) {
  if (item.id === 'ddns') emit('ddns')
  else if (item.id === 'delete' && !props.agent?.is_local) emit('delete')
}
</script>

<style scoped>
.agent-detail-header {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}

.agent-detail-header__back {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  justify-self: start;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-decoration: none;
  border-radius: var(--radius-sm);
}

.agent-detail-header__back:hover {
  color: var(--color-primary);
}

.agent-detail-header__back:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-detail-header__row {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--space-4);
  min-width: 0;
}

.agent-detail-header__identity {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-detail-header__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-3);
  min-width: 0;
}

.agent-detail-header__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border: 1px solid color-mix(in srgb, var(--color-primary) 18%, var(--color-border-subtle));
  border-radius: var(--radius-lg);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 1.25rem;
}

.agent-detail-header__name {
  min-width: 0;
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.025em;
  line-height: var(--leading-tight);
}

.agent-detail-header__badges {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.agent-detail-header__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.agent-detail-header__sep {
  color: var(--color-text-muted);
}

.agent-detail-header__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.agent-detail-header__ddns {
  max-width: 16rem;
  padding: 0;
  overflow: hidden;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

.agent-detail-header__ddns:hover {
  text-decoration: underline;
}

.agent-detail-header__ddns:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-detail-header__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  flex-shrink: 0;
}

.agent-detail-header__spin {
  animation: agent-detail-spin 0.9s linear infinite;
}

@keyframes agent-detail-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .agent-detail-header__spin {
    animation: none;
  }
}

@media (max-width: 760px) {
  .agent-detail-header__row {
    flex-direction: column;
    align-items: stretch;
    gap: var(--space-3);
  }

  .agent-detail-header__actions {
    justify-content: flex-start;
  }
}

@media (max-width: 640px) {
  .agent-detail-header {
    padding: var(--space-3-5) var(--space-4);
  }

  .agent-detail-header__name {
    font-size: var(--text-xl);
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .agent-detail-header__icon {
    width: 2rem;
    height: 2rem;
    font-size: 1rem;
  }

  .agent-detail-header__ddns {
    max-width: 11rem;
  }
}
</style>
