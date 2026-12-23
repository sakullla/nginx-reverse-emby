<template>
  <div class="composer-result" data-testid="wizard-step-progress">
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
        <span class="composer-result__hero-icon" :class="heroIcon" aria-hidden="true"></span>
        <div class="composer-result__hero-text">
          <h2 class="composer-result__title">{{ guide.title }}</h2>
          <p class="composer-result__desc" data-testid="wizard-next-steps">{{ guide.text }}</p>
        </div>
      </div>

      <div class="composer-result__access-card">
        <span class="composer-result__label">{{ addressLabel }}</span>
        <div class="composer-result__access">
          <CopyField v-if="access.copy" :value="access.copy" :label="addressLabel" inline />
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
        <div class="composer-result__verify-guide" data-testid="composer-checklist-verify" :data-checklist-state="verificationState">
          <span :class="confirmed ? 'i-ph-check-circle-fill' : 'i-ph-devices'" aria-hidden="true" />
          <div>
            <strong>{{ t('serviceWizard.guide.verifyTitle') }}</strong>
            <p>{{ verificationText }}</p>
            <p v-if="verificationState === 'ready'">{{ t('serviceWizard.guide.verifyNetwork') }}</p>
          </div>
        </div>
      </div>

      <p v-if="reachability && !confirmed" class="composer-result__probe" data-testid="result-probe">
        <span class="i-ph-pulse" aria-hidden="true" />
        {{ t('serviceWizard.guide.probeResult', { result: reachability.label }) }}
      </p>

      <!-- Step-by-step live progress timeline: Saved -> Nodes -> Certificate -> Ready -->
      <ol
        class="composer-timeline"
        :aria-label="t('serviceWizard.progressStep.timeline.aria')"
        data-testid="composer-progress-timeline"
      >
        <li
          v-for="step in timelineSteps"
          :key="step.key"
          class="composer-timeline__step"
          :class="`composer-timeline__step--${step.state}`"
          :data-testid="`composer-step-${step.key}`"
          :data-step-state="step.state"
        >
          <span class="composer-timeline__indicator" aria-hidden="true">
            <span v-if="step.state === 'done'" class="i-ph-check-bold"></span>
            <span v-else-if="step.state === 'failed'" class="i-ph-x-bold"></span>
            <span v-else-if="step.state === 'blocked'" class="i-ph-warning-bold"></span>
            <span v-else-if="step.state === 'active'" class="composer-timeline__dot-spinner"></span>
            <span v-else class="i-ph-minus"></span>
          </span>
          <div class="composer-timeline__body">
            <span class="composer-timeline__title">{{ step.title }}</span>
            <span class="composer-timeline__desc">{{ step.desc }}</span>
          </div>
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
            @click="$emit('view-service', createdService.id)"
          >
            {{ t('serviceWizard.progressStep.timeline.editService') }}
          </BaseButton>
        </div>
      </div>

      <!-- Beginner-friendly readiness checklist -->
      <section
        class="composer-checklist"
        :aria-label="t('serviceWizard.progressStep.checklist.title')"
        data-testid="composer-readiness-checklist"
      >
        <details>
          <summary class="composer-checklist__heading">{{ t('serviceWizard.progressStep.checklist.title') }}</summary>
          <ol class="composer-checklist__list">
            <li
              v-for="item in readinessChecklist"
              :key="item.key"
              class="composer-checklist__item"
              :class="`composer-checklist__item--${item.state}`"
              :data-testid="`composer-checklist-${item.key}`"
              :data-checklist-state="item.state"
            >
              <span class="composer-checklist__icon" aria-hidden="true">
                <span v-if="item.state === 'done'" class="i-ph-check-circle-fill" />
                <span v-else-if="item.state === 'failed'" class="i-ph-warning-circle-fill" />
                <span v-else-if="item.state === 'ready'" class="i-ph-arrow-circle-right-fill" />
                <span v-else class="i-ph-clock" />
              </span>
              <div class="composer-checklist__body">
                <span class="composer-checklist__title">{{ item.title }}</span>
                <span class="composer-checklist__desc">{{ item.desc }}</span>
              </div>
            </li>
          </ol>
        </details>

        <div class="composer-troubleshoot">
          <button
            type="button"
            class="composer-troubleshoot__toggle"
            :aria-expanded="troubleshootOpen ? 'true' : 'false'"
            data-testid="composer-troubleshoot-toggle"
            @click="troubleshootOpen = !troubleshootOpen"
          >
            <span class="i-ph-question" aria-hidden="true" />
            <span>{{ troubleshootOpen ? t('serviceWizard.progressStep.troubleshoot.hide') : t('serviceWizard.progressStep.troubleshoot.toggle') }}</span>
            <span
              class="composer-troubleshoot__chevron i-ph-caret-down"
              :class="{ 'composer-troubleshoot__chevron--open': troubleshootOpen }"
              aria-hidden="true"
            />
          </button>
          <div v-if="firewallCommand" v-show="troubleshootOpen" class="composer-result__firewall" data-testid="composer-result-firewall">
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
                @click="$emit('view-service', createdService.id)"
              >
                {{ t('serviceWizard.progressStep.troubleshoot.openDiagnostics') }}
              </BaseButton>
            </div>
          </div>
        </div>
      </section>

      <!-- Engineering dispatch details collapsed by default -->
      <div class="composer-result__details">
        <button
          type="button"
          class="composer-result__details-toggle"
          :aria-expanded="detailsOpen ? 'true' : 'false'"
          data-testid="result-details-toggle"
          @click="detailsOpen = !detailsOpen"
        >
          <span>{{ detailsOpen ? t('serviceCenter.guide.detailsLess') : t('serviceCenter.guide.details') }}</span>
          <span
            class="composer-result__details-chevron"
            :class="{ 'composer-result__details-chevron--open': detailsOpen }"
            aria-hidden="true"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="6 9 12 15 18 9" />
            </svg>
          </span>
        </button>

        <div v-show="detailsOpen" class="composer-result__details-body" data-testid="result-details-panel">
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
                <StatusPill :status="nodePillStatus(node.state)" :label="nodeStateLabel(node.state)" size="sm" />
              </li>
            </ul>
          </div>
        </div>
      </div>

      <div class="composer-result__actions">
        <BaseButton
          variant="primary"
          data-testid="wizard-view-service"
          @click="$emit('view-service', createdService.id)"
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
  </div>
</template>

<script setup>
import { computed, inject, ref } from 'vue'
import { BaseButton, BaseCallout, CopyField, StatusPill } from '../../base'
import { formatServiceProtocol } from '../../../api/serviceModel'
import * as panelApi from '../../../api'
import { messageStore } from '../../../stores/messages'
import { formatListenErrorSummary } from '../serviceBackendMessages.js'
import { serviceReachability } from '../detail/serviceHealth'
import { safeHttpHref, serviceCanRetry, serviceCertificateInfo, serviceClientAddress, serviceConnectivityCommand, serviceGuidance } from '../list/servicePresenter.js'
import { useI18n } from '../../../i18n'

const props = defineProps({
  submitting: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  result: { type: Object, default: null },
  liveService: { type: Object, default: null },
  agents: { type: Array, default: () => [] },
  inDrawer: { type: Boolean, default: false }
})

defineEmits(['view-service', 'create-another', 'back-to-list', 'back-to-confirm', 'done'])

const { t, locale } = useI18n()
const queryClient = inject('VUE_QUERY_CLIENT', null)
const retryingNow = ref(false)

const createdService = computed(() => props.liveService || props.result?.service || null)
const listenErrorText = computed(() => formatListenErrorSummary(createdService.value?.listen_error, t))
const detailsOpen = ref(false)
const troubleshootOpen = ref(false)

const certificate = computed(() => serviceCertificateInfo(createdService.value || {}, t))
const reachability = computed(() => serviceReachability(createdService.value || {}, t))
const clientStates = ['confirmed', 'unverified', 'stale']
const guide = computed(() => {
  const service = createdService.value || {}
  const status = serviceGuidance(service, t, locale.value)
  // An old client confirmation cannot override missing or contradictory live state.
  if (!clientStates.includes(status.key)) return status
  if (service.listen_error) {
    return { key: 'failure', tone: 'danger', title: t('serviceCenter.guide.failureTitle'), text: listenErrorText.value }
  }
  if (certificate.value.state === 'unknown' || service.nodes?.some(node => !nodeApplied(node))) {
    return { key: 'unknown', tone: 'info', title: t('serviceCenter.guide.unknownTitle'), text: t('serviceCenter.guide.unknownBody') }
  }
  return status
})
const ready = computed(() => clientStates.includes(guide.value.key))
const confirmed = computed(() => guide.value.key === 'confirmed')
const nextLabel = computed(() => {
  if (ready.value) return t('serviceWizard.actions.viewService')
  return guide.value.tone === 'info' ? t('serviceCenter.guide.progress') : t('serviceCenter.guide.troubleshoot')
})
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
  return node?.state === 'applied' && (node.applied_revision ?? 0) >= (node.required_revision ?? 0)
}

const timelineSteps = computed(() => {
  const svc = createdService.value || {}
  const nodes = Array.isArray(svc.nodes) ? svc.nodes : []
  const hasFailedNode = nodes.some((n) => n?.state === 'failed' || n?.state === 'missing')
  const hasBlockedNode = nodes.some((n) => n?.online === false || n?.state === 'offline' || n?.state === 'blocked' || n?.blocked === 'needs_upgrade')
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

const hasBlockedStep = computed(() => timelineSteps.value.some((step) => step.state === 'failed' || step.state === 'blocked'))
const canRetryNow = computed(() => serviceCanRetry(createdService.value))
const firewallCommand = computed(() => {
  const rem = (createdService.value?.remediations || []).find((item) => item?.id === 'copy_firewall_command' && item?.command)
  return rem?.command || ''
})

const verificationState = computed(() => {
  if (confirmed.value) return 'done'
  if (ready.value) return 'ready'
  return hasBlockedStep.value ? 'failed' : 'pending'
})

const verificationText = computed(() => {
  if (confirmed.value) return t('serviceWizard.progressStep.checklist.verifyConfirmedDesc')
  if (!ready.value) return t(hasBlockedStep.value ? 'serviceWizard.guide.verifyBlocked' : 'serviceWizard.progressStep.checklist.verifyWaitingDesc')
  const { kind, entry = {} } = createdService.value
  if (kind === 'web') return t('serviceWizard.progressStep.checklist.verifyWebReadyDesc')
  if (entry.listen_mode === 'proxy') return t('serviceWizard.guide.verifyProxy')
  if (entry.listen_mode === 'tls_sni') return t('serviceWizard.guide.verifySni')
  const protocol = entry.protocol === 'udp' ? 'verifyUdp' : entry.protocol === 'tcp_udp' ? 'verifyBoth' : ''
  const test = protocol ? t('serviceWizard.guide.' + protocol) : t('serviceWizard.progressStep.checklist.verifyPortReadyDesc')
  return Number(entry.listen_port_end) > Number(entry.listen_port) ? test + ' ' + t('serviceWizard.guide.verifyRange') : test
})

const readinessChecklist = computed(() => {
  const svc = createdService.value || {}
  const isWeb = svc.kind === 'web'
  const nodesStep = timelineSteps.value.find((s) => s.key === 'nodes')
  const certStep = timelineSteps.value.find((s) => s.key === 'cert')

  const networkState = svc.listen_error
    ? 'failed'
    : confirmed.value
      ? 'done'
      : 'ready'

  let middleItem
  if (isHttpsEntry.value) {
    const cs = certStep?.state || 'pending'
    middleItem = {
      key: 'cert',
      state: cs === 'done' ? 'done' : cs === 'failed' ? 'failed' : 'pending',
      title: t('serviceWizard.progressStep.checklist.certTitle'),
      desc: cs === 'done'
        ? t('serviceWizard.progressStep.checklist.certReadyDesc')
        : cs === 'failed'
          ? t('serviceWizard.progressStep.checklist.certFailedDesc')
          : certStep?.desc || t('serviceWizard.progressStep.checklist.certPendingDesc')
    }
  } else {
    const ns = nodesStep?.state || 'pending'
    middleItem = {
      key: 'sync',
      state: ns === 'done' ? 'done' : (ns === 'failed' || ns === 'blocked') ? 'failed' : 'pending',
      title: t('serviceWizard.progressStep.checklist.syncTitle'),
      desc: ns === 'done'
        ? t('serviceWizard.progressStep.checklist.syncDoneDesc')
        : (ns === 'failed' || ns === 'blocked')
          ? t('serviceWizard.progressStep.checklist.syncFailedDesc')
          : t('serviceWizard.progressStep.checklist.syncPendingDesc')
    }
  }

  return [
    {
      key: 'network',
      state: networkState,
      title: t(isWeb ? 'serviceWizard.progressStep.checklist.dnsFirewallWebTitle' : 'serviceWizard.progressStep.checklist.dnsFirewallPortTitle'),
      desc: t(isWeb ? 'serviceWizard.progressStep.checklist.dnsFirewallWebDesc' : 'serviceWizard.progressStep.checklist.dnsFirewallPortDesc')
    },
    middleItem
  ]
})

const troubleshootSteps = computed(() => {
  const isWeb = createdService.value?.kind === 'web'
  const prefix = isWeb ? 'serviceWizard.progressStep.troubleshoot.webStep' : 'serviceWizard.progressStep.troubleshoot.portStep'
  return [1, 2, 3, 4].map((n) => t(`${prefix}${n}`))
})

async function handleRetry() {
  if (!createdService.value?.id || retryingNow.value) return
  const retryFn = typeof panelApi.retryService === 'function' ? panelApi.retryService : null
  if (!retryFn) return
  retryingNow.value = true
  try {
    await retryFn(createdService.value.id)
    queryClient?.invalidateQueries?.({ queryKey: ['service', String(createdService.value.id)] })
    queryClient?.invalidateQueries?.({ queryKey: ['services'] })
    messageStore.success(t('serviceCenter.actions.retry'))
  } catch (err) {
    messageStore.error(err?.message || t('common.retry'))
  } finally {
    retryingNow.value = false
  }
}

function roleLabel(role) {
  const key = `serviceCenter.nodeRoles.${role}`
  const translated = t(key)
  return translated === key ? role : translated
}

function nodePillStatus(state) {
  if (state === 'applied') return 'active'
  if (state === 'blocked') return 'blocked'
  if (state === 'failed') return 'failed'
  if (state === 'offline') return 'offline'
  return 'pending'
}

function nodeStateLabel(state) {
  if (state === 'applied') return t('serviceWizard.progressStep.nodeApplied')
  if (state === 'blocked') return t('serviceWizard.progressStep.nodeBlocked')
  if (state === 'failed') return t('serviceWizard.progressStep.nodeFailed')
  if (state === 'offline') return t('serviceWizard.progressStep.nodeOffline')
  return t('serviceWizard.progressStep.nodePending')
}
</script>

<style scoped>
.composer-result {
  grid-template-columns: minmax(0, 1fr);
  overflow-wrap: anywhere;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.composer-result__hero {
  line-height: 1.55;
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-info-50);
}

.composer-result__hero--success { background: var(--color-success-50); }
.composer-result__hero--warning { background: var(--color-warning-50); }
.composer-result__hero--danger { background: var(--color-danger-50); }

.composer-result__hero-icon {
  flex-shrink: 0;
  width: 2rem;
  height: 2rem;
  color: var(--color-info-text);
}

.composer-result__hero--success .composer-result__hero-icon { color: var(--color-success-text); }
.composer-result__hero--warning .composer-result__hero-icon { color: var(--color-warning-text); }
.composer-result__hero--danger .composer-result__hero-icon { color: var(--color-danger-text); }

.composer-result__hero-text {
  display: grid;
  flex: 1 1 auto;
  gap: 2px;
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
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-2-5);
  margin: 0;
  padding: var(--space-3-5);
  list-style: none;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.composer-timeline__step {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  min-width: 0;
}

.composer-timeline__indicator {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: 0.72rem;
  margin-top: 1px;
}

.composer-timeline__step--done .composer-timeline__indicator {
  border-color: var(--color-success-border);
  background: var(--color-success-soft, var(--color-success-50));
  color: var(--color-success-text);
}

.composer-timeline__step--active .composer-timeline__indicator {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.composer-timeline__step--blocked .composer-timeline__indicator {
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.composer-timeline__step--failed .composer-timeline__indicator {
  border-color: var(--color-danger-border);
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.composer-timeline__dot-spinner {
  width: 0.75rem;
  height: 0.75rem;
  border: 2px solid color-mix(in srgb, var(--color-primary) 28%, transparent);
  border-top-color: var(--color-primary);
  border-radius: var(--radius-full);
  animation: composer-result-spin 0.8s linear infinite;
}

.composer-timeline__body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.composer-timeline__title {
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.composer-timeline__step--skipped .composer-timeline__title,
.composer-timeline__step--pending .composer-timeline__title {
  color: var(--color-text-secondary);
}

.composer-timeline__desc {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.composer-result__fix {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.composer-result__fix-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.composer-result__firewall {
  display: grid;
  gap: var(--space-1);
}

.composer-result__access-card {
  grid-template-columns: minmax(0, 1fr);
  display: grid;
  gap: var(--space-1-5);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.composer-result__probe {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.composer-result__verify-guide {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  margin-top: var(--space-2);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
}

.composer-result__verify-guide > span {
  flex-shrink: 0;
  color: var(--color-primary);
  font-size: 1.125rem;
}

.composer-result__verify-guide strong {
  color: var(--color-text-primary);
}

.composer-result__verify-guide p {
  margin: var(--space-1) 0 0;
}

.composer-result__facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3) var(--space-4);
  margin: 0;
}

.composer-result__fact {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.composer-result__fact dt,
.composer-result__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.composer-result__fact dd {
  min-width: 0;
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.composer-result__access {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.composer-result__open {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.composer-result__open:hover {
  text-decoration: underline;
}

.composer-result__mono {
  font-family: var(--font-mono);
}

.composer-result__block {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.composer-result__sublabel {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.composer-result__details {
  grid-template-columns: minmax(0, 1fr);
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.composer-checklist {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  min-width: 0;
}

.composer-checklist__heading {
  cursor: pointer;
  font-weight: var(--font-semibold);
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.composer-checklist__list {
  display: grid;
  gap: var(--space-2-5);
  margin: var(--space-3) 0 0;
  padding: 0;
  list-style: none;
}

.composer-checklist__item {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  min-width: 0;
}

.composer-checklist__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.125rem;
  height: 1.125rem;
  margin-top: 2px;
  color: var(--color-text-tertiary);
}

.composer-checklist__item--done .composer-checklist__icon {
  color: var(--color-success-text, var(--color-success));
}

.composer-checklist__item--ready .composer-checklist__icon {
  color: var(--color-primary);
}

.composer-checklist__item--failed .composer-checklist__icon {
  color: var(--color-danger-text, var(--color-danger));
}

.composer-checklist__body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.composer-checklist__title {
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.composer-checklist__desc {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.composer-troubleshoot {
  display: grid;
  gap: var(--space-2);
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.composer-troubleshoot__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  width: fit-content;
  padding: var(--space-1) 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.composer-troubleshoot__toggle:hover {
  text-decoration: underline;
}

.composer-troubleshoot__toggle:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  border-radius: var(--radius-sm);
}

.composer-troubleshoot__chevron {
  width: 0.85rem;
  height: 0.85rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.composer-troubleshoot__chevron--open {
  transform: rotate(180deg);
}

.composer-troubleshoot__body {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.composer-troubleshoot__steps {
  display: grid;
  gap: var(--space-1-5);
  margin: 0;
  padding-left: var(--space-4);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.composer-troubleshoot__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.composer-result__details-toggle {
  min-height: 2rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  cursor: pointer;
}

.composer-result__details-toggle:hover {
  color: var(--color-text-primary);
}

.composer-result__details-chevron {
  display: inline-flex;
  transition: transform var(--duration-fast) var(--ease-default);
}

.composer-result__details-chevron--open {
  transform: rotate(180deg);
}

.composer-result__details-body {
  grid-template-columns: minmax(0, 1fr);
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.composer-result__nodes {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
}

.composer-result__node {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) 0;
}

.composer-result__node + .composer-result__node {
  border-top: 1px solid var(--color-border-subtle);
}

.composer-result__node-name {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.composer-result__node-roles {
  flex: 1 1 auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.composer-result__verify {
  display: grid;
  gap: var(--space-1);
}

.composer-result__tip {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.composer-result__tip > span {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  margin-top: 0.2rem;
  color: var(--color-text-tertiary);
}

.composer-result__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2-5);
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

@media (max-width: 760px) {
  .composer-timeline {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .composer-timeline {
    grid-template-columns: minmax(0, 1fr);
  }

  .composer-result__facts {
    grid-template-columns: minmax(0, 1fr);
  }

  .composer-result__hero {
    flex-wrap: wrap;
  }
}
</style>
