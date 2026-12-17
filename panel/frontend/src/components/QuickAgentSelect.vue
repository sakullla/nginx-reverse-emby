<template>
  <div class="quick-agent-select">
    <div v-if="!agents.length" class="quick-agent-select__empty">
      {{ t('agents.picker.empty') }}
    </div>
    <div v-else class="quick-agent-select__chips">
      <button
        type="button"
        class="quick-agent-select__chip"
        :class="{ 'quick-agent-select__chip--active': isAllSelected }"
        :title="t('agents.picker.allNodes')"
        :aria-pressed="isAllSelected"
        @click="selectAll"
      >
        <span class="quick-agent-select__chip-name">{{ t('agents.picker.allNodes') }}</span>
      </button>

      <button
        v-for="agent in visibleAgents"
        :key="agent.id"
        type="button"
        class="quick-agent-select__chip"
        :class="{ 'quick-agent-select__chip--active': !isAllSelected && agent.id === agentId }"
        :title="agent.name"
        :aria-pressed="!isAllSelected && agent.id === agentId"
        @click="select(agent)"
      >
        <span
          class="quick-agent-select__status-dot"
          :class="`quick-agent-select__status-dot--${getAgentStatus(agent)}`"
        />
        <span class="quick-agent-select__chip-name">{{ agent.name }}</span>
      </button>

      <div
        v-if="hiddenAgents.length"
        class="quick-agent-select__more"
        ref="moreRef"
      >
        <button
          ref="moreButtonRef"
          type="button"
          class="quick-agent-select__chip quick-agent-select__chip--more"
          aria-haspopup="listbox"
          :aria-expanded="moreOpen"
          @click="moreOpen = !moreOpen"
        >
          {{ t('agents.picker.moreCount', { count: hiddenAgents.length }) }}
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <polyline points="6 9 12 15 18 9"/>
          </svg>
        </button>
        <div
          v-if="moreOpen"
          class="quick-agent-select__dropdown"
          @keydown="handleDropdownKeydown"
        >
          <div class="quick-agent-select__dropdown-search">
            <input
              ref="searchInputRef"
              v-model="moreSearch"
              class="quick-agent-select__dropdown-input"
              :placeholder="t('agents.picker.searchPlaceholder')"
            />
          </div>
          <div
            class="quick-agent-select__dropdown-list"
            role="listbox"
            :aria-label="t('agents.picker.moreListAria')"
            :aria-activedescendant="activeDescendantId || undefined"
          >
            <button
              v-for="(agent, i) in filteredHiddenAgents"
              :id="`quick-agent-option-${i}`"
              :key="agent.id"
              type="button"
              class="quick-agent-select__dropdown-item"
              :class="{ active: !isAllSelected && agent.id === agentId, 'quick-agent-select__dropdown-item--highlight': activeIndex === i }"
              role="option"
              :aria-selected="!isAllSelected && agent.id === agentId"
              @click="select(agent)"
            >
              <span
                class="quick-agent-select__status-dot"
                :class="`quick-agent-select__status-dot--${getAgentStatus(agent)}`"
              />
              <span class="quick-agent-select__dropdown-name">{{ agent.name }}</span>
              <span v-if="isAgentNeedsUpgrade(agent)" class="quick-agent-select__upgrade-tag">{{ t('agents.picker.needsUpgradeShort') }}</span>
            </button>
            <div v-if="!filteredHiddenAgents.length" class="quick-agent-select__dropdown-empty" role="status">
              {{ t('agents.picker.noMatch') }}
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { useI18n } from '../i18n/index.js'
import { getAgentStatus } from '../utils/agentHelpers.js'
import { isAgentNeedsUpgrade } from './agent/agentUpgrade.js'
import { useAgent } from '../context/AgentContext.js'
import { ALL_AGENTS_FILTER, isAllAgentsFilter } from '../utils/agentFilter.js'

const props = defineProps({
  agentId: { type: String, default: null },
  agents: { type: Array, required: true }
})

const emit = defineEmits(['update:agentId'])

const { t } = useI18n()
const { recordAgentUsage } = useAgent()

const MAX_VISIBLE = 5
const RECENT_AGENTS_KEY = 'nre_recent_agent_ids'

const moreOpen = ref(false)
const moreSearch = ref('')
const moreRef = ref(null)
const moreButtonRef = ref(null)
const searchInputRef = ref(null)

const activeIndex = ref(-1)
watch([moreOpen, moreSearch], () => {
  activeIndex.value = -1
})

const activeDescendantId = computed(() =>
  activeIndex.value >= 0 && filteredHiddenAgents.value[activeIndex.value]
    ? `quick-agent-option-${activeIndex.value}`
    : ''
)

function closeMore() {
  moreOpen.value = false
  moreSearch.value = ''
  nextTick(() => moreButtonRef.value?.focus())
}

function handleDropdownKeydown(e) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const total = filteredHiddenAgents.value.length
    if (!total) return
    const delta = e.key === 'ArrowDown' ? 1 : -1
    let next = activeIndex.value + delta
    if (next < 0) next = total - 1
    if (next >= total) next = 0
    activeIndex.value = next
    nextTick(() => {
      document.getElementById(activeDescendantId.value)?.scrollIntoView({ block: 'nearest' })
    })
    return
  }
  if ((e.key === 'Enter' || e.key === ' ') && activeIndex.value >= 0 && e.target === searchInputRef.value) {
    e.preventDefault()
    const agent = filteredHiddenAgents.value[activeIndex.value]
    if (agent) select(agent)
    return
  }
  if (e.key === 'Escape') {
    e.preventDefault()
    closeMore()
  }
}

const isAllSelected = computed(() => isAllAgentsFilter(props.agentId))

function getRecentList() {
  try {
    const raw = localStorage.getItem(RECENT_AGENTS_KEY)
    const list = raw ? JSON.parse(raw) : []
    return Array.isArray(list) ? list : []
  } catch {
    return []
  }
}

const sortedAgents = computed(() => {
  const recent = getRecentList()
  const list = [...props.agents].sort((a, b) => a.name.localeCompare(b.name))

  const priorityIds = []
  const seen = new Set()

  if (props.agentId && !isAllAgentsFilter(props.agentId)) {
    priorityIds.push(props.agentId)
    seen.add(props.agentId)
  }
  for (const id of recent) {
    if (!seen.has(id) && !isAllAgentsFilter(id)) {
      priorityIds.push(id)
      seen.add(id)
    }
  }

  const priorityAgents = []
  const remainingAgents = []
  for (const agent of list) {
    if (seen.has(agent.id)) {
      priorityAgents.push(agent)
    } else {
      remainingAgents.push(agent)
    }
  }

  const priorityMap = new Map(priorityIds.map((id, idx) => [id, idx]))
  priorityAgents.sort((a, b) => priorityMap.get(a.id) - priorityMap.get(b.id))

  return [...priorityAgents, ...remainingAgents]
})

const visibleAgents = computed(() => sortedAgents.value.slice(0, MAX_VISIBLE))
const hiddenAgents = computed(() => sortedAgents.value.slice(MAX_VISIBLE))

const filteredHiddenAgents = computed(() => {
  const q = moreSearch.value.trim().toLowerCase()
  if (!q) return hiddenAgents.value
  return hiddenAgents.value.filter(a =>
    a.name.toLowerCase().includes(q)
  )
})

function select(agent) {
  recordAgentUsage?.(agent.id)
  emit('update:agentId', agent.id)
  moreOpen.value = false
  moreSearch.value = ''
}

function selectAll() {
  emit('update:agentId', ALL_AGENTS_FILTER)
  moreOpen.value = false
  moreSearch.value = ''
}

function handleClickOutside(e) {
  if (moreRef.value && !moreRef.value.contains(e.target)) {
    moreOpen.value = false
    moreSearch.value = ''
  }
}

onMounted(() => document.addEventListener('mousedown', handleClickOutside))
onUnmounted(() => document.removeEventListener('mousedown', handleClickOutside))
</script>

<style scoped>
.quick-agent-select {
  margin-bottom: var(--space-5);
}

.quick-agent-select__empty {
  font-size: var(--text-sm);
  color: var(--color-text-muted);
  padding: var(--space-2) 0;
}

.quick-agent-select__chips {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.quick-agent-select__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
  font-family: inherit;
  white-space: nowrap;
  max-width: 160px;
}

.quick-agent-select__chip:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-hover);
}

.quick-agent-select__chip--active {
  background: var(--color-primary);
  color: var(--color-text-inverse);
  border-color: var(--color-primary);
}

.quick-agent-select__chip--active:hover {
  background: var(--color-primary-hover);
  border-color: var(--color-primary-hover);
}

.quick-agent-select__chip--more {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  border-color: var(--color-border-default);
  padding-right: var(--space-2-5);
}

.quick-agent-select__chip--more:hover {
  background: var(--color-bg-hover);
}

.quick-agent-select__chip-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-agent-select__status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}

.quick-agent-select__status-dot--online { background: var(--color-success); }
.quick-agent-select__status-dot--offline { background: var(--color-text-muted); }
.quick-agent-select__status-dot--failed { background: var(--color-danger); }
.quick-agent-select__status-dot--pending { background: var(--color-warning); }

.quick-agent-select__more {
  position: relative;
}

.quick-agent-select__dropdown {
  position: absolute;
  top: calc(100% + var(--space-1-5));
  left: 0;
  width: 240px;
  background: var(--color-bg-surface-raised);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-xl);
  z-index: var(--z-dropdown);
  overflow: hidden;
}

.quick-agent-select__dropdown-search {
  padding: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
}

.quick-agent-select__dropdown-input {
  width: 100%;
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
}

.quick-agent-select__dropdown-input:focus {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.quick-agent-select__dropdown-list {
  max-height: 240px;
  overflow-y: auto;
  padding: var(--space-1);
  scrollbar-width: thin;
}

.quick-agent-select__dropdown-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  padding: var(--space-2) var(--space-2-5);
  border: none;
  background: transparent;
  border-radius: var(--radius-md);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default);
  font-family: inherit;
  text-align: left;
}

.quick-agent-select__dropdown-item:hover,
.quick-agent-select__dropdown-item--highlight {
  background: var(--color-bg-hover);
}

.quick-agent-select__dropdown-item.active {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.quick-agent-select__dropdown-name {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-agent-select__upgrade-tag {
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  color: var(--color-warning);
  background: var(--color-warning-50);
  padding: 1px 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
}

.quick-agent-select__dropdown-empty {
  padding: var(--space-4);
  text-align: center;
  font-size: var(--text-sm);
  color: var(--color-text-muted);
}

@media (max-width: 768px) {
  .quick-agent-select__chip {
    padding: var(--space-1-5) var(--space-2-5);
    font-size: var(--text-xs);
    max-width: 120px;
  }
}
</style>
