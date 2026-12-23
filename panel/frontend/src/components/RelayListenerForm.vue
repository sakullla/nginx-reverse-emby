<template>
  <form ref="formRef" class="relay-listener-form" @submit.prevent="handleSubmit">
    <div class="relay-listener-form__body">
      <!-- Basic configuration: Name, Listen Port, Public Endpoint, Enable & Tags -->
      <section class="settings-card">
        <div class="section-header">
          <div>
            <h3 class="section-title">{{ t('infra.relayForm.basicTitle') }}</h3>
            <p class="section-description">{{ t('infra.relayForm.basicDesc') }}</p>
          </div>
        </div>

        <div class="form-group">
          <div class="form-label-row">
            <label for="relay-name" class="form-label form-label--required">{{ t('infra.relayForm.nameLabel') }}</label>
            <InfoTip :label="t('infra.relayForm.nameLabel')" :content="t('infra.relayForm.nameTip')" />
          </div>
          <input
            id="relay-name"
            v-model="form.name"
            class="input"
            :class="{ 'input--error': errors.name }"
            :placeholder="t('infra.relayForm.namePlaceholder')"
            autocomplete="off"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'relay-name-error' : undefined"
          >
          <FieldError v-if="errors.name" id="relay-name-error">{{ errors.name }}</FieldError>
        </div>

        <div class="listen-grid">
          <div class="form-group">
            <div class="form-label-row">
              <label for="relay-endpoint" class="form-label">{{ publicEndpointLabel }}</label>
              <InfoTip :label="publicEndpointLabel" :content="t('infra.relayForm.publicEndpointTip')" />
            </div>
            <input
              id="relay-endpoint"
              v-model="form.public_endpoint"
              class="input input--mono"
              :class="{ 'input--error': errors.public_endpoint }"
              :placeholder="publicEndpointPlaceholder"
              spellcheck="false"
              :aria-invalid="errors.public_endpoint ? 'true' : undefined"
              :aria-describedby="errors.public_endpoint ? 'relay-endpoint-error' : undefined"
            >
            <FieldError v-if="errors.public_endpoint" id="relay-endpoint-error">{{ errors.public_endpoint }}</FieldError>
            <p v-else class="field-hint">{{ publicEndpointHint }}</p>
          </div>

          <div class="form-group">
            <div class="form-label-row">
              <label for="relay-port" class="form-label form-label--required">{{ t('infra.relayForm.listenPortLabel') }}</label>
              <InfoTip :label="t('infra.relayForm.listenPortLabel')" :content="t('infra.relayForm.listenPortTip')" />
            </div>
            <input
              id="relay-port"
              v-model.number="form.listen_port"
              class="input input--mono tabular-nums"
              type="number"
              min="1"
              max="65535"
              :class="{ 'input--error': errors.listen_port }"
              placeholder="7443"
              :aria-invalid="errors.listen_port ? 'true' : undefined"
              :aria-describedby="errors.listen_port ? 'relay-port-error' : undefined"
            >
            <FieldError v-if="errors.listen_port" id="relay-port-error">{{ errors.listen_port }}</FieldError>
          </div>
        </div>

        <div class="form-group">
          <div class="section-header section-header--inline">
            <label class="form-label">{{ t('infra.relayForm.tagsLabel') }}</label>
            <p class="section-description">{{ t('infra.relayForm.tagsDesc') }}</p>
          </div>
          <div class="tag-input">
            <div class="tag-input__container">
              <span
                v-for="(tag, index) in form.tags"
                :key="tag"
                class="tag"
              >
                {{ tag }}
                <button
                  type="button"
                  class="tag__remove"
                  :aria-label="t('infra.relayForm.removeTagAria', { tag })"
                  @click="removeTag(index)"
                >
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <line x1="18" y1="6" x2="6" y2="18"/>
                    <line x1="6" y1="6" x2="18" y2="18"/>
                  </svg>
                </button>
              </span>
              <input
                v-model="tagInput"
                type="text"
                class="tag-input__field"
                :placeholder="t('infra.relayForm.tagsPlaceholder')"
                @keydown.enter.prevent="addTag"
              >
            </div>
          </div>
        </div>

        <label class="option-row option-row--compact" :class="{ 'option-row--active': form.enabled }">
          <input v-model="form.enabled" type="checkbox" class="toggle__input">
          <span class="toggle__slider"></span>
          <span class="option-row__content">
            <span class="option-row__label">{{ t('infra.relayForm.enableTitle') }}</span>
            <span class="option-row__desc">{{ isEdit ? t('infra.relayForm.enableDescEdit') : t('infra.relayForm.enableDescCreate') }}</span>
          </span>
        </label>
      </section>

      <!-- Advanced: Transport/QUIC, Obfuscation, Bind Hosts & Certificates -->
      <WorkbenchSection
        v-model="showTransportSection"
        :title="t('infra.relayForm.transportTitle')"
        :summary="transportSectionSummary"
        :configured="hasNonDefaultTransport"
        :has-error="Boolean(errors.bind_hosts || errors.certificate_id)"
        section-id="relay-transport"
        data-test="relay-form-transport-section"
      >
        <template #icon>
          <span class="i-ph-sliders-horizontal"></span>
        </template>

        <div class="form-group">
          <div class="form-label-row">
            <label for="relay-bind-hosts" class="form-label form-label--required">{{ t('infra.relayForm.bindHostsLabel') }}</label>
            <InfoTip :label="t('infra.relayForm.bindHostsLabel')" :content="t('infra.relayForm.bindHostsTip')" />
          </div>
          <textarea
            id="relay-bind-hosts"
            v-model="form.bind_hosts_text"
            class="input textarea textarea--hosts"
            :class="{ 'input--error': errors.bind_hosts }"
            placeholder="0.0.0.0"
            rows="2"
            spellcheck="false"
            :aria-invalid="errors.bind_hosts ? 'true' : undefined"
            :aria-describedby="errors.bind_hosts ? 'relay-bind-hosts-error' : undefined"
          ></textarea>
          <FieldError v-if="errors.bind_hosts" id="relay-bind-hosts-error">{{ errors.bind_hosts }}</FieldError>
          <p v-else class="field-hint">{{ t('infra.relayForm.bindHostsHint') }}</p>
        </div>

        <div class="form-row">
          <div class="form-group">
            <div class="form-label-row">
              <label class="form-label">{{ t('infra.relayForm.transportLabel') }}</label>
              <InfoTip :label="t('infra.relayForm.transportLabel')" :content="t('infra.relayForm.transportTip')" />
            </div>
            <BaseSelect
              v-model="form.transport_mode"
              name="transport-mode"
              :aria-label="t('infra.relayForm.transportLabel')"
              class="relay-listener-form__select"
              :options="TRANSPORT_MODE_OPTIONS"
            />
          </div>

          <div v-if="form.transport_mode === 'tls_tcp'" class="form-group">
            <div class="form-label-row">
              <label class="form-label">{{ t('infra.relayForm.obfsLabel') }}</label>
              <InfoTip :label="t('infra.relayForm.obfsLabel')" :content="t('infra.relayForm.obfsTip')" />
            </div>
            <BaseSelect
              v-model="form.obfs_mode"
              name="obfs-mode"
              :aria-label="t('infra.relayForm.obfsLabel')"
              class="relay-listener-form__select"
              :options="OBFS_MODE_OPTIONS"
            />
          </div>

          <div v-else class="form-group">
            <label class="form-label">{{ t('infra.relayForm.quicFallbackLabel') }}</label>
            <label class="option-row option-row--compact" :class="{ 'option-row--active': form.allow_transport_fallback }">
              <input
                v-model="form.allow_transport_fallback"
                type="checkbox"
                class="toggle__input"
              >
              <span class="toggle__slider"></span>
              <span class="option-row__content">
                <span class="option-row__label">{{ t('infra.relayForm.quicFallbackToggle') }}</span>
              </span>
            </label>
          </div>
        </div>

        <label class="option-row option-row--acceleration" :class="{ 'option-row--active': form.relay_acceleration }">
          <input v-model="form.relay_acceleration" name="relay_acceleration" type="checkbox" class="toggle__input">
          <span class="toggle__slider"></span>
          <span class="option-row__content">
            <span class="option-row__label">{{ t('infra.relayForm.accelerationLabel') }}</span>
            <span class="option-row__desc">{{ t('infra.relayForm.accelerationDesc') }}</span>
          </span>
        </label>

        <BaseCallout v-if="isPkiManaged" tone="info" compact>
          {{ t('infra.relayForm.pkiManagedBanner') }}
        </BaseCallout>

        <div v-else class="form-row">
          <div class="form-group">
            <div class="form-label-row">
              <label class="form-label">{{ t('infra.relayForm.certSourceLabel') }}</label>
              <InfoTip :label="t('infra.relayForm.certSourceLabel')" :content="t('infra.relayForm.certSourceTip')" />
            </div>
            <BaseSelect
              v-model="form.certificate_source"
              name="certificate-source"
              :aria-label="t('infra.relayForm.certSourceLabel')"
              class="relay-listener-form__select"
              :options="CERTIFICATE_SOURCE_OPTIONS"
            />
          </div>

          <div class="form-group">
            <div class="form-label-row">
              <label class="form-label">{{ t('infra.relayForm.trustSourceLabel') }}</label>
              <InfoTip :label="t('infra.relayForm.trustSourceLabel')" :content="t('infra.relayForm.trustSourceTip')" />
            </div>
            <BaseSelect
              v-model="form.trust_mode_source"
              name="trust-mode-source"
              :aria-label="t('infra.relayForm.trustSourceLabel')"
              class="relay-listener-form__select"
              :options="TRUST_MODE_SOURCE_OPTIONS"
            />
          </div>
        </div>

        <div
          v-if="!isPkiManaged && form.certificate_source === 'existing_certificate'"
          class="form-group"
        >
          <label class="form-label" :class="{ 'form-label--required': form.enabled }">{{ t('infra.relayForm.boundCertLabel') }}</label>
          <BaseSelect
            id="relay-cert"
            v-model="certificateIdModel"
            name="certificate-id"
            :aria-label="t('infra.relayForm.boundCertLabel')"
            class="relay-listener-form__select"
            :invalid="Boolean(errors.certificate_id)"
            :aria-describedby="errors.certificate_id ? 'relay-cert-error' : undefined"
            :options="certificateOptions"
            @update:model-value="errors.certificate_id = ''; errors.submit = ''"
          />
          <FieldError v-if="errors.certificate_id" id="relay-cert-error">{{ errors.certificate_id }}</FieldError>
        </div>

        <div
          v-else-if="!isPkiManaged && form.certificate_source === 'auto_relay_ca' && form.trust_mode_source === 'auto'"
          class="path-chip"
        >
          <span class="path-chip__dot"></span>
          <span>{{ t('infra.relayForm.defaultPathBanner') }}</span>
        </div>
      </WorkbenchSection>

      <!-- Advanced: Custom TLS Pinning & Trusted CAs -->
      <WorkbenchSection
        v-if="!isPkiManaged"
        v-model="showAdvanced"
        :title="t('infra.relayForm.advancedToggle')"
        :summary="trustSectionSummary"
        :configured="form.trust_mode_source === 'custom'"
        :configured-text="form.trust_mode_source === 'custom' ? t('infra.relayForm.advancedCustomBadge') : ''"
        :has-error="Boolean(errors.trust_material)"
        :keep-mounted="false"
        section-id="relay-trust"
        data-test="relay-form-trust-section"
      >
        <template #icon>
          <span class="i-ph-shield-check"></span>
        </template>

        <div class="advanced-panel">
          <p class="field-hint advanced-panel__hint">
            {{ form.trust_mode_source === 'auto'
              ? t('infra.relayForm.advancedHintAuto')
              : t('infra.relayForm.advancedHintCustom') }}
          </p>

          <label
            class="option-row option-row--compact"
            :class="{
              'option-row--active': form.allow_self_signed,
              'option-row--disabled': form.trust_mode_source === 'auto'
            }"
          >
            <input
              v-model="form.allow_self_signed"
              type="checkbox"
              class="toggle__input"
              :disabled="form.trust_mode_source === 'auto'"
            >
            <span class="toggle__slider"></span>
            <span class="option-row__content">
              <span class="option-row__label">{{ t('infra.relayForm.allowSelfSignedLabel') }}</span>
              <span v-if="form.trust_mode_source === 'auto'" class="option-row__desc">{{ t('infra.relayForm.allowSelfSignedAutoDesc') }}</span>
            </span>
          </label>

          <div class="form-group">
            <label class="form-label">{{ t('infra.relayForm.tlsModeLabel') }}</label>
            <BaseSelect
              v-model="form.tls_mode"
              name="tls-mode"
              :aria-label="t('infra.relayForm.tlsModeLabel')"
              class="relay-listener-form__select"
              :disabled="form.trust_mode_source === 'auto'"
              :options="TLS_MODE_OPTIONS"
              @update:model-value="errors.trust_material = ''; errors.submit = ''"
            />
          </div>

          <div class="form-group">
            <label for="relay-pin-set" class="form-label">{{ t('infra.relayForm.pinSetLabel') }}</label>
            <textarea
              id="relay-pin-set"
              v-model="pinSetText"
              class="input textarea input--mono"
              :class="{ 'input--error': errors.trust_material }"
              placeholder="spki_sha256:abc123"
              :disabled="form.trust_mode_source === 'auto'"
              :aria-invalid="errors.trust_material ? 'true' : undefined"
              :aria-describedby="errors.trust_material ? 'relay-trust-material-error' : undefined"
              rows="3"
              spellcheck="false"
              @input="errors.trust_material = ''; errors.submit = ''"
            ></textarea>
          </div>

          <div class="form-group">
            <label class="form-label">{{ t('infra.relayForm.trustedCaLabel') }}</label>
            <div class="checkbox-list" :class="{ 'checkbox-list--disabled': form.trust_mode_source === 'auto' }">
              <p v-if="!certificates.length" class="checkbox-list__empty">{{ t('infra.relayForm.trustedCaEmpty') }}</p>
              <label
                v-for="cert in certificates"
                :key="`ca-${cert.id}`"
                class="checkbox-item"
              >
                <input
                  :checked="trustedCaSet.has(Number(cert.id))"
                  type="checkbox"
                  :disabled="form.trust_mode_source === 'auto'"
                  @change="toggleTrustedCa(cert.id)"
                >
                <span>#{{ cert.id }} {{ cert.domain }}</span>
              </label>
            </div>
          </div>
        </div>
      </WorkbenchSection>
    </div>

    <div class="relay-listener-form__footer">
      <FieldError v-if="errors.trust_material" id="relay-trust-material-error" block class="relay-listener-form__submit-error">
        {{ errors.trust_material }}
      </FieldError>
      <FieldError v-if="errors.submit" block class="relay-listener-form__submit-error">
        {{ errors.submit }}
      </FieldError>
      <BaseButton
        type="button"
        variant="secondary"
        :disabled="isLoading"
        @click="emit('cancel')"
      >
        {{ t('infra.common.cancel') }}
      </BaseButton>
      <BaseButton
        type="submit"
        variant="primary"
        class="relay-listener-form__submit"
        :disabled="isLoading"
        :aria-busy="isLoading ? 'true' : undefined"
      >
        <span v-if="isLoading" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? t('infra.relayForm.submitSave') : t('infra.relayForm.submitCreate') }}</span>
      </BaseButton>
    </div>
  </form>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useCreateRelayListener, useUpdateRelayListener } from '../hooks/useRelayListeners'
import { useCertificates } from '../hooks/useCertificates'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import BaseButton from './base/BaseButton.vue'
import BaseCallout from './base/BaseCallout.vue'
import BaseSelect from './base/BaseSelect.vue'
import FieldError from './base/FieldError.vue'
import InfoTip from './base/InfoTip.vue'
import WorkbenchSection from './base/WorkbenchSection.vue'
import {
  parsePublicEndpoint,
  buildPublicEndpoint,
  normalizeBindHosts,
  buildBindHostsText
} from './relay/endpointState.mjs'

const { t } = useI18n()

const TRANSPORT_MODE_OPTIONS = [
  { value: 'tls_tcp', label: 'TLS/TCP' },
  { value: 'quic', label: 'QUIC' }
]

const OBFS_MODE_OPTIONS = computed(() => [
  { value: 'off', label: t('infra.relayForm.obfsOff') },
  { value: 'early_window_v2', label: 'early_window_v2' }
])

const CERTIFICATE_SOURCE_OPTIONS = computed(() => [
  { value: 'auto_relay_ca', label: t('infra.relayForm.certSourceAuto') },
  { value: 'existing_certificate', label: t('infra.relayForm.certSourceExisting') }
])

const TRUST_MODE_SOURCE_OPTIONS = computed(() => [
  { value: 'auto', label: t('infra.relayForm.trustSourceAuto') },
  { value: 'custom', label: t('infra.relayForm.trustSourceCustom') }
])

const TLS_MODE_OPTIONS = computed(() => [
  { value: 'pin_and_ca', label: t('infra.relayForm.tlsModePinAndCa') },
  { value: 'pin_only', label: t('infra.relayForm.tlsModePinOnly') },
  { value: 'ca_only', label: t('infra.relayForm.tlsModeCaOnly') },
  { value: 'pin_or_ca', label: t('infra.relayForm.tlsModePinOrCa') }
])

const props = defineProps({
  initialData: { type: Object, default: null },
  agentId: { type: [String, Object], required: true }
})

const emit = defineEmits(['success', 'cancel', 'dirty-change'])

const createRelayListener = useCreateRelayListener(props.agentId)
const updateRelayListener = useUpdateRelayListener(props.agentId)
const { data: certificatesData } = useCertificates(props.agentId)

const formRef = ref(null)
const submitting = ref(false)
const certificates = computed(() => certificatesData.value ?? [])
const certificateOptions = computed(() => [
  { value: '', label: t('infra.relayForm.boundCertEmptyOption') },
  ...certificates.value.map((cert) => ({
    value: String(cert.id),
    label: `#${cert.id} ${cert.domain}`
  }))
])
const isEdit = computed(() => !!props.initialData?.id)
const isPkiManaged = computed(() => props.initialData?.tls_mode === 'pki_mtls')
const isLoading = computed(() => (
  submitting.value
  || createRelayListener.isPending?.value === true
  || updateRelayListener.isPending?.value === true
))
const publicEndpointLabel = computed(() => t('infra.relayForm.publicEndpointLabel'))
const publicEndpointPlaceholder = computed(() => 'relay.example.com:7443')
const publicEndpointHint = computed(() => t('infra.relayForm.publicEndpointHint'))

const form = ref(createDefaultForm())
const showTransportSection = ref(true)
const showAdvanced = ref(false)
const tagInput = ref('')
const pinSetText = ref('')
const trustedCaSet = ref(new Set())
const errors = ref(createEmptyErrors())

const transportSectionSummary = computed(() => {
  if (isPkiManaged.value) return t('infra.relayForm.transportDescPki')
  const transport = form.value.transport_mode === 'quic' ? 'QUIC' : 'TLS/TCP'
  const cert = CERTIFICATE_SOURCE_OPTIONS.value.find((o) => o.value === form.value.certificate_source)?.label || ''
  const trust = TRUST_MODE_SOURCE_OPTIONS.value.find((o) => o.value === form.value.trust_mode_source)?.label || ''
  return t('infra.relayForm.transportSummary', { transport, cert, trust })
})

const hasNonDefaultTransport = computed(() => (
  form.value.transport_mode !== 'tls_tcp'
  || form.value.obfs_mode !== 'off'
  || form.value.relay_acceleration === true
  || (!isPkiManaged.value && (form.value.certificate_source !== 'auto_relay_ca' || form.value.trust_mode_source !== 'auto'))
))

const trustSectionSummary = computed(() => {
  if (form.value.trust_mode_source !== 'custom') return t('infra.relayForm.advancedSummaryAuto')
  const tlsLabel = TLS_MODE_OPTIONS.value.find((o) => o.value === form.value.tls_mode)?.label || form.value.tls_mode
  return t('infra.relayForm.advancedSummaryCustom', { tlsMode: tlsLabel })
})

const certificateIdModel = computed({
  get() {
    return form.value.certificate_id == null ? '' : String(form.value.certificate_id)
  },
  set(value) {
    if (value === '' || value == null) {
      form.value.certificate_id = null
      return
    }
    const num = Number(value)
    form.value.certificate_id = Number.isInteger(num) ? num : null
  }
})

const { isDirty, markClean } = useDirtySnapshot(() => ({
  name: form.value.name,
  bind_hosts_text: form.value.bind_hosts_text,
  public_endpoint: form.value.public_endpoint,
  listen_port: form.value.listen_port === '' ? null : form.value.listen_port,
  transport_mode: form.value.transport_mode,
  relay_acceleration: form.value.relay_acceleration,
  allow_transport_fallback: form.value.allow_transport_fallback,
  obfs_mode: form.value.obfs_mode,
  enabled: form.value.enabled,
  certificate_id: form.value.certificate_id,
  certificate_source: form.value.certificate_source,
  trust_mode_source: form.value.trust_mode_source,
  tls_mode: form.value.tls_mode,
  allow_self_signed: form.value.allow_self_signed,
  tags: form.value.tags,
  pinSetText: pinSetText.value,
  trustedCaIds: [...trustedCaSet.value].sort((a, b) => a - b)
}))

watch(isDirty, (dirty) => {
  emit('dirty-change', dirty)
}, { immediate: true })

defineExpose({
  isDirty,
  markClean
})

function describeSubmitError(err) {
  const message = err?.response?.data?.message || err?.message || (typeof err === 'string' ? err : '')
  return String(message || '').trim() || t('infra.common.saveFailed')
}

async function focusFirstInvalidField() {
  if ((errors.value.bind_hosts || errors.value.certificate_id) && !showTransportSection.value) {
    showTransportSection.value = true
  }
  if (errors.value.trust_material && !showAdvanced.value) {
    showAdvanced.value = true
  }
  await nextTick()
  const field = formRef.value?.querySelector?.('[aria-invalid="true"]')
  if (!field) return
  if (typeof field.scrollIntoView === 'function') {
    field.scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
  field.focus?.({ preventScroll: true })
}

watch(
  () => props.initialData,
  (value) => {
    form.value = createFormState(value)
    showTransportSection.value = true
    showAdvanced.value = form.value.trust_mode_source === 'custom'
    tagInput.value = ''
    pinSetText.value = (form.value.pin_set || [])
      .map((item) => `${item.type}:${item.value}`)
      .join('\n')
    trustedCaSet.value = new Set((form.value.trusted_ca_certificate_ids || []).map((id) => Number(id)))
    resetErrors()
    markClean()
  },
  { immediate: true }
)

watch(
  certificates,
  (items) => {
    if (!items.length) return
    if (form.value.certificate_source === 'existing_certificate' && form.value.certificate_id == null) {
      const wasClean = !isDirty.value
      form.value.certificate_id = Number(items[0].id)
      if (wasClean) markClean()
    }
  },
  { immediate: true }
)

watch(
  () => form.value.certificate_source,
  (value, oldValue) => {
    if (value === 'auto_relay_ca') {
      form.value.certificate_id = null
      return
    }
    if (
      value === 'existing_certificate'
      && form.value.certificate_id == null
      && certificates.value.length
      && oldValue !== undefined
    ) {
      form.value.certificate_id = Number(certificates.value[0].id)
    }
  }
)

watch(
  () => form.value.trust_mode_source,
  (value, oldValue) => {
    if (value === 'auto') {
      form.value.tls_mode = 'pin_and_ca'
      form.value.allow_self_signed = true
      if (oldValue && oldValue !== 'auto') {
        pinSetText.value = ''
        trustedCaSet.value = new Set()
      }
      return
    }
    if (value === 'custom' && oldValue === 'auto') {
      showAdvanced.value = true
    }
  }
)

watch(
  () => form.value.transport_mode,
  (value) => {
    if (value === 'quic') {
      form.value.obfs_mode = 'off'
    } else {
      form.value.obfs_mode = normalizeObfsMode(form.value.obfs_mode, value)
      form.value.allow_transport_fallback = true
    }
  }
)

function createEmptyErrors() {
  return {
    name: '',
    bind_hosts: '',
    public_endpoint: '',
    listen_port: '',
    certificate_id: '',
    trust_material: '',
    submit: ''
  }
}

function createDefaultForm() {
  return {
    name: '',
    bind_hosts_text: '0.0.0.0',
    public_endpoint: '',
    listen_port: null,
    transport_mode: 'tls_tcp',
    relay_acceleration: false,
    allow_transport_fallback: true,
    obfs_mode: 'off',
    enabled: true,
    certificate_id: null,
    certificate_source: 'auto_relay_ca',
    trust_mode_source: 'auto',
    tls_mode: 'pin_and_ca',
    pin_set: [],
    trusted_ca_certificate_ids: [],
    allow_self_signed: true,
    tags: []
  }
}

function inferCertificateSource(initialData) {
  if (initialData?.certificate_source === 'auto_relay_ca' || initialData?.certificate_source === 'existing_certificate') {
    return initialData.certificate_source
  }
  return initialData ? 'existing_certificate' : 'auto_relay_ca'
}

function inferTrustModeSource(initialData) {
  if (initialData?.trust_mode_source === 'auto' || initialData?.trust_mode_source === 'custom') {
    return initialData.trust_mode_source
  }
  if (!initialData) return 'auto'
  return 'custom'
}

function normalizeTransportMode(value) {
  return value === 'quic' ? 'quic' : 'tls_tcp'
}

function normalizeObfsMode(value, transportMode) {
  if (transportMode !== 'tls_tcp') return 'off'
  return value === 'early_window_v2' ? 'early_window_v2' : 'off'
}

function normalizeListenPort(value) {
  if (value === '' || value == null) return null
  const port = Number(value)
  if (!Number.isInteger(port) || port <= 0) return null
  return port
}

function createFormState(initialData) {
  if (!initialData) return createDefaultForm()
  const transportMode = normalizeTransportMode(initialData.transport_mode)
  return {
    name: initialData.name || '',
    bind_hosts_text: buildBindHostsText(
      Array.isArray(initialData.bind_hosts) && initialData.bind_hosts.length
        ? initialData.bind_hosts
        : [initialData.listen_host || '0.0.0.0']
    ),
    public_endpoint: buildPublicEndpoint(initialData),
    listen_port: normalizeListenPort(initialData.listen_port),
    transport_mode: transportMode,
    relay_acceleration: initialData.relay_acceleration === true,
    allow_transport_fallback: initialData.allow_transport_fallback !== false,
    obfs_mode: normalizeObfsMode(initialData.obfs_mode, transportMode),
    enabled: initialData.enabled !== false,
    certificate_id: initialData.certificate_id == null ? null : Number(initialData.certificate_id),
    certificate_source: inferCertificateSource(initialData),
    trust_mode_source: inferTrustModeSource(initialData),
    tls_mode: initialData.tls_mode || 'pin_and_ca',
    pin_set: Array.isArray(initialData.pin_set)
      ? initialData.pin_set
        .map((item) => ({
          type: String(item?.type || '').trim(),
          value: String(item?.value || '').trim()
        }))
        .filter((item) => item.type && item.value)
      : [],
    trusted_ca_certificate_ids: Array.isArray(initialData.trusted_ca_certificate_ids)
      ? initialData.trusted_ca_certificate_ids.map((id) => Number(id)).filter((id) => Number.isInteger(id))
      : [],
    allow_self_signed: initialData.allow_self_signed === true,
    tags: Array.isArray(initialData.tags) ? [...initialData.tags] : []
  }
}

function resetErrors() {
  errors.value = createEmptyErrors()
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

function toggleTrustedCa(certId) {
  if (form.value.trust_mode_source === 'auto') return
  const value = Number(certId)
  const next = new Set(trustedCaSet.value)
  if (next.has(value)) next.delete(value)
  else next.add(value)
  trustedCaSet.value = next
}

function parsePinSetRows() {
  return pinSetText.value
    .split(/\r?\n/)
    .map((item) => item.trim())
    .filter(Boolean)
    .map((row) => {
      const separator = row.indexOf(':')
      if (separator === -1) {
        return { type: 'spki_sha256', value: row }
      }
      return {
        type: row.slice(0, separator).trim(),
        value: row.slice(separator + 1).trim()
      }
    })
    .filter((item) => item.type && item.value)
}

function validateCustomTrustMaterial(pinSet, trustedCaIds) {
  if (form.value.tls_mode === 'pin_only' && pinSet.length === 0) {
    return t('infra.relayForm.trustPinOnlyError')
  }
  if (form.value.tls_mode === 'ca_only' && trustedCaIds.length === 0) {
    return t('infra.relayForm.trustCaOnlyError')
  }
  if (form.value.tls_mode === 'pin_and_ca' && (pinSet.length === 0 || trustedCaIds.length === 0)) {
    return t('infra.relayForm.trustPinAndCaError')
  }
  if (form.value.tls_mode === 'pin_or_ca' && pinSet.length === 0 && trustedCaIds.length === 0) {
    return t('infra.relayForm.trustPinOrCaError')
  }
  return ''
}

function validate() {
  resetErrors()
  const publicEndpoint = parsePublicEndpoint(form.value.public_endpoint)
  const bindHosts = normalizeBindHosts(form.value.bind_hosts_text)
  const listenPort = normalizeListenPort(form.value.listen_port)

  if (!form.value.name.trim()) {
    errors.value.name = t('infra.relayForm.nameRequired')
  }
  if (!bindHosts.length) {
    errors.value.bind_hosts = t('infra.relayForm.bindHostsRequired')
  }
  if (!publicEndpoint.isValid) {
    errors.value.public_endpoint = t('infra.relayForm.publicEndpointInvalidError')
  } else if (publicEndpoint.publicHost && !isConcreteCertificateHost(publicEndpoint.publicHost)) {
    errors.value.public_endpoint = t('infra.relayForm.publicEndpointUnspecifiedError')
  } else if (!publicEndpoint.publicHost && !bindHosts.some(isConcreteCertificateHost)) {
    errors.value.public_endpoint = t('infra.relayForm.publicEndpointRequiredError')
  }
  if (listenPort == null || listenPort < 1 || listenPort > 65535) {
    errors.value.listen_port = t('infra.relayForm.listenPortRange')
  }
  if (!isPkiManaged.value && form.value.enabled && form.value.certificate_source === 'existing_certificate' && form.value.certificate_id == null) {
    errors.value.certificate_id = t('infra.relayForm.boundCertRequired')
  }
  const pinSet = parsePinSetRows()
  const trustedCaIds = [...trustedCaSet.value]
  if (!isPkiManaged.value && form.value.trust_mode_source === 'custom') {
    errors.value.trust_material = validateCustomTrustMaterial(pinSet, trustedCaIds)
  }

  return !errors.value.name
    && !errors.value.bind_hosts
    && !errors.value.public_endpoint
    && !errors.value.listen_port
    && !errors.value.certificate_id
    && !errors.value.trust_material
}

function isConcreteCertificateHost(value) {
  const host = String(value || '').trim().replace(/^\[|\]$/g, '')
  const ipv4 = parseIPv4CertificateHost(host)
  if (ipv4) return ipv4 !== '0.0.0.0'
  if (host.includes(':')) {
    try {
      const parsed = new URL(`http://[${host}]/`)
      return parsed.hostname !== '[::]'
    } catch {
      return false
    }
  }
  const dnsHost = host.toLowerCase().replace(/\.$/, '')
  if (!dnsHost || dnsHost.length > 253) return false
  return dnsHost.split('.').every((label) => (
    label.length > 0
    && label.length <= 63
    && /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/.test(label)
  ))
}

function parseIPv4CertificateHost(host) {
  const labels = host.split('.')
  if (labels.length !== 4 || labels.some((label) => !/^\d{1,3}$/.test(label))) return ''
  const octets = labels.map(Number)
  if (octets.some((octet) => octet > 255)) return ''
  return octets.join('.')
}

async function handleSubmit() {
  if (isLoading.value) return
  if (!validate()) {
    await focusFirstInvalidField()
    return
  }

  const publicEndpoint = parsePublicEndpoint(form.value.public_endpoint)
  const bindHosts = normalizeBindHosts(form.value.bind_hosts_text)
  const listenPort = normalizeListenPort(form.value.listen_port)
  const pinSet = form.value.trust_mode_source === 'auto' ? [] : parsePinSetRows()
  const trustedCaIds = form.value.trust_mode_source === 'auto'
    ? []
    : [...trustedCaSet.value].map((id) => Number(id))
  const payload = {
    name: form.value.name.trim(),
    listen_port: listenPort,
    transport_mode: form.value.transport_mode,
    relay_acceleration: form.value.relay_acceleration,
    allow_transport_fallback: form.value.transport_mode === 'quic'
      ? form.value.allow_transport_fallback === true
      : true,
    obfs_mode: form.value.transport_mode === 'tls_tcp'
      ? form.value.obfs_mode
      : 'off',
    enabled: form.value.enabled,
    tags: [...form.value.tags]
  }
  // PKI identity and trust are owned by the control plane, not this form.
  if (!isPkiManaged.value) {
    Object.assign(payload, {
      certificate_id: form.value.certificate_source === 'existing_certificate'
        ? (form.value.certificate_id == null ? null : Number(form.value.certificate_id))
        : null,
      certificate_source: form.value.certificate_source,
      trust_mode_source: form.value.trust_mode_source,
      tls_mode: form.value.trust_mode_source === 'auto' ? 'pin_and_ca' : form.value.tls_mode,
      pin_set: pinSet,
      trusted_ca_certificate_ids: trustedCaIds,
      allow_self_signed: form.value.trust_mode_source === 'auto' ? true : form.value.allow_self_signed
    })
  }
  payload.bind_hosts = bindHosts
  if (publicEndpoint.publicHost) {
    payload.public_host = publicEndpoint.publicHost
  }
  if (publicEndpoint.publicPort != null) {
    payload.public_port = publicEndpoint.publicPort
  }

  submitting.value = true
  try {
    if (isEdit.value) {
      await updateRelayListener.mutateAsync({ id: props.initialData.id, ...payload })
    } else {
      await createRelayListener.mutateAsync(payload)
    }
    markClean()
    emit('success')
  } catch (err) {
    // API failures are also toasted by useRelayListeners; keep the form open and show the reason inline.
    errors.value.submit = describeSubmitError(err)
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.relay-listener-form {
  display: flex;
  flex-direction: column;
  gap: 0;
  min-height: 0;
  flex: 1 1 auto;
  width: 100%;
  max-height: 100%;
  margin: -0.1rem 0 0;
}

.relay-listener-form__body {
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

.relay-listener-form__footer {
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

.relay-listener-form__submit-error {
  margin: 0;
  margin-right: auto;
  max-width: min(100%, 28rem);
}

.relay-listener-form__submit {
  min-width: 8.5rem;
}

.settings-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
}

.section-header {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}

.section-header--inline {
  flex-direction: row;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.5rem;
}

.section-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.3;
  letter-spacing: -0.01em;
}

.section-description {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.4;
}

.form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
}

.listen-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(8rem, 0.55fr);
  gap: var(--space-3);
  align-items: start;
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

.form-label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  line-height: 1.35;
}

.form-label--required::after {
  content: ' *';
  color: var(--color-danger);
}

.field-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  line-height: 1.45;
}

.input {
  width: 100%;
  min-width: 0;
  min-height: var(--control-height-md);
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  box-sizing: border-box;
  font-family: inherit;
  line-height: 1.35;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.input--mono {
  font-family: var(--font-mono);
}

.input::placeholder {
  color: var(--color-text-muted);
  opacity: 1;
}

.input:focus {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.input:disabled {
  opacity: 0.65;
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

.input--error {
  border-color: var(--color-danger);
}

.textarea {
  min-height: 4.5rem;
  resize: vertical;
  line-height: 1.45;
}

.textarea--hosts {
  min-height: 2.75rem;
  height: 2.75rem;
  resize: vertical;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.path-chip {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid color-mix(in srgb, var(--color-primary) 18%, var(--color-border-subtle));
  border-radius: var(--radius-md);
  background: var(--color-primary-50);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.path-chip__dot {
  width: 0.45rem;
  height: 0.45rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
  box-shadow: var(--shadow-dot-ring);
  flex-shrink: 0;
}

.option-row {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-height: var(--control-height-md);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.option-row--acceleration .option-row__content {
  display: grid;
  gap: 0.15rem;
}

.option-row--acceleration .option-row__desc {
  white-space: normal;
}

.option-row--acceleration .option-row__desc::before {
  content: none;
}

.option-row--compact {
  min-height: var(--control-height-md);
}

.option-row--active {
  border-color: color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-50) 55%, var(--color-bg-surface));
}

.option-row--disabled {
  opacity: 0.72;
  cursor: not-allowed;
}

.option-row__content {
  display: inline-flex;
  flex-direction: row;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.25rem 0.45rem;
  min-width: 0;
}

.option-row__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
}

.option-row__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.35;
}

.option-row__desc::before {
  content: '·';
  margin-right: 0.45rem;
  color: var(--color-text-tertiary);
}

.checkbox-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: var(--space-2);
  padding: var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  min-height: 2.75rem;
}

.checkbox-list--disabled {
  opacity: 0.7;
  background: var(--color-bg-subtle);
}

.checkbox-list__empty {
  margin: 0;
  grid-column: 1 / -1;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  padding: 0.25rem 0.15rem;
}

.checkbox-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
}

.toggle__input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.relay-listener-form__select {
  width: 100%;
}

.toggle__slider {
  position: relative;
  width: 40px;
  height: 22px;
  background: var(--color-border-strong);
  border-radius: var(--radius-full);
  flex-shrink: 0;
  transition: background var(--duration-fast) var(--ease-default);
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
  opacity: 0.7;
}

.advanced-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.advanced-panel__hint {
  margin-top: 0;
}

.tag-input {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
  max-width: 100%;
  overflow: hidden;
  min-height: var(--control-height-md);
}

.tag-input:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.tag-input__container {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  padding: 0.3rem 0.5rem;
  align-items: center;
  min-height: var(--control-height-md);
}

.tag-input__field {
  flex: 1;
  min-width: 72px;
  border: none;
  background: transparent;
  padding: 0.2rem;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
}

.tag-input__field::placeholder {
  color: var(--color-text-muted);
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
  color: var(--color-text-primary);
}

.tag__remove {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 0;
  border-radius: 50%;
  transition: all var(--duration-fast);
}

.tag__remove:hover {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

@media (max-width: 720px) {
  .form-row,
  .listen-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .textarea--hosts {
    height: auto;
    min-height: 3.5rem;
  }
}
</style>
