<template>
  <div class="agent-related" data-testid="detail-tab-related">
    <FilterToolbar
      v-if="canSearch"
      v-model:search="search"
      :search-label="t('agents.detail.overview.search')"
      :search-placeholder="t('agents.detail.overview.search')"
      data-testid="detail-related-search"
    />
    <p v-if="!hasMatch && query" class="agent-related__empty" role="status">
      {{ t('agents.detail.overview.noMatch') }}
      <BaseButton size="sm" variant="ghost" @click="search = ''">{{ t('agents.page.clearFilters') }}</BaseButton>
    </p>
    <SectionCard
      v-if="!query || matchingServices.length"
      id="detail-related-services"
      tabindex="-1"
      :title="t('agents.detail.services.title')"
      :description="servicesSubtitle"
      heading-tag="h2"
      data-testid="detail-services-section"
    >
      <template #actions>
        <BaseButton variant="secondary" size="sm" :to="{ path: '/services/new', query: { agent_id: agentId } }" data-testid="detail-services-publish">
          <span class="i-ph-plus" aria-hidden="true"></span>
          {{ t('agents.detail.services.publishCta') }}
        </BaseButton>
      </template>
      <ResourceList
        v-if="matchingServices.length"
        flush
        :aria-label="t('agents.detail.services.title')"
        data-testid="detail-services-list"
      >
        <ResourceRow
          v-for="service in visibleServices"
          :key="service.id"
          class="agent-related__row"
          :title="servicePrimary(service)"
          :to="`/services/${service.id}`"
          clickable
          :data-testid="`detail-service-row-${service.id}`"
          @open="$emit('navigate', `/services/${service.id}`)"
        >
          <template #badges>
            <span class="agent-related__kind">
              {{ service.kind === 'web' ? t('agents.detail.services.kindWeb') : t('agents.detail.services.kindPort') }}
            </span>
            <span
              v-for="role in serviceNodeRoles(service, agentId, t)"
              :key="role.key"
              class="agent-related__role"
              :class="'is-' + role.tone"
              :data-testid="`detail-service-role-${role.key}`"
            >{{ role.label }}</span>
          </template>
          <template #subtitle>
            <span v-if="serviceEntrySubtitle(service)" class="agent-related__mono" :title="serviceEntrySubtitle(service)">{{ serviceEntrySubtitle(service) }}</span>
            <template v-if="serviceBackend(service)">
              <span class="agent-related__arrow" aria-hidden="true">→</span>
              <span class="agent-related__mono" :title="serviceBackend(service)">{{ serviceBackend(service) }}</span>
            </template>
          </template>
          <template v-if="listTags(service.tags).length" #meta>
            <span class="agent-related__tags" :title="listTags(service.tags).join(', ')">{{ listTags(service.tags).join(' · ') }}</span>
          </template>
          <template #status>
            <StatusPill :status="serviceStatus(service)" size="sm" />
          </template>
        </ResourceRow>
        <template v-if="matchingServices.length > previewLimit" #footer>
          <button type="button" class="agent-related__more" data-testid="detail-services-more" @click="toggle('services')">
            {{ moreLabel(matchingServices.length, 'services') }}
          </button>
        </template>
      </ResourceList>
      <p v-else class="agent-related__empty" data-testid="detail-services-empty">{{ t('agents.detail.services.empty') }}</p>
    </SectionCard>

    <SectionCard
      v-if="!query || matchingCertificates.length"
      id="detail-related-certificates"
      tabindex="-1"
      :title="t('agents.detail.sections.certificates')"
      heading-tag="h2"
      data-testid="detail-certificates-section"
    >
      <template #actions>
        <span class="agent-related__count">{{ matchingCertificates.length }}</span>
      </template>
      <ResourceList
        v-if="matchingCertificates.length"
        flush
        :aria-label="t('agents.detail.sections.certificates')"
        data-testid="detail-certificates-list"
      >
        <ResourceRow
          v-for="cert in visibleCertificates"
          :key="cert.id"
          class="agent-related__row"
          :title="certificatePrimary(cert)"
          :subtitle="certificateSecondary(cert, t, locale)"
          :to="managedLink('/certs', cert.id)"
          clickable
          :data-testid="`detail-certificate-row-${cert.id}`"
          @open="$emit('navigate', managedLink('/certs', cert.id))"
        >
          <template v-if="listTags(cert.tags).length" #meta>
            <span class="agent-related__tags" :title="listTags(cert.tags).join(', ')">{{ listTags(cert.tags).join(' · ') }}</span>
          </template>
          <template #status>
            <StatusPill :status="certificateStatusBadge(cert, t).tone" :label="certificateStatusBadge(cert, t).label" size="sm" />
          </template>
        </ResourceRow>
        <template v-if="matchingCertificates.length > previewLimit" #footer>
          <button type="button" class="agent-related__more" data-testid="detail-certificates-more" @click="toggle('certificates')">
            {{ moreLabel(matchingCertificates.length, 'certificates') }}
          </button>
        </template>
      </ResourceList>
      <p v-else class="agent-related__empty" data-testid="detail-certificates-empty">{{ t('agents.detail.empty.certificates') }}</p>
    </SectionCard>

    <SectionCard
      v-if="!query || matchingListeners.length"
      id="detail-related-listeners"
      tabindex="-1"
      :title="t('agents.detail.sections.relayListeners')"
      heading-tag="h2"
      data-testid="detail-listeners-section"
    >
      <template #actions>
        <span class="agent-related__count">{{ matchingListeners.length }}</span>
      </template>
      <ResourceList
        v-if="matchingListeners.length"
        flush
        :aria-label="t('agents.detail.sections.relayListeners')"
        data-testid="detail-listeners-list"
      >
        <ResourceRow
          v-for="listener in visibleListeners"
          :key="listener.id"
          class="agent-related__row"
          :title="listenerPrimary(listener)"
          :to="managedLink('/relay-listeners', listener.id)"
          :muted="listener.enabled === false"
          clickable
          :data-testid="`detail-listener-row-${listener.id}`"
          @open="$emit('navigate', managedLink('/relay-listeners', listener.id))"
        >
          <template #badges>
            <span v-if="listenerTransportLabel(listener)" class="agent-related__kind">{{ listenerTransportLabel(listener) }}</span>
            <span v-if="listener.managed_by_service_id" class="agent-related__role">{{ t('agents.detail.listener.managedByService') }}</span>
          </template>
          <template #subtitle>
            <span class="agent-related__mono" :title="listenerListenAddr(listener)">{{ listenerListenAddr(listener) }}</span>
            <template v-if="listenerPublicAddr(listener)">
              <span class="agent-related__arrow" aria-hidden="true">→</span>
              <span class="agent-related__mono" :title="listenerPublicAddr(listener)">{{ listenerPublicAddr(listener) }}</span>
            </template>
          </template>
          <template v-if="listTags(listener.tags).length" #meta>
            <span class="agent-related__tags" :title="listTags(listener.tags).join(', ')">{{ listTags(listener.tags).join(' · ') }}</span>
          </template>
          <template #status>
            <StatusPill
              :status="listener.enabled !== false ? 'success' : 'neutral'"
              :label="listener.enabled !== false ? t('agents.detail.listener.enabled') : t('agents.detail.listener.disabled')"
              size="sm"
            />
          </template>
        </ResourceRow>
        <template v-if="matchingListeners.length > previewLimit" #footer>
          <button type="button" class="agent-related__more" data-testid="detail-listeners-more" @click="toggle('listeners')">
            {{ moreLabel(matchingListeners.length, 'listeners') }}
          </button>
        </template>
      </ResourceList>
      <p v-else class="agent-related__empty" data-testid="detail-listeners-empty">{{ t('agents.detail.empty.relayListeners') }}</p>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import FilterToolbar from '../../base/FilterToolbar.vue'
import BaseButton from '../../base/BaseButton.vue'
import ResourceList from '../../base/ResourceList.vue'
import ResourceRow from '../../base/ResourceRow.vue'
import SectionCard from '../../base/SectionCard.vue'
import StatusPill from '../../base/StatusPill.vue'
import {
  certificatePrimary,
  certificateSecondary,
  certificateStatusBadge,
  listenerListenAddr,
  listenerPrimary,
  listenerPublicAddr,
  listenerTransportLabel,
  listTags,
  serviceBackend,
  serviceEntrySubtitle,
  serviceNodeRoles,
  servicePrimary,
  serviceStatus,
} from './agentDetailFormat.js'

const props = defineProps({
  agentId: { type: String, required: true },
  services: { type: Array, default: () => [] },
  certificates: { type: Array, default: () => [] },
  listeners: { type: Array, default: () => [] },
  previewLimit: { type: Number, default: 10 },
})

defineEmits(['navigate'])

const { t, locale } = useI18n()

const expanded = ref({})
const search = ref('')
const canSearch = computed(() => props.services.length + props.certificates.length + props.listeners.length > props.previewLimit)
const query = computed(() => search.value.trim().toLowerCase())
watch([query, () => props.agentId], () => { expanded.value = {} })
watch([canSearch, () => props.agentId], ([enabled, id], [, previousId]) => {
  if (!enabled || id !== previousId) search.value = ''
})

function matching(items, fields) {
  const needle = query.value
  if (!needle) return items
  return items.filter(item => [
    '#' + item.id, item.name, ...listTags(item.tags), ...fields(item),
  ].some(value => String(value ?? '').toLowerCase().includes(needle)))
}
const matchingServices = computed(() => matching(props.services, item => [
  serviceEntrySubtitle(item), serviceBackend(item), item.kind, ...serviceNodeRoles(item, props.agentId, t).map(role => role.label),
]))
const matchingCertificates = computed(() => matching(props.certificates, item => [item.domain]))
const matchingListeners = computed(() => matching(props.listeners, item => [
  listenerListenAddr(item), listenerPublicAddr(item), listenerTransportLabel(item),
]))
const hasMatch = computed(() => matchingServices.value.length || matchingCertificates.value.length || matchingListeners.value.length)

function preview(list, key) {
  return expanded.value[key] ? list : list.slice(0, props.previewLimit)
}

const visibleServices = computed(() => preview(matchingServices.value, 'services'))
const visibleCertificates = computed(() => preview(matchingCertificates.value, 'certificates'))
const visibleListeners = computed(() => preview(matchingListeners.value, 'listeners'))

const servicesSubtitle = computed(() => {
  const web = matchingServices.value.filter(service => service.kind === 'web').length
  const port = matchingServices.value.filter(service => service.kind === 'port').length
  return web || port ? t('agents.detail.services.subtitle', { web, port }) : ''
})

function toggle(key) {
  expanded.value = { ...expanded.value, [key]: !expanded.value[key] }
}

function moreLabel(total, key) {
  return expanded.value[key]
    ? t('agents.detail.listFooter.collapse')
    : t('agents.detail.listFooter.viewAll', { total })
}

function managedLink(path, id) {
  return { path, query: { agentId: props.agentId, search: `#id=${id}` } }
}
</script>

<style scoped>
.agent-related {
  display: grid;
  gap: var(--space-5);
}

.agent-related :deep(.section-block__header) { align-items: center; }
.agent-related__row { padding: var(--space-3-5) var(--space-1); align-items: center; }
.agent-related__row :deep(.resource-row__title-line) { flex-wrap: wrap; row-gap: 2px; }
.agent-related__row :deep(.resource-row__badges) {
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
}
.agent-related__row :deep(.resource-row__subtitle) {
  display: flex;
  gap: var(--space-1-5);
  align-items: center;
  font-size: var(--text-xs);
}
.agent-related__row :deep(.resource-row__meta) { max-width: 22%; font-size: var(--text-xs); }
.agent-related__row :deep(.resource-row__status) { min-width: 5.5rem; max-width: 30%; }
.agent-related__role.is-warning { color: var(--color-warning-text); }
.agent-related__role.is-danger { color: var(--color-danger-text); }
.agent-related__mono,
.agent-related__tags {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-related__mono { font-family: var(--font-mono); }
.agent-related__arrow { flex-shrink: 0; color: var(--color-text-muted); }
.agent-related__empty,
.agent-related__count {
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  margin: 0;
}
.agent-related__count { font-variant-numeric: tabular-nums; }
.agent-related__more { width: 100%; min-height: 2.25rem; }

.agent-related__more {
  padding: var(--space-1) var(--space-2);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.agent-related__more:hover {
  background: var(--color-primary-50);
}

.agent-related__more:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

@media (max-width: 760px) {
  .agent-related__row :deep(.resource-row__meta) { display: none; }
  .agent-related__row :deep(.resource-row__status) { min-width: 0; }
  .agent-related__row { align-items: start; padding-inline: 0; }
  .agent-related__row :deep(.resource-row__subtitle) { display: block; white-space: nowrap; }
  .agent-related__arrow { margin-inline: var(--space-1); }
}
</style>
