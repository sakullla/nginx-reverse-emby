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
          <label for="relay-port" class="form-label form-label--required">{{ t('infra.relayForm.listenPortLabel') }}</label>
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
            :aria-describedby="errors.listen_port ? 'relay-port-hint relay-port-error' : 'relay-port-hint'"
          >
          <FieldError v-if="errors.listen_port" id="relay-port-error">{{ errors.listen_port }}</FieldError>
          <FieldHint id="relay-port-hint" :text="t('infra.relayForm.listenPortTip')" :show="Boolean(errors.listen_port)" />
        </div>
      </div>

      <div class="form-group">
        <label for="relay-endpoint" class="form-label" :class="{ 'form-label--required': !bindEndpoint }">{{ publicEndpointLabel }}</label>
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
          :aria-describedby="errors.public_endpoint ? 'relay-endpoint-hint relay-endpoint-error' : 'relay-endpoint-hint'"
        >
        <FieldError v-if="errors.public_endpoint" id="relay-endpoint-error">{{ errors.public_endpoint }}</FieldError>
        <FieldHint id="relay-endpoint-hint" :text="t('infra.relayForm.publicEndpointTip')" :show="Boolean(errors.public_endpoint)" />
        <button
          v-if="suggestedEndpoint"
          type="button"
          data-testid="relay-use-endpoint"
          class="relay-listener-form__use-port"
          @click="useHostFromUrl"
        >{{ t('infra.relayForm.useEndpoint', { endpoint: suggestedEndpoint }) }}</button>
        <button
          v-else-if="suggestedPort"
          type="button"
          class="relay-listener-form__use-port"
          @click="applyPort"
        >{{ t('infra.relayForm.usePublicPort', { port: suggestedPort }) }}</button>
      </div>

      <RelayPathPreview
        v-if="previewEndpoint && bindHosts.length"
        :endpoint="previewEndpoint"
        :bind-hosts="bindHosts"
        :port="form.listen_port"
        :mapping="portMapping"
        :transport="form.transport_mode"
        :allow-fallback="form.allow_transport_fallback"
        :enabled="form.enabled"
      />

      <BaseSwitch
        v-if="startedDisabled"
        v-model="form.enabled"
        :label="t('infra.relayForm.enableTitle')"
        data-test="relay-enabled"
      />

      <WorkbenchSection
        v-model="showAdvanced"
        :title="t('infra.certForm.advancedSectionTitle')"
        :summary="showAdvanced ? '' : advancedSummary"
        :has-error="Boolean(errors.bind_hosts || errors.certificate_id || errors.trust_material)"
        section-id="relay-advanced"
        data-test="relay-form-advanced"
      >
        <template #icon><span class="i-ph-sliders-horizontal" aria-hidden="true"></span></template>
        <div class="form-group">
          <label for="relay-bind-hosts" class="form-label form-label--required">{{ t('infra.relayForm.bindHostsLabel') }}</label>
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
            :aria-describedby="errors.bind_hosts ? 'relay-bind-hosts-hint relay-bind-hosts-error' : 'relay-bind-hosts-hint'"
          ></textarea>
          <FieldError v-if="errors.bind_hosts" id="relay-bind-hosts-error">{{ errors.bind_hosts }}</FieldError>
          <FieldHint id="relay-bind-hosts-hint" :text="t('infra.relayForm.bindHostsTip')" :show="Boolean(errors.bind_hosts)" />
          <p v-if="overlap" class="relay-listener-form__overlap" role="status" data-testid="relay-bind-overlap">
            {{ t('infra.relayForm.overlap', overlap) }}
            <button class="relay-listener-form__use-port" type="button" @click="removeRedundantHost">
              {{ t('infra.relayForm.removeRedundant', { host: overlap.host }) }}
            </button>
          </p>
        </div>

        <div class="form-row">
          <div class="form-group">
            <label for="relay-transport-mode" class="form-label">{{ t('infra.relayForm.transportLabel') }}</label>
            <BaseSelect
              v-model="form.transport_mode"
              id="relay-transport-mode"
              name="transport-mode"
              aria-describedby="relay-transport-mode-hint"
              :aria-label="t('infra.relayForm.transportLabel')"
              :options="TRANSPORT_MODE_OPTIONS"
            />
            <FieldHint id="relay-transport-mode-hint" :text="t('infra.relayForm.transportTip')" />
          </div>

          <div v-if="form.transport_mode === 'tls_tcp'" class="form-group">
            <label for="relay-obfs-mode" class="form-label">{{ t('infra.relayForm.obfsLabel') }}</label>
            <BaseSelect
              v-model="form.obfs_mode"
              id="relay-obfs-mode"
              name="obfs-mode"
              aria-describedby="relay-obfs-mode-hint"
              :aria-label="t('infra.relayForm.obfsLabel')"
              :options="OBFS_MODE_OPTIONS"
            />
            <FieldHint id="relay-obfs-mode-hint" :text="t('infra.relayForm.obfsTip')" />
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
          :hint="t('infra.relayForm.accelerationDesc')"
        />

        <p v-if="isPkiManaged" class="field-hint">{{ t('infra.relayForm.pkiManagedBanner') }}</p>
        <div v-else class="form-row" data-test="relay-form-trust">
          <div class="form-group">
            <label for="relay-certificate-source" class="form-label">{{ t('infra.relayForm.certSourceLabel') }}</label>
            <BaseSelect
              v-model="form.certificate_source"
              id="relay-certificate-source"
              name="certificate-source"
              aria-describedby="relay-certificate-source-hint"
              :aria-label="t('infra.relayForm.certSourceLabel')"
              :options="CERTIFICATE_SOURCE_OPTIONS"
            />
            <FieldHint id="relay-certificate-source-hint" :text="t('infra.relayForm.certSourceTip')" />
          </div>

          <div class="form-group">
            <label for="relay-trust-source" class="form-label">{{ t('infra.relayForm.trustSourceLabel') }}</label>
            <BaseSelect
              v-model="form.trust_mode_source"
              id="relay-trust-source"
              name="trust-mode-source"
              aria-describedby="relay-trust-source-hint"
              :aria-label="t('infra.relayForm.trustSourceLabel')"
              :options="TRUST_MODE_SOURCE_OPTIONS"
            />
            <FieldHint id="relay-trust-source-hint" :text="t('infra.relayForm.trustSourceTip')" />
          </div>
        </div>

        <div v-if="showAdvanced && !isPkiManaged && form.certificate_source === 'existing_certificate'" class="form-group">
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

        <div v-if="showAdvanced && !isPkiManaged && form.trust_mode_source === 'custom'" class="advanced-panel">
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

        <div class="form-group">
          <label for="relay-tags" class="form-label">{{ t('infra.relayForm.tagsLabel') }}</label>
          <BaseTagsInput
            id="relay-tags"
            :key="initialData?.id || 'new'"
            v-model="form.tags"
            :aria-label="t('infra.relayForm.tagsLabel')"
          />
        </div>

        <BaseSwitch
          v-if="!startedDisabled"
          v-model="form.enabled"
          :label="t('infra.relayForm.enableTitle')"
          data-test="relay-enabled"
        />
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
        :disabled="isLoading || isManagedListener(initialData)"
        :aria-busy="isLoading ? 'true' : undefined"
      >
        <span v-if="isLoading" class="spinner spinner--sm" aria-hidden="true"></span>
        <span>{{ isEdit ? t('infra.relayForm.submitSave') : t('infra.relayForm.submitCreate') }}</span>
      </BaseButton>
    </div>
    <ResourceImpactDialog
      v-if="reviewOpen"
      show
      kind="relay"
      :require-unused="disabling"
      :items="[initialData]"
      :message="t(disabling ? 'infra.impact.disable' : 'infra.impact.replace')"
      :confirm-text="t(disabling ? 'infra.impact.confirmDisable' : 'infra.impact.confirmReplace')"
      @cancel="reviewOpen = false"
      @confirm="handleSubmit(true)"
    >
      <strong v-if="!disabling">{{ t('infra.impact.after') }} · {{ form.public_endpoint || bindEndpoint }} · {{ form.transport_mode }}</strong>
    </ResourceImpactDialog>
  </form>
</template>

<script setup>
import ResourceImpactDialog from './certs/ResourceImpactDialog.vue'
import { isManagedListener } from './relay/serviceReferences'
import { computed, nextTick, ref, watch } from 'vue'
import { useCreateRelayListener, useUpdateRelayListener } from '../hooks/useRelayListeners'
import RelayPathPreview from './relay/RelayPathPreview.vue'
import CertificatePicker from './pickers/CertificatePicker.vue'
import { focusInvalidField } from './common/focusInvalidField'
import { useDirtySnapshot } from '../composables/useUnsavedGuard'
import { useI18n } from '../i18n'
import BaseButton from './base/BaseButton.vue'
import BaseSwitch from './base/BaseSwitch.vue'
import BaseTagsInput from './base/BaseTagsInput.vue'
import BaseSelect from './base/BaseSelect.vue'
import FieldError from './base/FieldError.vue'
import FieldHint from './base/FieldHint.vue'
import WorkbenchSection from './base/WorkbenchSection.vue'
import {
  parsePublicEndpoint,
  buildPublicEndpoint,
  isConcreteCertificateHost,
  redundantBindHost,
  suggestPublicEndpoint,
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
const reviewOpen = ref(false)
const disabling = computed(() => isEdit.value && props.initialData.enabled !== false && !form.value.enabled)
const isEdit = computed(() => !!props.initialData?.id)
// A listener that is off when the form opens shows its switch up front.
const startedDisabled = computed(() => isEdit.value && props.initialData.enabled === false)
const isPkiManaged = computed(() => props.initialData?.tls_mode === 'pki_mtls')
const isLoading = computed(() => (
  submitting.value
  || createRelayListener.isPending?.value === true
  || updateRelayListener.isPending?.value === true
))
const publicEndpointLabel = computed(() => t('infra.relayForm.publicEndpointLabel'))
const form = ref(createDefaultForm())
const showAdvanced = ref(false)
const pinSetText = ref('')
const trustedCaIds = ref([])
const errors = ref(createEmptyErrors())
const usesPins = computed(() => form.value.tls_mode !== 'ca_only')
const usesCa = computed(() => form.value.tls_mode !== 'pin_only')
const pinError = computed(() => Boolean(errors.value.trust_material && usesPins.value && (
  !parsePinSetRows().length || errors.value.trust_material === t('infra.relayForm.pinFormatError')
)))

const bindHosts = computed(() => normalizeBindHosts(form.value.bind_hosts_text))
const overlap = computed(() => redundantBindHost(bindHosts.value))
const bindEndpoint = computed(() => bindHosts.value.find(isConcreteCertificateHost) || '')
const suggestedEndpoint = computed(() => suggestPublicEndpoint(form.value.public_endpoint))
const publicEndpoint = computed(() => parsePublicEndpoint(form.value.public_endpoint))
const suggestedPort = computed(() => !form.value.listen_port && isConcreteCertificateHost(publicEndpoint.value.publicHost)
  ? publicEndpoint.value.publicPort
  : null)
const previewEndpoint = computed(() => {
  const { publicHost, publicPort, isValid } = publicEndpoint.value
  const local = normalizeListenPort(form.value.listen_port)
  const host = publicHost || bindEndpoint.value
  if (!local || !isValid || !isConcreteCertificateHost(host)) return ''
  return buildPublicEndpoint({ public_host: host, public_port: publicPort ?? local })
})
const portMapping = computed(() => {
  const local = normalizeListenPort(form.value.listen_port)
  const external = publicEndpoint.value.publicPort
  return local && external && external !== local
    ? t('infra.relayForm.portMapping', { local, external })
    : ''
})

function useHostFromUrl() {
  form.value.public_endpoint = suggestedEndpoint.value
  errors.value.public_endpoint = ''
  formRef.value?.querySelector('#relay-endpoint')?.focus()
}

function removeRedundantHost() {
  if (!overlap.value) return
  const { host } = overlap.value
  // Preserve the dialled address if it was derived from this bind.
  if (!form.value.public_endpoint.trim() && bindEndpoint.value === host) {
    form.value.public_endpoint = host
    errors.value.public_endpoint = ''
  }
  form.value.bind_hosts_text = buildBindHostsText(bindHosts.value.filter(value => value !== host))
  errors.value.bind_hosts = ''
  formRef.value?.querySelector('#relay-bind-hosts')?.focus()
}

function applyPort() {
  form.value.listen_port = suggestedPort.value
  errors.value.listen_port = ''
  formRef.value?.querySelector('#relay-port')?.focus()
}

// Only what differs from the defaults; an empty summary means "nothing special".
const advancedSummary = computed(() => {
  const { transport_mode, obfs_mode, relay_acceleration, enabled, tags } = form.value
  const hosts = normalizeBindHosts(form.value.bind_hosts_text)
  return [
    !enabled && !startedDisabled.value && t('infra.common.disabled'),
    transport_mode === 'quic' && 'QUIC',
    hosts.length > 1 ? t('infra.relayForm.bindCount', { count: hosts.length }) : hosts[0] !== '0.0.0.0' && hosts[0],
    transport_mode === 'tls_tcp' && obfs_mode !== 'off' && t('infra.relay.obfsLabel'),
    relay_acceleration && t('infra.relayForm.accelerationLabel'),
    ...(isPkiManaged.value ? [] : trustSummary.value),
    ...tags.map((tag) => `#${tag}`)
  ].filter(Boolean).join(' · ')
})

const trustSummary = computed(() => [
  form.value.certificate_source === 'existing_certificate' && (form.value.certificate_id
    ? t('infra.relay.certChipLabel', { id: form.value.certificate_id })
    : t('infra.relay.certMissingLabel')),
  form.value.trust_mode_source === 'custom' && TLS_MODE_OPTIONS.value.find(o => o.value === form.value.tls_mode)?.label
])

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

const connectionFields = () => ({
  bind_hosts_text: form.value.bind_hosts_text,
  public_endpoint: form.value.public_endpoint,
  listen_port: form.value.listen_port === '' ? null : form.value.listen_port,
  transport_mode: form.value.transport_mode,
  relay_acceleration: form.value.relay_acceleration,
  allow_transport_fallback: form.value.allow_transport_fallback,
  obfs_mode: form.value.obfs_mode,
  certificate_id: form.value.certificate_id,
  certificate_source: form.value.certificate_source,
  trust_mode_source: form.value.trust_mode_source,
  tls_mode: form.value.tls_mode,
  allow_self_signed: form.value.allow_self_signed,
  pinSetText: pinSetText.value,
  trustedCaIds: [...trustedCaIds.value].map(Number).sort((a, b) => a - b)
})
const connection = useDirtySnapshot(connectionFields)
const { isDirty, markClean } = useDirtySnapshot(() => ({
  ...connectionFields(),
  name: form.value.name,
  enabled: form.value.enabled,
  tags: form.value.tags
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
  if (errors.value.bind_hosts || errors.value.trust_material || errors.value.certificate_id) {
    showAdvanced.value = true
  }
  await focusInvalidField(formRef.value)
}

watch(
  () => props.initialData,
  (value) => {
    reviewOpen.value = false
    form.value = createFormState(value)
    showAdvanced.value = false
    pinSetText.value = (form.value.pin_set || [])
      .map((item) => `${item.type}:${item.value}`)
      .join('\n')
    trustedCaIds.value = (form.value.trusted_ca_certificate_ids || []).map(String)
    resetErrors()
    connection.markClean()
    markClean()
  },
  { immediate: true }
)

watch(showAdvanced, async (open) => {
  if (!open) return
  await nextTick()
  if (Object.values(errors.value).some(Boolean)) return
  formRef.value?.querySelector('[data-section-id="relay-advanced"]')?.scrollIntoView?.({ block: 'nearest' })
})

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
  if (!Number.isInteger(port) || port <= 0 || port > 65535) return null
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

async function handleSubmit(reviewed = false) {
  if (isLoading.value || isManagedListener(props.initialData) || (reviewed === true && !reviewOpen.value)) return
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

  if (isEdit.value && reviewed !== true && (disabling.value || connection.isDirty.value)) {
    reviewOpen.value = true
    return
  }
  reviewOpen.value = false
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

/* Advanced fields line up with the ones above; the form body leaves room for
   their focus rings. */
.relay-listener-form :deep(.workbench-section) { overflow: visible; }
.relay-listener-form :deep(.workbench-section__content) { padding-inline: 0; }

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
  min-height: 2rem;
  text-align: start;
  overflow-wrap: anywhere;
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.relay-listener-form__use-port:hover { text-decoration: underline; }
.relay-listener-form__overlap {
  margin: 0;
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-sm);
  background: var(--color-warning-subtle);
  color: var(--color-warning-text);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}
.relay-listener-form__overlap button { display: block; font-weight: var(--font-medium); }

@media (max-width: 370px) {
  .listen-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
