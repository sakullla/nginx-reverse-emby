<template>
  <div class="relay-editor">
    <!-- No listeners available -->
    <div v-if="!listeners.length" class="relay-editor__empty">
      <div class="relay-editor__empty-icon">
        <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="8" x2="12" y2="12"/>
          <line x1="12" y1="16" x2="12.01" y2="16"/>
        </svg>
      </div>
      <p class="relay-editor__empty-title">{{ t('infra.relayChain.emptyTitle') }}</p>
      <p class="relay-editor__empty-desc">{{ t('infra.relayChain.emptyDesc') }}</p>
    </div>

    <template v-else>
      <!-- Flow visualization -->
      <div class="relay-editor__flow">
        <div class="relay-editor__flow-node relay-editor__flow-node--start">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="20" height="14" rx="2"/>
            <line x1="8" y1="21" x2="16" y2="21"/>
            <line x1="12" y1="17" x2="12" y2="21"/>
          </svg>
          <span>{{ t('infra.relayChain.flowClient') }}</span>
        </div>

        <div v-for="(layer, i) in displayLayers" :key="`flow-${i}`" class="relay-editor__flow-step">
          <div class="relay-editor__flow-arrow">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M5 12h14"/><path d="M12 5l7 7-7 7"/>
            </svg>
          </div>
          <div class="relay-editor__flow-node" :class="{ 'relay-editor__flow-node--empty': !layer.length }">
            <span class="relay-editor__flow-badge">{{ i + 1 }}</span>
            <span v-if="layer.length" class="relay-editor__flow-label">
              {{ t('infra.relayChain.flowNodeCount', { count: layer.length }) }}
            </span>
            <span v-else class="relay-editor__flow-label relay-editor__flow-label--muted">{{ t('infra.relayChain.flowEmpty') }}</span>
          </div>
        </div>

        <div class="relay-editor__flow-step">
          <div class="relay-editor__flow-arrow">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M5 12h14"/><path d="M12 5l7 7-7 7"/>
            </svg>
          </div>
          <div class="relay-editor__flow-node relay-editor__flow-node--end">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="2" width="20" height="8" rx="2"/>
              <rect x="2" y="14" width="20" height="8" rx="2"/>
            </svg>
            <span>{{ t('infra.relayChain.flowBackend') }}</span>
          </div>
        </div>
      </div>

      <!-- Layer cards -->
      <div class="relay-editor__layers">
        <div
          v-for="(layer, layerIndex) in displayLayers"
          :key="layerIndex"
          class="relay-editor__layer"
        >
          <div class="relay-editor__layer-header">
            <div class="relay-editor__layer-title">
              <span class="relay-editor__layer-num">{{ layerIndex + 1 }}</span>
              <span>{{ t('infra.relayChain.layerTitle', { index: layerIndex + 1 }) }}</span>
              <span v-if="layer.length > 1" class="relay-editor__layer-tag">{{ t('infra.relayChain.layerParallel') }}</span>
            </div>
            <div class="relay-editor__layer-actions">
              <button
                type="button"
                class="relay-editor__action"
                :disabled="disabled || layerIndex === 0"
                @click="moveLayerUp(layerIndex)"
                :title="t('infra.relayChain.moveUpTitle')"
                :aria-label="t('infra.relayChain.moveUpAria', { index: layerIndex + 1 })"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <polyline points="18 15 12 9 6 15"/>
                </svg>
              </button>
              <button
                type="button"
                class="relay-editor__action"
                :disabled="disabled || layerIndex === displayLayers.length - 1"
                @click="moveLayerDown(layerIndex)"
                :title="t('infra.relayChain.moveDownTitle')"
                :aria-label="t('infra.relayChain.moveDownAria', { index: layerIndex + 1 })"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <polyline points="6 9 12 15 18 9"/>
                </svg>
              </button>
              <button
                type="button"
                class="relay-editor__action relay-editor__action--danger"
                :disabled="disabled"
                @click="removeLayer(layerIndex)"
                :title="t('infra.relayChain.removeLayerTitle')"
                :aria-label="t('infra.relayChain.removeLayerAria', { index: layerIndex + 1 })"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
                </svg>
              </button>
            </div>
          </div>

          <!-- Nodes in layer -->
          <div class="relay-editor__layer-body">
            <div v-if="layer.length" class="relay-editor__chips">
              <div
                v-for="(listenerId, nodeIndex) in layer"
                :key="`${layerIndex}-${listenerId}-${nodeIndex}`"
                class="relay-editor__chip"
              >
                <span class="relay-editor__chip-id">#{{ listenerId }}</span>
                <span class="relay-editor__chip-name">{{ listenerName(listenerId) }}</span>
                <span class="relay-editor__chip-endpoint">{{ listenerEndpoint(listenerId) }}</span>
                <button
                  type="button"
                  class="relay-editor__chip-remove"
                  :disabled="disabled"
                  :aria-label="t('infra.relayChain.removeNodeAria', { name: listenerName(listenerId) || `#${listenerId}` })"
                  @click="removeNode(layerIndex, nodeIndex)"
                >
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                    <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
                  </svg>
                </button>
              </div>
            </div>
            <div v-else class="relay-editor__layer-hint">
              {{ t('infra.relayChain.layerEmptyHint') }}
            </div>

            <!-- Add node dropdown -->
            <div class="relay-editor__add-wrap">
              <div class="relay-editor__add-dropdown" :class="{ 'relay-editor__add-dropdown--open': openDropdownLayer === layerIndex }">
                <button
                  :ref="(el) => setTriggerRef(layerIndex, el)"
                  type="button"
                  class="relay-editor__add-btn"
                  :disabled="disabled || !availableForLayer(layerIndex).length"
                  :aria-expanded="openDropdownLayer === layerIndex ? 'true' : 'false'"
                  :aria-controls="openDropdownLayer === layerIndex ? listboxId(layerIndex) : undefined"
                  aria-haspopup="listbox"
                  @click.stop="toggleDropdown(layerIndex)"
                >
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
                    <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
                  </svg>
                  <span>{{ availableForLayer(layerIndex).length ? t('infra.relayChain.addNodeBtn') : t('infra.relayChain.noAvailableNodesBtn') }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <Teleport to="body">
        <div
          v-if="isDropdownOpen"
          ref="popoverRef"
          class="relay-editor__dropdown-popover"
          :style="popoverStyle"
          @click.stop
          @keydown="onPopoverKeydown($event, openDropdownLayer)"
        >
          <div class="relay-editor__dropdown-search">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
            </svg>
            <input
              ref="searchInputRef"
              v-model="layerSearchQueries[openDropdownLayer]"
              type="text"
              role="combobox"
              aria-autocomplete="list"
              aria-expanded="true"
              :aria-controls="listboxId(openDropdownLayer)"
              :aria-activedescendant="activeDropdownId(openDropdownLayer)"
              :placeholder="t('infra.relayChain.searchPlaceholder')"
              class="relay-editor__dropdown-search-input"
              :aria-label="t('infra.relayChain.searchAria')"
              @input="onSearchInput(openDropdownLayer)"
              @keydown="onSearchKeydown($event, openDropdownLayer)"
            >
          </div>
          <ul
            v-if="filteredAvailableForLayer(openDropdownLayer).length"
            :id="listboxId(openDropdownLayer)"
            ref="listboxRef"
            class="relay-editor__dropdown-menu"
            role="listbox"
            :aria-label="t('infra.relayChain.listboxAria')"
            tabindex="-1"
            :aria-activedescendant="activeDropdownId(openDropdownLayer)"
            @keydown="onListboxKeydown($event, openDropdownLayer)"
          >
            <li
              v-for="listener in filteredAvailableForLayer(openDropdownLayer)"
              :key="listener.id"
              :id="optionId(openDropdownLayer, listener.id)"
              class="relay-editor__dropdown-item"
              :class="{ 'relay-editor__dropdown-item--active': isActiveOption(openDropdownLayer, listener.id) }"
              role="option"
              :aria-selected="isActiveOption(openDropdownLayer, listener.id) ? 'true' : 'false'"
              @mousemove="setActiveOption(openDropdownLayer, listener.id)"
              @click.stop="addNode(openDropdownLayer, listener.id)"
            >
              <span class="relay-editor__dropdown-id">#{{ listener.id }}</span>
              <span class="relay-editor__dropdown-name">{{ listener.name || t('infra.relayChain.listenerFallbackName', { id: listener.id }) }}</span>
              <span class="relay-editor__dropdown-endpoint">{{ formatPublicEndpoint(listener) }}</span>
            </li>
          </ul>
          <div
            v-else
            :id="listboxId(openDropdownLayer)"
            class="relay-editor__dropdown-empty"
            role="listbox"
            :aria-label="t('infra.relayChain.listboxAria')"
          >
            {{ availableForLayer(openDropdownLayer).length ? t('infra.relayChain.dropdownNoMatch') : t('infra.relayChain.dropdownAllAdded') }}
          </div>
        </div>
      </Teleport>

      <!-- Add layer button -->
      <button
        type="button"
        class="relay-editor__add-layer"
        :disabled="disabled || !canAddLayer"
        @click.stop="addLayer"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
          <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
        </svg>
        <span>{{ t('infra.relayChain.addLayerBtn') }}</span>
      </button>

      <!-- Empty state when no layers -->
      <div v-if="!displayLayers.length" class="relay-editor__no-layers">
        <p>{{ t('infra.relayChain.noLayersTitle') }}</p>
        <p class="relay-editor__no-layers-sub">{{ t('infra.relayChain.noLayersSub') }}</p>
      </div>

      <!-- Path preview (collapsed by default) -->
      <div v-if="expandedPaths.length" class="relay-editor__preview">
        <button
          type="button"
          class="relay-editor__preview-toggle"
          @click="showPaths = !showPaths"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" :class="{ 'relay-editor__icon--rotated': showPaths }">
            <polyline points="6 9 12 15 18 9"/>
          </svg>
          <span>{{ t('infra.relayChain.previewToggle') }}</span>
          <span class="relay-editor__preview-count">{{ t('infra.relayChain.previewCount', { count: expandedPaths.length }) }}</span>
        </button>
        <div v-if="showPaths" class="relay-editor__paths">
          <div
            v-for="(path, i) in expandedPaths"
            :key="i"
            class="relay-editor__path-row"
          >
            <span class="relay-editor__path-index">{{ i + 1 }}</span>
            <span class="relay-editor__path-chain">
              <span
                v-for="(id, j) in path"
                :key="j"
                class="relay-editor__path-node"
              >
                #{{ id }} {{ listenerName(id) }}
                <span v-if="j < path.length - 1" class="relay-editor__path-arrow">→</span>
              </span>
            </span>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from '../i18n'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  listeners: { type: Array, default: () => [] },
  disabled: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue'])

// Raw layers including empty ones (so users can add nodes to them)
const displayLayers = computed(() => {
  const raw = props.modelValue
  if (!Array.isArray(raw)) return []
  return raw.map((layer) =>
    Array.isArray(layer)
      ? layer.map((id) => Number(id)).filter((id) => Number.isInteger(id) && id > 0)
      : []
  )
})

const listenerMap = computed(() => {
  return new Map((props.listeners || []).map((l) => [Number(l.id), l]))
})

const totalNodes = computed(() =>
  displayLayers.value.reduce((sum, layer) => sum + layer.length, 0)
)

// Expand all possible paths through the layers
const expandedPaths = computed(() => {
  const ls = displayLayers.value.filter((layer) => layer.length > 0)
  if (!ls.length) return []
  return ls.reduce((paths, layer) => {
    if (!paths.length) return layer.map((id) => [id])
    const next = []
    for (const path of paths) {
      for (const id of layer) {
        next.push([...path, id])
      }
    }
    return next
  }, [])
})

// IDs used per layer
const usedIdsPerLayer = computed(() =>
  displayLayers.value.map((layer) => new Set(layer.map((id) => Number(id))))
)

// All used IDs globally
const allUsedIds = computed(() => {
  const set = new Set()
  for (const layer of displayLayers.value) {
    for (const id of layer) set.add(Number(id))
  }
  return set
})

const canAddLayer = computed(() => {
  const used = allUsedIds.value
  return (props.listeners || []).some((l) => !used.has(Number(l.id)))
})

// Dropdown state
const openDropdownLayer = ref(-1)
const showPaths = ref(false)
const layerSearchQueries = ref({})
// Keyboard-active option per layer (listbox aria-activedescendant target).
const activeOptions = ref({})
const popoverRef = ref(null)
const searchInputRef = ref(null)
const listboxRef = ref(null)
const popoverStyle = ref({})
const triggerRefs = new Map()
const instanceId = useId()

const isDropdownOpen = computed(() => (
  openDropdownLayer.value >= 0 && openDropdownLayer.value < displayLayers.value.length
))

function setTriggerRef(layerIndex, el) {
  if (el) triggerRefs.set(layerIndex, el)
  else triggerRefs.delete(layerIndex)
}

function listboxId(layerIndex) {
  return `relay-listbox-${instanceId}-${layerIndex}`
}

function optionId(layerIndex, listenerId) {
  return `relay-option-${instanceId}-${layerIndex}-${listenerId}`
}

function activeDropdownId(layerIndex) {
  const id = activeOptions.value[layerIndex]
  if (id == null) return undefined
  const exists = filteredAvailableForLayer(layerIndex).some((listener) => listener.id === id)
  return exists ? optionId(layerIndex, id) : undefined
}

function isActiveOption(layerIndex, listenerId) {
  return activeOptions.value[layerIndex] === listenerId
}

function setActiveOption(layerIndex, listenerId) {
  activeOptions.value[layerIndex] = listenerId
}

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max)
}

function updatePopoverPosition() {
  if (!isDropdownOpen.value) return
  const trigger = triggerRefs.get(openDropdownLayer.value)
  if (!trigger || typeof trigger.getBoundingClientRect !== 'function') return
  const rect = trigger.getBoundingClientRect()
  const viewportWidth = window.innerWidth || 1024
  const viewportHeight = window.innerHeight || 768
  const margin = 8
  const gap = 6
  const maxAllowedWidth = Math.max(220, viewportWidth - margin * 2)
  const preferredWidth = Math.min(360, maxAllowedWidth)
  const minWidth = Math.min(320, maxAllowedWidth)
  const maxLeft = Math.max(margin, viewportWidth - margin - preferredWidth)
  const left = clamp(rect.left, margin, maxLeft)
  const estimatedHeight = popoverRef.value?.getBoundingClientRect?.().height || 260
  const spaceBelow = viewportHeight - rect.bottom - gap - margin
  const spaceAbove = rect.top - gap - margin
  const placeAbove = spaceBelow < Math.min(estimatedHeight, 200) && spaceAbove > spaceBelow

  const base = {
    position: 'fixed',
    left: `${Math.round(left)}px`,
    minWidth: `${Math.round(minWidth)}px`,
    maxWidth: `${Math.round(Math.min(380, maxAllowedWidth))}px`,
    zIndex: 'calc(var(--z-popover, 600) + 10)'
  }

  if (placeAbove) {
    const maxHeight = Math.max(140, Math.min(300, spaceAbove))
    const bottom = Math.max(margin, viewportHeight - rect.top + gap)
    popoverStyle.value = {
      ...base,
      top: 'auto',
      bottom: `${Math.round(bottom)}px`,
      maxHeight: `${Math.round(maxHeight)}px`
    }
    return
  }

  const maxHeight = Math.max(140, Math.min(300, spaceBelow))
  const effectiveHeight = Math.min(estimatedHeight, maxHeight)
  const top = clamp(rect.bottom + gap, margin, Math.max(margin, viewportHeight - margin - effectiveHeight))
  popoverStyle.value = {
    ...base,
    top: `${Math.round(top)}px`,
    bottom: 'auto',
    maxHeight: `${Math.round(maxHeight)}px`
  }
}

function closeDropdown({ focusTrigger = false } = {}) {
  const previousLayer = openDropdownLayer.value
  if (previousLayer < 0) return
  openDropdownLayer.value = -1
  if (focusTrigger) {
    triggerRefs.get(previousLayer)?.focus?.()
  }
}

async function openDropdown(layerIndex) {
  openDropdownLayer.value = layerIndex
  layerSearchQueries.value[layerIndex] = ''
  activeOptions.value[layerIndex] = null
  await nextTick()
  if (isDropdownOpen.value) {
    updatePopoverPosition()
    searchInputRef.value?.focus?.()
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(() => updatePopoverPosition())
    }
  }
}

watch(
  () => [isDropdownOpen.value, openDropdownLayer.value],
  async ([isOpen]) => {
    if (!isOpen) return
    await nextTick()
    updatePopoverPosition()
    searchInputRef.value?.focus?.()
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(() => updatePopoverPosition())
    }
  }
)

function scrollToActiveOption(layerIndex) {
  const id = activeOptions.value[layerIndex]
  if (id == null) return
  nextTick(() => {
    document.getElementById(optionId(layerIndex, id))?.scrollIntoView?.({ block: 'nearest' })
  })
}

function moveActiveOption(layerIndex, step) {
  const options = filteredAvailableForLayer(layerIndex)
  if (!options.length) {
    activeOptions.value[layerIndex] = null
    return
  }
  const currentId = activeOptions.value[layerIndex]
  const currentIndex = options.findIndex((listener) => listener.id === currentId)
  let nextIndex
  if (currentIndex < 0) {
    nextIndex = step > 0 ? 0 : options.length - 1
  } else {
    nextIndex = clamp(currentIndex + step, 0, options.length - 1)
  }
  activeOptions.value[layerIndex] = options[nextIndex].id
  scrollToActiveOption(layerIndex)
}

function selectActiveOption(layerIndex) {
  const activeId = activeOptions.value[layerIndex]
  if (activeId == null) return false
  const options = filteredAvailableForLayer(layerIndex)
  const hit = options.find((listener) => listener.id === activeId)
  if (!hit) return false
  addNode(layerIndex, hit.id)
  return true
}

function onSearchInput(layerIndex) {
  const activeId = activeOptions.value[layerIndex]
  if (activeId == null) return
  const stillVisible = filteredAvailableForLayer(layerIndex).some((listener) => listener.id === activeId)
  if (!stillVisible) {
    activeOptions.value[layerIndex] = null
  }
}

function onSearchKeydown(event, layerIndex) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeDropdown({ focusTrigger: true })
    return
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    event.stopPropagation()
    moveActiveOption(layerIndex, 1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopPropagation()
    moveActiveOption(layerIndex, -1)
    return
  }
  if (event.key === 'Enter') {
    event.preventDefault()
    event.stopPropagation()
    if (event.isComposing) return
    selectActiveOption(layerIndex)
  }
  // Allow Space and all printable keys to type normally into the search input.
}

function onListboxKeydown(event, layerIndex) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeDropdown({ focusTrigger: true })
    return
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    event.stopPropagation()
    moveActiveOption(layerIndex, 1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopPropagation()
    moveActiveOption(layerIndex, -1)
    return
  }
  if (event.key === 'Enter') {
    event.preventDefault()
    event.stopPropagation()
    selectActiveOption(layerIndex)
  }
}

function onPopoverKeydown(event) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeDropdown({ focusTrigger: true })
  }
}

function listenerName(id) {
  const l = listenerMap.value.get(Number(id))
  return l?.name || ''
}

function listenerEndpoint(id) {
  const l = listenerMap.value.get(Number(id))
  return l ? formatPublicEndpoint(l) : ''
}

function formatPublicEndpoint(listener) {
  const publicHost = String(listener?.public_host || '').trim()
  const bindHosts = resolveBindHosts(listener)
  const host = publicHost || bindHosts[0] || '-'
  const port = normalizePort(listener?.public_port) ?? normalizePort(listener?.listen_port)
  return port ? `${host}:${port}` : host
}

function resolveBindHosts(listener) {
  if (Array.isArray(listener?.bind_hosts) && listener.bind_hosts.length) {
    return listener.bind_hosts
      .map((item) => String(item || '').trim())
      .filter(Boolean)
  }
  const legacyHost = String(listener?.listen_host || '').trim()
  return legacyHost ? [legacyHost] : []
}

function normalizePort(raw) {
  const value = Number(raw)
  return Number.isInteger(value) && value > 0 ? value : null
}

function availableForLayer(layerIndex) {
  // Each listener can only appear once across the entire relay chain
  return (props.listeners || []).filter((l) => !allUsedIds.value.has(Number(l.id)))
}

function filteredAvailableForLayer(layerIndex) {
  const available = availableForLayer(layerIndex)
  const query = String(layerSearchQueries.value[layerIndex] || '').trim().toLowerCase()
  if (!query) return available
  return available.filter((l) => {
    const name = String(l.name || '').toLowerCase()
    const id = String(l.id || '')
    const endpoint = formatPublicEndpoint(l).toLowerCase()
    return name.includes(query) || id.includes(query) || endpoint.includes(query)
  })
}

function updateLayers(next) {
  emit('update:modelValue', next)
}

function addLayer() {
  const nextIndex = displayLayers.value.length
  updateLayers([...displayLayers.value, []])
  openDropdown(nextIndex)
}

function removeLayer(index) {
  const next = displayLayers.value.filter((_, i) => i !== index)
  updateLayers(next)
  if (openDropdownLayer.value === index) {
    openDropdownLayer.value = -1
  } else if (openDropdownLayer.value > index) {
    openDropdownLayer.value -= 1
  }
}

function moveLayerUp(index) {
  if (index <= 0) return
  const next = displayLayers.value.map((l) => [...l])
  const tmp = next[index]
  next[index] = next[index - 1]
  next[index - 1] = tmp
  updateLayers(next)
}

function moveLayerDown(index) {
  if (index >= displayLayers.value.length - 1) return
  const next = displayLayers.value.map((l) => [...l])
  const tmp = next[index]
  next[index] = next[index + 1]
  next[index + 1] = tmp
  updateLayers(next)
}

function toggleDropdown(layerIndex) {
  if (openDropdownLayer.value === layerIndex) {
    closeDropdown()
  } else {
    openDropdown(layerIndex)
  }
}

function addNode(layerIndex, listenerId) {
  const id = Number(listenerId)
  if (!Number.isInteger(id) || id <= 0) return
  const next = displayLayers.value.map((l) => [...l])
  if (!next[layerIndex]) return
  next[layerIndex] = [...next[layerIndex], id]
  updateLayers(next)
  openDropdownLayer.value = -1
  activeOptions.value[layerIndex] = null
}

function removeNode(layerIndex, nodeIndex) {
  const next = displayLayers.value.map((l) => [...l])
  next[layerIndex] = next[layerIndex].filter((_, i) => i !== nodeIndex)
  updateLayers(next)
}

// Close dropdown when clicking outside
function onDocumentClick(e) {
  if (!isDropdownOpen.value) return
  const target = e.target
  if (popoverRef.value?.contains(target)) return
  const activeTrigger = triggerRefs.get(openDropdownLayer.value)
  if (activeTrigger?.contains(target)) return
  closeDropdown()
}

function handleResize() {
  if (isDropdownOpen.value) updatePopoverPosition()
}

function handleScroll(event) {
  if (!isDropdownOpen.value) return
  if (popoverRef.value && (event.target === popoverRef.value || popoverRef.value.contains(event.target))) return
  updatePopoverPosition()
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick, true)
  window.addEventListener('resize', handleResize)
  window.addEventListener('scroll', handleScroll, true)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick, true)
  window.removeEventListener('resize', handleResize)
  window.removeEventListener('scroll', handleScroll, true)
})
</script>

<style scoped>
.relay-editor {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

/* Flow visualization */
.relay-editor__flow {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.75rem 1rem;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  overflow-x: auto;
  box-shadow: var(--shadow-sm);
}

.relay-editor__flow-node {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  background: var(--color-bg-surface);
  border: 1.5px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--color-text-primary);
  white-space: nowrap;
  flex-shrink: 0;
  position: relative;
}

.relay-editor__flow-node--start,
.relay-editor__flow-node--end {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary);
  color: var(--color-primary);
}

.relay-editor__flow-node--empty {
  border-style: dashed;
  color: var(--color-text-muted);
}

.relay-editor__flow-badge {
  width: 16px;
  height: 16px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--color-primary);
  color: var(--color-text-inverse);
  font-size: 9px;
  font-weight: 700;
  border-radius: var(--radius-full);
}

.relay-editor__flow-label {
  font-size: 0.75rem;
}

.relay-editor__flow-label--muted {
  color: var(--color-text-muted);
}

.relay-editor__flow-arrow {
  display: flex;
  align-items: center;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.relay-editor__flow-step {
  display: flex;
  align-items: center;
  gap: 0.25rem;
}

/* Layer cards */
.relay-editor__layers {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.relay-editor__layer {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-sm);
}

.relay-editor__layer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.625rem 0.875rem;
  background: var(--color-bg-subtle);
  border-bottom: 1px solid var(--color-border-default);
}

.relay-editor__layer-title {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-weight: 600;
  font-size: 0.8125rem;
  color: var(--color-text-primary);
}

.relay-editor__layer-num {
  width: 20px;
  height: 20px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--color-primary);
  color: var(--color-text-inverse);
  font-size: var(--text-xs);
  font-weight: 700;
  border-radius: var(--radius-full);
}

.relay-editor__layer-tag {
  font-size: var(--text-xs);
  font-weight: 600;
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  padding: var(--space-0-5) var(--space-1-5);
  border-radius: var(--radius-full);
}

.relay-editor__layer-actions {
  display: flex;
  gap: 0.25rem;
}

.relay-editor__action {
  width: 26px;
  height: 26px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  transition: all 0.15s;
  padding: 0;
}

.relay-editor__action:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.relay-editor__action:disabled {
  opacity: 0.3;
  cursor: not-allowed;
}

.relay-editor__action--danger:hover:not(:disabled) {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.relay-editor__layer-body {
  padding: 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.625rem;
}

.relay-editor__layer-hint {
  font-size: 0.8125rem;
  color: var(--color-text-muted);
  text-align: center;
  padding: 0.5rem;
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
  border: 1px dashed var(--color-border-default);
}

/* Chips */
.relay-editor__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.relay-editor__chip {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  background: var(--color-primary-subtle);
  border: 1px solid var(--color-primary-200);
  border-radius: var(--radius-lg);
  font-size: 0.8125rem;
}

.relay-editor__chip-id {
  font-weight: 700;
  color: var(--color-primary);
  font-size: 0.75rem;
}

.relay-editor__chip-name {
  font-weight: 600;
  color: var(--color-text-primary);
}

.relay-editor__chip-endpoint {
  font-size: 0.75rem;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
}

.relay-editor__chip-remove {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  cursor: pointer;
  padding: 0;
  margin-left: 0.125rem;
}

.relay-editor__chip-remove:hover {
  background: var(--color-primary);
  color: var(--color-text-inverse);
}

/* Add node dropdown */
.relay-editor__add-wrap {
  position: relative;
}

.relay-editor__add-dropdown {
  position: relative;
  display: inline-block;
}

.relay-editor__add-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.75rem;
  border: 1.5px dashed var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.15s;
  font-family: inherit;
}

.relay-editor__add-btn:hover:not(:disabled) {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.relay-editor__add-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* Add layer button */
.relay-editor__add-layer {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  width: 100%;
  padding: 0.625rem;
  border: 1.5px dashed var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: 0.875rem;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.15s;
  font-family: inherit;
}

.relay-editor__add-layer:hover:not(:disabled) {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.relay-editor__add-layer:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* No layers state */
.relay-editor__no-layers {
  text-align: center;
  padding: 1.5rem 1rem;
  color: var(--color-text-muted);
  font-size: 0.875rem;
}

.relay-editor__no-layers-sub {
  font-size: 0.8125rem;
  margin-top: 0.25rem;
  opacity: 0.7;
}

/* Path preview */
.relay-editor__preview {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  overflow: hidden;
  box-shadow: var(--shadow-sm);
}

.relay-editor__preview-toggle {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  padding: 0.625rem 0.875rem;
  border: none;
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
  font-family: inherit;
  text-align: left;
}

.relay-editor__preview-toggle:hover {
  background: var(--color-bg-hover);
}

.relay-editor__preview-count {
  margin-left: auto;
  font-size: 0.75rem;
  color: var(--color-text-tertiary);
  background: var(--color-bg-hover);
  padding: var(--space-0-5) var(--space-2);
  border-radius: var(--radius-full);
}

.relay-editor__icon--rotated {
  transform: rotate(180deg);
}

.relay-editor__paths {
  padding: 0.5rem 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  max-height: 200px;
  overflow-y: auto;
}

.relay-editor__path-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.375rem 0.5rem;
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  font-size: 0.8125rem;
}

.relay-editor__path-index {
  width: 20px;
  height: 20px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--color-bg-hover);
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: 700;
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.relay-editor__path-chain {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.25rem;
}

.relay-editor__path-node {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--color-text-primary);
}

.relay-editor__path-arrow {
  color: var(--color-text-muted);
}

/* Mobile responsive */
@media (max-width: 640px) {
  .relay-editor__flow {
    padding: 0.5rem 0.75rem;
    gap: 0.125rem;
  }
  .relay-editor__flow-node {
    padding: 0.25rem 0.5rem;
    font-size: 0.6875rem;
  }
  .relay-editor__flow-arrow svg {
    width: 12px;
    height: 12px;
  }
  .relay-editor__layer-header {
    padding: 0.5rem 0.625rem;
  }
  .relay-editor__layer-body {
    padding: 0.625rem;
    gap: 0.5rem;
  }
  .relay-editor__action {
    width: 32px;
    height: 32px;
  }
  .relay-editor__chip {
    padding: 0.5rem 0.75rem;
    font-size: 0.875rem;
  }
  .relay-editor__chip-remove {
    width: 24px;
    height: 24px;
  }
  .relay-editor__add-btn {
    padding: 0.5rem 0.875rem;
    font-size: 0.875rem;
  }
  .relay-editor__add-layer {
    padding: 0.75rem;
  }
  .relay-editor__preview-toggle {
    padding: 0.75rem 0.625rem;
  }
  .relay-editor__path-row {
    padding: 0.5rem 0.625rem;
  }
}

/* Empty state - no listeners */
.relay-editor__empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.75rem;
  padding: 2.5rem 1rem;
  background: var(--color-bg-surface);
  border: 1.5px dashed var(--color-border-default);
  border-radius: var(--radius-xl);
  text-align: center;
}

.relay-editor__empty-icon {
  color: var(--color-text-muted);
  opacity: 0.5;
}

.relay-editor__empty-title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 600;
  color: var(--color-text-primary);
}

.relay-editor__empty-desc {
  margin: 0;
  font-size: 0.8125rem;
  color: var(--color-text-muted);
}
</style>

<!-- Teleported dropdown popover styles (scoped rules do not apply after Teleport to body) -->
<style>
.relay-editor__dropdown-popover {
  display: flex;
  flex-direction: column;
  min-width: 320px;
  max-width: 380px;
  max-height: 300px;
  background: var(--color-bg-surface-raised, var(--color-bg-surface));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-xl, var(--shadow-lg));
  padding: 0.25rem;
  box-sizing: border-box;
  overflow: hidden;
}

.relay-editor__dropdown-search {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.5rem;
  margin-bottom: 0.25rem;
  border-bottom: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-raised, var(--color-bg-surface));
  flex-shrink: 0;
}

.relay-editor__dropdown-search svg {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.relay-editor__dropdown-search-input {
  flex: 1;
  min-width: 0;
  padding: 0.25rem 0;
  border: none;
  background: transparent;
  font-size: 0.8125rem;
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
}

.relay-editor__dropdown-search-input::placeholder {
  color: var(--color-text-muted);
}

.relay-editor__dropdown-menu {
  margin: 0;
  padding: 0;
  list-style: none;
  overflow-y: auto;
  overscroll-behavior: contain;
  flex: 1 1 auto;
  min-height: 0;
  outline: none;
}

.relay-editor__dropdown-item {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0.625rem;
  border-radius: var(--radius-md);
  cursor: pointer;
  font-size: 0.8125rem;
  transition: background 0.1s;
  min-width: 0;
}

.relay-editor__dropdown-item:hover,
.relay-editor__dropdown-item--active {
  background: var(--color-bg-hover);
}

.relay-editor__dropdown-id {
  font-weight: 700;
  color: var(--color-primary);
  font-size: 0.75rem;
  flex-shrink: 0;
}

.relay-editor__dropdown-name {
  font-weight: 500;
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex-shrink: 1;
  min-width: 0;
}

.relay-editor__dropdown-endpoint {
  font-size: 0.75rem;
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  margin-left: auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex-shrink: 1;
  min-width: 0;
  max-width: 160px;
}

.relay-editor__dropdown-empty {
  padding: 0.75rem;
  text-align: center;
  font-size: 0.8125rem;
  color: var(--color-text-muted);
}

@media (max-width: 640px) {
  .relay-editor__dropdown-popover {
    min-width: unset;
    width: min(320px, calc(100vw - 1rem));
  }
  .relay-editor__dropdown-item {
    padding: 0.625rem 0.75rem;
  }
}
</style>
