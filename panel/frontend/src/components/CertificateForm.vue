<template>
  <form ref="formRef" class="cert-form resource-form" @submit.prevent="handleSubmit">
    <div class="cert-form__body resource-form__body" :inert="isLoading">
      <div v-if="current" class="cert-form__current">
        <span class="cert-form__id">
          <span class="i-ph-certificate-duotone" aria-hidden="true"></span>
          {{ t('infra.certForm.currentId', { id: initialData.id }) }}
        </span>
        <CertStatus :row="current" />
        <span v-if="current.reason" class="cert-form__reason">{{ current.reason }}</span>
      </div>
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
        <p id="cert-mode-hint" class="cert-form__mode-hint">{{ modeHint }}</p>
        <p v-if="otherModeDraft" class="cert-form__draft">{{ t('infra.certForm.unsubmittedMaterial') }}</p>
      </div>

      <div class="form-group">
        <div class="cert-form__domain-heading">
          <label for="cert-domain" class="form-label form-label--required">{{ t('infra.certForm.domainLabel') }}</label>
          <span v-if="scopeHint" class="cert-form__scope">{{ scopeHint }}</span>
        </div>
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
          <span>{{ t('infra.certForm.' + domainFix.reason) }}</span>
          <button type="button" data-testid="cert-apply-host-fix" @click="applyDomainFix">
            {{ t('infra.certForm.' + domainFix.action, { host: domainFix.changes.domain }) }}
          </button>
        </div>
        <FieldError v-else-if="errors.domain" id="cert-domain-error">{{ errors.domain }}</FieldError>
        <FieldHint
          id="cert-domain-hint"
          :text="form.certificate_type === 'acme' ? t('infra.certForm.domainTip') : t('infra.certForm.hostOnly')"
          :show="Boolean(errors.domain && !domainFix)"
        />
      </div>

      <InlinePluginCapabilityCard
        v-if="showDnsCapabilityCard"
        data-test="cert-dns-plugin-capabilities"
        :title="t('infra.certForm.dnsCardTitle')"
        :plugin-ids="CERT_DNS_PLUGIN_IDS"
        compact
      />

      <div v-if="form.certificate_type === 'uploaded' && !isProtectedSystemRelayCA" class="form-row cert-form__upload">
        <p v-if="editingUpload" class="cert-form__material-state" :class="{ 'is-replacing': needsUploadPair }" role="status">
          <span :class="needsUploadPair ? 'i-ph-arrows-clockwise' : 'i-ph-lock-key'" aria-hidden="true"></span>
          {{ t(needsUploadPair ? 'infra.certForm.newMaterial' : 'infra.certForm.savedMaterial') }}
        </p>
        <CertificateMaterialField
          v-for="field in uploadFields"
          :key="(initialData?.id || 'new') + '-' + field.key"
          v-model="uploadedMaterial[field.key]"
          :field="field"
          :error="fileErrors[field.key] || errors[field.key]"
          :rejected="Boolean(fileErrors[field.key])"
          @error="setFileError(field.key, $event)"
          @pending="pendingFiles[field.key] = $event"
        />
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
        :disabled="isLoading || readingFiles"
        :aria-busy="isLoading ? 'true' : undefined"
      >
        <span v-if="isLoading" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? t('infra.certForm.submitSave') : t('infra.certForm.submitCreate') }}</span>
      </BaseButton>
    </div>
    <ResourceImpactDialog
      v-if="reviewOpen"
      show
      kind="cert"
      :items="[initialData]"
      :message="t(disabling ? 'infra.impact.disable' : 'infra.impact.certificateReplace')"
      :confirm-text="t(disabling ? 'infra.impact.confirmDisable' : 'infra.impact.confirmReplace')"
      @cancel="reviewOpen = false"
      @confirm="handleSubmit(true)"
    >
      <strong v-if="!disabling">{{ t('infra.impact.after') }} · {{ form.domain.trim() }}</strong>
    </ResourceImpactDialog>
  </form>
</template>

<script setup>
import ResourceImpactDialog from './certs/ResourceImpactDialog.vue'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useCreateCertificate, useUpdateCertificate } from '../hooks/useCertificates'
import { focusInvalidField } from './common/focusInvalidField'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import CertStatus from './certs/CertStatus.vue'
import { presentCertificate } from './certs/certificatePresentation.js'
import CertificateMaterialField from './certs/CertificateMaterialField.vue'
import { certificateHostFix, certificateHostProblem, materialProblem } from './certs/certificateInput.js'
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
    iconClass: 'i-ph-globe-hemisphere-west-duotone',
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
    iconClass: 'i-ph-hard-drives-duotone',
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
    iconClass: 'i-ph-file-arrow-up-duotone',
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
    iconClass: 'i-ph-shield-check-duotone',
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

const modeOptions = computed(() => ISSUANCE_MODES.map(({ id, iconClass }) => ({
  iconClass,
  value: id,
  label: t(`infra.certForm.templates.${id}.label`),
  testId: `cert-mode-${id}`
})))

const editingUpload = computed(() => isEdit.value && props.initialData?.certificate_type === 'uploaded')
const hasDraft = computed(() => Object.values(uploadedMaterial).some(value => value.trim()))
const needsUploadPair = computed(() => !editingUpload.value || hasDraft.value)
const otherModeDraft = computed(() => hasDraft.value && form.value.certificate_type !== 'uploaded')
const pendingFiles = reactive({})
const fileErrors = reactive({})
function setFileError(key, reason) {
  fileErrors[key] = reason
  errors[key] = ''
}
const readingFiles = computed(() => Object.values(pendingFiles).some(Boolean))
const current = computed(() => isEdit.value ? presentCertificate(props.initialData, t) : null)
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
const reviewOpen = ref(false)
const disabling = computed(() => isEdit.value && props.initialData.enabled !== false && !form.value.enabled)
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
      issuer_mode: initialData.issuer_mode || (initialData.certificate_type === 'uploaded' || initialData.scope === 'ip' ? 'local_http01' : 'master_cf_dns'),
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
  certificate_pem: '',
  private_key_pem: '',
  ca_pem: ''
})
const selectedTemplate = computed(() => {
  if (form.value.certificate_type !== 'acme') return form.value.certificate_type
  return form.value.issuer_mode === 'local_http01' ? 'http01' : 'https'
})

const domainFix = computed(() => isProtectedSystemRelayCA.value ? null : certificateHostFix(form.value))
const scopeHint = computed(() => {
  const { domain, scope } = form.value
  if (domainFix.value || certificateHostProblem(domain)) return ''
  if (scope === 'ip') return t('infra.certForm.scopeIp')
  return domain.trim().startsWith('*.') ? t('infra.certForm.wildcard') : t('infra.certForm.scopeDomain')
})

function applyDomainFix() {
  if (!domainFix.value) return
  Object.assign(form.value, domainFix.value.changes)
  errors.domain = ''
  formRef.value?.querySelector('#cert-domain')?.focus()
}

const errors = reactive({
  domain: '',
  certificate_pem: '',
  private_key_pem: '',
  ca_pem: '',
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
    reviewOpen.value = false
    advancedOpen.value = isSystemRelayCA(value)
    form.value = createInitialForm(value, preset)
    // Never rehydrate secret material. Blank edit fields retain the server copy.
    for (const key of Object.keys(uploadedMaterial)) {
      uploadedMaterial[key] = ''
      fileErrors[key] = ''
    }
    for (const key of Object.keys(errors)) errors[key] = ''
    markClean()
  },
  { immediate: true }
)

watch([form, uploadedMaterial], () => { errors.submit = '' }, { deep: true })

watch(() => form.value.certificate_type, () => {
  for (const key of Object.keys(uploadedMaterial)) errors[key] = ''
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
  if (form.value.certificate_type !== 'uploaded') return true
  for (const field of uploadFields.value) {
    const value = uploadedMaterial[field.key].trim()
    const problem = materialProblem(field.key, value)
    if (field.required && !value) {
      errors[field.key] = t(field.key === 'certificate_pem' ? 'infra.certForm.certPemRequired' : 'infra.certForm.keyPemRequired')
    } else if (problem) {
      errors[field.key] = t('infra.certForm.' + problem)
    } else {
      errors[field.key] = ''
    }
  }
  return !uploadFields.value.some(field => errors[field.key] || fileErrors[field.key])
}

function replacesMaterial(payload) {
  const original = createInitialForm(props.initialData)
  return Boolean(payload.certificate_pem) ||
    ['domain', 'scope', 'issuer_mode', 'usage', 'certificate_type', 'self_signed'].some(key => payload[key] !== original[key])
}

async function handleSubmit(reviewed = false) {
  if (reviewed === true && !reviewOpen.value) return
  if (isProtectedSystemRelayCA.value || isLoading.value || readingFiles.value) return
  errors.submit = ''
  const problem = domainFix.value?.reason || certificateHostProblem(form.value.domain)
  errors.domain = problem ? t('infra.certForm.' + problem) : ''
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

  if (isEdit.value && reviewed !== true && (disabling.value || replacesMaterial(payload))) {
    reviewOpen.value = true
    return
  }
  reviewOpen.value = false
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

.cert-form__current {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2-5) var(--space-4);
  align-items: center;
  padding: var(--space-3);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}
.cert-form__current :deep(.cert-status) { flex: 1 1 13rem; width: auto; }
.cert-form__current :deep(.cert-status__row) { justify-content: space-between; }
.cert-form__current :deep(.cert-status__track) { width: 100%; }
.cert-form__id,
.cert-form__material-state {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}
.cert-form__id span { color: var(--color-primary); font-size: 1.375rem; }
.cert-form__reason {
  width: 100%;
  max-height: 5rem;
  overflow: auto;
  color: var(--color-danger-text);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.cert-form__mode-hint,
.cert-form__note,
.cert-form__draft {
  margin: 0;
  line-height: 1.55;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.cert-form__draft { color: var(--color-warning-text); font-size: var(--text-xs); }
.cert-form__domain-heading { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); }
.cert-form__scope { color: var(--color-primary); font-weight: var(--font-medium); font-size: var(--text-xs); }
.cert-form__upload > :last-child,
.cert-form__material-state { grid-column: 1 / -1; }
.cert-form__material-state {
  margin: 0;
  color: var(--color-text-secondary);
  border-radius: var(--radius-md);
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-subtle);
}
.cert-form__material-state.is-replacing { color: var(--color-warning-text); background: var(--color-warning-subtle); }
.cert-form__material-state span { flex-shrink: 0; font-size: 1.125rem; }
.cert-form__footer {
  margin-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.cert-form__fix {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-warning-subtle);
  gap: var(--space-1) var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-warning-text);
}

.cert-form__fix button {
  padding: var(--space-1) 0;
  text-align: start;
  overflow-wrap: anywhere;
  min-width: 0;
  background: none;
  border: 0;
  font: inherit;
  font-weight: var(--font-medium);
  color: var(--color-primary);
  cursor: pointer;
}

@media (max-width: 640px) {
  .cert-form__modes { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .cert-form__modes :deep(.base-segmented__item) { min-height: 2.625rem; }
  .cert-form__mode-hint, .cert-form__note { font-size: var(--text-xs); }
  .cert-form__footer { padding-top: var(--space-3); }
  .cert-form__footer :deep(button) { flex: 1 1 auto; min-width: 0; }
  .cert-form__submit-error { flex: 1 1 100%; }
  .cert-form__fix button { min-height: 2rem; }
}
</style>
