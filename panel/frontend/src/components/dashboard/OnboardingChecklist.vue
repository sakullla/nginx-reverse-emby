<template>
  <section
    v-if="visible"
    class="onboarding"
    data-testid="onboarding-checklist"
    :aria-label="t('overview.onboarding.ariaLabel')"
  >
    <header class="onboarding__header">
      <div class="onboarding__progress" data-testid="onboarding-progress">
        <ol class="onboarding__steps" :aria-label="t('overview.onboarding.ariaLabel')">
          <li
            v-for="item in stepItems"
            :key="item.step"
            :aria-current="item.current ? 'step' : undefined"
            class="onboarding__step-pill"
            :class="{
              'onboarding__step-pill--done': item.done,
              'onboarding__step-pill--current': item.current
            }"
            :data-testid="`onboarding-step-label-${item.step}`"
          >
            <span class="onboarding__step-num" aria-hidden="true">
              <span v-if="item.done" class="i-ph-check-bold"></span>
              <template v-else>{{ item.step }}</template>
            </span>
            <span>{{ item.label }}</span>
          </li>
        </ol>
        <span class="onboarding__count">{{ t('overview.onboarding.progress', { done: completedSteps, total: 3 }) }}</span>
      </div>
      <BaseButton variant="ghost" size="sm" data-testid="onboarding-dismiss" @click="dismiss">
        {{ allDone ? t('overview.onboarding.close') : t('overview.onboarding.skip') }}
      </BaseButton>
    </header>

    <div class="onboarding__stage" aria-live="polite">
      <div v-if="currentStep === 1" data-testid="onboarding-step-node">
        <h2>{{ t(`overview.onboarding.${nodeIssue}Title`) }}</h2>
        <p>{{ t(`overview.onboarding.${nodeIssue}Hint`) }}</p>
        <BaseButton :to="nodeTarget" data-testid="onboarding-add-node">
          {{ t(`overview.onboarding.${nodeIssue}Action`) }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </div>
      <div v-else-if="currentStep === 2" data-testid="onboarding-step-service">
        <h2>{{ t('overview.onboarding.stepServiceTitle') }}</h2>
        <p>{{ t('overview.onboarding.stepServiceHint') }}</p>
      </div>
      <div v-else-if="currentStep === 3" data-testid="onboarding-step-verify">
        <h2>{{ t('overview.onboarding.stepVerifyTitle') }}</h2>
        <p>{{ t(firstService?.kind === 'port' ? 'overview.onboarding.verifyPort' : 'overview.onboarding.stepVerifyHint') }}</p>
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
            :to="firstServiceId ? `/services/${encodeURIComponent(firstServiceId)}` : '/services'"
            :variant="firstWebUrl ? 'secondary' : 'primary'"
            data-testid="onboarding-inspect-service"
          >
            {{ t('overview.onboarding.stepVerifyInspect') }}
          </BaseButton>
          <BaseButton v-if="firstServiceId" variant="ghost" data-testid="onboarding-verify-done" @click="markVerifyDone">
            {{ t('overview.onboarding.stepVerifyConfirm') }}
          </BaseButton>
        </div>
      </div>
      <div v-else data-testid="onboarding-completed-banner">
        <h2>{{ t('overview.onboarding.stepVerifyConfirmed') }}</h2>
        <p>{{ t('overview.onboarding.completedBanner') }}</p>
      </div>

      <svg class="onboarding__map" viewBox="0 0 260 144" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <path d="M20 72h220M140 72h26q16 0 16-16V41q0-12 12-12h28M140 72h26q16 0 16 16v15q0 12 12 12h28"
          stroke-dasharray="4 5" opacity=".5" />
        <g fill="var(--color-bg-surface)">
          <rect x="8" y="49" width="60" height="46" rx="8" />
          <path d="M8 60H68M17 55h3m3 0h3" />
          <rect x="205" y="14" width="46" height="30" rx="6" />
          <rect x="205" y="100" width="46" height="30" rx="6" />
        </g>
        <path d="m34 70 13 7-13 7Z" fill="currentColor" />
        <path d="M214 29h15m9 0h4m-28 86h15m9 0h4" stroke-linecap="round" />
        <circle cx="128" cy="72" r="36" fill="currentColor" stroke="none" opacity=".08" />
        <circle cx="128" cy="72" r="25" fill="currentColor" />
        <g stroke="var(--color-on-primary)">
          <circle cx="128" cy="72" r="14" />
          <ellipse cx="128" cy="72" rx="6" ry="14" />
          <path d="M114 72h28" />
        </g>
      </svg>
    </div>

    <div v-if="currentStep === 2" class="onboarding__choices">
      <article
        v-for="choice in scenarios"
        :key="choice.id"
        class="scenario"
        :class="{ 'scenario--featured': choice.featured }"
        :data-testid="`onboarding-scenario-${choice.id}`"
      >
        <div class="scenario__top">
          <span class="scenario__icon" aria-hidden="true"><span :class="choice.icon"></span></span>
          <BaseBadge
            v-if="choice.featured"
            tone="primary"
            size="sm"
            data-testid="onboarding-media-recommended"
          >
            {{ t('overview.onboarding.recommendedBadge') }}
          </BaseBadge>
        </div>
        <h3>{{ t(`overview.onboarding.${choice.id}Title`) }}</h3>
        <p>{{ t(`overview.onboarding.${choice.id}Desc`) }}</p>
        <ul class="scenario__pills" :data-testid="`onboarding-${choice.id}-pills`">
          <li v-for="pillKey in choice.pills" :key="pillKey" class="scenario__pill">
            <span class="i-ph-check scenario__pill-icon" aria-hidden="true"></span>
            <span>{{ t(pillKey) }}</span>
          </li>
        </ul>
        <BaseButton
          :to="{ path: '/services/new', query: choice.query }"
          :variant="choice.variant"
          :data-testid="`onboarding-add-${choice.id}`"
        >
          {{ t(`overview.onboarding.${choice.id}Action`) }}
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
import { computed, watch } from 'vue'
import { useI18n } from '../../i18n'
import { serviceAccessConfirmed } from './fleetQueries'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import {
  dismissOnboardingChecklist,
  normalizeOnboardingState,
  useOnboardingPreference
} from './onboardingState'

const props = defineProps({
  agents: { type: Array, default: () => [] },
  services: { type: Array, default: () => [] },
  // Optional total from /dashboard/attention when full service list isn't passed.
  servicesTotal: { type: Number, default: null },
  // Online node count from server counts; when set, `agents` is not needed.
  onlineAgentCount: { type: Number, default: null },
  nodeIssue: { type: String, default: '' },
  loaded: { type: Boolean, default: false }
})

const scenarios = [
  {
    id: 'media',
    icon: 'i-ph-film-strip',
    featured: true,
    variant: 'primary',
    query: { kind: 'web', template: 'webEmby' },
    pills: [
      'overview.onboarding.mediaPills.https',
      'overview.onboarding.mediaPills.redirect',
      'overview.onboarding.mediaPills.accel'
    ]
  },
  {
    id: 'web',
    icon: 'i-ph-globe',
    featured: false,
    variant: 'primary',
    query: { kind: 'web' },
    pills: [
      'overview.onboarding.webPills.https',
      'overview.onboarding.webPills.proxy'
    ]
  },
  {
    id: 'port',
    icon: 'i-ph-game-controller',
    featured: false,
    variant: 'secondary',
    query: { kind: 'port' },
    pills: [
      'overview.onboarding.portPills.proto',
      'overview.onboarding.portPills.direct'
    ]
  }
]

const { t } = useI18n()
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

const firstService = computed(() => {
  const list = Array.isArray(props.services) ? props.services : []
  return list.find((svc) => svc?.kind === 'web' && svc?.entry?.frontend_url) || list[0] || null
})

const firstWebUrl = computed(() => {
  const raw = String(firstService.value?.entry?.frontend_url || '').trim()
  return /^https?:\/\//i.test(raw) ? raw : ''
})

const firstServiceId = computed(() => firstService.value?.id || null)

const completedSteps = computed(() =>
  (hasOnlineAgent.value ? 1 : 0) + (hasServices.value ? 1 : 0) + (verifyCompleted.value ? 1 : 0)
)

const allDone = computed(() => completedSteps.value === 3)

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

function dismiss() {
  dismissOnboardingChecklist(pref)
}

function markVerifyDone() {
  if (!hasServices.value) return
  updateState({ verifyDone: true, reopened: false })
}
</script>

<style scoped>
.onboarding {
  padding: var(--space-5) clamp(1.25rem, 3vw, 2.5rem);
  border: 1px solid var(--color-border-subtle);
  container-type: inline-size;
  border-radius: var(--radius-container-lg);
  background: radial-gradient(ellipse at 95% 5%, var(--color-primary-subtle), transparent 68%), var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}

.onboarding__header,
.onboarding__progress,
.onboarding__stage,
.onboarding__actions {
  display: flex;
  align-items: center;
  gap: var(--space-3);
}

.onboarding__header,
.onboarding__stage {
  justify-content: space-between;
}

.onboarding__progress {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-3);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.onboarding__steps {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.onboarding__step-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: 2px var(--space-2-5) 2px 3px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.onboarding__step-pill--current {
  border-color: color-mix(in srgb, var(--color-primary) 40%, var(--color-border-subtle));
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.onboarding__step-pill--done {
  border-color: var(--color-success-border);
  background: var(--color-success-50);
  color: var(--color-success-text);
}

.onboarding__step-num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.125rem;
  height: 1.125rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
}

.onboarding__count {
  color: var(--color-text-tertiary);
}
.onboarding__stage { margin-top: var(--space-5); }
.onboarding__stage h2 {
  margin: 0;
  font-size: clamp(1.3rem, 2vw, 1.75rem);
  color: var(--color-text-primary);
  letter-spacing: -0.025em;
  line-height: var(--leading-tight);
}
.onboarding__stage p {
  max-width: 36rem;
  margin: var(--space-3) 0 var(--space-5);
  font-size: var(--text-base);
  text-wrap: balance;
  line-height: 1.65;
  color: var(--color-text-secondary);
}
.onboarding__actions { flex-wrap: wrap; }
.onboarding__map {
  width: 27%;
  max-width: 14rem;
  flex-shrink: 0;
  color: var(--color-primary);
}
.onboarding__choices {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4);
  margin-top: var(--space-4);
}
.scenario {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-3);
  padding: clamp(1rem, 2.5cqi, 1.5rem);
  border-radius: var(--radius-container);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}
.scenario--featured {
  border-color: color-mix(in srgb, var(--color-primary) 42%, var(--color-border-default));
  background: linear-gradient(160deg, color-mix(in srgb, var(--color-primary-50) 80%, var(--color-bg-surface)), var(--color-bg-surface) 60%);
  box-shadow: var(--shadow-sm);
}
.scenario:is(:hover, :focus-within) {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-md);
  transform: translateY(-1px);
}
.scenario__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
}
.scenario__icon {
  display: grid;
  place-items: center;
  width: 2.75rem;
  height: 2.75rem;
  border-radius: var(--radius-lg);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: 1.35rem;
  flex-shrink: 0;
}
.scenario--featured .scenario__icon {
  background: var(--color-primary);
  color: var(--color-on-primary);
}
.scenario h3 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  line-height: 1.4;
  letter-spacing: -0.01em;
  color: var(--color-text-primary);
}
.scenario p {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.6;
  color: var(--color-text-secondary);
}
.scenario__pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  margin: 0 0 var(--space-1);
  padding: 0;
  list-style: none;
}
.scenario__pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
}
.scenario--featured .scenario__pill {
  border-color: color-mix(in srgb, var(--color-primary) 24%, var(--color-border-subtle));
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
}
.scenario__pill-icon {
  color: var(--color-primary);
  font-size: 0.75rem;
  flex-shrink: 0;
}
.scenario :deep(.btn) {
  margin-top: auto;
  white-space: normal;
  height: auto;
  min-height: var(--control-height-md, 2.25rem);
}
.onboarding__remote {
  grid-column: 1 / -1;
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
  align-items: center;
  padding: var(--space-2-5) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}
.onboarding__remote > span:first-child { flex-shrink: 0; font-size: 1.125rem; color: var(--color-primary); }
.onboarding__remote > span:nth-child(2) { flex: 1 1 15rem; }
@container (max-width: 665px) {
  .onboarding__choices { grid-template-columns: minmax(0, 1fr); gap: var(--space-3); }
  .scenario {
    gap: var(--space-2-5);
  }
  .scenario :deep(.btn) { width: 100%; min-height: 2.75rem; }
  .onboarding__stage p { margin-bottom: 0; }
  .onboarding__stage .onboarding__actions, .onboarding__stage p + :deep(.btn) { margin-top: var(--space-3); }
  .onboarding__map { display: none; }
  .onboarding__count { display: none; }
  .onboarding__header { flex-wrap: wrap; }
  .onboarding__header :deep(.btn) { margin-left: auto; }
}
@media (max-width: 640px) {
  .onboarding { padding: var(--space-4) var(--space-4) var(--space-6); }
  .onboarding__stage { flex-direction: column-reverse; align-items: stretch; }
  .onboarding__actions { align-items: stretch; flex-direction: column; gap: var(--space-2); }
  .onboarding__actions :deep(.btn) { min-height: 2.75rem; white-space: normal; }
}
</style>
