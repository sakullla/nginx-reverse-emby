<template>
  <div class="rule-table">
    <table class="rules-table" :class="{ 'rules-table--selectable': selectable }">
      <thead>
        <tr>
          <th v-if="selectable" class="rules-table__col-select">
            <input
              type="checkbox"
              class="rules-table__checkbox"
              :aria-label="t('infra.common.selectAllPage')"
              :checked="allSelected"
              :indeterminate.prop="indeterminate"
              :disabled="!listeners.length"
              data-testid="relay-table-select-all"
              @change="$emit('select-all')"
            />
          </th>
          <th class="rules-table__col-toggle"></th>
          <th class="rules-table__col-status">{{ t('infra.relay.colStatus') }}</th>
          <th>{{ t('infra.relay.colName') }}</th>
          <th>{{ t('infra.relay.colEndpoint') }}</th>
          <th>{{ t('infra.relay.colServices') }}</th>
          <th>{{ t('infra.relay.colTransport') }}</th>
          <th>{{ t('infra.relay.colTls') }}</th>
          <th v-if="showAgentColumn">{{ t('infra.relay.colNode') }}</th>
          <th>{{ t('infra.relay.colTags') }}</th>
          <th class="rules-table__col-actions">{{ t('infra.relay.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="listener in listeners"
          :key="itemKey(listener)"
          class="rules-table__row"
          :class="{
            'rules-table__row--disabled': !listener.enabled,
            'rules-table__row--selected': selectable && isSelected(listener)
          }"
          @click="onRowClick(listener)"
        >
          <td v-if="selectable" class="rules-table__cell-select" @click.stop>
            <input
              type="checkbox"
              class="rules-table__checkbox"
              :aria-label="t('infra.relay.selectListenerAria', { id: listener.id })"
              :checked="isSelected(listener)"
              @change="$emit('select', listener)"
            />
          </td>
          <td @click.stop>
            <button
              type="button"
              class="toggle"
              :class="{ 'toggle--on': listener.enabled }"
              :aria-label="listener.enabled ? t('infra.relay.toggleDisableAria') : t('infra.relay.toggleEnableAria')"
              :title="listener.enabled ? t('infra.common.disabled') : t('infra.common.enabled')"
              :disabled="selectable"
              @click="$emit('toggle', listener)"
            >
              <span class="toggle__knob"></span>
            </button>
          </td>
          <td>
            <BaseBadge :tone="listener.enabled ? 'success' : 'neutral'" dot>
              {{ listener.enabled ? t('infra.common.active') : t('infra.common.inactive') }}
            </BaseBadge>
          </td>
          <td>
            <div class="rules-table__url-cell">
              <span class="rules-table__id">#{{ listener.id }}</span>
              <span class="rules-table__url" :title="listener.name || `#${listener.id}`">
                {{ listener.name || `#${listener.id}` }}
              </span>
              <RouterLink
                v-if="linksFor(listener).managedBy"
                :to="`/services/${linksFor(listener).managedBy.id}`"
                class="relay-table__managed"
                data-testid="relay-table-managed-badge"
                @click.stop
              >
                {{ t('infra.relay.managedByBadge', { name: managedName(linksFor(listener).managedBy) }) }}
              </RouterLink>
            </div>
          </td>
          <td>
            <span class="rules-table__url rules-table__url--backend" :title="formatPublicEndpoint(listener)">
              {{ formatPublicEndpoint(listener) }}
            </span>
          </td>
          <td @click.stop>
            <ServiceRefLinks
              v-if="linksFor(listener).referencedBy.length"
              :services="linksFor(listener).referencedBy"
              :max-visible="2"
              compact
            />
            <span v-else class="rules-table__empty-cell">—</span>
          </td>
          <td>
            <BaseBadge shape="square" mono :tone="listener.transport_mode === 'quic' ? 'primary' : 'warning'">
              {{ listener.transport_mode === 'quic' ? 'QUIC' : 'TLS/TCP' }}
            </BaseBadge>
          </td>
          <td class="rules-table__mono">{{ tlsLabel(listener) }}</td>
          <td v-if="showAgentColumn">
            <AgentBadge :item="listener" :agent="agent" />
          </td>
          <td>
            <div class="rules-table__tags">
              <span v-for="tag in (listener.tags || [])" :key="tag" class="tag">{{ tag }}</span>
              <span v-if="!(listener.tags || []).length" class="rules-table__empty-cell">—</span>
            </div>
          </td>
          <td @click.stop>
            <div class="rules-table__actions">
              <button type="button" class="btn-icon" :title="t('infra.common.edit')" :disabled="selectable" @click="$emit('edit', listener)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
                  <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
                </svg>
              </button>
              <button type="button" class="btn-icon btn-icon--danger" :title="t('infra.common.delete')" :disabled="selectable" @click="$emit('delete', listener)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <polyline points="3 6 5 6 21 6"/>
                  <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>
                </svg>
              </button>
            </div>
          </td>
        </tr>
        <tr v-if="!listeners.length" class="empty-state-row">
          <td :colspan="emptyColspan" class="empty-state">{{ t('infra.common.noData') }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseBadge from '../base/BaseBadge.vue'
import AgentBadge from '../common/AgentBadge.vue'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import { formatServiceDisplayName, resolveListenerServiceLinks } from './serviceReferences.js'

const props = defineProps({
  listeners: { type: Array, default: () => [] },
  agent: { type: Object, default: null },
  serviceLinksByListener: { type: Object, default: () => ({}) },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})
const emit = defineEmits(['toggle', 'edit', 'delete', 'select', 'select-all'])
const { t } = useI18n()

const showAgentColumn = computed(() => !props.agent)
const emptyColspan = computed(() => (showAgentColumn.value ? 10 : 9) + (props.selectable ? 1 : 0))

function itemKey(listener) {
  return `${listener?.agent_id ?? ''}:${listener?.id ?? ''}`
}

function isSelected(listener) {
  const key = itemKey(listener)
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  if (Array.isArray(props.selectedKeys)) return props.selectedKeys.includes(key)
  return false
}

function onRowClick(listener) {
  if (props.selectable) {
    emit('select', listener)
  }
}

function linksFor(listener) {
  const fromProp = props.serviceLinksByListener?.[listener?.id]
  return fromProp || resolveListenerServiceLinks(listener)
}

function managedName(owner) {
  return formatServiceDisplayName(owner, t)
}

function tlsLabel(l) {
  if (l.tls_mode === 'pin_and_ca') return 'Pin + CA'
  if (l.tls_mode === 'pin_only') return t('infra.relay.trustPinOnlyLabel')
  if (l.tls_mode === 'ca_only') return t('infra.relay.trustCaOnlyLabel')
  return '—'
}

function formatPublicEndpoint(l) {
  const host = String(l.public_host || '').trim() || (Array.isArray(l.bind_hosts) ? l.bind_hosts[0] : '') || '-'
  const port = l.public_port || l.listen_port || '-'
  return `${host}:${port}`
}
</script>

<style scoped>
.rule-table {
  overflow-x: auto;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-panel, var(--color-bg-surface));
  box-shadow: var(--shadow-xs);
}

.rules-table {
  width: 100%;
  border-collapse: collapse;
  min-width: 860px;
}

.rules-table th {
  text-align: left;
  padding: 0.7rem 1rem;
  font-size: 0.6875rem;
  font-weight: 650;
  letter-spacing: 0.04em;
  color: var(--color-text-muted);
  border-bottom: 1px solid var(--color-border-subtle);
  white-space: nowrap;
}

.rules-table__col-select { width: 2.5rem; }
.rules-table__col-toggle { width: 3rem; }
.rules-table__col-status { width: 6.5rem; }
.rules-table__col-actions { width: 5.25rem; }

.rules-table__checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.rules-table__row--selected {
  background: color-mix(in srgb, var(--color-primary) 7%, transparent);
}

.rules-table__row {
  border-bottom: 1px solid var(--color-border-subtle);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.rules-table__row:last-child {
  border-bottom: none;
}

.rules-table__row:hover {
  background: var(--color-bg-hover);
}

.rules-table__row--disabled {
  opacity: 0.62;
}

.rules-table td {
  padding: 0.75rem 1rem;
  vertical-align: middle;
}

.rules-table__url-cell {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
  max-width: 18rem;
}

.rules-table__id {
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: 650;
  line-height: 1.2;
}

.rules-table__url {
  display: block;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--color-text-primary);
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rules-table__url--backend {
  max-width: 16rem;
  color: var(--color-text-secondary);
}

.relay-table__managed {
  display: inline-flex;
  align-items: center;
  width: fit-content;
  max-width: 100%;
  padding: 0.1rem 0.42rem;
  border-radius: var(--radius-sm);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 0.6875rem;
  font-weight: 600;
  text-decoration: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.relay-table__managed:hover {
  text-decoration: underline;
}

.rules-table__mono {
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.rules-table__tags {
  display: flex;
  gap: 0.25rem;
  flex-wrap: wrap;
  max-width: 12rem;
}

.rules-table__empty-cell {
  color: var(--color-text-muted);
  font-size: 0.8125rem;
}

.rules-table__actions {
  display: flex;
  gap: 0.2rem;
}

.rules-table__actions .btn-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-sm);
  border: none;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
}

.rules-table__actions .btn-icon:hover {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

.rules-table__actions .btn-icon--danger:hover {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.toggle {
  width: 36px;
  height: 20px;
  border-radius: var(--radius-full);
  border: none;
  background: var(--color-bg-subtle);
  cursor: pointer;
  position: relative;
  transition: background var(--duration-normal) var(--ease-default);
  padding: 0;
}

.toggle--on { background: var(--color-primary); }

.toggle__knob {
  position: absolute;
  top: var(--space-0-5);
  left: var(--space-0-5);
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: var(--color-text-inverse);
  transition: transform var(--duration-normal) var(--ease-default);
  box-shadow: var(--shadow-xs);
}

.toggle--on .toggle__knob { transform: translateX(16px); }

.tag {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  font-size: var(--text-2xs);
  padding: 0 var(--space-1-5);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  border-radius: var(--radius-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  box-sizing: border-box;
}

tbody tr.empty-state-row:hover { background: transparent; }

.empty-state {
  text-align: center;
  padding: 2rem 1rem;
  color: var(--color-text-tertiary);
  font-size: 0.875rem;
}
</style>
