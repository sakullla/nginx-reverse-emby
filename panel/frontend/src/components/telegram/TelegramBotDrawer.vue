<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="md"
    :close-on-click-modal="false"
    :prevent-close="saving"
    data-testid="telegram-bot-drawer"
    @update:model-value="handleOpenUpdate"
  >
    <form ref="formRef" class="tg-drawer-form" novalidate @submit.prevent="submitForm">
      <BaseCallout v-if="formError" tone="danger" compact live data-testid="telegram-bot-form-error">
        {{ formError }}
      </BaseCallout>

      <section class="tg-drawer-section">
        <BaseField
          :label="t('telegramCenter.drawer.botTokenLabel')"
          :required="!editingBot"
        >
          <template #label-extra>
            <span v-if="editingBot?.has_bot_token" class="tg-stored" data-testid="telegram-drawer-vault-badge">
              <span class="i-ph-lock-simple" aria-hidden="true"></span>
              <span>{{ t('telegramCenter.drawer.vaultStoredBadge') }}</span>
            </span>
          </template>
          <div class="tg-drawer-verify-row">
            <BaseInput
              v-model="form.secrets.bot_token"
              input-type="password"
              autocomplete="new-password"
              :required="!editingBot"
              :placeholder="editingBot?.has_bot_token ? t('telegramCenter.drawer.vaultKeepPlaceholder') : t('telegramCenter.drawer.botTokenPlaceholder')"
              class="tg-drawer-verify-row__input"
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
              <span class="i-ph-check-circle" aria-hidden="true"></span>
              <span>{{ verifying ? t('telegramCenter.drawer.verifyingBtn') : t('telegramCenter.drawer.verifyBtn') }}</span>
            </BaseButton>
          </div>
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
            <p>{{ verifyResult.error }}</p>
            <p v-if="verifyResult.hint" class="tg-drawer-hint-line">{{ verifyResult.hint }}</p>
          </template>
        </BaseCallout>
        <div class="tg-drawer-grid">
          <BaseField :label="t('telegramCenter.drawer.nameLabel')" :required="Boolean(editingBot)">
            <BaseInput
              v-model="form.name"
              :required="Boolean(editingBot)"
              :placeholder="t('telegramCenter.drawer.namePlaceholder')"
              data-testid="telegram-bot-name-input"
              @keydown.enter.prevent="submitForm"
            />
          </BaseField>

          <BaseSwitch
            v-model="form.enabled"
            :label="t('telegramCenter.drawer.enabledLabel')"
            data-testid="telegram-bot-enabled-switch"
          />
        </div>
      </section>

      <details ref="advanced" class="tg-advanced">
        <summary data-testid="telegram-advanced-toggle">
          {{ t('telegramCenter.drawer.advanced') }}
          <span>{{ form.mode === 'webhook' ? t('telegramCenter.modes.webhook') : t('telegramCenter.modes.polling') }}</span>
          <i class="i-ph-caret-down" aria-hidden="true"></i>
        </summary>
        <section class="tg-drawer-section">
          <h4 class="tg-drawer-section__title">{{ t('telegramCenter.drawer.sectionMode') }}</h4>

          <BaseSegmented
            block
            :model-value="form.mode"
            :aria-label="t('telegramCenter.drawer.sectionMode')"
            :options="modeOptions"
            @update:model-value="selectMode"
          />
          <p class="tg-drawer-hint-line">{{ t('telegramCenter.modes.' + form.mode + 'Desc') }}</p>

          <div v-if="form.mode === 'webhook'" class="tg-drawer-stack">
            <BaseField
              :label="t('telegramCenter.drawer.webhookBaseLabel')"
              :description="t('telegramCenter.drawer.webhookBaseHint')"
              :error="webhookUrlError"
              required
            >
              <BaseInput
                v-model="form.webhook_base_url"
                input-type="url"
                mono
                required
                :placeholder="t('telegramCenter.drawer.webhookBasePlaceholder')"
                data-testid="telegram-webhook-base-input"
              />
            </BaseField>

            <div v-if="webhookEndpointPreview" class="tg-webhook-preview">
              <span class="tg-webhook-preview__label">{{ t('telegramCenter.drawer.webhookEndpointPreview') }}</span>
              <CopyField :value="webhookEndpointPreview" :label="t('telegramCenter.drawer.webhookEndpointPreview')" />
            </div>

            <BaseField
              :label="t('telegramCenter.drawer.webhookSecretLabel')"
              :description="t('telegramCenter.drawer.webhookSecretHint')"
              optional
            >
              <template #label-extra>
                <span v-if="editingBot?.has_webhook_secret" class="tg-stored">
                  <span class="i-ph-lock-simple" aria-hidden="true"></span>
                  <span>{{ t('telegramCenter.drawer.vaultStoredBadge') }}</span>
                </span>
              </template>
              <BaseInput
                v-model="form.secrets.webhook_secret"
                :disabled="form.rotate_webhook_secret"
                input-type="password"
                autocomplete="new-password"
                :placeholder="editingBot?.has_webhook_secret ? t('telegramCenter.drawer.vaultKeepPlaceholder') : t('telegramCenter.drawer.webhookSecretPlaceholder')"
                data-testid="telegram-webhook-secret-input"
              />
            </BaseField>

            <div v-if="editingBot?.has_webhook_secret" class="tg-drawer-switch-card">
              <BaseSwitch
                v-model="form.rotate_webhook_secret"
                :disabled="Boolean(form.secrets.webhook_secret.trim())"
                size="sm"
                :label="t('telegramCenter.drawer.rotateWebhookSecretLabel')"
                :description="t('telegramCenter.drawer.rotateWebhookSecretDesc')"
                data-testid="telegram-webhook-rotate-switch"
              />
            </div>
          </div>
        </section>

        <section class="tg-drawer-section">
          <h4 class="tg-drawer-section__title">{{ t('telegramCenter.drawer.sectionNetwork') }}</h4>

          <BaseField
            :label="t('telegramCenter.drawer.apiBaseLabel')"
            :description="t('telegramCenter.drawer.apiBaseHint')"
            optional
          >
            <BaseInput
              v-model="form.api_base_url"
              input-type="url"
              mono
              :placeholder="t('telegramCenter.drawer.apiBasePlaceholder')"
              data-testid="telegram-api-base-input"
            />
          </BaseField>

          <BaseField
            :label="t('telegramCenter.drawer.proxyUrlLabel')"
            :description="proxyDescription"
            optional
          >
            <template #label-extra>
              <div v-if="editingBot?.has_proxy_url" class="tg-secret-controls">
                <span class="tg-stored" :class="{ 'tg-stored--warning': isProxyMarkedClear }">
                  {{ isProxyMarkedClear ? t('telegramCenter.drawer.secretClearMarked') : t('telegramCenter.drawer.vaultStoredBadge') }}
                </span>
                <button
                  type="button"
                  class="tg-secret-clear-link"
                  data-testid="telegram-clear-proxy-btn"
                  @click="toggleClearProxy"
                >
                  {{ isProxyMarkedClear ? t('telegramCenter.drawer.secretUndoClearBtn') : t('telegramCenter.drawer.secretClearBtn') }}
                </button>
              </div>
            </template>
            <BaseInput
              :model-value="form.secrets.proxy_url"
              input-type="password"
              autocomplete="new-password"
              :placeholder="editingBot?.has_proxy_url && !isProxyMarkedClear ? t('telegramCenter.drawer.vaultKeepPlaceholder') : t('telegramCenter.drawer.proxyUrlPlaceholder')"
              data-testid="telegram-proxy-url-input"
              @update:model-value="updateProxyInput"
            />
          </BaseField>
        </section>
        <section class="tg-drawer-section">
          <div class="tg-drawer-switch-card">
            <BaseSwitch
              v-model="form.unauthorized_reply"
              :label="t('telegramCenter.drawer.unauthorizedReplyLabel')"
              :description="t('telegramCenter.drawer.unauthorizedReplyDesc')"
              data-testid="telegram-bot-unauth-switch"
            />
          </div>
        </section>
      </details>
      <details v-if="!editingBot" class="tg-advanced">
        <summary data-testid="telegram-botfather-guide">
          {{ t('telegramCenter.botFatherGuide.title') }}
          <i class="i-ph-caret-down" aria-hidden="true"></i>
        </summary>
        <ol class="tg-guide">
          <li>{{ t('telegramCenter.botFatherGuide.step1') }}</li>
          <li>{{ t('telegramCenter.botFatherGuide.step2') }}</li>
          <li>{{ t('telegramCenter.botFatherGuide.step3') }}</li>
        </ol>
        <CommandSnippet command="/newbot" :label="t('telegramCenter.botFatherGuide.commandLabel')" prompt="" compact />
      </details>
    </form>

    <template #footer>
      <div class="tg-drawer-footer">
        <BaseButton variant="ghost" :disabled="saving" @click="handleOpenUpdate(false)">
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
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { verifyTelegramBotDraft } from '../../api/telegram'
import {
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSwitch,
  BaseSegmented,
  CommandSnippet,
  CopyField
} from '../base'
import { useI18n } from '../../i18n'
import {
  buildBotPayload,
  buildBotVerifyPayload,
  buildWebhookEndpointPreview,
  createBotFormState,
  isValidHttpsUrl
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
let verificationRevision = 0
let verificationRequest = 0
let suggestedName = ''
const modeOptions = computed(() => ['polling', 'webhook'].map(mode => ({
  value: mode, label: t('telegramCenter.modes.' + mode), testId: 'telegram-mode-' + mode
})))
const verifying = ref(false)
const verifyResult = ref(null)

const form = reactive(createBotFormState(null))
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

const formError = computed(() => localError.value || props.serverError)

const drawerTitle = computed(() => {
  if (props.editingBot) return t('telegramCenter.drawer.editTitle')
  if (props.cloningFrom) return t('telegramCenter.drawer.cloneTitle')
  return t('telegramCenter.drawer.createTitle')
})

const drawerSubtitle = computed(() => {
  if (props.editingBot) return t('telegramCenter.drawer.editSubtitle')
  if (props.cloningFrom) return t('telegramCenter.drawer.cloneSubtitle')
  return t('telegramCenter.drawer.createSubtitle')
})

const webhookUrlError = computed(() => {
  if (form.mode !== 'webhook') return ''
  const raw = String(form.webhook_base_url || '').trim()
  if (!raw) return ''
  return isValidHttpsUrl(raw) ? '' : t('telegramCenter.drawer.webhookHttpsError')
})

const webhookEndpointPreview = computed(() => {
  if (form.mode !== 'webhook') return ''
  if (props.editingBot?.runtime?.webhook_url && !form.webhook_base_url) {
    return props.editingBot.runtime.webhook_url
  }
  return buildWebhookEndpointPreview(form.webhook_base_url, props.editingBot?.id || '')
})


const proxyDescription = computed(() => {
  const hint = t('telegramCenter.drawer.proxyUrlHint')
  if (props.editingBot?.proxy_summary && !isProxyMarkedClear.value) {
    return `${t('telegramCenter.drawer.proxyCurrentSummary', { summary: props.editingBot.proxy_summary })} · ${hint}`
  }
  return hint
})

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
    suggestedName = ''
    verifying.value = false
    if (open) {
      resetFromProps()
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
  if (form.mode === 'webhook' && !isValidHttpsUrl(form.webhook_base_url) && advanced.value) {
    advanced.value.open = true
  }
  const { error, payload } = buildBotPayload(form, {
    editingBot: props.editingBot,
    t
  })
  if (error) {
    localError.value = error
    focusError(!form.name.trim() ? 'telegram-bot-name-input' : 'telegram-webhook-base-input')
    return
  }
  emit('submit', payload)
}
</script>

<style scoped>
.tg-advanced {
  border-top: 1px solid var(--color-border-subtle);
}
.tg-advanced summary {
  display: flex;
  align-items: center;
  list-style: none;
  padding-block: var(--space-3);
  cursor: pointer;
  font-weight: var(--font-medium);
  font-size: var(--text-sm);
}
.tg-advanced summary i {
  margin-inline-start: auto;
}
.tg-advanced[open] summary i {
  transform: rotate(180deg);
}
.tg-advanced summary span {
  margin-left: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.tg-advanced .tg-drawer-section {
  margin-top: var(--space-3);
}

.tg-drawer-form {
  display: grid;
  gap: var(--space-5);
  overflow-wrap: anywhere;
  grid-template-columns: minmax(0, 1fr);
}

.tg-drawer-section {
  display: grid;
  gap: var(--space-3);
  padding-bottom: var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.tg-drawer-section:last-of-type {
  padding-bottom: 0;
  border-bottom: 0;
}

.tg-drawer-section__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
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
.tg-guide {
  display: grid;
  gap: var(--space-2);
  padding-inline-start: var(--space-5);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.65;
}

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

.tg-drawer-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
}

@media (max-width: 420px) {
  .tg-drawer-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-3);
  }

  .tg-drawer-grid > :last-child { margin-block-end: 0; }
}
</style>
