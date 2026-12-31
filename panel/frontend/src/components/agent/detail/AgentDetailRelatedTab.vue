<template>
  <div class="agent-related" data-testid="detail-tab-related">
    <FilterToolbar
      v-if="canSearch"
      v-model:search="search"
      :search-label="t('agents.detail.overview.search')"
      :search-placeholder="t('agents.detail.overview.search')"
      data-testid="detail-related-search"
    />
    <p v-if="!hasMatch && query && !incomplete" class="agent-related__empty" role="status">
      {{ t('agents.detail.overview.noMatch') }}
      <BaseButton size="sm" variant="ghost" @click="search = ''">{{ t('agents.page.clearFilters') }}</BaseButton>
    </p>
    <SectionCard
      v-if="!query || matchingServices.length || activeRole || hasNotice('services')"
      id="detail-related-services"
      tabindex="-1"
      :title="t('agents.detail.services.title')"
      heading-tag="h2"
      data-testid="detail-services-section"
    >
      <template #title>{{ t('agents.detail.services.title') }} <span v-if="!hasNotice('services')" class="agent-related__count">{{ matchingServices.length }}</span></template>
      <template #actions>
        <BaseButton v-if="canWrite" variant="secondary" size="sm" :to="{ path: '/services/new', query: { agent_id: agentId } }" data-testid="detail-services-publish">
          <span class="i-ph-plus" aria-hidden="true"></span>
          {{ t('agents.detail.services.publishCta') }}
        </BaseButton>
      </template>
      <AgentResourceNotice kind="services" :state="resourceStates.services" @retry="$emit('retry-resource', $event)" />
      <template v-if="services.length">
        <p class="agent-related__scope">{{ t('agents.impact.scope') }}</p>
        <div class="agent-related__roles" role="group" :aria-label="t('agents.impact.services')">
          <button
            v-for="role in roleOptions"
            :key="role.key"
            type="button"
            :aria-pressed="activeRole === role.key"
            :data-testid="`detail-role-${role.key || 'all'}`"
            @click="activeRole = role.key"
          >{{ role.label }} <span>{{ role.count }}</span></button>
        </div>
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
          class="agent-related__row agent-related__row--service"
          :title="servicePrimary(service)"
          :to="`/services/${service.id}`"
          clickable
          :data-testid="`detail-service-row-${service.id}`"
          @open="$emit('navigate', `/services/${service.id}`)"
        >
          <template #leading>
            <span :class="service.kind === 'port' ? 'i-ph-plugs-connected-duotone' : 'i-ph-globe-duotone'"></span>
          </template>
          <template #badges>
            <span class="visually-hidden">
              {{ service.kind === 'web' ? t('agents.detail.services.kindWeb') : t('agents.detail.services.kindPort') }}
            </span>
            <span
              v-for="role in rolesById.get(service.id)"
              :key="role.key"
              class="agent-related__role"
              :class="'is-' + role.tone"
              :data-testid="`detail-service-role-${role.key}`"
            >{{ role.label }}</span>
          </template>
          <template #subtitle>
            <span v-if="serviceEntrySubtitle(service)" class="agent-related__mono" :title="serviceEntrySubtitle(service)"><template v-for="(part, idx) in breakableUrl(serviceEntrySubtitle(service))" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            <template v-if="backendById.get(service.id)">
              <span class="agent-related__arrow" aria-hidden="true">→</span>
              <span class="agent-related__mono" :title="backendById.get(service.id)"><template v-for="(part, idx) in breakableUrl(backendById.get(service.id))" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            </template>
          </template>
          <template v-if="query && listTags(service.tags).length" #meta>
            <span class="agent-related__tags" :title="listTags(service.tags).join(', ')">{{ listTags(service.tags).join(' · ') }}</span>
          </template>
          <template #status>
            <ServiceStatusBadge :service="service" size="sm" />
          </template>
        </ResourceRow>
        <template v-if="matchingServices.length > previewLimit" #footer>
          <button
            type="button"
            class="agent-related__more"
            data-testid="detail-services-more"
            :aria-expanded="Boolean(expanded.services)"
            @click="toggle('services', $event)"
          >
            <span :class="expanded.services ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
            {{ moreLabel(matchingServices.length, 'services') }}
          </button>
        </template>
      </ResourceList>
      <p v-else-if="!hasNotice('services')" class="agent-related__empty" data-testid="detail-services-empty">{{ activeRole || query ? t('agents.detail.overview.noMatch') : t('agents.detail.services.empty') }}</p>
    </SectionCard>

    <SectionCard
      v-if="!query || matchingCertificates.length || hasNotice('certificates')"
      id="detail-related-certificates"
      tabindex="-1"
      :title="t('agents.detail.sections.certificates')"
      heading-tag="h2"
      data-testid="detail-certificates-section"
    >
      <template #title>{{ t('agents.detail.sections.certificates') }} <span v-if="!hasNotice('certificates')" class="agent-related__count">{{ matchingCertificates.length }}</span></template>
      <AgentResourceNotice kind="certificates" :state="resourceStates.certificates" @retry="$emit('retry-resource', $event)" />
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
          <template #leading><span class="i-ph-certificate-duotone"></span></template>
          <template v-if="query && listTags(cert.tags).length" #meta>
            <span class="agent-related__tags" :title="listTags(cert.tags).join(', ')">{{ listTags(cert.tags).join(' · ') }}</span>
          </template>
          <template #status>
            <StatusPill :status="certificateStatusBadge(cert, t).tone" :label="certificateStatusBadge(cert, t).label" size="sm" />
          </template>
        </ResourceRow>
        <template v-if="matchingCertificates.length > previewLimit" #footer>
          <button
            type="button"
            class="agent-related__more"
            data-testid="detail-certificates-more"
            :aria-expanded="Boolean(expanded.certificates)"
            @click="toggle('certificates', $event)"
          >
            <span :class="expanded.certificates ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
            {{ moreLabel(matchingCertificates.length, 'certificates') }}
          </button>
        </template>
      </ResourceList>
      <p v-else-if="!hasNotice('certificates')" class="agent-related__empty" data-testid="detail-certificates-empty">{{ t('agents.detail.empty.certificates') }}</p>
    </SectionCard>

    <SectionCard
      v-if="!query || matchingListeners.length || hasNotice('listeners')"
      id="detail-related-listeners"
      tabindex="-1"
      :title="t('agents.detail.sections.relayListeners')"
      heading-tag="h2"
      data-testid="detail-listeners-section"
    >
      <template #title>{{ t('agents.detail.sections.relayListeners') }} <span v-if="!hasNotice('listeners')" class="agent-related__count">{{ matchingListeners.length }}</span></template>
      <AgentResourceNotice kind="listeners" :state="resourceStates.listeners" @retry="$emit('retry-resource', $event)" />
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
          <template #leading><span class="i-ph-broadcast-duotone"></span></template>
          <template #badges>
            <span v-if="listenerTransportLabel(listener)" class="agent-related__kind">{{ listenerTransportLabel(listener) }}</span>
            <span v-if="listener.managed_by_service_id || listener.managed_by_service" class="agent-related__role">{{ t('agents.detail.listener.managedByService') }}</span>
          </template>
          <template #subtitle>
            <span class="agent-related__mono" :title="listenerListenAddr(listener)"><template v-for="(part, idx) in breakableUrl(listenerListenAddr(listener))" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            <template v-if="listenerPublicAddr(listener)">
              <span class="agent-related__arrow" aria-hidden="true">→</span>
              <span class="agent-related__mono" :title="listenerPublicAddr(listener)"><template v-for="(part, idx) in breakableUrl(listenerPublicAddr(listener))" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            </template>
          </template>
          <template v-if="query && listTags(listener.tags).length" #meta>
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
          <button
            type="button"
            class="agent-related__more"
            data-testid="detail-listeners-more"
            :aria-expanded="Boolean(expanded.listeners)"
            @click="toggle('listeners', $event)"
          >
            <span :class="expanded.listeners ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
            {{ moreLabel(matchingListeners.length, 'listeners') }}
          </button>
        </template>
      </ResourceList>
      <p v-else-if="!hasNotice('listeners')" class="agent-related__empty" data-testid="detail-listeners-empty">{{ t('agents.detail.empty.relayListeners') }}</p>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { useResourceAccess } from '../../../context/resourceAccess.js'
import ServiceStatusBadge from '../../service/list/ServiceStatusBadge.vue'
import AgentResourceNotice from './AgentResourceNotice.vue'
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
} from './agentDetailFormat.js'

const props = defineProps({
  agentId: { type: String, required: true },
  services: { type: Array, default: () => [] },
  certificates: { type: Array, default: () => [] },
  listeners: { type: Array, default: () => [] },
  resourceStates: { type: Object, default: () => ({}) },
  previewLimit: { type: Number, default: 10 },
})

defineEmits(['navigate', 'retry-resource'])

const { t, locale } = useI18n()
const { canWrite } = useResourceAccess()

function hasNotice(key) {
  const state = props.resourceStates[key]
  return state?.failed || state?.loading
}
const incomplete = computed(() => Object.keys(props.resourceStates).some(hasNotice))

const activeRole = ref('')
watch(() => props.agentId, () => { activeRole.value = '' })
const expanded = ref({})
const search = ref('')
const canSearch = computed(() => props.services.length + props.certificates.length + props.listeners.length > props.previewLimit)
const query = computed(() => search.value.trim().toLowerCase())
watch([query, activeRole, () => props.agentId], () => { expanded.value = {} })
watch([canSearch, () => props.agentId], ([enabled, id], [, previousId]) => {
  if (!enabled || id !== previousId) search.value = ''
})

function matching(items, fields) {
  const needle = query.value
  if (!needle) return items
  const id = needle.match(/^#(?:id=)?([0-9]+)$/)?.[1]
  if (id) return items.filter(item => String(item.id) === id)
  return items.filter(item => [
    '#' + item.id, item.name, ...listTags(item.tags), ...fields(item),
  ].some(value => String(value ?? '').toLowerCase().includes(needle)))
}
const listenerIds = computed(() => new Set(props.listeners
  .filter(listener => String(listener.agent_id) === props.agentId)
  .map(listener => String(listener.id))))
const rolesById = computed(() => new Map(props.services.map(service => [service.id, serviceNodeRoles(service, props.agentId, t, listenerIds.value)])))
const searchedServices = computed(() => matching(props.services, item => [
  serviceEntrySubtitle(item), serviceBackend(item, t), item.kind, ...rolesById.value.get(item.id).map(role => role.label),
]))
function matchesRole(service, key) {
  if (!key) return true
  return rolesById.value.get(service.id).some(role => key === 'other'
    ? !['entry', 'relay', 'service'].includes(role.key)
    : role.key === key)
}
const roleOptions = computed(() => [
  { key: '', label: t('agents.impact.roleAll') },
  { key: 'entry', label: t('agents.detail.services.roleEntry') },
  { key: 'relay', label: t('agents.detail.services.roleRelay') },
  { key: 'service', label: t('agents.detail.services.roleService') },
  { key: 'other', label: t('agents.impact.other') }
].map(option => ({
  ...option, count: searchedServices.value.filter(item => matchesRole(item, option.key)).length
})))
const matchingServices = computed(() => searchedServices.value.filter(item => matchesRole(item, activeRole.value)))
const matchingCertificates = computed(() => matching(props.certificates, item => [item.domain]))
const matchingListeners = computed(() => matching(props.listeners, item => [
  listenerListenAddr(item), listenerPublicAddr(item), listenerTransportLabel(item),
]))
const hasMatch = computed(() => matchingServices.value.length || matchingCertificates.value.length || matchingListeners.value.length)

function preview(list, key) {
  return expanded.value[key] ? list : list.slice(0, props.previewLimit)
}

const visibleServices = computed(() => preview(matchingServices.value, 'services'))
const backendById = computed(() => new Map(visibleServices.value.map(service => [service.id, serviceBackend(service, t)])))
const visibleCertificates = computed(() => preview(matchingCertificates.value, 'certificates'))
const visibleListeners = computed(() => preview(matchingListeners.value, 'listeners'))

async function toggle(key, event) {
  const button = event.currentTarget
  const opening = !expanded.value[key]
  expanded.value = { ...expanded.value, [key]: opening }
  await nextTick()
  // The button can move hundreds of rows. Start at the first new link
  // or bring the collapsed footer back into view for the next section.
  const target = opening
    ? button.closest('.resource-list')?.querySelectorAll('.resource-row__title')[props.previewLimit]
    : button
  target?.focus({ preventScroll: true })
  target?.scrollIntoView?.({ block: 'nearest', behavior: 'instant' })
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
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.agent-related__scope {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.agent-related__roles {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  margin-block: var(--space-3);
}
.agent-related__roles button {
  appearance: none;
  padding: var(--space-1) var(--space-3);
  min-height: var(--control-height-md);
  background: transparent;
  color: var(--color-text-secondary);
  border: 0;
  border-radius: var(--radius-control);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}
.agent-related__roles button span { font-variant-numeric: tabular-nums; }
.agent-related__roles button:hover { background: var(--color-bg-hover); }
.agent-related__roles button[aria-pressed="true"] {
  color: var(--color-primary);
  background: var(--color-primary-50);
  font-weight: var(--font-semibold);
}
@media (pointer: coarse) {
  .agent-related__roles button { min-height: 2.75rem; }
}
.agent-related :deep(.section-block__header) { align-items: center; }
.agent-related__row :deep(.resource-row__leading) {
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  font-size: 1.125rem;
}
.agent-related__row :deep(.resource-row__title) { white-space: normal; overflow-wrap: break-word; word-break: normal; }
.agent-related__row :deep(.resource-row__title-line) { flex-wrap: wrap; row-gap: 2px; }
.agent-related__row :deep(.resource-row__badges) {
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  overflow-wrap: break-word; word-break: normal;
}
.agent-related__row :deep(.resource-row__subtitle) {
  display: flex;
  gap: var(--space-1-5);
  align-items: center;
  font-size: var(--text-xs);
}
.agent-related__row :deep(.resource-row__meta) { max-width: 22%; font-size: var(--text-xs); }
.agent-related__row :deep(.resource-row__status) { min-width: 5.5rem; max-width: 30%; }
.agent-related__role.is-info { color: var(--color-info-text); }
.agent-related__mono,
.agent-related__tags {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-related__mono { font-family: var(--font-mono); }
.agent-related__mono wbr { display: none; }
.agent-related__arrow { flex-shrink: 0; color: var(--color-text-muted); }
.agent-related__empty,
.agent-related__count {
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  margin: 0;
}
.agent-related__count { margin-left: var(--space-1); font-weight: var(--font-normal); font-variant-numeric: tabular-nums; }

.agent-related__more {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  width: 100%;
  min-height: 2.5rem;
  padding: var(--space-1) 0;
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

.agent-related__row--service :deep(.resource-row__subtitle) {
  flex-wrap: wrap;
  white-space: normal;
}
.agent-related__row--service .agent-related__mono {
  overflow-wrap: anywhere;
  white-space: normal;
}

@media (max-width: 760px) {
  .agent-related__row :deep(.resource-row__meta) { display: none; }
  .agent-related__row :deep(.resource-row__status) { min-width: 0; }
  .agent-related__row {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: start;
    row-gap: 2px;
  }
  .agent-related__row :deep(.resource-row__main) { display: contents; }
  .agent-related__row :deep(.resource-row__status) { grid-column: 3; grid-row: 1; max-width: none; }
  .agent-related__row :deep(.resource-row__leading) { grid-row: 1 / 3; }
  .agent-related__row :deep(.resource-row__title-line) { grid-column: 2; }
  .agent-related__row :deep(.resource-row__subtitle) {
    grid-column: 2 / -1;
    display: flex;
    align-items: flex-start;
    flex-direction: column;
    gap: 2px;
    white-space: normal;
    overflow-wrap: break-word; word-break: normal;
  }
  .agent-related__mono { overflow: visible; white-space: normal; overflow-wrap: break-word; word-break: normal; }
  .agent-related__mono wbr { display: inline; }
  .agent-related__arrow { display: none; }
  .agent-related__mono + .agent-related__arrow + .agent-related__mono::before {
    content: '↳ ';
    color: var(--color-text-muted);
  }
}
@media (max-width: 479px) {
  .agent-related__row { grid-template-columns: minmax(0, 1fr) auto; }
  .agent-related__row :deep(.resource-row__leading) { display: none; }
  .agent-related__row :deep(.resource-row__status) { grid-column: 2; }
  .agent-related__row :deep(.resource-row__title-line) { grid-column: 1; }
  .agent-related__row :deep(.resource-row__subtitle) { grid-column: 1 / -1; }
  .agent-related__row--service :deep(.resource-row__title-line) { grid-column: 1 / -1; }
  .agent-related__row--service :deep(.resource-row__status) {
    grid-column: 1 / -1;
    grid-row: 2;
    justify-self: start;
  }
}
</style>
