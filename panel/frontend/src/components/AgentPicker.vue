<template>
  <div class="agent-picker" ref="pickerRef">
    <button
      ref="triggerRef"
      type="button"
      class="agent-picker__trigger"
      aria-haspopup="listbox"
      :aria-expanded="open"
      @click="open = !open"
    >
      <span class="agent-picker__trigger-text">{{ selectedLabel }}</span>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <polyline points="6 9 12 15 18 9"/>
      </svg>
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        ref="dropdownRef"
        class="agent-picker__dropdown"
        :style="dropdownStyle"
        @keydown="handleDropdownKeydown"
      >
        <!-- Search -->
        <div class="agent-picker__search">
          <input
            ref="searchInputRef"
            v-model="searchQuery"
            name="agent-picker-search"
            class="agent-picker__search-input"
            :placeholder="t('agents.picker.searchPlaceholder')"
            @click.stop
          />
        </div>

        <!-- Status Filters -->
        <div class="agent-picker__filters">
          <button
            v-for="opt in statusOptions"
            :key="opt.value"
            type="button"
            class="agent-picker__filter-btn"
            :class="{ active: statusFilter === opt.value }"
            :aria-pressed="statusFilter === opt.value"
            @click="statusFilter = opt.value"
          >
            {{ opt.label }}
          </button>
        </div>

        <!-- Agent List -->
        <div
          class="agent-picker__list"
          role="listbox"
          :aria-label="t('agents.picker.listAria')"
          :aria-activedescendant="activeDescendantId || undefined"
        >
          <button
            v-if="showAllOption"
            id="agent-picker-option-all"
            type="button"
            class="agent-picker__item agent-picker__item--all"
            :class="{ 'agent-picker__item--active': activeIndex === 0 }"
            role="option"
            :aria-selected="isAllOptionSelected"
            @click="selectAll()"
          >
            <span class="agent-picker__item-name">{{ resolvedAllLabel }}</span>
          </button>
          <button
            v-for="(agent, i) in displayedAgents"
            :id="`agent-picker-option-${i}`"
            :key="agent.id || agent.agent_id"
            type="button"
            class="agent-picker__item"
            :class="{ 'agent-picker__item--active': activeIndex === optionIndex(i) }"
            role="option"
            :aria-selected="isAgentSelected(agent)"
            @click="selectAgent(agent)"
          >
            <span v-if="agent.status != null || agent.desired_revision != null" class="agent-picker__dot" :class="`agent-picker__dot--${getAgentStatus(agent)}`"></span>
            <span class="agent-picker__item-name">{{ agent.name }}</span>
            <span v-if="isAgentNeedsUpgrade(agent)" class="agent-picker__upgrade-tag">{{ t('agents.picker.needsUpgradeShort') }}</span>
            <span v-if="agent.last_seen_at" class="agent-picker__item-time">{{ timeAgo(agent.last_seen_at) }}</span>
          </button>
          <div v-if="!displayedAgents.length" class="agent-picker__empty" role="status">{{ t('agents.picker.noMatch') }}</div>
        </div>

        <!-- Sort -->
        <div class="agent-picker__sort">
          <span>{{ t('agents.picker.sortLabel') }}</span>
          <button
            type="button"
            class="agent-picker__sort-btn"
            :class="{ active: sortBy === 'last_seen' }"
            :aria-pressed="sortBy === 'last_seen'"
            @click="sortBy = 'last_seen'"
          >
            {{ t('agents.picker.sortLastSeen') }}
          </button>
          <button
            type="button"
            class="agent-picker__sort-btn"
            :class="{ active: sortBy === 'name' }"
            :aria-pressed="sortBy === 'name'"
            @click="sortBy = 'name'"
          >
            {{ t('agents.picker.sortName') }}
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { useI18n } from '../i18n/index.js'
import { getAgentStatus, timeAgo } from '../utils/agentHelpers.js'
import { isAgentNeedsUpgrade } from './agent/agentUpgrade.js'

const props = defineProps({
  agents: { type: Array, default: () => [] },
  modelValue: { type: Object, default: null },
  modelId: { type: String, default: null },
  showAllOption: { type: Boolean, default: false },
  allLabel: { type: String, default: '' },
  allValue: { type: String, default: '' }
})

const emit = defineEmits(['select', 'update:modelValue', 'update:modelId'])

const { t } = useI18n()

const open = ref(false)
const searchQuery = ref('')
const statusFilter = ref('')
const sortBy = ref('last_seen')
const pickerRef = ref(null)
const triggerRef = ref(null)
const searchInputRef = ref(null)
const dropdownRef = ref(null)
const dropdownStyle = ref({})

const resolvedAllLabel = computed(() => props.allLabel || t('agents.picker.allNodes'))

const activeIndex = ref(-1)
watch([open, searchQuery, statusFilter], () => {
  activeIndex.value = -1
})

function optionIndex(agentIndex) {
  return props.showAllOption ? agentIndex + 1 : agentIndex
}

const activeDescendantId = computed(() => {
  if (activeIndex.value < 0) return ''
  if (activeIndex.value === 0 && props.showAllOption) return 'agent-picker-option-all'
  const agentIndex = activeIndex.value - (props.showAllOption ? 1 : 0)
  return displayedAgents.value[agentIndex] ? `agent-picker-option-${agentIndex}` : ''
})

const isAllOptionSelected = computed(() =>
  props.showAllOption && (props.modelId === props.allValue || props.modelId == null)
)

function isAgentSelected(agent) {
  if (props.modelId != null) return (agent.agent_id || agent.id) === props.modelId
  return !!props.modelValue && props.modelValue === agent
}

function chooseActiveOption() {
  if (activeIndex.value === 0 && props.showAllOption) {
    selectAll()
    return
  }
  const agentIndex = activeIndex.value - (props.showAllOption ? 1 : 0)
  const agent = displayedAgents.value[agentIndex]
  if (agent) selectAgent(agent)
}

function closeMenu() {
  open.value = false
  nextTick(() => triggerRef.value?.focus())
}

function handleDropdownKeydown(e) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    if (!displayedAgents.value.length && !props.showAllOption) return
    const total = displayedAgents.value.length + (props.showAllOption ? 1 : 0)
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
    chooseActiveOption()
    return
  }
  if (e.key === 'Escape') {
    e.preventDefault()
    closeMenu()
  }
}

const statusOptions = computed(() => [
  { value: '', label: t('agents.filter.all') },
  { value: 'online', label: t('agents.status.online') },
  { value: 'offline', label: t('agents.status.offline') }
])

const selectedLabel = computed(() => {
  if (props.showAllOption && (props.modelId === props.allValue || props.modelId == null)) {
    return resolvedAllLabel.value
  }
  if (props.modelId != null) {
    const found = props.agents.find(a => a.agent_id === props.modelId || a.id === props.modelId)
    if (found) return found.name
    return props.modelId
  }
  return props.modelValue ? props.modelValue.name : t('agents.picker.selectNode')
})

const displayedAgents = computed(() => {
  let result = [...(props.agents || [])]

  if (statusFilter.value) {
    result = result.filter(a => getAgentStatus(a) === statusFilter.value)
  }

  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    result = result.filter(a =>
      String(a.name || '').toLowerCase().includes(q) ||
      String(a.agent_url || '').toLowerCase().includes(q) ||
      String(a.ddns_domain || '').toLowerCase().includes(q) ||
      String(a.last_seen_ip || '').toLowerCase().includes(q)
    )
  }

  result.sort((a, b) => {
    if (sortBy.value === 'name') {
      return String(a.name || '').localeCompare(String(b.name || ''))
    }
    return new Date(b.last_seen_at || 0) - new Date(a.last_seen_at || 0)
  })

  return result
})

function updateDropdownPosition() {
  if (!open.value || !triggerRef.value) return
  const rect = triggerRef.value.getBoundingClientRect()
  const viewportWidth = window.innerWidth
  const viewportHeight = window.innerHeight

  if (viewportWidth <= 640) {
    const margin = 12
    const bottomNavHeight = 64
    const safeBottom = viewportHeight - bottomNavHeight - 8
    const estimatedHeight = Math.min(viewportHeight * 0.6, 360)

    let top = rect.bottom + 6
    if (top + estimatedHeight > safeBottom) {
      const above = rect.top - estimatedHeight - 6
      top = above >= 8 ? above : Math.max(8, safeBottom - estimatedHeight)
    }

    dropdownStyle.value = {
      position: 'fixed',
      top: `${top}px`,
      left: `${margin}px`,
      right: `${margin}px`,
      zIndex: 9999
    }
    return
  }

  const dropdownWidth = Math.max(rect.width, 240)

  let left = rect.left
  let top = rect.bottom + 6

  if (left + dropdownWidth > viewportWidth - 8) {
    left = viewportWidth - dropdownWidth - 8
  }

  const estimatedHeight = Math.min(320, viewportHeight * 0.6)
  if (top + estimatedHeight > viewportHeight - 8) {
    top = rect.top - estimatedHeight - 6
  }

  dropdownStyle.value = {
    position: 'fixed',
    top: `${top}px`,
    left: `${left}px`,
    width: `${dropdownWidth}px`,
    zIndex: 9999
  }
}

watch(open, (val) => {
  if (val) {
    nextTick(() => updateDropdownPosition())
  }
})

function handleResize() {
  if (open.value) {
    updateDropdownPosition()
  }
}

function selectAgent(agent) {
  emit('update:modelValue', agent)
  if (props.modelId != null) {
    emit('update:modelId', agent.agent_id || agent.id)
  }
  emit('select', agent)
  open.value = false
  searchQuery.value = ''
  statusFilter.value = ''
}

function selectAll() {
  if (props.modelId != null) {
    emit('update:modelId', props.allValue)
  }
  emit('select', null)
  open.value = false
  searchQuery.value = ''
  statusFilter.value = ''
}

function handleClickOutside(e) {
  if (
    pickerRef.value && !pickerRef.value.contains(e.target) &&
    dropdownRef.value && !dropdownRef.value.contains(e.target)
  ) {
    open.value = false
  }
}

onMounted(() => {
  document.addEventListener('mousedown', handleClickOutside)
  window.addEventListener('resize', handleResize)
})
onUnmounted(() => {
  document.removeEventListener('mousedown', handleClickOutside)
  window.removeEventListener('resize', handleResize)
})
</script>

<style scoped>
.agent-picker {
  position: relative;
  display: inline-block;
}
.agent-picker__trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  cursor: pointer;
  font-family: inherit;
  min-width: 200px;
}
.agent-picker__trigger:hover {
  border-color: var(--color-primary);
}
.agent-picker__dropdown {
  background: var(--color-bg-surface-raised);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-xl);
  overflow: hidden;
}
.agent-picker__search {
  padding: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
}
.agent-picker__search-input {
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
.agent-picker__filters {
  display: flex;
  gap: var(--space-1);
  padding: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
  overflow-x: auto;
}
.agent-picker__filter-btn {
  padding: var(--space-1) var(--space-2-5);
  border: none;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  cursor: pointer;
  white-space: nowrap;
  font-family: inherit;
}
.agent-picker__filter-btn.active {
  background: var(--color-primary);
  color: var(--color-text-inverse);
}
.agent-picker__list {
  max-height: 240px;
  overflow-y: auto;
  padding: var(--space-1);
  scrollbar-width: thin;
}
.agent-picker__item {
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
.agent-picker__item:hover,
.agent-picker__item--active {
  background: var(--color-bg-hover);
}
.agent-picker__item--all {
  font-weight: var(--font-medium);
  border-bottom: 1px solid var(--color-border-subtle);
  border-radius: 0;
  margin: 0 var(--space-1);
  padding-left: var(--space-1-5);
  width: calc(100% - var(--space-2));
}
.agent-picker__dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}
.agent-picker__dot--online { background: var(--color-success); }
.agent-picker__dot--offline { background: var(--color-text-muted); }
.agent-picker__dot--failed { background: var(--color-danger); }
.agent-picker__dot--pending { background: var(--color-warning); }
.agent-picker__item-name {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-picker__upgrade-tag {
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  color: var(--color-warning);
  background: var(--color-warning-50);
  padding: 1px 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
}
.agent-picker__item-time {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}
.agent-picker__empty {
  padding: var(--space-4);
  text-align: center;
  font-size: var(--text-sm);
  color: var(--color-text-muted);
}
.agent-picker__sort {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.agent-picker__sort-btn {
  padding: var(--space-0-5) var(--space-1-5);
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  cursor: pointer;
  font-family: inherit;
}
.agent-picker__sort-btn.active {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

@media (max-width: 640px) {
  .agent-picker__trigger {
    min-width: 140px;
    padding: var(--space-1-5) var(--space-2-5);
    font-size: var(--text-sm);
  }
  .agent-picker__dropdown {
    width: auto;
    min-width: auto;
    max-height: 70vh;
    max-height: 70dvh;
    display: flex;
    flex-direction: column;
  }
  .agent-picker__list {
    flex: 1;
    max-height: none;
  }
}
</style>
