<template>
  <li class="tg-bot" data-testid="telegram-bot-card" :data-bot-id="bot.id">
    <div class="tg-bot__identity">
      <button
        type="button"
        class="tg-bot__name"
        data-testid="telegram-bot-details"
        :aria-expanded="showDetails"
        :aria-controls="showDetails ? detailId : undefined"
        @click="showDetails = !showDetails"
      >
        <bdi>{{ bot.name }}</bdi>
        <span :class="showDetails ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>
      <div class="tg-bot__summary">
        <span class="tg-bot__state" :data-tone="stateTone" data-testid="telegram-bot-state">
          {{ stateLabel }}
        </span>
        <bdi v-if="bot.bot_username">@{{ bot.bot_username }}</bdi>
        <span v-else>{{ t('telegramCenter.card.unverified') }}</span>
        <span v-if="bot.binding_count">{{ t('telegramCenter.card.bindingsCount', { count: bot.binding_count }) }}</span>
        <span v-if="testing || syncing" role="status">
          {{ t(testing ? 'telegramCenter.card.actionTesting' : 'telegramCenter.card.actionSyncing') }}
        </span>
      </div>
    </div>

    <BaseSwitch
      class="tg-bot__switch"
      :model-value="Boolean(bot.enabled)"
      size="sm"
      :disabled="toggling"
      :aria-label="bot.enabled ? t('telegramCenter.card.toggleDisableAria', { name: bot.name }) : t('telegramCenter.card.toggleEnableAria', { name: bot.name })"
      data-testid="telegram-bot-toggle"
      @update:model-value="$emit('toggle', bot)"
    />

    <div v-if="bot.runtime?.last_error || bot.runtime?.diagnostic_hint" class="tg-bot__error" data-testid="telegram-bot-error-callout">
      <span v-if="bot.runtime.last_error">{{ bot.runtime.last_error }}</span>
      <span v-if="bot.runtime.diagnostic_hint">{{ bot.runtime.diagnostic_hint }}</span>
    </div>

    <div class="tg-bot__actions">
      <BaseButton
        variant="ghost"
        size="sm"
        class="tg-bot__bindings"
        :aria-label="bindingLabel + ' · ' + bot.name"
        data-testid="telegram-bot-bindings-btn"
        @click="$emit('bindings', bot)"
      >
        {{ bindingLabel }}
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        :aria-label="t('telegramCenter.card.actionEdit') + ' · ' + bot.name"
        data-testid="telegram-bot-edit-btn"
        @click="$emit('edit', bot)"
      >
        {{ t('telegramCenter.card.actionEdit') }}
      </BaseButton>
      <BaseActionMenu
        :items="menuItems"
        :label="t('common.moreActions') + ' · ' + bot.name"
        data-testid="telegram-bot-actions"
        @select="$emit($event.id, bot)"
      />
    </div>

    <div v-if="showDetails" :id="detailId" class="tg-bot__details" data-testid="telegram-bot-connection">
      <span v-if="bot.bot_display_name && bot.bot_display_name !== bot.name">{{ bot.bot_display_name }}</span>
      <span>{{ t(bot.mode === 'webhook' ? 'telegramCenter.modes.webhook' : 'telegramCenter.modes.polling') }}</span>
      <span v-if="bot.has_bot_token">{{ t('telegramCenter.card.vaultProtected') }}</span>
      <span v-if="hasCustomApiBase">{{ t('telegramCenter.card.customApiBase') }}</span>
      <span v-if="bot.has_proxy_url || bot.proxy_summary">{{ t('telegramCenter.card.proxyConfigured') }}</span>
      <span>{{ t('telegramCenter.card.alertChannelsCount', { count: bot.alert_channel_count || 0 }) }}</span>
      <span v-if="bot.runtime?.last_activity_at">
        {{ t('telegramCenter.card.lastActivity', { time: formatTelegramDateTime(bot.runtime.last_activity_at, locale) }) }}
      </span>
      <span v-else>{{ t('telegramCenter.card.noActivityYet') }}</span>
      <span v-if="bot.mode === 'webhook' && bot.runtime?.webhook_url" class="tg-bot__url">
        {{ t('telegramCenter.card.webhookUrlLabel') }} <code>{{ bot.runtime.webhook_url }}</code>
      </span>
    </div>
  </li>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { BaseActionMenu, BaseButton, BaseSwitch } from '../base'
import { useI18n } from '../../i18n'
import { DEFAULT_TELEGRAM_API_BASE, formatTelegramDateTime, runtimeStateLabel, runtimeStateTone } from './telegramModel'

const props = defineProps({
  bot: { type: Object, required: true },
  toggling: Boolean,
  testing: Boolean,
  syncing: Boolean
})

defineEmits(['toggle', 'test', 'sync', 'bindings', 'audit', 'edit', 'clone', 'delete'])

const { locale, t } = useI18n()
const detailId = useId()
const showDetails = ref(false)
const stateTone = computed(() => runtimeStateTone(props.bot))
const stateLabel = computed(() => runtimeStateLabel(props.bot, t))
const bindingLabel = computed(() => {
  const count = Number(props.bot.pending_pairings)
  if (count > 0) return t('telegramCenter.card.review', { count })
  return t(props.bot.binding_count ? 'telegramCenter.card.actionBindings' : 'telegramCenter.card.pair')
})
const hasCustomApiBase = computed(() => {
  const base = String(props.bot.api_base_url || '').trim().replace(/\/+$/, '')
  return Boolean(base && base !== DEFAULT_TELEGRAM_API_BASE)
})
const menuItems = computed(() => [
  { id: 'test', label: t('telegramCenter.card.actionTest'), disabled: props.testing },
  { id: 'sync', label: t('telegramCenter.card.actionSync'), disabled: props.syncing },
  { id: 'audit', label: t('telegramCenter.card.actionAudit') },
  { id: 'clone', label: t('telegramCenter.card.actionClone') },
  { id: 'delete', label: t('telegramCenter.card.actionDelete'), tone: 'danger', disabled: props.toggling }
])
</script>

<style scoped>
.tg-bot {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  grid-template-areas: 'identity toggle actions';
  align-items: center;
  gap: var(--space-2) var(--space-4);
  padding-block: var(--space-4);
  overflow-wrap: anywhere;
}

.tg-bot + .tg-bot { border-top: 1px solid var(--color-border-subtle); }
.tg-bot__identity { grid-area: identity; }
.tg-bot__switch { grid-area: toggle; }
.tg-bot__name {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
  border: 0;
  background: none;
  color: var(--color-text-primary);
  cursor: pointer;
  font: inherit;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  padding: 0;
  max-width: 100%;
  text-align: start;
  overflow-wrap: anywhere;
}

.tg-bot__name span {
  flex: none;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.tg-bot__name:hover,
.tg-bot__bindings { color: var(--color-primary); }
.tg-bot__summary,
.tg-bot__details {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  font-size: var(--text-xs);
  line-height: 1.65;
  color: var(--color-text-secondary);
}

.tg-bot__summary { margin-top: var(--space-1); }
.tg-bot__state::before {
  display: inline-block;
  margin-inline-end: var(--space-1-5);
  vertical-align: 0.14em;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  content: '';
  background: currentColor;
}

.tg-bot__state[data-tone="success"]::before { background: var(--color-success); }
.tg-bot__state[data-tone="warning"] { color: var(--color-warning-text); }
.tg-bot__state[data-tone="danger"] { color: var(--color-danger-text); }
.tg-bot__actions {
  grid-area: actions;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.tg-bot__details,
.tg-bot__error { grid-column: 1 / -1; }
.tg-bot__error {
  display: grid;
  color: var(--color-danger-text);
  font-size: var(--text-sm);
}

.tg-bot__url { flex-basis: 100%; }

@container telegram (max-width: 570px) {
  .tg-bot {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: 'identity toggle' 'actions actions';
  }
  .tg-bot__switch { align-self: start; }
  .tg-bot__actions { margin-inline-start: calc(-1 * var(--space-2)); }
  .tg-bot__actions > :last-child { margin-inline-start: auto; }
}
</style>
