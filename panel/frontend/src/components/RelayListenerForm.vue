<template>
  <form ref="formRef" class="relay-listener-form resource-form" novalidate @submit.prevent="handleSubmit">
    <div class="relay-listener-form__body resource-form__body" :inert="isLoading">
      <div class="listen-grid">
        <div class="form-group">
          <label for="relay-name" class="form-label form-label--required">{{ t('infra.relayForm.nameLabel') }}</label>
          <input
            id="relay-name"
            v-model="form.name"
            class="input"
            :class="{ 'input--error': errors.name }"
            :placeholder="t('infra.relayForm.namePlaceholder')"
            autocomplete="off"
            aria-required="true"
            @input="errors.name = ''"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'relay-name-error' : undefined"
          >
          <FieldError v-if="errors.name" id="relay-name-error">{{ errors.name }}</FieldError>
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
            inputmode="numeric"
            aria-required="true"
            @input="errors.listen_port = ''"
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
        <div class="form-label-row">
          <label for="relay-endpoint" class="form-label" :class="{ 'form-label--required': !bindEndpoint }">{{ publicEndpointLabel }}</label>
          <InfoTip :label="publicEndpointLabel" :content="t('infra.relayForm.publicEndpointTip')" />
        </div>
        <input
          id="relay-endpoint"
          v-model="form.public_endpoint"
          class="input input--mono"
          :class="{ 'input--error': errors.public_endpoint }"
          :placeholder="bindEndpoint || 'relay.example.com:7443'"
          :aria-required="!bindEndpoint"
          autocapitalize="none"
          autocomplete="off"
          @input="errors.public_endpoint = ''"
          spellcheck="false"
          :aria-invalid="errors.public_endpoint ? 'true' : undefined"
          :aria-describedby="errors.public_endpoint ? 'relay-endpoint-error' : undefined"
        >
        <FieldError v-if="errors.public_endpoint" id="relay-endpoint-error">{{ errors.public_endpoint }}</FieldError>
        <button
          v-if="suggestedPort"
          type="button"
          class="relay-listener-form__use-port"
          @click="applyPort"
        >{{ t('infra.relayForm.usePublicPort', { port: suggestedPort }) }}</button>
        <p v-else-if="portMapping" class="field-hint">{{ portMapping }}</p>
      </div>

      <div class="form-group">
        <label for="relay-tags" class="form-label">{{ t('infra.relayForm.tagsLabel') }}</label>
        <BaseTagsInput
          id="relay-tags"
          :key="initialData?.id || 'new'"
          v-model="form.tags"
          :aria-label="t('infra.relayForm.tagsLabel')"
        />
      </div>

      <BaseSwitch v-model="form.enabled" :label="t('infra.relayForm.enableTitle')" />

      <WorkbenchSection
        v-model="showTransportSection"
        :title="t('infra.relayForm.transportTitle')"
        :summary="showTransportSection ? '' : transportSectionSummary"
        :has-error="Boolean(errors.bind_hosts)"
        section-id="relay-transport"
        data-test="relay-form-transport-section"
      >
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
            aria-required="true"
            @input="errors.bind_hosts = ''; errors.public_endpoint = ''"
            spellcheck="false"
            :aria-invalid="errors.bind_hosts ? 'true' : undefined"
            :aria-describedby="errors.bind_hosts ? 'relay-bind-hosts-error' : undefined"
          ></textarea>
          <FieldError v-if="errors.bind_hosts" id="relay-bind-hosts-error">{{ errors.bind_hosts }}</FieldError>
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
              :options="OBFS_MODE_OPTIONS"
            />
          </div>

          <div v-else class="form-group">
            <span class="form-label">{{ t('infra.relayForm.quicFallbackLabel') }}</span>
            <BaseSwitch
              v-model="form.allow_transport_fallback"
              :label="t('infra.relayForm.quicFallbackToggle')"
              class="relay-listener-form__fallback"
            />
          </div>
        </div>

        <BaseSwitch
          id="relay-acceleration"
          v-model="form.relay_acceleration"
          :label="t('infra.relayForm.accelerationLabel')"
          :description="t('infra.relayForm.accelerationDesc')"
        />
      </WorkbenchSection>

      <p v-if="isPkiManaged" class="field-hint">{{ t('infra.relayForm.pkiManagedBanner') }}</p>
      <WorkbenchSection
        v-else
        v-model="showAdvanced"
        :title="t('infra.relayForm.advancedToggle')"
        :summary="showAdvanced ? '' : trustSectionSummary"
        :has-error="Boolean(errors.certificate_id || errors.trust_material)"
        section-id="relay-trust"
        data-test="relay-form-trust-section"
      >
        <div class="form-row">
          <div class="form-group">
            <div class="form-label-row">
              <label class="form-label">{{ t('infra.relayForm.certSourceLabel') }}</label>
              <InfoTip :label="t('infra.relayForm.certSourceLabel')" :content="t('infra.relayForm.certSourceTip')" />
            </div>
            <BaseSelect
              v-model="form.certificate_source"
              name="certificate-source"
              :aria-label="t('infra.relayForm.certSourceLabel')"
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
              :options="TRUST_MODE_SOURCE_OPTIONS"
            />
          </div>
        </div>

        <div v-if="showAdvanced && form.certificate_source === 'existing_certificate'" class="form-group">
          <label for="relay-cert" class="form-label" :class="{ 'form-label--required': form.enabled }">{{ t('infra.relayForm.boundCertLabel') }}</label>
          <CertificatePicker
            id="relay-cert"
            v-model="certificateIdModel"
            :agent-id="String(agentId)"
            :aria-label="t('infra.relayForm.boundCertLabel')"
            :placeholder="t('infra.relayForm.boundCertEmptyOption')"
            :invalid="Boolean(errors.certificate_id)"
            :aria-describedby="errors.certificate_id ? 'relay-cert-error' : undefined"
            @update:model-value="errors.certificate_id = ''"
          />
          <FieldError v-if="errors.certificate_id" id="relay-cert-error">{{ errors.certificate_id }}</FieldError>
        </div>

        <div v-if="showAdvanced && form.trust_mode_source === 'custom'" class="advanced-panel">
          <div class="form-group">
            <label for="relay-tls-mode" class="form-label">{{ t('infra.relayForm.tlsModeLabel') }}</label>
            <BaseSelect
              id="relay-tls-mode"
              v-model="form.tls_mode"
              name="tls-mode"
              :aria-label="t('infra.relayForm.tlsModeLabel')"
              :options="TLS_MODE_OPTIONS"
            />
          </div>

          <div v-if="usesPins" class="form-group">
            <label for="relay-pin-set" class="form-label">{{ t('infra.relayForm.pinSetLabel') }}</label>
            <textarea
              id="relay-pin-set"
              v-model="pinSetText"
              class="input textarea input--mono"
              :class="{ 'input--error': pinError }"
              placeholder="spki_sha256:…"
              :aria-invalid="pinError ? 'true' : undefined"
              :aria-describedby="pinError ? 'relay-trust-material-error' : undefined"
              rows="3"
              spellcheck="false"
              autocomplete="off"
            ></textarea>
          </div>
          <div v-if="usesCa" class="form-group">
            <label for="relay-trusted-ca" class="form-label">{{ t('infra.relayForm.trustedCaLabel') }}</label>
            <CertificatePicker
              id="relay-trusted-ca"
              v-model="trustedCaIds"
              multiple
              :placeholder="t('infra.relayForm.chooseCa')"
              :agent-id="String(agentId)"
              :aria-label="t('infra.relayForm.trustedCaLabel')"
              :invalid="Boolean(errors.trust_material && !pinError)"
              :aria-describedby="errors.trust_material ? 'relay-trust-material-error' : undefined"
            />
          </div>
          <FieldError v-if="errors.trust_material" id="relay-trust-material-error">{{ errors.trust_material }}</FieldError>
          <BaseSwitch v-model="form.allow_self_signed" :label="t('infra.relayForm.allowSelfSignedLabel')" />
        </div>
      </WorkbenchSection>
    </div>

    <div class="relay-listener-form__footer resource-form__footer">
      <FieldError v-if="errors.submit" block class="relay-listener-form__submit-error resource-form__submit-error">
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
        class="relay-listener-form__submit resource-form__submit"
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
import CertificatePicker from './pickers/CertificatePicker.vue'
import { focusInvalidField } from './common/focusInvalidField'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import BaseButton from './base/BaseButton.vue'
import BaseSwitch from './base/BaseSwitch.vue'
import BaseTagsInput from './base/BaseTagsInput.vue'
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

const emit = defineEmits(['success', 'cancel', 'dirty-change', 'saving-change'])

const createRelayListener = useCreateRelayListener(props.agentId)
const updateRelayListener = useUpdateRelayListener(props.agentId)

const formRef = ref(null)
const submitting = ref(false)
const isEdit = computed(() => !!props.initialData?.id)
const isPkiManaged = computed(() => props.initialData?.tls_mode === 'pki_mtls')
const isLoading = computed(() => (
  submitting.value
  || createRelayListener.isPending?.value === true
  || updateRelayListener.isPending?.value === true
))
const publicEndpointLabel = computed(() => t('infra.relayForm.publicEndpointLabel'))
const form = ref(createDefaultForm())
const showTransportSection = ref(false)
const showAdvanced = ref(false)
const pinSetText = ref('')
const trustedCaIds = ref([])
const errors = ref(createEmptyErrors())
const usesPins = computed(() => form.value.tls_mode !== 'ca_only')
const usesCa = computed(() => form.value.tls_mode !== 'pin_only')
const pinError = computed(() => Boolean(errors.value.trust_material && usesPins.value && (
  !parsePinSetRows().length || errors.value.trust_material === t('infra.relayForm.pinFormatError')
)))

const bindEndpoint = computed(() => normalizeBindHosts(form.value.bind_hosts_text).find(isConcreteCertificateHost) || '')
const publicEndpoint = computed(() => parsePublicEndpoint(form.value.public_endpoint))
const suggestedPort = computed(() => !form.value.listen_port && isConcreteCertificateHost(publicEndpoint.value.publicHost)
  ? publicEndpoint.value.publicPort
  : null)
const portMapping = computed(() => {
  const local = normalizeListenPort(form.value.listen_port)
  const external = publicEndpoint.value.publicPort
  return local && external && external !== local
    ? t('infra.relayForm.portMapping', { local, external })
    : ''
})

function applyPort() {
  form.value.listen_port = suggestedPort.value
  errors.value.listen_port = ''
  formRef.value?.querySelector('#relay-port')?.focus()
}

const transportSectionSummary = computed(() => {
  const transport = form.value.transport_mode === 'quic' ? 'QUIC' : 'TLS/TCP'
  const hosts = normalizeBindHosts(form.value.bind_hosts_text)
  return [
    transport,
    hosts.length > 1 ? t('infra.relayForm.bindCount', { count: hosts.length }) : hosts[0],
    form.value.transport_mode === 'tls_tcp' && form.value.obfs_mode !== 'off' && t('infra.relay.obfsLabel'),
    form.value.relay_acceleration && t('infra.relayForm.accelerationLabel')
  ].filter(Boolean).join(' · ')
})

const trustSectionSummary = computed(() => {
  const cert = form.value.certificate_source === 'auto_relay_ca'
    ? t('infra.relayForm.certSourceAuto')
    : form.value.certificate_id
      ? t('infra.relay.certChipLabel', { id: form.value.certificate_id })
      : t('infra.relay.certMissingLabel')
  const trust = form.value.trust_mode_source === 'auto'
    ? t('infra.relay.trustAutoLabel')
    : TLS_MODE_OPTIONS.value.find(o => o.value === form.value.tls_mode)?.label
  return [cert, trust].filter(Boolean).join(' · ')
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
  trustedCaIds: [...trustedCaIds.value].map(Number).sort((a, b) => a - b)
}))

watch(isDirty, (dirty) => {
  emit('dirty-change', dirty)
}, { immediate: true })

watch(isLoading, (saving) => emit('saving-change', saving))
watch([form, pinSetText, trustedCaIds], () => { errors.value.submit = '' }, { deep: true })
watch([pinSetText, trustedCaIds, () => form.value.tls_mode, () => form.value.trust_mode_source], () => {
  errors.value.trust_material = ''
})
watch([() => form.value.enabled, () => form.value.certificate_source], () => {
  errors.value.certificate_id = ''
})

defineExpose({
  isDirty,
  markClean
})

function describeSubmitError(err) {
  const message = err?.response?.data?.message || err?.message || (typeof err === 'string' ? err : '')
  return String(message || '').trim() || t('infra.common.saveFailed')
}

async function focusFirstInvalidField() {
  if (errors.value.bind_hosts) {
    showTransportSection.value = true
  }
  if (errors.value.trust_material || errors.value.certificate_id) {
    showAdvanced.value = true
  }
  await focusInvalidField(formRef.value)
}

watch(
  () => props.initialData,
  (value) => {
    form.value = createFormState(value)
    showTransportSection.value = false
    showAdvanced.value = !isPkiManaged.value && (
      form.value.trust_mode_source === 'custom' || form.value.certificate_source === 'existing_certificate'
    )
    pinSetText.value = (form.value.pin_set || [])
      .map((item) => `${item.type}:${item.value}`)
      .join('\n')
    trustedCaIds.value = (form.value.trusted_ca_certificate_ids || []).map(String)
    resetErrors()
    markClean()
  },
  { immediate: true }
)

watch(
  [showTransportSection, showAdvanced],
  async ([network, trust], [prevNetwork, prevTrust]) => {
    const section = network && !prevNetwork ? 'relay-transport' : trust && !prevTrust ? 'relay-trust' : ''
    if (!section) return
    await nextTick()
    if (Object.values(errors.value).some(Boolean)) return
    formRef.value?.querySelector(`[data-section-id="${section}"]`)?.scrollIntoView?.({ block: 'nearest' })
  }
)

watch(
  () => form.value.trust_mode_source,
  (value, previous) => {
    if (value === 'custom' && previous === 'auto' && !isPkiManaged.value) {
      showAdvanced.value = true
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
}

function validateCustomTrustMaterial(pinSet, trustedCaIds) {
  if (usesPins.value && pinSet.some(item => !item.type || !item.value)) {
    return t('infra.relayForm.pinFormatError')
  }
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
  if (!isPkiManaged.value && form.value.trust_mode_source === 'custom') {
    errors.value.trust_material = validateCustomTrustMaterial(pinSet, trustedCaIds.value)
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
  const pinSet = form.value.trust_mode_source === 'auto' || !usesPins.value ? [] : parsePinSetRows()
  const caIds = form.value.trust_mode_source === 'auto' || !usesCa.value ? [] : trustedCaIds.value.map(Number)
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
      trusted_ca_certificate_ids: caIds,
      allow_self_signed: form.value.trust_mode_source === 'auto' ? true : form.value.allow_self_signed
    })
  }
  payload.bind_hosts = bindHosts
  // For updates, absent public_* fields keep the old address on the control plane.
  if (publicEndpoint.publicHost || isEdit.value || bindEndpoint.value !== bindHosts[0]) {
    payload.public_host = publicEndpoint.publicHost || bindEndpoint.value
  }
  if (publicEndpoint.publicPort != null || isEdit.value) {
    payload.public_port = publicEndpoint.publicPort ?? listenPort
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

<style scoped src="./common/resource-form.css"></style>

<style scoped>
.listen-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(7rem, 28%);
  gap: var(--space-3);
  align-items: start;
}

.relay-listener-form :deep(.form-label-row .info-tip__trigger) {
  opacity: 0.36;
}

.relay-listener-form :deep(.form-label-row:hover .info-tip__trigger),
.relay-listener-form :deep(.form-label-row .info-tip__trigger:hover),
.relay-listener-form :deep(.form-label-row .info-tip__trigger:focus-visible),
.relay-listener-form :deep(.form-label-row .info-tip__trigger--open) {
  opacity: 1;
}

.relay-listener-form__fallback {
  min-height: var(--control-height-md);
  align-items: center;
}

.relay-listener-form__use-port {
  align-self: start;
  background: transparent;
  color: var(--color-primary);
  border: 0;
  padding: var(--space-1) 0;
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.relay-listener-form__use-port:hover { text-decoration: underline; }

@media (max-width: 370px) {
  .listen-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
