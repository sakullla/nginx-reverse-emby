<template>
  <AuthShell
    variant="login"
    :headline-line1="t('login.welcomeStart')"
    :headline-line2="t('login.welcomeEnd')"
    :lede="t('login.welcomeIntro')"
  >
    <template #highlights>
      <div class="login-value-chips" role="list" :aria-label="t('login.valueChipsAria')" data-testid="login-value-chips">
        <span v-for="chip in valueChips" :key="chip.key" class="login-value-chip" role="listitem">
          <span :class="chip.icon" class="login-value-chip__icon" aria-hidden="true"></span>
          <span>{{ t(chip.key) }}</span>
        </span>
      </div>

      <ul class="login-features">
        <li v-for="item in featureItems" :key="item.key" class="login-features__item">
          <span class="login-features__icon" aria-hidden="true">
            <span :class="item.icon"></span>
          </span>
          <span class="login-features__text">{{ t(item.key) }}</span>
        </li>
      </ul>
    </template>

    <section class="login-card" :aria-label="t('login.title', { brand: BRAND_NAME })">
      <div class="login-card__header">
        <span class="login-card__eyebrow" aria-hidden="true"><span class="i-ph-lock-key"></span></span>
        <h1 class="login-card__title">{{ t('login.title', { brand: BRAND_NAME }) }}</h1>
        <p class="login-card__subtitle">{{ t('login.subtitle') }}</p>
        <div class="login-card__chips" aria-hidden="true">
          <span v-for="chip in valueChips" :key="chip.key" class="login-value-chip login-value-chip--compact">
            <span :class="chip.icon" class="login-value-chip__icon"></span>
            <span>{{ t(chip.key) }}</span>
          </span>
        </div>
      </div>

      <form class="login-form" @submit.prevent="handleLogin">
        <div class="form-group">
          <label for="token-input" class="login-label">{{ t('login.tokenLabel') }}</label>
          <div class="input-wrap">
            <span class="input-wrap__icon i-ph-key" aria-hidden="true"></span>
            <input
              id="token-input"
              v-model="tokenInput"
              :type="revealToken ? 'text' : 'password'"
              class="input"
              :class="{ 'input--error': error, 'input--filled': tokenInput.length > 0 }"
              :placeholder="t('login.tokenPlaceholder')"
              :disabled="loading"
              autocomplete="current-password"
              spellcheck="false"
              autofocus
              :aria-invalid="error ? 'true' : undefined"
              :aria-describedby="error ? 'login-error' : undefined"
              @input="error = ''"
            >
            <button
              type="button"
              class="reveal-btn"
              :aria-pressed="revealToken"
              :aria-label="revealToken ? t('login.hideAria') : t('login.revealAria')"
              :title="revealToken ? t('common.hide') : t('common.show')"
              @click="revealToken = !revealToken"
            >
              <span :class="revealToken ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
            </button>
          </div>
        </div>

        <FieldError v-if="error" id="login-error" class="login-error">{{ error }}</FieldError>

        <BaseButton
          type="submit"
          variant="primary"
          size="lg"
          :loading="loading"
          class="btn--full login-submit"
        >
          {{ t('login.submit') }}
          <span class="i-ph-arrow-right login-submit__arrow" aria-hidden="true"></span>
        </BaseButton>
      </form>

      <div class="token-help" :class="{ 'token-help--open': showTokenHelp }" data-testid="login-token-help">
        <button
          type="button"
          class="token-help__toggle"
          :aria-expanded="showTokenHelp ? 'true' : 'false'"
          aria-controls="token-help-panel"
          @click="showTokenHelp = !showTokenHelp"
        >
          <span class="token-help__badge" aria-hidden="true">
            <span class="i-ph-lifebuoy"></span>
          </span>
          <span class="token-help__heading">
            <span class="token-help__title">{{ t('login.helpToggle') }}</span>
            <span class="token-help__sub">{{ t('login.helpSubtitle') }}</span>
          </span>
          <span class="token-help__caret-wrap" aria-hidden="true">
            <span class="token-help__caret i-ph-caret-down" :class="{ 'token-help__caret--open': showTokenHelp }"></span>
          </span>
        </button>

        <div class="token-help__quick">
          <CommandSnippet
            command="docker logs nginx-reverse-emby"
            :label="t('login.helpDockerLabel')"
            compact
          />
        </div>

        <div v-if="showTokenHelp" id="token-help-panel" class="token-help__panel">
          <ul>
            <li>{{ t('login.helpItem1') }}</li>
            <li>{{ t('login.helpItem2Prefix') }}<code>.env</code>{{ t('login.helpItem2Mid') }}<code>API_TOKEN</code>{{ t('login.helpItem2Suffix') }}</li>
          </ul>
          <a class="token-help__docs" :href="getBrandDocsUrl(locale) + 'getting-started/deploy'" target="_blank" rel="noopener noreferrer">
            <span>{{ t('login.helpDocs') }}</span>
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </div>
      </div>
    </section>
  </AuthShell>
</template>

<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { verifyToken } from '../api'
import { useAuthState } from '../context/useAuthState'
import { BaseButton, CommandSnippet, FieldError } from '../components/base'
import AuthShell from '../components/layout/AuthShell.vue'
import { BRAND_NAME, getBrandDocsUrl } from '../constants/brand'
import { useI18n } from '../i18n'

const router = useRouter()
const route = useRoute()
const { clearCredentials, setToken } = useAuthState()
const { t, locale } = useI18n()

const valueChips = [
  { key: 'login.valueChips.media', icon: 'i-ph-film-strip' },
  { key: 'login.valueChips.https', icon: 'i-ph-lock-simple' },
  { key: 'login.valueChips.relay', icon: 'i-ph-graph' }
]

const featureItems = [
  { key: 'login.welcomeSite', icon: 'i-ph-lightning' },
  { key: 'login.welcomeCheck', icon: 'i-ph-shield-check' },
  { key: 'login.welcomeWatch', icon: 'i-ph-hard-drives' }
]

const tokenInput = ref('')
const revealToken = ref(false)
const showTokenHelp = ref(false)
const loading = ref(false)
const error = ref('')

function safeReturnPath(value) {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) {
    return null
  }
  return value
}

function showInvalidToken() {
  error.value = t('login.errorInvalid')
  showTokenHelp.value = true
}

async function handleLogin() {
  if (loading.value) return

  const token = tokenInput.value.trim()
  error.value = ''
  if (!token) {
    error.value = t('login.errorEmpty')
    return
  }

  loading.value = true

  try {
    clearCredentials()
    const valid = await verifyToken(token)
    if (!valid) return showInvalidToken()
    setToken(token)
    const next = safeReturnPath(typeof route.query.return === 'string' ? route.query.return : '')
    if (next && next.startsWith('/panel-api/')) {
      window.location.assign(next)
      return
    }
    await router.push(next || { name: 'dashboard' })
  } catch (e) {
    const status = e?.status ?? e?.response?.status
    if (status === 401) return showInvalidToken()
    const message = e?.response?.data?.message
    const reason = typeof message === 'string' ? message.trim() : ''
    error.value = status >= 500 || !reason ? t('login.errorFailed') : reason
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
/* Trust / capability chips rendered in AuthShell #highlights and mobile card */
.login-value-chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-1);
}

.login-value-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid color-mix(in srgb, var(--color-primary) 24%, var(--color-border-default));
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  box-shadow: var(--shadow-xs);
}

.login-value-chip--compact {
  padding: 2px var(--space-2);
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
  color: var(--color-text-secondary);
  box-shadow: none;
}

.login-value-chip__icon {
  color: var(--color-primary);
  font-size: 0.875rem;
  flex-shrink: 0;
}

/* Showcase capability list rendered inside AuthShell #highlights */
.login-features {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.login-features__item {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.login-features__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-primary);
  font-size: 0.9375rem;
  box-shadow: var(--shadow-xs);
  flex-shrink: 0;
}

.login-features__text {
  line-height: 1.45;
}

/* Right-pane architectural authentication card */
.login-card {
  width: 100%;
  max-width: 440px;
  padding: var(--space-8);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-container-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.login-card__header {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-2);
  margin-bottom: var(--space-6);
}

.login-card__eyebrow {
  display: grid;
  place-items: center;
  width: 2.75rem;
  height: 2.75rem;
  font-size: 1.35rem;
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border: 1px solid color-mix(in srgb, var(--color-primary) 22%, transparent);
  margin-bottom: var(--space-1);
  border-radius: var(--radius-lg);
}

.login-card__title {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.025em;
  line-height: var(--leading-tight);
  color: var(--color-text-primary);
}

.login-card__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.login-card__chips {
  display: none;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  margin-top: var(--space-1);
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
}

.login-label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.input-wrap {
  position: relative;
}

.input-wrap__icon {
  position: absolute;
  top: 50%;
  left: var(--space-3);
  transform: translateY(-50%);
  color: var(--color-text-muted);
  font-size: 1rem;
  pointer-events: none;
}

.input {
  width: 100%;
  height: var(--control-height-lg);
  padding: 0 2.85rem 0 2.5rem;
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

.input--filled {
  font-family: var(--font-mono);
}

.input:hover:not(:disabled) {
  border-color: var(--color-border-strong);
}

.input:focus {
  border-color: var(--color-border-focus);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-focus);
}

.input::placeholder {
  font-family: var(--font-sans);
  color: var(--color-text-muted);
  opacity: 1;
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
  transition:
    color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.reveal-btn:hover {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.reveal-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.login-error {
  margin: 0;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.btn--full {
  width: 100%;
}

.login-submit__arrow {
  font-size: 0.95rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.login-submit:hover:not(:disabled) .login-submit__arrow {
  transform: translateX(2px);
}

/* Visibly accessible Token Help card */
.token-help {
  margin-top: var(--space-6);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  transition: border-color var(--duration-fast) var(--ease-default);
}

.token-help--open {
  border-color: color-mix(in srgb, var(--color-primary) 30%, var(--color-border-default));
}

.token-help__toggle {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  padding: var(--space-1);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.token-help__toggle:hover {
  background: var(--color-bg-hover);
}

.token-help__toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.token-help__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  color: var(--color-primary);
  font-size: 1rem;
  flex-shrink: 0;
}

.token-help__heading {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.token-help__title {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
}

.token-help__sub {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

.token-help__caret-wrap {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  border-radius: var(--radius-sm);
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.token-help__caret {
  transition: transform var(--duration-fast) var(--ease-default);
}

.token-help__caret--open {
  transform: rotate(180deg);
}

.token-help__quick {
  min-width: 0;
}

.token-help__panel {
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.65;
}

.token-help__panel ul {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  margin: 0;
  padding-left: 1.1rem;
}

.token-help__panel code {
  font-family: var(--font-mono);
  font-size: 0.92em;
  padding: 0.05em 0.35em;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}

.token-help__docs {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin-top: var(--space-2-5);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.token-help__docs:hover {
  text-decoration: underline;
}

@media (max-width: 959px) {
  .login-card__chips {
    display: flex;
  }
}

@media (max-width: 640px) {
  .login-card {
    padding: var(--space-6) var(--space-5);
  }

  .login-card__title {
    font-size: var(--text-xl);
  }
}
</style>
