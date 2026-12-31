<template>
  <AuthShell ref="shell" setup :title="t(completedTokens ? 'setup.doneTitle' : 'setup.title')">
    <template v-if="completedTokens" #subtitle>
      <p>{{ t('setup.doneWarning') }}</p>
    </template>

    <section v-if="setupStatus !== 'ready' || alreadyCompleted" class="setup-status" aria-live="polite" data-testid="setup-status">
      <template v-if="alreadyCompleted">
        <p>{{ t('setup.errorAlreadyCompleted') }}</p>
        <BaseButton size="lg" @click="goToLogin">{{ t('setup.openLogin') }}</BaseButton>
      </template>
      <template v-else>
        <p>{{ t(setupStatus === 'failed' ? 'setup.statusError' : 'setup.statusLoading') }}</p>
        <BaseButton v-if="setupStatus === 'failed'" data-testid="retry-setup-status" @click="checkSetupStatus">
          {{ t('setup.statusRetry') }}
        </BaseButton>
      </template>
    </section>

    <form v-else-if="!completedTokens" class="setup-form" data-testid="setup-form-card" @submit.prevent="handleSubmit">
      <div>
        <AuthField
          id="setup-code-input"
          icon="i-ph-ticket"
          secret
          ref="codeField"
          v-model="setupCode"
          :label="t('setup.codeLabel')"
          :placeholder="t('setup.codePlaceholder')"
          :disabled="submitting"
          :error="fieldError('code')"
          error-id="setup-error"
          described-by="setup-code-hint"
          data-testid="setup-code-input"
          autocomplete="off"
          autofocus
          @update:model-value="clearError('code')"
        />
        <p id="setup-code-hint" class="setup-hint">{{ t('setup.codeHint') }}</p>
        <details ref="commandHelp" class="setup-command">
          <summary>
            <span class="i-ph-terminal-window" aria-hidden="true"></span>
            {{ t('setup.dockerCmdLabel') }}
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <CopyField
            value="docker logs nginx-reverse-emby"
            :label="t('setup.dockerCmdLabel')"
            data-testid="setup-docker-snippet"
          />
        </details>
      </div>

      <fieldset class="setup-mode" aria-describedby="setup-mode-hint" :disabled="submitting">
        <legend>{{ t('setup.modeLegend') }}</legend>
        <div class="setup-mode__options">
          <label>
            <input v-model="tokenMode" name="token-mode" type="radio" value="auto" data-testid="setup-mode-auto">
            {{ t('setup.modeAutoTitle') }}
          </label>
          <label>
            <input v-model="tokenMode" name="token-mode" type="radio" value="custom" data-testid="setup-mode-custom">
            {{ t('setup.modeCustomTitle') }}
          </label>
        </div>
        <p id="setup-mode-hint" class="setup-hint" data-testid="setup-token-roles">
          {{ t(tokenMode === 'auto' ? 'setup.modeAutoDesc' : 'setup.modeCustomDesc') }}
        </p>
      </fieldset>

      <div v-if="tokenMode === 'custom'" class="setup-custom-fields" data-testid="setup-custom-fields">
        <AuthField
          v-for="token in tokenTypes"
          :id="'setup-' + token.key + '-token'"
          :key="token.key"
          :ref="el => customFields[token.key] = el"
          v-model="customTokens[token.key]"
          :label="t(token.label)"
          :icon="token.key === 'panel' ? 'i-ph-key' : 'i-ph-hard-drives'"
          :placeholder="t('setup.customTokenPlaceholder')"
          :error="fieldError(token.key)"
          error-id="setup-error"
          :data-testid="'setup-' + token.key + '-token-input'"
          :disabled="submitting"
          autocomplete="new-password"
          secret
          @update:model-value="clearError(token.key)"
        />
      </div>

      <FieldError v-if="errorKey && !errorField" id="setup-error" data-testid="setup-error">
        {{ t(errorKey) }}
      </FieldError>
      <BaseButton type="submit" size="lg" :loading="submitting" :disabled="retrySeconds > 0" data-testid="setup-submit">
        {{ retrySeconds ? t('setup.errorRetryAfter', { seconds: retrySeconds }) : t('setup.submit') }}
      </BaseButton>
    </form>

    <section v-else class="setup-complete" data-testid="setup-complete-card">
      <FieldError v-if="!allReceived">{{ t('setup.errorIncomplete') }}</FieldError>
      <div class="setup-complete__tools">
        <span class="setup-complete__progress" :class="{ 'is-saved': allSaved }" role="status">
          <span :class="allSaved ? 'i-ph-check-circle-fill' : 'i-ph-checks'" aria-hidden="true"></span>
          {{ t('setup.savedCount', { count: savedCount, total: receivedTokens.length }) }}
        </span>
        <BaseButton
          size="sm"
          variant="ghost"
          :aria-pressed="!masked"
          data-testid="setup-toggle-secrets"
          @click="masked = !masked"
        >
          <span :class="masked ? 'i-ph-eye' : 'i-ph-eye-slash'" aria-hidden="true"></span>
          {{ t(masked ? 'setup.revealTokens' : 'setup.hideTokens') }}
        </BaseButton>
      </div>
      <div v-for="token in receivedTokens" :key="token.key" class="token-row" :class="{ 'token-row--saved': saved[token.key] }">
        <div class="token-row__head">
          <strong :id="token.key + '-token-label'">
            <span :class="token.key === 'panel' ? 'i-ph-key' : 'i-ph-hard-drives'" aria-hidden="true"></span>
            {{ t(token.label) }}
          </strong>
          <label>
            <input
              v-model="saved[token.key]"
              type="checkbox"
              :aria-labelledby="token.key + '-token-label ' + token.key + '-saved'"
              :data-testid="'checklist-' + token.key + '-saved'"
            >
            <span :id="token.key + '-saved'">{{ t('setup.tokenSaved') }}</span>
          </label>
        </div>
        <div class="token-row__value">
          <span v-if="masked" class="token-row__mask" :aria-label="t('setup.maskedTokens')" role="img">•••• •••• •••• ••••</span>
          <code v-else :data-testid="'generated-' + token.key + '-token'">{{ completedTokens[token.key] }}</code>
          <CopyButton
            size="sm"
            :value="completedTokens[token.key]"
            :allow-manual-copy="!masked"
            :error-message="masked ? t('setup.maskedCopyFailed') : ''"
            :label="t('ui.copy.copyNamed', { name: t(token.label) })"
            :data-testid="'copy-' + token.key + '-token'"
            @copied="saved[token.key] = true"
          />
        </div>
      </div>
      <div class="setup-actions">
        <CopyButton
          v-if="allReceived"
          show-label
          :label="t('setup.copyBoth')"
          :value="bothTokens"
          :allow-manual-copy="!masked"
          :error-message="masked ? t('setup.maskedCopyFailed') : ''"
          data-testid="copy-both-tokens"
          @copied="saved.panel = saved.register = true"
        />
        <BaseButton v-if="completedTokens.panel" size="lg" data-testid="enter-panel-btn" @click="router.push({ name: 'dashboard' })">
          {{ t('setup.enterPanel') }}
        </BaseButton>
        <BaseButton v-else size="lg" @click="goToLogin">{{ t('setup.openLogin') }}</BaseButton>
      </div>
    </section>
  </AuthShell>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { completeSetup, fetchSetupStatus } from '../api/setup'
import { markSetupCompleted } from '../router'
import { useAuthState } from '../context/useAuthState'
import { BaseButton, CopyField, FieldError } from '../components/base'
import CopyButton from '../components/common/CopyButton.vue'
import AuthField from '../components/layout/AuthField.vue'
import AuthShell from '../components/layout/AuthShell.vue'
import { useI18n } from '../i18n'

const router = useRouter()
const { clearCredentials, setToken } = useAuthState()
const { t } = useI18n()

const shell = ref(null)
const setupStatus = ref('loading')
const alreadyCompleted = ref(false)
const setupCode = ref('')
const codeField = ref(null)
const commandHelp = ref(null)
const tokenMode = ref('auto')
const customTokens = reactive({ panel: '', register: '' })
const customFields = {}
const submitting = ref(false)
const errorKey = ref('')
const errorField = ref('')
const completedTokens = ref(null)
const saved = reactive({ panel: false, register: false })
const masked = ref(true)
const retrySeconds = ref(0)
const tokenTypes = [
  { key: 'panel', label: 'setup.panelTokenLabel' },
  { key: 'register', label: 'setup.registerTokenLabel' }
]
const receivedTokens = computed(() => tokenTypes.filter(({ key }) => completedTokens.value?.[key]))
const allReceived = computed(() => receivedTokens.value.length === tokenTypes.length)
const savedCount = computed(() => receivedTokens.value.filter(({ key }) => saved[key]).length)
const allSaved = computed(() => allReceived.value && savedCount.value === tokenTypes.length)
const bothTokens = computed(() => receivedTokens.value.map(({ key, label }) =>
  t(label) + ': ' + completedTokens.value[key]
).join('\n'))

function concealTokens() {
  if (document.hidden) masked.value = true
}

let disposed = false
let retryTimer
onBeforeUnmount(() => {
  disposed = true
  clearInterval(retryTimer)
  document.removeEventListener('visibilitychange', concealTokens)
})
onMounted(() => {
  document.addEventListener('visibilitychange', concealTokens)
  checkSetupStatus()
})

function goToLogin() {
  markSetupCompleted()
  router.replace({ name: 'login' }).catch(() => {})
}

async function checkSetupStatus() {
  setupStatus.value = 'loading'
  const status = await fetchSetupStatus().catch(() => null)
  if (disposed) return
  if (!status?.ok) {
    setupStatus.value = 'failed'
  } else if (!status.setup_required) {
    goToLogin()
  } else {
    setupStatus.value = 'ready'
  }
}

function fieldError(field) {
  return errorField.value === field ? t(errorKey.value) : ''
}

function clearError(field) {
  if (!errorField.value || field === errorField.value || errorKey.value === 'setup.errorSameToken') {
    errorKey.value = ''
    errorField.value = ''
  }
}

watch(tokenMode, () => {
  if (errorField.value !== 'code') clearError(errorField.value)
})

function showError(key, field = '') {
  errorKey.value = key
  errorField.value = field
  if (field) {
    nextTick(() => {
      const input = field === 'code' ? codeField.value : customFields[field]
      input?.focus()
      input?.select()
    })
  }
}

function handleSetupError(err) {
  const code = err?.response?.data?.code || err?.code
  if (code === 'setup_already_completed') {
    alreadyCompleted.value = true
    nextTick(() => shell.value?.focusHeading())
  } else if (code === 'setup_code_expired' || code === 'expired_setup_code') {
    if (commandHelp.value) commandHelp.value.open = true
    showError('setup.errorExpiredCode', 'code')
  } else if (code === 'invalid_setup_code') {
    if (commandHelp.value) commandHelp.value.open = true
    showError('setup.errorInvalidCode', 'code')
  } else if (code === 'too_many_attempts' || err?.response?.status === 429) {
    const delay = Number(err?.response?.headers?.['retry-after'])
    if (!Number.isSafeInteger(delay) || delay <= 0) return showError('setup.errorTooManyAttempts')
    const until = Date.now() + delay * 1000
    retrySeconds.value = delay
    retryTimer = setInterval(() => {
      retrySeconds.value = Math.max(0, Math.ceil((until - Date.now()) / 1000))
      if (!retrySeconds.value) clearInterval(retryTimer)
    }, 1000)
  } else if (code === 'invalid_token') {
    showError('setup.errorInvalidToken')
  } else if ((!err?.response && !code) || err?.response?.status >= 500 || ['ERR_NETWORK', 'ECONNABORTED'].includes(code)) {
    showError('setup.errorConnection')
  } else {
    showError('setup.errorFailed')
  }
}

async function handleSubmit() {
  if (submitting.value || alreadyCompleted.value || completedTokens.value || setupStatus.value !== 'ready' || retrySeconds.value) return
  clearError(errorField.value)
  const code = setupCode.value.trim()
  if (!code) return showError('setup.errorEmptyCode', 'code')

  const payload = { setup_code: code }
  if (tokenMode.value === 'custom') {
    const panel = customTokens.panel.trim()
    const register = customTokens.register.trim()
    if (panel && panel.length < 16) return showError('setup.errorPanelTokenLength', 'panel')
    if (register && register.length < 16) return showError('setup.errorRegisterTokenLength', 'register')
    if (panel && panel === register) return showError('setup.errorSameToken', 'register')
    if (panel) payload.panel_token = panel
    if (register) payload.register_token = register
  }

  submitting.value = true
  try {
    const res = await completeSetup(payload)
    if (disposed) return
    if (res?.ok === false || res?.completed === false || res?.setup_required === true) {
      return handleSetupError(res)
    }
    const panel = typeof res?.panel_token === 'string' ? res.panel_token.trim() : ''
    const register = typeof res?.register_token === 'string' ? res.register_token.trim() : ''
    if (!panel && !register) return showError('setup.errorIncomplete')
    markSetupCompleted()
    clearCredentials()
    if (panel) setToken(panel)
    completedTokens.value = { panel, register }
    setupCode.value = customTokens.panel = customTokens.register = ''
    await nextTick()
    shell.value?.focusHeading()
  } catch (err) {
    if (!disposed) handleSetupError(err)
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.setup-form, .setup-complete, .setup-status, .setup-custom-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-5);
}

.setup-status { text-align: center; }
.setup-status p, .setup-hint { margin: 0; color: var(--color-text-tertiary); }

.setup-hint, .setup-command {
  font-size: var(--text-sm);
  line-height: 1.6;
}

.auth-field + .setup-hint { margin-top: var(--space-2); }

.setup-command {
  margin-top: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.setup-command summary {
  display: flex;
  align-items: center;
  min-height: var(--control-height-dense);
  gap: var(--space-1);
  cursor: pointer;
  color: var(--color-primary);
  font-weight: var(--font-medium);
  list-style: none;
}

.setup-command summary::-webkit-details-marker { display: none; }
.setup-command summary .i-ph-terminal-window { font-size: var(--text-md); }
.setup-command summary .i-ph-caret-down { transition: transform var(--duration-fast) var(--ease-default); }
.setup-command[open] summary .i-ph-caret-down { transform: rotate(180deg); }
.setup-command .copy-field { margin-top: var(--space-2); border: 0; background: var(--color-bg-surface); }
.setup-command :deep(.copy-field__value) { white-space: normal; overflow-wrap: break-word; word-break: normal; }

.setup-mode {
  margin: 0;
  padding: 0;
  border: 0;
  min-width: 0;
}

.setup-mode legend, .token-row strong {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
  padding: 0;
}

.setup-mode legend {
  margin-bottom: var(--space-2);
  font-weight: var(--font-semibold);
}

.setup-mode label, .token-row label, .token-row__head, .token-row__value {
  display: flex;
  align-items: center;
}

.setup-mode__options {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
  margin-bottom: var(--space-2);
}

.setup-mode label {
  gap: var(--space-2);
  cursor: pointer;
  min-height: 2.75rem;
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.setup-mode label:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
}

.setup-mode label:has(input:checked) {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.token-row label {
  gap: var(--space-2);
  cursor: pointer;
  min-height: 2rem;
}

.setup-mode input, .token-row input {
  width: 1rem;
  height: 1rem;
  margin: 0;
  cursor: inherit;
  flex-shrink: 0;
}

.setup-mode:disabled label { cursor: default; opacity: 0.6; }
.setup-custom-fields { gap: var(--space-4); }

.setup-complete__tools,
.setup-complete__progress,
.token-row strong {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.setup-complete__tools {
  justify-content: space-between;
  flex-wrap: wrap;
  padding-bottom: var(--space-2-5);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.setup-complete__progress > span,
.token-row strong > span {
  font-size: var(--text-md);
  color: var(--color-text-tertiary);
}

.setup-complete__progress.is-saved,
.setup-complete__progress.is-saved > span,
.token-row--saved label {
  color: var(--color-success-text);
}

.token-row .token-row__mask {
  font-family: var(--font-sans);
  font-size: var(--text-base);
  letter-spacing: 0.1em;
  color: var(--color-text-tertiary);
}

.token-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
}

.token-row__head {
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0 var(--space-2);
}

.token-row label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.token-row__value {
  min-width: 0;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2-5) var(--space-2) var(--space-2-5) var(--space-3-5);
  color: var(--color-text-primary);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  overflow-wrap: break-word;
  word-break: normal;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.token-row code { user-select: all; min-width: 0; }
.token-row__value :deep(.copy-button) {
  flex-shrink: 0;
  width: var(--control-height-lg);
  height: var(--control-height-lg);
  background: var(--color-bg-surface);
}

.token-row--saved .token-row__value {
  border-color: var(--color-success-border);
  background: var(--color-success-50);
}
.setup-complete { gap: var(--space-4); }

.setup-actions {
  display: grid;
  gap: var(--space-3);
  grid-template-columns: repeat(2, minmax(0, 1fr));
  margin-top: var(--space-2);
}

.setup-actions > :only-child { grid-column: 1 / -1; }
.setup-actions :deep(.btn--sm) { font-size: var(--text-base); min-height: 2.75rem; }

@media (max-width: 420px) {
  .setup-actions { grid-template-columns: minmax(0, 1fr); }
  .setup-mode label { padding-inline: var(--space-2); }
  .setup-mode__options { gap: var(--space-2); }
  .setup-complete__tools .btn { padding-inline: var(--space-2); }
  .setup-complete__tools { font-size: var(--text-xs); }
}

@media (max-width: 360px) {
  .setup-mode__options:lang(en) { grid-template-columns: minmax(0, 1fr); }
}
</style>
