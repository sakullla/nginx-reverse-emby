<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="fromRule ? t('settings.alerts.rules.returnDraft') : ''"
    :before-close="guard.guardBeforeClose"
    :prevent-close="busy"
    mobile-full
    data-testid="alert-channel-drawer"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form ref="formRef" class="alert-form" novalidate @submit.prevent="submitForm">
      <fieldset class="alert-stack" :disabled="saving">
        <div v-if="editingChannel" class="alert-locked" data-testid="channel-type-locked">
          <AlertChannelIcon :type="form.type" />
          {{ channelTypeLabel(form.type, t) }}
        </div>
        <fieldset v-else class="alert-choices alert-types" :aria-label="t('settings.alerts.channelTypeLabel')">
          <label v-for="{ id } in ALERT_CHANNEL_TYPES" :key="id" data-testid="channel-type-card" :data-channel-type="id">
            <input v-model="form.type" type="radio" name="channel-type" :value="id" />
            <AlertChannelIcon :type="id" />
            {{ channelTypeLabel(id, t) }}
          </label>
        </fieldset>

        <div :class="{ 'alert-name-row': startedDisabled }">
          <BaseField v-slot="{ id, invalid, describedBy }" :label="t('settings.alerts.channelNameLabel')" :error="errors.name" required>
            <BaseInput
              :id="id"
              v-model="form.name"
              required
              :invalid="invalid"
              :aria-describedby="describedBy"
              :placeholder="t('settings.alerts.channelNamePlaceholder')"
              data-testid="channel-name-input"
            />
          </BaseField>
          <BaseSwitch v-if="startedDisabled" v-model="form.enabled" :label="t('settings.alerts.channelEnabled')" data-testid="channel-enabled-switch" />
        </div>

        <template v-if="form.type === 'webhook'">
          <div class="alert-stack alert-compact">
            <div class="alert-label">{{ t('settings.alerts.webhookPresetLabel') }}</div>
            <fieldset class="alert-choices alert-platforms" :aria-label="t('settings.alerts.webhookPresetLabel')" :aria-describedby="presetHintId">
              <label v-for="preset in WEBHOOK_PRESETS" :key="preset" data-testid="webhook-preset-card" :data-preset="preset">
                <input v-model="form.webhook.preset" type="radio" name="webhook-preset" :value="preset" />
                <AlertChannelIcon :preset="preset" class="webhook-preset-card__icon" />
                {{ webhookPresetLabel(preset, t) }}
              </label>
            </fieldset>
            <FieldHint :id="presetHintId" :text="t(`settings.alerts.webhookPresets.${form.webhook.preset}.hint`)" data-testid="webhook-preset-hint" />
          </div>

          <BaseField
            v-slot="{ id, invalid, describedBy }"
            :label="t('settings.alerts.webhookUrlLabel')"
            :error="errors.url"
            required
          >
            <SensitiveInput
              :id="id"
              v-model="form.webhook.url"
              :field="t('settings.alerts.webhookUrlLabel')"
              :invalid="invalid"
              :aria-describedby="describedBy"
              required
              mono
              inputmode="url"
              :placeholder="WEBHOOK_PRESET_META[form.webhook.preset].urlPlaceholder"
              data-testid="webhook-url-input"
            />
            <div
              v-if="webhookTarget"
              class="alert-target"
              :class="{ 'alert-target--plain': plainHttp }"
              data-testid="webhook-destination"
            >
              <span :class="plainHttp ? 'i-ph-warning' : 'i-ph-lock-simple'" aria-hidden="true"></span>
              {{ t('settings.alerts.webhookDestination') }}
              <strong>{{ webhookTarget }}</strong>
              <span v-if="plainHttp">{{ t('settings.alerts.webhookPlain') }}</span>
            </div>
          </BaseField>

          <details ref="advancedWebhook" class="alert-more" :open="showWebhookOptions">
            <summary>
              {{ t('settings.alerts.webhookAdvanced') }}
              <span class="i-ph-caret-down" aria-hidden="true"></span>
            </summary>
            <div class="alert-stack">
              <div class="alert-between">
                <span class="alert-label">{{ t('settings.alerts.webhookMethodLabel') }}</span>
                <BaseSegmented v-model="form.webhook.method" :options="webhookMethodOptions" :aria-label="t('settings.alerts.webhookMethodLabel')" size="sm" data-testid="webhook-method-select" />
              </div>
              <div class="alert-pair">
                <AlertSecretField
                  v-for="item in webhookSecrets"
                  :key="item.field"
                  v-bind="item"
                  :model-value="form.secrets[item.field]"
                  :stored="hasStoredSecret(item.field)"
                  :clearing="form.clear_secrets.includes(item.field)"
                  clearable
                  @update:model-value="updateSecretField(item.field, $event)"
                  @toggle-clear="toggleClearSecret"
                />
              </div>

              <div class="alert-stack alert-compact" data-testid="webhook-headers-editor">
                <div class="alert-between">
                  <span class="alert-label">{{ t('settings.alerts.webhookHeadersLabel') }}</span>
                  <BaseButton variant="ghost" size="sm" data-testid="webhook-header-add-btn" @click="addWebhookHeader">
                    <span class="i-ph-plus" aria-hidden="true"></span>
                    {{ t('settings.alerts.webhookHeadersAdd') }}
                  </BaseButton>
                </div>
                <div v-for="(row, index) in form.webhook.headers" :key="row.id" class="alert-header-row" data-testid="webhook-header-row">
                  <BaseInput
                    v-model="row.key"
                    mono
                    :invalid="invalidHeader(row, 'key')"
                    :aria-describedby="invalidHeader(row, 'key') ? headerErrorId : ''"
                    :aria-label="t('settings.alerts.webhookHeaderKeyPlaceholder') + ' ' + (index + 1)"
                    :placeholder="t('settings.alerts.webhookHeaderKeyPlaceholder')"
                    data-testid="webhook-header-key-input"
                  />
                  <SensitiveInput
                    v-model="row.value"
                    :field="t('settings.alerts.webhookHeaderValuePlaceholder') + ' ' + (index + 1)"
                    :sensitive="privateHeader(row.key)"
                    mono
                    :invalid="invalidHeader(row, 'value')"
                    :aria-describedby="invalidHeader(row, 'value') ? headerErrorId : ''"
                    :aria-label="t('settings.alerts.webhookHeaderValuePlaceholder') + ' ' + (index + 1)"
                    :placeholder="t('settings.alerts.webhookHeaderValuePlaceholder')"
                    data-testid="webhook-header-value-input"
                  />
                  <BaseButton
                    variant="ghost"
                    :aria-label="t('settings.alerts.webhookHeaderRemoveAria') + ' ' + (index + 1)"
                    data-testid="webhook-header-remove-btn"
                    @click="removeWebhookHeader(index)"
                  >
                    <span class="i-ph-x" aria-hidden="true"></span>
                  </BaseButton>
                </div>
                <FieldError v-if="headerError" :id="headerErrorId" data-testid="webhook-headers-error">{{ headerError.error }}</FieldError>
              </div>
            </div>
          </details>
        </template>

        <template v-else-if="form.type === 'telegram'">
          <div class="alert-between">
            <BaseSegmented
              :model-value="form.telegram.credential_mode"
              :options="credentialOptions"
              :aria-label="t('settings.alerts.telegram.credentialSourceLabel')"
              @update:model-value="selectCredential"
            />
            <BaseButton
              v-if="managed"
              variant="ghost"
              size="sm"
              :href="manageBotsUrl"
              target="_blank"
              rel="noopener noreferrer"
              data-testid="telegram-manage-bots-link"
            >
              {{ t('settings.alerts.telegram.managedBotManageLink') }}
              <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </BaseButton>
          </div>
          <template v-if="managed">
            <BaseField
              v-slot="{ id, invalid, describedBy }"
              :label="t('settings.alerts.telegram.managedBotLabel')"
              :error="errors.bot"
              required
            >
              <BaseSelect
                :id="id"
                :model-value="form.telegram.bot_id"
                @update:model-value="selectBot"
                :invalid="invalid"
                :aria-describedby="describedBy"
                :options="managedBotOptions"
                :disabled="loadingBots && !managedBots.length"
                :placeholder="t('settings.alerts.telegram.managedBotPlaceholder')"
                data-testid="telegram-managed-bot-select"
              />
            </BaseField>
            <BaseCallout v-if="botsError" tone="warning" compact live data-testid="telegram-bots-error">
              {{ t('settings.alerts.telegramBotsUnavailable') }}
              <template #actions>
                <BaseButton variant="secondary" size="sm" :loading="loadingBots" @click="emit('reload-bots')">
                  {{ t('common.retry') }}
                </BaseButton>
              </template>
            </BaseCallout>
            <BaseCallout v-else-if="!loadingBots && form.telegram.bot_id && !selectedManagedBot" tone="warning" compact>
              {{ t('settings.alerts.telegramBotMissing') }}
            </BaseCallout>
            <BaseCallout v-else-if="!loadingBots && !managedBots.length" tone="info" compact data-testid="telegram-no-managed-bots">
              {{ t('settings.alerts.telegram.managedBotEmptyHint') }}
            </BaseCallout>
            <BaseCallout v-else-if="selectedManagedBot?.enabled === false" tone="warning" compact>
              {{ t('settings.alerts.telegram.managedBotDisabledHint') }}
            </BaseCallout>
          </template>
          <AlertSecretField
            v-else
            v-model="form.secrets.bot_token"
            field="bot_token"
            :label="t('settings.alerts.secretToken')"
            :stored="hasStoredSecret('bot_token')"
            :required="!hasStoredSecret('bot_token')"
            :error="errors.botToken"
            placeholder="123456:ABC-DEF…"
            test-id="telegram-bot-token-input"
          />

          <AlertTelegramChat
            :model-value="form.telegram.chat_id"
            :bot="managed ? selectedManagedBot : null"
            :error="errors.chat"
            @update:model-value="selectChat"
          />
          <details ref="telegramOptions" class="alert-more" :open="showTelegramOptions" data-testid="telegram-options">
            <summary>
              {{ t('settings.alerts.telegram.optionsTitle') }}
              <span class="i-ph-caret-down" aria-hidden="true"></span>
            </summary>
            <div class="alert-stack">
              <BaseInput
                v-model="form.telegram.message_thread_id"
                :label="t('settings.alerts.telegram.threadIdLabel')"
                :error="validation.thread"
                inputmode="numeric"
                mono
                :placeholder="t('settings.alerts.telegram.threadIdPlaceholder')"
                data-testid="telegram-thread-id-input"
              />
              <div class="alert-between">
                <span class="alert-label">{{ t('settings.alerts.telegram.parseModeLabel') }}</span>
                <BaseSegmented
                  v-model="form.telegram.parse_mode"
                  :options="telegramParseModeOptions"
                  :aria-label="t('settings.alerts.telegram.parseModeLabel')"
                  size="sm"
                  data-testid="telegram-parse-mode"
                />
              </div>
              <BaseSwitch
                v-model="form.telegram.disable_notification"
                :label="t('settings.alerts.telegram.disableNotificationLabel')"
                data-testid="telegram-disable-notification-switch"
              />
              <BaseSwitch
                v-model="form.telegram.mute_low_severity"
                :disabled="form.telegram.disable_notification"
                :label="t('settings.alerts.telegram.muteLowSeverityLabel')"
                data-testid="telegram-mute-low-severity-switch"
              />
              <BaseSwitch
                v-model="form.telegram.disable_web_page_preview"
                :label="t('settings.alerts.telegram.disablePreviewLabel')"
                data-testid="telegram-disable-preview-switch"
              />
              <BaseSwitch
                v-if="managed"
                v-model="form.telegram.inline_actions"
                :label="t('settings.alerts.telegram.inlineActionsLabel')"
                :hint="t('settings.alerts.telegram.inlineActionsDesc')"
                data-testid="telegram-inline-actions-switch"
              />
              <BaseInput
                v-else
                v-model="form.telegram.api_base_url"
                :label="t('settings.alerts.apiBaseUrlLabel')"
                :error="errors.apiBase"
                input-type="url"
                mono
                placeholder="https://api.telegram.org"
                data-testid="telegram-api-base-input"
              />
            </div>
          </details>
        </template>

        <template v-else-if="form.type === 'smtp'">
          <div class="alert-address">
            <BaseInput
              v-model="form.smtp.host"
              :label="t('settings.alerts.smtpHostLabel')"
              :error="errors.host"
              required
              mono
              placeholder="smtp.example.com"
              data-testid="smtp-host-input"
            />
            <BaseInput
              v-model="form.smtp.port"
              :label="t('settings.alerts.smtpPortLabel')"
              :error="errors.port"
              inputmode="numeric"
              required
              data-testid="smtp-port-input"
            />
          </div>
          <div class="alert-stack alert-compact">
            <div class="alert-between">
              <span class="alert-label">{{ t('settings.alerts.smtpSecurity') }}</span>
              <BaseSegmented
                v-model="smtpSecurity"
                :aria-label="t('settings.alerts.smtpSecurity')"
                :options="smtpOptions"
                data-testid="smtp-security"
              />
            </div>
            <BaseCallout v-if="smtpSecurity === 'none'" tone="warning" compact>
              {{ t('settings.alerts.smtpNoTlsWarning') }}
            </BaseCallout>
          </div>
          <div class="alert-pair">
            <BaseInput
              v-model="form.smtp.username"
              :label="t('settings.alerts.smtpUserLabel')"
              placeholder="alerts@example.com"
              autocomplete="off"
              data-testid="smtp-user-input"
            />
            <AlertSecretField
              field="password"
              :label="t('settings.alerts.secretPassword')"
              :model-value="form.secrets.password"
              :stored="hasStoredSecret('password')"
              :clearing="form.clear_secrets.includes('password')"
              clearable
              test-id="smtp-password-input"
              @update:model-value="updateSecretField('password', $event)"
              @toggle-clear="toggleClearSecret"
            />
          </div>
          <BaseInput
            v-model="form.smtp.from"
            :label="t('settings.alerts.smtpFromLabel')"
            :error="errors.from"
            input-type="email"
            required
            placeholder="alerts@example.com"
            data-testid="smtp-from-input"
          />
          <BaseInput
            v-model="form.smtp.to"
            :label="t('settings.alerts.smtpToLabel')"
            :error="errors.to"
            inputmode="email"
            required
            placeholder="ops@example.com, admin@example.com"
            data-testid="smtp-to-input"
          />
        </template>

        <template v-else-if="form.type === 'bark'">
          <AlertSecretField
            v-model="form.secrets.device_key"
            field="device_key"
            :label="t('settings.alerts.secretDeviceKey')"
            :stored="hasStoredSecret('device_key')"
            :required="!hasStoredSecret('device_key')"
            :error="errors.deviceKey"
            placeholder="Bark Device Key"
            test-id="bark-device-key-input"
          />
          <details ref="barkOptions" class="alert-more" :open="showBarkOptions" data-testid="bark-options">
            <summary>
              {{ t('settings.alerts.barkAdvanced') }}
              <span class="i-ph-caret-down" aria-hidden="true"></span>
            </summary>
            <div class="alert-stack">
              <BaseInput
                v-model="form.bark.server_url"
                :label="t('settings.alerts.barkServerUrlLabel')"
                :error="errors.server"
                input-type="url"
                mono
                placeholder="https://api.day.app"
                data-testid="bark-server-url-input"
              />
              <div class="alert-pair">
                <BaseInput v-model="form.bark.group" :label="t('settings.alerts.barkGroupLabel')" placeholder="NRE" data-testid="bark-group-input" />
                <BaseInput v-model="form.bark.sound" :label="t('settings.alerts.barkSoundLabel')" placeholder="alarm" data-testid="bark-sound-input" />
              </div>
            </div>
          </details>
        </template>

        <details ref="rules" class="alert-more alert-rules" :open="showRules" data-testid="alert-rules">
          <summary data-testid="alert-rules-toggle">
            <span class="alert-drawer-section__title">{{ t('settings.alerts.channelSectionEvents') }}</span>
            <small>
              <template v-if="!form.enabled && !startedDisabled">{{ t('common.disabled') }} · </template>
              {{ form.receiveAllEvents ? t('settings.alerts.allEvents') : t('settings.alerts.eventCount', { count: form.events.length }) }}
              · {{ formatCooldown(form.cooldown_seconds, t) }}
            </small>
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <div class="alert-between">
            <BaseSwitch
              :model-value="form.receiveAllEvents"
              :label="t('settings.alerts.receiveAllEvents')"
              data-testid="alert-receive-all-toggle"
              @update:model-value="toggleReceiveAllEvents"
            />
            <BaseSwitch v-if="!startedDisabled" v-model="form.enabled" :label="t('settings.alerts.channelEnabled')" data-testid="channel-enabled-switch" />
          </div>
          <div class="alert-stack alert-compact">
            <div class="alert-between">
              <div class="alert-label">{{ t('settings.alerts.cooldownPresetsLabel') }}</div>
              <fieldset class="alert-choices alert-cooldown" :aria-label="t('settings.alerts.cooldownPresetsLabel')" :aria-describedby="cooldownHintId">
                <label
                  v-for="preset in cooldownPresets"
                  :key="preset.value"
                  :data-testid="preset.value === 'custom' ? 'cooldown-custom-btn' : 'cooldown-preset-btn'"
                  :data-cooldown="preset.value"
                >
                  <input v-model="cooldownChoice" type="radio" name="cooldown" :value="preset.value" />
                  {{ preset.label }}
                </label>
              </fieldset>
            </div>
            <FieldHint :id="cooldownHintId" :text="t('settings.alerts.cooldownHint')" />
          </div>
          <BaseInput
            v-if="form.customCooldownMode"
            v-model="form.cooldown_seconds"
            :label="t('settings.alerts.cooldownSecondsLabel')"
            inputmode="numeric"
            required
            :error="errors.cooldown"
            data-testid="cooldown-custom-input"
          />
          <div
            v-if="!form.receiveAllEvents"
            class="alert-stack"
            role="group"
            tabindex="-1"
            :aria-label="t('settings.alerts.channelSectionEvents')"
            :aria-invalid="validation.events ? 'true' : undefined"
            :aria-describedby="validation.events ? eventErrorId : undefined"
          >
            <FieldError v-if="validation.events" :id="eventErrorId" data-testid="alert-events-error">
              {{ validation.events }}
            </FieldError>
            <div v-for="group in eventGroups" :key="group.key" data-testid="alert-event-group">
              <div class="alert-between">
                <label class="alert-label alert-group-label">
                  <input
                    type="checkbox"
                    :checked="group.selected"
                    :indeterminate.prop="group.partial"
                    :aria-label="group.toggle + ' · ' + group.label"
                    data-testid="alert-event-group-toggle"
                    :data-group="group.key"
                    @change="toggleEventGroup(group)"
                  />
                  {{ group.label }}
                </label>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  class="alert-only"
                  :aria-label="t('settings.alerts.selectOnlyGroup') + ' · ' + group.label"
                  data-testid="alert-event-group-only"
                  :data-group="group.key"
                  @click="form.events = [...group.events]"
                >
                  {{ t('settings.alerts.selectOnlyGroup') }}
                </BaseButton>
              </div>
              <div class="alert-event-items">
                <label v-for="evId in group.events" :key="evId" :title="eventDescription(evId, t)">
                  <input v-model="form.events" type="checkbox" :value="evId" />
                  {{ eventLabel(evId, t) }}
                </label>
              </div>
            </div>
          </div>
        </details>
      </fieldset>
    </form>

    <template #footer>
      <div class="alert-actions">
        <BaseCallout v-if="serverError" tone="danger" compact live data-testid="alert-form-error">{{ serverError }}</BaseCallout>
        <BaseCallout
          v-else-if="draftTestResult"
          :tone="draftTestResult.ok ? 'success' : 'danger'"
          :title="draftTestResult.title"
          compact
          live
          dismissible
          data-testid="alert-draft-test-result"
          @dismiss="draftTestResult = null"
        >
          {{ draftTestResult.message }}
        </BaseCallout>
        <div v-else class="alert-test-note">
          <span class="i-ph-paper-plane-tilt" aria-hidden="true"></span>
          {{ t('settings.alerts.draftTestWarning') }}
        </div>
        <div class="alert-buttons">
          <BaseButton
            variant="secondary"
            :loading="testingDraft"
            :disabled="saving"
            data-testid="alert-draft-test-btn"
            @click="handleDraftTest"
          >
            {{ testingDraft ? t('settings.alerts.draftTestingBtn') : t('settings.alerts.draftTestBtn') }}
          </BaseButton>
          <BaseButton variant="ghost" :disabled="busy" data-testid="alert-cancel-btn" @click="cancel">
            {{ t('common.cancel') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            :loading="saving"
            :disabled="testingDraft"
            data-testid="alert-submit-btn"
            @click="submitForm"
          >
            {{ saving ? t('settings.alerts.savingBtn') : t('settings.alerts.saveBtn') }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseDrawer>

  <ConfirmDialog
    v-model="guard.confirmOpen.value"
    :title="t('infra.common.unsavedTitle')"
    :message="t('infra.common.unsavedMessage')"
    :confirm-text="t('infra.common.unsavedConfirm')"
    :cancel-text="t('infra.common.unsavedCancel')"
    data-test="alert-unsaved-confirm"
    @confirm="guard.confirmLeave"
    @cancel="guard.cancelLeave"
  />
</template>

<script setup>
import { computed, inject, nextTick, reactive, ref, useId, watch } from 'vue'
import { routerKey } from 'vue-router'
import { ALERT_CHANNEL_TYPES, ALERT_EVENT_TYPES, WEBHOOK_PRESETS, testAlertChannelDraft } from '../../api/alerts'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { useI18n } from '../../i18n'
import {
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSegmented,
  BaseSelect,
  BaseSwitch,
  ConfirmDialog,
  FieldError
} from '../base'
import FieldHint from '../base/FieldHint.vue'
import { focusInvalidField } from '../common/focusInvalidField'
import AlertChannelIcon from './AlertChannelIcon.vue'
import SensitiveInput from '../common/SensitiveInput.vue'
import AlertSecretField from './AlertSecretField.vue'
import AlertTelegramChat from './AlertTelegramChat.vue'
import {
  EVENT_GROUP_DEFINITIONS,
  WEBHOOK_PRESET_META,
  buildChannelPayload,
  channelTargetSummary,
  channelTypeLabel,
  createChannelFormState,
  eventDescription,
  eventLabel,
  formatCooldown,
  nextHeaderRowId,
  redactDeliveryText,
  validateChannelForm,
  webhookPresetLabel
} from './alertModel'

const DEFAULT_TELEGRAM_API = 'https://api.telegram.org'
const DEFAULT_BARK_SERVER = 'https://api.day.app'

const props = defineProps({
  fromRule: Boolean,
  modelValue: { type: Boolean, default: false },
  editingChannel: { type: Object, default: null },
  cloningFrom: { type: Object, default: null },
  initialType: { type: String, default: 'webhook' },
  managedBots: { type: Array, default: () => [] },
  botsError: Boolean,
  loadingBots: Boolean,
  saving: { type: Boolean, default: false },
  serverError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'submit', 'clear-error', 'reload-bots'])
const { t } = useI18n()
const router = inject(routerKey, null)
const manageBotsUrl = router?.resolve('/settings?tab=telegram').href || '/settings?tab=telegram'
const eventErrorId = useId()
const headerErrorId = useId()
const presetHintId = useId()
const cooldownHintId = useId()
const formRef = ref(null)
const advancedWebhook = ref(null)
const rules = ref(null)
const showRules = ref(false)
const testingDraft = ref(false)
const draftTestResult = ref(null)
const attempted = ref(false)
const busy = computed(() => props.saving || testingDraft.value)
const form = reactive(createChannelFormState())
const { isDirty, markClean } = useDirtySnapshot(() => ({ ...form, events: form.receiveAllEvents ? [] : form.events }))
const guard = useUnsavedGuard({ isDirty })
const managed = computed(() => form.telegram.credential_mode === 'managed')
const storedSecrets = computed(() => props.editingChannel?.secret_fields || [])
const validation = computed(() => validateChannelForm(form, { t, storedSecrets: storedSecrets.value }))
const errors = computed(() => attempted.value ? validation.value : {})
const headerError = computed(() => validation.value.header)
const showWebhookOptions = ref(false)
const showTelegramOptions = ref(false)
const telegramOptions = ref(null)
const showBarkOptions = ref(false)
const barkOptions = ref(null)
// New channels start enabled, so the switch waits under the notification
// rules. A disabled channel shows its state next to the name.
const startedDisabled = ref(false)
let revision = 0
let lastCustomCooldown = null
let customEventsInitialized = false

const drawerTitle = computed(() => {
  if (props.editingChannel) return t('settings.alerts.modalEditTitle')
  if (props.cloningFrom) return t('settings.alerts.modalCloneTitle')
  return t('settings.alerts.modalCreateTitle')
})

const webhookTarget = computed(() => channelTargetSummary({ type: 'webhook', config: form.webhook }, t))
const plainHttp = computed(() => /^http:\/\//i.test(form.webhook.url.trim()))

function privateHeader(key) {
  return /auth|cookie|token|secret|password|credential|api[-_]?key|signature/i.test(key)
}

const webhookMethodOptions = [
  { value: 'POST', label: 'POST' },
  { value: 'PUT', label: 'PUT' }
]

const webhookSecrets = computed(() => [
  { field: 'secret', label: t('settings.alerts.signature'), placeholder: t('settings.alerts.hmacPlaceholderEmpty'), testId: 'webhook-secret-input' },
  { field: 'bearer_token', label: 'Bearer Token', placeholder: t('settings.alerts.bearerPlaceholderEmpty'), testId: 'webhook-bearer-input' }
])

const credentialOptions = computed(() => [
  { value: 'managed', label: t('settings.alerts.telegram.sourceManagedTitle'), testId: 'telegram-source-managed' },
  { value: 'standalone', label: t('settings.alerts.telegram.sourceStandaloneTitle'), testId: 'telegram-source-standalone' }
])

const managedBotOptions = computed(() => [
  { value: '', label: t('settings.alerts.telegram.managedBotPlaceholder') },
  ...(form.telegram.bot_id && !selectedManagedBot.value ? [{ value: form.telegram.bot_id, label: form.telegram.bot_id }] : []),
  ...(props.managedBots || []).map((bot) => {
    const handle = bot.bot_username ? ` (@${bot.bot_username})` : ''
    const disabledTag = bot.enabled === false ? ` · ${t('common.disabled')}` : ''
    return {
      value: bot.id,
      label: `${bot.name}${handle}${disabledTag}`
    }
  })
])

const selectedManagedBot = computed(() =>
  (props.managedBots || []).find((bot) => bot?.id === form.telegram.bot_id) || null
)

const telegramParseModeOptions = computed(() => [
  { value: 'html', label: t('settings.alerts.telegram.parseModeHtml') },
  { value: 'plain', label: t('settings.alerts.telegram.parseModePlain') }
])

const smtpOptions = computed(() => [
  { value: 'starttls', label: 'STARTTLS', testId: 'smtp-starttls-switch' },
  { value: 'tls', label: t('settings.alerts.smtpUseTlsLabel'), testId: 'smtp-use-tls-switch' },
  { value: 'none', label: t('settings.alerts.smtpNoTlsLabel') }
])

const smtpSecurity = computed({
  get: () => form.smtp.use_tls ? 'tls' : form.smtp.starttls ? 'starttls' : 'none',
  set(value) {
    form.smtp.use_tls = value === 'tls'
    form.smtp.starttls = value === 'starttls'
  }
})

const cooldownPresets = computed(() => [
  { value: 0, label: t('settings.alerts.cooldownNone') },
  { value: 60, label: t('settings.alerts.cooldown1m') },
  { value: 300, label: t('settings.alerts.cooldown5m') },
  { value: 900, label: t('settings.alerts.cooldown15m') },
  { value: 3600, label: t('settings.alerts.cooldown1h') },
  { value: 'custom', label: t('settings.alerts.cooldownCustom') }
])

const cooldownChoice = computed({
  get: () => form.customCooldownMode ? 'custom' : Number(form.cooldown_seconds),
  set(value) {
    if (form.customCooldownMode) lastCustomCooldown = form.cooldown_seconds
    form.customCooldownMode = value === 'custom'
    form.cooldown_seconds = form.customCooldownMode ? lastCustomCooldown ?? form.cooldown_seconds : value
  }
})

const eventGroups = computed(() => EVENT_GROUP_DEFINITIONS.map((group) => {
  const selected = group.events.every((id) => form.events.includes(id))
  return {
    ...group,
    selected,
    partial: !selected && group.events.some((id) => form.events.includes(id)),
    label: t(`settings.alerts.eventGroups.${group.key}`),
    toggle: t(selected ? 'settings.alerts.selectGroupNone' : 'settings.alerts.selectGroupAll')
  }
}))

watch(
  () => [props.modelValue, props.editingChannel, props.cloningFrom, props.initialType],
  ([open]) => {
    guard.reset()
    attempted.value = false
    lastCustomCooldown = null
    const source = open ? props.editingChannel || props.cloningFrom : null
    Object.assign(form, createChannelFormState(source, {
      initialType: props.initialType,
      clone: Boolean(props.cloningFrom && !props.editingChannel),
      cloneSuffix: t('settings.alerts.cloneNameSuffix'),
      managedBots: props.managedBots
    }))
    startedDisabled.value = !form.enabled
    customEventsInitialized = !form.receiveAllEvents
    showRules.value = customEventsInitialized || form.customCooldownMode
    showWebhookOptions.value = Boolean(form.webhook.method !== 'POST' || form.webhook.headers.length || hasStoredSecret('secret') || hasStoredSecret('bearer_token'))
    const tg = form.telegram
    showTelegramOptions.value = Boolean(tg.message_thread_id) || tg.parse_mode !== 'html' || tg.disable_notification || tg.mute_low_severity || !tg.disable_web_page_preview || tg.inline_actions || tg.api_base_url !== DEFAULT_TELEGRAM_API
    showBarkOptions.value = form.bark.server_url !== DEFAULT_BARK_SERVER || form.bark.group !== 'NRE' || Boolean(form.bark.sound)
    markClean()
  },
  { immediate: true }
)

watch(form, () => {
  revision++
  draftTestResult.value = null
  if (props.serverError) emit('clear-error')
}, { flush: 'sync' })

watch(() => form.type, () => { attempted.value = false })

watch(() => props.modelValue && form.type === 'telegram' && managed.value, (active, _, onCleanup) => {
  if (!active) return
  const reload = () => emit('reload-bots')
  window.addEventListener('focus', reload)
  onCleanup(() => window.removeEventListener('focus', reload))
}, { immediate: true })

watch(() => props.modelValue && (busy.value || isDirty.value), (active, _, onCleanup) => {
  if (!active) return
  const warn = (event) => {
    event.preventDefault()
    event.returnValue = ''
  }
  const removeGuard = router?.beforeEach((to, from) => {
    if (to.path === from.path && to.query.tab === from.query.tab) return true
    return !busy.value && guard.requestLeave()
  })
  window.addEventListener('beforeunload', warn)
  onCleanup(() => {
    removeGuard?.()
    window.removeEventListener('beforeunload', warn)
  })
})

function selectBot(id) {
  if (form.telegram.bot_id === id) return
  form.telegram.bot_id = id
  selectChat('')
}

function selectChat(id) {
  if (form.telegram.chat_id === id) return
  form.telegram.chat_id = id
  form.telegram.message_thread_id = ''
}

function selectCredential(mode) {
  form.telegram.credential_mode = mode
  if (mode === 'managed' && !form.telegram.bot_id) {
    const bot = props.managedBots.find((item) => item.enabled) || props.managedBots[0]
    form.telegram.bot_id = bot?.id || ''
  }
}

function hasStoredSecret(field) {
  return storedSecrets.value.includes(field)
}

function isSecretMarkedForClear(field) {
  return form.clear_secrets.includes(field)
}

function toggleClearSecret(field) {
  if (isSecretMarkedForClear(field)) {
    form.clear_secrets = form.clear_secrets.filter((item) => item !== field)
  } else {
    form.clear_secrets = [...form.clear_secrets, field]
    form.secrets[field] = ''
  }
}

function updateSecretField(field, value) {
  form.secrets[field] = value
  if (String(value || '').trim() && isSecretMarkedForClear(field)) {
    form.clear_secrets = form.clear_secrets.filter((item) => item !== field)
  }
}

function invalidHeader(row, field) {
  return headerError.value?.rowId === row.id && headerError.value.field === field
}

async function addWebhookHeader() {
  form.webhook.headers.push({ id: nextHeaderRowId(), key: '', value: '' })
  await nextTick()
  formRef.value?.querySelector('.alert-header-row:last-of-type input')?.focus()
}

async function removeWebhookHeader(index) {
  form.webhook.headers.splice(index, 1)
  await nextTick()
  const rows = formRef.value?.querySelectorAll('.alert-header-row')
  const row = rows?.[index] || rows?.[index - 1]
  const next = row?.querySelector('input') || formRef.value?.querySelector('.alert-more .alert-between button')
  next?.focus()
}

function toggleReceiveAllEvents(next) {
  form.receiveAllEvents = next
  if (!next && !customEventsInitialized) {
    form.events = ALERT_EVENT_TYPES.map(({ id }) => id)
    customEventsInitialized = true
  }
}

function toggleEventGroup(group) {
  form.events = group.selected
    ? form.events.filter((id) => !group.events.includes(id))
    : [...new Set([...form.events, ...group.events])]
}

function cancel() {
  if (!busy.value) guard.requestLeave(() => emit('update:modelValue', false))
}

function validatedPayload(channelId = '') {
  attempted.value = true
  const { error, payload } = buildChannelPayload(form, { channelId, t, storedSecrets: storedSecrets.value })
  if (error) {
    if (headerError.value && advancedWebhook.value) advancedWebhook.value.open = true
    if ((errors.value.thread || errors.value.apiBase) && telegramOptions.value) telegramOptions.value.open = true
    if (errors.value.server && barkOptions.value) barkOptions.value.open = true
    if ((errors.value.events || errors.value.cooldown) && rules.value) rules.value.open = true
    focusInvalidField(formRef.value)
    return null
  }
  return payload
}

function submitForm() {
  if (busy.value) return
  const payload = validatedPayload()
  if (payload) emit('submit', payload)
}

async function handleDraftTest() {
  if (busy.value) return
  const payload = validatedPayload(props.editingChannel?.id)
  if (!payload) return
  emit('clear-error')
  testingDraft.value = true
  draftTestResult.value = null
  const tested = revision
  try {
    const delivery = await testAlertChannelDraft(payload)
    if (tested !== revision) return
    const ok = delivery?.status === 'sent'
    draftTestResult.value = {
      ok,
      title: t(ok ? 'settings.alerts.draftTestSentTitle' : 'settings.alerts.draftTestFailedTitle'),
      message: ok ? t('settings.alerts.draftTestSentDesc') : redactDeliveryText(delivery?.error_message) || t('settings.alerts.feedbackTestCheckConfig')
    }
  } catch (err) {
    if (tested !== revision) return
    draftTestResult.value = {
      ok: false,
      title: t('settings.alerts.draftTestFailedTitle'),
      message: redactDeliveryText(err?.message) || t('settings.alerts.draftTestError')
    }
  } finally {
    testingDraft.value = false
  }
}
</script>

<style scoped>
.alert-form, .alert-actions { min-width: 0; container-type: inline-size; }
.alert-form fieldset { min-width: 0; padding: 0; margin: 0; border: 0; }
.alert-stack, .alert-actions {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.alert-compact { gap: var(--space-1-5); }
.alert-target, .alert-test-note {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  color: var(--color-text-secondary);
  line-height: 1.5;
  font-size: var(--text-xs);
  overflow-wrap: break-word; word-break: normal;
}
.alert-target { flex-wrap: wrap; margin-top: var(--space-1-5); }
.alert-target > span:first-child, .alert-test-note > span { flex-shrink: 0; font-size: 1rem; }
.alert-target > span:first-child { color: var(--color-success-text); }
.alert-target--plain, .alert-target--plain > span:first-child { color: var(--color-warning-text); }
.alert-target strong { font-family: var(--font-mono); font-weight: var(--font-medium); }
.alert-pair, .alert-address, .alert-header-row, .alert-name-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: start;
  gap: var(--space-4);
}

.alert-name-row { grid-template-columns: minmax(0, 1fr) auto; }
.alert-name-row :deep(.base-switch) { margin-top: 1.5rem; min-height: var(--control-height-md); align-items: center; }
.alert-address { grid-template-columns: minmax(0, 1fr) 7rem; }
.alert-address :deep(.base-select), .alert-stack :deep(.base-field .base-select) { width: 100%; }
.alert-header-row { grid-template-columns: 2fr 3fr auto; gap: var(--space-2); }
.alert-header-row .btn { padding-inline: var(--space-2); }
.alert-between, .alert-buttons, .alert-locked, .alert-label {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.alert-between { justify-content: space-between; }
.alert-locked { color: var(--color-text-secondary); }
.alert-locked > span { color: var(--color-primary); font-size: var(--text-lg); }
.alert-label { font-size: var(--text-sm); font-weight: var(--font-medium); gap: var(--space-1); }
.alert-choices {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.alert-choices label {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: var(--control-height-md);
  min-width: 0;
  gap: var(--space-1-5);
  border-radius: var(--radius-md);
  padding: var(--space-1) var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: color var(--duration-fast), background-color var(--duration-fast);
}

.alert-choices label > span { font-size: 1.125rem; flex-shrink: 0; }
.alert-choices input { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: 0; cursor: inherit; }
.alert-choices label:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.alert-choices label:has(input:checked) { background: var(--color-primary-50); color: var(--color-primary); }
.alert-choices label:has(input:focus-visible) { outline: 2px solid var(--color-focus-ring); outline-offset: 1px; }
.alert-form fieldset.alert-types {
  padding: 4px;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.alert-types label { flex: 1 1 0; min-height: var(--control-height-lg); }
.alert-types label:has(input:checked) {
  background: var(--color-bg-surface);
  box-shadow: inset 0 0 0 1px var(--color-border-default);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}
.alert-platforms label, .alert-cooldown label { min-height: var(--control-height-sm); padding-inline: var(--space-2); }
.alert-platforms label { padding-inline: var(--space-2); }
.alert-platforms label:has(input:checked) {
  background: var(--color-primary-subtle);
  box-shadow: inset 0 0 0 1px var(--color-primary);
}
.alert-more {
  min-width: 0;
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-3);
}
.alert-more + .alert-more { margin-top: calc(-1 * var(--space-2)); }
.alert-more summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  list-style: none;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  padding-block: var(--space-1);
  min-height: var(--control-height-md);
  cursor: pointer;
}
.alert-more summary::-webkit-details-marker { display: none; }
.alert-more[open] summary > .i-ph-caret-down { transform: rotate(180deg); }
.alert-more summary:hover, .alert-more[open] summary { color: var(--color-primary); }
.alert-more > .alert-stack { padding-top: var(--space-3); gap: var(--space-3); }
.alert-rules > :not(summary) { margin-block-start: var(--space-3); }
.alert-rules > .alert-stack { padding-top: 0; }
.alert-rules > .alert-compact { gap: var(--space-1-5); }
.alert-target, .alert-test-note {
  display: flex;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  color: var(--color-text-secondary);
  line-height: 1.5;
  font-size: var(--text-xs);
  overflow-wrap: break-word; word-break: normal;
}
.alert-target { flex-wrap: wrap; margin-top: var(--space-1-5); }
.alert-target > span:first-child, .alert-test-note > span { flex-shrink: 0; font-size: 1rem; }
.alert-target > span:first-child { color: var(--color-success-text); }
.alert-target--plain, .alert-target--plain > span:first-child { color: var(--color-warning-text); }
.alert-target strong { font-family: var(--font-mono); font-weight: var(--font-medium); }
.alert-rules small {
  margin-inline-start: auto;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  font-weight: normal;
  text-align: end;
}
.alert-rules[open] small { display: none; }
.alert-group-label { gap: var(--space-2); min-height: var(--control-height-sm); cursor: pointer; font-weight: var(--font-semibold); }
.alert-only { color: var(--color-text-secondary); }
.alert-event-items {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 11rem), 1fr));
  gap: var(--space-1) var(--space-3);
}

.alert-event-items label {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--control-height-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  cursor: pointer;
}

.alert-group-label input, .alert-event-items input { width: 1rem; height: 1rem; accent-color: var(--color-primary); flex: none; margin: 0; }
.alert-actions { flex: 1; width: 100%; gap: var(--space-3); }
.alert-actions > :not(.alert-buttons) { max-height: min(20dvh, 8rem); overflow-y: auto; overflow-wrap: break-word; word-break: normal; }
.alert-buttons > :first-child { margin-right: auto; }
@container (max-width: 35rem) {
  .alert-stack { gap: var(--space-4); }
  .alert-compact { gap: var(--space-2); }
  .alert-types label { flex-direction: column; padding: var(--space-2) var(--space-1); font-size: var(--text-xs); }
  .alert-cooldown { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); width: 100%; }
  .alert-platforms label, .alert-cooldown label { min-height: var(--control-height-md); }
  .alert-pair { grid-template-columns: minmax(0, 1fr); }
  .alert-address { grid-template-columns: minmax(0, 1fr) 6rem; gap: var(--space-2); }
  .alert-header-row { grid-template-columns: minmax(0, 1fr) auto; }
  .alert-header-row > .btn { grid-area: 1 / 2 / 3; align-self: center; }
  .alert-header-row + .alert-header-row { margin-top: var(--space-3); }
  .alert-event-items label, .alert-group-label { min-height: var(--control-height-md); }
  .alert-event-items { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .alert-event-items label { overflow-wrap: break-word; word-break: normal; }
}
@container (max-width: 26rem) {
  .alert-buttons { gap: var(--space-1); }
  .alert-buttons .btn { padding-inline: var(--space-2); }
  .alert-buttons .btn > span[aria-hidden] { display: none; }
  .alert-platforms label { padding-inline: var(--space-1-5); }
}
@container (max-width: 21rem) {
  .alert-types label { flex-basis: 40%; flex-direction: row; }
  .alert-buttons .btn--ghost { display: none; }
  .alert-name-row { gap: var(--space-2); }
  .alert-address { grid-template-columns: minmax(0, 1fr); }
}
@media (max-height: 480px) {
  .alert-actions { gap: var(--space-1); }
  .alert-actions > :not(.alert-buttons) { max-height: 4rem; }
}
</style>
