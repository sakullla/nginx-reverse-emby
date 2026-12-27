<template>
  <li class="alert-channel-card" data-testid="alert-channel-card" :data-channel-id="channel.id" :class="{ 'channel-off': !channel.enabled }">
    <button
      type="button"
      class="channel-main"
      :disabled="toggling"
      :title="mainTooltip"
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

    <button
      type="button"
      class="channel-health"
      data-testid="alert-channel-health"
      :title="healthAction"
      :aria-label="[channel.name, healthText, healthAction].join(' · ')"
      @click="failedDelivery ? $emit('inspect', failedDelivery) : $emit('history', channel)"
    >
      <template v-if="lastDelivery">
        <span :data-tone="deliveryStatusTone(lastDelivery.status)">{{ healthText }}</span>
        <time :datetime="lastDelivery.created_at" :title="formatDateTime(lastDelivery.created_at, locale)">
          {{ formatDeliveryTime(lastDelivery.created_at, locale) }}
        </time>
      </template>
      <span v-else>{{ healthText }}</span>
    </button>

    <BaseSwitch
      class="channel-switch"
      :model-value="Boolean(channel.enabled)"
      :disabled="toggling || testing"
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
      :title="t('settings.alerts.testNamed', { name: channel.name })"
      data-testid="alert-test-btn"
      @click="$emit('test', channel)"
    >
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
  formatDeliveryTime,
  webhookPresetLabel
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  channel: { type: Object, required: true },
  managedBots: { type: Array, default: () => [] },
  failedDelivery: { type: Object, default: null },
  toggling: Boolean,
  testing: Boolean,
  busy: Boolean
})

const emit = defineEmits(['toggle', 'test', 'edit', 'clone', 'delete', 'history', 'inspect'])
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
const mainTooltip = computed(() => {
  const details = [eventSummary.value]
  if (props.channel.cooldown_seconds > 0) details.push(formatCooldown(props.channel.cooldown_seconds, t))
  return `${t('settings.alerts.editNamed', { name: props.channel.name })} · ${details.join(' · ')}`
})
const lastDelivery = computed(() => props.channel.last_delivery)
const healthText = computed(() => lastDelivery.value
  ? t('settings.alerts.lastResult', { status: deliveryStatusLabel(lastDelivery.value.status, t) })
  : t('settings.alerts.healthNoDeliveries'))
const healthAction = computed(() => props.failedDelivery
  ? t('settings.alerts.detailDrawerTitle')
  : t('settings.alerts.channelHistory', { name: props.channel.name }))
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
  grid-template-columns: minmax(0, 1fr) minmax(9.5rem, 30%) auto auto auto;
  grid-template-areas: "main health toggle test menu";
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3-5) var(--space-5);
  font-size: var(--text-sm);
  min-width: 0;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.alert-channel-card:hover {
  background: var(--color-bg-subtle);
}

.alert-channel-card:first-child { border-radius: var(--radius-card) var(--radius-card) 0 0; }
.alert-channel-card:last-child { border-radius: 0 0 var(--radius-card) var(--radius-card); }
.alert-channel-card:only-child { border-radius: var(--radius-card); }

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
.channel-off :is(.alert-channel-card__icon, .channel-name strong) { color: var(--color-text-muted); }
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

.channel-health, .channel-name {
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
.channel-destination {
  white-space: nowrap;
  max-width: 100%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.channel-destination,
.channel-health time,
.channel-health > span:only-child {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.channel-health {
  grid-area: health;
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  min-height: var(--control-height-md);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.channel-health [data-tone="danger"] { color: var(--color-danger-text); font-weight: var(--font-semibold); }
.channel-health [data-tone="warning"] { color: var(--color-warning-text); }
.channel-test {
  grid-area: test;
  white-space: nowrap;
  color: var(--color-primary);
}
.channel-test:hover:not(:disabled) {
  color: var(--color-text-primary);
}
.channel-menu { grid-area: menu; justify-self: end; }
.channel-switch { grid-area: toggle; margin-inline: var(--space-1-5); }

@container channels (max-width: 54rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) minmax(7.25rem, 26%) auto auto auto;
    padding-inline: var(--space-4);
    gap: var(--space-2);
  }
  .channel-health { display: grid; }
}

@container channels (max-width: 38rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) auto auto auto;
    grid-template-areas: "main toggle test menu" "health health health health";
    gap: 0 var(--space-1);
    padding: var(--space-3) var(--space-2) var(--space-2) var(--space-3);
  }

  .channel-main { gap: var(--space-2); align-items: start; }
  .alert-channel-card__icon { font-size: 1rem; margin-top: 2px; }
  .channel-switch { margin-inline: var(--space-1); }
  .channel-health {
    display: flex;
    gap: var(--space-1) var(--space-2);
    min-height: 1.75rem;
    font-size: var(--text-xs);
    margin-inline-start: calc(1rem + var(--space-2));
  }
  .channel-test { min-width: var(--control-height-md); min-height: var(--control-height-md); padding-inline: var(--space-1); }
}
</style>
