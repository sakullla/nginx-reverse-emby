<template>
  <ResourceList class="relay-list" :aria-label="t('infra.relay.listAria')" data-testid="relay-list">
    <template v-if="selectable" #header>
      <label class="relay-list__select-all">
        <input
          type="checkbox"
          class="relay-list__checkbox"
          :aria-label="t('infra.common.selectAllPage')"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="!listeners.length"
          data-testid="relay-table-select-all"
          @change="$emit('select-all')"
        />
        <span>{{ t('infra.common.selectAllPage') }}</span>
      </label>
    </template>

    <ResourceRow
      v-for="listener in listeners"
      :key="itemKey(listener)"
      :title="listener.name || `#${listener.id}`"
      :selectable="selectable"
      :selected="selectable && isSelected(listener)"
      :select-label="t('infra.relay.selectListenerAria', { id: listener.id })"
      :muted="!listener.enabled"
      clickable
      data-testid="relay-row"
      @update:selected="$emit('select', listener)"
      @open="onRowOpen(listener)"
    >
      <template #leading>
        <span class="i-ph-arrows-left-right relay-list__icon"></span>
      </template>

      <template #title>
        <span class="relay-list__title" :title="listener.name || `#${listener.id}`">{{ listener.name || `#${listener.id}` }}</span>
      </template>

      <template #badges>
        <BaseBadge shape="square" mono size="sm" :tone="listener.transport_mode === 'quic' ? 'primary' : 'neutral'">
          {{ listener.transport_mode === 'quic' ? 'QUIC' : 'TLS/TCP' }}
        </BaseBadge>
        <RouterLink
          v-if="linksFor(listener).managedBy"
          :to="`/services/${linksFor(listener).managedBy.id}`"
          class="relay-list__managed"
          :title="t('infra.relay.managedByTitle', { name: managedName(linksFor(listener).managedBy) })"
          data-testid="relay-table-managed-badge"
          @click.stop
        >
          <span class="i-ph-sparkle" aria-hidden="true"></span>
          <span class="relay-list__managed-text">{{ t('infra.relay.managedByBadge', { name: managedName(linksFor(listener).managedBy) }) }}</span>
        </RouterLink>
        <BaseBadge
          v-if="listener.allow_self_signed"
          tone="warning"
          size="sm"
          :title="t('infra.relay.selfSignedTitle')"
        >{{ t('infra.relay.selfSignedLabel') }}</BaseBadge>
        <BaseBadge
          v-for="tag in (listener.tags || []).slice(0, 2)"
          :key="tag"
          tone="neutral"
          subtone="secondary"
          size="sm"
        >{{ tag }}</BaseBadge>
        <span
          v-if="(listener.tags || []).length > 2"
          class="relay-list__more"
          :title="listener.tags.slice(2).join(', ')"
        >+{{ listener.tags.length - 2 }}</span>
      </template>

      <template #subtitle>
        <span class="relay-list__sub">
          <span class="relay-list__id">#{{ listener.id }}</span>
          <span class="relay-list__endpoint relay-list__wide-only" :title="formatPublicEndpoint(listener)">{{ formatPublicEndpoint(listener) }}</span>
          <span class="relay-list__wide-only">{{ tlsLabel(listener) }}</span>
          <span v-if="showAgentColumn" class="relay-list__agent"><AgentBadge :item="listener" :agent="agent" /></span>
        </span>
      </template>

      <template #meta>
        <!-- Phone widths: the endpoint and trust mode get the full-width
             metadata line so the host and port are never clipped. -->
        <span class="relay-list__phone-endpoint" data-testid="relay-row-phone-endpoint">
          <span class="relay-list__endpoint">{{ formatPublicEndpoint(listener) }}</span>
          <span>{{ tlsLabel(listener) }}</span>
        </span>
        <div class="relay-list__services" @click.stop>
          <ServiceRefLinks
            v-if="linksFor(listener).referencedBy.length"
            :services="linksFor(listener).referencedBy"
            :max-visible="2"
            compact
          />
          <LazyServiceRefs v-else :relay-listener-id="listener.id" :max-visible="2" compact />
        </div>
      </template>

      <template #status>
        <StatusPill
          :status="listener.enabled ? 'active' : 'disabled'"
          :label="listener.enabled ? t('infra.common.active') : t('infra.common.inactive')"
          size="sm"
        />
      </template>

      <template #actions>
        <BaseSwitch
          size="sm"
          class="relay-list__switch"
          :model-value="Boolean(listener.enabled)"
          :aria-label="listener.enabled ? t('infra.relay.toggleDisableAria') : t('infra.relay.toggleEnableAria')"
          :disabled="selectable"
          data-testid="relay-row-toggle"
          @update:model-value="$emit('toggle', listener)"
        />
        <BaseActionMenu
          class="relay-list__menu"
          :items="menuItems"
          data-testid="relay-row-menu"
          @select="onMenuSelect(listener, $event)"
        />
        <BaseIconButton
          class="relay-list__wide-action"
          :title="t('infra.relay.actionTraffic')"
          :disabled="selectable"
          data-testid="relay-row-traffic"
          @click="$emit('traffic-click', listener)"
        >
          <span class="i-ph-chart-line-up" aria-hidden="true"></span>
        </BaseIconButton>
        <BaseIconButton
          class="relay-list__wide-action"
          :title="t('infra.common.edit')"
          :disabled="selectable"
          data-testid="relay-row-edit"
          @click="$emit('edit', listener)"
        >
          <span class="i-ph-pencil-simple" aria-hidden="true"></span>
        </BaseIconButton>
        <BaseIconButton
          class="relay-list__wide-action"
          tone="danger"
          :title="t('infra.common.delete')"
          :disabled="selectable"
          data-testid="relay-row-delete"
          @click="$emit('delete', listener)"
        >
          <span class="i-ph-trash" aria-hidden="true"></span>
        </BaseIconButton>
      </template>
    </ResourceRow>

    <li v-if="!listeners.length" class="relay-list__empty">{{ t('infra.common.noData') }}</li>
  </ResourceList>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseIconButton from '../base/BaseIconButton.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import StatusPill from '../base/StatusPill.vue'
import AgentBadge from '../common/AgentBadge.vue'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import LazyServiceRefs from '../certs/LazyServiceRefs.vue'
import { formatServiceDisplayName, resolveListenerServiceLinks } from './serviceReferences.js'

// Default compact Relay listener list: name, transport, public endpoint,
// trust mode, owner/referencing services, enable switch and row actions.
const props = defineProps({
  listeners: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  serviceLinksByListener: { type: Object, default: () => ({}) },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})
const emit = defineEmits(['toggle', 'edit', 'delete', 'select', 'select-all', 'traffic-click'])
const { t } = useI18n()

const showAgentColumn = computed(() => !props.agent)

function itemKey(listener) {
  return `${listener?.agent_id ?? ''}:${listener?.id ?? ''}`
}

function isSelected(listener) {
  const key = itemKey(listener)
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  if (Array.isArray(props.selectedKeys)) return props.selectedKeys.includes(key)
  return false
}

// Phone widths fold the row actions (except the switch) into one menu.
const menuItems = computed(() => (props.selectable ? [] : [
  { id: 'traffic', label: t('infra.relay.actionTraffic') },
  { id: 'edit', label: t('infra.common.edit') },
  { id: 'delete', label: t('infra.common.delete'), tone: 'danger' },
]))

function onMenuSelect(listener, item) {
  if (item?.id === 'traffic') emit('traffic-click', listener)
  else if (item?.id === 'edit') emit('edit', listener)
  else if (item?.id === 'delete') emit('delete', listener)
}

function onRowOpen(listener) {
  if (props.selectable) emit('select', listener)
  else emit('edit', listener)
}

function linksFor(listener) {
  const fromProp = props.serviceLinksByListener?.[listener?.id]
  return fromProp || resolveListenerServiceLinks(listener)
}

function managedName(owner) {
  return formatServiceDisplayName(owner, t)
}

function tlsLabel(l) {
  if (l.trust_mode_source === 'auto') return t('infra.relay.trustAutoLabel')
  if (l.tls_mode === 'pin_and_ca') return t('infra.relay.trustPinCaLabel')
  if (l.tls_mode === 'pin_only') return t('infra.relay.trustPinOnlyLabel')
  if (l.tls_mode === 'ca_only') return t('infra.relay.trustCaOnlyLabel')
  return t('infra.relay.trustCompatLabel')
}

function formatPublicEndpoint(l) {
  const host = String(l.public_host || '').trim() || (Array.isArray(l.bind_hosts) ? l.bind_hosts[0] : '') || '-'
  const port = l.public_port || l.listen_port || '-'
  return `${host}:${port}`
}
</script>

<style scoped>
.relay-list__select-all {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  cursor: pointer;
}

.relay-list__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.relay-list__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.relay-list__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.relay-list__managed {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 16rem;
  height: 1.375rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-pill);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  box-sizing: border-box;
}

.relay-list__managed:hover {
  background: var(--color-primary-100);
}

.relay-list__managed:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.relay-list__managed-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.relay-list__more {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.relay-list__sub {
  display: inline;
  min-width: 0;
}

.relay-list__sub > span + span::before {
  content: '·';
  margin: 0 var(--space-1-5);
  color: var(--color-text-tertiary);
}

.relay-list__id,
.relay-list__endpoint {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.relay-list__agent {
  display: inline-flex;
  align-items: center;
  vertical-align: middle;
}

.relay-list__phone-endpoint {
  display: none;
}

.relay-list__phone-endpoint > span + span::before {
  content: '·';
  margin: 0 var(--space-1-5);
  color: var(--color-text-tertiary);
}

.relay-list__services {
  display: flex;
  align-items: center;
  min-width: 0;
  max-width: 22rem;
}

.relay-list__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.relay-list__switch {
  margin-right: var(--space-1);
}

.relay-list .relay-list__menu {
  display: none;
}

.relay-list__empty {
  padding: var(--space-8) var(--space-4);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  text-align: center;
}

@media (max-width: 640px) {
  .relay-list :deep(.resource-row__badges) {
    flex: 1 1 100%;
  }

  .relay-list .relay-list__menu {
    display: inline-flex;
  }

  .relay-list .relay-list__wide-action {
    display: none;
  }

  .relay-list__services {
    max-width: 100%;
  }

  /* Phone widths: the endpoint, trust mode and node wrap instead of being
     clipped, and the endpoint starts its own line so the port stays visible. */
  .relay-list :deep(.resource-row__subtitle) {
    display: block;
    overflow: visible;
    -webkit-line-clamp: unset;
  }

  .relay-list__title {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .relay-list .relay-list__wide-only {
    display: none;
  }

  .relay-list .relay-list__phone-endpoint {
    display: block;
    flex: 1 0 100%;
    min-width: 0;
    overflow-wrap: anywhere;
  }
}
</style>
