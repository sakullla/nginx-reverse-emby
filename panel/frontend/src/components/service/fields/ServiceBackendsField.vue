<template>
  <div class="svc-field-stack" data-testid="service-backends-field">
    <template v-if="draft.kind === 'web'">
      <ServiceField
        v-if="showModeSwitch"
        :label="t('serviceFields.backends.modeLabel')"
      >
        <BaseSegmented
          v-model="draft.web_backend_mode"
          :options="webModeOptions"
          :aria-label="t('serviceFields.backends.modeLabel')"
          data-testid="web-backend-mode"
        />
      </ServiceField>

      <ServiceField
        v-if="showList && draft.web_backend_mode !== 'plugin_provider'"
        v-slot="{ id, describedBy }"
        :label="simple ? t('serviceWizard.guide.appAddress') : t('serviceFields.backends.titleWeb')"
        :description="t('serviceFields.backends.descWeb')"
        :error="backendsError"
        :learn-more-href="SERVICE_DOC_LINKS.web"
        required
      >
        <div class="svc-list-rows">
          <div
            v-for="(backend, index) in draft.web_backends"
            :key="`web-backend-${index}`"
            class="svc-list-row"
          >
            <span v-if="draft.web_backends.length > 1" class="svc-list-row__idx" aria-hidden="true">#{{ index + 1 }}</span>
            <BaseInput
              :id="index === 0 ? id : ''"
              v-model="backend.url"
              :aria-describedby="describedBy"
              class="svc-list-row__grow"
              input-type="url"
              mono
              :placeholder="placeholder || t('serviceFields.backends.urlPlaceholder')"
              :aria-label="simple ? t('serviceWizard.guide.appAddress') : t('serviceFields.backends.titleWeb')"
              :invalid="Boolean(fieldError(`backends[${index}].url`) || backendsError)"
              :data-testid="`web-backend-url-${index}`"
              @blur="handleWebBackendBlur(index)"
            />
            <div v-if="allowMultiple && draft.web_backends.length > 1" class="svc-list-row__actions">
              <BaseIconButton
                v-if="index > 0"
                size="sm"
                :title="t('serviceFields.common.moveUp')"
                :aria-label="t('serviceFields.common.moveUp')"
                @click="moveWebBackend(index, -1)"
              >
                <span class="i-ph-arrow-up" aria-hidden="true"></span>
              </BaseIconButton>
              <BaseIconButton
                v-if="index < draft.web_backends.length - 1"
                size="sm"
                :title="t('serviceFields.common.moveDown')"
                :aria-label="t('serviceFields.common.moveDown')"
                @click="moveWebBackend(index, 1)"
              >
                <span class="i-ph-arrow-down" aria-hidden="true"></span>
              </BaseIconButton>
              <BaseIconButton
                size="sm"
                tone="danger"
                :title="t('serviceFields.common.remove')"
                :aria-label="t('serviceFields.common.remove')"
                @click="removeWebBackend(index)"
              >
                <span class="i-ph-trash" aria-hidden="true"></span>
              </BaseIconButton>
            </div>
            <FieldError v-if="fieldError(`backends[${index}].url`)" class="svc-span-all">{{ fieldError(`backends[${index}].url`) }}</FieldError>
          </div>

          <div v-if="allowMultiple" class="svc-list-footer">
            <BaseButton variant="secondary" size="sm" data-testid="add-web-backend" @click="addWebBackend">
              + {{ t('serviceFields.backends.addBackend') }}
            </BaseButton>
          </div>
        </div>
      </ServiceField>

      <div v-else-if="showList" class="svc-plugin-provider" data-testid="web-plugin-provider-fields">
        <p v-if="providersLoading" class="svc-provider-hint" data-testid="plugin-provider-loading">
          {{ t('serviceFields.backends.pluginLoading') }}
        </p>

        <BaseCallout
          v-else-if="providersError"
          tone="warning"
          compact
          data-testid="plugin-provider-error"
        >
          {{ t('serviceFields.backends.pluginLoadError') }}
        </BaseCallout>

        <template v-if="showVisualPicker">
          <ServiceField
            :label="t('serviceFields.backends.pluginSelectLabel')"
            :error="backendsError"
            required
          >
            <BaseSelect
              :model-value="selectedProviderKey"
              :options="providerSelectOptions"
              :placeholder="t('serviceFields.backends.pluginSelectPlaceholder')"
              :aria-label="t('serviceFields.backends.pluginSelectLabel')"
              class="svc-select-fill"
              name="plugin-provider-select"
              data-testid="plugin-provider-select"
              @update:model-value="handleProviderSelect"
            />
          </ServiceField>

          <div class="svc-provider-actions">
            <button
              type="button"
              class="svc-provider-toggle"
              data-testid="plugin-provider-manual-toggle"
              @click="manualMode = true"
            >
              {{ t('serviceFields.backends.pluginManualToggle') }}
            </button>
          </div>
        </template>

        <template v-else>
          <p
            v-if="!providersLoading && !providersError && pluginProviders.length === 0"
            class="svc-provider-hint"
            data-testid="plugin-provider-empty"
          >
            {{ t('serviceFields.backends.pluginEmpty') }}
          </p>

          <div class="svc-grid-2">
            <ServiceField
              :label="t('serviceFields.backends.pluginInstanceLabel')"
              :error="backendsError"
              required
            >
              <BaseInput
                v-model="draft.plugin_provider.instance_id"
                mono
                :placeholder="t('serviceFields.backends.pluginInstancePlaceholder')"
                data-testid="plugin-provider-instance-id"
              />
            </ServiceField>
            <ServiceField :label="t('serviceFields.backends.pluginProviderIdLabel')" required>
              <BaseInput
                v-model="draft.plugin_provider.provider_id"
                mono
                :placeholder="t('serviceFields.backends.pluginProviderIdPlaceholder')"
                data-testid="plugin-provider-id"
              />
            </ServiceField>
          </div>

          <div v-if="pluginProviders.length > 0" class="svc-provider-actions">
            <button
              type="button"
              class="svc-provider-toggle"
              data-testid="plugin-provider-picker-toggle"
              @click="manualMode = false"
            >
              {{ t('serviceFields.backends.pluginPickerToggle') }}
            </button>
          </div>
        </template>

        <p
          v-if="publishedPortCount > 0"
          class="svc-provider-hint"
          data-testid="plugin-provider-published-note"
        >
          {{ t('serviceFields.backends.pluginPublishedPortNote', { count: publishedPortCount }) }}
        </p>
      </div>
    </template>

    <template v-else-if="showList">
      <ServiceField
        v-slot="{ id, describedBy }"
        :label="simple ? t('serviceWizard.guide.appPort') : t('serviceFields.backends.titlePort')"
        :description="t('serviceFields.backends.descPort')"
        :error="backendsError"
        :learn-more-href="SERVICE_DOC_LINKS.port"
        required
      >
        <div class="svc-list-rows">
          <div
            v-for="(backend, index) in draft.port_backends"
            :key="`port-backend-${index}`"
            class="svc-port-backend-row"
            :class="{ 'svc-port-backend-row--indexed': draft.port_backends.length > 1 }"
          >
            <span v-if="draft.port_backends.length > 1" class="svc-list-row__idx" aria-hidden="true">#{{ index + 1 }}</span>
            <BaseInput
              :id="index === 0 ? id : ''"
              v-model="backend.host"
              :aria-describedby="describedBy"
              :aria-label="t('serviceWizard.guide.host')"
              class="svc-port-backend-row__host"
              mono
              :placeholder="t('serviceFields.backends.hostPlaceholder')"
              :invalid="Boolean(fieldError(`backends[${index}].host`) || backendsError)"
              :data-testid="`port-backend-host-${index}`"
              @paste="handlePortHostPaste(index, $event)"
              @blur="handlePortHostBlur(index)"
            />
            <BaseInput
              v-model="backend.port"
              :aria-label="t('serviceWizard.guide.port')"
              class="svc-port-backend-row__port"
              input-type="number"
              inputmode="numeric"
              mono
              :placeholder="t('serviceFields.backends.portPlaceholder')"
              :invalid="Boolean(fieldError(`backends[${index}].port`) || backendsError)"
              :data-testid="`port-backend-port-${index}`"
            />
            <div v-if="allowMultiple && draft.port_backends.length > 1" class="svc-list-row__actions">
              <BaseIconButton
                v-if="index > 0"
                size="sm"
                :title="t('serviceFields.common.moveUp')"
                :aria-label="t('serviceFields.common.moveUp')"
                @click="movePortBackend(index, -1)"
              >
                <span class="i-ph-arrow-up" aria-hidden="true"></span>
              </BaseIconButton>
              <BaseIconButton
                v-if="index < draft.port_backends.length - 1"
                size="sm"
                :title="t('serviceFields.common.moveDown')"
                :aria-label="t('serviceFields.common.moveDown')"
                @click="movePortBackend(index, 1)"
              >
                <span class="i-ph-arrow-down" aria-hidden="true"></span>
              </BaseIconButton>
              <BaseIconButton
                size="sm"
                tone="danger"
                :title="t('serviceFields.common.remove')"
                :aria-label="t('serviceFields.common.remove')"
                @click="removePortBackend(index)"
              >
                <span class="i-ph-trash" aria-hidden="true"></span>
              </BaseIconButton>
            </div>
            <FieldError v-if="fieldError(`backends[${index}].host`) || fieldError(`backends[${index}].port`)" class="svc-span-all">
              {{ fieldError(`backends[${index}].host`) || fieldError(`backends[${index}].port`) }}
            </FieldError>
          </div>

          <div v-if="allowMultiple" class="svc-list-footer">
            <BaseButton variant="secondary" size="sm" data-testid="add-port-backend" @click="addPortBackend">
              + {{ t('serviceFields.backends.addBackend') }}
            </BaseButton>
          </div>
        </div>
      </ServiceField>
    </template>

    <p
      v-if="showAddressHint && addressHint"
      class="svc-docker-hint"
      :data-testid="hasLoopbackBackend ? 'backend-docker-loopback-hint' : undefined"
      aria-live="polite"
    >
      <span :data-testid="dialNode ? 'workbench-local-address' : undefined">{{ addressHint }}</span>
    </p>

    <ServiceField
      v-if="showLoadBalancing"
      v-slot="{ id, describedBy }"
      :label="t('serviceFields.backends.lbLabel')"
      :description="t('serviceFields.backends.lbDesc')"
    >
      <BaseSelect
        :id="id"
        v-model="draft.load_balancing_strategy"
        :aria-describedby="describedBy"
        :options="lbOptions"
        :aria-label="t('serviceFields.backends.lbLabel')"
        name="load-balancing-strategy"
        data-testid="load-balancing-select"
      />
    </ServiceField>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseCallout, BaseIconButton, BaseInput, BaseSegmented, BaseSelect, FieldError } from '../../base'
import ServiceField from './ServiceField.vue'
import { isLocalAddress, isLoopbackHost } from './serviceFormModel'
import { fetchHTTPBackendProviders } from '../../../api'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  entryAgentId: { type: String, default: '' },
  dialNode: { type: String, default: '' },
  simple: { type: Boolean, default: false },
  placeholder: { type: String, default: '' },
  allowMultiple: { type: Boolean, default: true },
  // The loopback / private address note; off for saved, unchanged addresses.
  showAddressHint: { type: Boolean, default: true },
  showModeSwitch: { type: Boolean, default: false },
  showLoadBalancing: { type: Boolean, default: false },
  // false renders only the mode switch / load balancing (the list lives elsewhere).
  showList: { type: Boolean, default: true }
})

const { t } = useI18n()

const rawProviders = ref([])
const providersLoading = ref(false)
const providersError = ref(false)
const manualMode = ref(false)
let loadSeq = 0

function fieldError(key) {
  return props.errors?.[key] || ''
}

const backendsError = computed(() => fieldError('backends'))

function extractUrlHost(raw) {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return ''
  try {
    const withScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed) ? trimmed : `http://${trimmed}`
    return new URL(withScheme).hostname
  } catch {
    return ''
  }
}

const backendHosts = computed(() => {
  if (!props.showList) return []
  if (props.draft.kind === 'web') {
    if (props.draft.web_backend_mode === 'plugin_provider') return []
    return (props.draft.web_backends || []).map(item => extractUrlHost(item?.url))
  }
  return (props.draft.port_backends || []).map(item => String(item?.host || '').trim())
})

const hasLoopbackBackend = computed(() => backendHosts.value.some(isLoopbackHost))

const addressHint = computed(() => {
  const node = props.dialNode
  if (hasLoopbackBackend.value) {
    return node
      ? t('serviceWizard.guide.loopbackTarget', { node })
      : t('serviceWizard.backendStep.dockerLoopbackHint')
  }
  return node && backendHosts.value.some(isLocalAddress)
    ? t('serviceWizard.guide.localTarget', { node })
    : ''
})

const resolvedAgentId = computed(() => (
  String(props.entryAgentId || props.draft?.entry_agent_id || '').trim()
))

const pluginProviders = computed(() => (
  (rawProviders.value || []).filter((item) => (
    item && (item.kind === 'plugin_provider' || (!item.kind && item.provider_id))
  ))
))

const publishedPortCount = computed(() => (
  (rawProviders.value || []).filter((item) => item && item.kind === 'published_port').length
))

function providerKey(instanceId, providerId) {
  const iid = String(instanceId || '').trim()
  const pid = String(providerId || '').trim()
  if (!iid && !pid) return ''
  return `${iid}::${pid}`
}

const selectedProviderKey = computed(() => (
  providerKey(props.draft?.plugin_provider?.instance_id, props.draft?.plugin_provider?.provider_id)
))

const providerSelectOptions = computed(() => {
  const options = pluginProviders.value.map((item) => {
    const iid = String(item.instance_id || item.plugin_id || '').trim()
    const pid = String(item.provider_id || 'default').trim()
    const title = String(item.display_name || '').trim()
    const label = title ? `${title} (${iid} / ${pid})` : `${iid} / ${pid}`
    return {
      value: providerKey(iid, pid),
      label
    }
  })
  const currentKey = selectedProviderKey.value
  if (currentKey && !options.some((opt) => opt.value === currentKey)) {
    const iid = String(props.draft?.plugin_provider?.instance_id || '').trim()
    const pid = String(props.draft?.plugin_provider?.provider_id || '').trim()
    options.unshift({
      value: currentKey,
      label: `${iid || '—'} / ${pid || '—'}`
    })
  }
  return options
})

const showVisualPicker = computed(() => (
  !manualMode.value && !providersError.value && pluginProviders.value.length > 0
))

function handleProviderSelect(value) {
  const raw = String(value || '')
  if (!raw) {
    props.draft.plugin_provider.instance_id = ''
    props.draft.plugin_provider.provider_id = ''
    return
  }
  const sepIdx = raw.indexOf('::')
  if (sepIdx >= 0) {
    props.draft.plugin_provider.instance_id = raw.slice(0, sepIdx)
    props.draft.plugin_provider.provider_id = raw.slice(sepIdx + 2)
  }
}

async function loadProviders() {
  if (!props.showList || props.draft?.kind !== 'web' || props.draft?.web_backend_mode !== 'plugin_provider') {
    return
  }
  const agentId = resolvedAgentId.value
  if (!agentId) {
    rawProviders.value = []
    providersError.value = false
    providersLoading.value = false
    return
  }
  const seq = ++loadSeq
  providersLoading.value = true
  providersError.value = false
  try {
    const list = await fetchHTTPBackendProviders(agentId)
    if (seq !== loadSeq) return
    rawProviders.value = Array.isArray(list) ? list : []
  } catch {
    if (seq !== loadSeq) return
    rawProviders.value = []
    providersError.value = true
  } finally {
    if (seq === loadSeq) providersLoading.value = false
  }
}

watch(
  () => [props.showList, props.draft?.kind, props.draft?.web_backend_mode, resolvedAgentId.value],
  ([showList, kind, mode]) => {
    if (showList && kind === 'web' && mode === 'plugin_provider') {
      loadProviders()
    }
  },
  { immediate: true }
)

const webModeOptions = computed(() => [
  { value: 'url', label: t('serviceFields.backends.modeUrl') },
  { value: 'plugin_provider', label: t('serviceFields.backends.modePluginProvider') }
])

const lbOptions = computed(() => [
  { value: 'adaptive', label: t('serviceFields.backends.lbAdaptive') },
  { value: 'round_robin', label: t('serviceFields.backends.lbRoundRobin') },
  { value: 'random', label: t('serviceFields.backends.lbRandom') }
])

const SCHEME_WORDS = /^(https?|ftp|ws|wss|mailto|tcp|udp)$/i

function normalizeWebBackendUrl(raw) {
  const trimmed = String(raw ?? '').trim()
  if (!trimmed || /\s/.test(trimmed)) return trimmed
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed)) return trimmed

  const ipv6WithPort = /^\[([0-9a-fA-F:]+)\]:(\d{1,5})(\/.*)?$/.exec(trimmed)
  if (ipv6WithPort) {
    const port = Number(ipv6WithPort[2])
    if (Number.isInteger(port) && port >= 1 && port <= 65535) {
      return `http://${trimmed}`
    }
  }

  const hostWithPort = /^([a-zA-Z0-9.-]+):(\d{1,5})(\/.*)?$/.exec(trimmed)
  if (hostWithPort && !SCHEME_WORDS.test(hostWithPort[1])) {
    const port = Number(hostWithPort[2])
    if (Number.isInteger(port) && port >= 1 && port <= 65535) {
      return `http://${trimmed}`
    }
  }

  return trimmed
}

function handleWebBackendBlur(index) {
  const backend = props.draft.web_backends?.[index]
  if (!backend) return
  const next = normalizeWebBackendUrl(backend.url)
  if (next !== backend.url) {
    backend.url = next
  }
}

function parseHostPort(raw) {
  const trimmed = String(raw ?? '').trim()
  if (!trimmed || /\s/.test(trimmed)) return null
  const ipv6 = /^\[([0-9a-fA-F:]+)\]:(\d{1,5})$/.exec(trimmed)
  if (ipv6) {
    const port = Number(ipv6[2])
    if (Number.isInteger(port) && port >= 1 && port <= 65535) {
      return { host: ipv6[1], port: String(port) }
    }
    return null
  }
  const standard = /^([^:\s/]+):(\d{1,5})$/.exec(trimmed)
  if (standard && !SCHEME_WORDS.test(standard[1])) {
    const port = Number(standard[2])
    if (Number.isInteger(port) && port >= 1 && port <= 65535) {
      return { host: standard[1], port: String(port) }
    }
  }
  return null
}

function handlePortHostPaste(index, event) {
  const backend = props.draft.port_backends?.[index]
  if (!backend) return
  const pasted = event?.clipboardData?.getData?.('text') ?? ''
  const parsed = parseHostPort(pasted)
  if (!parsed) return
  const input = event?.target
  const hasExisting = Boolean(input && typeof input.value === 'string' && input.value.trim())
  const replacesAll = !hasExisting || (
    typeof input.selectionStart === 'number' &&
    typeof input.selectionEnd === 'number' &&
    input.selectionStart === 0 &&
    input.selectionEnd === input.value.length
  )
  if (!replacesAll) return
  event.preventDefault()
  backend.host = parsed.host
  backend.port = parsed.port
}

function handlePortHostBlur(index) {
  const backend = props.draft.port_backends?.[index]
  if (!backend) return
  const parsed = parseHostPort(backend.host)
  if (parsed) {
    backend.host = parsed.host
    backend.port = parsed.port
    return
  }
  const trimmed = String(backend.host ?? '').trim()
  if (trimmed !== backend.host) {
    backend.host = trimmed
  }
}

function addWebBackend() {
  props.draft.web_backends.push({ url: '' })
}

function removeWebBackend(index) {
  if (props.draft.web_backends.length <= 1) return
  props.draft.web_backends.splice(index, 1)
}

function moveWebBackend(index, delta) {
  const next = index + delta
  if (next < 0 || next >= props.draft.web_backends.length) return
  const [item] = props.draft.web_backends.splice(index, 1)
  props.draft.web_backends.splice(next, 0, item)
}

function addPortBackend() {
  props.draft.port_backends.push({ host: '', port: '' })
}

function removePortBackend(index) {
  if (props.draft.port_backends.length <= 1) return
  props.draft.port_backends.splice(index, 1)
}

function movePortBackend(index, delta) {
  const next = index + delta
  if (next < 0 || next >= props.draft.port_backends.length) return
  const [item] = props.draft.port_backends.splice(index, 1)
  props.draft.port_backends.splice(next, 0, item)
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-list-rows {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.svc-list-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-list-row__idx {
  flex-shrink: 0;
  min-width: 1.5rem;
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.svc-list-row__grow {
  flex: 1 1 14rem;
  min-width: 0;
}

.svc-list-row__actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.svc-plugin-provider {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.svc-select-fill {
  display: flex;
  width: 100%;
  max-width: 100%;
  min-width: 0;
}

.svc-provider-hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.45;
}

.svc-provider-actions {
  display: flex;
  justify-content: flex-start;
}

.svc-provider-toggle {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.svc-provider-toggle:hover {
  text-decoration: underline;
}

.svc-port-backend-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(6rem, 28%, 8rem);
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-port-backend-row--indexed {
  grid-template-columns: auto minmax(0, 1fr) minmax(5.5rem, 8rem) auto;
}

.svc-span-all {
  grid-column: 1 / -1;
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-list-footer {
  display: flex;
  justify-content: flex-start;
}

.svc-docker-hint {
  margin: calc(-1 * var(--space-2)) 0 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.45;
  overflow-wrap: anywhere;
}

@media (max-width: 640px) {
  .svc-list-row__grow :deep(input) {
    padding-inline: var(--space-2);
  }

  .svc-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-port-backend-row--indexed {
    grid-template-columns: auto minmax(0, 1fr) 6rem;
  }

  .svc-port-backend-row__port :deep(input) {
    padding-inline: var(--space-2);
  }

  .svc-port-backend-row--indexed .svc-list-row__actions {
    grid-column: 2 / -1;
    justify-self: end;
  }
}
</style>
