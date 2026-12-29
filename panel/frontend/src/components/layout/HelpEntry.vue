<template>
  <span class="topbar__help-entry">
    <button
      type="button"
      class="topbar__icon-btn topbar__help"
      :aria-label="t('help.buttonLabel')"
      :title="t('help.buttonLabel') + '  (?)'"
      aria-keyshortcuts="?"
      aria-haspopup="dialog"
      :aria-expanded="helpOpen ? 'true' : 'false'"
      data-testid="help-entry-btn"
      @click="helpOpen = true"
    >
      <span class="i-ph-question" aria-hidden="true"></span>
    </button>
    <HelpDrawer v-model="helpOpen" :completed-steps="onboardingCompletedSteps" />
  </span>
</template>

<script setup>
// Global help: the "?" button (and key) plus the drawer with onboarding
// progress. Lives in the sidebar on desktop and in the top bar on phones.
import { computed, inject, onMounted, onUnmounted, ref, watch } from 'vue'
import { fetchDashboardAttention } from '../../api'
import { createPanelQueryClient } from '../../api/queryClient'
import { onboardingNodeIssue, agentsPageQueryOptions, ATTENTION_NODES_PAGE_SIZE, fleetCountsQueryOptions, onboardingServicesQueryOptions, serviceAccessConfirmed } from '../dashboard/fleetQueries'
import { hasOpenModal } from '../../composables/useModalStack'
import HelpDrawer from '../help/HelpDrawer.vue'
import { normalizeOnboardingState, useOnboardingPreference } from '../dashboard/onboardingState'
import { useI18n } from '../../i18n'

const { t } = useI18n()
const helpOpen = ref(false)

// Onboarding progress for the help drawer ("2/3 done"), counted like the
// overview checklist: an online node, a published service, confirmed access.
// It reads the overview's cached queries when the drawer opens (node counts,
// the attention summary, one short services page) instead of loading every
// node and service; the query cache (30s) serves repeated opens. On failure
// the drawer simply omits the progress.
const onboardingPref = useOnboardingPreference()
const onboardingFacts = ref(null)
let onboardingLoadSeq = 0
// The app shares one query client; mounted alone (tests) a local one keeps
// the same caching rules.
const queryClient = inject('VUE_QUERY_CLIENT', null) || createPanelQueryClient()

async function loadOnboardingFacts() {
  const seq = ++onboardingLoadSeq
  try {
    const [fleet, attention] = await Promise.all([
      queryClient.fetchQuery(fleetCountsQueryOptions()),
      queryClient.fetchQuery({ queryKey: ['dashboard-attention'], queryFn: fetchDashboardAttention })
    ])
    if (seq !== onboardingLoadSeq) return
    const servicesTotal = Number(attention?.services?.total) || 0
    let accessConfirmed = false
    if (servicesTotal > 0) {
      const sample = await queryClient.fetchQuery(onboardingServicesQueryOptions())
      if (seq !== onboardingLoadSeq) return
      accessConfirmed = (sample?.items || []).some(serviceAccessConfirmed)
    }
    const upgrades = fleet?.counts?.upgrade > 0
      ? await queryClient.fetchQuery(agentsPageQueryOptions({ page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE, status: 'upgrade' }))
      : null
    if (seq !== onboardingLoadSeq) return
    onboardingFacts.value = {
      hasOnlineAgent: !onboardingNodeIssue(fleet?.counts, upgrades?.items),
      hasServices: servicesTotal > 0,
      accessConfirmed
    }
  } catch {
    if (seq === onboardingLoadSeq) onboardingFacts.value = null
  }
}

watch(helpOpen, (open) => {
  if (open) loadOnboardingFacts()
})

const onboardingCompletedSteps = computed(() => {
  const facts = onboardingFacts.value
  if (!facts) return null
  const verified = facts.hasServices && (facts.accessConfirmed || normalizeOnboardingState(onboardingPref.value).verifyDone)
  return (facts.hasOnlineAgent ? 1 : 0) + (facts.hasServices ? 1 : 0) + (verified ? 1 : 0)
})

function onDocumentKeydown(event) {
  if (event.defaultPrevented || event.isComposing) return
  if (event.key !== '?' || event.ctrlKey || event.altKey || event.metaKey || hasOpenModal()) return
  if (event.target?.isContentEditable || event.target?.closest?.('input, textarea, select, [role="textbox"], [role="combobox"]')) return
  event.preventDefault()
  helpOpen.value = true
}

onMounted(() => document.addEventListener('keydown', onDocumentKeydown))
onUnmounted(() => document.removeEventListener('keydown', onDocumentKeydown))
</script>

<style scoped>
.topbar__help-entry { display: inline-flex; flex-shrink: 0; }

.topbar__icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-icon);
  height: var(--control-height-icon);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.topbar__icon-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.topbar__icon-btn > span[aria-hidden] {
  width: 1.25rem;
  height: 1.25rem;
}

.topbar__icon-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

@media (max-width: 1023px) {
  .topbar__icon-btn { min-width: 2.75rem; height: 2.75rem; }
}
</style>
