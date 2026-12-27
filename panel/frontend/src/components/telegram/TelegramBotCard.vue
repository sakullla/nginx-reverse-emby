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
        <a
          v-if="chatUrl"
          :href="chatUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="tg-bot__chat"
          :title="t('telegramCenter.card.openChat')"
          data-testid="telegram-bot-chat"
        >@{{ bot.bot_username }}</a>
        <bdi v-else-if="bot.bot_username">@{{ bot.bot_username }}</bdi>
        <span v-else>{{ t('telegramCenter.card.unverified') }}</span>
        <span v-if="testing || syncing" role="status">
          {{ t(testing ? 'telegramCenter.card.actionTesting' : 'telegramCenter.card.actionSyncing') }}
        </span>
      </div>
    </div>

    <BaseSwitch
      class="tg-bot__switch"
      :model-value="Boolean(bot.enabled)"
      size="sm"
      :disabled="busy"
      :aria-label="bot.enabled ? t('telegramCenter.card.toggleDisableAria', { name: bot.name }) : t('telegramCenter.card.toggleEnableAria', { name: bot.name })"
      data-testid="telegram-bot-toggle"
      @update:model-value="$emit('toggle', bot)"
    />

    <div v-if="bot.enabled && (bot.runtime?.last_error || bot.runtime?.diagnostic_hint)" class="tg-bot__error" data-testid="telegram-bot-error-callout">
      <span v-if="bot.runtime.last_error">{{ bot.runtime.last_error }}</span>
      <span v-if="bot.runtime.diagnostic_hint">{{ bot.runtime.diagnostic_hint }}</span>
    </div>

    <div class="tg-bot__actions">
      <BaseButton
        variant="ghost"
        size="sm"
        class="tg-bot__bindings"
        :class="{ 'tg-bot__bindings--pending': bot.pending_pairings > 0 }"
        :aria-label="bindingLabel + ' · ' + bot.name"
        :title="t('telegramCenter.card.actionBindings')"
        data-testid="telegram-bot-bindings-btn"
        @click="$emit('bindings', bot)"
      >
        <span class="i-ph-chats-circle" aria-hidden="true"></span>
        {{ bindingLabel }}
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        :disabled="busy"
        :title="t('telegramCenter.card.actionEdit')"
        class="tg-bot__edit"
        :aria-label="t('telegramCenter.card.actionEdit') + ' · ' + bot.name"
        data-testid="telegram-bot-edit-btn"
        @click="$emit('edit', bot)"
      >
        <span class="i-ph-pencil-simple" aria-hidden="true"></span>
      </BaseButton>
      <BaseActionMenu
        :items="menuItems"
        :label="t('common.moreActions') + ' · ' + bot.name"
        data-testid="telegram-bot-actions"
        @select="$emit($event.id, bot)"
      />
    </div>

    <div v-if="showDetails" :id="detailId" class="tg-bot__details" data-testid="telegram-bot-connection">
      <span>{{ t(bot.mode === 'webhook' ? 'telegramCenter.modes.webhook' : 'telegramCenter.modes.polling') }}</span>
      <span v-if="bot.has_bot_token">{{ t('telegramCenter.card.vaultProtected') }}</span>
      <span v-if="hasCustomApiBase">{{ t('telegramCenter.card.customApiBase') }}</span>
      <span v-if="bot.has_proxy_url || bot.proxy_summary">{{ t('telegramCenter.card.proxyConfigured') }}</span>
      <span v-if="bot.pending_pairings && bot.binding_count">{{ t('telegramCenter.card.bindingsCount', { count: bot.binding_count }) }}</span>
      <span v-if="bot.alert_channel_count">{{ t('telegramCenter.card.alertChannelsCount', { count: bot.alert_channel_count }) }}</span>
      <span v-if="bot.runtime?.last_activity_at">
        {{ t('telegramCenter.card.lastActivity', { time: formatTelegramDateTime(bot.runtime.last_activity_at, locale) }) }}
      </span>
      <span v-else>{{ t('telegramCenter.card.noActivityYet') }}</span>
      <span v-if="bot.mode === 'webhook' && bot.runtime?.webhook_url" class="tg-bot__url">
        {{ t('telegramCenter.card.webhookUrlLabel') }} <code>{{ bot.runtime.webhook_url }}</code>
      </span>
      <span v-if="!bot.enabled && bot.runtime?.last_error" class="tg-bot__url">{{ bot.runtime.last_error }}</span>
    </div>
  </li>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { BaseActionMenu, BaseButton, BaseSwitch } from '../base'
import { useI18n } from '../../i18n'
import { DEFAULT_TELEGRAM_API_BASE, botChatUrl, formatTelegramDateTime, runtimeStateLabel, runtimeStateTone } from './telegramModel'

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
const busy = computed(() => props.toggling || props.testing || props.syncing)
const chatUrl = computed(() => botChatUrl(props.bot.bot_username))
const stateTone = computed(() => runtimeStateTone(props.bot))
const stateLabel = computed(() => runtimeStateLabel(props.bot, t))
const bindingLabel = computed(() => {
  const count = Number(props.bot.pending_pairings)
  if (count > 0) return t('telegramCenter.card.review', { count })
  return props.bot.binding_count
    ? t('telegramCenter.card.bindingsCount', { count: props.bot.binding_count })
    : t('telegramCenter.card.pair')
})
const hasCustomApiBase = computed(() => {
  const base = String(props.bot.api_base_url || '').trim().replace(/\/+$/, '')
  return Boolean(base && base !== DEFAULT_TELEGRAM_API_BASE)
})
const menuItems = computed(() => [
  { id: 'test', label: t('telegramCenter.card.actionTest'), disabled: busy.value },
  { id: 'sync', label: t('telegramCenter.card.actionSync'), disabled: busy.value },
  { id: 'audit', label: t('telegramCenter.card.actionAudit') },
  { id: 'clone', label: t('telegramCenter.card.actionClone') },
  { id: 'delete', label: t('telegramCenter.card.actionDelete'), tone: 'danger', disabled: busy.value }
])
</script>

<style scoped>
.tg-bot {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  grid-template-areas: 'identity toggle actions';
  align-items: center;
  gap: var(--space-2) var(--space-4);
  padding-block: var(--space-3);
  overflow-wrap: anywhere;
}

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

.tg-bot__name:hover, .tg-bot__chat:hover,
.tg-bot__bindings--pending { color: var(--color-primary); }
.tg-bot__chat { color: inherit; text-decoration: none; min-width: 0; }
.tg-bot__chat:hover { text-decoration: underline; text-underline-offset: 0.2em; }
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

.tg-bot__details {
  gap: var(--space-1) var(--space-4);
  max-width: 100%;
}
.tg-bot__details,
.tg-bot__error { grid-column: 1 / -1; }
.tg-bot__error {
  display: grid;
  color: var(--color-danger-text);
  font-size: var(--text-sm);
}

.tg-bot__url { flex-basis: 100%; }
.tg-bot__edit { padding-inline: 0; width: var(--control-height-md); }

@container telegram (max-width: 570px) {
  .tg-bot {
    grid-template-columns: minmax(0, 1fr) auto auto auto;
    grid-template-areas: 'name toggle edit menu' 'summary bindings bindings bindings';
    gap: 0 var(--space-1);
  }
  .tg-bot__identity, .tg-bot__actions { display: contents; }
  .tg-bot__name { grid-area: name; }
  .tg-bot__summary { grid-area: summary; gap: 0 var(--space-2); margin: 0; }
  .tg-bot__bindings { grid-area: bindings; justify-self: end; padding-inline: var(--space-1); }
  .tg-bot__edit { grid-area: edit; }
  .tg-bot__switch { margin-inline-end: var(--space-1); }
  .tg-bot__actions > :last-child { grid-area: menu; justify-self: end; }
  .tg-bot__details, .tg-bot__error { margin-top: var(--space-2); }
}
</style>
