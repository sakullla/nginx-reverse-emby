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
        <p>{{ t(`overview.onboarding.${nodeIssue}Hint`) }}</p>
        <div class="onboarding__actions">
          <BaseButton :to="nodeTarget" data-testid="onboarding-add-node">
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
            target="_blank"
            rel="noopener noreferrer"
            data-testid="onboarding-open-entry"
          >
            {{ t('overview.onboarding.stepVerifyOpen') }}
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </BaseButton>
          <BaseButton
            :to="inspectTarget"
            :variant="firstWebUrl ? 'secondary' : 'primary'"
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
        <span class="scenario__icon" aria-hidden="true"><span :class="choice.icon"></span></span>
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
      <div class="onboarding__remote">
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
  refreshing: { type: Boolean, default: false },
  loaded: { type: Boolean, default: false }
})

const scenarios = [
  { id: 'media', icon: 'i-ph-film-strip', query: { kind: 'web', template: 'webEmby' } },
  { id: 'web', icon: 'i-ph-globe', query: { kind: 'web' } },
  { id: 'port', icon: 'i-ph-game-controller', query: { kind: 'port' } }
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
const nodeTarget = computed(() => nodeIssue.value === 'offline' ? '/agents?status=offline' : '/agents')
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
  { step: 1, label: t('overview.onboarding.stepLabels.node'), done: hasOnlineAgent.value, current: currentStep.value === 1 },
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
  --guide-pad: clamp(var(--space-4-5), 2.25vw, var(--space-6));
  position: relative;
  container-type: inline-size;
  min-width: 0;
  padding: var(--guide-pad);
  background: var(--color-bg-surface);
  background-image:
    radial-gradient(42rem 16rem at 100% 0%, color-mix(in srgb, var(--color-chart-1) 13%, transparent), transparent 70%),
    radial-gradient(28rem 12rem at 0% 100%, color-mix(in srgb, var(--color-chart-2) 8%, transparent), transparent 72%);
  border: 1px solid color-mix(in srgb, var(--color-primary-200) 65%, var(--color-border-default));
  border-radius: var(--radius-2xl);
  box-shadow: var(--shadow-md);
  overflow: hidden;
  box-sizing: border-box;
  scroll-margin-block: var(--space-4);
}

.onboarding::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 3px;
  background: var(--gradient-brand);
  opacity: 0.85;
  pointer-events: none;
}

.onboarding:focus-visible { outline: none; box-shadow: var(--shadow-focus); }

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
  padding-bottom: var(--space-4);
  margin-bottom: var(--space-5);
  border-bottom: 1px solid var(--color-border-subtle);
}
.onboarding__header .btn { padding-inline: var(--space-2); color: var(--color-text-tertiary); }
.onboarding__header .btn:hover { color: var(--color-primary); }
.onboarding__steps { list-style: none; padding: 0; margin: 0; gap: var(--space-3); }
.onboarding__step {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}
.onboarding__step + .onboarding__step::before {
  content: '';
  height: 2px;
  width: clamp(1.25rem, 4cqi, 3rem);
  margin-right: var(--space-1);
  border-radius: var(--radius-full);
  background: var(--color-border-default);
}
.onboarding__step--done + .onboarding__step::before {
  background: linear-gradient(90deg, var(--color-success-solid), color-mix(in srgb, var(--color-chart-1) 60%, var(--color-success-solid)));
}
.onboarding__step-num {
  display: grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  font-weight: var(--font-bold);
  border-radius: var(--radius-full);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
}
.onboarding__step[aria-current] { color: var(--color-primary); font-weight: var(--font-semibold); }
.onboarding__step[aria-current] .onboarding__step-num {
  background: var(--gradient-brand);
  border-color: transparent;
  color: var(--color-button-ink);
  box-shadow: 0 0 0 3px var(--color-primary-subtle), 0 3px 10px -2px color-mix(in srgb, var(--color-button-bg) 50%, transparent);
}
.onboarding__step--done .onboarding__step-num {
  color: var(--color-success-text);
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
  box-shadow: 0 0 0 2px var(--color-success-50);
}
.onboarding__step--done .onboarding__step-text { color: var(--color-text-secondary); }

.onboarding__stage { min-width: 0; overflow-wrap: anywhere; }
.onboarding__stage h2 {
  margin: 0;
  font-size: clamp(var(--text-xl), 2.2cqi, 1.375rem);
  font-weight: var(--font-semibold);
  line-height: 1.35;
  letter-spacing: -0.02em;
}
.onboarding__stage p,
.scenario p {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.onboarding__stage p { margin-top: var(--space-1-5); max-width: 72ch; text-wrap: pretty; }
.scenario p { text-wrap: balance; }
.onboarding__state-badge {
  display: inline-grid;
  place-items: center;
  width: 2.75rem;
  height: 2.75rem;
  margin-bottom: var(--space-3);
  border-radius: var(--radius-xl);
  background: var(--color-primary-subtle);
  border: 1px solid var(--color-primary-200);
  color: var(--color-primary);
  box-shadow: 0 4px 12px -4px color-mix(in srgb, var(--color-primary) 35%, transparent);
}
.onboarding__state-badge--success {
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
  color: var(--color-success-text);
  box-shadow: 0 0 0 3px var(--color-success-50);
}
.onboarding__state-icon { display: block; font-size: 1.5rem; }
.onboarding__actions { flex-wrap: wrap; margin-top: var(--space-5); }
.onboarding__entry {
  display: grid;
  max-width: 36rem;
  gap: var(--space-1-5);
  margin-top: var(--space-4);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}
.onboarding__entry strong { font-weight: var(--font-semibold); }
.onboarding__entry > span { color: var(--color-text-secondary); }
.onboarding__entry :deep(.copy-field__value) { white-space: normal; overflow-wrap: anywhere; }

.onboarding__choices {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3-5);
  margin-top: var(--space-5);
}
.scenario {
  --scenario-color: var(--color-chart-2);
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-2);
  padding: clamp(var(--space-4), 1.8cqi, var(--space-5));
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  background-image: radial-gradient(
    90% 60% at 100% 0%,
    color-mix(in srgb, var(--scenario-color) 11%, transparent) 0%,
    transparent 70%
  );
  border: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-surface);
  transition:
    transform var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}
.scenario--media { --scenario-color: var(--color-chart-1); }
.scenario--port { --scenario-color: var(--color-chart-3); }

.scenario:hover, .scenario:focus-within {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--scenario-color) 48%, var(--color-border-strong));
  box-shadow: var(--shadow-surface-hover);
}
.scenario__icon {
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  margin-bottom: var(--space-1);
  color: var(--scenario-color);
  background: color-mix(in srgb, var(--scenario-color) 13%, var(--color-bg-surface));
  border: 1px solid color-mix(in srgb, var(--scenario-color) 28%, transparent);
  box-shadow: 0 3px 10px -4px color-mix(in srgb, var(--scenario-color) 40%, transparent);
  border-radius: var(--radius-lg);
  font-size: 1.25rem;
}
.scenario h3 { margin: 0; font-size: var(--text-md); font-weight: var(--font-semibold); line-height: 1.35; }

.scenario .scenario__action {
  position: static;
  margin-top: auto;
  padding: var(--space-1-5) 0 0;
  border: 0;
  color: var(--color-primary);
  background: transparent;
  box-shadow: none;
  min-height: 1.75rem;
  font-weight: var(--font-semibold);
  transform: none;
}
.scenario__action::after { content: ''; position: absolute; inset: 0; border-radius: var(--radius-xl); }
.scenario__action .i-ph-arrow-right {
  font-size: 1rem;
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
  padding: var(--space-2-5) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}
.onboarding__remote > span:first-child { font-size: 1rem; flex-shrink: 0; color: var(--color-primary); }
.onboarding__remote .btn { color: var(--color-primary); margin-left: auto; flex-shrink: 0; padding-inline: var(--space-2); }

@container (max-width: 770px) {
  .onboarding__choices {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2-5);
    margin-top: var(--space-4);
  }
  .scenario {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--space-1) var(--space-3);
    padding: var(--space-3-5);
  }
  .scenario__icon { grid-area: 1 / 1 / 3 / 2; margin: 0; }
  .scenario h3 { grid-area: 1 / 2; font-size: var(--text-base); }
  .scenario p { grid-area: 2 / 2; line-height: 1.5; }
  .scenario .scenario__action { grid-area: 1 / 3 / 3 / 4; margin: 0; padding: 0; }
}
@container (max-width: 610px) {
  .onboarding__steps, .onboarding__step { gap: var(--space-1-5); }
  .onboarding__step { font-size: var(--text-xs); }
  .onboarding__step + .onboarding__step::before { width: 1rem; margin-right: 0; }
  .scenario__action-label { display: none; }
}
@container (max-width: 470px) {
  .onboarding__header { padding-bottom: var(--space-3); margin-bottom: var(--space-4); gap: var(--space-1); }
  .onboarding__header .btn { padding-inline: var(--space-1); font-size: var(--text-xs); }
  .onboarding__step:not([aria-current]) .onboarding__step-text { display: none; }
  .onboarding__step + .onboarding__step::before { width: clamp(0.5rem, 5cqi, 1rem); }
  .onboarding__stage p { margin-top: var(--space-1-5); }
  .scenario { gap: var(--space-1-5) var(--space-2-5); padding: var(--space-3-5) var(--space-3); }
  .scenario__icon { width: 2rem; height: 2rem; align-self: start; font-size: 1.125rem; grid-row: 1; }
  .scenario h3 { font-size: var(--text-base); }
  .scenario p { grid-area: 2 / 1 / 3 / -1; }
  .scenario .scenario__action { grid-row: 1; }
  .onboarding__remote { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--space-1) var(--space-2); align-items: start; }
  .onboarding__remote > span:first-child { margin-top: 2px; }
  .onboarding__remote .btn { grid-column: 2; margin-left: 0; justify-self: start; padding-inline: 0; }
}
@container (max-width: 295px) {
  .onboarding__step .onboarding__step-text { display: none; }
}

@media (max-width: 640px) {
  .onboarding__actions .btn { min-height: 2.5rem; flex: 1 1 auto; }
}
</style>
