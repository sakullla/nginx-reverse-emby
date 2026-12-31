<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="md"
    mobile-full
    :before-close="beforeClose"
    :prevent-close="saving"
    data-testid="telegram-bot-drawer"
    @update:model-value="handleOpenUpdate"
  >
    <form ref="formRef" class="tg-drawer-form" :aria-busy="saving" novalidate @submit.prevent="submitForm">
      <BaseCallout v-if="formError" tone="danger" compact live data-testid="telegram-bot-form-error">
        {{ formError }}
      </BaseCallout>

      <section class="tg-drawer-section">
        <BaseField
          :label="t('telegramCenter.drawer.botTokenLabel')"
          :required="!editingBot"
          :learn-more-href="!editingBot ? 'https://t.me/BotFather' : ''"
          :learn-more-label="t('telegramCenter.drawer.botFather')"
        >
          <template #label-extra>
            <span v-if="editingBot?.has_bot_token" class="tg-stored" data-testid="telegram-drawer-vault-badge">
              <span class="i-ph-lock-simple" aria-hidden="true"></span>
              <span>{{ t('telegramCenter.drawer.vaultStoredBadge') }}</span>
            </span>
          </template>
          <template #default="{ id }">
            <div class="tg-drawer-verify-row">
              <BaseInput
                :id="id"
                v-model="form.secrets.bot_token"
                input-type="password"
                autocomplete="new-password"
                :required="!editingBot"
                :placeholder="editingBot?.has_bot_token ? t('telegramCenter.drawer.vaultKeepPlaceholder') : t('telegramCenter.drawer.botTokenPlaceholder')"
                class="tg-drawer-verify-row__input"
                :disabled="saving"
                data-testid="telegram-bot-token-input"
                @keydown.enter.prevent="submitForm"
              />
              <BaseButton
                type="button"
                variant="secondary"
                :loading="verifying"
                :disabled="saving"
                data-testid="telegram-bot-verify-btn"
                @click="handleVerifyDraft"
              >
                <span>{{ verifying ? t('telegramCenter.drawer.verifyingBtn') : t('telegramCenter.drawer.verifyBtn') }}</span>
              </BaseButton>
            </div>
          </template>
        </BaseField>

        <BaseCallout
          v-if="verifyResult"
          :tone="verifyResult.ok ? 'success' : 'danger'"
          :title="verifyResult.ok ? t('telegramCenter.drawer.verifySuccessTitle') : t('telegramCenter.drawer.verifyFailedTitle')"
          compact
          live
          dismissible
          data-testid="telegram-bot-verify-result"
          @dismiss="verifyResult = null"
        >
          <p v-if="verifyResult.ok">
            {{
              t('telegramCenter.drawer.verifySuccessDetail', {
                displayName: verifyResult.bot_display_name || verifyResult.bot_username || '-',
                username: verifyResult.bot_username || '-',
                userId: verifyResult.bot_user_id || '-',
                latency: verifyResult.latency_ms ?? 0
              })
            }}
          </p>
          <template v-else>
            <p>{{ telegramDiagnostic(verifyResult.error) }}</p>
            <p v-if="verifyResult.hint" class="tg-drawer-hint-line">{{ telegramDiagnostic(verifyResult.hint) }}</p>
          </template>
        </BaseCallout>
        <div :class="{ 'tg-drawer-grid': startedDisabled }">
          <BaseField v-slot="{ id }" :label="t('telegramCenter.drawer.nameLabel')" :required="Boolean(editingBot)">
            <BaseInput
              :id="id"
              v-model="form.name"
              :required="Boolean(editingBot)"
              :placeholder="t('telegramCenter.drawer.namePlaceholder')"
              :disabled="saving"
              data-testid="telegram-bot-name-input"
              @keydown.enter.prevent="submitForm"
            />
          </BaseField>

          <BaseSwitch
            v-if="startedDisabled"
            v-model="form.enabled"
            :label="t('telegramCenter.drawer.enabledLabel')"
            :disabled="saving"
            data-testid="telegram-bot-enabled-switch"
          />
        </div>
      </section>

      <details ref="advanced" class="tg-advanced">
        <summary data-testid="telegram-advanced-toggle">
          {{ t('telegramCenter.drawer.advanced') }}
          <span>
            <template v-if="!form.enabled && !startedDisabled">{{ t('common.disabled') }} · </template>
            {{ form.mode === 'webhook' ? t('telegramCenter.modes.webhook') : t('telegramCenter.modes.polling') }}
          </span>
          <i class="i-ph-caret-down" aria-hidden="true"></i>
        </summary>
        <section class="tg-drawer-section">
          <BaseSegmented
            block
            :model-value="form.mode"
            :aria-label="t('telegramCenter.drawer.sectionMode')"
            :options="modeOptions"
            @update:model-value="selectMode"
          />
          <p v-if="form.mode === 'polling' && editingBot?.mode === 'webhook'" class="tg-drawer-hint-line">
            {{ t('telegramCenter.modes.pollingDesc') }}
          </p>

          <div v-if="form.mode === 'webhook'" class="tg-drawer-stack">
            <BaseField
              v-slot="{ id, invalid, describedBy }"
              :label="t('telegramCenter.drawer.webhookBaseLabel')"
              :error="webhookUrlError"
              required
            >
              <BaseInput
                :id="id"
                :invalid="invalid"
                :aria-describedby="describedBy"
                v-model="form.webhook_base_url"
                input-type="url"
                mono
                required
                :placeholder="t('telegramCenter.drawer.webhookBasePlaceholder')"
                :disabled="saving"
                data-testid="telegram-webhook-base-input"
              />
            </BaseField>

            <div v-if="webhookEndpointPreview" class="tg-webhook-preview">
              <span class="tg-webhook-preview__label">{{ t('telegramCenter.drawer.webhookEndpointPreview') }}</span>
              <CopyField :value="webhookEndpointPreview" :label="t('telegramCenter.drawer.webhookEndpointPreview')" />
            </div>

            <BaseField
              :label="t('telegramCenter.drawer.webhookSecretLabel')"
              :error="secretError"
            >
              <template #label-extra>
                <span v-if="editingBot?.has_webhook_secret" class="tg-stored">
                  <span class="i-ph-lock-simple" aria-hidden="true"></span>
                  <span>{{ t('telegramCenter.drawer.vaultStoredBadge') }}</span>
                </span>
              </template>
              <template #default="{ id, invalid, describedBy }">
                <BaseInput
                  :id="id"
                  :invalid="invalid"
                  :aria-describedby="describedBy"
                  v-model="form.secrets.webhook_secret"
                  :disabled="saving || form.rotate_webhook_secret"
                  input-type="password"
                  autocomplete="new-password"
                  :placeholder="editingBot?.has_webhook_secret ? t('telegramCenter.drawer.vaultKeepPlaceholder') : t('telegramCenter.drawer.webhookSecretPlaceholder')"
                  data-testid="telegram-webhook-secret-input"
                />
              </template>
            </BaseField>

            <div v-if="editingBot?.has_webhook_secret" class="tg-drawer-switch-card">
              <BaseSwitch
                v-model="form.rotate_webhook_secret"
                :disabled="saving || Boolean(form.secrets.webhook_secret.trim())"
                size="sm"
                :label="t('telegramCenter.drawer.rotateWebhookSecretLabel')"
                :hint="t('telegramCenter.drawer.rotateWebhookSecretDesc')"
                data-testid="telegram-webhook-rotate-switch"
              />
            </div>
          </div>
        </section>

        <section class="tg-drawer-section">
          <BaseField v-slot="{ id }" :label="t('telegramCenter.drawer.apiBaseLabel')">
            <BaseInput
              :id="id"
              v-model="form.api_base_url"
              input-type="url"
              mono
              :placeholder="t('telegramCenter.drawer.apiBasePlaceholder')"
              :disabled="saving"
              data-testid="telegram-api-base-input"
            />
          </BaseField>

          <BaseField
            :label="t('telegramCenter.drawer.proxyUrlLabel')"
            :description="proxySummary"
            :hint="t('telegramCenter.drawer.proxyUrlHint')"
          >
            <template #label-extra>
              <div v-if="editingBot?.has_proxy_url" class="tg-secret-controls">
                <span class="tg-stored" :class="{ 'tg-stored--warning': isProxyMarkedClear }">
                  {{ isProxyMarkedClear ? t('telegramCenter.drawer.secretClearMarked') : t('telegramCenter.drawer.vaultStoredBadge') }}
                </span>
                <button
                  type="button"
                  class="tg-secret-clear-link"
                  :disabled="saving"
                  data-testid="telegram-clear-proxy-btn"
                  @click="toggleClearProxy"
                >
                  {{ isProxyMarkedClear ? t('telegramCenter.drawer.secretUndoClearBtn') : t('telegramCenter.drawer.secretClearBtn') }}
                </button>
              </div>
            </template>
            <template #default="{ id, describedBy }">
              <BaseInput
                :id="id"
                :aria-describedby="describedBy"
                :model-value="form.secrets.proxy_url"
                input-type="password"
                autocomplete="new-password"
                :placeholder="editingBot?.has_proxy_url && !isProxyMarkedClear ? t('telegramCenter.drawer.vaultKeepPlaceholder') : t('telegramCenter.drawer.proxyUrlPlaceholder')"
                :disabled="saving"
                data-testid="telegram-proxy-url-input"
                @update:model-value="updateProxyInput"
              />
            </template>
          </BaseField>
        </section>
        <section class="tg-drawer-section">
          <BaseSwitch
            v-if="!editingBot && !startedDisabled"
            v-model="form.enabled"
            :label="t('telegramCenter.drawer.enabledLabel')"
            :disabled="saving"
            data-testid="telegram-bot-enabled-switch"
          />
          <BaseSwitch
            v-model="form.unauthorized_reply"
            :label="t('telegramCenter.drawer.unauthorizedReplyLabel')"
            :hint="t('telegramCenter.drawer.unauthorizedReplyDesc')"
            :disabled="saving"
            data-testid="telegram-bot-unauth-switch"
          />
        </section>
      </details>
    </form>

    <template #footer>
      <div class="tg-drawer-footer">
        <span v-if="isDirty && !saving" role="status" class="tg-unsaved" data-testid="telegram-unsaved">
          {{ t('settings.unsaved') }}
        </span>
        <BaseButton variant="ghost" :disabled="saving" data-testid="telegram-bot-cancel" @click="cancelForm">
          {{ t('common.cancel') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          :loading="saving"
          :disabled="verifying"
          data-testid="telegram-bot-submit-btn"
          @click="handleSaveClick"
        >
          {{ saving ? t('telegramCenter.drawer.savingBtn') : t(!editingBot && form.enabled ? 'telegramCenter.drawer.saveAndPair' : 'telegramCenter.drawer.saveBtn') }}
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
  <ConfirmDialog
    v-model="guard.confirmOpen.value"
    :title="t('infra.common.unsavedTitle')"
    :message="t('infra.common.unsavedMessage')"
    :confirm-text="t('infra.common.unsavedConfirm')"
    :cancel-text="t('infra.common.unsavedCancel')"
    data-test="telegram-unsaved-confirm"
    @confirm="guard.confirmLeave"
    @cancel="guard.cancelLeave"
  />
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { verifyTelegramBotDraft } from '../../api/telegram'
import {
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSwitch,
  BaseSegmented,
  ConfirmDialog,
  CopyField
} from '../base'
import { useI18n } from '../../i18n'
import {
  buildBotPayload,
  buildBotVerifyPayload,
  buildWebhookEndpointPreview,
  createBotFormState,
  isValidHttpsUrl,
  isValidWebhookSecret,
  telegramDiagnostic
} from './telegramModel'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  editingBot: { type: Object, default: null },
  cloningFrom: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  serverError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'submit', 'clear-error'])

const { t } = useI18n()

const formRef = ref(null)
const localError = ref('')
const advanced = ref(null)
// Active integrations can only be paused from the management menu, which
// confirms the impact on alert channels. New bots can start disabled.
const startedDisabled = ref(false)
let verificationRevision = 0
let verificationRequest = 0
let suggestedName = ''
const modeOptions = computed(() => ['polling', 'webhook'].map(mode => ({
  value: mode, disabled: props.saving, label: t('telegramCenter.modes.' + mode), testId: 'telegram-mode-' + mode
})))
const verifying = ref(false)
const verifyResult = ref(null)

const form = reactive(createBotFormState(null))
const { isDirty, markClean } = useDirtySnapshot(form)
const guard = useUnsavedGuard({ isDirty })
const isProxyMarkedClear = computed(() => form.clear_secrets.includes('proxy_url'))

watch(
  () => [form.secrets.bot_token, form.secrets.proxy_url, form.api_base_url, isProxyMarkedClear.value],
  () => {
    verificationRevision++
    verifyResult.value = null
  },
  { flush: 'sync' }
)

watch(() => form.secrets.bot_token, () => {
  if (suggestedName && form.name === suggestedName) form.name = ''
  suggestedName = ''
}, { flush: 'sync' })

watch(form, () => {
  localError.value = ''
  if (props.serverError) emit('clear-error')
}, { flush: 'sync' })

const formError = computed(() => localError.value || telegramDiagnostic(props.serverError))

const drawerTitle = computed(() => {
  if (props.editingBot) return t('telegramCenter.drawer.editTitle')
  if (props.cloningFrom) return t('telegramCenter.drawer.cloneTitle')
  return t('telegramCenter.drawer.createTitle')
})

const drawerSubtitle = computed(() => {
  if (props.editingBot) return t('telegramCenter.drawer.editSubtitle')
  if (props.cloningFrom) return t('telegramCenter.drawer.cloneSubtitle')
  return t('telegramCenter.bots.statusHint')
})

const webhookUrlError = computed(() => {
  if (form.mode !== 'webhook') return ''
  const raw = String(form.webhook_base_url || '').trim()
  if (!raw) return ''
  return isValidHttpsUrl(raw) ? '' : t('telegramCenter.drawer.webhookHttpsError')
})

const webhookEndpointPreview = computed(() => {
  if (form.mode !== 'webhook' || !props.editingBot) return ''
  const current = props.editingBot.runtime?.webhook_url
  if (!form.webhook_base_url && isValidHttpsUrl(current)) return current
  return buildWebhookEndpointPreview(form.webhook_base_url, props.editingBot.id)
})


const secretError = computed(() => form.mode === 'webhook' && !isValidWebhookSecret(form.secrets.webhook_secret)
  ? t('telegramCenter.drawer.webhookSecretHint')
  : '')

const proxySummary = computed(() => props.editingBot?.proxy_summary && !isProxyMarkedClear.value
  ? t('telegramCenter.drawer.proxyCurrentSummary', { summary: telegramDiagnostic(props.editingBot.proxy_summary) })
  : '')

function resetFromProps() {
  localError.value = ''
  verifyResult.value = null
  const source = props.editingBot || props.cloningFrom || null
  const next = createBotFormState(source, {
    clone: Boolean(!props.editingBot && props.cloningFrom),
    cloneSuffix: t('telegramCenter.drawer.cloneNameSuffix')
  })
  Object.assign(form, next)
}

watch(
  () => [props.modelValue, props.editingBot, props.cloningFrom],
  ([open]) => {
    verificationRevision++
    verificationRequest++
    guard.reset()
    suggestedName = ''
    verifying.value = false
    if (open) {
      resetFromProps()
      markClean()
      startedDisabled.value = !form.enabled
      if (advanced.value) advanced.value.open = false
    } else {
      Object.assign(form, createBotFormState())
      verifyResult.value = null
    }
  },
  { immediate: true }
)

onBeforeUnmount(() => { verificationRevision++ })

function focusError(field) {
  nextTick(() => {
    const input = formRef.value?.querySelector('[data-testid="' + field + '"] input')
    input?.focus()
    input?.scrollIntoView?.({ block: 'center' })
  })
}

watch(() => props.serverError, error => {
  if (!error) return
  nextTick(() => formRef.value?.querySelector('[data-testid="telegram-bot-form-error"]')?.scrollIntoView?.({ block: 'nearest' }))
})

function selectMode(mode) {
  form.mode = mode
  localError.value = ''
}

function toggleClearProxy() {
  if (isProxyMarkedClear.value) {
    form.clear_secrets = form.clear_secrets.filter((f) => f !== 'proxy_url')
  } else {
    form.clear_secrets = [...form.clear_secrets, 'proxy_url']
    form.secrets.proxy_url = ''
  }
}

function updateProxyInput(value) {
  form.secrets.proxy_url = value
  if (String(value || '').trim() && isProxyMarkedClear.value) {
    form.clear_secrets = form.clear_secrets.filter((f) => f !== 'proxy_url')
  }
}

function beforeClose() {
  if (props.saving) return false
  // A pending verification can auto-save the bot. Stop that chain even if
  // the user later decides to keep editing in the confirmation dialog.
  if (verifying.value) {
    verificationRevision++
    verificationRequest++
    verifying.value = false
  }
  return guard.requestLeave()
}

async function cancelForm() {
  if (await beforeClose()) handleOpenUpdate(false)
}

function handleOpenUpdate(open) {
  if (!open && props.saving) return
  emit('update:modelValue', open)
}

async function handleVerifyDraft() {
  if (verifying.value || props.saving) return
  localError.value = ''
  const { error, payload } = buildBotVerifyPayload(form, {
    editingBot: props.editingBot,
    t
  })
  if (error) {
    localError.value = error
    focusError('telegram-bot-token-input')
    return
  }
  const revision = verificationRevision
  const request = ++verificationRequest
  verifying.value = true
  verifyResult.value = null
  try {
    const result = await verifyTelegramBotDraft(payload)
    if (revision !== verificationRevision) return
    if (result?.ok && !form.name.trim()) {
      suggestedName = result.bot_display_name || result.bot_username || ''
      form.name = suggestedName
    }
    verifyResult.value = result || { ok: false, error: t('telegramCenter.feedback.actionFailed') }
  } catch (err) {
    if (revision !== verificationRevision) return
    verifyResult.value = {
      ok: false,
      error: err?.message || t('telegramCenter.feedback.actionFailed'),
      hint: ''
    }
  } finally {
    if (request === verificationRequest) verifying.value = false
  }
}

function handleSaveClick() {
  if (props.saving || verifying.value) return
  submitForm()
}

async function submitForm() {
  if (props.saving || verifying.value) return
  localError.value = ''
  if (!props.editingBot && !verifyResult.value?.ok) {
    const revision = verificationRevision
    await handleVerifyDraft()
    if (revision !== verificationRevision || !props.modelValue || !verifyResult.value?.ok) return
  }
  const invalidWebhook = form.mode === 'webhook' && !isValidHttpsUrl(form.webhook_base_url)
  if ((invalidWebhook || secretError.value) && advanced.value) {
    advanced.value.open = true
  }
  const { error, payload } = buildBotPayload(form, {
    editingBot: props.editingBot,
    t
  })
  if (error) {
    localError.value = error
    focusError(!form.name.trim() ? 'telegram-bot-name-input' : invalidWebhook ? 'telegram-webhook-base-input' : 'telegram-webhook-secret-input')
    return
  }
  emit('submit', payload)
}
</script>

<style scoped>
.tg-advanced summary {
  display: flex;
  align-items: center;
  list-style: none;
  padding-block: var(--space-3);
  cursor: pointer;
  font-weight: var(--font-medium);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.tg-advanced summary::-webkit-details-marker { display: none; }
.tg-advanced[open] summary, .tg-advanced summary:hover { color: var(--color-primary); }
.tg-advanced summary i {
  margin-inline-start: auto;
}
.tg-advanced[open] summary i {
  transform: rotate(180deg);
}
.tg-advanced[open] summary span { display: none; }
.tg-advanced summary span {
  margin-left: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.tg-advanced .tg-drawer-section {
  margin-top: var(--space-2);
}

.tg-drawer-form {
  display: grid;
  gap: var(--space-5);
  overflow-wrap: anywhere;
  grid-template-columns: minmax(0, 1fr);
}

.tg-drawer-section {
  display: grid;
  gap: var(--space-4);
  padding-bottom: var(--space-4);
}

.tg-drawer-section:last-of-type {
  padding-bottom: 0;
}

.tg-drawer-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
  gap: var(--space-4);
}

.tg-drawer-grid > :last-child { margin-block-end: var(--space-2); }
.tg-drawer-stack { display: grid; gap: var(--space-4); min-width: 0; }
.tg-stored {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.tg-stored--warning { color: var(--color-warning-text); }

.tg-drawer-verify-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.tg-drawer-verify-row__input {
  flex: 1;
  min-width: 0;
}

.tg-drawer-hint-line {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.tg-webhook-preview {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
}

.tg-webhook-preview__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.tg-secret-controls {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-left: auto;
  flex-wrap: wrap;
}

.tg-secret-clear-link {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-danger-text);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.tg-unsaved { margin-inline-end: auto; font-size: var(--text-xs); color: var(--color-warning-text); }
.tg-drawer-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
}

@media (max-width: 370px) {
  .tg-drawer-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-3);
  }

  .tg-drawer-grid > :last-child { margin-block-end: 0; }
}
</style>
