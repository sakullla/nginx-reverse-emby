<template>
  <section
    v-if="visible"
    class="onboarding"
    data-testid="onboarding-checklist"
    :aria-label="t('overview.onboarding.ariaLabel')"
  >
    <header class="onboarding__header">
      <div class="onboarding__heading">
        <div class="onboarding__title-row">
          <h2 class="onboarding__title">{{ t('overview.onboarding.title') }}</h2>
          <span class="onboarding__progress" data-testid="onboarding-progress">
            {{ t('overview.onboarding.progress', { done: completedSteps, total: 3 }) }}
          </span>
        </div>
        <p class="onboarding__desc">{{ t('overview.onboarding.desc') }}</p>
      </div>
      <div class="onboarding__header-actions">
        <button
          type="button"
          class="btn btn--ghost btn--sm onboarding__skip"
          data-testid="onboarding-dismiss"
          :aria-label="allDone ? t('overview.onboarding.close') : t('overview.onboarding.skip')"
          @click="dismiss"
        >
          {{ allDone ? t('overview.onboarding.close') : t('overview.onboarding.skip') }}
        </button>
      </div>
    </header>

    <div v-if="allDone" class="onboarding__completed" data-testid="onboarding-completed-banner" role="status">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
        <circle cx="12" cy="12" r="9" />
        <path d="m8.5 12 2.5 2.5 4.5-5" />
      </svg>
      <span>{{ t('overview.onboarding.completedBanner') }}</span>
    </div>

    <ol class="onboarding__steps">
      <!-- Step 1: Online node -->
      <li
        class="onboarding__step"
        :class="{ 'onboarding__step--done': hasOnlineAgent }"
        data-testid="onboarding-step-node"
      >
        <span class="onboarding__marker" aria-hidden="true">
          <svg v-if="hasOnlineAgent" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3">
            <path d="M20 6 9 17l-5-5" />
          </svg>
          <template v-else>1</template>
        </span>
        <div class="onboarding__body">
          <p class="onboarding__step-title">{{ t('overview.onboarding.stepNodeTitle') }}</p>
          <p class="onboarding__step-hint">{{ t('overview.onboarding.stepNodeHint') }}</p>
          <p v-if="hasOnlineAgent" class="onboarding__done" data-testid="onboarding-node-done">
            {{ t('overview.onboarding.stepNodeReady', { count: onlineAgentCount }) }}
          </p>
          <div v-else class="onboarding__actions">
            <RouterLink to="/agents" class="btn btn--primary btn--sm" data-testid="onboarding-add-node">
              {{ t('overview.onboarding.stepNodeAction') }}
            </RouterLink>
          </div>
        </div>
      </li>

      <!-- Step 2: Publish first service (strictly data-driven) -->
      <li
        class="onboarding__step"
        :class="{ 'onboarding__step--done': hasServices }"
        data-testid="onboarding-step-service"
      >
        <span class="onboarding__marker" aria-hidden="true">
          <svg v-if="hasServices" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3">
            <path d="M20 6 9 17l-5-5" />
          </svg>
          <template v-else>2</template>
        </span>
        <div class="onboarding__body">
          <p class="onboarding__step-title">{{ t('overview.onboarding.stepServiceTitle') }}</p>
          <p class="onboarding__step-hint">{{ t('overview.onboarding.stepServiceHint') }}</p>
          <p v-if="hasServices" class="onboarding__done" data-testid="onboarding-service-done">
            {{ t('overview.onboarding.stepServiceReady', { count: serviceCount }) }}
          </p>
          <div v-else class="onboarding__actions">
            <RouterLink
              :to="{ path: '/services/new', query: { kind: 'web' } }"
              class="btn btn--primary btn--sm"
              data-testid="onboarding-add-web"
            >
              {{ t('overview.onboarding.stepServiceWeb') }}
            </RouterLink>
            <RouterLink
              :to="{ path: '/services/new', query: { kind: 'port' } }"
              class="btn btn--secondary btn--sm"
              data-testid="onboarding-add-port"
            >
              {{ t('overview.onboarding.stepServicePort') }}
            </RouterLink>
          </div>
        </div>
      </li>

      <!-- Step 3: Open or confirm access (requires step 2 completed) -->
      <li
        class="onboarding__step"
        :class="{
          'onboarding__step--done': verifyCompleted,
          'onboarding__step--locked': !hasServices
        }"
        data-testid="onboarding-step-verify"
      >
        <span class="onboarding__marker" aria-hidden="true">
          <svg v-if="verifyCompleted" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3">
            <path d="M20 6 9 17l-5-5" />
          </svg>
          <template v-else>3</template>
        </span>
        <div class="onboarding__body">
          <p class="onboarding__step-title">{{ t('overview.onboarding.stepVerifyTitle') }}</p>
          <p class="onboarding__step-hint">{{ t('overview.onboarding.stepVerifyHint') }}</p>
          <p v-if="verifyCompleted" class="onboarding__done" data-testid="onboarding-verify-check">
            {{ hasConfirmedService ? t('overview.onboarding.stepVerifyConfirmed') : t('overview.onboarding.done') }}
          </p>
          <p v-else-if="!hasServices" class="onboarding__waiting" data-testid="onboarding-verify-waiting">
            {{ t('overview.onboarding.stepVerifyWaiting') }}
          </p>
          <div v-else class="onboarding__actions">
            <a
              v-if="firstWebUrl"
              :href="firstWebUrl"
              target="_blank"
              rel="noopener"
              class="btn btn--secondary btn--sm"
              data-testid="onboarding-open-entry"
            >
              {{ t('overview.onboarding.stepVerifyOpen') }} ↗
            </a>
            <RouterLink
              v-else-if="firstServiceId"
              :to="`/services/${encodeURIComponent(firstServiceId)}`"
              class="btn btn--secondary btn--sm"
              data-testid="onboarding-inspect-service"
            >
              {{ t('overview.onboarding.stepVerifyInspect') }}
            </RouterLink>
            <button
              type="button"
              class="btn btn--primary btn--sm"
              data-testid="onboarding-verify-done"
              @click="markVerifyDone"
            >
              {{ t('overview.onboarding.stepVerifyConfirm') }}
            </button>
          </div>
        </div>
      </li>
    </ol>
  </section>
</template>

<script setup>
import { computed, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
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
  loaded: { type: Boolean, default: false }
})

const { t } = useI18n()
const pref = useOnboardingPreference()
const state = computed(() => normalizeOnboardingState(pref.value))

const onlineAgentCount = computed(() =>
  (Array.isArray(props.agents) ? props.agents : []).filter((agent) => agent?.status === 'online').length
)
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
  background: var(--color-bg-panel, var(--color-bg-surface));
  border: 1px solid color-mix(in srgb, var(--color-primary) 22%, var(--color-border-default));
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-xs);
  padding: var(--space-4) var(--space-5);
}

.onboarding__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  margin-bottom: var(--space-4);
}

.onboarding__heading {
  min-width: 0;
}

.onboarding__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: 0.25rem;
}

.onboarding__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.01em;
}

.onboarding__progress {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.onboarding__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.onboarding__header-actions {
  flex-shrink: 0;
}

.onboarding__completed {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  margin-bottom: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-success-50);
  border: 1px solid color-mix(in srgb, var(--color-success) 24%, transparent);
  color: var(--color-success);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.onboarding__steps {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  margin: 0;
  padding: 0;
  list-style: none;
}

.onboarding__step {
  display: flex;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-3-5, var(--space-3));
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  transition: border-color var(--duration-fast) var(--ease-default);
}

.onboarding__step--done {
  border-color: color-mix(in srgb, var(--color-success) 28%, var(--color-border-subtle));
  background: color-mix(in srgb, var(--color-success-50) 65%, var(--color-bg-surface));
}

.onboarding__step--locked {
  opacity: 0.78;
}

.onboarding__marker {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.625rem;
  height: 1.625rem;
  flex-shrink: 0;
  margin-top: 1px;
  border-radius: var(--radius-full);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-bold);
}

.onboarding__step--done .onboarding__marker {
  background: var(--color-success-subtle);
  color: var(--color-success);
}

.onboarding__body {
  min-width: 0;
  flex: 1;
}

.onboarding__step-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.onboarding__step-hint {
  margin: 0.2rem 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.onboarding__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-top: var(--space-2-5);
}

.onboarding__done {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  margin: var(--space-2-5) 0 0;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-success);
}

.onboarding__waiting {
  margin: var(--space-2-5) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

@media (max-width: 860px) {
  .onboarding__steps {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .onboarding {
    padding: var(--space-4);
  }

  .onboarding__header {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
