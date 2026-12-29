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
      <span class="alert-channel-card__icon" :data-channel-tone="channelTone"><AlertChannelIcon :type="channel.type" :preset="preset" /></span>
      <span class="channel-title-group">
        <strong class="channel-name">{{ channel.name }}</strong>
        <span class="channel-type-badge" :data-channel-tone="channelTone">{{ channelTypeBadge }}</span>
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
      <span v-if="testing">{{ t('settings.alerts.draftTestingBtn') }}</span>
      <template v-else-if="lastDelivery">
        <span :data-tone="deliveryStatusTone(lastDelivery.status)">{{ healthText }}</span>
        <time :datetime="lastDelivery.created_at" :title="formatDateTime(lastDelivery.created_at, locale)">
          {{ formatDeliveryTime(lastDelivery.created_at, locale) }}
        </time>
        <span v-if="failedDelivery" class="channel-reason">{{ t('settings.alerts.viewReason') }}</span>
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
import { BaseMenu, BaseSwitch } from '../base'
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
const preset = computed(() => {
  const value = props.channel.type === 'webhook' ? props.channel.config?.preset : ''
  return value && value !== 'generic' ? value : ''
})
const channelTypeBadge = computed(() => (
  preset.value
    ? webhookPresetLabel(preset.value, t)
    : channelTypeLabel(props.channel.type, t)
))
const channelTone = computed(() => {
  const type = props.channel.type
  if (type === 'telegram') return 'sky'
  if (type === 'smtp') return 'indigo'
  if (type === 'bark') return 'amber'
  if (type === 'webhook') {
    if (preset.value === 'feishu') return 'cyan'
    if (preset.value === 'dingtalk') return 'sky'
    if (preset.value === 'wecom' || preset.value === 'ntfy') return 'emerald'
    if (preset.value === 'discord') return 'violet'
    if (preset.value === 'slack') return 'fuchsia'
    return 'relay'
  }
  return 'neutral'
})
const destination = computed(() => {
  const { type } = props.channel
  const title = preset.value
    ? webhookPresetLabel(preset.value, t)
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
  const details = [destination.value, eventSummary.value]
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
  { id: 'test', label: t('settings.alerts.testSend'), disabled: props.busy },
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
  grid-template-columns: minmax(0, 1fr) minmax(9.5rem, 36%) auto auto;
  grid-template-areas: "main health toggle menu";
  align-items: center;
  gap: var(--space-3);
  min-height: 3.5rem;
  padding: var(--space-2-5) var(--space-4);
  font-size: var(--text-sm);
  min-width: 0;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.alert-channel-card + .alert-channel-card { border-top: 1px solid var(--color-border-subtle); }
.alert-channel-card:first-child {
  border-top-left-radius: calc(var(--radius-card) - 1px);
  border-top-right-radius: calc(var(--radius-card) - 1px);
}
.alert-channel-card:last-child {
  border-bottom-left-radius: calc(var(--radius-card) - 1px);
  border-bottom-right-radius: calc(var(--radius-card) - 1px);
}
.alert-channel-card:hover {
  background: var(--color-bg-subtle);
}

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
.channel-off :is(.alert-channel-card__icon, .channel-name, .channel-type-badge) {
  color: var(--color-text-muted);
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
}
.channel-off .channel-name {
  background: transparent;
  border-color: transparent;
}
.channel-main:disabled { cursor: wait; }
.channel-main:focus-visible, .channel-health:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 3px;
}

.alert-channel-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  box-shadow: var(--surface-highlight);
  font-size: 1.125rem;
}

.alert-channel-card__icon[data-channel-tone="sky"],
.channel-type-badge[data-channel-tone="sky"] {
  border-color: var(--color-proto-http-border);
  background: var(--color-proto-http-bg);
  color: var(--color-proto-http-text);
}

.alert-channel-card__icon[data-channel-tone="cyan"],
.channel-type-badge[data-channel-tone="cyan"] {
  border-color: var(--color-proto-sni-border);
  background: var(--color-proto-sni-bg);
  color: var(--color-proto-sni-text);
}

.alert-channel-card__icon[data-channel-tone="emerald"],
.channel-type-badge[data-channel-tone="emerald"] {
  border-color: var(--color-proto-https-border);
  background: var(--color-proto-https-bg);
  color: var(--color-proto-https-text);
}

.alert-channel-card__icon[data-channel-tone="indigo"],
.channel-type-badge[data-channel-tone="indigo"] {
  border-color: var(--color-proto-tcp-border);
  background: var(--color-proto-tcp-bg);
  color: var(--color-proto-tcp-text);
}

.alert-channel-card__icon[data-channel-tone="violet"],
.channel-type-badge[data-channel-tone="violet"] {
  border-color: var(--color-proto-udp-border);
  background: var(--color-proto-udp-bg);
  color: var(--color-proto-udp-text);
}

.alert-channel-card__icon[data-channel-tone="fuchsia"],
.channel-type-badge[data-channel-tone="fuchsia"] {
  border-color: var(--color-proto-proxy-border);
  background: var(--color-proto-proxy-bg);
  color: var(--color-proto-proxy-text);
}

.alert-channel-card__icon[data-channel-tone="amber"],
.channel-type-badge[data-channel-tone="amber"] {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}

.alert-channel-card__icon[data-channel-tone="relay"],
.channel-type-badge[data-channel-tone="relay"] {
  border-color: var(--color-proto-relay-border);
  background: var(--color-proto-relay-bg);
  color: var(--color-proto-relay-text);
}

.channel-title-group {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.channel-name {
  min-width: 0;
  line-height: 1.4;
  font-weight: var(--font-semibold);
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.channel-type-badge {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 0.4375rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  line-height: 1;
  white-space: nowrap;
}

.channel-main:hover strong { text-decoration: underline; text-underline-offset: 3px; }
.channel-health time,
.channel-health > span:only-child {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.channel-health {
  grid-area: health;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2-5);
  min-height: var(--control-height-md);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.channel-health [data-tone] {
  display: inline-flex;
  align-items: center;
  min-height: 1.3125rem;
  padding: 0.0625rem 0.5rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  line-height: 1.2;
}

.channel-health [data-tone="success"] {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
  color: var(--color-success-text);
}

.channel-health [data-tone="danger"] {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.channel-health [data-tone="warning"] {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}
.channel-health .channel-reason { color: var(--color-primary); }
.channel-health:hover .channel-reason { text-decoration: underline; text-underline-offset: 3px; }
.channel-menu { grid-area: menu; justify-self: end; }
.channel-switch { grid-area: toggle; margin-inline: var(--space-1-5); }

@container channels (max-width: 38rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas: "main toggle menu" "health toggle menu";
    gap: 0 var(--space-1);
    padding: var(--space-3) var(--space-3-5);
  }

  .channel-main { gap: var(--space-2); align-items: start; }
  .alert-channel-card__icon { width: 1.875rem; height: 1.875rem; border-radius: var(--radius-md); font-size: 1rem; margin-top: 2px; }
  .channel-switch { margin-inline: var(--space-1); }
  .channel-health {
    gap: var(--space-1) var(--space-2);
    min-height: 1.75rem;
    font-size: var(--text-xs);
    margin-inline-start: calc(1.875rem + var(--space-2));
  }
}
</style>
