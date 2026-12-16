<template>
  <div class="settings-alerts">
    <header class="task-header">
      <div class="task-header__text">
        <h2 class="task-header__title">{{ t('settings.alerts.title') }}</h2>
        <p class="task-header__desc">{{ t('settings.alerts.desc') }}</p>
      </div>
      <div class="task-header__actions">
        <div v-if="!loadingChannels && !channelsError" class="task-header__stats" :aria-label="t('settings.alerts.statsAria')">
          <div class="task-header__stat">
            <span class="task-header__stat-value">{{ channels.length }}</span>
            <span class="task-header__stat-label">{{ t('settings.alerts.statChannels') }}</span>
          </div>
          <div class="task-header__stat-divider" aria-hidden="true"></div>
          <div class="task-header__stat">
            <span class="task-header__stat-value">{{ enabledCount }}</span>
            <span class="task-header__stat-label">{{ t('settings.alerts.statEnabled') }}</span>
          </div>
        </div>
        <button type="button" class="btn btn--primary" data-testid="alert-create-btn" @click="openCreate">
          {{ t('settings.alerts.createBtn') }}
        </button>
      </div>
    </header>

    <div
      v-if="feedbackBanner"
      class="alerts-banner"
      :class="feedbackBanner.ok ? 'alerts-banner--ok' : 'alerts-banner--err'"
      role="status"
      data-testid="alert-feedback"
    >
      <span>{{ feedbackBanner.message }}</span>
      <button type="button" class="alerts-banner__close" :aria-label="t('settings.alerts.closeNoticeAria')" @click="feedbackBanner = null">×</button>
    </div>

    <section class="settings-section">
      <div class="settings-section__header">
        <h3 class="settings-section__title">{{ t('settings.alerts.channelsTitle') }}</h3>
        <p class="settings-section__desc">{{ t('settings.alerts.channelsDesc') }}</p>
      </div>
      <div class="settings-section__body">
        <SkeletonList
          v-if="loadingChannels"
          variant="rows"
          :count="2"
          :label="t('settings.alerts.loadingChannels')"
          data-testid="alerts-loading"
        />

        <ErrorState
          v-else-if="channelsError"
          compact
          :title="t('settings.alerts.loadErrorTitle')"
          :message="channelsError"
          :retrying="loadingChannels"
          data-testid="alerts-error"
          @retry="loadAll"
        />

        <div v-else-if="!channels.length" class="alerts-empty" data-testid="alerts-empty">
          <p class="alerts-empty__title">{{ t('settings.alerts.emptyTitle') }}</p>
          <p class="alerts-empty__desc">{{ t('settings.alerts.emptyDesc') }}</p>
          <button type="button" class="btn btn--primary" @click="openCreate">{{ t('settings.alerts.emptyCreateBtn') }}</button>
        </div>

        <div v-else class="alerts-channel-list">
          <article
            v-for="channel in channels"
            :key="channel.id"
            class="alert-channel-card"
            :class="{ 'alert-channel-card--disabled': !channel.enabled }"
            data-testid="alert-channel-card"
          >
            <div class="alert-channel-card__top">
              <div class="alert-channel-card__identity">
                <div class="alert-channel-card__title-row">
                  <h4 class="alert-channel-card__name">{{ channel.name }}</h4>
                  <span
                    class="alert-badge"
                    :class="channel.enabled ? 'alert-badge--on' : 'alert-badge--off'"
                  >
                    {{ channel.enabled ? t('common.enabled') : t('common.disabled') }}
                  </span>
                  <span class="alert-badge alert-badge--type">{{ channelTypeLabel(channel.type) }}</span>
                  <span v-if="channel.has_secret" class="alert-badge alert-badge--vault" data-testid="alert-vault-badge">
                    {{ t('settings.alerts.vaultBadge') }}
                  </span>
                </div>
                <p class="alert-channel-card__meta">
                  <span>{{ channelTargetSummary(channel) }}</span>
                  <span aria-hidden="true">·</span>
                  <span>{{ t('settings.alerts.cooldownLabel', { seconds: channel.cooldown_seconds }) }}</span>
                </p>
              </div>
              <div class="alert-channel-card__actions">
                <button
                  type="button"
                  class="btn btn--secondary btn--sm"
                  :disabled="testingChannelId === channel.id"
                  data-testid="alert-test-btn"
                  @click="handleTest(channel)"
                >
                  {{ testingChannelId === channel.id ? t('settings.alerts.sending') : t('settings.alerts.testSend') }}
                </button>
                <button
                  type="button"
                  class="btn btn--secondary btn--sm"
                  data-testid="alert-edit-btn"
                  @click="openEdit(channel)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  type="button"
                  class="btn btn--danger-soft btn--sm"
                  data-testid="alert-delete-btn"
                  @click="confirmDelete(channel)"
                >
                  {{ t('common.delete') }}
                </button>
              </div>
            </div>
            <div class="alert-channel-card__events">
              <span v-if="!channel.events || !channel.events.length" class="alert-event-chip">{{ t('settings.alerts.allEvents') }}</span>
              <span
                v-for="ev in channel.events || []"
                :key="ev"
                class="alert-event-chip"
              >
                {{ eventLabel(ev) }}
              </span>
            </div>
          </article>
        </div>
      </div>
    </section>

    <section class="settings-section">
      <div class="settings-section__header alerts-history-header">
        <div>
          <h3 class="settings-section__title">{{ t('settings.alerts.historyTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.alerts.historyDesc') }}</p>
        </div>
        <div class="alerts-history-controls">
          <select
            v-model="deliveryStatusFilter"
            class="alerts-select"
            :aria-label="t('settings.alerts.filterStatusAria')"
            data-testid="delivery-status-filter"
            @change="loadDeliveries"
          >
            <option value="">{{ t('common.allStatus') }}</option>
            <option value="sent">{{ t('common.succeeded') }}</option>
            <option value="failed">{{ t('common.failed') }}</option>
          </select>
          <button
            type="button"
            class="btn btn--secondary btn--sm"
            :disabled="loadingDeliveries"
            data-testid="delivery-refresh-btn"
            @click="loadDeliveries"
          >
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>
      <div class="settings-section__body">
        <div v-if="loadingDeliveries && !deliveries.length" class="alerts-muted">{{ t('settings.alerts.loadingDeliveries') }}</div>
        <div v-else-if="deliveriesError" class="alerts-error-inline">{{ deliveriesError }}</div>
        <div v-else-if="!deliveries.length" class="alerts-muted" data-testid="deliveries-empty">{{ t('settings.alerts.emptyDeliveries') }}</div>
        <div v-else class="alerts-delivery-list">
          <div
            v-for="item in deliveries"
            :key="item.id"
            class="alert-delivery-row"
            data-testid="alert-delivery-row"
          >
            <div class="alert-delivery-row__main">
              <div class="alert-delivery-row__head">
                <span
                  class="alert-badge"
                  :class="item.status === 'sent' ? 'alert-badge--on' : 'alert-badge--fail'"
                >
                  {{ item.status === 'sent' ? t('common.succeeded') : t('common.failed') }}
                </span>
                <strong class="alert-delivery-row__title">{{ item.title || eventLabel(item.event_type) }}</strong>
                <span class="alert-delivery-row__channel">{{ item.channel_name }} ({{ channelTypeLabel(item.channel_type) }})</span>
              </div>
              <p v-if="item.summary" class="alert-delivery-row__summary">{{ item.summary }}</p>
              <p v-if="item.error_message" class="alert-delivery-row__error">{{ item.error_message }}</p>
            </div>
            <div class="alert-delivery-row__meta">
              <span>{{ eventLabel(item.event_type) }}</span>
              <span>{{ t('settings.alerts.attemptsLabel', { count: item.attempts }) }}</span>
              <span>{{ formatTime(item.created_at) }}</span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <BaseModal
      v-model="showModal"
      :title="editingChannel ? t('settings.alerts.modalEditTitle') : t('settings.alerts.modalCreateTitle')"
      size="lg"
      :close-on-click-modal="false"
    >
      <form class="alert-form" @submit.prevent="submitForm">
        <div v-if="formError" class="alerts-banner alerts-banner--err">{{ formError }}</div>

        <div class="alert-form__grid">
          <label class="alert-field">
            <span class="alert-field__label">{{ t('settings.alerts.channelNameLabel') }}</span>
            <input v-model.trim="form.name" type="text" class="alert-input" required :placeholder="t('settings.alerts.channelNamePlaceholder')" />
          </label>

          <label class="alert-field">
            <span class="alert-field__label">{{ t('settings.alerts.channelTypeLabel') }}</span>
            <select v-model="form.type" class="alert-input" :disabled="!!editingChannel">
              <option v-for="ct in channelTypes" :key="ct.id" :value="ct.id">{{ channelTypeLabel(ct.id) }}</option>
            </select>
          </label>

          <label class="alert-field">
            <span class="alert-field__label">{{ t('settings.alerts.cooldownSecondsLabel') }}</span>
            <input v-model.number="form.cooldown_seconds" type="number" min="0" max="86400" class="alert-input" />
          </label>

          <label class="alert-field alert-field--checkbox">
            <input v-model="form.enabled" type="checkbox" />
            <span>{{ t('settings.alerts.enableChannelLabel') }}</span>
          </label>
        </div>

        <!-- Webhook -->
        <div v-if="form.type === 'webhook'" class="alert-form__section">
          <label class="alert-field">
            <span class="alert-field__label">{{ t('settings.alerts.webhookUrlLabel') }}</span>
            <input v-model.trim="form.webhook.url" type="url" class="alert-input" required placeholder="https://hooks.example.com/alerts" />
          </label>
          <div class="alert-form__grid">
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.hmacSecretLabel') }}</span>
              <input
                v-model="form.secrets.secret"
                type="password"
                autocomplete="new-password"
                class="alert-input"
                :placeholder="hasSecretField('secret') ? t('settings.alerts.vaultPlaceholderKeep') : t('settings.alerts.hmacPlaceholderEmpty')"
              />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.bearerTokenLabel') }}</span>
              <input
                v-model="form.secrets.bearer_token"
                type="password"
                autocomplete="new-password"
                class="alert-input"
                :placeholder="hasSecretField('bearer_token') ? t('settings.alerts.vaultPlaceholderKeep') : t('settings.alerts.bearerPlaceholderEmpty')"
              />
            </label>
          </div>
        </div>

        <!-- Telegram -->
        <div v-else-if="form.type === 'telegram'" class="alert-form__section">
          <div class="alert-form__grid">
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.chatIdLabel') }}</span>
              <input v-model.trim="form.telegram.chat_id" type="text" class="alert-input" required placeholder="-1001234567890" />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ editingChannel ? t('settings.alerts.botTokenLabelEdit') : t('settings.alerts.botTokenLabelCreate') }}</span>
              <input
                v-model="form.secrets.bot_token"
                type="password"
                autocomplete="new-password"
                class="alert-input"
                :required="!editingChannel"
                :placeholder="hasSecretField('bot_token') ? t('settings.alerts.vaultPlaceholderKeep') : '123456:ABC-DEF...'"
              />
            </label>
          </div>
          <label class="alert-field">
            <span class="alert-field__label">{{ t('settings.alerts.apiBaseUrlLabel') }}</span>
            <input v-model.trim="form.telegram.api_base_url" type="url" class="alert-input" placeholder="https://api.telegram.org" />
          </label>
        </div>

        <!-- SMTP -->
        <div v-else-if="form.type === 'smtp'" class="alert-form__section">
          <div class="alert-form__grid">
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.smtpHostLabel') }}</span>
              <input v-model.trim="form.smtp.host" type="text" class="alert-input" required placeholder="smtp.example.com" />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.smtpPortLabel') }}</span>
              <input v-model.number="form.smtp.port" type="number" min="1" max="65535" class="alert-input" required />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.smtpUserLabel') }}</span>
              <input v-model.trim="form.smtp.username" type="text" class="alert-input" placeholder="alerts@example.com" />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.smtpPasswordLabel') }}</span>
              <input
                v-model="form.secrets.password"
                type="password"
                autocomplete="new-password"
                class="alert-input"
                :placeholder="hasSecretField('password') ? t('settings.alerts.vaultPlaceholderKeep') : t('settings.alerts.smtpPasswordPlaceholderEmpty')"
              />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.smtpFromLabel') }}</span>
              <input v-model.trim="form.smtp.from" type="email" class="alert-input" required placeholder="alerts@example.com" />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.smtpToLabel') }}</span>
              <input v-model.trim="form.smtp.to" type="text" class="alert-input" required placeholder="ops@example.com, admin@example.com" />
            </label>
          </div>
          <div class="alert-form__flags">
            <label class="alert-field alert-field--checkbox">
              <input v-model="form.smtp.use_tls" type="checkbox" />
              <span>{{ t('settings.alerts.smtpUseTlsLabel') }}</span>
            </label>
            <label class="alert-field alert-field--checkbox">
              <input v-model="form.smtp.starttls" type="checkbox" />
              <span>{{ t('settings.alerts.smtpStartTlsLabel') }}</span>
            </label>
          </div>
        </div>

        <!-- Bark -->
        <div v-else-if="form.type === 'bark'" class="alert-form__section">
          <div class="alert-form__grid">
            <label class="alert-field">
              <span class="alert-field__label">{{ editingChannel ? t('settings.alerts.deviceKeyLabelEdit') : t('settings.alerts.deviceKeyLabelCreate') }}</span>
              <input
                v-model="form.secrets.device_key"
                type="password"
                autocomplete="new-password"
                class="alert-input"
                :required="!editingChannel"
                :placeholder="hasSecretField('device_key') ? t('settings.alerts.vaultPlaceholderKeep') : 'Bark Device Key'"
              />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.barkServerUrlLabel') }}</span>
              <input v-model.trim="form.bark.server_url" type="url" class="alert-input" placeholder="https://api.day.app" />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.barkGroupLabel') }}</span>
              <input v-model.trim="form.bark.group" type="text" class="alert-input" placeholder="NRE" />
            </label>
            <label class="alert-field">
              <span class="alert-field__label">{{ t('settings.alerts.barkSoundLabel') }}</span>
              <input v-model.trim="form.bark.sound" type="text" class="alert-input" placeholder="alarm" />
            </label>
          </div>
        </div>

        <div class="alert-form__section">
          <span class="alert-field__label">{{ t('settings.alerts.subscribeEventsLabel') }}</span>
          <div class="alert-events-grid">
            <label v-for="ev in eventTypes" :key="ev.id" class="alert-event-option">
              <input v-model="form.events" type="checkbox" :value="ev.id" />
              <span>{{ eventLabel(ev.id) }}</span>
            </label>
          </div>
        </div>

        <div class="alert-form__footer">
          <button type="button" class="btn btn--secondary" @click="showModal = false">{{ t('common.cancel') }}</button>
          <button type="submit" class="btn btn--primary" :disabled="saving" data-testid="alert-submit-btn">
            {{ saving ? t('settings.alerts.savingBtn') : t('settings.alerts.saveBtn') }}
          </button>
        </div>
      </form>
    </BaseModal>

    <DeleteConfirmDialog
      :show="!!deletingChannel"
      :title="t('settings.alerts.deleteTitle')"
      :message="t('settings.alerts.deleteMessage')"
      :name="deletingChannel?.name"
      :confirm-text="t('settings.alerts.deleteConfirm')"
      :loading="deleting"
      :error="deleteError"
      @confirm="executeDelete"
      @cancel="cancelDelete"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ALERT_CHANNEL_TYPES,
  ALERT_EVENT_TYPES,
  createAlertChannel,
  deleteAlertChannel,
  fetchAlertChannels,
  fetchAlertDeliveries,
  testAlertChannel,
  updateAlertChannel
} from '../../api/alerts'
import BaseModal from '../base/BaseModal.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import { useI18n } from '../../i18n'

const { locale, t } = useI18n()
const channelTypes = ALERT_CHANNEL_TYPES
const eventTypes = ALERT_EVENT_TYPES

const channels = ref([])
const loadingChannels = ref(false)
const channelsError = ref('')

const deliveries = ref([])
const loadingDeliveries = ref(false)
const deliveriesError = ref('')
const deliveryStatusFilter = ref('')

const feedbackBanner = ref(null)
const testingChannelId = ref('')

const showModal = ref(false)
const editingChannel = ref(null)
const saving = ref(false)
const formError = ref('')

const deletingChannel = ref(null)
const deleting = ref(false)
const deleteError = ref('')

const form = reactive({
  name: '',
  type: 'webhook',
  enabled: true,
  cooldown_seconds: 300,
  events: [],
  webhook: { url: '', method: 'POST', headers: null },
  telegram: { chat_id: '', api_base_url: 'https://api.telegram.org' },
  smtp: { host: '', port: 587, username: '', from: '', to: '', use_tls: false, starttls: true },
  bark: { server_url: 'https://api.day.app', group: 'NRE', sound: '' },
  secrets: {
    secret: '',
    bearer_token: '',
    bot_token: '',
    password: '',
    device_key: ''
  }
})

const enabledCount = computed(() => channels.value.filter((ch) => ch.enabled).length)

function channelTypeLabel(type) {
  const key = `settings.alerts.types.${type}`
  const localized = t(key)
  return localized !== key ? localized : (channelTypes.find((item) => item.id === type)?.label || type)
}

function eventLabel(eventType) {
  if (eventType === 'alert.test') return t('settings.alerts.manualTest')
  const key = `settings.alerts.events.${eventType}`
  const localized = t(key)
  return localized !== key ? localized : (eventTypes.find((e) => e.id === eventType)?.label || eventType)
}

function channelTargetSummary(channel) {
  const cfg = channel.config || {}
  switch (channel.type) {
    case 'webhook':
      return cfg.url || '-'
    case 'telegram':
      return `Chat ${cfg.chat_id || '-'}`
    case 'smtp':
      return `${cfg.host || '-'}:${cfg.port || 587} → ${(cfg.to || []).join(', ')}`
    case 'bark':
      return `${cfg.server_url || 'https://api.day.app'} (${cfg.group || 'NRE'})`
    default:
      return '-'
  }
}

function formatTime(raw) {
  if (!raw) return '-'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  return date.toLocaleString(locale.value)
}

function hasSecretField(field) {
  return Boolean(editingChannel.value?.secret_fields?.includes(field))
}

function resetForm(channel = null) {
  formError.value = ''
  form.name = channel?.name || ''
  form.type = channel?.type || 'webhook'
  form.enabled = channel ? channel.enabled !== false : true
  form.cooldown_seconds = channel?.cooldown_seconds ?? 300
  form.events = Array.isArray(channel?.events) ? [...channel.events] : []
  const cfg = channel?.config || {}
  form.webhook = {
    url: channel?.type === 'webhook' ? (cfg.url || '') : '',
    method: channel?.type === 'webhook' ? (cfg.method || 'POST') : 'POST',
    headers:
      channel?.type === 'webhook' && cfg.headers && typeof cfg.headers === 'object'
        ? { ...cfg.headers }
        : null
  }
  form.telegram = {
    chat_id: channel?.type === 'telegram' ? (cfg.chat_id || '') : '',
    api_base_url: channel?.type === 'telegram' ? (cfg.api_base_url || 'https://api.telegram.org') : 'https://api.telegram.org'
  }
  form.smtp = {
    host: channel?.type === 'smtp' ? (cfg.host || '') : '',
    port: channel?.type === 'smtp' ? (cfg.port || 587) : 587,
    username: channel?.type === 'smtp' ? (cfg.username || '') : '',
    from: channel?.type === 'smtp' ? (cfg.from || '') : '',
    to: channel?.type === 'smtp' && Array.isArray(cfg.to) ? cfg.to.join(', ') : '',
    use_tls: channel?.type === 'smtp' ? Boolean(cfg.use_tls) : false,
    starttls: channel?.type === 'smtp' ? cfg.starttls !== false : true
  }
  form.bark = {
    server_url: channel?.type === 'bark' ? (cfg.server_url || 'https://api.day.app') : 'https://api.day.app',
    group: channel?.type === 'bark' ? (cfg.group || 'NRE') : 'NRE',
    sound: channel?.type === 'bark' ? (cfg.sound || '') : ''
  }
  form.secrets = {
    secret: '',
    bearer_token: '',
    bot_token: '',
    password: '',
    device_key: ''
  }
}

function openCreate() {
  editingChannel.value = null
  resetForm(null)
  showModal.value = true
}

function openEdit(channel) {
  editingChannel.value = channel
  resetForm(channel)
  showModal.value = true
}

function buildPayload() {
  const payload = {
    name: form.name,
    type: form.type,
    enabled: form.enabled,
    cooldown_seconds: Number(form.cooldown_seconds) || 0,
    events: [...form.events],
    config: {},
    secrets: {}
  }
  if (form.type === 'webhook') {
    payload.config = { url: form.webhook.url, method: form.webhook.method || 'POST' }
    if (form.webhook.headers && Object.keys(form.webhook.headers).length > 0) {
      payload.config.headers = { ...form.webhook.headers }
    }
    if (form.secrets.secret.trim()) payload.secrets.secret = form.secrets.secret.trim()
    if (form.secrets.bearer_token.trim()) payload.secrets.bearer_token = form.secrets.bearer_token.trim()
  } else if (form.type === 'telegram') {
    payload.config = {
      chat_id: form.telegram.chat_id,
      api_base_url: form.telegram.api_base_url || 'https://api.telegram.org'
    }
    if (form.secrets.bot_token.trim()) payload.secrets.bot_token = form.secrets.bot_token.trim()
  } else if (form.type === 'smtp') {
    payload.config = {
      host: form.smtp.host,
      port: Number(form.smtp.port) || 587,
      username: form.smtp.username,
      from: form.smtp.from,
      to: form.smtp.to
        .split(',')
        .map((item) => item.trim())
        .filter(Boolean),
      use_tls: form.smtp.use_tls,
      starttls: form.smtp.starttls
    }
    if (form.secrets.password.trim()) payload.secrets.password = form.secrets.password.trim()
  } else if (form.type === 'bark') {
    payload.config = {
      server_url: form.bark.server_url || 'https://api.day.app',
      group: form.bark.group || 'NRE',
      sound: form.bark.sound
    }
    if (form.secrets.device_key.trim()) payload.secrets.device_key = form.secrets.device_key.trim()
  }
  if (!Object.keys(payload.secrets).length) {
    delete payload.secrets
  }
  return payload
}

async function submitForm() {
  saving.value = true
  formError.value = ''
  try {
    const payload = buildPayload()
    if (editingChannel.value) {
      await updateAlertChannel(editingChannel.value.id, payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackUpdated', { name: payload.name }) }
    } else {
      await createAlertChannel(payload)
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackCreated', { name: payload.name }) }
    }
    showModal.value = false
    await loadChannels()
  } catch (err) {
    formError.value = err?.message || t('settings.alerts.feedbackSaveFailed')
  } finally {
    saving.value = false
  }
}

async function handleTest(channel) {
  testingChannelId.value = channel.id
  feedbackBanner.value = null
  try {
    const delivery = await testAlertChannel(channel.id)
    if (delivery?.status === 'sent') {
      feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackTestSent', { name: channel.name }) }
    } else {
      feedbackBanner.value = {
        ok: false,
        message: t('settings.alerts.feedbackTestFailed', {
          name: channel.name,
          error: delivery?.error_message || t('settings.alerts.feedbackTestCheckConfig')
        })
      }
    }
    await loadDeliveries()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: err?.message || t('settings.alerts.feedbackTestError') }
  } finally {
    testingChannelId.value = ''
  }
}

function confirmDelete(channel) {
  deletingChannel.value = channel
  deleteError.value = ''
}

function cancelDelete() {
  deletingChannel.value = null
  deleteError.value = ''
}

async function executeDelete() {
  if (!deletingChannel.value) return
  deleting.value = true
  deleteError.value = ''
  try {
    const name = deletingChannel.value.name
    await deleteAlertChannel(deletingChannel.value.id)
    deletingChannel.value = null
    feedbackBanner.value = { ok: true, message: t('settings.alerts.feedbackDeleted', { name }) }
    await loadChannels()
  } catch (err) {
    deleteError.value = err?.message || t('settings.alerts.feedbackDeleteFailed')
  } finally {
    deleting.value = false
  }
}

async function loadChannels() {
  loadingChannels.value = true
  channelsError.value = ''
  try {
    channels.value = await fetchAlertChannels()
  } catch (err) {
    channelsError.value = err?.message || t('settings.alerts.errorLoadChannels')
  } finally {
    loadingChannels.value = false
  }
}

async function loadDeliveries() {
  loadingDeliveries.value = true
  deliveriesError.value = ''
  try {
    deliveries.value = await fetchAlertDeliveries({
      status: deliveryStatusFilter.value,
      limit: 50
    })
  } catch (err) {
    deliveriesError.value = err?.message || t('settings.alerts.errorLoadDeliveries')
  } finally {
    loadingDeliveries.value = false
  }
}

async function loadAll() {
  await Promise.all([loadChannels(), loadDeliveries()])
}

onMounted(() => {
  loadAll()
})
</script>

<style scoped>
.settings-alerts {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.task-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
}
.task-header__title {
  margin: 0 0 var(--space-1);
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
}
.task-header__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}
.task-header__actions {
  display: flex;
  align-items: center;
  gap: var(--space-3);
}
.task-header__stats {
  display: inline-flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-1-5, 0.375rem) var(--space-3);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}
.task-header__stat {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1);
}
.task-header__stat-value {
  font-size: var(--text-base);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
}
.task-header__stat-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
.task-header__stat-divider {
  width: 1px;
  height: 1rem;
  background: var(--color-border-subtle);
}

.alerts-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  font-size: var(--text-sm);
  border: 1px solid transparent;
}
.alerts-banner--ok {
  background: color-mix(in srgb, var(--color-success, #16a34a) 12%, transparent);
  border-color: color-mix(in srgb, var(--color-success, #16a34a) 35%, transparent);
  color: var(--color-text-primary);
}
.alerts-banner--err {
  background: color-mix(in srgb, var(--color-danger, #dc2626) 12%, transparent);
  border-color: color-mix(in srgb, var(--color-danger, #dc2626) 35%, transparent);
  color: var(--color-danger, #dc2626);
}
.alerts-banner__close {
  border: none;
  background: transparent;
  color: inherit;
  font-size: 1.1rem;
  cursor: pointer;
}

.alerts-empty {
  text-align: center;
  padding: var(--space-6) var(--space-4);
  background: var(--color-bg-subtle);
  border: 1px dashed var(--color-border-subtle);
  border-radius: var(--radius-lg);
}
.alerts-empty__title {
  margin: 0 0 var(--space-1);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}
.alerts-empty__desc {
  margin: 0 0 var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.alerts-channel-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}
.alert-channel-card {
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}
.alert-channel-card--disabled {
  opacity: 0.75;
}
.alert-channel-card__top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}
.alert-channel-card__title-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.alert-channel-card__name {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}
.alert-channel-card__meta {
  margin: var(--space-1) 0 0;
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  word-break: break-all;
}
.alert-channel-card__actions {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.alert-channel-card__events {
  display: flex;
  gap: var(--space-1-5, 0.375rem);
  flex-wrap: wrap;
}

.alert-badge {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem 0.5rem;
  border-radius: 999px;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.alert-badge--on {
  background: color-mix(in srgb, var(--color-success, #16a34a) 16%, transparent);
  color: var(--color-success, #16a34a);
}
.alert-badge--off {
  background: var(--color-bg-canvas);
  color: var(--color-text-tertiary);
  border: 1px solid var(--color-border-subtle);
}
.alert-badge--fail {
  background: color-mix(in srgb, var(--color-danger, #dc2626) 16%, transparent);
  color: var(--color-danger, #dc2626);
}
.alert-badge--type {
  background: var(--color-bg-canvas);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border-subtle);
}
.alert-badge--vault {
  background: color-mix(in srgb, var(--color-primary, #2563eb) 14%, transparent);
  color: var(--color-primary, #2563eb);
}
.alert-event-chip {
  font-size: var(--text-xs);
  padding: 0.15rem 0.5rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-canvas);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
}

.alerts-history-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}
.alerts-history-controls {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}
.alerts-select,
.alert-input {
  padding: 0.45rem 0.65rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-canvas);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}
.alerts-muted {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}
.alerts-error-inline {
  font-size: var(--text-sm);
  color: var(--color-danger, #dc2626);
}

.alerts-delivery-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}
.alert-delivery-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-4);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  flex-wrap: wrap;
}
.alert-delivery-row__main {
  flex: 1;
  min-width: 14rem;
}
.alert-delivery-row__head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.alert-delivery-row__title {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}
.alert-delivery-row__channel {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
.alert-delivery-row__summary {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.alert-delivery-row__error {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-danger, #dc2626);
  word-break: break-word;
}
.alert-delivery-row__meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.2rem;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.alert-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
.alert-form__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
  gap: var(--space-3);
}
.alert-form__section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}
.alert-form__flags {
  display: flex;
  gap: var(--space-4);
  flex-wrap: wrap;
}
.alert-field {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}
.alert-field__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}
.alert-field--checkbox {
  flex-direction: row;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}
.alert-events-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr));
  gap: var(--space-2);
}
.alert-event-option {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  padding: var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}
.alert-form__footer {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
}
</style>
