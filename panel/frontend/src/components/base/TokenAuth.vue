<template>
  <div class="auth-page">
    <div class="auth-card">
      <div class="auth-card__header">
        <div class="auth-logo">
          <div class="auth-logo__icon">
            <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>
            </svg>
          </div>
          <h1 class="auth-logo__title">{{ BRAND_NAME }}</h1>
          <p class="auth-logo__subtitle">{{ t('login.legacySubtitle') }}</p>
        </div>
      </div>

      <form class="auth-form" @submit.prevent="handleLogin">
        <div class="form-group">
          <label class="form-label">{{ t('login.tokenLabel') }}</label>
          <div class="input-wrapper">
            <span class="input-wrapper__icon">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="3" y="11" width="18" height="11" rx="2" ry="2"/>
                <path d="M7 11V7a5 5 0 0 1 10 0v4"/>
              </svg>
            </span>
            <input
              v-model="token"
              type="password"
              class="input"
              :class="{ 'input--error': error }"
              :placeholder="t('login.legacyPlaceholder')"
              autofocus
              :aria-invalid="error ? 'true' : undefined"
              :aria-describedby="error ? 'token-auth-error' : undefined"
              @input="error = ''"
            >
          </div>
          <FieldError v-if="error" id="token-auth-error">{{ error }}</FieldError>
        </div>

        <button 
          type="submit" 
          class="btn btn--primary btn--full btn--lg"
          :disabled="loading"
        >
          <span v-if="loading" class="spinner spinner--sm"></span>
          <span v-else>{{ t('login.legacySubmit') }}</span>
        </button>
      </form>

      <div class="auth-card__footer">
        <p class="auth-hint">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="12" cy="12" r="10"/>
            <line x1="12" y1="16" x2="12" y2="12"/>
            <line x1="12" y1="8" x2="12.01" y2="8"/>
          </svg>
          {{ t('login.legacyHint') }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRuleStore } from '../../stores/rules'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'
import FieldError from './FieldError.vue'

const ruleStore = useRuleStore()
const { t } = useI18n()

const token = ref('')
const error = ref('')
const loading = ref(false)

const handleLogin = async () => {
  if (!token.value.trim()) {
    error.value = t('login.errorEmpty')
    return
  }

  loading.value = true
  error.value = ''

  try {
    const success = await ruleStore.login(token.value.trim())
    if (!success) {
      error.value = t('login.legacyErrorInvalid')
    }
  } catch (err) {
    error.value = t('login.legacyErrorFailed')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.auth-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-6);
  background: var(--color-bg-atmosphere);
  background-attachment: fixed;
  position: relative;
}

.auth-page::before {
  content: '';
  position: fixed;
  inset: 0;
  background: radial-gradient(ellipse at 25% 25%, color-mix(in srgb, var(--color-accent) 8%, transparent) 0%, transparent 50%),
              radial-gradient(ellipse at 75% 75%, color-mix(in srgb, var(--color-primary) 6%, transparent) 0%, transparent 50%);
  opacity: var(--sakura-decoration-opacity, 0.5);
  animation: sparkle 6s ease-in-out infinite alternate;
  pointer-events: none;
}

@keyframes sparkle {
  0% { opacity: 0.3; }
  50% { opacity: 0.6; }
  100% { opacity: 0.3; }
}

.auth-card {
  width: 100%;
  max-width: 420px;
  background: var(--color-bg-surface);
  border: var(--border-width-thick) solid var(--color-border-default);
  border-radius: var(--radius-3xl);
  box-shadow: var(--shadow-2xl);
  overflow: hidden;
  backdrop-filter: blur(20px);
  animation: scaleIn 0.5s var(--ease-bounce);
  position: relative;
  z-index: 1;
}

.auth-card__header {
  padding: var(--space-10) var(--space-6) var(--space-5);
  text-align: center;
}

.auth-logo {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-4);
}

.auth-logo__icon {
  width: 72px;
  height: 72px;
  background: var(--color-brand-bg);
  border-radius: var(--radius-2xl);
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--color-brand-ink);
  box-shadow: var(--shadow-lg);
  animation: float 4s ease-in-out infinite;
}

.auth-logo__title {
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  margin: 0;
  background: var(--color-brand-bg);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
}

.auth-logo__subtitle {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  margin: 0;
}

.auth-form {
  padding: var(--space-4) var(--space-6) var(--space-6);
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.auth-card__footer {
  padding: var(--space-4) var(--space-6);
  background: var(--color-bg-subtle);
  border-top: var(--border-width-thin) solid var(--color-border-subtle);
}

.auth-hint {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  margin: 0;
}
</style>
