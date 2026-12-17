<template>
  <div class="agent-table-wrap">
    <table class="agent-table">
      <thead>
        <tr>
          <th v-if="selectable" class="agent-table__col-select">
            <input
              type="checkbox"
              class="agent-table__checkbox"
              :aria-label="t('agents.table.selectAll')"
              :checked="allSelected"
              :indeterminate.prop="indeterminate"
              :disabled="!agents.length"
              data-testid="agent-table-select-all"
              @change="$emit('select-all')"
            />
          </th>
          <th>{{ t('agents.table.colNode') }}</th>
          <th>{{ t('agents.table.colStatus') }}</th>
          <th>{{ t('agents.table.colMode') }}</th>
          <th>{{ t('agents.table.colServices') }}</th>
          <th>{{ t('agents.table.colLastSeen') }}</th>
          <th v-if="showActions">{{ t('agents.table.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="agent in agents"
          :key="agent.id"
          class="agent-table__row"
          :class="{
            'agent-table__row--clickable': clickable || selectable,
            'agent-table__row--selected': selectable && isSelected(agent)
          }"
          :tabindex="(clickable || selectable) ? 0 : null"
          :role="(clickable || selectable) ? 'button' : null"
          :aria-label="selectable ? t('agents.table.selectRowAria', { name: agent.name }) : t('agents.table.viewRowAria', { name: agent.name })"
          @click="handleRowClick(agent)"
          @keydown.enter="handleRowClick(agent)"
          @keydown.space.prevent="handleRowClick(agent)"
        >
          <td v-if="selectable" class="agent-table__cell-select" @click.stop @keydown.stop>
            <input
              type="checkbox"
              class="agent-table__checkbox"
              :aria-label="t('agents.table.selectRowAria', { name: agent.name })"
              :checked="isSelected(agent)"
              @change="$emit('select', agent)"
            />
          </td>
          <td>
            <div class="agent-cell">
              <span class="agent-cell__name">{{ agent.name }}</span>
              <span class="agent-cell__url">{{ getAgentEndpointLabel(agent) }}</span>
            </div>
          </td>
          <td>
            <div class="agent-table__status-cell">
              <AgentStatusBadge :agent="agent" />
              <StatusPill
                v-if="isAgentNeedsUpgrade(agent)"
                status="blocked"
                size="sm"
                data-testid="agent-table-needs-upgrade"
              />
            </div>
          </td>
          <td>
            <BaseBadge tone="primary" size="sm">{{ modeLabel(agent.mode) }}</BaseBadge>
          </td>
          <td>
            <div class="agent-table__services" data-testid="agent-table-services">
              <span class="agent-table__services-total">{{ getAgentTotalServiceCount(agent) }}</span>
              <span class="agent-table__services-split">
                {{ t('agents.table.webShort', { count: getAgentWebServiceCount(agent) }) }} ·
                {{ t('agents.table.portShort', { count: getAgentPortServiceCount(agent) }) }}
              </span>
            </div>
          </td>
          <td class="agent-table__time">{{ timeAgo(agent.last_seen_at) }}</td>
          <td v-if="showActions" @click.stop @keydown.stop>
            <div class="agent-table__actions">
              <button
                type="button"
                class="agent-table__action"
                :aria-label="t('agents.table.renameAria', { name: agent.name })"
                :title="t('agents.table.renameAction')"
                :disabled="selectable"
                @click="$emit('rename', agent)"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
                  <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
                </svg>
              </button>
              <button
                v-if="!agent.is_local"
                type="button"
                class="agent-table__action agent-table__action--delete"
                :aria-label="t('agents.table.deleteAria', { name: agent.name })"
                :title="t('agents.table.deleteAction')"
                :disabled="selectable"
                @click="$emit('delete', agent)"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <polyline points="3 6 5 6 21 6"/>
                  <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                </svg>
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>

    <!-- Narrow-screen form: stacked cards keep mode / service counts / upgrade status reachable. -->
    <div class="agent-cards">
      <div
        v-for="agent in agents"
        :key="agent.id"
        class="agent-cards__item"
        :class="{
          'agent-cards__item--clickable': clickable || selectable,
          'agent-cards__item--selected': selectable && isSelected(agent)
        }"
        :tabindex="(clickable || selectable) ? 0 : null"
        :role="(clickable || selectable) ? 'button' : null"
        :aria-label="selectable ? t('agents.table.selectRowAria', { name: agent.name }) : t('agents.table.viewRowAria', { name: agent.name })"
        @click="handleRowClick(agent)"
        @keydown.enter="handleRowClick(agent)"
        @keydown.space.prevent="handleRowClick(agent)"
      >
        <div class="agent-cards__top">
          <input
            v-if="selectable"
            type="checkbox"
            class="agent-table__checkbox"
            :aria-label="t('agents.table.selectRowAria', { name: agent.name })"
            :checked="isSelected(agent)"
            @click.stop
            @change="$emit('select', agent)"
          />
          <AgentStatusBadge :agent="agent" />
          <span class="agent-cards__name">{{ agent.name }}</span>
          <StatusPill
            v-if="isAgentNeedsUpgrade(agent)"
            status="blocked"
            size="sm"
            data-testid="agent-table-mobile-needs-upgrade"
          />
          <div v-if="showActions" class="agent-table__actions" @click.stop @keydown.stop>
            <button
              type="button"
              class="agent-table__action"
              :aria-label="t('agents.table.renameAria', { name: agent.name })"
              :title="t('agents.table.renameAction')"
              :disabled="selectable"
              @click="$emit('rename', agent)"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
                <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
              </svg>
            </button>
            <button
              v-if="!agent.is_local"
              type="button"
              class="agent-table__action agent-table__action--delete"
              :aria-label="t('agents.table.deleteAria', { name: agent.name })"
              :title="t('agents.table.deleteAction')"
              :disabled="selectable"
              @click="$emit('delete', agent)"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <polyline points="3 6 5 6 21 6"/>
                <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
              </svg>
            </button>
          </div>
        </div>
        <div class="agent-cards__url">{{ getAgentEndpointLabel(agent) }}</div>
        <div class="agent-cards__meta">
          <BaseBadge tone="primary" size="sm">{{ modeLabel(agent.mode) }}</BaseBadge>
          <span class="agent-cards__stat">{{ t('agents.table.webShort', { count: getAgentWebServiceCount(agent) }) }}</span>
          <span class="agent-cards__stat">{{ t('agents.table.portShort', { count: getAgentPortServiceCount(agent) }) }}</span>
          <span class="agent-cards__time">{{ timeAgo(agent.last_seen_at) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import AgentStatusBadge from './AgentStatusBadge.vue'
import BaseBadge from './base/BaseBadge.vue'
import StatusPill from './base/StatusPill.vue'
import { getAgentEndpointLabel, timeAgo } from '../utils/agentHelpers.js'
import {
  getAgentPortServiceCount,
  getAgentTotalServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade
} from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agents: { type: Array, default: () => [] },
  showActions: { type: Boolean, default: true },
  clickable: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false }
})

const emit = defineEmits(['click', 'rename', 'delete', 'select', 'select-all'])

const { t } = useI18n()

function modeLabel(mode) {
  if (mode === 'local') return t('agents.mode.local')
  if (mode === 'master') return t('agents.mode.master')
  return t('agents.mode.pull')
}

function isSelected(agent) {
  const key = String(agent?.id ?? '')
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  if (Array.isArray(props.selectedKeys)) return props.selectedKeys.includes(key)
  return false
}

function handleRowClick(agent) {
  if (props.selectable) {
    emit('select', agent)
    return
  }
  if (props.clickable) {
    emit('click', agent)
  }
}
</script>

<style scoped>
.agent-table-wrap {
  overflow-x: auto;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-xs);
}
.agent-table {
  width: 100%;
  border-collapse: collapse;
}
.agent-table th {
  text-align: left;
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  letter-spacing: 0.03em;
  color: var(--color-text-muted);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  white-space: nowrap;
}
.agent-table td {
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  vertical-align: middle;
}
.agent-table tr:last-child td {
  border-bottom: none;
}
.agent-table__row {
  transition: background-color var(--duration-fast) var(--ease-default);
}
.agent-table__col-select {
  width: 2.5rem;
}
.agent-table__checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--color-primary);
  cursor: pointer;
}
.agent-table__row--selected,
.agent-cards__item--selected {
  background: color-mix(in srgb, var(--color-primary) 7%, transparent);
}
.agent-table__row--clickable {
  cursor: pointer;
}
.agent-table__row--clickable:hover {
  background: var(--color-bg-hover);
}
.agent-table__row--clickable:focus-visible {
  outline: none;
  background: var(--color-bg-hover);
  box-shadow: inset 0 0 0 2px var(--color-primary);
}
.agent-cell__name {
  display: block;
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}
.agent-cell__url {
  display: block;
  margin-top: 0.125rem;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
}
.agent-table__status-cell {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}
.agent-table__services {
  display: flex;
  align-items: baseline;
  gap: var(--space-2);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.agent-table__services-total {
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}
.agent-table__services-split {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
.agent-table__time {
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.agent-table__actions {
  display: flex;
  gap: 0.25rem;
}
.agent-table__action {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-md);
  border: none;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
}
.agent-table__action::after {
  content: '';
  position: absolute;
  inset: -5px;
  border-radius: var(--radius-full);
}
.agent-table__action:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-text-primary);
}
.agent-table__action:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}
.agent-table__action--delete:hover {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.agent-cards {
  display: none;
}

@media (max-width: 640px) {
  .agent-table {
    display: none;
  }
  .agent-table-wrap {
    background: transparent;
    border: none;
    border-radius: 0;
    box-shadow: none;
    overflow: visible;
  }
  .agent-cards {
    display: flex;
    flex-direction: column;
    gap: var(--space-2-5);
  }
  .agent-cards__item {
    display: flex;
    flex-direction: column;
    gap: var(--space-1-5);
    padding: var(--space-3) var(--space-4);
    background: var(--color-bg-surface);
    border: 1px solid var(--color-border-default);
    border-radius: var(--radius-xl);
    box-shadow: var(--shadow-xs);
    transition: background-color var(--duration-fast) var(--ease-default),
      transform var(--duration-fast) var(--ease-default);
  }
  .agent-cards__item--clickable {
    cursor: pointer;
  }
  .agent-cards__item--clickable:active {
    background: var(--color-bg-hover);
    transform: scale(0.99);
  }
  .agent-cards__top {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  .agent-cards__name {
    flex: 1;
    min-width: 0;
    font-weight: var(--font-medium);
    color: var(--color-text-primary);
    font-size: var(--text-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .agent-cards__top .agent-table__actions {
    flex-shrink: 0;
  }
  .agent-cards__url {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    font-family: var(--font-mono);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .agent-cards__meta {
    display: flex;
    align-items: center;
    gap: var(--space-2-5);
    min-width: 0;
  }
  .agent-cards__stat {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .agent-cards__time {
    margin-left: auto;
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    white-space: nowrap;
  }
}
</style>
