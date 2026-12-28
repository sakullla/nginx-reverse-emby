<template>
  <form ref="formRef" class="cert-form resource-form" @submit.prevent="handleSubmit">
    <div class="cert-form__body resource-form__body" :inert="isLoading">
      <p v-if="isProtectedSystemRelayCA" class="cert-form__note">{{ t('infra.certForm.systemCaBanner') }}</p>
      <p v-else-if="editingUpload" class="cert-form__note">{{ t('infra.certForm.uploadEditDesc') }}</p>
      <div v-else class="form-group">
        <span class="form-label">{{ t('infra.certForm.templateTitle') }}</span>
        <BaseSegmented
          :model-value="selectedTemplate"
          :options="modeOptions"
          :aria-label="t('infra.certForm.templateTitle')"
          aria-describedby="cert-mode-hint"
          class="cert-form__modes"
          block
          @update:model-value="selectTemplate"
        />
        <FieldHint id="cert-mode-hint" :text="modeHint" />
      </div>

      <div class="form-group">
        <label for="cert-domain" class="form-label form-label--required">{{ t('infra.certForm.domainLabel') }}</label>
        <input
          id="cert-domain"
          v-model="form.domain"
          class="input input--mono"
          :class="{ 'input--error': errors.domain }"
          :placeholder="form.scope === 'ip' ? '203.0.113.10' : selectedTemplate === 'https' ? t('infra.certForm.domainPlaceholder') : 'media.example.com'"
          :disabled="isProtectedSystemRelayCA"
          :aria-invalid="errors.domain ? 'true' : undefined"
          :aria-describedby="domainFix || errors.domain ? 'cert-domain-hint cert-domain-error' : 'cert-domain-hint'"
          aria-required="true"
          autocapitalize="none"
          autocomplete="off"
          spellcheck="false"
          @input="errors.domain = ''"
        >
        <div v-if="domainFix" id="cert-domain-error" class="cert-form__fix" role="status">
          <span>{{ domainFix.reason }}</span>
          <button type="button" @click="applyDomainFix">{{ domainFix.action }}</button>
        </div>
        <FieldError v-else-if="errors.domain" id="cert-domain-error">{{ errors.domain }}</FieldError>
        <FieldHint id="cert-domain-hint" :text="t('infra.certForm.domainTip')" :show="Boolean(errors.domain)" />
      </div>

      <InlinePluginCapabilityCard
        v-if="showDnsCapabilityCard"
        data-test="cert-dns-plugin-capabilities"
        :title="t('infra.certForm.dnsCardTitle')"
        :plugin-ids="CERT_DNS_PLUGIN_IDS"
        compact
      />

      <div v-if="form.certificate_type === 'uploaded'" class="form-row cert-form__upload">
        <div v-for="field in uploadFields" :key="field.key" class="form-group">
          <label
            :for="field.id"
            class="form-label"
            :class="{ 'form-label--required': field.required }"
          >{{ field.label }}</label>
          <textarea
            :id="field.id"
            v-model="uploadedMaterial[field.key]"
            class="input textarea"
            :class="{ 'input--error': errors[field.key] }"
            :placeholder="field.placeholder"
            :rows="field.key === 'ca_pem' ? 2 : 4"
            :aria-required="field.required || undefined"
            :aria-invalid="errors[field.key] ? 'true' : undefined"
            :aria-describedby="errors[field.key] ? field.id + '-error' : undefined"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            @input="errors[field.key] = ''"
          ></textarea>
          <FieldError v-if="errors[field.key]" :id="field.id + '-error'">{{ errors[field.key] }}</FieldError>
        </div>
      </div>

      <BaseSwitch
        v-if="startedDisabled"
        v-model="form.enabled"
        :label="t('infra.certForm.enabledNormal')"
        data-test="cert-enabled"
      />

      <WorkbenchSection
        v-model="advancedOpen"
        :title="t('infra.certForm.advancedSectionTitle')"
        :summary="advancedOpen ? '' : advancedSummary"
        section-id="cert-advanced"
        data-test="cert-form-advanced"
      >
        <div class="advanced-panel">
          <div class="form-row">
            <div class="form-group">
              <label for="cert-scope" class="form-label">{{ t('infra.certForm.scopeLabel') }}</label>
              <BaseSelect
                v-model="form.scope"
                id="cert-scope"
                name="scope"
                aria-describedby="cert-scope-hint"
                :aria-label="t('infra.certForm.scopeLabel')"
                :disabled="isProtectedSystemRelayCA"
                :options="scopeOptions"
                @update:model-value="normalizeIssuance"
              />
              <FieldHint id="cert-scope-hint" :text="t('infra.certForm.scopeTip')" />
            </div>
            <div class="form-group">
              <label for="cert-issuer-mode" class="form-label">{{ t('infra.certForm.issuerModeLabel') }}</label>
              <BaseSelect
                v-model="form.issuer_mode"
                id="cert-issuer-mode"
                name="issuer-mode"
                aria-describedby="cert-issuer-mode-hint"
                :aria-label="t('infra.certForm.issuerModeLabel')"
                :disabled="form.scope === 'ip' || form.certificate_type !== 'acme' || isProtectedSystemRelayCA"
                :options="issuerModeOptions"
              />
              <FieldHint id="cert-issuer-mode-hint" :text="t('infra.certForm.issuerModeTip')" />
            </div>
          </div>

          <div class="form-row">
            <div class="form-group">
              <label for="cert-usage" class="form-label">{{ t('infra.certForm.usageLabel') }}</label>
              <BaseSelect
                v-model="form.usage"
                id="cert-usage"
                name="usage"
                aria-describedby="cert-usage-hint"
                :aria-label="t('infra.certForm.usageLabel')"
                :disabled="isProtectedSystemRelayCA"
                :options="usageOptions"
              />
              <FieldHint id="cert-usage-hint" :text="t('infra.certForm.usageTip')" />
            </div>
            <div class="form-group">
              <label for="cert-certificate-type" class="form-label">{{ t('infra.certForm.certTypeLabel') }}</label>
              <BaseSelect
                v-model="form.certificate_type"
                id="cert-certificate-type"
                name="certificate-type"
                aria-describedby="cert-certificate-type-hint"
                :aria-label="t('infra.certForm.certTypeLabel')"
                :disabled="isProtectedSystemRelayCA || editingUpload"
                :options="certificateTypeOptions"
                @update:model-value="normalizeIssuance"
              />
              <FieldHint id="cert-certificate-type-hint" :text="t('infra.certForm.certTypeTip')" />
            </div>
          </div>

          <BaseSwitch
            v-if="form.certificate_type !== 'acme'"
            v-model="form.self_signed"
            :disabled="isProtectedSystemRelayCA"
            :label="t('infra.certForm.selfSignedLabel')"
          />

          <div v-if="!isProtectedSystemRelayCA || form.tags.length" class="form-group">
            <label class="form-label" for="cert-tags">{{ t('infra.certForm.tagsLabel') }}</label>
            <BaseTagsInput
              id="cert-tags"
              v-model="form.tags"
              :key="initialData?.id || 'create'"
              :aria-label="t('infra.certForm.tagsLabel')"
              :disabled="isProtectedSystemRelayCA"
            />
          </div>

          <BaseSwitch
            v-if="!isProtectedSystemRelayCA && !startedDisabled"
            v-model="form.enabled"
            :label="t('infra.certForm.enabledNormal')"
            data-test="cert-enabled"
          />
        </div>
      </WorkbenchSection>
    </div>

    <div class="cert-form__footer resource-form__footer">
      <FieldError v-if="errors.submit" block class="cert-form__submit-error resource-form__submit-error">{{ errors.submit }}</FieldError>
      <BaseButton
        type="button"
        variant="secondary"
        :disabled="isLoading"
        @click="emit('cancel')"
      >
        {{ isProtectedSystemRelayCA ? t('infra.common.close') : t('infra.common.cancel') }}
      </BaseButton>
      <BaseButton
        v-if="!isProtectedSystemRelayCA"
        type="submit"
        variant="primary"
        class="cert-form__submit resource-form__submit"
        :disabled="isLoading"
        :aria-busy="isLoading ? 'true' : undefined"
      >
        <span v-if="isLoading" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? t('infra.certForm.submitSave') : t('infra.certForm.submitCreate') }}</span>
      </BaseButton>
    </div>
  </form>
</template>

<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useCreateCertificate, useUpdateCertificate } from '../hooks/useCertificates'
import { focusInvalidField } from './common/focusInvalidField'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import BaseSegmented from './base/BaseSegmented.vue'
import BaseSwitch from './base/BaseSwitch.vue'
import BaseTagsInput from './base/BaseTagsInput.vue'
import BaseButton from './base/BaseButton.vue'
import BaseSelect from './base/BaseSelect.vue'
import FieldError from './base/FieldError.vue'
import FieldHint from './base/FieldHint.vue'
import WorkbenchSection from './base/WorkbenchSection.vue'
import InlinePluginCapabilityCard from './plugins/InlinePluginCapabilityCard.vue'
import {
  isSystemManagedRelayListenerCertificate,
  isSystemRelayCA
} from '../utils/certificateTemplates'

const CERT_DNS_PLUGIN_IDS = ['cloudflare-dns']

const ISSUANCE_MODES = [
  {
    id: 'https',
    defaults: {
      scope: 'domain',
      issuer_mode: 'master_cf_dns',
      usage: 'https',
      certificate_type: 'acme',
      self_signed: false
    }
  },
  {
    id: 'http01',
    defaults: {
      scope: 'domain',
      issuer_mode: 'local_http01',
      usage: 'https',
      certificate_type: 'acme',
      self_signed: false
    }
  },
  {
    id: 'uploaded',
    defaults: {
      scope: 'domain',
      issuer_mode: 'local_http01',
      usage: 'https',
      certificate_type: 'uploaded',
      self_signed: false
    }
  },
  {
    id: 'internal_ca',
    defaults: {
      scope: 'domain',
      issuer_mode: 'local_http01',
      usage: 'relay_tunnel',
      certificate_type: 'internal_ca',
      self_signed: false
    }
  }
]

const props = defineProps({
  initialData: { type: Object, default: null },
  initialPreset: { type: String, default: '' },
  agentId: { type: [String, Object], required: true }
})

const emit = defineEmits(['success', 'cancel', 'dirty-change', 'saving-change'])
const { t } = useI18n()

const modeOptions = computed(() => ISSUANCE_MODES.map(({ id }) => ({
  value: id,
  label: t(`infra.certForm.templates.${id}.label`),
  testId: `cert-mode-${id}`
})))

const editingUpload = computed(() => isEdit.value && props.initialData?.certificate_type === 'uploaded')
const needsUploadPair = computed(() => !editingUpload.value || Object.values(uploadedMaterial).some(value => value.trim()))
const uploadFields = computed(() => [
  { key: 'certificate_pem', id: 'cert-pem', label: t('infra.certForm.certPemLabel'), placeholder: '-----BEGIN CERTIFICATE-----', required: needsUploadPair.value },
  { key: 'private_key_pem', id: 'cert-key', label: t('infra.certForm.keyPemLabel'), placeholder: '-----BEGIN PRIVATE KEY-----', required: needsUploadPair.value },
  { key: 'ca_pem', id: 'cert-ca', label: t('infra.certForm.caPemLabel'), placeholder: '-----BEGIN CERTIFICATE-----', required: false }
])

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
  { value: 'uploaded', label: t('infra.certForm.certTypeUploaded') },
  { value: 'internal_ca', label: t('infra.certForm.certTypeInternalCa') }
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
// A certificate that is off when the form opens shows its switch up front.
const startedDisabled = computed(() => isEdit.value && props.initialData.enabled === false && !isProtectedSystemRelayCA.value)
const isProtectedSystemRelayCA = computed(() => isSystemRelayCA(props.initialData))
const isSystemManagedRelayListener = computed(() => isSystemManagedRelayListenerCertificate(props.initialData))

function createInitialForm(initialData = null, preset = '') {
  if (initialData) {
    return {
      domain: initialData.domain || '',
      scope: initialData.scope || 'domain',
      issuer_mode: initialData.issuer_mode || 'master_cf_dns',
      usage: initialData.usage || 'https',
      certificate_type: initialData.certificate_type || 'acme',
      self_signed: initialData.self_signed === true,
      enabled: initialData.enabled !== false,
      tags: Array.isArray(initialData.tags) ? [...initialData.tags] : []
    }
  }
  const mode = ISSUANCE_MODES.find((item) => item.id === preset) || ISSUANCE_MODES[0]
  return {
    domain: '',
    ...mode.defaults,
    enabled: true,
    tags: []
  }
}

const advancedOpen = ref(false)
const form = ref(createInitialForm(props.initialData, props.initialPreset))
const uploadedMaterial = reactive({
  certificate_pem: props.initialData?.certificate_pem || '',
  private_key_pem: props.initialData?.private_key_pem || '',
  ca_pem: props.initialData?.ca_pem || ''
})
const selectedTemplate = computed(() => {
  if (form.value.certificate_type !== 'acme') return form.value.certificate_type
  return form.value.issuer_mode === 'local_http01' ? 'http01' : 'https'
})

function isIpAddress(value) {
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(value)) return value.split('.').every(part => Number(part) < 256)
  if (!value.includes(':') || !/^[a-f\d:.]+$/i.test(value)) return false
  try {
    return new URL(`http://[${value}]/`).hostname.startsWith('[')
  } catch {
    return false
  }
}

const domainFix = computed(() => {
  if (isProtectedSystemRelayCA.value) return null
  const host = form.value.domain.trim()
  if (form.value.scope === 'domain' && isIpAddress(host)) {
    return { reason: t('infra.certForm.ipDetected'), action: t('infra.certForm.useIp'), scope: 'ip' }
  }
  if (host.startsWith('*.') && selectedTemplate.value === 'http01') {
    return { reason: t('infra.certForm.wildcardDns'), action: t('infra.certForm.useDns'), scope: 'domain' }
  }
  return null
})

function applyDomainFix() {
  const { scope } = domainFix.value
  form.value.scope = scope
  form.value.issuer_mode = scope === 'ip' ? 'local_http01' : 'master_cf_dns'
  errors.domain = ''
  formRef.value?.querySelector('#cert-domain')?.focus()
}
const errors = reactive({
  domain: '',
  certificate_pem: '',
  private_key_pem: '',
  submit: ''
})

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

const advancedSummary = computed(() => {
  const { scope, usage, self_signed, enabled, tags } = form.value
  return [
    !enabled && !startedDisabled.value && !isProtectedSystemRelayCA.value && t('infra.common.disabled'),
    scope === 'ip' && t('infra.certForm.scopeIp'),
    usage !== 'https' && usageOptions.value.find((o) => o.value === usage)?.label,
    self_signed && t('infra.certForm.selfSignedLabel'),
    ...tags.map((tag) => `#${tag}`)
  ].filter(Boolean).join(' · ')
})

const modeHint = computed(() => {
  if (form.value.scope === 'ip' && form.value.certificate_type === 'acme') return t('infra.certForm.ipBanner')
  if (isSystemManagedRelayListener.value && selectedTemplate.value === 'internal_ca') return t('infra.certForm.relayAutoBanner')
  return t(`infra.certForm.templates.${selectedTemplate.value}.description`)
})

const showDnsCapabilityCard = computed(() => (
  !isProtectedSystemRelayCA.value && selectedTemplate.value === 'https' && form.value.scope === 'domain'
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

watch(isLoading, (saving) => emit('saving-change', saving))
watch(domainFix, () => { errors.domain = '' })

watch(advancedOpen, async (open) => {
  if (!open || isProtectedSystemRelayCA.value) return
  await nextTick()
  formRef.value?.querySelector('.workbench-section')?.scrollIntoView?.({ block: 'nearest' })
})

defineExpose({
  isDirty,
  markClean
})

watch(
  [() => props.initialData, () => props.initialPreset],
  ([value, preset]) => {
    advancedOpen.value = isSystemRelayCA(value)
    form.value = createInitialForm(value, preset)
    uploadedMaterial.certificate_pem = value?.certificate_pem || ''
    uploadedMaterial.private_key_pem = value?.private_key_pem || ''
    uploadedMaterial.ca_pem = value?.ca_pem || ''
    errors.domain = ''
    errors.certificate_pem = ''
    errors.private_key_pem = ''
    errors.submit = ''
    markClean()
  },
  { immediate: true }
)

watch([form, uploadedMaterial], () => { errors.submit = '' }, { deep: true })

watch(() => form.value.certificate_type, () => {
  errors.certificate_pem = ''
  errors.private_key_pem = ''
})

function describeSubmitError(err) {
  const message = err?.response?.data?.message || err?.message || (typeof err === 'string' ? err : '')
  return String(message || '').trim() || t('infra.common.saveFailed')
}

function selectTemplate(templateId) {
  if (isProtectedSystemRelayCA.value || editingUpload.value) return
  const mode = ISSUANCE_MODES.find((item) => item.id === templateId)
  if (!mode) return
  form.value = { ...form.value, ...mode.defaults }
  errors.domain = ''
}

function normalizeIssuance() {
  if (form.value.scope === 'ip' || form.value.certificate_type !== 'acme') {
    form.value.issuer_mode = 'local_http01'
  }
  if (form.value.certificate_type === 'acme') form.value.self_signed = false
}

function validateUploadedFields() {
  errors.certificate_pem = ''
  errors.private_key_pem = ''
  if (form.value.certificate_type !== 'uploaded') {
    return true
  }

  if (needsUploadPair.value && !uploadedMaterial.certificate_pem.trim()) {
    errors.certificate_pem = t('infra.certForm.certPemRequired')
  }
  if (needsUploadPair.value && !uploadedMaterial.private_key_pem.trim()) {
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
  } else if (domainFix.value) {
    errors.domain = domainFix.value.reason
  }
  const uploadedValid = validateUploadedFields()
  if (errors.domain || !uploadedValid) {
    await focusInvalidField(formRef.value)
    return
  }

  normalizeIssuance()

  const payload = {
    ...form.value,
    tags: [...form.value.tags],
    domain: form.value.domain.trim()
  }
  // Absent PEM fields preserve existing material. Never send drafts from a different mode.
  if (form.value.certificate_type === 'uploaded' && needsUploadPair.value) {
    payload.certificate_pem = uploadedMaterial.certificate_pem.trim()
    payload.private_key_pem = uploadedMaterial.private_key_pem.trim()
    payload.ca_pem = uploadedMaterial.ca_pem.trim()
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

<style scoped src="./common/resource-form.css"></style>

<style scoped>
.cert-form__modes {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.cert-form__modes :deep(.base-segmented__item) {
  min-width: 0;
  padding-inline: var(--space-1);
  min-height: var(--control-height-md);
  white-space: normal;
}

/* Advanced fields line up with the ones above; the form body leaves room for
   their focus rings. */
.cert-form :deep(.workbench-section) { overflow: visible; }
.cert-form :deep(.workbench-section__content) { padding-inline: 0; }

/* A working DNS plugin needs one line: its state and the way to the credentials. */
.cert-form :deep(.capability-item[data-state='enabled'] :is(.capability-item__providers, .capability-card__refresh)) {
  display: none;
}

.cert-form__note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.cert-form__upload > :last-child {
  grid-column: 1 / -1;
}

.cert-form__fix {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1) var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-warning-text);
}

.cert-form__fix button {
  padding: var(--space-1) 0;
  background: none;
  border: 0;
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-primary);
  cursor: pointer;
}

@media (max-width: 640px) {
  .cert-form__modes { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
