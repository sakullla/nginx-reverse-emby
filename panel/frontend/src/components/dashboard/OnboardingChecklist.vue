<template>
  <section
    v-if="visible"
    class="onboarding"
    data-testid="onboarding-checklist"
    :aria-label="t('overview.onboarding.ariaLabel')"
  >
    <header class="onboarding__header">
      <span class="onboarding__badge" aria-hidden="true"><span class="i-ph-rocket-launch"></span></span>
      <div class="onboarding__heading">
        <div class="onboarding__title-row">
          <h2 class="onboarding__title">{{ t('overview.onboarding.title') }}</h2>
          <span class="onboarding__progress" data-testid="onboarding-progress">
            {{ t('overview.onboarding.progress', { done: completedSteps, total: 3 }) }}
          </span>
        </div>
        <p class="onboarding__desc">{{ t('overview.onboarding.desc') }}</p>
      </div>
      <BaseButton
        variant="ghost"
        size="sm"
        class="onboarding__skip"
        data-testid="onboarding-dismiss"
        :aria-label="allDone ? t('overview.onboarding.close') : t('overview.onboarding.skip')"
        @click="dismiss"
      >
        {{ allDone ? t('overview.onboarding.close') : t('overview.onboarding.skip') }}
      </BaseButton>
    </header>

    <div v-if="allDone" class="onboarding__completed" data-testid="onboarding-completed-banner" role="status">
      <span class="i-ph-check-circle" aria-hidden="true"></span>
      <span>{{ t('overview.onboarding.completedBanner') }}</span>
    </div>

    <ol class="onboarding__steps">
      <!-- Step 1: Online node -->
      <li
        class="onboarding__step"
        :class="{ 'onboarding__step--done': hasOnlineAgent, 'onboarding__step--current': currentStep === 1 }"
        data-testid="onboarding-step-node"
      >
        <span class="onboarding__marker" aria-hidden="true">
          <span v-if="hasOnlineAgent" class="i-ph-check-bold"></span>
          <template v-else>1</template>
        </span>
        <div class="onboarding__body">
          <p class="onboarding__step-title">{{ t('overview.onboarding.stepNodeTitle') }}</p>
          <p class="onboarding__step-hint">{{ t('overview.onboarding.stepNodeHint') }}</p>
        </div>
        <div class="onboarding__actions">
          <p v-if="hasOnlineAgent" class="onboarding__done" data-testid="onboarding-node-done">
            {{ t('overview.onboarding.stepNodeReady', { count: onlineAgentCount }) }}
          </p>
          <BaseButton v-else to="/agents" size="sm" data-testid="onboarding-add-node">
            {{ t('overview.onboarding.stepNodeAction') }}
          </BaseButton>
        </div>
      </li>

      <!-- Step 2: Publish first service (strictly data-driven) -->
      <li
        class="onboarding__step"
        :class="{ 'onboarding__step--done': hasServices, 'onboarding__step--current': currentStep === 2 }"
        data-testid="onboarding-step-service"
      >
        <span class="onboarding__marker" aria-hidden="true">
          <span v-if="hasServices" class="i-ph-check-bold"></span>
          <template v-else>2</template>
        </span>
        <div class="onboarding__body">
          <p class="onboarding__step-title">{{ t('overview.onboarding.stepServiceTitle') }}</p>
          <p class="onboarding__step-hint">{{ t('overview.onboarding.stepServiceHint') }}</p>
        </div>
        <div class="onboarding__actions">
          <p v-if="hasServices" class="onboarding__done" data-testid="onboarding-service-done">
            {{ t('overview.onboarding.stepServiceReady', { count: serviceCount }) }}
          </p>
          <template v-else>
            <BaseButton
              :to="{ path: '/services/new', query: { kind: 'web' } }"
              :variant="currentStep === 2 ? 'primary' : 'secondary'"
              size="sm"
              data-testid="onboarding-add-web"
            >
              {{ t('overview.onboarding.stepServiceWeb') }}
            </BaseButton>
            <BaseButton
              :to="{ path: '/services/new', query: { kind: 'port' } }"
              variant="secondary"
              size="sm"
              data-testid="onboarding-add-port"
            >
              {{ t('overview.onboarding.stepServicePort') }}
            </BaseButton>
          </template>
        </div>
      </li>

      <!-- Step 3: Open or confirm access (requires step 2 completed) -->
      <li
        class="onboarding__step"
        :class="{
          'onboarding__step--done': verifyCompleted,
          'onboarding__step--current': currentStep === 3,
          'onboarding__step--locked': !hasServices
        }"
        data-testid="onboarding-step-verify"
      >
        <span class="onboarding__marker" aria-hidden="true">
          <span v-if="verifyCompleted" class="i-ph-check-bold"></span>
          <template v-else>3</template>
        </span>
        <div class="onboarding__body">
          <p class="onboarding__step-title">{{ t('overview.onboarding.stepVerifyTitle') }}</p>
          <p class="onboarding__step-hint">{{ t('overview.onboarding.stepVerifyHint') }}</p>
        </div>
        <div class="onboarding__actions">
          <p v-if="verifyCompleted" class="onboarding__done" data-testid="onboarding-verify-check">
            {{ hasConfirmedService ? t('overview.onboarding.stepVerifyConfirmed') : t('overview.onboarding.done') }}
          </p>
          <p v-else-if="!hasServices" class="onboarding__waiting" data-testid="onboarding-verify-waiting">
            {{ t('overview.onboarding.stepVerifyWaiting') }}
          </p>
          <template v-else>
            <BaseButton
              v-if="firstWebUrl"
              :href="firstWebUrl"
              target="_blank"
              rel="noopener"
              variant="secondary"
              size="sm"
              data-testid="onboarding-open-entry"
            >
              {{ t('overview.onboarding.stepVerifyOpen') }}
              <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </BaseButton>
            <BaseButton
              v-else-if="firstServiceId"
              :to="`/services/${encodeURIComponent(firstServiceId)}`"
              variant="secondary"
              size="sm"
              data-testid="onboarding-inspect-service"
            >
              {{ t('overview.onboarding.stepVerifyInspect') }}
            </BaseButton>
            <BaseButton
              size="sm"
              data-testid="onboarding-verify-done"
              @click="markVerifyDone"
            >
              {{ t('overview.onboarding.stepVerifyConfirm') }}
            </BaseButton>
          </template>
        </div>
      </li>
    </ol>
  </section>
</template>

<script setup>
import { computed, watch } from 'vue'
import { useI18n } from '../../i18n'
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
  loaded: { type: Boolean, default: false }
})

const { t } = useI18n()
const pref = useOnboardingPreference()
const state = computed(() => normalizeOnboardingState(pref.value))

const onlineAgentCount = computed(() => (
  props.onlineAgentCount != null
    ? props.onlineAgentCount
    : (Array.isArray(props.agents) ? props.agents : []).filter((agent) => agent?.status === 'online').length
))
const hasOnlineAgent = computed(() => onlineAgentCount.value > 0)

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
  const summaryTotal = Number.isFinite(props.servicesTotal) && props.servicesTotal > 0 ? props.servicesTotal : 0
  return Math.max(listCount, summaryTotal, agentServiceCount.value)
})

const hasServices = computed(() => serviceCount.value > 0)

const hasConfirmedService = computed(() =>
  (Array.isArray(props.services) ? props.services : []).some((svc) =>
    svc?.client_check?.confirmed === true ||
    svc?.state?.client_check?.confirmed === true ||
    (Array.isArray(svc?.checks) && svc.checks.some((check) => check?.kind === 'client_check' && check?.status === 'ok'))
  )
)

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

// The first unfinished step is highlighted and carries the primary action.
const currentStep = computed(() => {
  if (!hasOnlineAgent.value) return 1
  if (!hasServices.value) return 2
  if (!verifyCompleted.value) return 3
  return 0
})

const visible = computed(() => {
  if (!state.value.started || state.value.dismissed) return false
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
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-container-lg, var(--radius-container));
  background:
    linear-gradient(135deg, var(--color-primary-subtle), transparent 60%),
    var(--color-bg-surface);
  box-shadow: var(--shadow-surface, var(--shadow-sm));
  padding: var(--space-5) var(--space-6);
}

.onboarding__header {
  display: flex;
  align-items: flex-start;
  gap: var(--space-4);
  margin-bottom: var(--space-4);
}

.onboarding__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.75rem;
  height: 2.75rem;
  flex-shrink: 0;
  border-radius: var(--radius-container);
  background: var(--gradient-accent, var(--color-primary));
  color: var(--color-on-primary, #fff);
  box-shadow: var(--shadow-sm);
}

.onboarding__badge > span {
  width: 1.5rem;
  height: 1.5rem;
}

.onboarding__heading {
  flex: 1;
  min-width: 0;
}

.onboarding__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.onboarding__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.onboarding__progress {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-2);
  border-radius: var(--radius-pill);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.onboarding__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.onboarding__skip {
  flex-shrink: 0;
}

.onboarding__completed {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  margin-bottom: var(--space-3);
  border-radius: var(--radius-control);
  background: var(--color-success-soft, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.onboarding__completed > span:first-child {
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
}

.onboarding__steps {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.onboarding__step {
  display: flex;
  align-items: center;
  gap: var(--space-4);
  min-width: 0;
  padding: var(--space-3) var(--space-3);
  border-radius: var(--radius-container);
}

.onboarding__step--current {
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-sm);
}

.onboarding__step--locked {
  opacity: 0.72;
}

.onboarding__marker {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.onboarding__marker > span {
  width: 1rem;
  height: 1rem;
}

.onboarding__step--current .onboarding__marker {
  background: var(--color-primary);
  color: var(--color-on-primary, #fff);
}

.onboarding__step--done .onboarding__marker {
  background: var(--color-success-soft, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
}

.onboarding__body {
  flex: 1;
  min-width: 0;
}

.onboarding__step-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.onboarding__step--done .onboarding__step-title {
  color: var(--color-text-secondary);
}

.onboarding__step-hint {
  margin: 2px 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.onboarding__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: var(--space-2);
  flex-shrink: 0;
}

.onboarding__done {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-success-text, var(--color-success));
}

.onboarding__waiting {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

@media (max-width: 760px) {
  .onboarding {
    padding: var(--space-4);
  }

  .onboarding__badge {
    display: none;
  }

  .onboarding__step {
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--space-2) var(--space-3);
  }

  .onboarding__body {
    flex-basis: calc(100% - 3rem);
  }

  .onboarding__actions {
    justify-content: flex-start;
    margin-left: calc(2rem + var(--space-3));
  }
}
</style>
