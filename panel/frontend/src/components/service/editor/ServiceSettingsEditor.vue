<template>
  <div
    class="svc-editor"
    :class="{ 'svc-editor--edit': isEdit, 'svc-editor--embedded': !isEdit }"
    data-testid="service-settings-editor"
  >
    <BaseCallout v-if="submitError" tone="danger" live data-testid="editor-submit-error">
      {{ submitError }}
    </BaseCallout>

    <div class="svc-editor__layout">
      <!-- Desktop anchor navigation (edit mode) -->
      <nav
        v-if="isEdit"
        class="svc-editor__nav"
        :aria-label="t('serviceFields.editor.navAria')"
        data-testid="editor-anchor-nav"
      >
        <button
          v-for="item in navItems"
          :key="item.id"
          type="button"
          class="svc-editor__nav-item"
          :class="{
            'svc-editor__nav-item--active': activeNav === item.id,
            'svc-editor__nav-item--advanced': item.advanced
          }"
          :aria-current="activeNav === item.id ? 'true' : undefined"
          :data-testid="`editor-nav-${item.id}`"
          @click="jumpToSection(item.id)"
        >
          <span class="svc-editor__nav-label">{{ item.title }}</span>
          <span
            v-if="item.hasError"
            class="svc-editor__nav-dot svc-editor__nav-dot--error"
            :title="t('serviceFields.editor.navHasError')"
            aria-hidden="true"
          />
          <span
            v-else-if="item.customized"
            class="svc-editor__nav-dot"
            :title="configuredLabel(item.customized)"
            aria-hidden="true"
          />
          <span v-if="item.customized" class="visually-hidden">{{ configuredLabel(item.customized) }}</span>
        </button>
      </nav>

      <div class="svc-editor__content">
        <!-- Mobile section picker (edit mode) -->
        <div v-if="isEdit" class="svc-editor__picker">
          <BaseSelect
            :model-value="activeNav"
            :options="navOptions"
            :aria-label="t('serviceFields.editor.sectionPickerLabel')"
            size="sm"
            name="editor-section-picker"
            data-testid="editor-section-select"
            @update:model-value="jumpToSection"
          />
        </div>

        <!-- COMMON (edit mode): identity, nodes, address and backends -->
        <SectionCard
          v-if="isEdit"
          :title="t('serviceFields.editor.sections.basics.title')"
          heading-tag="h3"
          class="svc-editor__common"
          data-test="editor-section-basics"
          data-editor-section="basics"
        >
          <div class="svc-editor__group" data-testid="editor-basic-identity">
            <h4 class="svc-editor__group-title">{{ t('serviceFields.editor.basicTitle') }}</h4>
            <div class="svc-editor__identity-grid">
              <BaseField
                :label="t('serviceFields.editor.nameLabel')"
                :error="mergedErrors.name"
                optional
              >
                <BaseInput
                  v-model="activeDraft.name"
                  :placeholder="t('serviceFields.editor.namePlaceholder')"
                  data-testid="editor-service-name-input"
                />
              </BaseField>

              <BaseField
                :label="t('serviceFields.editor.entryNodeLabel')"
                :error="mergedErrors.entry_agent_id"
                required
              >
                <BaseSelect
                  v-if="hasAgentsList"
                  v-model="activeDraft.entry_agent_id"
                  :options="entryAgentOptions"
                  :aria-label="t('serviceFields.editor.entryNodeLabel')"
                  :invalid="Boolean(mergedErrors.entry_agent_id)"
                  name="editor-entry-agent"
                  data-testid="editor-entry-agent-select"
                />
                <BaseInput
                  v-else
                  v-model="activeDraft.entry_agent_id"
                  mono
                  :invalid="Boolean(mergedErrors.entry_agent_id)"
                  data-testid="editor-entry-agent-input"
                />
              </BaseField>

              <BaseField
                :label="t('serviceFields.editor.serviceNodeLabel')"
                :error="mergedErrors.service_agent_id"
                optional
              >
                <BaseSelect
                  v-if="hasAgentsList"
                  v-model="activeDraft.service_agent_id"
                  :options="serviceAgentOptions"
                  :aria-label="t('serviceFields.editor.serviceNodeLabel')"
                  :invalid="Boolean(mergedErrors.service_agent_id)"
                  name="editor-service-agent"
                  data-testid="editor-service-agent-select"
                />
                <BaseInput
                  v-else
                  v-model="activeDraft.service_agent_id"
                  mono
                  :placeholder="t('serviceFields.editor.serviceNodeSameAsEntry')"
                  :invalid="Boolean(mergedErrors.service_agent_id)"
                  data-testid="editor-service-agent-input"
                />
              </BaseField>
            </div>
            <p class="svc-editor__hint">{{ t('serviceFields.editor.basicDesc') }}</p>
          </div>

          <div class="svc-editor__group" data-testid="editor-basic-access">
            <h4 class="svc-editor__group-title">{{ t('serviceFields.editor.accessTitle') }}</h4>
            <template v-if="activeDraft.kind === 'web'">
              <ServiceWebEntryField
                :draft="activeDraft"
                :errors="mergedErrors"
                :show-frontend-url="true"
                :show-https-options="true"
                :show-redirect="true"
                :show-http3="false"
              />
              <ServiceBackendsField
                :draft="activeDraft"
                :errors="mergedErrors"
                :allow-multiple="true"
                :show-mode-switch="true"
                :show-load-balancing="true"
              />
            </template>
            <template v-else>
              <ServicePortEntryField
                :draft="activeDraft"
                :errors="mergedErrors"
                :is-edit="true"
              />
              <ServiceBackendsField
                v-if="activeDraft.listen_mode !== 'proxy'"
                :draft="activeDraft"
                :errors="mergedErrors"
                :allow-multiple="true"
                :show-load-balancing="true"
              />
            </template>
          </div>
        </SectionCard>

        <!-- ADVANCED: collapsed by default, customized sections are marked -->
        <section class="svc-editor__advanced" :aria-labelledby="advancedHeadingId">
          <div v-if="isEdit" class="svc-editor__advanced-head">
            <h3 :id="advancedHeadingId" class="svc-editor__advanced-title">{{ t('serviceFields.editor.advancedTitle') }}</h3>
            <p class="svc-editor__hint">{{ t('serviceFields.editor.advancedDesc') }}</p>
          </div>
          <span v-else :id="advancedHeadingId" class="visually-hidden">{{ t('serviceFields.editor.advancedTitle') }}</span>

          <div class="svc-editor__sections">
            <!-- WEB SERVICE ADVANCED GROUPS -->
            <template v-if="activeDraft.kind === 'web'">
              <WorkbenchSection
                section-id="access-security"
                data-test="editor-section-access-security"
                data-editor-section="access-security"
                :model-value="Boolean(openSections['access-security'])"
                :title="t('serviceFields.editor.sections.accessSecurity.title')"
                :summary="sectionSummary('accessSecurity', t('serviceFields.editor.sections.accessSecurity.desc'))"
                :configured="customizations.accessSecurity > 0"
                :configured-text="configuredLabel(customizations.accessSecurity)"
                :has-error="sectionHasError('access-security')"
                :default-open="false"
                @update:model-value="(val) => { openSections['access-security'] = val }"
              >
                <ServiceBasicAuthField :draft="activeDraft" :errors="mergedErrors" />
                <div class="svc-divider" />
                <ServiceSecurityHeadersField :draft="activeDraft" :errors="mergedErrors" />
                <div class="svc-divider" />
                <ServiceUpstreamField
                  :draft="activeDraft"
                  :errors="mergedErrors"
                  :show-proxy-behavior="false"
                  :show-trusted-proxies="true"
                  :show-tls-and-timeouts="false"
                />
                <div class="svc-divider" />
                <ServicePolicyLoggingField
                  :draft="activeDraft"
                  :errors="mergedErrors"
                  :show-policy="true"
                  :show-access-log="false"
                  :show-tags="false"
                  :show-legacy-unmapped="false"
                />
              </WorkbenchSection>

              <WorkbenchSection
                section-id="headers-cors"
                data-test="editor-section-headers-cors"
                data-editor-section="headers-cors"
                :model-value="Boolean(openSections['headers-cors'])"
                :title="t('serviceFields.editor.sections.headersCors.title')"
                :summary="sectionSummary('headersCors', t('serviceFields.editor.sections.headersCors.desc'))"
                :configured="customizations.headersCors > 0"
                :configured-text="configuredLabel(customizations.headersCors)"
                :has-error="sectionHasError('headers-cors')"
                :default-open="false"
                @update:model-value="(val) => { openSections['headers-cors'] = val }"
              >
                <ServiceHeadersField :draft="activeDraft" :errors="mergedErrors" />
                <div class="svc-divider" />
                <ServiceCorsField :draft="activeDraft" :errors="mergedErrors" />
              </WorkbenchSection>

              <WorkbenchSection
                section-id="protocol-perf"
                data-test="editor-section-protocol-perf"
                data-editor-section="protocol-perf"
                :model-value="Boolean(openSections['protocol-perf'])"
                :title="t('serviceFields.editor.sections.protocolPerf.title')"
                :summary="sectionSummary('protocolPerf', t('serviceFields.editor.sections.protocolPerf.desc'))"
                :configured="customizations.protocolPerf > 0"
                :configured-text="configuredLabel(customizations.protocolPerf)"
                :has-error="sectionHasError('protocol-perf')"
                :default-open="false"
                @update:model-value="(val) => { openSections['protocol-perf'] = val }"
              >
                <template v-if="activeDraft.frontend_protocol === 'https://'">
                  <ServiceWebEntryField
                    :draft="activeDraft"
                    :errors="mergedErrors"
                    :show-frontend-url="false"
                    :show-https-options="true"
                    :show-redirect="false"
                    :show-http3="true"
                  />
                  <div class="svc-divider" />
                </template>
                <ServiceUpstreamField
                  :draft="activeDraft"
                  :errors="mergedErrors"
                  :show-proxy-behavior="true"
                  :show-trusted-proxies="false"
                  :show-tls-and-timeouts="false"
                />
              </WorkbenchSection>

              <WorkbenchSection
                section-id="upstream-timeouts"
                data-test="editor-section-upstream-timeouts"
                data-editor-section="upstream-timeouts"
                :model-value="Boolean(openSections['upstream-timeouts'])"
                :title="isEdit ? t('serviceFields.editor.sections.upstreamTls.title') : t('serviceFields.editor.sections.upstreamTimeouts.title')"
                :summary="isEdit
                  ? sectionSummary('upstreamTimeouts', t('serviceFields.editor.sections.upstreamTls.desc'))
                  : sectionSummary('upstreamTimeouts', t('serviceFields.editor.sections.upstreamTimeouts.desc'))"
                :configured="upstreamCustomized > 0"
                :configured-text="configuredLabel(upstreamCustomized)"
                :has-error="sectionHasError('upstream-timeouts')"
                :default-open="false"
                @update:model-value="(val) => { openSections['upstream-timeouts'] = val }"
              >
                <template v-if="!isEdit">
                  <ServiceBackendsField
                    :draft="activeDraft"
                    :errors="mergedErrors"
                    :show-list="false"
                    :show-mode-switch="true"
                    :show-load-balancing="true"
                  />
                  <div class="svc-divider" />
                </template>
                <ServiceUpstreamField
                  :draft="activeDraft"
                  :errors="mergedErrors"
                  :show-proxy-behavior="false"
                  :show-trusted-proxies="false"
                  :show-tls-and-timeouts="true"
                />
              </WorkbenchSection>
            </template>

            <!-- PORT SERVICE ADVANCED GROUPS -->
            <template v-else>
              <WorkbenchSection
                v-if="!isEdit && activeDraft.listen_mode !== 'proxy'"
                section-id="port-backends"
                data-test="editor-section-port-backends"
                data-editor-section="port-backends"
                :model-value="Boolean(openSections['port-backends'])"
                :title="t('serviceFields.editor.sections.loadBalancing.title')"
                :summary="t('serviceFields.editor.sections.loadBalancing.desc')"
                :configured="customizations.portBackends > 0"
                :configured-text="configuredLabel(customizations.portBackends)"
                :has-error="sectionHasError('port-backends')"
                :default-open="false"
                @update:model-value="(val) => { openSections['port-backends'] = val }"
              >
                <ServiceBackendsField
                  :draft="activeDraft"
                  :errors="mergedErrors"
                  :show-list="false"
                  :show-load-balancing="true"
                />
              </WorkbenchSection>

              <WorkbenchSection
                section-id="proxy-protocol"
                data-test="editor-section-proxy-protocol"
                data-editor-section="proxy-protocol"
                :model-value="Boolean(openSections['proxy-protocol'])"
                :title="t('serviceFields.editor.sections.proxyProtocol.title')"
                :summary="sectionSummary('proxyProtocol', t('serviceFields.editor.sections.proxyProtocol.desc'))"
                :configured="customizations.proxyProtocol > 0"
                :configured-text="configuredLabel(customizations.proxyProtocol)"
                :has-error="sectionHasError('proxy-protocol')"
                :default-open="false"
                @update:model-value="(val) => { openSections['proxy-protocol'] = val }"
              >
                <ServiceProxyProtocolField :draft="activeDraft" :errors="mergedErrors" />
              </WorkbenchSection>
            </template>

            <!-- SHARED GROUPS (BOTH WEB & PORT). The publisher shows routing in its nodes section. -->
            <WorkbenchSection
              v-if="isEdit"
              section-id="routing-relay"
              data-test="editor-section-routing-relay"
              data-editor-section="routing-relay"
              :model-value="Boolean(openSections['routing-relay'])"
              :title="t('serviceFields.editor.sections.routingRelay.title')"
              :summary="sectionSummary('routingRelay', t('serviceFields.editor.sections.routingRelay.desc'))"
              :configured="customizations.routingRelay > 0"
              :configured-text="configuredLabel(customizations.routingRelay)"
              :has-error="sectionHasError('routing-relay')"
              :default-open="false"
              @update:model-value="(val) => { openSections['routing-relay'] = val }"
            >
              <ServiceRoutingField
                :draft="activeDraft"
                :errors="mergedErrors"
                :relay-listeners="relayListeners"
                :egress-profiles="egressProfiles"
                :show-advanced-options="true"
              />
            </WorkbenchSection>

            <WorkbenchSection
              section-id="logging-meta"
              data-test="editor-section-logging-meta"
              data-editor-section="logging-meta"
              :model-value="Boolean(openSections['logging-meta'])"
              :title="isEdit ? t('serviceFields.editor.sections.loggingMeta.title') : t('serviceFields.editor.sections.policyLogging.title')"
              :summary="isEdit
                ? sectionSummary('loggingMeta', t('serviceFields.editor.sections.loggingMeta.desc'))
                : t('serviceFields.editor.sections.policyLogging.desc')"
              :configured="loggingCustomized > 0"
              :configured-text="configuredLabel(loggingCustomized)"
              :has-error="sectionHasError('logging-meta')"
              :default-open="false"
              @update:model-value="(val) => { openSections['logging-meta'] = val }"
            >
              <ServicePolicyLoggingField
                :draft="activeDraft"
                :errors="mergedErrors"
                :show-policy="activeDraft.kind === 'port'"
                :show-access-log="true"
                :show-tags="isEdit"
                :show-legacy-unmapped="true"
              />
            </WorkbenchSection>
          </div>
        </section>
      </div>
    </div>

    <!-- Save bar pinned to the bottom of the scrolling page -->
    <div v-if="isEdit" class="svc-editor__footer" data-testid="editor-footer">
      <span
        class="svc-editor__status"
        :class="{
          'svc-editor__status--error': hasLocalValidationErrors,
          'svc-editor__status--dirty': !hasLocalValidationErrors && diff.hasChanges
        }"
        data-testid="editor-footer-status"
      >
        <template v-if="hasLocalValidationErrors">
          {{ t('serviceFields.editor.validationBlocked') }}
        </template>
        <template v-else>
          {{ diff.hasChanges ? t('serviceFields.editor.changedCount', { count: diff.changes.length }) : t('serviceFields.common.noChanges') }}
        </template>
      </span>
      <div class="svc-editor__actions">
        <BaseButton
          variant="ghost"
          :disabled="(!diff.hasChanges && !hasLocalValidationErrors) || loading"
          data-testid="editor-reset-btn"
          @click="resetDraft"
        >
          {{ t('serviceFields.common.reset') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          :disabled="!diff.hasChanges || hasLocalValidationErrors || loading"
          :loading="loading"
          data-testid="editor-review-diff-btn"
          @click="openDiffModal"
        >
          {{ t('serviceFields.common.reviewDiff') }}
        </BaseButton>
      </div>
    </div>

    <ServiceDiffModal
      v-if="isEdit"
      v-model="diffOpen"
      :diff="diff"
      :cutover-mode="activeDraft.cutover_mode"
      :loading="loading"
      @update:cutover-mode="(val) => { activeDraft.cutover_mode = val }"
      @confirm="confirmSave"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, reactive, ref, useId, watch } from 'vue'
import {
  BaseButton,
  BaseCallout,
  BaseField,
  BaseInput,
  BaseSelect,
  SectionCard,
  WorkbenchSection
} from '../../base'
import {
  ServiceBackendsField,
  ServiceBasicAuthField,
  ServiceCorsField,
  ServiceHeadersField,
  ServicePolicyLoggingField,
  ServicePortEntryField,
  ServiceProxyProtocolField,
  ServiceRoutingField,
  ServiceSecurityHeadersField,
  ServiceUpstreamField,
  ServiceWebEntryField,
  computeEditorCustomizations,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput,
  hasInvalidPolicyOverlay
} from '../fields'
import ServiceDiffModal from './ServiceDiffModal.vue'
import { computeServiceDiff } from './serviceDiff'
import { useI18n } from '../../../i18n'

const props = defineProps({
  /** "edit" renders the Common section, anchor navigation and the save/diff flow (ServiceDetailPage);
   *  "embedded" renders only the advanced sections for an external publisher draft. */
  mode: {
    type: String,
    default: 'edit',
    validator: (value) => ['edit', 'embedded'].includes(value)
  },
  /** Existing ServiceView (used when mode === 'edit'). */
  service: { type: Object, default: null },
  /** External reactive draft (used when mode === 'embedded'). */
  draft: { type: Object, default: null },
  /** Optional list of agents for entry/service node pickers in edit mode. */
  agents: { type: Array, default: () => [] },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  submitError: { type: String, default: '' }
})

const emit = defineEmits(['save', 'reset'])

const { t } = useI18n()

const isEdit = computed(() => props.mode === 'edit')
const advancedHeadingId = `svc-editor-advanced-${useId()}`
const internalDraft = reactive(createEmptyDraft(props.service?.kind || 'web'))
const diffOpen = ref(false)
const openSections = reactive({})
const activeNav = ref('basics')

function syncFromService(view) {
  if (!view) return
  const next = draftFromServiceView(view)
  Object.keys(internalDraft).forEach((key) => {
    delete internalDraft[key]
  })
  Object.assign(internalDraft, next)
}

watch(
  () => props.service,
  (next) => {
    if (props.mode === 'edit' && next) {
      syncFromService(next)
    }
  },
  { immediate: true }
)

const activeDraft = computed(() => (props.mode === 'embedded' && props.draft ? props.draft : internalDraft))

const hasAgentsList = computed(() => Array.isArray(props.agents) && props.agents.length > 0)

function formatAgentLabel(agent) {
  const parts = [agent.name || agent.id]
  if (agent.config_blocked === 'needs_upgrade') parts.push(t('serviceFields.editor.nodeNeedsUpgrade'))
  else if (agent.status && agent.status !== 'online') parts.push(t('serviceFields.editor.nodeOffline'))
  else if (agent.status === 'online') parts.push(t('serviceFields.editor.nodeOnline'))
  return parts.length > 1 ? `${parts[0]} (${parts.slice(1).join(', ')})` : parts[0]
}

const entryAgentOptions = computed(() => {
  const list = (props.agents || []).map((agent) => ({
    value: agent.id,
    label: formatAgentLabel(agent)
  }))
  const current = String(activeDraft.value.entry_agent_id || '').trim()
  if (current && !list.some((item) => item.value === current)) {
    list.unshift({ value: current, label: current })
  }
  return list
})

const serviceAgentOptions = computed(() => {
  const list = [
    { value: '', label: t('serviceFields.editor.serviceNodeSameAsEntry') },
    ...(props.agents || []).map((agent) => ({
      value: agent.id,
      label: formatAgentLabel(agent)
    }))
  ]
  const current = String(activeDraft.value.service_agent_id || '').trim()
  if (current && !list.some((item) => item.value === current)) {
    list.push({ value: current, label: current })
  }
  return list
})

const originalInput = computed(() => (
  props.service ? draftToServiceInput(draftFromServiceView(props.service)) : null
))

const candidateInput = computed(() => (
  draftToServiceInput(activeDraft.value, { includeCutover: false })
))

const diff = computed(() => {
  if (props.mode !== 'edit' || !originalInput.value) {
    return { changes: [], hasChanges: false, hasEntryChange: false, hasNodeMove: false, isMetaOnly: false }
  }
  return computeServiceDiff(originalInput.value, candidateInput.value)
})

const customizations = computed(() => computeEditorCustomizations(activeDraft.value))

// The publisher's upstream section also carries the backend mode and load balancing.
const upstreamCustomized = computed(() => (
  (customizations.value.upstreamTimeouts || 0) + (isEdit.value ? 0 : (customizations.value.backendsLb || 0))
))

// Tags are edited in the publisher's "More options", not in its embedded logging section.
const loggingCustomized = computed(() => {
  const count = customizations.value.loggingMeta || 0
  if (isEdit.value) return count
  const tags = String(activeDraft.value.tags_text || '').split(/[\r\n,]+/).some((item) => item.trim())
  return Math.max(0, count - (tags ? 1 : 0))
})

const localValidationErrors = computed(() => {
  const errs = {}
  if (hasInvalidPolicyOverlay(activeDraft.value)) {
    errs.policy_ref = t('serviceFields.policyLogging.policyOverlayInvalid')
  }
  return errs
})

const hasLocalValidationErrors = computed(() => Object.keys(localValidationErrors.value).length > 0)

const mergedErrors = computed(() => ({
  ...localValidationErrors.value,
  ...(props.errors || {})
}))

const sectionErrorKeys = computed(() => {
  const web = activeDraft.value.kind === 'web'
  return {
    basics: web
      ? ['name', 'entry_agent_id', 'service_agent_id', 'entry.frontend_url', 'entry.redirect_http_to_https', 'entry.redirect_http_status', 'backends', 'load_balancing']
      : ['name', 'entry_agent_id', 'service_agent_id', 'entry.protocol', 'entry.listen_host', 'entry.listen_port', 'entry.listen_port_end', 'entry.listen_mode', 'entry.sni_hosts', 'entry.sni_default', 'entry.proxy_entry_auth', 'entry.backend_port_mode', 'backends', 'load_balancing'],
    'access-security': ['options.basic_auth', 'options.security_headers', 'options.trusted_proxy_ranges', 'policy_ref'],
    'headers-cors': ['options.custom_headers', 'options.response_headers', 'options.cors'],
    'protocol-perf': ['entry.http3_enabled', 'options.user_agent', 'options.proxy_redirect', 'options.pass_proxy_headers', 'options.rillight_acceleration'],
    'upstream-timeouts': ['options.upstream_tls', 'options.timeouts'],
    'port-backends': [],
    'proxy-protocol': ['options.tuning'],
    'routing-relay': ['routing.path_mode', 'routing.relay_layers', 'routing.relay_listen_port', 'routing.relay_public_host', 'routing.relay_obfs', 'egress_profile_id'],
    'logging-meta': [...(web ? [] : ['policy_ref']), 'access_log_enabled', ...(isEdit.value ? ['tags'] : [])]
  }
})

function hasAnyError(keys) {
  return keys.some((key) => Boolean(mergedErrors.value[key]) || Object.keys(mergedErrors.value).some((k) => Boolean(mergedErrors.value[k]) && (k.startsWith(`${key}[`) || k.startsWith(`${key}.`))))
}

function sectionHasError(sectionId) {
  return hasAnyError(sectionErrorKeys.value[sectionId] || [])
}

watch(
  mergedErrors,
  () => {
    for (const [sectionId, keys] of Object.entries(sectionErrorKeys.value)) {
      if (sectionId !== 'basics' && hasAnyError(keys)) {
        openSections[sectionId] = true
      }
    }
  },
  { immediate: true, deep: true }
)

function configuredLabel(count) {
  if (!count) return ''
  return count === 1
    ? t('serviceFields.common.customized')
    : t('serviceFields.common.customizedCount', { count })
}

// The customized count is shown by the section badge (configured-text); keeping
// it out of the summary keeps the header height stable when a setting is
// toggled back to its default (no layout jump, especially with longer English).
function sectionSummary(_sectionKey, fallbackDesc) {
  return fallbackDesc
}

// Anchor navigation (edit mode): Common first, then the visible advanced sections.
const navItems = computed(() => {
  if (!isEdit.value) return []
  const web = activeDraft.value.kind === 'web'
  const c = customizations.value
  const items = [{ id: 'basics', title: t('serviceFields.editor.sections.basics.title'), customized: 0, advanced: false }]
  if (web) {
    items.push(
      { id: 'access-security', title: t('serviceFields.editor.sections.accessSecurity.title'), customized: c.accessSecurity || 0 },
      { id: 'headers-cors', title: t('serviceFields.editor.sections.headersCors.title'), customized: c.headersCors || 0 },
      { id: 'protocol-perf', title: t('serviceFields.editor.sections.protocolPerf.title'), customized: c.protocolPerf || 0 },
      { id: 'upstream-timeouts', title: t('serviceFields.editor.sections.upstreamTls.title'), customized: upstreamCustomized.value }
    )
  } else {
    items.push({ id: 'proxy-protocol', title: t('serviceFields.editor.sections.proxyProtocol.title'), customized: c.proxyProtocol || 0 })
  }
  items.push(
    { id: 'routing-relay', title: t('serviceFields.editor.sections.routingRelay.title'), customized: c.routingRelay || 0 },
    { id: 'logging-meta', title: t('serviceFields.editor.sections.loggingMeta.title'), customized: loggingCustomized.value }
  )
  return items.map((item) => ({ advanced: item.id !== 'basics', ...item, hasError: sectionHasError(item.id) }))
})

const navOptions = computed(() => navItems.value.map((item) => ({
  value: item.id,
  label: item.customized ? `${item.title} · ${configuredLabel(item.customized)}` : item.title
})))

const rootSelector = (id) => `[data-editor-section="${id}"]`

async function jumpToSection(id) {
  if (!id) return
  activeNav.value = id
  if (id !== 'basics') openSections[id] = true
  await nextTick()
  if (typeof document === 'undefined') return
  const el = document.querySelector(rootSelector(id))
  if (!el) return
  if (typeof el.scrollIntoView === 'function') el.scrollIntoView({ block: 'start', behavior: 'smooth' })
  const focusTarget = el.querySelector('.workbench-section__trigger') || el.querySelector('input, select, textarea, button')
  focusTarget?.focus?.({ preventScroll: true })
}

function resetDraft() {
  if (props.service) syncFromService(props.service)
  emit('reset')
}

function openDiffModal() {
  if (!diff.value.hasChanges || hasLocalValidationErrors.value) return
  diffOpen.value = true
}

function confirmSave() {
  if (hasLocalValidationErrors.value) return
  const input = draftToServiceInput(activeDraft.value, { includeCutover: diff.value.hasNodeMove })
  const payload = {
    input,
    diff: diff.value,
    isMetaOnly: diff.value.isMetaOnly,
    patch: diff.value.isMetaOnly ? { name: input.name, tags: input.tags } : null
  }
  diffOpen.value = false
  emit('save', payload)
}

defineExpose({
  draft: activeDraft,
  diff,
  customizations,
  hasLocalValidationErrors,
  getInput: () => draftToServiceInput(activeDraft.value, { includeCutover: diff.value.hasNodeMove }),
  resetDraft,
  jumpToSection
})
</script>

<style scoped>
.svc-editor {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  overflow-anchor: none;
}

.svc-editor__layout {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
}

.svc-editor--edit .svc-editor__layout {
  grid-template-columns: minmax(10rem, 13rem) minmax(0, 1fr);
  align-items: start;
}

.svc-editor__nav {
  position: sticky;
  top: var(--space-4);
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-editor__nav-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.25rem;
  padding: var(--space-1-5) var(--space-3);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-editor__nav-item--advanced {
  font-size: var(--text-xs);
}

.svc-editor__nav-item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-editor__nav-item--active {
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.svc-editor__nav-item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-editor__nav-label {
  flex: 1 1 auto;
  min-width: 0;
  line-height: 1.35;
}

.svc-editor__nav-dot {
  flex-shrink: 0;
  width: 0.5rem;
  height: 0.5rem;
  border-radius: var(--radius-full);
  background: var(--color-primary);
}

.svc-editor__nav-dot--error {
  background: var(--color-danger);
}

.svc-editor__content {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
}

.svc-editor__picker {
  display: none;
}

.svc-editor__group {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
}

.svc-editor__group + .svc-editor__group {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-editor__group-title {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.02em;
}

.svc-editor__identity-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-editor__hint {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.svc-editor__advanced {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-editor__advanced-head {
  display: grid;
  gap: 2px;
  padding: 0 var(--space-1);
}

.svc-editor__advanced-title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.svc-editor__sections {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
  overflow-anchor: none;
}

/* Reserve room for the "Customized" badge next to the chevron so the section
   summary wraps the same whether or not the badge is shown; otherwise toggling
   a setting back to its default shortens the header and shifts the page. */
.svc-editor :deep(.workbench-section__meta) {
  min-width: 9rem;
}

@media (max-width: 640px) {
  .svc-editor :deep(.workbench-section__meta) {
    min-width: 0;
  }
}

/* Embedded in the publisher's More options (already inside a page card):
   the advanced sections render flat, separated by dividers, so no bordered
   card sits inside another card. */
.svc-editor--embedded .svc-editor__sections {
  gap: 0;
}

.svc-editor--embedded :deep(.workbench-section),
.svc-editor--embedded :deep(.workbench-section--open),
.svc-editor--embedded :deep(.workbench-section--configured),
.svc-editor--embedded :deep(.workbench-section--error) {
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  overflow: visible;
}

.svc-editor--embedded :deep(.workbench-section + .workbench-section) {
  border-top: 1px solid var(--color-border-subtle);
}

.svc-editor--embedded :deep(.workbench-section__trigger) {
  padding: var(--space-3) var(--space-1);
  border-radius: var(--radius-control);
}

.svc-editor--embedded :deep(.workbench-section__body) {
  border-top: 0;
  background: transparent;
}

.svc-editor--embedded :deep(.workbench-section__content) {
  padding: var(--space-1) var(--space-1) var(--space-4);
}

.svc-divider {
  height: 1px;
  background: var(--color-border-subtle);
}

.svc-editor__footer {
  position: sticky;
  bottom: 0;
  z-index: var(--z-sticky);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
}

.svc-editor__status {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.svc-editor__status--dirty {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.svc-editor__status--error {
  color: var(--color-danger);
  font-weight: var(--font-medium);
}

.svc-editor__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

@media (max-width: 1023px) {
  .svc-editor--edit .svc-editor__layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-editor__nav {
    display: none;
  }

  .svc-editor__picker {
    display: block;
    position: sticky;
    top: 0;
    z-index: var(--z-sticky);
  }
}

@media (max-width: 760px) {
  .svc-editor__identity-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .svc-editor__footer {
    padding: var(--space-2-5) var(--space-3);
  }

  .svc-editor__actions {
    flex: 1 1 auto;
    justify-content: flex-end;
  }
}
</style>
