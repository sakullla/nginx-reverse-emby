<template>
  <div class="setup-page">
    <div class="setup-backdrop" aria-hidden="true">
      <span class="setup-backdrop__glow setup-backdrop__glow--a"></span>
      <span class="setup-backdrop__glow setup-backdrop__glow--b"></span>
    </div>

    <div class="setup-toolbar">
      <LanguageSwitcher compact />
      <ThemeSelector v-if="themeContext" />
    </div>

    <main class="setup-main">
      <div v-if="!completedTokens" class="setup-card" data-testid="setup-form-card">
        <div class="setup-card__art" aria-hidden="true">
          <svg class="setup-art" viewBox="0 0 280 96" fill="none" focusable="false">
            <path class="setup-art__link" d="M62 48H112M168 48H218" />
            <rect class="setup-art__plate" x="18" y="26" width="44" height="44" rx="12" />
            <path class="setup-art__ring" d="M30 42l6 6-6 6M40 56h12" />
            <rect class="setup-art__node" x="218" y="24" width="44" height="48" rx="12" />
            <rect class="setup-art__key" x="232" y="44" width="16" height="14" rx="3" />
            <path class="setup-art__ring" d="M235 44v-4a5 5 0 0 1 10 0v4" />
            <circle class="setup-art__spark" cx="96" cy="22" r="3" />
            <circle class="setup-art__spark" cx="190" cy="80" r="2" />
          </svg>
          <span class="setup-card__mark"><BrandMark /></span>
        </div>

        <div class="setup-card__header">
          <h1 class="setup-card__title">{{ t('setup.title') }}</h1>
          <p class="setup-card__subtitle">{{ t('setup.subtitle') }}</p>
        </div>

        <ol class="setup-progress" :aria-label="t('setup.progressAria')">
          <li
            v-for="(step, index) in progressSteps"
            :key="step.id"
            class="setup-progress__step"
            :class="{ 'setup-progress__step--active': index < 2 }"
          >
            <span class="setup-progress__num">{{ index + 1 }}</span>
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
              :disabled="submitting"
              autocomplete="off"
              spellcheck="false"
              autofocus
              :aria-invalid="error ? 'true' : undefined"
              :aria-describedby="error ? 'setup-error' : 'setup-code-hint'"
            >
            <p id="setup-code-hint" class="setup-hint">
              {{ t('setup.codeHintPrefix') }}<code>docker logs nginx-reverse-emby</code>{{ t('setup.codeHintMid') }}<code>One-time Setup Code</code>{{ t('setup.codeHintSuffix') }}
            </p>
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
                  class="input input--with-action"
                  data-testid="setup-panel-token-input"
                  :placeholder="t('setup.customTokenPlaceholder')"
                  :disabled="submitting"
                  autocomplete="new-password"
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
                class="input"
                data-testid="setup-register-token-input"
                :placeholder="t('setup.customTokenPlaceholder')"
                :disabled="submitting"
                autocomplete="new-password"
              >
            </div>
          </div>

          <FieldError v-if="error" id="setup-error" class="setup-error" data-testid="setup-error">{{ error }}</FieldError>

          <BaseButton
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
      </div>

      <div v-else class="setup-card setup-card--done" data-testid="setup-complete-card">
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

        <div class="token-cards">
          <div class="token-card">
            <div class="token-card__head">
              <span class="token-card__label">{{ t('setup.panelTokenLabel') }}</span>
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
              <span class="token-card__label">{{ t('setup.registerTokenLabel') }}</span>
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

        <BaseButton
          variant="primary"
          size="lg"
          class="btn--full"
          data-testid="enter-panel-btn"
          @click="enterPanel"
        >
          {{ t('setup.enterPanel') }}
        </BaseButton>
      </div>
    </main>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { completeSetup, fetchSetupStatus } from '../api/setup'
import { markSetupCompleted } from '../router'
import { useAuthState } from '../context/useAuthState'
import { useOptionalTheme } from '../context/ThemeContext'
import { copyText } from '../utils/clipboard'
import { messageStore } from '../stores/messages'
import { BaseButton, BaseCallout, FieldError } from '../components/base'
import BrandMark from '../components/base/BrandMark.vue'
import ThemeSelector from '../components/base/ThemeSelector.vue'
import LanguageSwitcher from '../components/base/LanguageSwitcher.vue'
import { BRAND_NAME } from '../constants/brand'
import { useI18n } from '../i18n'

const router = useRouter()
const themeContext = useOptionalTheme()
const { clearCredentials, setToken } = useAuthState()
const { t } = useI18n()

const setupCode = ref('')
const tokenMode = ref('auto')
const customPanelToken = ref('')
const customRegisterToken = ref('')
const revealCustom = ref(false)
const submitting = ref(false)
const error = ref('')
const completedTokens = ref(null)
const copiedKey = ref('')
const progressSteps = computed(() => [
  { id: 'code', label: t('setup.progressCode'), done: Boolean(completedTokens.value) },
  { id: 'tokens', label: t('setup.progressTokens'), done: Boolean(completedTokens.value) },
  { id: 'enter', label: t('setup.progressEnter'), done: false, current: Boolean(completedTokens.value) }
])
let copyResetTimer = null

onBeforeUnmount(() => {
  if (copyResetTimer) {
    clearTimeout(copyResetTimer)
    copyResetTimer = null
  }
})

onMounted(async () => {
  const status = await fetchSetupStatus()
  if (status?.ok && !status.setup_required && !completedTokens.value) {
    markSetupCompleted()
    router.replace({ name: 'login' }).catch(() => {})
  }
})

function formatSetupError(err) {
  const code = err?.code || err?.response?.data?.code
  if (code === 'invalid_setup_code') return t('setup.errorInvalidCode')
  if (code === 'too_many_attempts') return t('setup.errorTooManyAttempts')
  if (code === 'setup_already_completed') return t('setup.errorAlreadyCompleted')
  return err?.response?.data?.message || err?.message || t('setup.errorFailed')
}

async function handleSubmit() {
  if (submitting.value) return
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
    completedTokens.value = {
      panel_token: res?.panel_token || '',
      register_token: res?.register_token || ''
    }
  } catch (err) {
    error.value = formatSetupError(err)
  } finally {
    submitting.value = false
  }
}

async function copyTokenValue(key, value) {
  if (!value) return
  const result = await copyText(value)
  if (result.ok) {
    copiedKey.value = key
    messageStore.success(t('common.copiedToClipboard'))
    if (copyResetTimer) clearTimeout(copyResetTimer)
    copyResetTimer = setTimeout(() => {
      copiedKey.value = ''
      copyResetTimer = null
    }, 1800)
    return
  }
  messageStore.error(result.error || t('common.copyFailed'))
}

async function enterPanel() {
  await router.push({ name: 'dashboard' })
}
</script>

<style scoped>
/* Same look as the login page: a centered card on a soft brand gradient,
   colours taken only from tokens. */
.setup-page {
  position: relative;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  background:
    linear-gradient(160deg, color-mix(in srgb, var(--color-primary) 10%, var(--color-bg-canvas)) 0%, var(--color-bg-canvas) 55%, color-mix(in srgb, var(--color-accent) 8%, var(--color-bg-canvas)) 100%);
  overflow: hidden;
  isolation: isolate;
}

.setup-backdrop {
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
}

.setup-backdrop__glow {
  position: absolute;
  border-radius: var(--radius-full);
  filter: blur(64px);
}

.setup-backdrop__glow--a {
  top: -12rem;
  left: -10rem;
  width: 34rem;
  height: 34rem;
  background: color-mix(in srgb, var(--color-primary) 22%, transparent);
}

.setup-backdrop__glow--b {
  right: -12rem;
  bottom: -14rem;
  width: 38rem;
  height: 38rem;
  background: color-mix(in srgb, var(--color-accent) 18%, transparent);
}

.setup-toolbar {
  position: absolute;
  top: var(--space-4);
  right: var(--space-4);
  z-index: 10;
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.setup-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: var(--space-16) var(--space-4) var(--space-8);
}

.setup-card {
  width: 100%;
  max-width: 460px;
  padding: var(--space-6) var(--space-8) var(--space-8);
  border-radius: var(--radius-container-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-lg);
  box-sizing: border-box;
}

.setup-card--done {
  padding-top: var(--space-8);
}

.setup-card__art {
  display: grid;
  place-items: center;
  margin-bottom: var(--space-4);
}

.setup-card__art > * {
  grid-area: 1 / 1;
}

.setup-art {
  width: 100%;
  max-width: 280px;
  height: auto;
}

.setup-art__link {
  stroke: var(--illus-line);
  stroke-width: 2;
  stroke-dasharray: 4 5;
  stroke-linecap: round;
}

.setup-art__plate {
  fill: var(--illus-accent-soft);
}

.setup-art__ring {
  stroke: var(--illus-accent);
  stroke-width: 2.2;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.setup-art__node {
  fill: var(--illus-surface);
  stroke: var(--illus-line);
  stroke-width: 1.5;
}

.setup-art__key {
  fill: var(--illus-accent);
}

.setup-art__spark {
  fill: var(--illus-accent-soft);
}

.setup-card__mark {
  display: flex;
  width: 52px;
  height: 52px;
  border-radius: var(--radius-xl);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow: var(--shadow-md);
}

.setup-card__header {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-1-5);
  margin-bottom: var(--space-5);
  text-align: center;
}

.setup-done-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  margin-bottom: var(--space-1);
  border-radius: var(--radius-full);
  background: var(--color-success-soft);
  color: var(--color-success-text);
  font-size: 1.5rem;
}

.setup-card__title {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
  color: var(--color-text-primary);
}

.setup-card__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.setup-card__subtitle code,
.setup-hint code {
  font-family: var(--font-mono);
  font-size: 0.92em;
  padding: 0 0.3em;
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}

.setup-progress {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-4);
  margin: 0 0 var(--space-5);
  padding: 0;
  list-style: none;
}

.setup-progress__step {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.setup-progress__num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: var(--radius-full);
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  flex-shrink: 0;
}

.setup-progress__step--active {
  color: var(--color-text-primary);
}

.setup-progress__step--active .setup-progress__num {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.setup-progress__step--done .setup-progress__num {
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
  gap: var(--space-1-5);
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
  line-height: 1.55;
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
  background: var(--color-bg-surface);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.input::placeholder {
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
  padding-right: 3rem;
}

.input:focus {
  border-color: var(--color-border-focus);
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

/* Choice tiles: tinted and borderless; the selected one gets an accent ring. */
.setup-mode__option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.setup-mode__option:hover {
  background: var(--color-bg-hover);
}

.setup-mode__option:focus-within {
  box-shadow: var(--shadow-focus);
}

.setup-mode__option--active,
.setup-mode__option--active:hover {
  background: var(--color-primary-subtle);
  box-shadow: inset 0 0 0 1.5px var(--color-primary);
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
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.setup-error {
  margin: 0;
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.setup-warning {
  margin-bottom: var(--space-4);
}

.token-cards {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  margin-bottom: var(--space-5);
}

.token-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.token-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.token-card__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.token-card__value {
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  word-break: break-all;
  user-select: all;
}

.btn--full {
  width: 100%;
}

@media (max-width: 640px) {
  .setup-main {
    justify-content: flex-start;
    padding: calc(var(--space-16) + var(--space-2)) var(--space-4) var(--space-6);
  }

  .setup-card {
    padding: var(--space-5) var(--space-5) var(--space-6);
  }

  .setup-card__title {
    font-size: var(--text-xl);
  }
}
</style>
