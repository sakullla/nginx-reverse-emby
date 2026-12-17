<template>
  <form ref="formRef" class="cert-form" @submit.prevent="handleSubmit">
    <div class="cert-form__body">
      <section class="form-section">
        <div class="section-heading">
          <h3>{{ t('infra.certForm.templateTitle') }}</h3>
          <p v-if="isProtectedSystemRelayCA">{{ t('infra.certForm.templateLockedDesc') }}</p>
          <p v-else>{{ t('infra.certForm.templateDesc') }}</p>
        </div>
        <div v-if="!isProtectedSystemRelayCA" class="template-grid">
          <button
            v-for="template in templateCards"
            :key="template.id"
            type="button"
            class="template-card"
            :class="{ 'template-card--active': selectedTemplate === template.id }"
            @click="selectTemplate(template.id)"
          >
            <strong>{{ template.label }}</strong>
            <span>{{ template.description }}</span>
          </button>
        </div>
        <div v-else class="cert-banner cert-banner--info">
          {{ t('infra.certForm.templateProtectedBanner') }}
        </div>
      </section>

      <section class="form-section">
        <div class="form-group">
          <label class="form-label form-label--required">{{ t('infra.certForm.domainLabel') }}</label>
          <input
            id="cert-domain"
            v-model="form.domain"
            class="input"
            :class="{ 'input--error': errors.domain }"
            :placeholder="t('infra.certForm.domainPlaceholder')"
            :disabled="isProtectedSystemRelayCA"
            :aria-invalid="errors.domain ? 'true' : undefined"
            :aria-describedby="errors.domain ? 'cert-domain-error' : undefined"
            @input="errors.domain = ''"
          >
          <FieldError v-if="errors.domain" id="cert-domain-error">{{ errors.domain }}</FieldError>
        </div>

        <div v-if="form.scope === 'ip'" class="cert-banner cert-banner--warn">
          {{ t('infra.certForm.ipBanner') }}
        </div>
        <div v-else-if="isProtectedSystemRelayCA" class="cert-banner cert-banner--info">
          {{ t('infra.certForm.systemCaBanner') }}
        </div>
        <div v-else-if="showRelayListenerAutoIssueBanner" class="cert-banner cert-banner--info">
          {{ t('infra.certForm.relayAutoBanner') }}
        </div>
        <div v-else-if="form.issuer_mode === 'master_cf_dns'" class="cert-banner cert-banner--info">
          {{ t('infra.certForm.masterDnsBanner') }}
        </div>
        <div v-else-if="form.certificate_type === 'uploaded'" class="cert-banner cert-banner--info">
          {{ t('infra.certForm.uploadedBanner') }}
        </div>
      </section>

      <InlinePluginCapabilityCard
        v-if="showDnsCapabilityCard"
        data-test="cert-dns-plugin-capabilities"
        :title="t('infra.certForm.dnsCardTitle')"
        :description="t('infra.certForm.dnsCardDesc')"
        :plugin-ids="CERT_DNS_PLUGIN_IDS"
        compact
      />

      <section v-if="form.certificate_type === 'uploaded'" class="form-section">
        <div class="section-heading">
          <h3>{{ t('infra.certForm.uploadTitle') }}</h3>
          <p>{{ isEdit ? t('infra.certForm.uploadEditDesc') : t('infra.certForm.uploadCreateDesc') }}</p>
        </div>

        <div class="form-group">
          <label class="form-label">{{ t('infra.certForm.certPemLabel') }}</label>
          <textarea
            id="cert-pem"
            v-model="uploadedMaterial.certificate_pem"
            class="input textarea"
            :class="{ 'input--error': errors.certificate_pem }"
            placeholder="-----BEGIN CERTIFICATE-----"
            :aria-invalid="errors.certificate_pem ? 'true' : undefined"
            :aria-describedby="errors.certificate_pem ? 'cert-pem-error' : undefined"
            @input="errors.certificate_pem = ''; errors.submit = ''"
          ></textarea>
          <FieldError v-if="errors.certificate_pem" id="cert-pem-error">{{ errors.certificate_pem }}</FieldError>
        </div>

        <div class="form-group">
          <label class="form-label">{{ t('infra.certForm.keyPemLabel') }}</label>
          <textarea
            id="cert-key"
            v-model="uploadedMaterial.private_key_pem"
            class="input textarea"
            :class="{ 'input--error': errors.private_key_pem }"
            placeholder="-----BEGIN PRIVATE KEY-----"
            :aria-invalid="errors.private_key_pem ? 'true' : undefined"
            :aria-describedby="errors.private_key_pem ? 'cert-key-error' : undefined"
            @input="errors.private_key_pem = ''; errors.submit = ''"
          ></textarea>
          <FieldError v-if="errors.private_key_pem" id="cert-key-error">{{ errors.private_key_pem }}</FieldError>
        </div>

        <div class="form-group">
          <label class="form-label">{{ t('infra.certForm.caPemLabel') }}</label>
          <textarea
            v-model="uploadedMaterial.ca_pem"
            class="input textarea textarea--compact"
            placeholder="-----BEGIN CERTIFICATE-----"
          ></textarea>
        </div>
      </section>

      <section class="form-section">
        <div class="form-group">
          <label class="form-label">{{ t('infra.certForm.tagsLabel') }}</label>
          <div class="tag-input">
            <div class="tag-input__container">
              <span v-for="(tag, index) in form.tags" :key="tag" class="tag">
                {{ tag }}
                <button v-if="!isProtectedSystemRelayCA" type="button" class="tag__remove" @click="removeTag(index)">×</button>
              </span>
              <input
                v-if="!isProtectedSystemRelayCA"
                v-model="tagInput"
                type="text"
                class="tag-input__field"
                :placeholder="t('infra.certForm.tagsPlaceholder')"
                @keydown.enter.prevent="addTag"
              >
            </div>
          </div>
        </div>

        <label class="toggle-row">
          <input v-model="form.enabled" type="checkbox" class="toggle__input" :disabled="isProtectedSystemRelayCA">
          <span class="toggle__slider"></span>
          <span class="toggle__label">{{ isProtectedSystemRelayCA ? t('infra.certForm.enabledProtected') : t('infra.certForm.enabledNormal') }}</span>
        </label>
      </section>

      <section class="form-section form-section--compact">
        <button
          v-if="!isProtectedSystemRelayCA"
          type="button"
          class="advanced-toggle"
          @click="showAdvanced = !showAdvanced"
        >
          {{ showAdvanced ? t('infra.certForm.advancedHide') : t('infra.certForm.advancedShow') }}
        </button>

        <div v-if="showAdvanced || isProtectedSystemRelayCA" class="advanced-panel">
          <div class="form-row">
            <div class="form-group">
              <label class="form-label">{{ t('infra.certForm.scopeLabel') }}</label>
              <BaseSelect
                v-model="form.scope"
                name="scope"
                :aria-label="t('infra.certForm.scopeLabel')"
                class="cert-form__select"
                :disabled="isProtectedSystemRelayCA"
                :options="scopeOptions"
                @update:model-value="handleScopeChange"
              />
            </div>
            <div class="form-group">
              <label class="form-label">{{ t('infra.certForm.issuerModeLabel') }}</label>
              <BaseSelect
                v-model="form.issuer_mode"
                name="issuer-mode"
                :aria-label="t('infra.certForm.issuerModeLabel')"
                class="cert-form__select"
                :disabled="form.scope === 'ip' || isProtectedSystemRelayCA"
                :options="issuerModeOptions"
              />
            </div>
          </div>

          <div class="form-row">
            <div class="form-group">
              <label class="form-label">{{ t('infra.certForm.usageLabel') }}</label>
              <BaseSelect
                v-model="form.usage"
                name="usage"
                :aria-label="t('infra.certForm.usageLabel')"
                class="cert-form__select"
                :disabled="isProtectedSystemRelayCA"
                :options="usageOptions"
              />
            </div>
            <div class="form-group">
              <label class="form-label">{{ t('infra.certForm.certTypeLabel') }}</label>
              <BaseSelect
                v-model="form.certificate_type"
                name="certificate-type"
                :aria-label="t('infra.certForm.certTypeLabel')"
                class="cert-form__select"
                :disabled="isProtectedSystemRelayCA"
                :options="certificateTypeOptions"
              />
            </div>
          </div>

          <label v-if="form.certificate_type !== 'acme'" class="toggle-row">
            <input v-model="form.self_signed" type="checkbox" class="toggle__input" :disabled="isProtectedSystemRelayCA">
            <span class="toggle__slider"></span>
            <span class="toggle__label">{{ t('infra.certForm.selfSignedLabel') }}</span>
          </label>
        </div>
      </section>
    </div>

    <div class="cert-form__footer">
      <FieldError v-if="errors.submit" block class="cert-form__submit-error">{{ errors.submit }}</FieldError>
      <div v-if="isProtectedSystemRelayCA" class="cert-banner cert-banner--info cert-form__footer-note">
        {{ t('infra.certForm.footerProtectedNote') }}
      </div>
      <button
        type="button"
        class="btn btn--secondary"
        :disabled="isLoading"
        @click="emit('cancel')"
      >
        {{ t('infra.common.cancel') }}
      </button>
      <button
        v-if="!isProtectedSystemRelayCA"
        type="submit"
        class="btn btn--primary cert-form__submit"
        :disabled="isLoading"
        :aria-busy="isLoading ? 'true' : undefined"
      >
        <span v-if="isLoading" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? t('infra.certForm.submitSave') : t('infra.certForm.submitCreate') }}</span>
      </button>
    </div>
  </form>
</template>

<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useCreateCertificate, useUpdateCertificate } from '../hooks/useCertificates'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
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

const props = defineProps({
  initialData: { type: Object, default: null },
  agentId: { type: [String, Object], required: true }
})

const emit = defineEmits(['success', 'cancel', 'dirty-change'])
const { t } = useI18n()

const templateCards = computed(() =>
  CERTIFICATE_TEMPLATES.map((template) => {
    const labelKey = `infra.certForm.templates.${template.id}.label`
    const descKey = `infra.certForm.templates.${template.id}.description`
    const translatedLabel = t(labelKey)
    const translatedDesc = t(descKey)
    return {
      ...template,
      label: translatedLabel === labelKey ? template.label : translatedLabel,
      description: translatedDesc === descKey ? template.description : translatedDesc
    }
  })
)

const scopeOptions = computed(() => [
  { value: 'domain', label: t('infra.certForm.scopeDomain') },
  { value: 'ip', label: t('infra.certForm.scopeIp') }
])

const issuerModeOptions = computed(() => [
  { value: 'master_cf_dns', label: t('infra.certForm.issuerMasterDns') },
  { value: 'local_http01', label: t('infra.certForm.issuerLocalHttp01') }
])

const certificateTypeOptions = computed(() => [
  { value: 'acme', label: t('infra.certForm.certTypeAcme') },
  { value: 'uploaded', label: t('infra.certForm.certTypeUploaded') }
])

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
    { value: 'https', label: t('infra.certForm.usageHttps') },
    { value: 'relay_tunnel', label: t('infra.certForm.usageRelayTunnel') }
  ]
  if (isProtectedSystemRelayCA.value) {
    options.push({ value: 'relay_ca', label: t('infra.certForm.usageRelayCa') })
  }
  options.push({ value: 'mixed', label: t('infra.certForm.usageMixed') })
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
  return String(message || '').trim() || t('infra.common.saveFailed')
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

  if ((!isEdit.value || hasAnyUploadValue) && !certificatePEM) {
    errors.certificate_pem = t('infra.certForm.certPemRequired')
  }
  if ((!isEdit.value || hasAnyUploadValue) && !privateKeyPEM) {
    errors.private_key_pem = t('infra.certForm.keyPemRequired')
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
    errors.domain = t('infra.certForm.domainRequired')
  }
  const uploadedValid = validateUploadedFields()
  if (errors.domain || !uploadedValid) {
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
  gap: var(--space-3);
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 0.15rem 0.05rem;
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
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface-raised, var(--color-bg-surface));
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
  border-radius: var(--radius-md);
  font-weight: 600;
}

.form-section {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-panel, var(--color-bg-surface));
}

.form-section--compact {
  gap: var(--space-2);
}

.section-heading h3 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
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
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default);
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
  border-color: var(--color-primary);
}

.template-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: var(--shadow-focus);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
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

.input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.input--error {
  border-color: var(--color-danger);
}

.textarea {
  min-height: 132px;
  resize: vertical;
  font-family: var(--font-mono);
}

.textarea--compact {
  min-height: 96px;
}

.cert-banner {
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  line-height: 1.55;
  border: 1px solid transparent;
}

.cert-banner--warn {
  background: var(--color-warning-50);
  border-color: color-mix(in srgb, var(--color-warning) 20%, transparent);
  color: var(--color-warning);
}

.cert-banner--info {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 20%, transparent);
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
  color: var(--color-text-secondary);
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
  width: 40px;
  height: 22px;
  background: var(--color-border-strong);
  border-radius: var(--radius-full);
  transition: background var(--duration-fast) var(--ease-default);
  flex-shrink: 0;
}

.toggle__slider::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 18px;
  height: 18px;
  background: white;
  border-radius: var(--radius-full);
  transition: transform var(--duration-fast) var(--ease-default);
  box-shadow: var(--shadow-xs);
}

.toggle__input:checked + .toggle__slider {
  background: var(--color-primary);
}

.toggle__input:checked + .toggle__slider::after {
  transform: translateX(18px);
}

.toggle__input:focus-visible + .toggle__slider {
  box-shadow: var(--shadow-focus);
}

.toggle__input:disabled + .toggle__slider {
  opacity: 0.65;
}

.toggle__label {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.advanced-toggle {
  align-self: flex-start;
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  border-radius: var(--radius-md);
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.advanced-toggle:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
}

.advanced-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding-top: var(--space-2);
}

@media (max-width: 720px) {
  .form-row {
    grid-template-columns: 1fr;
  }
}
</style>
