<template>
  <li
    class="tg-bot-card"
    :class="{
      'tg-bot-card--disabled': !bot.enabled,
      'tg-bot-card--error': bot.enabled && bot.runtime?.state === 'error'
    }"
    data-testid="telegram-bot-card"
    :data-bot-id="bot.id"
  >
    <div class="tg-bot-card__top">
      <div class="tg-bot-card__brand">
        <span class="tg-bot-card__icon" aria-hidden="true">
          <span class="i-ph-paper-plane-tilt"></span>
        </span>
        <div class="tg-bot-card__identity">
          <div class="tg-bot-card__title-row">
            <h4 class="tg-bot-card__name" :title="bot.name">{{ bot.name }}</h4>
            <BaseBadge tone="neutral" size="sm" data-testid="telegram-bot-mode-badge">
              {{ bot.mode === 'webhook' ? t('telegramCenter.modes.webhook') : t('telegramCenter.modes.polling') }}
            </BaseBadge>
          </div>
          <div class="tg-bot-card__handle">
            <code v-if="bot.bot_username" class="tg-bot-card__username">@{{ bot.bot_username }}</code>
            <span v-else class="tg-bot-card__unverified">{{ t('telegramCenter.card.unverified') }}</span>
            <span v-if="bot.bot_display_name && bot.bot_display_name !== bot.name" class="tg-bot-card__display-name">· {{ bot.bot_display_name }}</span>
          </div>
        </div>
      </div>

      <BaseSwitch
        :model-value="Boolean(bot.enabled)"
        size="sm"
        :disabled="toggling"
        :aria-label="bot.enabled ? t('telegramCenter.card.toggleDisableAria', { name: bot.name }) : t('telegramCenter.card.toggleEnableAria', { name: bot.name })"
        data-testid="telegram-bot-toggle"
        @update:model-value="$emit('toggle', bot)"
      />
    </div>

    <div class="tg-bot-card__badges">
      <BaseBadge :tone="stateTone" dot size="sm" data-testid="telegram-bot-state-badge">
        {{ stateLabel }}
      </BaseBadge>
      <BaseBadge v-if="bot.has_bot_token" tone="primary" size="sm" data-testid="telegram-bot-vault-badge">
        <span class="i-ph-lock-simple" aria-hidden="true"></span>
        <span>{{ t('telegramCenter.card.vaultProtected') }}</span>
      </BaseBadge>
      <BaseBadge v-if="hasCustomApiBase" tone="neutral" size="sm">
        <span class="i-ph-globe-simple" aria-hidden="true"></span>
        <span>{{ t('telegramCenter.card.customApiBase') }}</span>
      </BaseBadge>
      <BaseBadge v-if="bot.has_proxy_url || bot.proxy_summary" tone="neutral" size="sm">
        <span class="i-ph-funnel" aria-hidden="true"></span>
        <span>{{ t('telegramCenter.card.proxyConfigured') }}</span>
      </BaseBadge>
    </div>

    <div class="tg-bot-card__stats">
      <span class="tg-bot-card__stat">
        <span class="i-ph-users" aria-hidden="true"></span>
        <span>{{ t('telegramCenter.card.bindingsCount', { count: bot.binding_count || 0 }) }}</span>
      </span>
      <BaseBadge
        v-if="Number(bot.pending_pairings) > 0"
        tone="warning"
        size="sm"
        data-testid="telegram-bot-pending-badge"
      >
        {{ t('telegramCenter.card.pendingPairingsBadge', { count: bot.pending_pairings }) }}
      </BaseBadge>
      <span class="tg-bot-card__stat">
        <span class="i-ph-bell-ringing" aria-hidden="true"></span>
        <span>{{ t('telegramCenter.card.alertChannelsCount', { count: bot.alert_channel_count || 0 }) }}</span>
      </span>
    </div>

    <div v-if="bot.mode === 'webhook' && bot.runtime?.webhook_url" class="tg-bot-card__meta">
      <span class="tg-bot-card__meta-label">{{ t('telegramCenter.card.webhookUrlLabel') }}</span>
      <code class="tg-bot-card__meta-code" :title="bot.runtime.webhook_url">{{ bot.runtime.webhook_url }}</code>
    </div>

    <div class="tg-bot-card__activity">
      <span v-if="bot.runtime?.last_activity_at">
        {{ t('telegramCenter.card.lastActivity', { time: formatTelegramDateTime(bot.runtime.last_activity_at, locale) }) }}
      </span>
      <span v-else>{{ t('telegramCenter.card.noActivityYet') }}</span>
    </div>

    <BaseCallout
      v-if="bot.runtime?.last_error || bot.runtime?.diagnostic_hint"
      :tone="bot.runtime?.state === 'error' ? 'danger' : 'warning'"
      compact
      data-testid="telegram-bot-error-callout"
    >
      <p v-if="bot.runtime.last_error" class="tg-bot-card__error-text">{{ bot.runtime.last_error }}</p>
      <p v-if="bot.runtime.diagnostic_hint" class="tg-bot-card__hint-text">{{ bot.runtime.diagnostic_hint }}</p>
    </BaseCallout>

    <div class="tg-bot-card__footer">
      <BaseButton
        variant="secondary"
        size="sm"
        data-testid="telegram-bot-bindings-btn"
        @click="$emit('bindings', bot)"
      >
        <span class="i-ph-user-plus" aria-hidden="true"></span>
        <span>{{ t(bot.pending_pairings ? 'telegramCenter.card.review' : bot.binding_count ? 'telegramCenter.card.actionBindings' : 'telegramCenter.card.pair') }}</span>
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        data-testid="telegram-bot-edit-btn"
        @click="$emit('edit', bot)"
      >
        <span class="i-ph-pencil-simple" aria-hidden="true"></span>
        <span>{{ t('telegramCenter.card.actionEdit') }}</span>
      </BaseButton>
      <details class="tg-bot-card__more">
        <summary>{{ t('telegramCenter.card.more') }}</summary>
        <div class="tg-bot-card__other-actions">
          <BaseButton
            variant="ghost"
            size="sm"
            :loading="testing"
            data-testid="telegram-bot-test-btn"
            @click="$emit('test', bot)"
          >
            <span class="i-ph-heartbeat" aria-hidden="true"></span>
            <span>{{ testing ? t('telegramCenter.card.actionTesting') : t('telegramCenter.card.actionTest') }}</span>
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            :loading="syncing"
            data-testid="telegram-bot-sync-btn"
            @click="$emit('sync', bot)"
          >
            <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
            <span>{{ syncing ? t('telegramCenter.card.actionSyncing') : t('telegramCenter.card.actionSync') }}</span>
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            data-testid="telegram-bot-audit-btn"
            @click="$emit('audit', bot)"
          >
            <span class="i-ph-list-magnifying-glass" aria-hidden="true"></span>
            <span>{{ t('telegramCenter.card.actionAudit') }}</span>
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            data-testid="telegram-bot-clone-btn"
            @click="$emit('clone', bot)"
          >
            <span class="i-ph-copy" aria-hidden="true"></span>
            <span>{{ t('telegramCenter.card.actionClone') }}</span>
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            class="tg-bot-card__delete"
            data-testid="telegram-bot-delete-btn"
            @click="$emit('delete', bot)"
          >
            <span class="i-ph-trash" aria-hidden="true"></span>
            <span>{{ t('telegramCenter.card.actionDelete') }}</span>
          </BaseButton>
        </div>
      </details>
    </div>
  </li>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseButton, BaseCallout, BaseSwitch } from '../base'
import { useI18n } from '../../i18n'
import {
  DEFAULT_TELEGRAM_API_BASE,
  formatTelegramDateTime,
  runtimeStateLabel,
  runtimeStateTone
} from './telegramModel'

const props = defineProps({
  bot: { type: Object, required: true },
  toggling: { type: Boolean, default: false },
  testing: { type: Boolean, default: false },
  syncing: { type: Boolean, default: false }
})

defineEmits(['toggle', 'test', 'sync', 'bindings', 'audit', 'edit', 'clone', 'delete'])

const { locale, t } = useI18n()

const stateTone = computed(() => runtimeStateTone(props.bot))
const stateLabel = computed(() => runtimeStateLabel(props.bot, t))
const hasCustomApiBase = computed(() => {
  const base = String(props.bot?.api_base_url || '').trim().replace(/\/+$/, '')
  return Boolean(base && base !== DEFAULT_TELEGRAM_API_BASE)
})
</script>

<style scoped>
.tg-bot-card__more {
  min-width: 0;
}
.tg-bot-card__more[open] {
  flex-basis: 100%;
}
.tg-bot-card__more summary {
  cursor: pointer;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  padding: var(--space-2);
}
.tg-bot-card__other-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.tg-bot-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  min-width: 0;
  transition: border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.tg-bot-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-xs);
}

.tg-bot-card--disabled {
  background: var(--color-bg-subtle);
  opacity: 0.88;
}

.tg-bot-card--error {
  border-color: var(--color-danger-border);
}

.tg-bot-card__top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.tg-bot-card__brand {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  min-width: 0;
  flex: 1;
}

.tg-bot-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-primary);
  font-size: 1.125rem;
  flex-shrink: 0;
}

.tg-bot-card__identity {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
  flex: 1;
}

.tg-bot-card__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.tg-bot-card__name {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.tg-bot-card__handle {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  min-width: 0;
}

.tg-bot-card__username {
  overflow-wrap: anywhere;
  min-width: 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.tg-bot-card__unverified {
  font-style: italic;
}

.tg-bot-card__display-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tg-bot-card__badges {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.tg-bot-card__stats {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.tg-bot-card__stat {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
}

.tg-bot-card__meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  min-width: 0;
}

.tg-bot-card__meta-label {
  flex-shrink: 0;
}

.tg-bot-card__meta-code {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  color: var(--color-text-secondary);
}

.tg-bot-card__activity {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-bot-card__error-text,
.tg-bot-card__hint-text {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.5;
  word-break: break-word;
}

.tg-bot-card__hint-text {
  margin-top: var(--space-1);
  color: var(--color-text-secondary);
}

.tg-bot-card__footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
  margin-top: auto;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.tg-bot-card__delete {
  margin-left: auto;
  color: var(--color-danger-text);
}

.tg-bot-card__delete:hover {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

@media (max-width: 480px) {
  .tg-bot-card__delete {
    margin-left: 0;
  }
}
</style>
