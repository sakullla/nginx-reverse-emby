<template>
  <div class="agent-related" data-testid="detail-tab-related">
    <SectionCard
      id="detail-related-services"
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
        v-if="services.length"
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
          <template #leading>
            <span :class="service.kind === 'web' ? 'i-ph-globe-simple' : 'i-ph-plugs-connected'"></span>
          </template>
          <template #badges>
            <BaseBadge
              v-for="role in serviceNodeRoles(service, agentId, t)"
              :key="role.key"
              :tone="role.tone"
              size="sm"
              :data-testid="`detail-service-role-${role.key}`"
            >{{ role.label }}</BaseBadge>
          </template>
          <template #subtitle>
            <span class="agent-related__mono" :title="serviceEntrySubtitle(service)">{{ serviceEntrySubtitle(service) }}</span>
            <template v-if="serviceBackend(service)">
              <span class="agent-related__arrow" aria-hidden="true">→</span>
              <span class="agent-related__mono" :title="serviceBackend(service)">{{ serviceBackend(service) }}</span>
            </template>
          </template>
          <template #meta>
            <span class="agent-related__tags" :title="listTags(service.tags).join(', ')">
              <BaseBadge v-for="tag in listTags(service.tags).slice(0, 2)" :key="tag" tone="neutral" size="sm">{{ tag }}</BaseBadge>
              <BaseBadge v-if="listTags(service.tags).length > 2" tone="neutral" size="sm">+{{ listTags(service.tags).length - 2 }}</BaseBadge>
            </span>
            <BaseBadge :tone="service.kind === 'web' ? 'primary' : 'neutral'" size="sm">
              {{ service.kind === 'web' ? t('agents.detail.services.kindWeb') : t('agents.detail.services.kindPort') }}
            </BaseBadge>
          </template>
          <template #status>
            <StatusPill :status="serviceStatus(service)" size="sm" />
          </template>
        </ResourceRow>
        <template v-if="services.length > previewLimit" #footer>
          <button type="button" class="agent-related__more" data-testid="detail-services-more" @click="toggle('services')">
            {{ moreLabel(services.length, 'services') }}
          </button>
        </template>
      </ResourceList>
      <EmptyState
        v-else
        compact
        illustration="services"
        :title="t('agents.detail.services.empty')"
        description=""
        data-testid="detail-services-empty"
      />
    </SectionCard>

    <SectionCard
      id="detail-related-certificates"
      :title="t('agents.detail.sections.certificates')"
      heading-tag="h2"
      data-testid="detail-certificates-section"
    >
      <template #actions>
        <BaseBadge tone="neutral" size="sm">{{ certificates.length }}</BaseBadge>
      </template>
      <ResourceList
        v-if="certificates.length"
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
          <template #leading><span class="i-ph-certificate"></span></template>
          <template v-if="listTags(cert.tags).length" #meta>
            <span class="agent-related__tags" :title="listTags(cert.tags).join(', ')">
              <BaseBadge v-for="tag in listTags(cert.tags).slice(0, 3)" :key="tag" tone="neutral" size="sm">{{ tag }}</BaseBadge>
              <BaseBadge v-if="listTags(cert.tags).length > 3" tone="neutral" size="sm">+{{ listTags(cert.tags).length - 3 }}</BaseBadge>
            </span>
          </template>
          <template #status>
            <BaseBadge :tone="certificateStatusBadge(cert, t).tone" size="sm">{{ certificateStatusBadge(cert, t).label }}</BaseBadge>
          </template>
        </ResourceRow>
        <template v-if="certificates.length > previewLimit" #footer>
          <button type="button" class="agent-related__more" data-testid="detail-certificates-more" @click="toggle('certificates')">
            {{ moreLabel(certificates.length, 'certificates') }}
          </button>
        </template>
      </ResourceList>
      <EmptyState
        v-else
        compact
        illustration="certs"
        :title="t('agents.detail.empty.certificates')"
        description=""
        data-testid="detail-certificates-empty"
      />
    </SectionCard>

    <SectionCard
      id="detail-related-listeners"
      :title="t('agents.detail.sections.relayListeners')"
      heading-tag="h2"
      data-testid="detail-listeners-section"
    >
      <template #actions>
        <BaseBadge tone="neutral" size="sm">{{ listeners.length }}</BaseBadge>
      </template>
      <ResourceList
        v-if="listeners.length"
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
          <template #leading><span class="i-ph-arrows-left-right"></span></template>
          <template #badges>
            <BaseBadge v-if="listener.managed_by_service_id" tone="primary" size="sm">{{ t('agents.detail.listener.managedByService') }}</BaseBadge>
          </template>
          <template #subtitle>
            <span class="agent-related__mono" :title="listenerListenAddr(listener)">{{ listenerListenAddr(listener) }}</span>
            <template v-if="listenerPublicAddr(listener)">
              <span class="agent-related__arrow" aria-hidden="true">→</span>
              <span class="agent-related__mono" :title="listenerPublicAddr(listener)">{{ listenerPublicAddr(listener) }}</span>
            </template>
          </template>
          <template #meta>
            <span v-if="listTags(listener.tags).length" class="agent-related__tags" :title="listTags(listener.tags).join(', ')">
              <BaseBadge v-for="tag in listTags(listener.tags).slice(0, 3)" :key="tag" tone="neutral" size="sm">{{ tag }}</BaseBadge>
              <BaseBadge v-if="listTags(listener.tags).length > 3" tone="neutral" size="sm">+{{ listTags(listener.tags).length - 3 }}</BaseBadge>
            </span>
            <BaseBadge v-if="listenerTransportLabel(listener)" tone="neutral" subtone="secondary" size="sm">{{ listenerTransportLabel(listener) }}</BaseBadge>
          </template>
          <template #status>
            <BaseBadge :tone="listener.enabled !== false ? 'success' : 'neutral'" size="sm">
              {{ listener.enabled !== false ? t('agents.detail.listener.enabled') : t('agents.detail.listener.disabled') }}
            </BaseBadge>
          </template>
        </ResourceRow>
        <template v-if="listeners.length > previewLimit" #footer>
          <button type="button" class="agent-related__more" data-testid="detail-listeners-more" @click="toggle('listeners')">
            {{ moreLabel(listeners.length, 'listeners') }}
          </button>
        </template>
      </ResourceList>
      <EmptyState
        v-else
        compact
        illustration="generic"
        :title="t('agents.detail.empty.relayListeners')"
        description=""
        data-testid="detail-listeners-empty"
      />
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import BaseBadge from '../../base/BaseBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import EmptyState from '../../base/EmptyState.vue'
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

const expanded = ref({ services: false, certificates: false, listeners: false })

function preview(list, key) {
  return expanded.value[key] ? list : list.slice(0, props.previewLimit)
}

const visibleServices = computed(() => preview(props.services, 'services'))
const visibleCertificates = computed(() => preview(props.certificates, 'certificates'))
const visibleListeners = computed(() => preview(props.listeners, 'listeners'))

const servicesSubtitle = computed(() => {
  const web = props.services.filter((service) => service.kind === 'web').length
  const port = props.services.filter((service) => service.kind === 'port').length
  return t('agents.detail.services.subtitle', { web, port })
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
  gap: var(--space-4);
}

.agent-related__row :deep(.resource-row__subtitle) {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.agent-related__mono {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.agent-related__arrow {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.agent-related__tags {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  min-width: 0;
}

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

@media (max-width: 640px) {
  .agent-related__row :deep(.resource-row__subtitle) {
    flex-wrap: wrap;
  }
}
</style>
