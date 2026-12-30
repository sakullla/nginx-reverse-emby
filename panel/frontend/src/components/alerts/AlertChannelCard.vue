<template>
  <li class="alert-channel-card" data-testid="alert-channel-card" :data-channel-id="channel.id" :class="{ 'channel-off': !channel.enabled }">
    <button
      type="button"
      class="channel-main"
      :disabled="toggling"
      :title="mainTooltip"
      data-testid="alert-edit-btn"
      @click="$emit('edit', channel)"
    >
      <span class="visually-hidden">{{ t('common.edit') }}</span>
      <span class="alert-channel-card__icon" :data-channel-tone="channelTone"><AlertChannelIcon :type="channel.type" :preset="preset" /></span>
      <span class="channel-title-group">
        <strong class="channel-name">{{ channel.name }}</strong>
        <span class="channel-type-badge" :data-channel-tone="channelTone">{{ channelTypeBadge }}</span>
        <span v-if="target" class="channel-target" data-testid="alert-channel-target">{{ target }}</span>
      </span>
    </button>

    <div class="channel-usage">
      <button
        v-if="ruleCount"
        class="channel-rules"
        type="button"
        :aria-label="[t('settings.alerts.ruleCount', { count: ruleCount }), t('settings.alerts.channelRulesAria', { name: channel.name })].join(' · ')"
        data-testid="alert-channel-rules"
        @click="$emit('rules', channel)"
      >
        <span class="i-ph-sliders-horizontal" aria-hidden="true"></span>
        {{ t('settings.alerts.ruleCount', { count: ruleCount }) }}
      </button>
      <span class="channel-events" :title="eventNames || eventSummary">{{ eventSummary }}</span>
    </div>

    <button
      type="button"
      class="channel-health"
      data-testid="alert-channel-health"
      :title="healthAction"
      @click="failedDelivery ? $emit('inspect', failedDelivery) : $emit('history', channel)"
    >
      <span v-if="testing" class="channel-health__hint">{{ t('settings.alerts.draftTestingBtn') }}</span>
      <template v-else-if="lastDelivery">
        <span :data-tone="deliveryStatusTone(lastDelivery.status)">{{ healthText }}</span>
        <time :datetime="lastDelivery.created_at" :title="formatDateTime(lastDelivery.created_at, locale)">
          {{ formatDeliveryTime(lastDelivery.created_at, locale) }}
        </time>
        <span v-if="failedDelivery" class="channel-reason">{{ t('settings.alerts.viewReason') }}</span>
      </template>
      <span v-else class="channel-health__hint">{{ healthText }}</span>
      <span class="visually-hidden">{{ failedDelivery ? channel.name + ' · ' + healthAction : healthAction }}</span>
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
import { channelChipTone } from './alertRouting.js'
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
  ruleCount: { type: Number, default: null },
  toggling: Boolean,
  testing: Boolean,
  busy: Boolean
})

const emit = defineEmits(['toggle', 'test', 'edit', 'clone', 'delete', 'history', 'inspect', 'rules'])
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
const channelTone = computed(() => channelChipTone(props.channel.type, preset.value))
const target = computed(() => channelTargetSummary(props.channel, t, props.managedBots))
const destination = computed(() => {
  const { type } = props.channel
  const title = preset.value
    ? webhookPresetLabel(preset.value, t)
    : channelTypeLabel(type, t)
  return [title, target.value].filter(Boolean).join(' · ')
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
  grid-template-columns: minmax(0, 1fr) minmax(8rem, 20%) minmax(10rem, 26%) auto auto;
  grid-template-areas: "main usage health toggle menu";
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
.channel-target, .channel-events {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.45;
  min-width: 0;
  max-width: 100%;
  text-overflow: ellipsis;
  overflow: hidden;
  white-space: nowrap;
}
.channel-target {
  flex-basis: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
}
.channel-usage {
  grid-area: usage;
  display: grid;
  gap: 2px;
  min-width: 0;
}
.channel-rules {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.625rem;
  padding: 0;
  border: 0;
  justify-self: start;
  font: inherit;
  font-size: var(--text-xs);
  color: var(--color-primary);
  background: none;
  cursor: pointer;
}
.channel-rules:hover { text-decoration: underline; text-underline-offset: 3px; }
.channel-rules:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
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
  width: 2.125rem;
  height: 2.125rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1.0625rem;
}

.alert-channel-card__icon[data-channel-tone],
.channel-type-badge[data-channel-tone] {
  border-color: var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}

.channel-title-group {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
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
  padding: 0 0.375rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1;
  white-space: nowrap;
}

.channel-main:hover strong { text-decoration: underline; text-underline-offset: 3px; }
.channel-health time,
.channel-health__hint {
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
  gap: 0.375rem;
  min-height: 1.3125rem;
  padding: 0.0625rem 0.5rem 0.0625rem 0.4375rem;
  border-radius: var(--radius-full);
  border: 1px solid transparent;
  background: transparent;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.2;
}

.channel-health [data-tone]::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
  background: var(--color-text-muted);
}

.channel-health [data-tone="success"] {
  padding-inline: 0.125rem;
  color: var(--color-text-secondary);
}

.channel-health [data-tone="success"]::before {
  background: var(--color-success-solid);
}

.channel-health [data-tone="danger"] {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.channel-health [data-tone="danger"]::before {
  background: var(--color-danger-solid);
}

.channel-health [data-tone="warning"] {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

.channel-health [data-tone="warning"]::before {
  background: var(--color-warning-solid);
}
.channel-health .channel-reason { font-size: var(--text-xs); color: var(--color-primary); }
.channel-health:hover .channel-reason { text-decoration: underline; text-underline-offset: 3px; }
.channel-menu { grid-area: menu; justify-self: end; }
.channel-switch { grid-area: toggle; margin-inline: var(--space-1-5); }

@container channels (max-width: 50rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) minmax(9rem, 32%) auto auto;
    grid-template-areas: "main health toggle menu" "usage health toggle menu";
    gap: var(--space-1) var(--space-2);
  }
  .channel-usage {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-1) var(--space-3);
    padding-inline-start: calc(2.125rem + var(--space-3));
  }
}
@container channels (max-width: 38rem) {
  .alert-channel-card {
    grid-template-columns: minmax(0, 1fr) auto auto;
    grid-template-areas: "main toggle menu" "usage usage usage" "health health health";
    align-items: start;
    gap: var(--space-1) var(--space-1);
    padding: var(--space-3) var(--space-3-5);
  }
  .channel-main { gap: var(--space-2); align-items: start; }
  .channel-rules { min-height: 1.875rem; }
  .alert-channel-card__icon { width: 1.875rem; height: 1.875rem; border-radius: var(--radius-md); font-size: 1rem; margin-top: 2px; }
  .channel-switch { margin-inline: var(--space-1); margin-top: var(--space-1-5); }
  .channel-usage { padding-inline-start: calc(1.875rem + var(--space-2)); }
  .channel-health {
    gap: var(--space-1) var(--space-2);
    min-height: 1.75rem;
    font-size: var(--text-xs);
    margin-inline-start: calc(1.875rem + var(--space-2));
  }
  .channel-reason { margin-inline-start: auto; }
}
@container channels (max-width: 20rem) {
  .channel-usage { padding-inline-start: 0; }
  .channel-health { margin-inline-start: 0; }
}
</style>
