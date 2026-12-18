<template>
  <div class="login-page">
    <div class="login-backdrop" aria-hidden="true">
      <span class="login-backdrop__glow login-backdrop__glow--a"></span>
      <span class="login-backdrop__glow login-backdrop__glow--b"></span>
    </div>

    <div class="login-toolbar">
      <LanguageSwitcher compact />
      <ThemeSelector v-if="themeContext" />
    </div>

    <main class="login-main">
      <div class="login-card">
        <div class="login-card__art" aria-hidden="true">
          <svg class="login-art" viewBox="0 0 280 96" fill="none" focusable="false">
            <path class="login-art__link" d="M58 48H112M168 48c24 0 30-20 54-20M168 48c24 0 30 20 54 20" />
            <circle class="login-art__plate" cx="40" cy="48" r="22" />
            <circle class="login-art__ring" cx="40" cy="48" r="12" />
            <path class="login-art__ring" d="M28 48h24M40 36c5 4 5 20 0 24M40 36c-5 4-5 20 0 24" />
            <rect class="login-art__node" x="222" y="14" width="40" height="28" rx="8" />
            <rect class="login-art__node" x="222" y="54" width="40" height="28" rx="8" />
            <rect class="login-art__bar" x="230" y="24" width="18" height="4" rx="2" />
            <rect class="login-art__bar" x="230" y="64" width="18" height="4" rx="2" />
            <circle class="login-art__dot" cx="254" cy="26" r="2.5" />
            <circle class="login-art__dot login-art__dot--alt" cx="254" cy="66" r="2.5" />
            <circle class="login-art__spark" cx="92" cy="22" r="3" />
            <circle class="login-art__spark" cx="196" cy="86" r="2" />
          </svg>
          <span class="login-card__mark"><BrandMark /></span>
        </div>

        <div class="login-card__header">
          <h1 class="login-card__title">{{ t('login.title', { brand: BRAND_NAME }) }}</h1>
          <p class="login-card__subtitle">{{ t('login.subtitle') }}</p>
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
                :class="{ 'input--error': error }"
                :placeholder="t('login.tokenPlaceholder')"
                :disabled="loading"
                autocomplete="current-password"
                autofocus
                :aria-invalid="error ? 'true' : undefined"
                :aria-describedby="error ? 'login-error' : undefined"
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
            class="btn--full"
          >
            {{ t('login.submit') }}
          </BaseButton>
        </form>

        <div class="token-help">
          <button
            type="button"
            class="token-help__toggle"
            :aria-expanded="showTokenHelp ? 'true' : 'false'"
            aria-controls="token-help-panel"
            @click="showTokenHelp = !showTokenHelp"
          >
            <span class="i-ph-question" aria-hidden="true"></span>
            <span>{{ t('login.helpToggle') }}</span>
            <span class="token-help__caret i-ph-caret-down" :class="{ 'token-help__caret--open': showTokenHelp }" aria-hidden="true"></span>
          </button>
          <div v-if="showTokenHelp" id="token-help-panel" class="token-help__panel">
            <ul>
              <li>{{ t('login.helpItem1') }}</li>
              <li>{{ t('login.helpItem2Prefix') }}<code>.env</code>{{ t('login.helpItem2Mid') }}<code>API_TOKEN</code>{{ t('login.helpItem2Suffix') }}</li>
            </ul>
            <a class="token-help__docs" :href="DOC_LINKS.deploy" target="_blank" rel="noopener">{{ t('login.helpDocs') }}</a>
          </div>
        </div>
      </div>

      <p class="login-tagline">{{ BRAND_NAME }} · {{ t('brand.tagline') }}</p>
    </main>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { verifyToken } from '../api'
import { useAuthState } from '../context/useAuthState'
import { BaseButton, FieldError } from '../components/base'
import BrandMark from '../components/base/BrandMark.vue'
import ThemeSelector from '../components/base/ThemeSelector.vue'
import LanguageSwitcher from '../components/base/LanguageSwitcher.vue'
import { useOptionalTheme } from '../context/ThemeContext'
import { DOC_LINKS } from '../constants/docLinks'
import { BRAND_NAME } from '../constants/brand'
import { useI18n } from '../i18n'

const router = useRouter()
const route = useRoute()
const themeContext = useOptionalTheme()
const { clearCredentials, setToken } = useAuthState()
const { t } = useI18n()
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
    if (!valid) {
      error.value = t('login.errorInvalid')
      return
    }
    setToken(token)
    const next = safeReturnPath(typeof route.query.return === 'string' ? route.query.return : '')
    if (next && next.startsWith('/panel-api/')) {
      window.location.assign(next)
      return
    }
    await router.push(next || { name: 'dashboard' })
  } catch (e) {
    error.value = e?.response?.data?.message || e.message || t('login.errorFailed')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
/* Centered card on a soft brand gradient. Every colour comes from tokens so
   light/dark schemes and all four accents work without overrides. */
.login-page {
  position: relative;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  background:
    linear-gradient(160deg, color-mix(in srgb, var(--color-primary) 10%, var(--color-bg-canvas)) 0%, var(--color-bg-canvas) 55%, color-mix(in srgb, var(--color-accent) 8%, var(--color-bg-canvas)) 100%);
  overflow: hidden;
  isolation: isolate;
}

.login-backdrop {
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
}

.login-backdrop__glow {
  position: absolute;
  border-radius: var(--radius-full);
  filter: blur(64px);
}

.login-backdrop__glow--a {
  top: -12rem;
  left: -10rem;
  width: 34rem;
  height: 34rem;
  background: color-mix(in srgb, var(--color-primary) 22%, transparent);
}

.login-backdrop__glow--b {
  right: -12rem;
  bottom: -14rem;
  width: 38rem;
  height: 38rem;
  background: color-mix(in srgb, var(--color-accent) 18%, transparent);
}

.login-toolbar {
  position: absolute;
  top: var(--space-4);
  right: var(--space-4);
  z-index: 10;
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.login-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-5);
  padding: var(--space-16) var(--space-4) var(--space-8);
}

.login-card {
  width: 100%;
  max-width: 400px;
  padding: var(--space-6) var(--space-8) var(--space-8);
  border-radius: var(--radius-container-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-lg);
  box-sizing: border-box;
}

.login-card__art {
  display: grid;
  place-items: center;
  margin-bottom: var(--space-4);
}

.login-card__art > * {
  grid-area: 1 / 1;
}

.login-art {
  width: 100%;
  max-width: 280px;
  height: auto;
}

.login-art__link {
  stroke: var(--illus-line);
  stroke-width: 2;
  stroke-dasharray: 4 5;
  stroke-linecap: round;
}

.login-art__plate {
  fill: var(--illus-accent-soft);
}

.login-art__ring {
  stroke: var(--illus-accent);
  stroke-width: 2;
  stroke-linecap: round;
}

.login-art__node {
  fill: var(--illus-surface);
  stroke: var(--illus-line);
  stroke-width: 1.5;
}

.login-art__bar {
  fill: var(--illus-muted);
}

.login-art__dot {
  fill: var(--illus-accent);
}

.login-art__dot--alt {
  fill: var(--illus-secondary);
}

.login-art__spark {
  fill: var(--illus-accent-soft);
}

.login-card__mark {
  display: flex;
  width: 52px;
  height: 52px;
  border-radius: var(--radius-xl);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow: var(--shadow-md);
}

.login-card__header {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-1-5);
  margin-bottom: var(--space-6);
  text-align: center;
}

.login-card__title {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
  color: var(--color-text-primary);
}

.login-card__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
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
  padding: 0 3rem 0 2.5rem;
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

.input:hover:not(:disabled) {
  border-color: var(--color-border-strong);
}

.input:focus {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.input::placeholder {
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
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.btn--full {
  width: 100%;
}

.token-help {
  margin-top: var(--space-5);
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.token-help__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1) 0;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.token-help__toggle:hover {
  color: var(--color-text-primary);
}

.token-help__toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.token-help__caret {
  transition: transform var(--duration-fast) var(--ease-default);
}

.token-help__caret--open {
  transform: rotate(180deg);
}

.token-help__panel {
  margin-top: var(--space-3);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.7;
}

.token-help__panel ul {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  margin: 0;
  padding-left: 1.1rem;
}

.token-help__panel code {
  font-family: var(--font-mono);
  font-size: 0.95em;
  padding: 0 0.3em;
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
}

.token-help__docs {
  display: inline-block;
  margin-top: var(--space-2);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.token-help__docs:hover {
  text-decoration: underline;
}

.login-tagline {
  max-width: 400px;
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-align: center;
  line-height: 1.5;
}

@media (max-width: 640px) {
  .login-main {
    justify-content: flex-start;
    padding: calc(var(--space-16) + var(--space-2)) var(--space-4) var(--space-6);
  }

  .login-card {
    padding: var(--space-5) var(--space-5) var(--space-6);
  }

  .login-card__title {
    font-size: var(--text-xl);
  }
}
</style>
