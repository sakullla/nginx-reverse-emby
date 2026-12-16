<template>
  <div class="resource-list-filter-bar">
    <div
      class="resource-list-filter-bar__toolbar"
      :class="{
        'resource-list-filter-bar__toolbar--no-agent': !showAgentSelect,
        'resource-list-filter-bar__toolbar--compact-trailing': showAgentSelect && showSearch && $slots.trailing
      }"
    >
      <div v-if="showAgentSelect" class="resource-list-filter-bar__field resource-list-filter-bar__field--agent">
        <label v-if="showLabels" class="resource-list-filter-bar__label">节点</label>
        <AgentSearchSelect
          :model-value="agentId"
          :agents="agents"
          @update:model-value="onAgentUpdate"
        />
      </div>

      <div v-if="showSearch" class="resource-list-filter-bar__field resource-list-filter-bar__field--search">
        <label v-if="showLabels" class="resource-list-filter-bar__label">搜索</label>
        <div class="resource-list-filter-bar__search-shell">
          <svg
            class="resource-list-filter-bar__search-icon"
            width="14"
            height="14"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            aria-hidden="true"
          >
            <circle cx="11" cy="11" r="7" />
            <path d="M20 20l-3.5-3.5" />
          </svg>
          <input
            class="resource-list-filter-bar__input"
            type="search"
            :value="q"
            :placeholder="searchPlaceholder"
            aria-label="搜索资源"
            @input="onSearchInput"
            @keydown.esc.prevent="clearSearch"
          />
          <button
            v-if="hasSearchQuery"
            type="button"
            class="resource-list-filter-bar__clear"
            aria-label="清空搜索"
            title="清空搜索"
            @click="clearSearch"
          >
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" aria-hidden="true">
              <path d="M18 6L6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
      </div>

      <div
        v-if="hasPanelFields"
        class="resource-list-filter-bar__field resource-list-filter-bar__field--filter"
        ref="filterRootRef"
      >
        <button
          ref="filterTriggerRef"
          type="button"
          class="resource-list-filter-bar__filter-trigger"
          :class="{ 'resource-list-filter-bar__filter-trigger--active': activeFilterCount > 0 || panelOpen }"
          :aria-expanded="panelOpen ? 'true' : 'false'"
          aria-haspopup="dialog"
          @click="togglePanel"
        >
          <svg
            class="resource-list-filter-bar__filter-icon"
            width="14"
            height="14"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            aria-hidden="true"
          >
            <path d="M4 5h16l-6 7v5l-4 2v-7L4 5z" />
          </svg>
          <span>筛选</span>
          <span
            v-if="activeFilterCount > 0"
            class="resource-list-filter-bar__filter-badge"
          >{{ activeFilterCount }}</span>
        </button>

        <Teleport to="body">
          <Transition name="filter-panel">
            <div
              v-if="panelOpen"
              ref="filterPanelRef"
              class="resource-list-filter-bar__panel"
              role="dialog"
              aria-label="筛选条件"
              aria-modal="false"
              :style="panelStyle"
            >
              <div class="resource-list-filter-bar__panel-header">
                <div class="resource-list-filter-bar__panel-heading">
                  <span class="resource-list-filter-bar__panel-title">筛选条件</span>
                  <span
                    v-if="activeFilterCount > 0"
                    class="resource-list-filter-bar__panel-count"
                  >{{ locale === 'en-US' ? `${activeFilterCount} selected` : `已选 ${activeFilterCount} 项` }}</span>
                </div>
                <div class="resource-list-filter-bar__panel-actions">
                  <button
                    type="button"
                    class="resource-list-filter-bar__reset resource-list-filter-bar__reset--panel"
                    :disabled="activeFilterCount === 0"
                    @click="resetFilters"
                  >
                    重置
                  </button>
                  <button
                    type="button"
                    class="resource-list-filter-bar__panel-close"
                    aria-label="关闭筛选条件"
                    title="关闭"
                    @click="closePanel"
                  >
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" aria-hidden="true">
                      <path d="M18 6L6 18M6 6l12 12" />
                    </svg>
                  </button>
                </div>
              </div>

              <div class="resource-list-filter-bar__panel-body">
                <section
                  v-for="field in orderedPanelFields"
                  :key="field.key"
                  class="resource-list-filter-bar__panel-group"
                  :class="`resource-list-filter-bar__panel-group--${field.type}`"
                  :data-group="field.key"
                  role="group"
                  :aria-labelledby="groupTitleId(field)"
                >
                  <h3
                    :id="groupTitleId(field)"
                    class="resource-list-filter-bar__panel-group-title"
                  >{{ field.label || field.key }}</h3>
                  <div
                    class="resource-list-filter-bar__panel-field"
                    :class="`resource-list-filter-bar__panel-field--${field.type}`"
                    :data-field-key="field.key"
                  >
                    <div
                      v-if="field.type === 'chip'"
                      class="resource-list-filter-bar__segments"
                      role="group"
                      :aria-label="field.label || field.key"
                    >
                      <button
                        v-for="option in segmentOptions(field)"
                        :key="`${field.key}:${option.value}`"
                        type="button"
                        class="resource-list-filter-bar__segment"
                        :class="{ 'resource-list-filter-bar__segment--active': resolvedValue(field) === String(option.value) }"
                        :data-value="option.value"
                        :aria-pressed="resolvedValue(field) === String(option.value) ? 'true' : 'false'"
                        @click="onSegmentToggle(field, option.value)"
                      >
                        {{ option.label }}
                      </button>
                    </div>
                    <div
                      v-else-if="field.type === 'select'"
                      class="resource-list-filter-bar__multi-wrap resource-list-filter-bar__single-wrap"
                    >
                      <div
                        v-if="segmentOptions(field).length > SINGLE_SEARCH_THRESHOLD"
                        class="resource-list-filter-bar__multi-search-shell"
                      >
                        <svg
                          class="resource-list-filter-bar__multi-search-icon"
                          width="13"
                          height="13"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="2"
                          aria-hidden="true"
                        >
                          <circle cx="11" cy="11" r="7" />
                          <path d="M20 20l-3.5-3.5" />
                        </svg>
                        <input
                          class="resource-list-filter-bar__multi-search"
                          type="search"
                          :value="multiSearchOf(field.key)"
                          :placeholder="locale === 'en-US' ? `Search ${translateZhText(field.label || field.key)}` : `搜索${field.label || field.key}`"
                          :aria-label="locale === 'en-US' ? `Search ${translateZhText(field.label || field.key)}` : `搜索${field.label || field.key}`"
                          @input="onMultiSearchInput(field.key, $event.target.value)"
                        />
                      </div>
                      <div
                        class="resource-list-filter-bar__multi resource-list-filter-bar__single"
                        role="group"
                        :aria-label="field.label || field.key"
                      >
                        <button
                          v-for="option in singleCandidateOptions(field)"
                          :key="`${field.key}:${option.value}`"
                          type="button"
                          class="resource-list-filter-bar__chip resource-list-filter-bar__chip--panel"
                          :class="{ 'resource-list-filter-bar__chip--active': resolvedValue(field) === String(option.value) }"
                          :data-value="option.value"
                          :aria-pressed="resolvedValue(field) === String(option.value) ? 'true' : 'false'"
                          :title="option.label"
                          @click="onSegmentToggle(field, option.value)"
                        >
                          {{ option.label }}
                        </button>
                        <span
                          v-if="!segmentOptions(field).length"
                          class="resource-list-filter-bar__multi-empty"
                        >暂无可选项</span>
                        <span
                          v-else-if="!singleCandidateOptions(field).length"
                          class="resource-list-filter-bar__multi-empty"
                        >无匹配项</span>
                      </div>
                    </div>
                    <div
                      v-else-if="field.type === 'multi'"
                      class="resource-list-filter-bar__multi-wrap"
                    >
                      <div
                        v-if="selectedMultiOptions(field).length"
                        class="resource-list-filter-bar__multi-selected"
                        role="group"
                        :aria-label="locale === 'en-US' ? `Selected ${translateZhText(field.label || field.key)}` : `已选${field.label || field.key}`"
                      >
                        <button
                          v-for="option in selectedMultiOptions(field)"
                          :key="`${field.key}:selected:${option.value}`"
                          type="button"
                          class="resource-list-filter-bar__chip resource-list-filter-bar__chip--panel resource-list-filter-bar__chip--active"
                          :title="locale === 'en-US' ? `Remove ${translateZhText(option.label)}` : `移除 ${option.label}`"
                          @click="onMultiToggle(field, option.value)"
                        >
                          <span>{{ option.label }}</span>
                          <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
                            <path d="M18 6L6 18M6 6l12 12" />
                          </svg>
                        </button>
                      </div>
                      <div class="resource-list-filter-bar__multi-search-shell">
                        <svg
                          class="resource-list-filter-bar__multi-search-icon"
                          width="13"
                          height="13"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="2"
                          aria-hidden="true"
                        >
                          <circle cx="11" cy="11" r="7" />
                          <path d="M20 20l-3.5-3.5" />
                        </svg>
                        <input
                          class="resource-list-filter-bar__multi-search"
                          type="search"
                          :value="multiSearchOf(field.key)"
                          :placeholder="locale === 'en-US' ? `Search ${translateZhText(field.label || field.key)}` : `搜索${field.label || field.key}`"
                          :aria-label="locale === 'en-US' ? `Search ${translateZhText(field.label || field.key)}` : `搜索${field.label || field.key}`"
                          @input="onMultiSearchInput(field.key, $event.target.value)"
                        />
                      </div>
                      <div
                        class="resource-list-filter-bar__multi resource-list-filter-bar__multi-candidates"
                        role="group"
                        :aria-label="field.label || field.key"
                      >
                        <button
                          v-for="option in candidateMultiOptions(field)"
                          :key="`${field.key}:candidate:${option.value}`"
                          type="button"
                          class="resource-list-filter-bar__chip resource-list-filter-bar__chip--panel"
                          @click="onMultiToggle(field, option.value)"
                        >
                          {{ option.label }}
                        </button>
                        <span
                          v-if="!(field.options || []).length"
                          class="resource-list-filter-bar__multi-empty"
                        >暂无可选项</span>
                        <span
                          v-else-if="!candidateMultiOptions(field).length"
                          class="resource-list-filter-bar__multi-empty"
                        >无匹配标签</span>
                      </div>
                    </div>
                  </div>
                </section>
              </div>
            </div>
          </Transition>
        </Teleport>
      </div>

      <div v-if="$slots.trailing" class="resource-list-filter-bar__trailing">
        <slot name="trailing" />
      </div>
    </div>

    <div v-if="conditionTags.length" class="resource-list-filter-bar__conditions" aria-label="已选筛选条件">
      <button
        v-for="tag in conditionTags"
        :key="tag.key"
        type="button"
        class="resource-list-filter-bar__condition"
        :title="locale === 'en-US' ? `Remove filter: ${translateZhText(tag.label)}` : `移除筛选：${tag.label}`"
        @click="removeCondition(tag)"
      >
        <span class="resource-list-filter-bar__condition-label">{{ locale === 'en-US' ? `${translateZhText(tag.label)}: ${translateZhText(tag.text)}` : `${tag.label}: ${tag.text}` }}</span>
        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
          <path d="M18 6L6 18M6 6l12 12" />
        </svg>
      </button>
      <button
        type="button"
        class="resource-list-filter-bar__reset resource-list-filter-bar__reset--inline"
        @click="resetFilters"
      >
        重置全部
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import AgentSearchSelect from './AgentSearchSelect.vue'
import { locale } from '../../i18n/index.js'
import { translateZhText } from '../../i18n/domTranslator.js'

const props = defineProps({
  agentId: { type: String, default: '' },
  /** Hide the agent selector for lists that are not scoped by agent (e.g. the agents page). */
  showAgentSelect: { type: Boolean, default: true },
  agents: { type: Array, default: () => [] },
  /** agentId 等于该值时视为「全部节点」基线，不显示节点条件标签 */
  agentBaseline: { type: String, default: '' },
  q: { type: String, default: '' },
  showSearch: { type: Boolean, default: true },
  searchPlaceholder: { type: String, default: '搜索...' },
  showLabels: { type: Boolean, default: false },
  /**
   * Declarative filter fields, e.g.
   * [{ key: 'enabled', label: '启用状态', type: 'chip'|'select'|'multi',
   *    defaultValue: '', options: [{ value: '', label: '全部' }, ...] }]
   * - chip: single-select inside the filter panel (legacy type; no permanent chip row)
   * - select: single-select inside the filter panel
   * - multi: searchable multi-select chips inside the filter panel (value is an array)
   */
  filterFields: { type: Array, default: () => [] },
  /** Map of field.key -> current value (string for chip/select, array for multi) */
  filterValues: { type: Object, default: () => ({}) }
})

const emit = defineEmits([
  'update:agentId',
  'update:q',
  'update:filter',
  'change'
])

const panelOpen = ref(false)
const filterRootRef = ref(null)
const filterTriggerRef = ref(null)
const filterPanelRef = ref(null)
const panelStyle = ref({})
/** per multi-field option search query */
const multiSearch = reactive({})

const hasSearchQuery = computed(() => String(props.q || '').length > 0)

function baselineOf(field) {
  if (field.type === 'multi') return []
  return field.defaultValue ?? ''
}

function resolvedValue(field) {
  const current = props.filterValues?.[field.key]
  if (current === undefined || current === null) return baselineOf(field)
  if (field.type === 'multi') return Array.isArray(current) ? current : []
  return String(current)
}

function isActive(field) {
  const value = resolvedValue(field)
  if (field.type === 'multi') return value.length > 0
  return value !== String(baselineOf(field))
}

const panelFields = computed(() =>
  (props.filterFields || []).filter((field) =>
    field.type === 'select' || field.type === 'multi' || field.type === 'chip'
  )
)

const hasPanelFields = computed(() => panelFields.value.length > 0)

// Each field renders as its own titled group; single-value fields first, tags last.
const PANEL_TYPE_ORDER = ['chip', 'select', 'multi']

const orderedPanelFields = computed(() =>
  PANEL_TYPE_ORDER.flatMap((type) => panelFields.value.filter((field) => field.type === type))
)

const instanceId = Math.random().toString(36).slice(2, 8)

function groupTitleId(field) {
  return `rlfb-${instanceId}-${String(field.key).replace(/[^\w-]/g, '_')}`
}

function segmentOptions(field) {
  const baseline = String(baselineOf(field))
  return (field.options || []).filter((option) => String(option.value) !== baseline)
}

/** Single-value fields with more options than this get an inline search box. */
const SINGLE_SEARCH_THRESHOLD = 6

/**
 * Options for an inline single-select field: the baseline ("全部") is implied by
 * clearing the active choice. The active option stays visible while searching.
 */
function singleCandidateOptions(field) {
  const query = multiSearchOf(field.key).trim().toLowerCase()
  const active = resolvedValue(field)
  return segmentOptions(field).filter((option) => {
    if (!query || String(option.value) === active) return true
    return String(option.label ?? option.value).toLowerCase().includes(query)
  })
}

function multiSearchOf(fieldKey) {
  return multiSearch[fieldKey] ?? ''
}

function onMultiSearchInput(fieldKey, value) {
  multiSearch[fieldKey] = String(value ?? '')
}

function selectedMultiOptions(field) {
  const selected = resolvedValue(field)
  if (!selected.length) return []
  const byValue = new Map(
    (field.options || []).map((option) => [String(option.value), option])
  )
  return selected.map((value) => {
    const key = String(value)
    return byValue.get(key) || { value: key, label: key }
  })
}

function candidateMultiOptions(field) {
  const options = field.options || []
  const selected = new Set(resolvedValue(field).map((item) => String(item)))
  const query = multiSearchOf(field.key).trim().toLowerCase()
  return options.filter((option) => {
    if (selected.has(String(option.value))) return false
    if (!query) return true
    const label = String(option.label ?? option.value).toLowerCase()
    return label.includes(query)
  })
}

const activeFilterCount = computed(() =>
  (props.filterFields || []).reduce((count, field) => (isActive(field) ? count + 1 : count), 0)
)

function optionLabel(field, value) {
  const hit = (field.options || []).find((option) => String(option.value) === String(value))
  return hit ? hit.label : String(value)
}

const conditionTags = computed(() => {
  const tags = []
  if (props.showAgentSelect && props.agentId && String(props.agentId) !== String(props.agentBaseline)) {
    const agent = (props.agents || []).find((item) => String(item?.id) === String(props.agentId))
    tags.push({ kind: 'agent', key: '__agent__', label: '节点', text: agent?.name || String(props.agentId) })
  }
  for (const field of props.filterFields || []) {
    if (!isActive(field)) continue
    const value = resolvedValue(field)
    if (field.type === 'multi') {
      for (const item of value) {
        tags.push({
          kind: 'field',
          key: `${field.key}:${item}`,
          field,
          multiValue: String(item),
          label: field.label || field.key,
          text: optionLabel(field, item)
        })
      }
      continue
    }
    tags.push({
      kind: 'field',
      key: field.key,
      field,
      label: field.label || field.key,
      text: optionLabel(field, value)
    })
  }
  return tags
})

function emitFilter(key, value) {
  emit('update:filter', { key, value })
  emit('change', { type: 'filter', key, value })
}

function onAgentUpdate(value) {
  emit('update:agentId', value)
  emit('change', { type: 'agentId', value })
}

function onSearchInput(event) {
  const value = event?.target?.value ?? ''
  emit('update:q', value)
  emit('change', { type: 'q', value })
}

function clearSearch() {
  if (!hasSearchQuery.value) return
  emit('update:q', '')
  emit('change', { type: 'q', value: '' })
}

function onSegmentToggle(field, optionValue) {
  const next = resolvedValue(field) === String(optionValue)
    ? baselineOf(field)
    : String(optionValue)
  emitFilter(field.key, next)
}

function onMultiToggle(field, optionValue) {
  const current = resolvedValue(field)
  const exists = current.some((item) => String(item) === String(optionValue))
  const next = exists
    ? current.filter((item) => String(item) !== String(optionValue))
    : [...current, String(optionValue)]
  emitFilter(field.key, next)
}

function removeCondition(tag) {
  if (tag.kind === 'agent') {
    emit('update:agentId', props.agentBaseline)
    emit('change', { type: 'agentId', value: props.agentBaseline })
    return
  }
  if (tag.field?.type === 'multi' && tag.multiValue !== undefined) {
    onMultiToggle(tag.field, tag.multiValue)
    return
  }
  emitFilter(tag.field.key, baselineOf(tag.field))
}

function resetFilters() {
  for (const field of props.filterFields || []) {
    if (isActive(field)) emitFilter(field.key, baselineOf(field))
  }
}

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max)
}

function readSafeAreaBottom() {
  if (typeof window === 'undefined' || typeof getComputedStyle !== 'function') return 0
  try {
    const probe = document.createElement('div')
    probe.style.cssText = 'position:fixed;visibility:hidden;padding-bottom:env(safe-area-inset-bottom,0px)'
    document.body.appendChild(probe)
    const value = Number.parseFloat(getComputedStyle(probe).paddingBottom) || 0
    probe.remove()
    return value
  } catch {
    return 0
  }
}

/** Left edge of the main content column (0 when there is no layout shell, e.g. tests). */
function readContentLeft() {
  const content = filterTriggerRef.value?.closest?.('#main-content, main')
  if (!content) return 0
  const left = content.getBoundingClientRect().left
  return Number.isFinite(left) ? Math.max(0, left) : 0
}

/**
 * Prefer aligning the panel's right edge with the trigger; when that would cross the
 * content's left edge (trigger near the left of the toolbar) align to the trigger's left
 * edge instead. Always clamp into [minLeft, maxRight - width].
 */
function resolvePanelLeft(triggerRect, width, minLeft, maxRight) {
  const maxLeft = Math.max(minLeft, maxRight - width)
  const rightAligned = triggerRect.right - width
  if (rightAligned >= minLeft) {
    return { left: clamp(rightAligned, minLeft, maxLeft), alignStart: false }
  }
  return { left: clamp(triggerRect.left, minLeft, maxLeft), alignStart: true }
}

function updatePanelPosition() {
  if (!panelOpen.value || !filterTriggerRef.value) return

  const triggerRect = filterTriggerRef.value.getBoundingClientRect()
  const viewportWidth = window.innerWidth
  const viewportHeight = window.innerHeight
  // Match AppShell / BottomNav breakpoint: bottom nav shows below 1024px.
  const hasBottomNav = viewportWidth <= 1023
  const isCompact = viewportWidth <= 768
  const margin = isCompact ? 12 : 16
  const gap = 10
  const bottomNavHeight = hasBottomNav ? 64 + readSafeAreaBottom() : 0
  const bottomLimit = viewportHeight - margin - bottomNavHeight
  const topLimit = margin

  // Phone / narrow tablet: dock as a bottom sheet above the tab bar.
  if (isCompact) {
    const width = Math.max(0, viewportWidth - margin * 2)
    const maxHeight = Math.max(0, Math.min(viewportHeight * 0.72, bottomLimit - topLimit))

    panelStyle.value = {
      position: 'fixed',
      top: 'auto',
      bottom: `${Math.round(margin + bottomNavHeight)}px`,
      left: `${margin}px`,
      right: `${margin}px`,
      width: `${Math.round(width)}px`,
      maxHeight: `${Math.round(maxHeight)}px`,
      zIndex: 'var(--z-popover, 600)',
      transformOrigin: 'bottom center'
    }
    return
  }

  // Keep the panel inside the content area (right of the desktop sidebar) and the viewport.
  const minLeft = Math.max(margin, readContentLeft() + 8)
  const maxRight = viewportWidth - margin
  const width = Math.max(0, Math.min(38 * 16, maxRight - minLeft))
  const { left, alignStart } = resolvePanelLeft(triggerRect, width, minLeft, maxRight)

  const panelEl = filterPanelRef.value
  const availableHeight = Math.max(12 * 16, bottomLimit - topLimit)
  const measuredHeight = panelEl
    ? panelEl.getBoundingClientRect().height
    : Math.min(viewportHeight * 0.78, 38 * 16)
  const maxHeight = Math.min(viewportHeight * 0.78, 38 * 16, availableHeight)
  const height = Math.min(measuredHeight || maxHeight, maxHeight)

  const spaceBelow = bottomLimit - triggerRect.bottom - gap
  const spaceAbove = triggerRect.top - gap - topLimit
  const placeAbove = spaceBelow < Math.min(height, 20 * 16) && spaceAbove > spaceBelow

  let top
  if (placeAbove) {
    top = triggerRect.top - gap - height
  } else {
    top = triggerRect.bottom + gap
  }
  top = clamp(top, topLimit, Math.max(topLimit, bottomLimit - height))

  panelStyle.value = {
    position: 'fixed',
    top: `${Math.round(top)}px`,
    bottom: 'auto',
    left: `${Math.round(left)}px`,
    right: 'auto',
    width: `${Math.round(width)}px`,
    maxHeight: `${Math.round(maxHeight)}px`,
    zIndex: 'var(--z-popover, 600)',
    transformOrigin: alignStart ? 'top left' : 'top right'
  }
}

async function openPanel() {
  panelOpen.value = true
  await nextTick()
  updatePanelPosition()
  // Re-measure after paint so max-height / content size are accurate.
  requestAnimationFrame(() => updatePanelPosition())
}

function togglePanel() {
  if (panelOpen.value) {
    closePanel()
    return
  }
  openPanel()
}

function closePanel() {
  panelOpen.value = false
  panelStyle.value = {}
  for (const key of Object.keys(multiSearch)) {
    multiSearch[key] = ''
  }
}

function handleClickOutside(event) {
  if (!panelOpen.value) return
  const target = event.target
  const inTrigger = filterRootRef.value && filterRootRef.value.contains(target)
  const inPanel = filterPanelRef.value && filterPanelRef.value.contains(target)
  if (!inTrigger && !inPanel) {
    closePanel()
  }
}

function handleEscape(event) {
  if (event.key === 'Escape' && panelOpen.value) {
    closePanel()
  }
}

function handleViewportChange() {
  if (panelOpen.value) updatePanelPosition()
}

watch(panelOpen, (open) => {
  if (open) nextTick(() => updatePanelPosition())
})

onMounted(() => {
  document.addEventListener('mousedown', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
  window.addEventListener('resize', handleViewportChange)
  window.addEventListener('scroll', handleViewportChange, true)
})

onUnmounted(() => {
  document.removeEventListener('mousedown', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
  window.removeEventListener('resize', handleViewportChange)
  window.removeEventListener('scroll', handleViewportChange, true)
})
</script>

<style scoped>
.resource-list-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2) var(--space-2-5);
  margin-bottom: var(--space-4);
}

.resource-list-filter-bar__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  flex: 1 1 100%;
  min-width: 0;
}

.resource-list-filter-bar__field {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.resource-list-filter-bar__field--agent {
  width: 11.5rem;
  flex: 0 0 11.5rem;
}

.resource-list-filter-bar__field--agent :deep(.agent-search-select) {
  min-width: 0;
  width: 100%;
}

.resource-list-filter-bar__field--search {
  flex: 0 1 16rem;
  max-width: 18rem;
  min-width: 11rem;
}

.resource-list-filter-bar__field--filter {
  position: relative;
  flex: 0 0 auto;
}

.resource-list-filter-bar__label {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

/* Row-end slot (sort, view toggle) pushed to the right edge of the toolbar. */
.resource-list-filter-bar__trailing {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-left: auto;
  min-width: 0;
}

.resource-list-filter-bar__search-shell {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 34px;
  padding: 0 var(--space-2) 0 var(--space-3);
  border-radius: var(--radius-lg);
  border: var(--border-width-thick) solid var(--color-border-default);
  background: var(--color-bg-surface);
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__search-shell:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.resource-list-filter-bar__search-icon {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.resource-list-filter-bar__input {
  width: 100%;
  min-width: 0;
  border: none;
  background: transparent;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-family: inherit;
  outline: none;
  padding: var(--space-1-5) 0;
}

.resource-list-filter-bar__input::-webkit-search-cancel-button {
  appearance: none;
}

.resource-list-filter-bar__clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.35rem;
  height: 1.35rem;
  margin: 0;
  padding: 0;
  border: none;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__clear:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.resource-list-filter-bar__clear:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.resource-list-filter-bar__filter-trigger {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 34px;
  padding: var(--space-1-5) var(--space-3);
  border-radius: var(--radius-lg);
  border: var(--border-width-thick) solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-family: inherit;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__filter-trigger:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-hover);
}

.resource-list-filter-bar__filter-trigger:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.resource-list-filter-bar__filter-trigger--active {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.resource-list-filter-bar__filter-icon {
  flex-shrink: 0;
}

.resource-list-filter-bar__filter-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.1rem;
  height: 1.1rem;
  padding: 0 var(--space-1);
  border-radius: var(--radius-full);
  background: var(--color-primary);
  color: var(--color-text-inverse);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  line-height: 1;
}

.resource-list-filter-bar__panel {
  /* Position is set inline (fixed + viewport-clamped) so parent overflow cannot clip it. */
  z-index: var(--z-popover);
  box-sizing: border-box;
  padding: 0;
  background: var(--color-bg-surface-raised);
  border: var(--border-width-thin) solid color-mix(in srgb, var(--color-border-default) 88%, var(--color-primary) 12%);
  border-radius: var(--radius-2xl);
  box-shadow:
    0 0 0 1px color-mix(in srgb, var(--color-bg-surface-raised) 70%, transparent),
    var(--shadow-2xl);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

@media (max-width: 768px) {
  .resource-list-filter-bar__panel {
    border-radius: var(--radius-3xl);
    box-shadow:
      0 0 0 1px color-mix(in srgb, var(--color-bg-surface-raised) 70%, transparent),
      var(--shadow-2xl);
  }

  .resource-list-filter-bar__multi {
    max-height: 9.5rem;
  }
}

.filter-panel-enter-active,
.filter-panel-leave-active {
  transition:
    opacity var(--duration-normal, 180ms) var(--ease-default, ease),
    transform var(--duration-normal, 180ms) var(--ease-default, ease);
}

.filter-panel-enter-from,
.filter-panel-leave-to {
  opacity: 0;
  transform: translateY(-6px) scale(0.98);
}

.resource-list-filter-bar__panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-shrink: 0;
  padding: var(--space-3) var(--space-4);
  border-bottom: var(--border-width-thin) solid var(--color-border-default);
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--color-primary-subtle) 42%, var(--color-bg-surface)) 0%,
      var(--color-bg-surface) 100%
    );
}

.resource-list-filter-bar__panel-heading {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.resource-list-filter-bar__panel-title {
  font-size: var(--text-base);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  letter-spacing: -0.015em;
  line-height: 1.2;
}

.resource-list-filter-bar__panel-count {
  font-size: var(--text-xs);
  font-weight: var(--font-bold);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border: var(--border-width-thin) solid color-mix(in srgb, var(--color-primary) 22%, transparent);
  border-radius: var(--radius-full);
  padding: var(--space-0-5) var(--space-2);
  line-height: 1.2;
}

.resource-list-filter-bar__panel-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
}

.resource-list-filter-bar__panel-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.85rem;
  height: 1.85rem;
  margin: 0;
  padding: 0;
  border: none;
  border-radius: var(--radius-md, 0.5rem);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__panel-close:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.resource-list-filter-bar__panel-close:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.resource-list-filter-bar__panel-body {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-content: start;
  gap: var(--space-4) var(--space-4);
  overflow-y: auto;
  overscroll-behavior: contain;
  min-height: 0;
  padding: var(--space-4);
  scrollbar-gutter: stable;
}

.resource-list-filter-bar__panel-group {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
}

/* Option lists (single-select resources, tags) need the full row. */
.resource-list-filter-bar__panel-group--select,
.resource-list-filter-bar__panel-group--multi {
  grid-column: 1 / -1;
}

.resource-list-filter-bar__panel-group-title {
  margin: 0;
  font-size: var(--text-xs);
  font-weight: var(--font-bold);
  letter-spacing: 0.04em;
  color: var(--color-text-secondary);
  line-height: 1.2;
}

.resource-list-filter-bar__segments {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  padding: var(--space-1);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle, var(--color-bg-surface));
  border: var(--border-width-thin) solid var(--color-border-default);
}

.resource-list-filter-bar__segment {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 1 1 auto;
  min-width: 0;
  min-height: 30px;
  padding: var(--space-1) var(--space-3);
  border-radius: var(--radius-md);
  border: var(--border-width-thin) solid transparent;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  font-family: inherit;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__segment:hover {
  color: var(--color-text-primary);
  background: color-mix(in srgb, var(--color-bg-hover) 85%, transparent);
}

.resource-list-filter-bar__segment:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.resource-list-filter-bar__segment--active {
  border-color: color-mix(in srgb, var(--color-primary) 18%, transparent);
  background: var(--color-bg-surface-raised);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.resource-list-filter-bar__reset {
  border: none;
  background: transparent;
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  font-family: inherit;
  cursor: pointer;
  padding: var(--space-1) var(--space-2);
  border-radius: var(--radius-md, var(--radius-lg));
  transition: background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__reset:hover:not(:disabled) {
  background: var(--color-primary-subtle);
}

.resource-list-filter-bar__reset:disabled {
  color: var(--color-text-muted);
  cursor: default;
}

.resource-list-filter-bar__reset--inline {
  align-self: center;
}

.resource-list-filter-bar__reset--panel {
  flex-shrink: 0;
  min-height: 1.85rem;
  padding-inline: var(--space-2);
}

.resource-list-filter-bar__panel-field {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
}

.resource-list-filter-bar__single-wrap {
  padding: var(--space-2);
}

.resource-list-filter-bar__single {
  max-height: 7.5rem;
}

/* Long resource names (domains, listener names) stay on one line. */
.resource-list-filter-bar__single .resource-list-filter-bar__chip {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  display: inline-block;
  line-height: 1.5;
}

.resource-list-filter-bar__multi-wrap {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-xl);
  border: var(--border-width-thin) solid var(--color-border-default);
  background:
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--color-bg-subtle) 65%, var(--color-bg-surface)) 0%,
      var(--color-bg-surface) 48%
    );
}

.resource-list-filter-bar__multi-selected {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  max-height: 5.5rem;
  overflow-y: auto;
  padding-bottom: var(--space-1-5);
  border-bottom: var(--border-width-thin) dashed color-mix(in srgb, var(--color-border-default) 80%, var(--color-primary) 20%);
}

.resource-list-filter-bar__multi-selected .resource-list-filter-bar__chip {
  gap: var(--space-1);
}

.resource-list-filter-bar__multi-search-shell {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 34px;
  padding: 0 var(--space-2) 0 var(--space-2-5);
  border-radius: var(--radius-lg);
  border: var(--border-width-thick) solid var(--color-border-default);
  background: var(--color-bg-surface-raised);
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__multi-search-shell:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.resource-list-filter-bar__multi-search-icon {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.resource-list-filter-bar__multi-search {
  min-height: 32px;
  width: 100%;
  min-width: 0;
  padding: var(--space-1) 0;
  border: none;
  background: transparent;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-family: inherit;
  outline: none;
  box-sizing: border-box;
}

.resource-list-filter-bar__multi-search::-webkit-search-cancel-button {
  appearance: none;
}

.resource-list-filter-bar__multi {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  max-height: 11rem;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: var(--space-0-5) 0;
}

.resource-list-filter-bar__multi-empty {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  padding: var(--space-1-5) var(--space-1);
}

.resource-list-filter-bar__chip {
  display: inline-flex;
  align-items: center;
  min-height: 26px;
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-full);
  border: var(--border-width-thick) solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-family: inherit;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__chip:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.resource-list-filter-bar__chip:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.resource-list-filter-bar__chip--active {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.resource-list-filter-bar__chip--panel {
  min-height: 24px;
  padding: var(--space-0-5) var(--space-2);
}

.resource-list-filter-bar__conditions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  flex: 1 1 100%;
  min-width: 0;
  padding: var(--space-1) 0 0;
}

.resource-list-filter-bar__condition {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 26px;
  padding: var(--space-1) var(--space-2) var(--space-1) var(--space-2-5);
  border-radius: var(--radius-full);
  border: var(--border-width-thin) solid color-mix(in srgb, var(--color-primary) 28%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-subtle) 88%, var(--color-bg-surface));
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-family: inherit;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.resource-list-filter-bar__condition:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-default);
  color: var(--color-text-primary);
}

.resource-list-filter-bar__condition:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.resource-list-filter-bar__condition-label {
  max-width: 16rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 768px) {
  .resource-list-filter-bar__toolbar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .resource-list-filter-bar__field--agent {
    width: auto;
    grid-column: 1;
    grid-row: 1;
  }

  .resource-list-filter-bar__field--search {
    grid-column: 1 / -1;
    grid-row: 2;
    min-width: 0;
    max-width: none;
  }

  .resource-list-filter-bar__field--filter {
    grid-column: 2;
    grid-row: 1;
    align-self: end;
  }

  .resource-list-filter-bar__trailing {
    grid-column: 1 / -1;
    grid-row: 3;
    margin-left: 0;
    justify-content: flex-end;
  }

  /* A compact trailing control (view toggle) shares the search row instead of its own. */
  .resource-list-filter-bar__toolbar--compact-trailing .resource-list-filter-bar__field--search {
    grid-column: 1;
  }

  .resource-list-filter-bar__toolbar--compact-trailing .resource-list-filter-bar__trailing {
    grid-column: 2;
    grid-row: 2;
    align-self: stretch;
  }

  .resource-list-filter-bar__toolbar--compact-trailing .resource-list-filter-bar__trailing :deep(.view-toggle) {
    min-height: 44px;
  }

  .resource-list-filter-bar__toolbar--compact-trailing .resource-list-filter-bar__trailing :deep(.view-toggle__btn) {
    width: 34px;
    height: 34px;
  }

  /* Without the agent selector the search takes the first row next to the filter trigger. */
  .resource-list-filter-bar__toolbar--no-agent .resource-list-filter-bar__field--search {
    grid-column: 1;
    grid-row: 1;
  }

  .resource-list-filter-bar__toolbar--no-agent .resource-list-filter-bar__trailing {
    grid-row: 2;
  }

  .resource-list-filter-bar__filter-trigger,
  .resource-list-filter-bar__search-shell,
  .resource-list-filter-bar__field--agent :deep(.agent-search-select__trigger) {
    min-height: 44px;
    box-sizing: border-box;
  }

  .resource-list-filter-bar__clear {
    width: 32px;
    height: 32px;
  }

  .resource-list-filter-bar__conditions {
    width: 100%;
  }

  /* Single column of filter groups inside the bottom-sheet panel. */
  .resource-list-filter-bar__panel-body {
    grid-template-columns: 1fr;
  }
}
</style>
