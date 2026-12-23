<template>
  <li
    class="alert-channel-card"
    :class="{ 'alert-channel-card--disabled': !channel.enabled }"
    data-testid="alert-channel-card"
  >
    <div class="alert-channel-card__top">
      <div class="alert-channel-card__brand">
        <span class="alert-channel-card__icon" aria-hidden="true">
          <AlertChannelIcon :type="channel.type" />
        </span>
        <div class="alert-channel-card__identity">
          <div class="alert-channel-card__title-row">
            <h4 class="alert-channel-card__name" :title="channel.name">{{ channel.name }}</h4>
            <BaseBadge tone="neutral" size="sm">
              {{ channelTypeLabel(channel.type, t) }}
            </BaseBadge>
            <BaseBadge
              v-if="webhookPresetTag"
              tone="primary"
              size="sm"
              data-testid="alert-webhook-preset-badge"
            >
              {{ webhookPresetTag }}
            </BaseBadge>
            <BaseBadge
              v-if="telegramManagedBotTag"
              tone="primary"
              size="sm"
              data-testid="alert-telegram-managed-badge"
            >
              {{ telegramManagedBotTag }}
            </BaseBadge>
          </div>
          <div class="alert-channel-card__badges">
            <BaseBadge :tone="channel.enabled ? 'success' : 'neutral'" dot size="sm">
              {{ channel.enabled ? t('common.enabled') : t('common.disabled') }}
            </BaseBadge>
            <BaseBadge
              v-if="channel.has_secret"
              tone="primary"
              size="sm"
              data-testid="alert-vault-badge"
            >
              <span class="i-ph-lock-simple" aria-hidden="true"></span>
              <span>{{ t('settings.alerts.vaultBadge') }}</span>
            </BaseBadge>
            <BaseBadge
              v-if="channel.type === 'telegram' && channel.config?.message_thread_id"
              tone="neutral"
              size="sm"
              data-testid="alert-telegram-topic-badge"
            >
              {{ t('settings.alerts.telegram.badgeTopic', { id: channel.config.message_thread_id }) }}
            </BaseBadge>
            <BaseBadge
              v-if="channel.type === 'telegram' && channel.config?.inline_actions"
              tone="neutral"
              size="sm"
              data-testid="alert-telegram-actions-badge"
            >
              {{ t('settings.alerts.telegram.badgeInlineActions') }}
            </BaseBadge>
            <BaseBadge
              v-if="channel.type === 'telegram' && (channel.config?.disable_notification || channel.config?.mute_low_severity)"
              tone="neutral"
              size="sm"
              data-testid="alert-telegram-muted-badge"
            >
              {{ t('settings.alerts.telegram.badgeMuted') }}
            </BaseBadge>
          </div>
        </div>
      </div>

      <BaseSwitch
        :model-value="Boolean(channel.enabled)"
        size="sm"
        :disabled="toggling"
        :aria-label="channel.enabled ? t('settings.alerts.toggleDisableAria', { name: channel.name }) : t('settings.alerts.toggleEnableAria', { name: channel.name })"
        data-testid="alert-toggle-switch"
        @update:model-value="$emit('toggle', channel)"
      />
    </div>

    <div class="alert-channel-card__meta">
      <div class="alert-channel-card__target" :title="targetSummary">
        {{ targetSummary }}
      </div>
      <span class="alert-channel-card__cooldown">{{ formatCooldown(channel.cooldown_seconds, t) }}</span>
    </div>

    <div
      class="alert-channel-card__health"
      :class="healthStatusClass"
      data-testid="alert-channel-health"
    >
      <span class="alert-channel-card__health-dot" aria-hidden="true"></span>
      <span class="alert-channel-card__health-text" :title="healthTooltip">
        {{ healthLabelText }}
      </span>
    </div>

    <div class="alert-channel-card__events">
      <span
        v-if="!channel.events || !channel.events.length"
        class="alert-event-chip alert-event-chip--all"
      >
        {{ t('settings.alerts.allEvents') }}
      </span>
      <span
        v-for="ev in visibleEvents"
        :key="ev"
        class="alert-event-chip"
      >
        {{ eventLabel(ev, t) }}
      </span>
      <span v-if="overflowEventsCount > 0" class="alert-event-chip alert-event-chip--more">
        +{{ overflowEventsCount }}
      </span>
    </div>

    <div class="alert-channel-card__footer">
      <BaseButton
        variant="ghost"
        size="sm"
        :loading="testing"
        data-testid="alert-test-btn"
        @click="$emit('test', channel)"
      >
        <span class="i-ph-paper-plane-tilt" aria-hidden="true"></span>
        <span>{{ testing ? t('settings.alerts.sending') : t('settings.alerts.testSend') }}</span>
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        data-testid="alert-edit-btn"
        @click="$emit('edit', channel)"
      >
        <span class="i-ph-pencil-simple" aria-hidden="true"></span>
        <span>{{ t('common.edit') }}</span>
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        data-testid="alert-clone-btn"
        @click="$emit('clone', channel)"
      >
        <span class="i-ph-copy" aria-hidden="true"></span>
        <span>{{ t('settings.alerts.cloneBtn') }}</span>
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        class="alert-channel-card__delete"
        data-testid="alert-delete-btn"
        @click="$emit('delete', channel)"
      >
        <span class="i-ph-trash" aria-hidden="true"></span>
        <span>{{ t('common.delete') }}</span>
      </BaseButton>
    </div>
  </li>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseButton, BaseSwitch } from '../base'
import AlertChannelIcon from './AlertChannelIcon.vue'
import {
  channelTargetSummary,
  channelTypeLabel,
  eventLabel,
  formatCooldown,
  formatDateTime,
  resolveManagedBotLabel,
  webhookPresetLabel
} from './alertModel'
import { useI18n } from '../../i18n'

const MAX_VISIBLE_EVENTS = 4

const props = defineProps({
  channel: { type: Object, required: true },
  managedBots: { type: Array, default: () => [] },
  toggling: { type: Boolean, default: false },
  testing: { type: Boolean, default: false }
})

defineEmits(['toggle', 'test', 'edit', 'clone', 'delete'])

const { locale, t } = useI18n()

const targetSummary = computed(() => channelTargetSummary(props.channel, t, props.managedBots))

const telegramManagedBotTag = computed(() => {
  if (props.channel?.type !== 'telegram') return ''
  const botId = String(props.channel?.config?.bot_id || '').trim()
  if (!botId) return ''
  return `${t('settings.alerts.telegram.managedBotTag')}: ${resolveManagedBotLabel(botId, props.managedBots)}`
})

const webhookPresetTag = computed(() => {
  if (props.channel?.type !== 'webhook') return ''
  const preset = String(props.channel?.config?.preset || '').trim().toLowerCase()
  if (!preset || preset === 'generic') return ''
  return webhookPresetLabel(preset, t)
})

const visibleEvents = computed(() => (props.channel?.events || []).slice(0, MAX_VISIBLE_EVENTS))
const overflowEventsCount = computed(() => Math.max(0, (props.channel?.events?.length || 0) - MAX_VISIBLE_EVENTS))

const lastDelivery = computed(() => props.channel?.last_delivery || null)

const healthStatusClass = computed(() => {
  if (!lastDelivery.value) return 'alert-channel-card__health--idle'
  if (lastDelivery.value.status === 'sent') return 'alert-channel-card__health--sent'
  if (lastDelivery.value.status === 'suppressed') return 'alert-channel-card__health--suppressed'
  return 'alert-channel-card__health--failed'
})

const healthLabelText = computed(() => {
  if (!lastDelivery.value) return t('settings.alerts.healthNoDeliveries')
  const formatted = formatDateTime(lastDelivery.value.created_at, locale.value)
  if (lastDelivery.value.status === 'sent') {
    return t('settings.alerts.healthLastSent', { time: formatted })
  }
  if (lastDelivery.value.status === 'suppressed') {
    return t('settings.alerts.healthLastSuppressed', { time: formatted })
  }
  return t('settings.alerts.healthLastFailed', { time: formatted })
})

const healthTooltip = computed(() => {
  if (!lastDelivery.value) return ''
  if (lastDelivery.value.error_message) {
    return `${healthLabelText.value} — ${lastDelivery.value.error_message}`
  }
  return lastDelivery.value.title || healthLabelText.value
})
</script>

<style scoped>
.alert-channel-card {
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

.alert-channel-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-xs);
}

.alert-channel-card--disabled {
  background: var(--color-bg-subtle);
  opacity: 0.85;
}

.alert-channel-card__top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.alert-channel-card__brand {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  min-width: 0;
  flex: 1;
}

.alert-channel-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: 1.125rem;
  flex-shrink: 0;
}

.alert-channel-card__identity {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
  flex: 1;
}

.alert-channel-card__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.alert-channel-card__name {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.alert-channel-card__badges {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.alert-channel-card__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  min-width: 0;
  max-width: 100%;
  box-sizing: border-box;
}

.alert-channel-card__target {
  min-width: 0;
  flex: 1;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-channel-card__cooldown {
  flex-shrink: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.alert-channel-card__health {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  min-width: 0;
}

.alert-channel-card__health-dot {
  width: 7px;
  height: 7px;
  border-radius: var(--radius-full);
  background: var(--color-border-strong);
  flex-shrink: 0;
}

.alert-channel-card__health--sent {
  color: var(--color-success-text);
}

.alert-channel-card__health--sent .alert-channel-card__health-dot {
  background: var(--color-success-solid);
}

.alert-channel-card__health--failed {
  color: var(--color-danger-text);
}

.alert-channel-card__health--failed .alert-channel-card__health-dot {
  background: var(--color-danger-solid);
}

.alert-channel-card__health--suppressed {
  color: var(--color-warning-text);
}

.alert-channel-card__health--suppressed .alert-channel-card__health-dot {
  background: var(--color-warning-solid);
}

.alert-channel-card__health-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-channel-card__events {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.alert-event-chip {
  display: inline-flex;
  align-items: center;
  padding: 2px var(--space-2);
  border-radius: var(--radius-pill);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.alert-event-chip--all {
  border-color: var(--color-info-border);
  background: var(--color-info-soft);
  color: var(--color-info-text);
}

.alert-event-chip--more {
  color: var(--color-text-tertiary);
}

.alert-channel-card__footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
  margin-top: auto;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.alert-channel-card__delete {
  margin-left: auto;
  color: var(--color-danger-text);
}

.alert-channel-card__delete:hover {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

@media (max-width: 480px) {
  .alert-channel-card__meta {
    flex-direction: column;
    align-items: stretch;
    gap: var(--space-1);
  }

  .alert-channel-card__target {
    flex: none;
    width: 100%;
    max-width: 100%;
  }

  .alert-channel-card__delete {
    margin-left: 0;
  }
}
</style>
