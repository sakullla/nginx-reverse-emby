<template>
  <DeleteConfirmDialog
    :show="show"
    :title="title || t('infra.impact.changes')"
    :message="message"
    :confirm-text="confirmText || t('infra.impact.confirmChanges')"
    :irreversible="irreversible"
    :confirm-disabled="blocked"
    :error="error"
    :loading="loading"
    @cancel="$emit('cancel')"
    @confirm="!blocked && !loading && $emit('confirm')"
  >
    <template #default>
      {{ message }}
      <ResourceDeletePreview :items="previews" :notice="notice" />
    </template>
    <template #details>
      <div class="impact-review" data-testid="impact-review">
        <slot />
        <p>{{ t('infra.impact.visible') }}</p>
        <div v-for="entry in entries" :key="entry.key" class="impact-review__item">
          <strong v-if="entries.length > 1">#{{ entry.item.id }} · {{ entry.name }}</strong>
          <CertificateReferences v-if="kind === 'cert'" :cert="entry.item" initially-open />
          <LazyServiceRefs
            v-else-if="entry.count"
            :relay-listener-id="kind === 'relay' ? entry.item.id : null"
            :egress-profile-id="kind === 'egress' ? entry.item.id : null"
            :count="entry.count"
          />
          <span v-else-if="entry.count === 0 || unresolved.length > 1">{{ entry.count === 0 ? t('infra.impact.empty') : t('infra.impact.unknown') }}</span>
        </div>
        <LazyServiceRefsBody
          v-if="show && unresolved.length && kind !== 'cert'"
          :key="scope"
          :relay-listener-id="kind === 'relay' && unresolved.length === 1 ? unresolved[0] : null"
          :relay-listener-ids="kind === 'relay' && unresolved.length > 1 ? unresolved : undefined"
          :egress-profile-id="kind === 'egress' ? unresolved[0] : null"
          @resolved="resolvedCount = $event"
        />
        <p v-if="managed" class="impact-review__warning" role="alert">{{ t('infra.impact.managedRestriction') }}</p>
        <p v-else-if="blocked && inUse" class="impact-review__warning" role="alert" data-testid="impact-in-use">{{ t('infra.impact.inUse') }}</p>
        <p v-else-if="kind !== 'cert' && unresolved.length && resolvedCount === null" class="impact-review__warning">{{ t('infra.impact.missing') }}</p>
      </div>
    </template>
  </DeleteConfirmDialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { isSystemRelayCA } from '../../utils/certificateTemplates'
import { serviceImpactCount } from '../../utils/agentHelpers'
import { listenerEndpoint } from '../relay/endpointState.mjs'
import { isManagedListener, resolveListenerServiceLinks, resolveEgressServiceLinks, resolveCertificateServiceLinks } from '../relay/serviceReferences.js'
import { parseProxyAddress, safeProxyText } from '../egress/proxyAddress.js'
import ResourceDeletePreview from '../common/ResourceDeletePreview.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import CertificateReferences from './CertificateReferences.vue'
import LazyServiceRefs from './LazyServiceRefs.vue'
import LazyServiceRefsBody from './LazyServiceRefsBody.vue'

const props = defineProps({
  show: Boolean,
  items: { type: Array, required: true },
  kind: { type: String, required: true },
  title: { type: String, default: '' },
  message: { type: String, required: true },
  confirmText: { type: String, default: '' },
  notice: { type: String, default: '' },
  error: { type: String, default: '' },
  // The control plane forbids disabling or deleting in-use relays
  // and egress profiles. A replacement may affect live traffic.
  requireUnused: Boolean,
  irreversible: Boolean,
  loading: Boolean
})
defineEmits(['confirm', 'cancel'])
const { t } = useI18n()
const resolvedCount = ref(null)
const entries = computed(() => props.items.filter(Boolean).map(item => {
  const name = props.kind === 'cert' ? item.domain : props.kind === 'egress' ? safeProxyText(item.name) : item.name
  const services = props.kind === 'cert' ? resolveCertificateServiceLinks(item)
    : props.kind === 'relay' ? resolveListenerServiceLinks(item).referencedBy : resolveEgressServiceLinks(item)
  const address = props.kind === 'relay' ? listenerEndpoint(item)
    : props.kind === 'egress' ? parseProxyAddress(item.proxy_url)?.address || item.type : ''
  const count = serviceImpactCount(item)
  return {
    item,
    key: String(item.agent_id || '') + ':' + item.id,
    name: name || '#' + item.id,
    detail: ['#' + item.id, address].filter(Boolean).join(' · '),
    owner: props.kind === 'egress' ? t('infra.impact.globalProfile') : [...new Set([item.agent_name, item.agent_id].filter(Boolean))].join(' · '),
    services,
    count: count === null || count < services.length ? null : count
  }
}))
const previews = computed(() => entries.value.map(({ key, name, detail, owner }) => ({ key, name, detail, owner })))
const unresolved = computed(() => entries.value.filter(entry => entry.count === null).map(entry => entry.item.id))
const scope = computed(() => JSON.stringify([props.show, props.kind, unresolved.value]))
watch(scope, () => { resolvedCount.value = null }, { flush: 'sync' })
const managed = computed(() => entries.value.some(({ item }) =>
  props.kind === 'relay' ? isManagedListener(item) : props.kind === 'cert' && isSystemRelayCA(item)))
const inUse = computed(() => resolvedCount.value > 0 || entries.value.some(entry => entry.count > 0 || entry.services.length))
const blocked = computed(() => !entries.value.length || managed.value ||
  (props.requireUnused && (inUse.value || (unresolved.value.length > 0 && resolvedCount.value === null))))
</script>

<style scoped>
.impact-review, .impact-review__item {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}
.impact-review__item { gap: var(--space-1); }
.impact-review p { margin: 0; }
.impact-review__warning { color: var(--color-warning-text); }
</style>
