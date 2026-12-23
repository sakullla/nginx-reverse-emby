<template>
  <form ref="formRef" class="cert-form" @submit.prevent="handleSubmit">
    <div class="cert-form__body">
      <section class="form-section">
        <div class="section-heading">
          <h3>{{ t('infra.certForm.templateTitle') }}</h3>
          <p v-if="isProtectedSystemRelayCA">{{ t('infra.certForm.templateLockedDesc') }}</p>
          <p v-else>{{ t('infra.certForm.templateDesc') }}</p>
        </div>
        <div v-if="!isProtectedSystemRelayCA" class="template-grid" role="radiogroup" :aria-label="t('infra.certForm.templateTitle')">
          <button
            v-for="mode in modeCards"
            :key="mode.id"
            type="button"
            class="template-card"
            :class="{ 'template-card--active': selectedTemplate === mode.id }"
            role="radio"
            :aria-checked="selectedTemplate === mode.id ? 'true' : 'false'"
            :data-testid="`cert-mode-${mode.id}`"
            @click="selectTemplate(mode.id)"
          >
            <div class="template-card__head">
              <span class="template-card__icon" aria-hidden="true">
                <span :class="mode.icon"></span>
              </span>
              <BaseBadge
                v-if="mode.badge"
                :tone="selectedTemplate === mode.id ? 'primary' : 'neutral'"
                size="sm"
              >{{ mode.badge }}</BaseBadge>
            </div>
            <strong class="template-card__title">{{ mode.label }}</strong>
            <span class="template-card__desc">{{ mode.description }}</span>
          </button>
        </div>
        <BaseCallout v-else tone="info" compact>
          {{ t('infra.certForm.templateProtectedBanner') }}
        </BaseCallout>
      </section>

      <section class="form-section">
        <div class="section-heading">
          <h3>{{ t('infra.certForm.basicSectionTitle') }}</h3>
          <p>{{ t('infra.certForm.basicSectionDesc') }}</p>
        </div>

        <div class="form-group">
          <div class="form-label-row">
            <label for="cert-domain" class="form-label form-label--required">{{ t('infra.certForm.domainLabel') }}</label>
            <InfoTip :label="t('infra.certForm.domainLabel')" :content="t('infra.certForm.domainTip')" />
          </div>
          <input
            id="cert-domain"
            v-model="form.domain"
            class="input input--mono"
            :class="{ 'input--error': errors.domain }"
            :placeholder="t('infra.certForm.domainPlaceholder')"
            :disabled="isProtectedSystemRelayCA"
            :aria-invalid="errors.domain ? 'true' : undefined"
            :aria-describedby="errors.domain ? 'cert-domain-error' : undefined"
            @input="errors.domain = ''"
          >
          <FieldError v-if="errors.domain" id="cert-domain-error">{{ errors.domain }}</FieldError>
        </div>

        <BaseCallout v-if="form.scope === 'ip'" tone="warning" compact>
          {{ t('infra.certForm.ipBanner') }}
        </BaseCallout>
        <BaseCallout v-else-if="isProtectedSystemRelayCA" tone="info" compact>
          {{ t('infra.certForm.systemCaBanner') }}
        </BaseCallout>
        <BaseCallout v-else-if="showRelayListenerAutoIssueBanner" tone="info" compact>
          {{ t('infra.certForm.relayAutoBanner') }}
        </BaseCallout>
        <BaseCallout v-else-if="form.certificate_type === 'uploaded'" tone="info" compact>
          {{ t('infra.certForm.uploadedBanner') }}
        </BaseCallout>
        <BaseCallout v-else-if="form.issuer_mode === 'master_cf_dns'" tone="info" compact>
          {{ t('infra.certForm.masterDnsBanner') }}
        </BaseCallout>
        <BaseCallout v-else-if="form.issuer_mode === 'local_http01'" tone="info" compact>
          {{ t('infra.certForm.localHttp01Banner') }}
        </BaseCallout>

        <InlinePluginCapabilityCard
          v-if="showDnsCapabilityCard"
          data-test="cert-dns-plugin-capabilities"
          :title="t('infra.certForm.dnsCardTitle')"
          :description="t('infra.certForm.dnsCardDesc')"
          :plugin-ids="CERT_DNS_PLUGIN_IDS"
          compact
        />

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

        <label class="toggle-row" :class="{ 'toggle-row--active': form.enabled }">
          <input v-model="form.enabled" type="checkbox" class="toggle__input" :disabled="isProtectedSystemRelayCA">
          <span class="toggle__slider"></span>
          <span class="toggle__label">{{ isProtectedSystemRelayCA ? t('infra.certForm.enabledProtected') : t('infra.certForm.enabledNormal') }}</span>
        </label>
      </section>

      <section v-if="form.certificate_type === 'uploaded'" class="form-section">
        <div class="section-heading">
          <h3>{{ t('infra.certForm.uploadTitle') }}</h3>
          <p>{{ isEdit ? t('infra.certForm.uploadEditDesc') : t('infra.certForm.uploadCreateDesc') }}</p>
        </div>

        <div class="form-group">
          <label for="cert-pem" class="form-label form-label--required">{{ t('infra.certForm.certPemLabel') }}</label>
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
          <label for="cert-key" class="form-label form-label--required">{{ t('infra.certForm.keyPemLabel') }}</label>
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

      <WorkbenchSection
        v-model="advancedOpen"
        :title="t('infra.certForm.advancedSectionTitle')"
        :summary="advancedSummary"
        :configured="hasNonDefaultAdvanced"
        section-id="cert-advanced"
        data-test="cert-form-advanced"
      >
        <template #icon>
          <span class="i-ph-sliders-horizontal"></span>
        </template>

        <div class="advanced-panel">
          <div class="form-row">
            <div class="form-group">
              <div class="form-label-row">
                <label class="form-label">{{ t('infra.certForm.scopeLabel') }}</label>
                <InfoTip :label="t('infra.certForm.scopeLabel')" :content="t('infra.certForm.scopeTip')" />
              </div>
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
              <div class="form-label-row">
                <label class="form-label">{{ t('infra.certForm.issuerModeLabel') }}</label>
                <InfoTip :label="t('infra.certForm.issuerModeLabel')" :content="t('infra.certForm.issuerModeTip')" />
              </div>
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
              <div class="form-label-row">
                <label class="form-label">{{ t('infra.certForm.usageLabel') }}</label>
                <InfoTip :label="t('infra.certForm.usageLabel')" :content="t('infra.certForm.usageTip')" />
              </div>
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
              <div class="form-label-row">
                <label class="form-label">{{ t('infra.certForm.certTypeLabel') }}</label>
                <InfoTip :label="t('infra.certForm.certTypeLabel')" :content="t('infra.certForm.certTypeTip')" />
              </div>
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

          <label v-if="form.certificate_type !== 'acme'" class="toggle-row" :class="{ 'toggle-row--active': form.self_signed }">
            <input v-model="form.self_signed" type="checkbox" class="toggle__input" :disabled="isProtectedSystemRelayCA">
            <span class="toggle__slider"></span>
            <span class="toggle__label">{{ t('infra.certForm.selfSignedLabel') }}</span>
          </label>
        </div>
      </WorkbenchSection>
    </div>

    <div class="cert-form__footer">
      <FieldError v-if="errors.submit" block class="cert-form__submit-error">{{ errors.submit }}</FieldError>
      <BaseCallout v-if="isProtectedSystemRelayCA" tone="info" compact class="cert-form__footer-note">
        {{ t('infra.certForm.footerProtectedNote') }}
      </BaseCallout>
      <BaseButton
        type="button"
        variant="secondary"
        :disabled="isLoading"
        @click="emit('cancel')"
      >
        {{ t('infra.common.cancel') }}
      </BaseButton>
      <BaseButton
        v-if="!isProtectedSystemRelayCA"
        type="submit"
        variant="primary"
        class="cert-form__submit"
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
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import BaseBadge from './base/BaseBadge.vue'
import BaseButton from './base/BaseButton.vue'
import BaseCallout from './base/BaseCallout.vue'
import BaseSelect from './base/BaseSelect.vue'
import FieldError from './base/FieldError.vue'
import InfoTip from './base/InfoTip.vue'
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
    icon: 'i-ph-cloud-check',
    badgeKey: 'infra.certForm.modeBadgeWildcard',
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
    icon: 'i-ph-globe',
    badgeKey: 'infra.certForm.modeBadgeLocal',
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
    icon: 'i-ph-upload-simple',
    badgeKey: 'infra.certForm.modeBadgeManual',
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
    icon: 'i-ph-shield-check',
    badgeKey: 'infra.certForm.modeBadgeInternal',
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

const emit = defineEmits(['success', 'cancel', 'dirty-change'])
const { t } = useI18n()

const modeCards = computed(() =>
  ISSUANCE_MODES.map((mode) => ({
    ...mode,
    label: t(`infra.certForm.templates.${mode.id}.label`),
    description: t(`infra.certForm.templates.${mode.id}.description`),
    badge: mode.badgeKey ? t(mode.badgeKey) : ''
  }))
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
const isProtectedSystemRelayCA = computed(() => isSystemRelayCA(props.initialData))
const isSystemManagedRelayListener = computed(() => isSystemManagedRelayListenerCertificate(props.initialData))

function inferModeFromData(certificate, preset = '') {
  if (!certificate) {
    return ISSUANCE_MODES.some((item) => item.id === preset) ? preset : 'https'
  }
  if (isSystemRelayCA(certificate)) return ''
  if (certificate.certificate_type === 'uploaded') return 'uploaded'
  if (certificate.certificate_type === 'internal_ca') return 'internal_ca'
  if (certificate.issuer_mode === 'local_http01') return 'http01'
  return 'https'
}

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

const selectedTemplate = ref(inferModeFromData(props.initialData, props.initialPreset))
const showAdvanced = ref(!!props.initialData)
const advancedOpen = computed({
  get: () => Boolean(showAdvanced.value || isProtectedSystemRelayCA.value),
  set: (value) => {
    if (isProtectedSystemRelayCA.value) return
    showAdvanced.value = Boolean(value)
  }
})

const form = ref(createInitialForm(props.initialData, props.initialPreset))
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
  const scopeLabel = scopeOptions.value.find((o) => o.value === form.value.scope)?.label || form.value.scope
  const issuerLabel = issuerModeOptions.value.find((o) => o.value === form.value.issuer_mode)?.label || form.value.issuer_mode
  const usageLabel = usageOptions.value.find((o) => o.value === form.value.usage)?.label || form.value.usage
  const sourceLabel = certificateTypeOptions.value.find((o) => o.value === form.value.certificate_type)?.label || form.value.certificate_type
  return t('infra.certForm.advancedSummaryTemplate', {
    scope: scopeLabel,
    issuer: issuerLabel,
    usage: usageLabel,
    source: sourceLabel
  })
})

const hasNonDefaultAdvanced = computed(() => (
  form.value.scope !== 'domain'
  || form.value.usage !== 'https'
  || form.value.self_signed === true
))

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

watch(
  [() => props.initialData, () => props.initialPreset],
  ([value, preset]) => {
    selectedTemplate.value = inferModeFromData(value, preset)
    showAdvanced.value = !!value
    form.value = createInitialForm(value, preset)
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
  const mode = ISSUANCE_MODES.find((item) => item.id === templateId) || ISSUANCE_MODES[0]
  form.value = {
    ...form.value,
    ...mode.defaults
  }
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
}

.form-section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-subtle);
}

.section-heading h3 {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.01em;
}

.section-heading p {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.template-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.template-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  font: inherit;
  text-align: left;
  cursor: pointer;
  min-width: 0;
  transition:
    box-shadow var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.template-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.template-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1rem;
  flex-shrink: 0;
}

.template-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
}

.template-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.template-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}

.template-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.template-card--active,
.template-card--active:hover {
  border-color: var(--color-primary);
  box-shadow: inset 0 0 0 1px var(--color-primary), var(--shadow-xs);
  background: var(--color-primary-50);
  transform: none;
}

.template-card--active .template-card__icon {
  background: var(--color-primary);
  color: var(--color-on-primary);
}

.template-card--active:focus-visible {
  box-shadow: inset 0 0 0 1px var(--color-primary), var(--shadow-focus);
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
}

.form-label-row {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
}

.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
}

.form-label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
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
  min-height: var(--control-height-md);
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  box-sizing: border-box;
  font-family: inherit;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.input--mono {
  font-family: var(--font-mono);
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
  min-height: 120px;
  resize: vertical;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.textarea--compact {
  min-height: 88px;
}

.tag-input {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.tag-input:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.tag-input__container {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  padding: var(--space-1) var(--space-2);
  min-height: var(--control-height-md);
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
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.toggle-row--active {
  border-color: color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-50) 55%, var(--color-bg-surface));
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
  border-radius: var(--radius-full);
  background: var(--color-on-primary);
  box-shadow: var(--shadow-xs);
  transition: transform var(--duration-fast) var(--ease-default);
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

.toggle__label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.advanced-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

@media (max-width: 640px) {
  .template-grid,
  .form-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
