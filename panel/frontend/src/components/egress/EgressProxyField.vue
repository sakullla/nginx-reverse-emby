<template>
  <div class="form-group egress-proxy">
    <label :for="uid" class="form-label form-label--required">{{ t('infra.egressForm.proxyUrlLabel') }}</label>
    <div class="egress-proxy__input">
      <input
        :id="uid"
        ref="input"
        v-model="url"
        name="proxy_url"
        class="input input--mono"
        :class="{ 'input--error': error, 'egress-proxy__masked': privateUrl }"
        :type="privateUrl && !visible ? 'password' : 'text'"
        :placeholder="type === 'http' ? 'http://127.0.0.1:8080' : 'socks5://127.0.0.1:1080'"
        :aria-invalid="Boolean(error) && !passwordError"
        :aria-describedby="error || proxy?.redacted ? uid + '-hint' : undefined"
        required
        inputmode="url"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        dir="ltr"
      >
      <button
        v-if="privateUrl"
        type="button"
        class="egress-proxy__reveal"
        data-testid="egress-proxy-reveal"
        :aria-controls="uid"
        :aria-label="t(visible ? 'infra.egressForm.hideUrl' : 'infra.egressForm.showUrl')"
        @click="visible = !visible"
      >
        <span :class="visible ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
      </button>
    </div>
    <FieldError v-if="error && !passwordError" :id="uid + '-hint'">{{ t('infra.egressForm.' + error) }}</FieldError>
    <p v-else-if="proxy?.redacted && !passwordError" :id="uid + '-hint'" class="field-hint">
      {{ t(requiresPassword ? 'infra.egressForm.enterNewPassword' : 'infra.egressForm.proxyPasswordHint') }}
    </p>
    <button v-if="suggestion" type="button" class="egress-proxy__action" data-testid="egress-apply-scheme" @click="applyUrl(suggestion)">
      {{ t('infra.egressForm.useUrl', { address: suggestion }) }}
    </button>
    <div v-if="proxy || canReset" class="egress-proxy__toolbar">
      <span v-if="proxy && privateUrl" class="egress-proxy__address" data-testid="egress-address-preview">
        <span class="i-ph-globe" aria-hidden="true"></span>
        <code>{{ proxy.address }}</code>
      </span>
      <button
        v-if="proxy && credentials"
        ref="toggle"
        type="button"
        class="egress-proxy__action"
        data-testid="egress-credentials"
        :aria-expanded="expanded"
        :aria-controls="expanded ? uid + '-auth' : undefined"
        @click="toggleCredentials"
      >
        <span class="i-ph-key" aria-hidden="true"></span>
        {{ t('infra.egressForm.account') }}
        <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>
      <button v-if="canReset" type="button" class="egress-proxy__action" data-testid="egress-proxy-reset" @click="applyUrl(original)">
        {{ t('infra.egressForm.resetUrl') }}
      </button>
    </div>
    <div v-if="expanded && proxy" :id="uid + '-auth'" class="egress-proxy__auth" @keydown.esc.stop="closeCredentials">
      <div class="form-row">
        <div class="form-group">
          <label :for="uid + '-user'" class="form-label">{{ t('infra.egressForm.username') }}</label>
          <input
            :id="uid + '-user'"
            ref="userField"
            v-model="username"
            class="input"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            data-testid="egress-username"
          >
        </div>
        <div class="form-group">
          <label :for="uid + '-pass'" class="form-label">{{ t('infra.egressForm.password') }}</label>
          <input
            :id="uid + '-pass'"
            ref="passwordField"
            v-model="password"
            type="password"
            class="input"
            autocomplete="new-password"
            :placeholder="passwordPlaceholder"
            :aria-invalid="passwordError"
            :aria-describedby="passwordError ? uid + '-hint' : undefined"
            data-testid="egress-password"
          >
          <FieldError v-if="passwordError" :id="uid + '-hint'">{{ t('infra.egressForm.enterNewPassword') }}</FieldError>
        </div>
      </div>
      <div class="egress-proxy__bar">
        <p class="field-hint">{{ t('infra.egressForm.encodingHint') }}</p>
        <button v-if="proxy.authenticated" type="button" class="egress-proxy__action" data-testid="egress-clear-auth" @click="removeAccount">
          {{ t('infra.egressForm.removeAccount') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from '../../i18n'
import FieldError from '../base/FieldError.vue'
import { parseProxyAddress, proxyCredentials, proxySuggestion, replaceProxyCredentials } from './proxyAddress'

const props = defineProps({
  modelValue: { type: String, default: '' },
  type: { type: String, required: true },
  error: { type: String, default: '' },
  original: { type: String, default: '' }
})
const emit = defineEmits(['update:modelValue'])
const { t } = useI18n()
const uid = useId()
const input = ref(null)
const toggle = ref(null)
const userField = ref(null)
const passwordField = ref(null)
const expanded = ref(false)
const visible = ref(false)
const privateUrl = computed(() => /[@?#]|:\/\/[^/]+\//.test(props.modelValue))
const proxy = computed(() => parseProxyAddress(props.modelValue))
const requiresPassword = computed(() => proxy.value?.redacted && props.modelValue.trim() !== props.original.trim())
const passwordError = computed(() => expanded.value && props.error === 'proxyPasswordRequired')
const passwordPlaceholder = computed(() => {
  if (!proxy.value?.redacted) return ''
  return t(requiresPassword.value ? 'infra.egressForm.newPassword' : 'infra.egressForm.savedPassword')
})
const credentials = computed(() => proxyCredentials(props.modelValue))
const suggestion = computed(() => proxySuggestion(props.type, props.modelValue))
const canReset = computed(() => props.original && props.modelValue !== props.original)
const url = computed({
  get: () => props.modelValue,
  set: value => {
    expanded.value = false
    emit('update:modelValue', value)
  }
})

const username = ref('')
const password = ref('')
const retainPassword = ref(false)

watch(privateUrl, value => { if (!value) visible.value = false })

function applyUrl(value) {
  visible.value = false
  url.value = value
  input.value?.focus()
}

async function toggleCredentials() {
  if (expanded.value) return closeCredentials()
  const account = credentials.value
  if (!account) return
  username.value = account.username
  password.value = proxy.value.redacted ? '' : account.password
  retainPassword.value = proxy.value.redacted
  visible.value = false
  expanded.value = true
  await nextTick()
  const target = retainPassword.value ? passwordField.value : userField.value
  target?.focus()
}

function closeCredentials() {
  expanded.value = false
  username.value = ''
  password.value = ''
  toggle.value?.focus()
}

function removeAccount() {
  applyUrl(replaceProxyCredentials(props.modelValue, '', ''))
}

watch([username, password], () => {
  if (!expanded.value) return
  const secret = password.value || (retainPassword.value ? 'xxxxx' : '')
  const current = credentials.value
  if (current?.username === username.value && current?.password === secret) return
  const original = proxyCredentials(props.original)
  const next = replaceProxyCredentials(props.modelValue, username.value, secret)
  // Restoring the original account must retain its exact encoding.
  if (original?.username === username.value && original.password === secret
    && replaceProxyCredentials(props.original, '', '') === replaceProxyCredentials(next, '', '')) {
    emit('update:modelValue', props.original)
  } else {
    emit('update:modelValue', next)
  }
})
</script>

<style scoped src="../common/resource-form.css"></style>
<style scoped>
.egress-proxy__input { position: relative; }
.egress-proxy__masked { padding-inline-end: 2.75rem; }
.egress-proxy__reveal {
  display: grid;
  place-content: center;
  position: absolute;
  inset: 1px 1px 1px auto;
  width: 2.5rem;
  background: transparent;
  border: 0;
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: 1.125rem;
  cursor: pointer;
}
.egress-proxy__reveal:hover { color: var(--color-primary); background: var(--color-bg-hover); }
.egress-proxy__address,
.egress-proxy__action,
.egress-proxy__toolbar,
.egress-proxy__bar {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}
.egress-proxy__toolbar, .egress-proxy__bar { flex-wrap: wrap; gap: var(--space-1) var(--space-3); }
.egress-proxy__address { color: var(--color-text-secondary); flex: 1 1 auto; }
.egress-proxy__address code { font-family: var(--font-mono); }
.egress-proxy__address > span, .egress-proxy__action > span { flex-shrink: 0; font-size: 1rem; }
.egress-proxy__action {
  align-self: flex-start;
  min-height: 2.125rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font-family: inherit;
  font-weight: var(--font-medium);
  text-align: start;
  cursor: pointer;
}
.egress-proxy__action:hover { text-decoration: underline; }
.egress-proxy__action:focus-visible, .egress-proxy__reveal:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}
.egress-proxy__auth {
  display: grid;
  gap: var(--space-2);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  padding: var(--space-3);
}
.egress-proxy__bar .field-hint { flex: 1 1 12rem; }
.egress-proxy__bar .egress-proxy__action { color: var(--color-danger-text); }
</style>
