<template>
  <li class="alert-channel-card" data-testid="alert-channel-card" :data-channel-id="channel.id">
    <button
      type="button"
      class="channel-main"
      :disabled="toggling"
      :title="t('settings.alerts.editNamed', { name: channel.name })"
      :aria-label="t('settings.alerts.editNamed', { name: channel.name })"
      data-testid="alert-edit-btn"
      @click="$emit('edit', channel)"
    >
      <span class="alert-channel-card__icon"><AlertChannelIcon :type="channel.type" /></span>
      <span class="channel-name">
        <strong>{{ channel.name }}</strong>
        <span class="channel-destination" :title="destination">{{ destination }}</span>
      </span>
    </button>

    <div class="channel-events" :title="eventNames">
      <span>{{ eventSummary }}</span>
      <span v-if="channel.cooldown_seconds > 0">{{ formatCooldown(channel.cooldown_seconds, t) }}</span>
    </div>

    <button
      type="button"
      class="channel-health"
      data-testid="alert-channel-health"
      :title="t('settings.alerts.channelHistory', { name: channel.name })"
      @click="$emit('history', channel)"
    >
      <template v-if="lastDelivery">
        <span :data-tone="deliveryStatusTone(lastDelivery.status)">
          {{ t('settings.alerts.lastResult', { status: deliveryStatusLabel(lastDelivery.status, t) }) }}
        </span>
        <time :datetime="lastDelivery.created_at">{{ formatDateTime(lastDelivery.created_at, locale) }}</time>
      </template>
      <span v-else>{{ t('settings.alerts.healthNoDeliveries') }}</span>
    </button>

    <BaseSwitch
      class="channel-switch"
      :model-value="Boolean(channel.enabled)"
      :disabled="toggling"
      :aria-label="channel.enabled ? t('settings.alerts.toggleDisableAria', { name: channel.name }) : t('settings.alerts.toggleEnableAria', { name: channel.name })"
      data-testid="alert-toggle-switch"
      @update:model-value="$emit('toggle', channel)"
    />
    <BaseButton
      class="channel-test"
      variant="ghost"
      size="sm"
      :loading="testing"
      :disabled="toggling || busy"
      :aria-label="t('settings.alerts.testNamed', { name: channel.name })"
      data-testid="alert-test-btn"
      @click="$emit('test', channel)"
    >
      <span class="i-ph-paper-plane-tilt" aria-hidden="true"></span>
      {{ t('settings.alerts.testSend') }}
    </BaseButton>
    <BaseMenu
      variant="icon"
      class="channel-menu"
      :aria-label="t('settings.alerts.channelActions', { name: channel.name })"
      :items="menuItems"
      :disabled="toggling || testing"
      data-testid="alert-channel-menu"
      @select="handleAction"
    />
  </li>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseMenu, BaseSwitch } from '../base'
import AlertChannelIcon from './AlertChannelIcon.vue'
import {
  channelTargetSummary,
  channelTypeLabel,
  deliveryStatusLabel,
  deliveryStatusTone,
  eventLabel,
  formatCooldown,
  formatDateTime,
  webhookPresetLabel
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  channel: { type: Object, required: true },
  managedBots: { type: Array, default: () => [] },
  toggling: Boolean,
  testing: Boolean,
  busy: Boolean
})

const emit = defineEmits(['toggle', 'test', 'edit', 'clone', 'delete', 'history'])
const { locale, t } = useI18n()
const destination = computed(() => {
  const { type, config } = props.channel
  const title = type === 'webhook' && config?.preset && config.preset !== 'generic'
    ? webhookPresetLabel(config.preset, t)
    : channelTypeLabel(type, t)
  const target = channelTargetSummary(props.channel, t, props.managedBots)
  return [title, target].filter(Boolean).join(' · ')
})
const eventNames = computed(() => (props.channel.events || []).map(id => eventLabel(id, t)).join(' · '))
const eventSummary = computed(() => {
  const count = props.channel.events?.length
  if (!count) return t('settings.alerts.allEvents')
  return count === 1 ? eventNames.value : t('settings.alerts.eventCount', { count })
})
const lastDelivery = computed(() => props.channel.last_delivery)
const menuItems = computed(() => [
  { id: 'edit', label: t('common.edit') },
  { id: 'history', label: t('settings.alerts.viewDeliveries') },
  { id: 'clone', label: t('settings.alerts.cloneChannel') },
  { id: 'delete', label: t('common.delete'), danger: true, separatorBefore: true }
])

function handleAction(item) {
  emit(item.id, props.channel)
}
</script>

<style scoped>
.alert-channel-card {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 0.72fr) minmax(9.5rem, 0.9fr) auto auto auto;
  grid-template-areas: "main events health toggle test menu";
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-3) var(--space-4);
  font-size: var(--text-sm);
  min-width: 0;
}

.alert-channel-card + .alert-channel-card { border-top: 1px solid var(--color-border-subtle); }
.channel-main, .channel-health {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: 0;
  min-width: 0;
  text-align: start;
  color: var(--color-text-primary);
  background: none;
  border: none;
  font: inherit;
  cursor: pointer;
  border-radius: var(--radius-sm);
}

.channel-main { grid-area: main; }
.channel-main:disabled { cursor: wait; }
.channel-main:focus-visible, .channel-health:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 3px;
}

.alert-channel-card__icon {
  display: inline-flex;
  font-size: 1.25rem;
  color: var(--color-text-secondary);
}

.channel-health, .channel-name, .channel-events {
  display: grid;
  justify-items: start;
  gap: var(--space-1);
  min-width: 0;
  line-height: 1.4;
}

.channel-name strong {
  font-weight: var(--font-semibold);
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.channel-main:hover strong, .channel-health:hover > span { text-decoration: underline; text-underline-offset: 3px; }
.channel-events { grid-area: events; color: var(--color-text-secondary); }
.channel-events span,
.channel-destination {
  white-space: nowrap;
  max-width: 100%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.channel-events span + span,
.channel-destination,
.channel-health time,
.channel-health > span:only-child {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.channel-health {
  grid-area: health;
  justify-self: start;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.channel-health [data-tone="danger"] { color: var(--color-danger); font-weight: var(--font-medium); }
.channel-health [data-tone="warning"] { color: var(--color-warning); }
.channel-test { grid-area: test; white-space: nowrap; }
.channel-menu { grid-area: menu; justify-self: end; }
.channel-switch { grid-area: toggle; margin-inline: var(--space-2); }

@container channels (max-width: 54rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) minmax(9.25rem, 0.68fr) auto auto auto;
    grid-template-areas: "main health toggle test menu";
    gap: var(--space-3);
  }
  .channel-events { display: none; }
}

@container channels (max-width: 40rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas: "main toggle menu" "health test test";
    gap: var(--space-1) var(--space-2);
    padding: var(--space-3);
  }

  .channel-main { gap: var(--space-2); }
  .channel-switch { margin-inline: var(--space-1); }
  .channel-health {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    min-height: 2.25rem;
    font-size: var(--text-xs);
  }
  .channel-test { justify-self: end; min-height: 2.25rem; padding-inline: var(--space-2); }
}
</style>
