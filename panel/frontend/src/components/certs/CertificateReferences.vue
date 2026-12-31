<template>
  <div class="certificate-references" @click.stop>
    <span v-if="incomplete && !canRetry">{{ t('infra.impact.unknown') }}</span>
    <button
      v-else-if="incomplete"
      type="button"
      :disabled="loading"
      data-testid="certificate-impact-retry"
      @click="retry"
    >
      <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
      {{ loading ? t('infra.common.referencesLoading') : failed ? t('infra.common.referencesError') + ' · ' + t('common.retry') : t('infra.impact.unknown') }}
    </button>
    <button
      v-else-if="count"
      type="button"
      data-testid="certificate-impact-count"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      {{ t('infra.impact.count', { count }) }}
      <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
    </button>
    <span v-else class="certificate-references__empty">{{ t('infra.impact.empty') }}</span>
    <ServiceRefLinks
      v-if="references.length && (expanded || incomplete)"
      :services="references"
      :max-visible="maxVisible"
      compact
    />
    <small v-if="incomplete && initiallyOpen">{{ t('infra.impact.missing') }}</small>
    <small v-else-if="incomplete && references.length">{{ t('infra.impact.missingReference') }}</small>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { fetchCertificatesPage } from '../../api'
import { serviceImpactCount } from '../../utils/agentHelpers'
import { resolveCertificateServiceLinks } from '../relay/serviceReferences'
import { useI18n } from '../../i18n'
import ServiceRefLinks from './ServiceRefLinks.vue'

const props = defineProps({
  cert: { type: Object, required: true },
  maxVisible: { type: Number, default: 4 },
  initiallyOpen: Boolean
})
const { t } = useI18n()
const updated = ref(null)
const expanded = ref(props.initiallyOpen)
const loading = ref(false)
const failed = ref(false)
const count = computed(() => serviceImpactCount(updated.value || props.cert))
const references = computed(() => resolveCertificateServiceLinks(updated.value || props.cert))
const incomplete = computed(() => count.value === null || count.value !== references.value.length)
const canRetry = computed(() => Number.isSafeInteger(Number(props.cert.id)) && Number(props.cert.id) > 0)
let epoch = 0
watch(() => props.cert, (next, previous) => {
  epoch++
  updated.value = null
  failed.value = false
  loading.value = false
  if (next.id !== previous.id || next.agent_id !== previous.agent_id) expanded.value = props.initiallyOpen
})

async function retry() {
  if (loading.value || !canRetry.value) return
  const id = Number(props.cert.id)
  const agentId = String(props.cert.agent_id || '')
  const request = ++epoch
  loading.value = true
  try {
    const response = await fetchCertificatesPage({ agentId, q: `#id=${id}`, page: 1, pageSize: 1 })
    if (request !== epoch) return
    const next = response?.items?.find(item => Number(item.id) === id && (!agentId || String(item.agent_id) === agentId))
    if (next && response.total === 1) updated.value = next
    failed.value = incomplete.value
    expanded.value = true
  } catch {
    if (request === epoch) failed.value = true
  } finally {
    if (request === epoch) loading.value = false
  }
}
</script>

<style scoped>
.certificate-references {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}
.certificate-references button {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  gap: var(--space-1);
  border: 0;
  padding: 0;
  min-height: 2.25rem;
  background: none;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  cursor: pointer;
  text-align: start;
}
.certificate-references button:hover { text-decoration: underline; }
.certificate-references button > span { flex-shrink: 0; }
@media (max-width: 640px), (pointer: coarse) {
  .certificate-references button { min-height: 2.75rem; }
}
</style>
