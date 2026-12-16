<template>
  <form ref='formRef' class='cert-form' @submit.prevent='handleSubmit'>
    <div class='cert-form__body'>
    <section class='form-section'>
      <div class='section-heading'>
        <h3>用途模板</h3>
        <p v-if='isProtectedSystemRelayCA'>系统 Relay CA 由控制面维护，创建入口与用途切换已锁定。</p>
        <p v-else>这里只创建公网 HTTPS 或手动上传证书；内部 relay 身份由独立 PKI 页面管理。</p>
      </div>
      <div v-if='!isProtectedSystemRelayCA' class='template-grid'>
        <button
          v-for='template in CERTIFICATE_TEMPLATES'
          :key='template.id'
          type='button'
          class='template-card'
          :class="{ 'template-card--active': selectedTemplate === template.id }"
          @click='selectTemplate(template.id)'
        >
          <strong>{{ template.label }}</strong>
          <span>{{ template.description }}</span>
        </button>
      </div>
      <div v-else class='cert-banner cert-banner--info'>
        系统 Relay CA 始终保持固定身份与用途，当前窗口仅用于查看状态。
      </div>
    </section>

    <section class='form-section'>
      <div class='form-group'>
        <label class='form-label form-label--required'>域名 / IP</label>
        <input
          id='cert-domain'
          v-model='form.domain'
          class='input'
          :class="{ 'input--error': errors.domain }"
          placeholder='media.example.com 或 203.0.113.4'
          :disabled='isProtectedSystemRelayCA'
          :aria-invalid="errors.domain ? 'true' : undefined"
          :aria-describedby="errors.domain ? 'cert-domain-error' : undefined"
          @input='errors.domain = ""'
        >
        <FieldError v-if='errors.domain' id='cert-domain-error'>{{ errors.domain }}</FieldError>
      </div>

      <div v-if='form.scope === "ip"' class='cert-banner cert-banner--warn'>
        IP 证书仅支持节点本地签发。
      </div>
      <div v-else-if='isProtectedSystemRelayCA' class='cert-banner cert-banner--info'>
        当前证书是系统 Relay CA，由控制面统一维护并用于 Relay 自动信任链。
      </div>
      <div v-else-if='showRelayListenerAutoIssueBanner' class='cert-banner cert-banner--info'>
        Relay 监听证书默认由控制面使用全局 Relay CA 自动签发并分发。
      </div>
      <div v-else-if='form.issuer_mode === "master_cf_dns"' class='cert-banner cert-banner--info'>
        Master 统一签发支持通过多 DNS 凭证中心或 Cloudflare DNS Token 完成 DNS-01 验证。
      </div>
      <div v-else-if='form.certificate_type === "uploaded"' class='cert-banner cert-banner--info'>
        手动上传会直接写入 PEM 材料，并立即同步到目标节点。
      </div>
    </section>

    <InlinePluginCapabilityCard
      v-if='showDnsCapabilityCard'
      data-test='cert-dns-plugin-capabilities'
      title='多 DNS 凭证中心'
      description='支持 Cloudflare、阿里云、DNSPod、腾讯云、Route 53、DigitalOcean、Hetzner、Porkbun 与 Webhook 自动完成 DNS-01 验证（未安装插件或市场不可用不影响保存证书）'
      :plugin-ids='CERT_DNS_PLUGIN_IDS'
      compact
    />

    <section v-if='form.certificate_type === "uploaded"' class='form-section'>
      <div class='section-heading'>
        <h3>手动上传入口</h3>
        <p>{{ isEdit ? '留空表示保留当前已保存的证书材料。' : '创建时必须提供证书 PEM 和私钥 PEM。' }}</p>
      </div>

      <div class='form-group'>
        <label class='form-label'>证书 PEM</label>
        <textarea
          id='cert-pem'
          v-model='uploadedMaterial.certificate_pem'
          class='input textarea'
          :class="{ 'input--error': errors.certificate_pem }"
          placeholder='-----BEGIN CERTIFICATE-----'
          :aria-invalid="errors.certificate_pem ? 'true' : undefined"
          :aria-describedby="errors.certificate_pem ? 'cert-pem-error' : undefined"
          @input='errors.certificate_pem = ""; errors.submit = ""'
        ></textarea>
        <FieldError v-if='errors.certificate_pem' id='cert-pem-error'>{{ errors.certificate_pem }}</FieldError>
      </div>

      <div class='form-group'>
        <label class='form-label'>私钥 PEM</label>
        <textarea
          id='cert-key'
          v-model='uploadedMaterial.private_key_pem'
          class='input textarea'
          :class="{ 'input--error': errors.private_key_pem }"
          placeholder='-----BEGIN PRIVATE KEY-----'
          :aria-invalid="errors.private_key_pem ? 'true' : undefined"
          :aria-describedby="errors.private_key_pem ? 'cert-key-error' : undefined"
          @input='errors.private_key_pem = ""; errors.submit = ""'
        ></textarea>
        <FieldError v-if='errors.private_key_pem' id='cert-key-error'>{{ errors.private_key_pem }}</FieldError>
      </div>

      <div class='form-group'>
        <label class='form-label'>CA 链 PEM（可选）</label>
        <textarea
          v-model='uploadedMaterial.ca_pem'
          class='input textarea textarea--compact'
          placeholder='-----BEGIN CERTIFICATE-----'
        ></textarea>
      </div>
    </section>

    <section class='form-section'>
      <div class='form-group'>
        <label class='form-label'>分类标签</label>
        <div class='tag-input'>
          <div class='tag-input__container'>
            <span v-for='(tag, index) in form.tags' :key='tag' class='tag'>
              {{ tag }}
              <button v-if='!isProtectedSystemRelayCA' type='button' class='tag__remove' @click='removeTag(index)'>×</button>
            </span>
            <input
              v-if='!isProtectedSystemRelayCA'
              v-model='tagInput'
              type='text'
              class='tag-input__field'
              placeholder='输入标签后回车'
              @keydown.enter.prevent='addTag'
            >
          </div>
        </div>
      </div>

      <label class='toggle-row'>
        <input v-model='form.enabled' type='checkbox' class='toggle__input' :disabled='isProtectedSystemRelayCA'>
        <span class='toggle__slider'></span>
        <span class='toggle__label'>{{ isProtectedSystemRelayCA ? '系统证书始终由控制面管理' : '启用并参与分发' }}</span>
      </label>
    </section>

    <section class='form-section form-section--compact'>
      <button
        v-if='!isProtectedSystemRelayCA'
        type='button'
        class='advanced-toggle'
        @click='showAdvanced = !showAdvanced'
      >
        {{ showAdvanced ? '收起高级证书设置' : '高级证书设置' }}
      </button>

      <div v-if='showAdvanced || isProtectedSystemRelayCA' class='advanced-panel'>
        <div class='form-row'>
          <div class='form-group'>
            <label class='form-label'>证书类型</label>
            <BaseSelect
              v-model='form.scope'
              name='scope'
              aria-label='证书类型'
              class='cert-form__select'
              :disabled='isProtectedSystemRelayCA'
              :options='SCOPE_OPTIONS'
              @update:model-value='handleScopeChange'
            />
          </div>
          <div class='form-group'>
            <label class='form-label'>签发模式</label>
            <BaseSelect
              v-model='form.issuer_mode'
              name='issuer-mode'
              aria-label='签发模式'
              class='cert-form__select'
              :disabled='form.scope === "ip" || isProtectedSystemRelayCA'
              :options='ISSUER_MODE_OPTIONS'
            />
          </div>
        </div>

        <div class='form-row'>
          <div class='form-group'>
            <label class='form-label'>用途</label>
            <BaseSelect
              v-model='form.usage'
              name='usage'
              aria-label='用途'
              class='cert-form__select'
              :disabled='isProtectedSystemRelayCA'
              :options='usageOptions'
            />
          </div>
          <div class='form-group'>
            <label class='form-label'>证书来源</label>
            <BaseSelect
              v-model='form.certificate_type'
              name='certificate-type'
              aria-label='证书来源'
              class='cert-form__select'
              :disabled='isProtectedSystemRelayCA'
              :options='CERTIFICATE_TYPE_OPTIONS'
            />
          </div>
        </div>

        <label v-if="form.certificate_type !== 'acme'" class='toggle-row'>
          <input v-model='form.self_signed' type='checkbox' class='toggle__input' :disabled='isProtectedSystemRelayCA'>
          <span class='toggle__slider'></span>
          <span class='toggle__label'>标记为自签名证书</span>
        </label>
      </div>
    </section>

    </div>

    <div class='cert-form__footer'>
      <FieldError v-if='errors.submit' block class='cert-form__submit-error'>{{ errors.submit }}</FieldError>
      <div v-if='isProtectedSystemRelayCA' class='cert-banner cert-banner--info cert-form__footer-note'>
        系统 Relay CA 不提供前端保存或删除操作。
      </div>
      <button
        type='button'
        class='btn btn--secondary'
        :disabled='isLoading'
        @click="emit('cancel')"
      >
        取消
      </button>
      <button
        v-if='!isProtectedSystemRelayCA'
        type='submit'
        class='btn btn--primary cert-form__submit'
        :disabled='isLoading'
        :aria-busy="isLoading ? 'true' : undefined"
      >
        <span v-if='isLoading' class='spinner spinner--sm' aria-hidden='true'></span>
        <span>{{ isEdit ? '保存修改' : '创建证书' }}</span>
      </button>
    </div>
  </form>
</template>

<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useCreateCertificate, useUpdateCertificate } from '../hooks/useCertificates'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useAutoI18n } from '../i18n/domTranslator'
import BaseSelect from './base/BaseSelect.vue'
import FieldError from './base/FieldError.vue'
import InlinePluginCapabilityCard from './plugins/InlinePluginCapabilityCard.vue'
import {
  CERTIFICATE_TEMPLATES,
  applyCertificateTemplate,
  inferCertificateTemplate,
  isSystemManagedRelayListenerCertificate,
  isSystemRelayCA
} from '../utils/certificateTemplates'

const CERT_DNS_PLUGIN_IDS = ['cloudflare-dns']

const SCOPE_OPTIONS = [
  { value: 'domain', label: '域名证书' },
  { value: 'ip', label: 'IP 证书' }
]

const ISSUER_MODE_OPTIONS = [
  { value: 'master_cf_dns', label: 'Master 统一签发 (DNS)' },
  { value: 'local_http01', label: '节点本地签发' }
]

const CERTIFICATE_TYPE_OPTIONS = [
  { value: 'acme', label: '自动签发' },
  { value: 'uploaded', label: '手动上传' }
]

const props = defineProps({
  initialData: { type: Object, default: null },
  agentId: { type: [String, Object], required: true }
})

const emit = defineEmits(['success', 'cancel', 'dirty-change'])

const createCertificate = useCreateCertificate(props.agentId)
const updateCertificate = useUpdateCertificate(props.agentId)
const isEdit = computed(() => !!props.initialData?.id)
const submitting = ref(false)
const isLoading = computed(() => (
  submitting.value
  || createCertificate.isPending?.value === true
  || updateCertificate.isPending?.value === true
))

const formRef = ref(null)
useAutoI18n(formRef)
const selectedTemplate = ref(inferCertificateTemplate(props.initialData))
const showAdvanced = ref(!!props.initialData)
const form = ref(createInitialForm(props.initialData))
const uploadedMaterial = reactive({
  certificate_pem: props.initialData?.certificate_pem || '',
  private_key_pem: props.initialData?.private_key_pem || '',
  ca_pem: props.initialData?.ca_pem || ''
})
const tagInput = ref('')
const errors = reactive({
  domain: '',
  certificate_pem: '',
  private_key_pem: '',
  submit: ''
})
const isProtectedSystemRelayCA = computed(() => isSystemRelayCA(props.initialData))
const isSystemManagedRelayListener = computed(() => isSystemManagedRelayListenerCertificate(props.initialData))
const usageOptions = computed(() => {
  const options = [
    { value: 'https', label: 'HTTPS' },
    { value: 'relay_tunnel', label: 'Relay 隧道' }
  ]
  if (isProtectedSystemRelayCA.value) {
    options.push({ value: 'relay_ca', label: '系统 Relay CA' })
  }
  options.push({ value: 'mixed', label: '混合用途' })
  return options
})
const isRelayListenerAutoIssueSelection = computed(() =>
  !isEdit.value &&
  form.value.usage === 'relay_tunnel' &&
  form.value.certificate_type === 'internal_ca'
)
const showRelayListenerAutoIssueBanner = computed(() =>
  isSystemManagedRelayListener.value || isRelayListenerAutoIssueSelection.value
)
const showDnsCapabilityCard = computed(() => (
  form.value.scope !== 'ip'
  && !isProtectedSystemRelayCA.value
  && !showRelayListenerAutoIssueBanner.value
  && form.value.certificate_type !== 'uploaded'
  && form.value.issuer_mode === 'master_cf_dns'
))

const { isDirty, markClean } = useDirtySnapshot(() => ({
  domain: form.value.domain,
  scope: form.value.scope,
  issuer_mode: form.value.issuer_mode,
  usage: form.value.usage,
  certificate_type: form.value.certificate_type,
  self_signed: form.value.self_signed,
  enabled: form.value.enabled,
  tags: form.value.tags,
  certificate_pem: uploadedMaterial.certificate_pem,
  private_key_pem: uploadedMaterial.private_key_pem,
  ca_pem: uploadedMaterial.ca_pem
}))

watch(isDirty, (dirty) => {
  emit('dirty-change', dirty)
}, { immediate: true })

defineExpose({
  isDirty,
  markClean
})

function createInitialForm(initialData = null) {
  return {
    domain: initialData?.domain || '',
    scope: initialData?.scope || 'domain',
    issuer_mode: initialData?.issuer_mode || 'master_cf_dns',
    usage: initialData?.usage || 'https',
    certificate_type: initialData?.certificate_type || 'acme',
    self_signed: initialData?.self_signed === true,
    enabled: initialData?.enabled !== false,
    tags: Array.isArray(initialData?.tags) ? [...initialData.tags] : []
  }
}

watch(
  () => props.initialData,
  (value) => {
    selectedTemplate.value = inferCertificateTemplate(value)
    showAdvanced.value = !!value
    form.value = createInitialForm(value)
    uploadedMaterial.certificate_pem = value?.certificate_pem || ''
    uploadedMaterial.private_key_pem = value?.private_key_pem || ''
    uploadedMaterial.ca_pem = value?.ca_pem || ''
    tagInput.value = ''
    errors.domain = ''
    errors.certificate_pem = ''
    errors.private_key_pem = ''
    errors.submit = ''
    markClean()
  },
  { immediate: true }
)

function describeSubmitError(err) {
  const message = err?.response?.data?.message || err?.message || (typeof err === 'string' ? err : '')
  return String(message || '').trim() || '保存失败，请稍后重试'
}

async function focusFirstInvalidField() {
  await nextTick()
  const field = formRef.value?.querySelector?.('[aria-invalid="true"]')
  if (!field) return
  if (typeof field.scrollIntoView === 'function') {
    field.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  field.focus?.({ preventScroll: true })
}

function selectTemplate(templateId) {
  selectedTemplate.value = templateId
  form.value = applyCertificateTemplate(form.value, templateId)
  handleScopeChange()
}

function handleScopeChange() {
  if (form.value.scope === 'ip') {
    form.value.issuer_mode = 'local_http01'
  }
}

function normalizeCertificateSource() {
  if (form.value.certificate_type === 'acme') {
    form.value.self_signed = false
  }
}

function addTag() {
  const tag = tagInput.value.trim()
  if (tag && !form.value.tags.includes(tag)) {
    form.value.tags.push(tag)
  }
  tagInput.value = ''
}

function removeTag(index) {
  form.value.tags.splice(index, 1)
}

function validateUploadedFields() {
  errors.certificate_pem = ''
  errors.private_key_pem = ''
  if (form.value.certificate_type !== 'uploaded') {
    return true
  }

  const certificatePEM = uploadedMaterial.certificate_pem.trim()
  const privateKeyPEM = uploadedMaterial.private_key_pem.trim()
  const caPEM = uploadedMaterial.ca_pem.trim()
  const hasAnyUploadValue = !!certificatePEM || !!privateKeyPEM || !!caPEM

  if (!isEdit.value && !certificatePEM) {
    errors.certificate_pem = '创建上传证书时必须提供证书 PEM'
  }
  if (!isEdit.value && !privateKeyPEM) {
    errors.private_key_pem = '创建上传证书时必须提供私钥 PEM'
  }
  if (hasAnyUploadValue && !certificatePEM) {
    errors.certificate_pem = '填写上传材料时必须同时提供证书 PEM'
  }
  if (hasAnyUploadValue && !privateKeyPEM) {
    errors.private_key_pem = '填写上传材料时必须同时提供私钥 PEM'
  }

  return !errors.certificate_pem && !errors.private_key_pem
}

async function handleSubmit() {
  if (isProtectedSystemRelayCA.value || isLoading.value) {
    return
  }
  errors.domain = ''
  errors.submit = ''

  if (!form.value.domain.trim()) {
    errors.domain = '请输入域名或 IP'
  }
  const uploadedValid = validateUploadedFields()
  if (errors.domain || !uploadedValid) {
    if (!uploadedValid && form.value.certificate_type === 'uploaded' && !showAdvanced.value && !errors.domain) {
      // Uploaded material section is already visible; keep focus accurate.
    }
    await focusFirstInvalidField()
    return
  }

  normalizeCertificateSource()

  const payload = {
    ...form.value,
    domain: form.value.domain.trim(),
    certificate_pem: uploadedMaterial.certificate_pem.trim(),
    private_key_pem: uploadedMaterial.private_key_pem.trim(),
    ca_pem: uploadedMaterial.ca_pem.trim()
  }

  submitting.value = true
  try {
    if (isEdit.value) {
      await updateCertificate.mutateAsync({ id: props.initialData.id, ...payload })
    } else {
      await createCertificate.mutateAsync(payload)
    }
    markClean()
    emit('success')
  } catch (err) {
    // API failures are also toasted by useCertificates; keep the form open and show the reason inline.
    errors.submit = describeSubmitError(err)
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.cert-form {
  display: flex;
  flex-direction: column;
  gap: 0;
  min-height: 0;
  flex: 1 1 auto;
  width: 100%;
  max-height: 100%;
  margin: -0.1rem 0 0;
}

.cert-form__body {
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 0.15rem 0.05rem 0.15rem;
}

.cert-form__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.65rem 0.85rem;
  flex: 0 0 auto;
  margin-top: 0.35rem;
  padding: 0.75rem 0.05rem 0.05rem;
  border-top: 1px solid color-mix(in srgb, var(--color-border-default) 88%, transparent);
  background: var(--color-bg-surface-raised);
  z-index: 2;
}

.cert-form__submit-error {
  margin: 0;
  margin-right: auto;
  max-width: min(100%, 28rem);
}

.cert-form__footer-note {
  margin: 0;
  margin-right: auto;
  flex: 1 1 auto;
}

.cert-form__submit {
  min-width: 8.5rem;
  min-height: 2.35rem;
  padding: 0.55rem 1.15rem;
  border-radius: var(--radius-lg);
  font-weight: 700;
  letter-spacing: -0.01em;
  box-shadow: var(--shadow-lg);
}

.form-section {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  padding: 0.8rem 0.9rem;
  border: 1px solid color-mix(in srgb, var(--color-border-default) 94%, var(--color-primary) 6%);
  border-radius: var(--radius-xl);
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--color-bg-surface) 92%, var(--color-primary-subtle)) 0%,
      var(--color-bg-surface) 42%
    );
  box-shadow: 0 1px 0 color-mix(in srgb, var(--color-bg-surface-raised) 65%, transparent);
}

.form-section--compact {
  gap: var(--space-2);
}

.section-heading h3 {
  margin: 0;
  font-size: var(--text-base);
  color: var(--color-text-primary);
}

.section-heading p {
  margin: var(--space-1) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.template-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: var(--space-3);
}

.template-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.template-card strong {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.template-card span {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.template-card:hover {
  transform: translateY(-1px);
  border-color: var(--color-primary);
}

.template-card--active {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}

.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
}

.form-label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.form-label--required::after {
  content: ' *';
  color: var(--color-danger);
}

.cert-form__select {
  width: 100%;
}

.input {
  width: 100%;
  min-width: 0;
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  box-sizing: border-box;
  font-family: inherit;
}

.input--error {
  border-color: var(--color-danger);
}

.textarea {
  min-height: 132px;
  resize: vertical;
}

.textarea--compact {
  min-height: 96px;
}

.cert-banner {
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  line-height: 1.6;
}

.cert-banner--warn {
  background: var(--color-warning-50);
  color: var(--color-warning);
}

.cert-banner--info {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.tag-input {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
}

.tag-input__container {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-1) var(--space-2);
  min-height: 40px;
  align-items: center;
}

.tag-input__field {
  flex: 1;
  min-width: 120px;
  border: none;
  background: transparent;
  padding: var(--space-1);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  outline: none;
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-0-5) var(--space-2);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
}

.tag__remove {
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 0;
}

.toggle-row {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  cursor: pointer;
}

.toggle__input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.toggle__slider {
  position: relative;
  width: 44px;
  height: 24px;
  background: var(--color-border-strong);
  border-radius: var(--radius-full);
  transition: background var(--duration-fast) var(--ease-default);
  flex-shrink: 0;
}

.toggle__slider::after {
  content: '';
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  background: white;
  border-radius: var(--radius-full);
  transition: transform var(--duration-fast) var(--ease-default);
  box-shadow: var(--shadow-sm);
}

.toggle__input:checked + .toggle__slider {
  background: var(--color-primary);
}

.toggle__input:checked + .toggle__slider::after {
  transform: translateX(20px);
}

.toggle__input:focus-visible + .toggle__slider {
  box-shadow: var(--shadow-focus);
}

.toggle__input:disabled + .toggle__slider {
  opacity: 0.7;
}

.toggle__label {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.advanced-toggle {
  align-self: flex-start;
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  border-radius: var(--radius-md);
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  cursor: pointer;
}

.advanced-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding-top: var(--space-2);
}

.btn--full {
  width: 100%;
}

/* Phones: paired selects get too narrow side by side. */
@media (max-width: 720px) {
  .form-row {
    grid-template-columns: 1fr;
  }
}
</style>
