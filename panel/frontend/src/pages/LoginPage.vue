<template>
  <AuthShell :title="t('login.title', { brand: BRAND_NAME })">
    <template #subtitle>
      <p>{{ t('login.instructions') }}</p>
    </template>
    <form class="login-form" @submit.prevent="handleLogin">
      <AuthField
        id="token-input"
        ref="tokenField"
        v-model="tokenInput"
        :label="t('login.tokenLabel')"
        icon="i-ph-key"
        :placeholder="t('login.tokenPlaceholder')"
        :disabled="loading"
        :error="invalidToken ? t(errorKey) : ''"
        error-id="login-error"
        autocomplete="current-password"
        autofocus
        secret
        @update:model-value="clearError"
      />
      <FieldError v-if="errorKey && !invalidToken" id="login-error">
        {{ t(errorKey) }}
      </FieldError>
      <BaseButton type="submit" variant="primary" size="lg" :loading="loading">
        {{ t('login.submit') }}
        <span v-if="!loading" class="i-ph-arrow-right-bold" aria-hidden="true"></span>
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
        <span class="i-ph-question" aria-hidden="true"></span>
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
import { usePluginUIRoutesLoader } from '../components/plugins/pluginUIRoutesCache'
import { BRAND_NAME, getBrandDocsUrl } from '../constants/brand'
import { useI18n } from '../i18n'

const router = useRouter()
const route = useRoute()
const loadPluginRoutes = usePluginUIRoutesLoader()
const { clearCredentials, setToken } = useAuthState()
const { t, locale } = useI18n()

const tokenInput = ref('')
const tokenField = ref(null)
const showTokenHelp = ref(false)
const loading = ref(false)
const errorKey = ref('')
const invalidToken = computed(() => ['login.errorEmpty', 'login.errorInvalid', 'login.errorExpired'].includes(errorKey.value))
let disposed = false
onBeforeUnmount(() => { disposed = true })

function clearError() {
  errorKey.value = ''
}

// Treat a saved destination as untrusted. Plugin documents are the only
// return targets served outside the SPA, and must be visible after sign-in.
async function returnAfterLogin(value) {
  const fallback = { name: 'dashboard' }
  if (typeof value !== 'string' || !/^\/(?!\/)/.test(value) || /[\\\u0000-\u001f\u007f]/.test(value)) {
    return router.push(fallback)
  }
  const path = value.split(/[?#]/, 1)[0]
  if (/%(?:2f|5c|00|0d|0a)/i.test(path) || /(?:^|\/)(?:\.|%2e){1,2}(?:\/|$)/i.test(path)) {
    return router.push(fallback)
  }
  if (path.startsWith('/panel-api/')) {
    if (!/^\/panel-api\/plugins\/[^/]+(?:\/|$)/.test(path) || path.includes('/api/')) {
      return router.push(fallback)
    }
    const routes = await loadPluginRoutes({ fresh: true })
    if (disposed) return
    const allowed = routes.some(({ href }) => {
      const root = String(href || '').replace(/\/$/, '')
      return root.startsWith('/panel-api/plugins/') && (path === root || path.startsWith(root + '/'))
    })
    if (allowed) return window.location.assign(value)
    return router.push(fallback)
  }
  const target = router.resolve(value)
  if (!target.matched.length || ['setup', 'login'].includes(target.name)) return router.push(fallback)
  return router.push(value)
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
    await returnAfterLogin(route.query.return)
  } catch (e) {
    const status = e?.status ?? e?.response?.status
    const code = e?.response?.data?.code || e?.code
    // Older control planes returned a message without a machine-readable error code.
    const message = e?.response?.data?.message
    const legacyExpired = !e?.response?.data?.code && (status == null || status === 401) &&
      (message === '令牌已过期' || message === 'Token expired' || message === 'token expired')
    if (code === 'token_expired' || code === 'expired_token' || legacyExpired) errorKey.value = 'login.errorExpired'
    else if (status === 401) errorKey.value = 'login.errorInvalid'
    else if (status === 403) errorKey.value = 'login.errorForbidden'
    else if (status === 429) errorKey.value = 'login.errorThrottled'
    else errorKey.value = 'login.errorFailed'
  } finally {
    loading.value = false
    if (!disposed && invalidToken.value) {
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
  margin-top: var(--space-4);
  font-size: var(--text-sm);
  line-height: 1.65;
  color: var(--color-text-secondary);
}

.token-help__toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  width: 100%;
  min-height: var(--control-height-lg);
  padding: 0 var(--space-2);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.token-help__toggle:hover {
  color: var(--color-primary);
  background: var(--color-bg-subtle);
}

.token-help__docs {
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.token-help__toggle span {
  font-size: 1rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.token-help__toggle[aria-expanded="true"] .i-ph-caret-down {
  transform: rotate(180deg);
}

.token-help__panel {
  display: grid;
  justify-items: start;
  gap: var(--space-2);
  margin-top: var(--space-2-5);
  padding: var(--space-3-5) var(--space-4);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.65;
}

.token-help__panel p { margin: 0; }
.token-help__panel code {
  padding: 0.0625rem 0.35rem;
  border-radius: var(--radius-xs);
  border: 0;
  background: var(--color-bg-sunken);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
}

.token-help__docs {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: var(--control-height-sm);
  margin-top: var(--space-0-5);
  text-decoration: none;
}

.token-help__docs:hover { text-decoration: underline; }
</style>
