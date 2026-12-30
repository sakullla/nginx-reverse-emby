<template>
  <HelpDrawer v-model="helpOpen" :completed-steps="onboardingCompletedSteps" />
</template>

<script setup>
import { computed, inject, onMounted, onUnmounted, ref, watch } from 'vue'
import { fetchDashboardAttention } from '../../api'
import { createPanelQueryClient } from '../../api/queryClient'
import { onboardingNodeIssue, agentsPageQueryOptions, ATTENTION_NODES_PAGE_SIZE, fleetCountsQueryOptions, onboardingServicesQueryOptions, serviceAccessConfirmed } from '../dashboard/fleetQueries'
import { hasOpenModal } from '../../composables/useModalStack'
import HelpDrawer from '../help/HelpDrawer.vue'
import { normalizeOnboardingState, useOnboardingPreference } from '../dashboard/onboardingState'

const helpOpen = defineModel({ type: Boolean, required: true })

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
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  if (event.key !== '?' || event.ctrlKey || event.altKey || event.metaKey || hasOpenModal()) return
  if (event.target?.isContentEditable || event.target?.closest?.('input, textarea, select, [role="textbox"], [role="combobox"]')) return
  event.preventDefault()
  helpOpen.value = true
}

onMounted(() => document.addEventListener('keydown', onDocumentKeydown))
onUnmounted(() => document.removeEventListener('keydown', onDocumentKeydown))
</script>
