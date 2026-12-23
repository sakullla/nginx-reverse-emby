<template>
  <AuthShell
    variant="setup"
    wide
    :headline-line1="t('setup.heroHeadlineLine1')"
    :headline-line2="t('setup.heroHeadlineLine2')"
    :lede="t('setup.heroLede')"
  >
    <template #highlights>
      <ol class="setup-steps">
        <li v-for="(key, index) in heroStepKeys" :key="key" class="setup-steps__item">
          <span class="setup-steps__index">0{{ index + 1 }}</span>
          <span class="setup-steps__text">{{ t(key) }}</span>
        </li>
      </ol>
    </template>

    <section v-if="setupStatus !== 'ready'" class="setup-card" aria-live="polite" data-testid="setup-status">
      <h1 class="setup-card__title">{{ t('setup.title') }}</h1>
      <p class="setup-hint">{{ t(setupStatus === 'failed' ? 'setup.statusError' : 'setup.statusLoading') }}</p>
      <BaseButton v-if="setupStatus === 'failed'" data-testid="retry-setup-status" @click="checkSetupStatus">
        {{ t('setup.statusRetry') }}
      </BaseButton>
    </section>

    <section v-else-if="!completedTokens" class="setup-card" data-testid="setup-form-card">
      <div class="setup-card__header">
        <span class="setup-card__eyebrow">
          <span class="i-ph-shield-check" aria-hidden="true"></span>
          <span>{{ t('setup.badgeLabel') }}</span>
        </span>
        <h1 class="setup-card__title">{{ t('setup.title') }}</h1>
        <p class="setup-card__subtitle">{{ t('setup.subtitle') }}</p>
      </div>

      <ol class="setup-progress" :aria-label="t('setup.progressAria')">
        <li
          v-for="(step, index) in progressSteps"
          :key="step.id"
          class="setup-progress__step"
          :class="{ 'setup-progress__step--active': step.current, 'setup-progress__step--done': step.done }"
          :aria-current="step.current ? 'step' : undefined"
        >
          <span class="setup-progress__num">
            <span v-if="step.done" class="i-ph-check-bold" aria-hidden="true"></span>
            <template v-else>{{ index + 1 }}</template>
          </span>
          <span class="setup-progress__label">{{ step.label }}</span>
        </li>
      </ol>

      <form class="setup-form" @submit.prevent="handleSubmit">
        <div class="form-group">
          <label for="setup-code-input" class="setup-label">{{ t('setup.codeLabel') }}</label>
          <input
            id="setup-code-input"
            v-model="setupCode"
            type="text"
            class="input input--mono"
            :class="{ 'input--error': error }"
            data-testid="setup-code-input"
            :placeholder="t('setup.codePlaceholder')"
            :disabled="submitting || alreadyCompleted"
            autocomplete="off"
            spellcheck="false"
            autofocus
            :aria-invalid="error ? 'true' : undefined"
            :aria-describedby="error ? 'setup-error' : 'setup-code-hint'"
            @input="error = ''"
          >
          <CommandSnippet
            command="docker logs nginx-reverse-emby"
            :label="t('setup.dockerCmdLabel')"
            compact
            data-testid="setup-docker-snippet"
          />
          <p id="setup-code-hint" class="setup-hint">
            {{ t('setup.codeHintPrefix') }}<code>docker logs nginx-reverse-emby</code>{{ t('setup.codeHintMid') }}<code>One-time Setup Code</code>{{ t('setup.codeHintSuffix') }}
          </p>
        </div>

        <!-- Plain-language visual explanation of Panel Token vs Register Token -->
        <div class="token-roles" data-testid="setup-token-roles">
          <p class="token-roles__heading">{{ t('setup.rolesTitle') }}</p>
          <div class="token-roles__grid">
            <div class="token-role">
              <div class="token-role__head">
                <span class="token-role__icon i-ph-user-circle-check" aria-hidden="true"></span>
                <strong class="token-role__title">{{ t('setup.rolePanelTitle') }}</strong>
                <span class="token-role__badge token-role__badge--primary">{{ t('setup.rolePanelBadge') }}</span>
              </div>
              <p class="token-role__desc">{{ t('setup.rolePanelDesc') }}</p>
            </div>
            <div class="token-role">
              <div class="token-role__head">
                <span class="token-role__icon i-ph-hard-drives" aria-hidden="true"></span>
                <strong class="token-role__title">{{ t('setup.roleRegisterTitle') }}</strong>
                <span class="token-role__badge">{{ t('setup.roleRegisterBadge') }}</span>
              </div>
              <p class="token-role__desc">{{ t('setup.roleRegisterDesc') }}</p>
            </div>
          </div>
        </div>

        <fieldset class="setup-mode">
          <legend class="setup-label setup-mode__legend">{{ t('setup.modeLegend') }}</legend>
          <label class="setup-mode__option" :class="{ 'setup-mode__option--active': tokenMode === 'auto' }">
            <input v-model="tokenMode" type="radio" value="auto" :disabled="submitting" data-testid="setup-mode-auto">
            <span>
              <strong>{{ t('setup.modeAutoTitle') }}</strong>
              <small>{{ t('setup.modeAutoDesc') }}</small>
            </span>
          </label>
          <label class="setup-mode__option" :class="{ 'setup-mode__option--active': tokenMode === 'custom' }">
            <input v-model="tokenMode" type="radio" value="custom" :disabled="submitting" data-testid="setup-mode-custom">
            <span>
              <strong>{{ t('setup.modeCustomTitle') }}</strong>
              <small>{{ t('setup.modeCustomDesc') }}</small>
            </span>
          </label>
        </fieldset>

        <div v-if="tokenMode === 'custom'" class="setup-custom-fields" data-testid="setup-custom-fields">
          <div class="form-group">
            <label for="setup-panel-token" class="setup-label">{{ t('setup.customPanelTokenLabel') }}</label>
            <div class="input-wrap">
              <input
                id="setup-panel-token"
                v-model="customPanelToken"
                :type="revealCustom ? 'text' : 'password'"
                class="input input--mono input--with-action"
                data-testid="setup-panel-token-input"
                :placeholder="t('setup.customTokenPlaceholder')"
                :disabled="submitting"
                autocomplete="new-password"
                @input="error = ''"
              >
              <button
                type="button"
                class="reveal-btn"
                :aria-pressed="revealCustom"
                :aria-label="revealCustom ? t('common.hide') : t('common.show')"
                :title="revealCustom ? t('common.hide') : t('common.show')"
                @click="revealCustom = !revealCustom"
              >
                <span :class="revealCustom ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
              </button>
            </div>
          </div>
          <div class="form-group">
            <label for="setup-register-token" class="setup-label">{{ t('setup.customRegisterTokenLabel') }}</label>
            <input
              id="setup-register-token"
              v-model="customRegisterToken"
              :type="revealCustom ? 'text' : 'password'"
              class="input input--mono"
              data-testid="setup-register-token-input"
              :placeholder="t('setup.customTokenPlaceholder')"
              :disabled="submitting"
              autocomplete="new-password"
              @input="error = ''"
            >
          </div>
        </div>

        <FieldError v-if="error" id="setup-error" class="setup-error" data-testid="setup-error">{{ error }}</FieldError>

        <BaseButton v-if="alreadyCompleted" class="btn--full" @click="goToLogin">
          {{ t('setup.openLogin') }}
        </BaseButton>
        <BaseButton
          v-else
          type="submit"
          variant="primary"
          size="lg"
          :loading="submitting"
          class="btn--full"
          data-testid="setup-submit"
        >
          {{ t('setup.submit') }}
        </BaseButton>
      </form>
    </section>

    <section v-else class="setup-card setup-card--done" data-testid="setup-complete-card">
      <div class="setup-card__header">
        <div class="setup-done-badge" aria-hidden="true">
          <span class="i-ph-check-bold"></span>
        </div>
        <h1 class="setup-card__title">{{ t('setup.doneTitle') }}</h1>
        <p class="setup-card__subtitle">{{ t('setup.doneSubtitlePrefix') }}<code>bootstrap.json</code>{{ t('setup.doneSubtitleSuffix') }}</p>
      </div>

      <ol class="setup-progress" :aria-label="t('setup.progressAria')">
        <li
          v-for="(step, index) in progressSteps"
          :key="step.id"
          class="setup-progress__step"
          :class="{ 'setup-progress__step--done': step.done, 'setup-progress__step--active': step.current }"
        >
          <span class="setup-progress__num">
            <span v-if="step.done" class="i-ph-check-bold" aria-hidden="true"></span>
            <template v-else>{{ index + 1 }}</template>
          </span>
          <span class="setup-progress__label">{{ step.label }}</span>
        </li>
      </ol>

      <BaseCallout tone="warning" compact role="alert" class="setup-warning">
        {{ t('setup.doneWarning') }}
      </BaseCallout>

      <BaseButton
        variant="secondary"
        class="btn--full setup-copy-both"
        data-testid="copy-both-tokens"
        @click="copyBothTokens"
      >
        <span :class="copiedKey === 'both' ? 'i-ph-check-bold' : 'i-ph-copy-simple'" aria-hidden="true"></span>
        <span>{{ copiedKey === 'both' ? t('setup.copiedBoth') : t('setup.copyBoth') }}</span>
      </BaseButton>

      <div class="token-cards">
        <div class="token-card">
          <div class="token-card__head">
            <div class="token-card__meta">
              <span class="token-card__label">
                <span class="i-ph-user-circle-check token-card__icon" aria-hidden="true"></span>
                <span>{{ t('setup.panelTokenLabel') }}</span>
              </span>
              <span class="token-card__hint">{{ t('setup.panelTokenHint') }}</span>
            </div>
            <BaseButton
              variant="secondary"
              size="sm"
              data-testid="copy-panel-token"
              @click="copyTokenValue('panel', completedTokens.panel_token)"
            >
              <span :class="copiedKey === 'panel' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
              {{ copiedKey === 'panel' ? t('common.copied') : t('common.copy') }}
            </BaseButton>
          </div>
          <code class="token-card__value" data-testid="generated-panel-token">{{ completedTokens.panel_token }}</code>
        </div>

        <div class="token-card">
          <div class="token-card__head">
            <div class="token-card__meta">
              <span class="token-card__label">
                <span class="i-ph-hard-drives token-card__icon" aria-hidden="true"></span>
                <span>{{ t('setup.registerTokenLabel') }}</span>
              </span>
              <span class="token-card__hint">{{ t('setup.registerTokenHint') }}</span>
            </div>
            <BaseButton
              variant="secondary"
              size="sm"
              data-testid="copy-register-token"
              @click="copyTokenValue('register', completedTokens.register_token)"
            >
              <span :class="copiedKey === 'register' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
              {{ copiedKey === 'register' ? t('common.copied') : t('common.copy') }}
            </BaseButton>
          </div>
          <code class="token-card__value" data-testid="generated-register-token">{{ completedTokens.register_token }}</code>
        </div>
      </div>

      <div
        class="save-checklist"
        :class="{ 'save-checklist--ready': bothTokensSaved }"
        data-testid="setup-saved-checklist"
      >
        <p class="save-checklist__title">{{ t('setup.checklistTitle') }}</p>
        <label class="save-checklist__item">
          <input v-model="savedChecklist.panel" type="checkbox" data-testid="checklist-panel-saved">
          <span>{{ t('setup.checklistPanel') }}</span>
        </label>
        <label class="save-checklist__item">
          <input v-model="savedChecklist.register" type="checkbox" data-testid="checklist-register-saved">
          <span>{{ t('setup.checklistRegister') }}</span>
        </label>
        <p class="save-checklist__note">
          <span :class="bothTokensSaved ? 'i-ph-check-circle' : 'i-ph-info'" aria-hidden="true"></span>
          <span>{{ bothTokensSaved ? t('setup.checklistAllSaved') : t('setup.checklistReminder') }}</span>
        </p>
      </div>

      <BaseButton
        variant="primary"
        size="lg"
        class="btn--full"
        data-testid="enter-panel-btn"
        @click="enterPanel"
      >
        {{ t('setup.enterPanel') }}
        <span class="i-ph-arrow-right" aria-hidden="true"></span>
      </BaseButton>
    </section>
  </AuthShell>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { completeSetup, fetchSetupStatus } from '../api/setup'
import { markSetupCompleted } from '../router'
import { useAuthState } from '../context/useAuthState'
import { copyText } from '../utils/clipboard'
import { messageStore } from '../stores/messages'
import { BaseButton, BaseCallout, CommandSnippet, FieldError } from '../components/base'
import AuthShell from '../components/layout/AuthShell.vue'
import { useI18n } from '../i18n'

const router = useRouter()
const { clearCredentials, setToken } = useAuthState()
const { t } = useI18n()

const heroStepKeys = ['setup.step1', 'setup.step2', 'setup.step3']

const setupStatus = ref('loading')
const alreadyCompleted = ref(false)
const setupCode = ref('')
const tokenMode = ref('auto')
const customPanelToken = ref('')
const customRegisterToken = ref('')
const revealCustom = ref(false)
const submitting = ref(false)
const error = ref('')
const completedTokens = ref(null)
const copiedKey = ref('')
const savedChecklist = reactive({ panel: false, register: false })
const bothTokensSaved = computed(() => savedChecklist.panel && savedChecklist.register)
const progressSteps = computed(() => [
  { id: 'code', label: t('setup.progressCode'), done: Boolean(completedTokens.value) || Boolean(setupCode.value.trim()), current: !setupCode.value.trim() && !completedTokens.value },
  { id: 'tokens', label: t('setup.progressTokens'), done: Boolean(completedTokens.value), current: Boolean(setupCode.value.trim()) && !completedTokens.value },
  { id: 'enter', label: t('setup.progressEnter'), done: false, current: Boolean(completedTokens.value) }
])
let copyResetTimer = null

onBeforeUnmount(() => {
  if (copyResetTimer) {
    clearTimeout(copyResetTimer)
    copyResetTimer = null
  }
})

onMounted(checkSetupStatus)

function goToLogin() {
  markSetupCompleted()
  router.replace({ name: 'login' }).catch(() => {})
}

async function checkSetupStatus() {
  setupStatus.value = 'loading'
  const status = await fetchSetupStatus().catch(() => null)
  if (!status?.ok) {
    setupStatus.value = 'failed'
    return
  }
  if (!status.setup_required) {
    goToLogin()
    return
  }
  setupStatus.value = 'ready'
}

function formatSetupError(err, code) {
  if (code === 'invalid_setup_code') return t('setup.errorInvalidCode')
  if (code === 'too_many_attempts') return t('setup.errorTooManyAttempts')
  if (code === 'setup_already_completed') return t('setup.errorAlreadyCompleted')
  return err?.response?.data?.message || err?.message || t('setup.errorFailed')
}

async function handleSubmit() {
  if (submitting.value || alreadyCompleted.value || setupStatus.value !== 'ready') return
  error.value = ''

  const code = setupCode.value.trim()
  if (!code) {
    error.value = t('setup.errorEmptyCode')
    return
  }

  const payload = { setup_code: code }
  if (tokenMode.value === 'custom') {
    const panelToken = customPanelToken.value.trim()
    const registerToken = customRegisterToken.value.trim()
    if (panelToken && panelToken.length < 16) {
      error.value = t('setup.errorPanelTokenLength')
      return
    }
    if (registerToken && registerToken.length < 16) {
      error.value = t('setup.errorRegisterTokenLength')
      return
    }
    if (panelToken) payload.panel_token = panelToken
    if (registerToken) payload.register_token = registerToken
  }

  submitting.value = true
  try {
    const res = await completeSetup(payload)
    markSetupCompleted()
    clearCredentials()
    if (res?.panel_token) {
      setToken(res.panel_token)
    }
    savedChecklist.panel = false
    savedChecklist.register = false
    completedTokens.value = {
      panel_token: res?.panel_token || '',
      register_token: res?.register_token || ''
    }
  } catch (err) {
    const errorCode = err?.response?.data?.code || err?.code
    alreadyCompleted.value = errorCode === 'setup_already_completed'
    error.value = formatSetupError(err, errorCode)
  } finally {
    submitting.value = false
  }
}

function scheduleCopyReset() {
  if (copyResetTimer) clearTimeout(copyResetTimer)
  copyResetTimer = setTimeout(() => {
    copiedKey.value = ''
    copyResetTimer = null
  }, 1800)
}

async function copyTokenValue(key, value) {
  if (!value) return
  const result = await copyText(value)
  if (result.ok) {
    copiedKey.value = key
    if (key === 'panel') savedChecklist.panel = true
    if (key === 'register') savedChecklist.register = true
    messageStore.success(t('common.copiedToClipboard'))
    scheduleCopyReset()
    return
  }
  messageStore.error(result.error || t('common.copyFailed'))
}

async function copyBothTokens() {
  const tokens = completedTokens.value
  if (!tokens?.panel_token && !tokens?.register_token) return
  const lines = [
    `${t('setup.panelTokenLabel')}: ${tokens.panel_token || ''}`,
    `${t('setup.registerTokenLabel')}: ${tokens.register_token || ''}`
  ].join('\n')
  const result = await copyText(lines)
  if (result.ok) {
    copiedKey.value = 'both'
    savedChecklist.panel = true
    savedChecklist.register = true
    messageStore.success(t('common.copiedToClipboard'))
    scheduleCopyReset()
    return
  }
  messageStore.error(result.error || t('common.copyFailed'))
}

async function enterPanel() {
  await router.push({ name: 'dashboard' })
}
</script>

<style scoped>
/* Showcase step rail inside AuthShell #highlights */
.setup-steps {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.setup-steps__item {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.setup-steps__index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 26px;
  height: 24px;
  padding: 0 var(--space-1);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  box-shadow: var(--shadow-xs);
  flex-shrink: 0;
  margin-top: 1px;
}

.setup-steps__text {
  line-height: 1.5;
}

/* Right-pane architectural setup card */
.setup-card {
  width: 100%;
  max-width: 512px;
  padding: var(--space-8);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-container-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.setup-card__header {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-2);
  margin-bottom: var(--space-5);
}

.setup-card__eyebrow {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, var(--color-border-default));
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.setup-done-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  border: 1px solid var(--color-success-border);
  border-radius: var(--radius-lg);
  background: var(--color-success-soft);
  color: var(--color-success-text);
  font-size: 1.25rem;
}

.setup-card__title {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.025em;
  line-height: var(--leading-tight);
  color: var(--color-text-primary);
}

.setup-card__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.setup-card__subtitle code,
.setup-hint code {
  font-family: var(--font-mono);
  font-size: 0.9em;
  padding: 0.05em 0.35em;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}

/* Connected stepper progress indicator */
.setup-progress {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
  margin: 0 0 var(--space-5);
  padding: var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
  list-style: none;
}

.setup-progress__step {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  padding: var(--space-1-5) var(--space-2);
  border-radius: var(--radius-md);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.setup-progress__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.setup-progress__num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.setup-progress__step--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

.setup-progress__step--active .setup-progress__num {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.setup-progress__step--done {
  color: var(--color-text-secondary);
}

.setup-progress__step--done .setup-progress__num {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
  color: var(--color-success-text);
}

.setup-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.setup-label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.setup-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.6;
}

/* Plain-language token roles comparison */
.token-roles {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
}

.token-roles__heading {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.token-roles__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
}

.token-role {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  min-width: 0;
}

.token-role__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.token-role__icon {
  color: var(--color-primary);
  font-size: 0.95rem;
  flex-shrink: 0;
}

.token-role__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.token-role__badge {
  margin-left: auto;
  padding: 1px var(--space-1-5);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.token-role__badge--primary {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 24%, var(--color-border-subtle));
  color: var(--color-primary);
}

.token-role__desc {
  margin: 0;
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.input-wrap {
  position: relative;
}

.input {
  width: 100%;
  height: var(--control-height-lg);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-canvas);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.input::placeholder {
  font-family: var(--font-sans);
  color: var(--color-text-muted);
  opacity: 1;
}

.input:hover:not(:disabled) {
  border-color: var(--color-border-strong);
}

.input--mono {
  font-family: var(--font-mono);
}

.input--with-action {
  padding-right: 2.85rem;
}

.input:focus {
  border-color: var(--color-border-focus);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-focus);
}

.input:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.input--error,
.input--error:focus,
.input--error:hover:not(:disabled) {
  border-color: var(--color-danger);
}

.input--error:focus {
  box-shadow: var(--shadow-focus-danger);
}

.reveal-btn {
  position: absolute;
  top: 50%;
  right: var(--space-1-5);
  transform: translateY(-50%);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  cursor: pointer;
}

.reveal-btn:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.reveal-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.setup-mode {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  border: 0;
  min-width: 0;
}

.setup-mode__legend {
  padding: 0;
  margin-bottom: var(--space-1-5);
}

.setup-mode__option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-canvas);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.setup-mode__option:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.setup-mode__option:focus-within {
  box-shadow: var(--shadow-focus);
}

.setup-mode__option--active,
.setup-mode__option--active:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.setup-mode__option input {
  margin-top: 3px;
  accent-color: var(--color-primary);
}

.setup-mode__option strong {
  display: block;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.setup-mode__option small {
  display: block;
  margin-top: 2px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.setup-custom-fields {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.setup-error {
  margin: 0;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.setup-warning {
  margin-bottom: var(--space-3-5);
}

.setup-copy-both {
  margin-bottom: var(--space-3-5);
}

.token-cards {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  margin-bottom: var(--space-4);
}

.token-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
}

.token-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2);
}

.token-card__meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.token-card__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.token-card__icon {
  color: var(--color-primary);
  font-size: 0.95rem;
}

.token-card__hint {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.token-card__value {
  padding: var(--space-2) var(--space-2-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  word-break: break-all;
  user-select: all;
}

/* Pre-enter confirmation checklist */
.save-checklist {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  margin-bottom: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.save-checklist--ready {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
}

.save-checklist__title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.save-checklist__item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.save-checklist__item input {
  width: 1rem;
  height: 1rem;
  accent-color: var(--color-primary);
  flex-shrink: 0;
}

.save-checklist__note {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  margin: var(--space-0-5) 0 0;
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.save-checklist--ready .save-checklist__note {
  color: var(--color-success-text);
  font-weight: var(--font-medium);
}

.btn--full {
  width: 100%;
}

@media (max-width: 640px) {
  .setup-card {
    padding: var(--space-5) var(--space-4);
  }

  .setup-card__title {
    font-size: var(--text-xl);
  }

  .setup-progress {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-1);
  }

  .token-roles__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
