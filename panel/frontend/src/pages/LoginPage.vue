<template>
  <AuthShell :title="t('login.title', { brand: BRAND_NAME })">
    <form class="login-form" @submit.prevent="handleLogin">
      <AuthField
        id="token-input"
        ref="tokenField"
        v-model="tokenInput"
        :label="t('login.tokenLabel')"
        :placeholder="t('login.tokenPlaceholder')"
        :disabled="loading"
        :error="invalidToken ? t(errorKey) : ''"
        error-id="login-error"
        autocomplete="current-password"
        autofocus
        secret
        @update:model-value="clearError"
      />
      <FieldError v-if="serverError || (errorKey && !invalidToken)" id="login-error">
        {{ serverError || t(errorKey) }}
      </FieldError>
      <BaseButton type="submit" variant="primary" size="lg" :loading="loading">
        {{ t('login.submit') }}
      </BaseButton>
    </form>

    <div class="token-help" data-testid="login-token-help">
      <button
        type="button"
        class="token-help__toggle"
        :aria-expanded="showTokenHelp"
        :aria-controls="showTokenHelp ? 'token-help-panel' : undefined"
        @click="showTokenHelp = !showTokenHelp"
      >
        {{ t('login.helpToggle') }}
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </button>
      <div v-if="showTokenHelp" id="token-help-panel" class="token-help__panel">
        <p>{{ t('login.helpInstaller') }}<code>.env</code>{{ t('login.helpConfig') }}<code>API_TOKEN</code>{{ t('login.helpConfigEnd') }}</p>
        <p>{{ t('login.helpSetup') }}</p>
        <a class="token-help__docs" :href="getBrandDocsUrl(locale) + 'getting-started/deploy'" target="_blank" rel="noopener noreferrer">
          {{ t('login.helpDocs') }}
          <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
        </a>
      </div>
    </div>
  </AuthShell>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { verifyToken } from '../api'
import { useAuthState } from '../context/useAuthState'
import { BaseButton, FieldError } from '../components/base'
import AuthField from '../components/layout/AuthField.vue'
import AuthShell from '../components/layout/AuthShell.vue'
import { BRAND_NAME, getBrandDocsUrl } from '../constants/brand'
import { useI18n } from '../i18n'

const router = useRouter()
const route = useRoute()
const { clearCredentials, setToken } = useAuthState()
const { t, locale } = useI18n()

const tokenInput = ref('')
const tokenField = ref(null)
const showTokenHelp = ref(false)
const loading = ref(false)
const errorKey = ref('')
const serverError = ref('')
const invalidToken = computed(() => errorKey.value === 'login.errorEmpty' || errorKey.value === 'login.errorInvalid')
let disposed = false
onBeforeUnmount(() => { disposed = true })

function clearError() {
  errorKey.value = ''
  serverError.value = ''
}

function safeReturnPath(value) {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || value.includes('\\')) {
    return null
  }
  return value
}

async function handleLogin() {
  if (loading.value) return

  const token = tokenInput.value.trim()
  clearError()
  if (!token) {
    errorKey.value = 'login.errorEmpty'
    tokenField.value?.focus()
    return
  }

  loading.value = true
  try {
    clearCredentials()
    const valid = await verifyToken(token)
    if (disposed) return
    if (!valid) {
      errorKey.value = 'login.errorInvalid'
      return
    }
    setToken(token)
    const next = safeReturnPath(route.query.return)
    if (next?.startsWith('/panel-api/')) {
      window.location.assign(next)
      return
    }
    await router.push(next || { name: 'dashboard' })
  } catch (e) {
    const status = e?.status ?? e?.response?.status
    const detail = e?.response?.data?.message
    if (status === 401) errorKey.value = 'login.errorInvalid'
    else if (!(status >= 500) && typeof detail === 'string' && detail.trim()) serverError.value = detail.trim()
    else errorKey.value = 'login.errorFailed'
  } finally {
    loading.value = false
    if (!disposed && errorKey.value === 'login.errorInvalid') {
      showTokenHelp.value = true
      await nextTick()
      if (document.activeElement === document.body) {
        tokenField.value?.focus()
        tokenField.value?.select()
      }
    }
  }
}
</script>

<style scoped>
.login-form {
  display: grid;
  gap: var(--space-5);
}

.token-help {
  margin-top: var(--space-3);
  font-size: var(--text-sm);
  line-height: 1.7;
  color: var(--color-text-secondary);
}

.token-help__toggle {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 2.75rem;
  margin-inline: auto;
  padding: 0 var(--space-2);
  border: 0;
  background: transparent;
  font: inherit;
  color: inherit;
  cursor: pointer;
}

.token-help__toggle:hover,
.token-help__docs {
  color: var(--color-primary);
}

.token-help__toggle span {
  transition: transform var(--duration-fast);
}

.token-help__toggle[aria-expanded="true"] span {
  transform: rotate(180deg);
}

.token-help__panel {
  display: grid;
  justify-items: start;
  gap: var(--space-2-5);
  padding-block: var(--space-3-5);
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-muted);
}

.token-help__panel p { margin: 0; }
.token-help__panel code { color: var(--color-text-primary); }

.token-help__docs {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: var(--control-height-sm);
  text-decoration: none;
}

.token-help__docs:hover { text-decoration: underline; }
</style>
