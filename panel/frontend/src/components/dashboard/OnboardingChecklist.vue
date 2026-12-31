<template>
  <section
    v-if="visible"
    ref="guide"
    tabindex="-1"
    class="onboarding"
    data-testid="onboarding-checklist"
    :aria-label="t('overview.onboarding.ariaLabel')"
  >
    <header class="onboarding__header">
      <ol class="onboarding__steps" :aria-label="t('overview.onboarding.ariaLabel')">
        <li
          v-for="item in stepItems"
          :key="item.step"
          :aria-current="item.current ? 'step' : undefined"
          :aria-label="item.done ? item.label + ' · ' + t('overview.onboarding.done') : item.label"
          class="onboarding__step"
          :class="{ 'onboarding__step--done': item.done }"
          :data-testid="`onboarding-step-label-${item.step}`"
        >
          <span class="onboarding__step-num" aria-hidden="true">
            <span v-if="item.done" class="i-ph-check-bold"></span>
            <template v-else>{{ item.step }}</template>
          </span>
          <span class="onboarding__step-text">{{ item.label }}</span>
        </li>
      </ol>
      <BaseButton variant="ghost" size="sm" data-testid="onboarding-dismiss" @click="dismiss">
        {{ allDone ? t('overview.onboarding.close') : t('overview.onboarding.skip') }}
      </BaseButton>
    </header>

    <div class="onboarding__stage" aria-live="polite">
      <div v-if="currentStep === 1" class="onboarding__node" data-testid="onboarding-step-node">
        <span class="onboarding__state-badge" aria-hidden="true">
          <span class="onboarding__state-icon" :class="issueIcon"></span>
        </span>
        <h2>{{ t(`overview.onboarding.${nodeIssue}Title`) }}</h2>
        <strong v-if="issueNode" class="onboarding__node-name">{{ issueNode.name || issueNode.id }}</strong>
        <p>{{ t(nodeIssue === 'join' && !canJoin ? 'overview.joinRequiresAdmin' : `overview.onboarding.${nodeIssue}Hint`) }}</p>
        <div class="onboarding__actions">
          <BaseButton v-if="nodeIssue !== 'join' || canJoin" :to="nodeTarget" :variant="secondary ? 'secondary' : 'primary'" data-testid="onboarding-add-node">
            {{ t(`overview.onboarding.${nodeIssue}Action`) }}
            <span class="i-ph-arrow-right" aria-hidden="true"></span>
          </BaseButton>
          <BaseButton variant="secondary" :loading="refreshing" data-testid="onboarding-refresh" @click="emit('refresh')">
            <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
            {{ t('overview.onboarding.recheck') }}
          </BaseButton>
        </div>
      </div>
      <div v-else-if="currentStep === 2" data-testid="onboarding-step-service">
        <h2>{{ t('overview.onboarding.stepServiceTitle') }}</h2>
        <p>{{ t('overview.onboarding.stepServiceHint') }}</p>
      </div>
      <div v-else-if="currentStep === 3" data-testid="onboarding-step-verify">
        <h2>{{ canVerify || !publication ? t('overview.onboarding.stepVerifyTitle') : publication.guide.title }}</h2>
        <p v-if="canVerify">{{ t(firstService.kind === 'port' ? 'overview.onboarding.verifyPort' : 'overview.onboarding.stepVerifyHint') }}</p>
        <p v-else-if="publication">{{ publication.guide.text }}</p>
        <div v-if="firstService" class="onboarding__entry" data-testid="onboarding-entry">
          <strong>{{ serviceDisplayName(firstService, t) }}</strong>
          <CopyField
            v-if="canVerify && entryAddress.copy"
            :value="entryAddress.copy"
            :label="t('serviceWizard.progressStep.accessUrlLabel')"
          />
          <span v-else-if="canVerify && entryAddress.display">{{ entryAddress.display }}</span>
        </div>
        <div class="onboarding__actions">
          <BaseButton
            v-if="firstWebUrl"
            :href="firstWebUrl"
            :variant="secondary ? 'secondary' : 'primary'"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="onboarding-open-entry"
          >
            {{ t('overview.onboarding.stepVerifyOpen') }}
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </BaseButton>
          <BaseButton
            :to="inspectTarget"
            :variant="firstWebUrl || secondary ? 'secondary' : 'primary'"
            data-testid="onboarding-inspect-service"
          >
            {{ inspectLabel }}
          </BaseButton>
          <BaseButton v-if="canVerify" variant="ghost" data-testid="onboarding-verify-done" @click="markVerifyDone">
            {{ t('overview.onboarding.stepVerifyConfirm') }}
          </BaseButton>
          <BaseButton v-if="canVerify" to="/notifications" variant="ghost" data-testid="onboarding-config-alerts">
            <span class="i-ph-bell-ringing" aria-hidden="true"></span>
            {{ t('overview.onboarding.alertAction') }}
          </BaseButton>
        </div>
      </div>
      <div v-else data-testid="onboarding-completed-banner">
        <span class="onboarding__state-badge onboarding__state-badge--success" aria-hidden="true">
          <span class="onboarding__state-icon i-ph-check-circle-fill"></span>
        </span>
        <h2>{{ t('overview.onboarding.stepVerifyConfirmed') }}</h2>
        <p>{{ t('overview.onboarding.completedBanner') }}</p>
        <div class="onboarding__actions">
          <BaseButton to="/notifications" variant="secondary" size="sm" data-testid="onboarding-config-alerts">
            <span class="i-ph-bell-ringing" aria-hidden="true"></span>
            {{ t('overview.onboarding.alertAction') }}
          </BaseButton>
        </div>
      </div>
    </div>

    <div v-if="currentStep === 2" class="onboarding__choices">
      <article
        v-for="choice in scenarios"
        :key="choice.id"
        class="scenario"
        :class="'scenario--' + choice.id"
        :data-testid="`onboarding-scenario-${choice.id}`"
      >
        <span class="scenario__art">
          <ServiceScenarioArt :kind="choice.id" />
        </span>
        <h3>{{ t(`overview.onboarding.${choice.id}Title`) }}</h3>
        <p>{{ t(`overview.onboarding.${choice.id}Desc`) }}</p>
        <BaseButton
          :to="{ path: '/services/new', query: choice.query }"
          variant="ghost"
          class="scenario__action"
          :aria-label="t(`overview.onboarding.${choice.id}Action`)"
          :data-testid="`onboarding-add-${choice.id}`"
        >
          <span class="scenario__action-label">{{ t(`overview.onboarding.${choice.id}Action`) }}</span>
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </article>
      <div v-if="canJoin" class="onboarding__remote">
        <span class="i-ph-hard-drives" aria-hidden="true"></span>
        <span>{{ t('overview.onboarding.remoteHint') }}</span>
        <BaseButton to="/agents" variant="ghost" size="sm" data-testid="dashboard-quick-nodes">
          {{ t('overview.onboarding.joinAction') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { serviceAccessConfirmed } from './fleetQueries'
import BaseButton from '../base/BaseButton.vue'
import CopyField from '../base/CopyField.vue'
import ServiceScenarioArt from '../service/ServiceScenarioArt.vue'
import { serviceClientAddress, serviceDisplayName, servicePublicationState } from '../service/list/servicePresenter'
import { serviceDetailLocation } from '../service/detail/serviceContext.js'
import { messageStore } from '../../stores/messages'
import {
  dismissOnboardingChecklist,
  normalizeOnboardingState,
  useOnboardingPreference
} from './onboardingState'

const emit = defineEmits(['refresh', 'dismiss'])
const props = defineProps({
  agents: { type: Array, default: () => [] },
  services: { type: Array, default: () => [] },
  // Optional total from /dashboard/attention when full service list isn't passed.
  servicesTotal: { type: Number, default: null },
  // Online node count from server counts; when set, `agents` is not needed.
  onlineAgentCount: { type: Number, default: null },
  nodeIssue: { type: String, default: '' },
  issueNode: { type: Object, default: null },
  issueFilter: { type: String, default: '' },
  secondary: Boolean,
  canJoin: { type: Boolean, default: true },
  refreshing: { type: Boolean, default: false },
  loaded: { type: Boolean, default: false }
})

const scenarios = [
  { id: 'media', query: { kind: 'web', template: 'webEmby' } },
  { id: 'web', query: { kind: 'web' } },
  { id: 'port', query: { kind: 'port' } }
]

const { t, locale } = useI18n()
const guide = ref(null)
const pref = useOnboardingPreference()
const state = computed(() => normalizeOnboardingState(pref.value))

const onlineAgentCount = computed(() => (
  props.onlineAgentCount != null
    ? props.onlineAgentCount
    : (Array.isArray(props.agents) ? props.agents : []).filter((agent) => agent?.status === 'online').length
))
const nodeIssue = computed(() => props.nodeIssue || (
  onlineAgentCount.value > 0 ? '' : props.agents.length ? 'offline' : 'join'
))
const hasOnlineAgent = computed(() => !nodeIssue.value)
const nodeTarget = computed(() => {
  if (props.issueNode?.id) return `/agents/${encodeURIComponent(props.issueNode.id)}`
  if (nodeIssue.value === 'offline') return '/agents?status=offline'
  if (nodeIssue.value === 'upgrade') return '/agents?status=upgrade'
  if (props.issueFilter) return `/agents?status=${encodeURIComponent(props.issueFilter)}`
  return '/agents'
})
const issueIcon = computed(() => ({
  offline: 'i-ph-wifi-slash',
  upgrade: 'i-ph-arrow-circle-up',
  join: 'i-ph-hard-drives',
  check: 'i-ph-plugs'
})[nodeIssue.value])

const agentServiceCount = computed(() =>
  (Array.isArray(props.agents) ? props.agents : []).reduce((sum, agent) => {
    if (agent?.services_count && typeof agent.services_count === 'object') {
      return sum + (Number(agent.services_count.web) || 0) + (Number(agent.services_count.port) || 0)
    }
    return sum + (Number(agent?.http_rules_count) || 0) + (Number(agent?.l4_rules_count) || 0)
  }, 0)
)

const serviceCount = computed(() => {
  const listCount = Array.isArray(props.services) ? props.services.length : 0
  if (Number.isFinite(props.servicesTotal)) return props.servicesTotal
  return Math.max(listCount, agentServiceCount.value)
})

const hasServices = computed(() => serviceCount.value > 0)

const hasConfirmedService = computed(() => props.services.some(serviceAccessConfirmed))

const verifyCompleted = computed(() => hasServices.value && (hasConfirmedService.value || state.value.verifyDone))

const publication = computed(() => {
  if (currentStep.value !== 3) return null
  let fallback = null
  for (const service of props.services) {
    if (!service?.id) continue
    const candidate = { service, ...servicePublicationState(service, t, locale.value) }
    if (candidate.ready) return candidate
    fallback ||= candidate
  }
  return fallback
})
const firstService = computed(() => publication.value?.service)
const canVerify = computed(() => Boolean(publication.value?.ready))
const entryAddress = computed(() => canVerify.value
  ? serviceClientAddress(firstService.value, props.agents, t)
  : { copy: '', display: '' })
const firstWebUrl = computed(() => firstService.value?.kind === 'web' ? entryAddress.value.copy : '')
const needsDiagnostics = computed(() => ['danger', 'warning'].includes(publication.value?.guide.tone))
const inspectTarget = computed(() => {
  const id = firstService.value?.id
  if (!id) return '/services'
  if (canVerify.value) return serviceDetailLocation(id, 'diagnostics', 'client')
  return serviceDetailLocation(id, needsDiagnostics.value ? 'diagnostics' : undefined)
})
const inspectLabel = computed(() => {
  if (!firstService.value) return t('overview.onboarding.selectService')
  if (canVerify.value) return t('serviceWizard.guide.recordVerification')
  return t(needsDiagnostics.value ? 'serviceCenter.guide.troubleshoot' : 'overview.onboarding.stepVerifyInspect')
})

const allDone = computed(() => hasOnlineAgent.value && verifyCompleted.value)

const stepItems = computed(() => [
  {
    step: 1,
    label: hasOnlineAgent.value && onlineAgentCount.value > 0
      ? t('overview.onboarding.stepNodeReady', { count: onlineAgentCount.value }, onlineAgentCount.value)
      : t('overview.onboarding.stepLabels.node'),
    done: hasOnlineAgent.value,
    current: currentStep.value === 1
  },
  { step: 2, label: t('overview.onboarding.stepLabels.service'), done: hasServices.value, current: currentStep.value === 2 },
  { step: 3, label: t('overview.onboarding.stepLabels.verify'), done: verifyCompleted.value, current: currentStep.value === 3 }
])

// The first unfinished step is highlighted and carries the primary action.
const currentStep = computed(() => {
  if (!hasOnlineAgent.value) return 1
  if (!hasServices.value) return 2
  if (!verifyCompleted.value) return 3
  return 0
})

const visible = computed(() => {
  if (!props.loaded || !state.value.started || state.value.dismissed) return false
  if (allDone.value && !state.value.reopened) return false
  return true
})

function updateState(patch) {
  pref.value = { ...state.value, ...patch }
}

// Auto-start once on a fresh instance with zero services.
watch(
  () => [props.loaded, hasServices.value],
  () => {
    if (props.loaded && !state.value.started && !hasServices.value) {
      updateState({ started: true })
    }
  },
  { immediate: true }
)

watch(visible, async (isVisible) => {
  if (!isVisible || !state.value.reopened) return
  await nextTick()
  guide.value?.scrollIntoView?.({ block: 'start' })
  guide.value?.focus({ preventScroll: true })
}, { immediate: true })

function dismiss() {
  dismissOnboardingChecklist(pref)
  emit('dismiss')
}

function markVerifyDone() {
  if (!canVerify.value) return
  updateState({ verifyDone: true, reopened: false })
  messageStore.success(t('overview.onboarding.stepVerifyConfirmed'))
  emit('dismiss')
}
</script>

<style scoped>
.onboarding {
  --guide-pad: clamp(var(--space-4), 2.2vw, var(--space-8));
  position: relative;
  container-type: inline-size;
  min-width: 0;
  padding: var(--guide-pad);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  overflow: hidden;
  box-sizing: border-box;
  scroll-margin-block: var(--space-4);
}

.onboarding:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.onboarding__node-name { overflow-wrap: anywhere; }

.onboarding__header,
.onboarding__steps,
.onboarding__step,
.onboarding__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.onboarding__header {
  justify-content: space-between;
  padding-bottom: var(--space-5);
  margin-bottom: var(--space-6);
  border-bottom: 1px solid var(--color-border-subtle);
}
.onboarding__header .btn { padding-inline: var(--space-2); color: var(--color-text-tertiary); }
.onboarding__header .btn:hover { color: var(--color-text-primary); }
.onboarding__steps { list-style: none; padding: 0; margin: 0; gap: var(--space-3); }
.onboarding__step {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}
.onboarding__step + .onboarding__step::before {
  content: '';
  height: 1px;
  width: clamp(1.25rem, 4cqi, 3rem);
  margin-right: var(--space-1);
  background: var(--color-border-default);
}
.onboarding__step--done + .onboarding__step::before {
  background: var(--color-success-mark);
}
.onboarding__step-num {
  display: grid;
  place-items: center;
  width: 1.625rem;
  height: 1.625rem;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  font-weight: var(--font-semibold);
  border-radius: var(--radius-full);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
}
.onboarding__step[aria-current] { color: var(--color-text-primary); font-weight: var(--font-semibold); }
.onboarding__step[aria-current] .onboarding__step-num {
  background: var(--color-button-bg);
  border-color: var(--color-button-bg);
  color: var(--color-button-ink);
}
.onboarding__step--done .onboarding__step-num {
  color: var(--color-success-text);
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
}
.onboarding__step--done .onboarding__step-text { color: var(--color-text-secondary); }

.onboarding__stage { min-width: 0; overflow-wrap: break-word; word-break: normal; }
.onboarding__stage h2 {
  margin: 0;
  font-size: clamp(var(--text-xl), 2.4cqi, 1.625rem);
  font-weight: var(--font-semibold);
  line-height: 1.35;
  letter-spacing: var(--tracking-tight);
}
.onboarding__stage p,
.scenario p {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
  overflow-wrap: break-word;
  word-break: normal;
}
.onboarding__stage p { margin-top: var(--space-1); max-width: 72ch; text-wrap: pretty; }
.scenario p { text-wrap: balance; }
.onboarding__state-badge {
  display: inline-grid;
  place-items: center;
  width: 2.25rem;
  height: 2.25rem;
  margin-bottom: var(--space-2-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  color: var(--color-primary);
}
.onboarding__state-badge--success {
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
  color: var(--color-success-text);
}
.onboarding__state-icon { display: block; font-size: 1.25rem; }
.onboarding__actions { flex-wrap: wrap; margin-top: var(--space-4); }
.onboarding__entry {
  display: grid;
  max-width: 36rem;
  gap: var(--space-1-5);
  margin-top: var(--space-3-5);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  overflow-wrap: break-word;
  word-break: normal;
}
.onboarding__entry strong { font-weight: var(--font-semibold); }
.onboarding__entry > span { color: var(--color-text-secondary); }
.onboarding__entry :deep(.copy-field__value) { white-space: normal; overflow-wrap: break-word; word-break: normal; }

.onboarding__choices {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4);
  margin-top: var(--space-6);
}
.scenario {
  --scene-tone: var(--color-art-media);
  --scene-pad: clamp(var(--space-4), 2cqi, var(--space-6));
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-2);
  min-width: 0;
  padding: 0 var(--scene-pad) var(--space-4);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  transition: border-color var(--duration-normal) var(--ease-default);
}

.scenario--web { --scene-tone: var(--color-art-web); }
.scenario--port { --scene-tone: var(--color-art-port); }

.scenario:hover, .scenario:focus-within {
  border-color: color-mix(in srgb, var(--scene-tone) 55%, var(--color-bg-surface));
}

.scenario__art {
  display: grid;
  align-self: stretch;
  justify-items: center;
  padding: var(--space-3);
  margin: 0 calc(-1 * var(--scene-pad)) var(--space-2);
  background: linear-gradient(135deg,
    color-mix(in srgb, var(--scene-tone) 7%, var(--color-bg-surface)),
    color-mix(in srgb, var(--scene-tone) 13%, var(--color-bg-surface)));
  border-radius: calc(var(--radius-card) - 1px) calc(var(--radius-card) - 1px) 0 0;
}

.scenario__art .service-art {
  width: clamp(9rem, 18cqi, 12rem);
  transition: transform var(--duration-slow) var(--ease-default);
}

.scenario:is(:hover, :focus-within) .service-art { transform: translateY(-3px); }

.scenario h3 {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  line-height: 1.4;
}

.scenario .scenario__action {
  position: static;
  margin-top: auto;
  padding: var(--space-1-5) 0 0;
  border: 0;
  color: var(--color-primary);
  background: transparent;
  box-shadow: none;
  min-height: 1.75rem;
  font-weight: var(--font-medium);
  transform: none;
}
.scenario__action::after { content: ''; position: absolute; inset: 0; border-radius: var(--radius-lg); }
.scenario__action .i-ph-arrow-right {
  font-size: 0.9375rem;
  transition: transform var(--duration-fast) var(--ease-default);
}
.scenario:hover .scenario__action .i-ph-arrow-right { transform: translateX(3px); }
.scenario__action:focus-visible { outline: none; }
.scenario__action:focus-visible::after { box-shadow: var(--shadow-focus); }

.onboarding__remote {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}
.onboarding__remote > span:first-child { font-size: 1rem; flex-shrink: 0; color: var(--color-text-muted); }
.onboarding__remote .btn { color: var(--color-primary); margin-left: auto; flex-shrink: 0; padding-inline: var(--space-2); }

@container (max-width: 770px) {
  .onboarding__choices {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2-5);
    margin-top: var(--space-3-5);
  }
  .scenario {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--space-1) var(--space-3);
    padding: var(--space-3);
  }
  .scenario__art {
    grid-area: 1 / 1 / 3 / 2;
    align-self: center;
    margin: 0;
    padding: var(--space-1);
    border-radius: var(--radius-control);
  }
  .scenario__art .service-art { width: clamp(4rem, 14cqi, 6rem); }
  .scenario h3 { grid-area: 1 / 2; font-size: var(--text-sm); }
  .scenario p { grid-area: 2 / 2; line-height: 1.45; }
  .scenario .scenario__action { grid-area: 1 / 3 / 3 / 4; margin: 0; padding: 0; }
}
@container (max-width: 610px) {
  .onboarding__steps, .onboarding__step { gap: var(--space-1-5); }
  .onboarding__step { font-size: var(--text-xs); }
  .onboarding__step + .onboarding__step::before { width: 1rem; margin-right: 0; }
  .scenario__action-label { display: none; }
}
@container (max-width: 470px) {
  .onboarding__header { padding-bottom: var(--space-3); margin-bottom: var(--space-3-5); gap: var(--space-1); }
  .onboarding__header .btn { padding-inline: var(--space-1); font-size: var(--text-xs); }
  .onboarding__step:not([aria-current]) .onboarding__step-text { display: none; }
  .onboarding__step + .onboarding__step::before { width: clamp(0.5rem, 5cqi, 1rem); }
  .onboarding__stage p { margin-top: var(--space-1-5); }
  .scenario { gap: var(--space-1-5) var(--space-2-5); padding: var(--space-3); }
  .scenario__art .service-art { width: 3.75rem; }
  .scenario h3 { font-size: var(--text-sm); }
  .scenario p { grid-area: 2 / 2 / 3 / -1; font-size: var(--text-xs); }
  .scenario .scenario__action { grid-row: 1; }
  .onboarding__remote { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--space-1) var(--space-2); align-items: start; }
  .onboarding__remote > span:first-child { margin-top: 2px; }
  .onboarding__remote .btn { grid-column: 2; margin-left: 0; justify-self: start; padding-inline: 0; }
}
@container (max-width: 295px) {
  .onboarding__step .onboarding__step-text { display: none; }
  .scenario__art { grid-row: 1; padding: 0; }
  .scenario p { grid-column: 1 / -1; }
}

@media (max-width: 640px) {
  .onboarding__actions .btn { min-height: 2.5rem; flex: 1 1 auto; }
}
</style>
