<template>
  <div
    ref="resultRoot"
    class="composer-result"
    :class="{ 'composer-result--drawer': inDrawer }"
    tabindex="-1"
    data-testid="wizard-step-progress"
  >
    <div v-if="submitting" class="composer-result__hero" role="status" data-testid="wizard-submitting">
      <span class="composer-result__spinner" aria-hidden="true"></span>
      <div class="composer-result__hero-text">
        <h2 class="composer-result__title">{{ t('serviceWizard.progressStep.submittingTitle') }}</h2>
        <p class="composer-result__desc">{{ t('serviceWizard.progressStep.submittingBody') }}</p>
      </div>
    </div>

    <BaseCallout
      v-else-if="submitError"
      tone="danger"
      live
      :title="t('serviceWizard.progressStep.failedTitle')"
      data-testid="wizard-submit-failed"
    >
      {{ submitError }}
      <template #actions>
        <BaseButton variant="secondary" size="sm" data-testid="wizard-back-to-form" @click="$emit('back-to-confirm')">
          {{ t('serviceWizard.progressStep.backToConfirm') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <template v-else-if="createdService">
      <div class="composer-result__hero" :class="`composer-result__hero--${bannerTone}`" role="status" data-testid="wizard-submit-result">
        <span class="composer-result__hero-icon" aria-hidden="true">
          <span :class="heroIcon"></span>
        </span>
        <div class="composer-result__hero-text">
          <h2 class="composer-result__title">{{ guide.title }}</h2>
          <div data-testid="composer-checklist-verify" :data-checklist-state="verificationState">
            <p class="composer-result__desc" data-testid="wizard-next-steps">
              {{ ready && !confirmed ? verificationText : guide.text }}
            </p>
          </div>
        </div>
        <BaseButton
          v-if="createdService.id"
          variant="ghost"
          size="sm"
          :loading="refreshing"
          class="composer-result__refresh"
          :aria-label="t('serviceWizard.guide.refreshStatus')"
          :title="t('serviceWizard.guide.refreshStatus')"
          data-testid="composer-refresh"
          @click="$emit('refresh')"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true" />
          <span class="composer-result__refresh-label">{{ t('serviceWizard.guide.refreshStatus') }}</span>
        </BaseButton>
      </div>
      <BaseCallout v-if="refreshFailed" compact tone="warning" role="alert">
        {{ t('serviceWizard.guide.refreshFailed') }}
      </BaseCallout>

      <div class="composer-result__access-card">
        <span class="composer-result__label">
          {{ addressLabel }}<template v-if="access.loopback"> · {{ t('serviceCenter.guide.loopbackLabel') }}</template>
        </span>
        <div class="composer-result__access">
          <CopyField v-if="access.copy" :value="access.copy" :label="addressLabel" inline mono wrap />
          <span v-else>{{ access.display }}</span>
          <a
            v-if="openHref && ready"
            class="composer-result__open"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="wizard-open-entry"
          >
            {{ t('serviceCenter.actions.open') }}
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </div>
        <p v-if="createdService.kind === 'port' && !access.copy" class="composer-result__tip" data-testid="wizard-port-verify-tip">
          {{ t('serviceCenter.guide.hostHint') }}
        </p>
      </div>

      <!-- Step-by-step live progress timeline: Saved -> Nodes -> Certificate -> Ready -->
      <ol
        class="composer-timeline"
        :aria-label="t('serviceWizard.progressStep.timeline.aria')"
        data-testid="composer-progress-timeline"
      >
        <li
          v-for="(step, index) in visibleSteps"
          :key="step.key"
          class="composer-timeline__step"
          :title="step.desc"
          :aria-label="step.title + ' · ' + step.desc"
          :class="`composer-timeline__step--${step.state}`"
          :data-testid="`composer-step-${step.key}`"
          :data-step-state="step.state"
        >
          <span class="composer-timeline__indicator" aria-hidden="true">
            <span v-if="step.state === 'done'" class="i-ph-check-bold"></span>
            <span v-else-if="step.state === 'failed'" class="i-ph-x-bold"></span>
            <span v-else-if="step.state === 'blocked'" class="i-ph-warning-bold"></span>
            <span v-else-if="step.state === 'active'" class="composer-timeline__dot-spinner"></span>
            <span v-else>{{ index + 1 }}</span>
          </span>
          <span class="composer-timeline__title">{{ step.title }}</span>
          <span v-if="step.state === 'done' || step.state === 'active'" class="composer-timeline__detail">{{ step.desc }}</span>
        </li>
      </ol>

      <!-- Surface blocking errors; keep optional firewall commands in troubleshooting. -->
      <div
        v-if="hasBlockedStep || createdService.listen_error"
        class="composer-result__fix"
        data-testid="composer-result-remediations"
      >
        <BaseCallout
          v-if="createdService.listen_error"
          tone="danger"
          compact
          :title="t('serviceCenter.diagnostics.listenErrorTitle')"
          data-testid="composer-result-listen-error"
        >
          <p class="composer-result__desc">{{ listenErrorText }}</p>
          <CopyField
            v-if="createdService.listen_error.command"
            :value="createdService.listen_error.command"
            :label="t('serviceCenter.diagnostics.actions.copyCommand')"
            mono
          />
        </BaseCallout>

        <div v-if="hasBlockedStep" class="composer-result__fix-actions">
          <BaseButton
            v-if="canRetryNow"
            variant="secondary"
            size="sm"
            :loading="retryingNow"
            data-testid="composer-result-retry-btn"
            @click="handleRetry"
          >
            {{ retryingNow ? t('serviceWizard.progressStep.timeline.retrying') : t('serviceWizard.progressStep.timeline.retryAction') }}
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            data-testid="composer-result-edit-btn"
            @click="$emit('view-service', createdService.id, 'settings')"
          >
            {{ t('serviceWizard.progressStep.timeline.editService') }}
          </BaseButton>
        </div>
      </div>

      <div class="composer-result__tools">
        <div class="composer-troubleshoot">
          <button
            type="button"
            class="composer-troubleshoot__toggle"
            :aria-expanded="troubleshootOpen ? 'true' : 'false'"
            data-testid="composer-troubleshoot-toggle"
            @click="openTool = troubleshootOpen ? '' : 'troubleshoot'"
          >
            <span class="i-ph-question" aria-hidden="true" />
            <span>{{ t('serviceWizard.progressStep.troubleshoot.toggle') }}</span>
            <span
              class="composer-troubleshoot__chevron i-ph-caret-down"
              :class="{ 'composer-troubleshoot__chevron--open': troubleshootOpen }"
              aria-hidden="true"
            />
          </button>
          <div v-if="firewallCommand && troubleshootOpen" class="composer-result__firewall" data-testid="composer-result-firewall">
            <span class="composer-result__label">{{ t('serviceWizard.progressStep.timeline.copyFirewall') }}</span>
            <p class="composer-result__tip">{{ t('serviceWizard.guide.firewallScope') }}</p>
            <CopyField
              :value="firewallCommand"
              :label="t('serviceWizard.progressStep.timeline.copyFirewall')"
              mono
            />
          </div>
          <div
            v-if="troubleshootOpen"
            class="composer-troubleshoot__body"
            data-testid="composer-troubleshoot-panel"
          >
            <ol class="composer-troubleshoot__steps">
              <li v-for="(step, idx) in troubleshootSteps" :key="idx">{{ step }}</li>
            </ol>
            <div class="composer-troubleshoot__actions">
              <BaseButton
                variant="secondary"
                size="sm"
                data-testid="composer-troubleshoot-diagnostics-btn"
                @click="$emit('view-service', createdService.id, 'diagnostics')"
              >
                {{ t('serviceWizard.progressStep.troubleshoot.openDiagnostics') }}
              </BaseButton>
            </div>
          </div>
        </div>

        <button
          type="button"
          class="composer-result__details-toggle"
          :aria-expanded="detailsOpen ? 'true' : 'false'"
          data-testid="result-details-toggle"
          @click="openTool = detailsOpen ? '' : 'details'"
        >
          <span class="i-ph-terminal-window" aria-hidden="true"></span>
          <span>{{ t('serviceCenter.guide.details') }}</span>
          <span
            class="composer-result__details-chevron i-ph-caret-down"
            :class="{ 'composer-result__details-chevron--open': detailsOpen }"
            aria-hidden="true"
          />
        </button>

        <div v-show="detailsOpen" class="composer-result__details-body" data-testid="result-details-panel">
          <p v-if="reachability && !confirmed" class="composer-result__desc" data-testid="result-probe">
            {{ t('serviceWizard.guide.probeResult', { result: reachability.label }) }}
          </p>
          <p v-for="step in unresolvedSteps" :key="step.key" class="composer-result__desc">{{ step.desc }}</p>
          <p v-if="createdService.status_reason" class="composer-result__desc">{{ createdService.status_reason }}</p>
          <div v-if="verifyCommand" class="composer-result__verify">
            <span class="composer-result__label">{{ t('serviceWizard.progressStep.verifyCommandLabel') }}</span>
            <CopyField
              :value="verifyCommand"
              :label="t('serviceWizard.progressStep.verifyCommandLabel')"
              mono
              data-testid="wizard-verify-command"
            />
          </div>
          <p v-if="createdService.kind === 'web'" class="composer-result__tip" data-testid="wizard-firewall-tip">
            {{ t('serviceWizard.progressStep.firewallWebBody') }}
          </p>
          <p v-if="isHttpsEntry" class="composer-result__tip" data-testid="wizard-cert-tip">
            {{ t('serviceWizard.progressStep.certHintBody') }}
          </p>
          <dl class="composer-result__facts">
            <div class="composer-result__fact">
              <dt>{{ t('serviceWizard.progressStep.serviceIdLabel') }}</dt>
              <dd class="composer-result__mono">#{{ createdService.id }}</dd>
            </div>
            <div v-if="operationId" class="composer-result__fact">
              <dt>{{ t('serviceWizard.progressStep.operationLabel') }}</dt>
              <dd class="composer-result__mono">{{ operationId }}</dd>
            </div>
          </dl>

          <div v-if="createdService.nodes?.length" class="composer-result__block" data-testid="wizard-progress-nodes">
            <h4 class="composer-result__sublabel">{{ t('serviceWizard.progressStep.nodesTitle') }}</h4>
            <ul class="composer-result__nodes">
              <li v-for="node in createdService.nodes" :key="node.agent_id" class="composer-result__node">
                <span class="composer-result__node-name">{{ node.name || node.agent_id }}</span>
                <span class="composer-result__node-roles">{{ (node.roles || []).map(roleLabel).join(' · ') }}</span>
                <StatusPill :status="nodePillStatus(node)" :label="nodeStateLabel(node, t)" size="sm" />
              </li>
            </ul>
          </div>
        </div>
      </div>

      <div class="composer-result__actions">
        <BaseButton
          variant="primary"
          data-testid="wizard-view-service"
          @click="openNextStep"
        >
          {{ nextLabel }}
        </BaseButton>
        <BaseButton variant="secondary" data-testid="wizard-create-another" @click="$emit('create-another')">
          {{ t('serviceWizard.actions.createAnother') }}
        </BaseButton>
        <BaseButton
          v-if="inDrawer"
          variant="ghost"
          data-testid="wizard-done-btn"
          @click="$emit('done')"
        >
          {{ t('serviceWizard.workbench.result.done') }}
        </BaseButton>
        <BaseButton
          v-else
          variant="ghost"
          data-testid="wizard-back-list"
          @click="$emit('back-to-list')"
        >
          {{ t('serviceWizard.actions.backToList') }}
        </BaseButton>
      </div>
    </template>
    <BaseCallout v-else tone="warning" role="alert">
      {{ t('serviceWizard.guide.unknownResult') }}
      <template #actions>
        <BaseButton variant="secondary" size="sm" @click="inDrawer ? $emit('done') : $emit('back-to-list')">
          {{ t('serviceWizard.actions.backToList') }}
        </BaseButton>
      </template>
    </BaseCallout>
    <ServiceActionPreview ref="retryPreview" />
  </div>
</template>

<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { BaseButton, BaseCallout, CopyField, StatusPill } from '../../base'
import { formatServiceProtocol } from '../../../api/serviceModel'
import * as panelApi from '../../../api'
import { messageStore } from '../../../stores/messages'
import { formatListenErrorSummary } from '../serviceBackendMessages.js'
import { nodePillStatus, nodeStateLabel, nodeSyncState, serviceReachability } from '../detail/serviceHealth'
import ServiceActionPreview from '../editor/ServiceActionPreview.vue'
import { protectionError, writeOptions } from '../editor/serviceChanges'
import { safeHttpHref, serviceCanRetry, serviceCertificateInfo, serviceClientAddress, serviceConnectivityCommand, servicePublicationState } from '../list/servicePresenter.js'
import { useI18n } from '../../../i18n'

const props = defineProps({
  submitting: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  result: { type: Object, default: null },
  liveService: { type: Object, default: null },
  refreshing: { type: Boolean, default: false },
  refreshFailed: { type: Boolean, default: false },
  agents: { type: Array, default: () => [] },
  inDrawer: { type: Boolean, default: false }
})

const emit = defineEmits(['view-service', 'create-another', 'back-to-list', 'back-to-confirm', 'done', 'refresh'])

const { t, locale, isEnglish } = useI18n()
const queryClient = inject('VUE_QUERY_CLIENT', null)
const retryingNow = ref(false)
const retryPreview = ref(null)
const resultRoot = ref(null)

onMounted(() => {
  const container = resultRoot.value?.closest('.content, .drawer__body')
  if (container) {
    container.scrollTop = 0
    resultRoot.value.focus({ preventScroll: true })
  }
})

const createdService = computed(() => props.liveService || props.result?.service || null)
const listenErrorText = computed(() => formatListenErrorSummary(createdService.value?.listen_error, t))
const openTool = ref('')
const detailsOpen = computed(() => openTool.value === 'details')
const troubleshootOpen = computed(() => openTool.value === 'troubleshoot')

const certificate = computed(() => serviceCertificateInfo(createdService.value || {}, t))
const reachability = computed(() => serviceReachability(createdService.value || {}, t))
const publication = computed(() => servicePublicationState(createdService.value || {}, t, locale.value))
const ready = computed(() => publication.value.ready)
const guide = computed(() => {
  const { guide } = publication.value
  if (guide.key === 'unknown' && certificate.value.state === 'unknown' &&
    createdService.value?.status === 'active' && createdService.value.nodes?.every(nodeApplied)) {
    return { ...guide, text: t('serviceWizard.guide.certUnknown') }
  }
  return guide.key === 'failure' && listenErrorText.value ? { ...guide, text: listenErrorText.value } : guide
})
const confirmed = computed(() => guide.value.key === 'confirmed')
const nextLabel = computed(() => {
  if (ready.value && !confirmed.value) return t('serviceWizard.guide.recordVerification')
  if (ready.value || guide.value.tone === 'info') return t('serviceWizard.actions.viewService')
  return t('serviceCenter.guide.troubleshoot')
})

function openNextStep() {
  const id = createdService.value.id
  if (ready.value && !confirmed.value) emit('view-service', id, 'diagnostics', 'client')
  else if (!ready.value && guide.value.tone !== 'info') emit('view-service', id, 'diagnostics')
  else emit('view-service', id)
}
const access = computed(() => serviceClientAddress(createdService.value || {}, props.agents, t))
const addressLabel = computed(() => createdService.value?.kind === 'port'
  ? t('serviceCenter.guide.portLabel', { protocol: formatServiceProtocol(createdService.value.entry?.protocol) })
  : t('serviceWizard.progressStep.accessUrlLabel'))
const openHref = computed(() => (createdService.value?.kind === 'web' ? safeHttpHref(createdService.value?.entry?.frontend_url) : ''))
const verifyCommand = computed(() => serviceConnectivityCommand(createdService.value || {}, props.agents))
const operationId = computed(() => props.result?.service_operation?.id || props.result?.operation?.id || '')

const isHttpsEntry = computed(() => certificate.value.applicable)

const bannerTone = computed(() => guide.value.tone)

const heroIcon = computed(() => {
  if (confirmed.value) return 'i-ph-check-circle-fill'
  if (ready.value) return 'i-ph-devices'
  if (bannerTone.value === 'danger') return 'i-ph-x-circle-fill'
  if (bannerTone.value === 'warning') return 'i-ph-warning-circle-fill'
  return 'i-ph-hourglass-medium'
})

function nodeApplied(node) {
  return nodeSyncState(node) === 'applied'
}

const timelineSteps = computed(() => {
  const svc = createdService.value || {}
  const nodes = Array.isArray(svc.nodes) ? svc.nodes : []
  const hasFailedNode = nodes.some(node => ['failed', 'missing'].includes(nodeSyncState(node)))
  const hasBlockedNode = nodes.some(node => ['offline', 'blocked'].includes(nodeSyncState(node)))
  const allApplied = nodes.length ? nodes.every(nodeApplied) : svc.status === 'active'

  let nodesState = 'active'
  let nodesDesc = t('serviceWizard.progressStep.timeline.nodesWaiting')
  if (hasFailedNode || svc.listen_error) {
    nodesState = 'failed'
    nodesDesc = listenErrorText.value || nodes.find((n) => n?.state === 'failed')?.message || t('serviceWizard.progressStep.timeline.nodesFailed')
  } else if (hasBlockedNode) {
    nodesState = 'blocked'
    nodesDesc = t('serviceWizard.progressStep.timeline.nodesBlocked')
  } else if (allApplied) {
    nodesState = 'done'
    nodesDesc = t('serviceWizard.progressStep.timeline.nodesDone')
  }

  let certState = 'skipped'
  let certDesc = t('serviceWizard.progressStep.timeline.certSkipped')
  if (isHttpsEntry.value) {
    const cs = certificate.value.state
    if (cs === 'unknown') {
      certState = 'pending'
      certDesc = t('serviceWizard.guide.certUnknown')
    } else if (cs === 'ready' && guide.value.key !== 'certError') {
      certState = 'done'
      certDesc = t('serviceWizard.progressStep.timeline.certDone')
    } else if (cs === 'error' || guide.value.key === 'certError') {
      certState = 'failed'
      certDesc = svc.certificate?.last_error || t('serviceWizard.progressStep.timeline.certFailed')
    } else if (nodesState === 'failed' || nodesState === 'blocked') {
      certState = 'pending'
      certDesc = t('serviceWizard.progressStep.timeline.certWaiting')
    } else {
      certState = 'active'
      certDesc = t('serviceWizard.progressStep.timeline.certWaiting')
    }
  }

  let readyState = 'pending'
  let readyDesc = t('serviceWizard.progressStep.timeline.readyWaiting')
  if (ready.value) {
    readyState = 'done'
    readyDesc = t(confirmed.value ? 'serviceWizard.progressStep.checklist.verifyConfirmedDesc' : 'serviceWizard.progressStep.timeline.readyDone')
  } else if (guide.value.tone === 'danger' || nodesState === 'failed' || nodesState === 'blocked' || certState === 'failed' || svc.status === 'degraded') {
    readyState = 'blocked'
    readyDesc = t('serviceWizard.progressStep.timeline.readyBlocked')
  }

  return [
    { key: 'saved', state: 'done', title: t('serviceWizard.progressStep.timeline.saved'), desc: t('serviceWizard.progressStep.timeline.savedDesc') },
    { key: 'nodes', state: nodesState, title: t('serviceWizard.progressStep.timeline.nodes'), desc: nodesDesc },
    { key: 'cert', state: certState, title: t('serviceWizard.progressStep.timeline.cert'), desc: certDesc },
    { key: 'ready', state: readyState, title: t('serviceWizard.progressStep.timeline.ready'), desc: readyDesc }
  ]
})

const visibleSteps = computed(() => timelineSteps.value.filter(step => step.state !== 'skipped'))
const unresolvedSteps = computed(() => visibleSteps.value.filter(step =>
  ['failed', 'blocked', 'pending'].includes(step.state) && step.key !== 'ready' && step.desc !== listenErrorText.value
))
const hasBlockedStep = computed(() => timelineSteps.value.some((step) => step.state === 'failed' || step.state === 'blocked'))
const canRetryNow = computed(() => serviceCanRetry(createdService.value))
const firewallCommand = computed(() => {
  if (access.value.loopback) return ''
  const rem = (createdService.value?.remediations || []).find((item) => item?.id === 'copy_firewall_command' && item?.command)
  return rem?.command || ''
})

const verificationState = computed(() => {
  if (confirmed.value) return 'done'
  if (ready.value) return 'ready'
  return hasBlockedStep.value ? 'failed' : 'pending'
})

const verificationText = computed(() => {
  if (access.value.loopback) return t('serviceCenter.guide.loopbackHint')
  const { kind, entry = {} } = createdService.value
  if (kind === 'web') return t('serviceWizard.progressStep.checklist.verifyWebReadyDesc')
  if (entry.listen_mode === 'proxy') return t('serviceWizard.guide.verifyProxy')
  if (entry.listen_mode === 'tls_sni') return t('serviceWizard.guide.verifySni')
  const protocol = entry.protocol === 'udp' ? 'verifyUdp' : entry.protocol === 'tcp_udp' ? 'verifyBoth' : ''
  const test = protocol ? t('serviceWizard.guide.' + protocol) : t('serviceWizard.progressStep.checklist.verifyPortReadyDesc')
  return Number(entry.listen_port_end) > Number(entry.listen_port) ? test + ' ' + t('serviceWizard.guide.verifyRange') : test
})

const troubleshootSteps = computed(() => {
  const isWeb = createdService.value?.kind === 'web'
  const prefix = isWeb ? 'serviceWizard.progressStep.troubleshoot.webStep' : 'serviceWizard.progressStep.troubleshoot.portStep'
  const steps = isWeb || ['udp', 'tcp_udp'].includes(createdService.value?.entry?.protocol) ? [1, 2, 3, 4] : [1, 2, 4]
  return steps.map(n => n === 1 && access.value.loopback ? t('serviceCenter.guide.loopbackHint') : t(`${prefix}${n}`))
})

async function handleRetry() {
  if (!createdService.value?.id || retryingNow.value) return
  const retryFn = typeof panelApi.retryService === 'function' ? panelApi.retryService : null
  if (!retryFn) return
  retryingNow.value = true
  const target = createdService.value
  try {
    if (target.version) {
      const token = await retryPreview.value.review(target, 'retry')
      if (!token) return
      await retryFn(target.id, writeOptions(target, token))
    } else {
      await retryFn(target.id)
    }
    queryClient?.invalidateQueries?.({ queryKey: ['service', String(target.id)] })
    queryClient?.invalidateQueries?.({ queryKey: ['services'] })
    messageStore.success(t('serviceWizard.guide.retryRequested'))
  } catch (err) {
    messageStore.error(err?.conflict ? protectionError(err, isEnglish.value) : err?.message || t('common.retry'))
  } finally {
    retryingNow.value = false
  }
}

function roleLabel(role) {
  const key = `serviceCenter.nodeRoles.${role}`
  const translated = t(key)
  return translated === key ? role : translated
}
</script>

<style scoped>
.composer-result {
  container: result / inline-size;
  grid-template-columns: minmax(0, 1fr);
  overflow-wrap: anywhere;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  outline: none;
}

.composer-result__hero {
  line-height: 1.55;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  padding-block: var(--space-2);
}

.composer-result__refresh {
  flex-shrink: 0;
}

.composer-result__refresh > .i-ph-arrow-clockwise { font-size: 1rem; }

.composer-result__hero-icon {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 3rem;
  height: 3rem;
  border-radius: var(--radius-xl);
  font-size: 1.625rem;
  color: var(--color-info-text);
  background: var(--color-info-soft);
}

.composer-result__hero--success .composer-result__hero-icon {
  color: var(--color-success-text);
  background: var(--color-success-soft);
}
.composer-result__hero--warning .composer-result__hero-icon {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
}
.composer-result__hero--danger .composer-result__hero-icon {
  color: var(--color-danger-text);
  background: var(--color-danger-soft);
}

.composer-result__hero-text {
  display: grid;
  flex: 1 1 auto;
  gap: var(--space-1);
  min-width: 0;
}

.composer-result__title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
}

.composer-result__desc {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.composer-result__spinner {
  flex-shrink: 0;
  width: 1.5rem;
  height: 1.5rem;
  border: 2px solid var(--color-border-default);
  border-top-color: var(--color-primary);
  border-radius: var(--radius-full);
  animation: composer-result-spin 0.8s linear infinite;
}

.composer-timeline {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(0, 1fr);
  margin: 0;
  padding: var(--space-2) 0;
  list-style: none;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.composer-timeline__indicator,
.composer-result__access-card,
.composer-result__access,
.composer-result__open,
.composer-result__fix-actions,
.composer-troubleshoot__toggle,
.composer-result__details-toggle {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.composer-timeline__step {
  position: relative;
  display: grid;
  justify-items: center;
  align-content: start;
  text-align: center;
  gap: var(--space-1);
  padding-inline: var(--space-1-5);
  line-height: 1.45;
  min-width: 0;
  --step-size: 1.875rem;
  --step-track: var(--color-border-default);
  --step-ink: var(--color-text-tertiary);
  --step-fill: var(--color-bg-subtle);
}

.composer-timeline__step:not(:last-child)::before {
  position: absolute;
  content: '';
  top: calc(var(--step-size) / 2 - 1px);
  left: calc(50% + var(--step-size) / 2 + var(--space-2));
  width: calc(100% - var(--step-size) - var(--space-4));
  height: 2px;
  background: var(--step-track);
}

.composer-timeline__indicator {
  justify-content: center;
  width: var(--step-size);
  height: var(--step-size);
  border-radius: var(--radius-full);
  color: var(--step-ink);
  background: var(--step-fill);
  font-weight: var(--font-semibold);
  font-size: var(--text-sm);
  margin-bottom: var(--space-1);
}

.composer-timeline__title { font-weight: var(--font-semibold); }
.composer-timeline__detail { color: var(--color-text-secondary); font-size: var(--text-xs); text-wrap: balance; }
.composer-timeline__step--done {
  --step-ink: var(--color-success-text);
  --step-fill: var(--color-success-soft);
  --step-track: var(--color-success-border);
  color: var(--color-text-primary);
}
.composer-timeline__step--active {
  color: var(--color-primary);
  --step-fill: var(--color-primary-50);
  --step-ink: var(--color-primary);
}
.composer-timeline__step--blocked {
  color: var(--color-warning-text);
  --step-fill: var(--color-warning-soft);
  --step-ink: var(--color-warning-text);
}
.composer-timeline__step--failed {
  color: var(--color-danger-text);
  --step-fill: var(--color-danger-soft);
  --step-ink: var(--color-danger-text);
}
.composer-timeline__step--pending { color: var(--color-text-tertiary); }
.composer-timeline__dot-spinner {
  width: 0.875rem;
  height: 0.875rem;
  border: 2px solid color-mix(in srgb, var(--color-primary) 28%, transparent);
  border-top-color: var(--color-primary);
  border-radius: 50%;
  animation: composer-result-spin 0.9s linear infinite;
}

.composer-result__access-card {
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-4);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  padding: var(--space-3) var(--space-4);
}

.composer-result__access :deep(.copy-field__button) {
  width: 2.125rem;
  height: 2.125rem;
  color: var(--color-primary);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  margin-inline-start: var(--space-1);
}
.composer-result__access :deep(.copy-field__button:hover) { background: var(--color-primary-50); }
.composer-result__access :deep(.copy-field__value) { font-size: var(--text-sm); }

.composer-result__access { max-width: 100%; }
.composer-result__access :deep(.copy-field__value),
.composer-result__tools :deep(.copy-field__value) { white-space: normal; overflow-wrap: anywhere; }
.composer-result__open {
  min-height: 2.25rem;
  flex-shrink: 0;
  color: var(--color-primary);
  font-size: var(--text-sm);
  text-decoration: none;
}

.composer-result__open:hover { text-decoration: underline; }
.composer-result__fix,
.composer-result__details-body,
.composer-result__firewall,
.composer-troubleshoot__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
}

.composer-result__fix-actions { flex-wrap: wrap; }

.composer-result__tools {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  column-gap: var(--space-5);
  font-size: var(--text-sm);
}

.composer-troubleshoot { display: contents; }
.composer-result__firewall,
.composer-troubleshoot__body,
.composer-result__details-body {
  grid-column: 1 / -1;
  margin-block: var(--space-2);
  line-height: 1.6;
}

.composer-troubleshoot__body,
.composer-result__details-body { grid-row: 3; }
.composer-troubleshoot__toggle,
.composer-result__details-toggle {
  justify-self: start;
  min-height: 2.25rem;
  padding: var(--space-1) 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  text-align: start;
  font: inherit;
  cursor: pointer;
}
.composer-result__details-toggle { grid-area: 1 / 2; }
.composer-troubleshoot__toggle:hover,
.composer-result__details-toggle:hover,
.composer-result__tools [aria-expanded="true"] { color: var(--color-primary); }
.composer-result__tools button > span[aria-hidden] { flex-shrink: 0; }
.composer-result__tools button { scroll-margin-block-end: 7.5rem; }
.composer-troubleshoot__chevron,
.composer-result__details-chevron {
  display: inline-flex;
  transition: transform var(--duration-fast) var(--ease-default);
}
.composer-troubleshoot__chevron--open,
.composer-result__details-chevron--open { transform: rotate(180deg); }

.composer-troubleshoot__steps {
  margin: 0;
  padding-inline-start: var(--space-5);
  padding-inline-end: var(--space-1);
  color: var(--color-text-secondary);
}
.composer-troubleshoot__steps li + li { margin-top: var(--space-1); }

.composer-result__facts {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-5);
  margin: 0;
}
.composer-result__fact { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: baseline; }
.composer-result__fact dt,
.composer-result__label,
.composer-result__node-roles,
.composer-result__tip {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.6;
}
.composer-result__fact dd { margin: 0; }
.composer-result__mono { font-family: var(--font-mono); }
.composer-result__sublabel { margin: 0 0 var(--space-1); font-size: var(--text-sm); }
.composer-result__nodes { margin: 0; padding: 0; list-style: none; }
.composer-result__node {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-2);
  padding-block: var(--space-2);
}
.composer-result__node + .composer-result__node { border-top: 1px solid var(--color-border-subtle); }
.composer-result__verify { display: grid; min-width: 0; gap: var(--space-1); }

.composer-result__actions {
  position: sticky;
  z-index: 2;
  bottom: calc(-1 * var(--content-inset-bottom, 0px));
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  padding-block: var(--space-3);
  background: var(--color-bg-surface);
}

.composer-result:not(.composer-result--drawer) .composer-result__actions {
  margin-bottom: calc(-1 * var(--section-pad, 0px));
}

.composer-result--drawer .composer-result__actions {
  bottom: calc(-1 * var(--space-5));
  background: var(--color-bg-surface-raised);
}

.composer-result__actions :deep(.btn--ghost) { margin-inline-start: auto; }

@container result (max-width: 32rem) {
  .composer-result__refresh-label { display: none; }
  .composer-result__hero { align-items: flex-start; gap: var(--space-2); }
  .composer-result__hero-icon { width: 2.125rem; height: 2.125rem; font-size: 1.25rem; border-radius: var(--radius-lg); }
  .composer-result__title { font-size: var(--text-base); }
  .composer-result__access-card { display: grid; grid-template-columns: minmax(0, 1fr); padding: var(--space-2-5) var(--space-3); }
  .composer-result__access { flex-wrap: wrap; gap: var(--space-1) var(--space-3); }
  .composer-result__access :deep(.copy-field) { flex: 1 0 min(100%, 12rem); }
  .composer-result__access :deep(.copy-field__value) { font-size: var(--text-xs); }
  .composer-result__actions { gap: var(--space-1-5); padding-block: var(--space-2); }
  .composer-result__actions :deep(.btn) { padding-inline: var(--space-2); }
  .composer-result__actions :deep(.btn--primary) { flex: 1 0 auto; }
}

@container result (max-width: 38rem) {
  .composer-timeline { font-size: var(--text-xs); }
  .composer-timeline__step { --step-size: 1.625rem; padding-inline: var(--space-1); }
  .composer-timeline__detail { display: none; }
  .composer-timeline__title { text-wrap: balance; }
  .composer-result__tools {
    grid-template-columns: minmax(0, 1fr);
    border-top: 1px solid var(--color-border-subtle);
    padding-top: var(--space-2);
  }
  .composer-result__details-toggle,
  .composer-troubleshoot__toggle {
    grid-area: auto;
    width: 100%;
    min-height: 2.625rem;
  }
  .composer-result__details-chevron,
  .composer-troubleshoot__chevron { margin-inline-start: auto; }
  .composer-troubleshoot__body,
  .composer-result__details-body { grid-row: auto; }
}

@container result (max-width: 21rem) {
  .composer-result__actions :deep(.btn--primary) { flex-basis: 100%; }
  .composer-result__node { grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-1); }
  .composer-result__node-roles { grid-area: 2 / 1; }
  .composer-result__node :deep(.status-pill) { grid-area: 1 / 2 / 3; }
}

@media (max-height: 30rem) {
  .composer-result .composer-result__actions { position: static; }
}

@keyframes composer-result-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .composer-result__spinner,
  .composer-timeline__dot-spinner {
    animation: none;
  }
}

@media (max-width: 640px) {
  .composer-result--drawer .composer-result__actions {
    padding-block-end: max(var(--space-3), env(safe-area-inset-bottom, 0px));
    bottom: calc(-1 * max(var(--space-5), env(safe-area-inset-bottom, 0px)));
  }
}
</style>
