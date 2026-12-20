<template>
  <div ref="rootRef" class="svc-views" data-testid="services-saved-views" @keydown.escape.stop="close(true)">
    <button
      ref="triggerRef"
      type="button"
      class="svc-views__trigger"
      :class="{ 'svc-views__trigger--active': Boolean(activeView) }"
      aria-haspopup="dialog"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="open ? panelId : undefined"
      data-testid="services-saved-views-trigger"
      @click="toggle"
    >
      <span class="i-ph-bookmark-simple" aria-hidden="true"></span>
      <span class="svc-views__trigger-label">{{ activeView ? activeView.name : t('serviceCenter.views.title') }}</span>
      <span v-if="!activeView && views.length" class="svc-views__count">{{ views.length }}</span>
    </button>

    <div
      v-if="open"
      :id="panelId"
      ref="panelRef"
      class="svc-views__panel"
      :style="panelShift ? { transform: `translateX(${panelShift}px)` } : undefined"
      role="dialog"
      :aria-label="t('serviceCenter.views.title')"
      data-testid="services-saved-views-panel"
    >
      <ul v-if="views.length" class="svc-views__list">
        <li v-for="view in views" :key="view.id" class="svc-views__item">
          <button
            type="button"
            class="svc-views__apply"
            :class="{ 'svc-views__apply--active': activeView?.id === view.id }"
            :aria-current="activeView?.id === view.id ? 'true' : undefined"
            :data-testid="`services-view-apply-${view.name}`"
            @click="apply(view)"
          >
            <span class="svc-views__name">{{ view.name }}</span>
            <span class="svc-views__summary">{{ summarize(view.query) }}</span>
          </button>
          <button
            type="button"
            class="svc-views__delete"
            :aria-label="t('serviceCenter.views.deleteNamed', { name: view.name })"
            :title="t('serviceCenter.views.deleteNamed', { name: view.name })"
            :data-testid="`services-view-delete-${view.name}`"
            @click="remove(view)"
          >
            <span class="i-ph-trash" aria-hidden="true"></span>
          </button>
        </li>
      </ul>
      <p v-else class="svc-views__empty">{{ t('serviceCenter.views.empty') }}</p>

      <form class="svc-views__save" @submit.prevent="save">
        <label class="svc-views__save-label" :for="inputId">{{ t('serviceCenter.views.saveLabel') }}</label>
        <p v-if="!hasActiveQuery" class="svc-views__hint" data-testid="services-view-no-filters-hint">
          {{ t('serviceCenter.views.noFiltersHint') }}
        </p>
        <p v-else class="svc-views__current-summary" :title="currentSummary" data-testid="services-view-current-summary">
          {{ t('serviceCenter.views.currentConditions', { summary: currentSummary }) }}
        </p>
        <div class="svc-views__save-row">
          <input
            :id="inputId"
            ref="inputRef"
            v-model="draftName"
            class="svc-views__input"
            type="text"
            maxlength="40"
            :placeholder="t('serviceCenter.views.namePlaceholder')"
            data-testid="services-view-name"
          />
          <BaseButton
            type="submit"
            variant="primary"
            size="sm"
            :disabled="!draftName.trim()"
            data-testid="services-view-save"
          >
            {{ t('serviceCenter.views.save') }}
          </BaseButton>
        </div>
      </form>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, useId } from 'vue'
import { BaseButton } from '../../base'
import { useI18n } from '../../../i18n'
import { deleteView, readSavedViews, saveView, sameViewQuery } from './savedViews.js'

const props = defineProps({
  // Current list query (viewQueryFromRoute shape).
  query: { type: Object, required: true },
  // Labels for the summary: { agent_id: 'name', via_agent_id: 'name' }.
  labels: { type: Object, default: () => ({}) }
})

const emit = defineEmits(['apply'])

const { t } = useI18n()
const panelId = `svc-views-${useId()}`
const inputId = `${panelId}-name`
const rootRef = ref(null)
const triggerRef = ref(null)
const inputRef = ref(null)
const panelRef = ref(null)
const open = ref(false)
// Horizontal shift (px) that keeps the right-anchored panel inside the
// viewport, e.g. when the phone layout turns the trigger icon-only and it sits
// left of the panel width.
const panelShift = ref(0)
const VIEWPORT_INSET = 16
const draftName = ref('')
const views = ref(readSavedViews())

const activeView = computed(() => views.value.find((view) => sameViewQuery(view.query, props.query)) || null)
const hasActiveQuery = computed(() => Object.values(props.query || {}).some((value) => String(value || '').trim() !== ''))
const currentSummary = computed(() => summarize(props.query))

function summarize(query = {}) {
  const parts = []
  if (query.kind) parts.push(t(`serviceShell.kinds.${query.kind}`))
  if (query.agent_id) parts.push(`${t('serviceCenter.fields.entryNode')}: ${props.labels[query.agent_id] || query.agent_id}`)
  if (query.via_agent_id) parts.push(`${t('serviceCenter.filters.viaNode')}: ${props.labels[query.via_agent_id] || query.via_agent_id}`)
  if (query.status) {
    const key = `serviceCenter.status.${query.status}`
    const label = t(key)
    parts.push(label === key ? query.status : label)
  }
  if (query.tag) parts.push(`#${query.tag}`)
  if (query.q) parts.push(`“${query.q}”`)
  return parts.join(' · ') || t('serviceCenter.views.allServices')
}

// Measure the unshifted panel and move it back inside the viewport with a
// 1rem inset (the panel width is capped at 100vw - 2rem, so it always fits).
async function clampPanel() {
  if (!open.value) return
  panelShift.value = 0
  await nextTick()
  const panel = panelRef.value
  if (!panel || typeof panel.getBoundingClientRect !== 'function') return
  const rect = panel.getBoundingClientRect()
  const viewportWidth = window.innerWidth || document.documentElement.clientWidth || 0
  if (!viewportWidth || !rect.width) return
  let shift = 0
  if (rect.left < VIEWPORT_INSET) shift = VIEWPORT_INSET - rect.left
  else if (rect.right > viewportWidth - VIEWPORT_INSET) shift = viewportWidth - VIEWPORT_INSET - rect.right
  panelShift.value = Math.round(shift)
}

function onWindowResize() {
  clampPanel()
}

function onDocumentPointerDown(event) {
  if (rootRef.value?.contains(event.target)) return
  close(false)
}

async function toggle() {
  if (open.value) {
    close(false)
    return
  }
  views.value = readSavedViews()
  open.value = true
  document.addEventListener('pointerdown', onDocumentPointerDown, true)
  window.addEventListener('resize', onWindowResize)
  await clampPanel()
  inputRef.value?.focus({ preventScroll: true })
}

function close(restoreFocus) {
  if (!open.value) return
  open.value = false
  panelShift.value = 0
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  window.removeEventListener('resize', onWindowResize)
  if (restoreFocus) triggerRef.value?.focus({ preventScroll: true })
}

function apply(view) {
  emit('apply', { ...view.query })
  close(true)
}

function remove(view) {
  views.value = deleteView(view.id, views.value)
}

function save() {
  const name = draftName.value.trim()
  if (!name) return
  views.value = saveView(name, props.query, views.value)
  draftName.value = ''
}

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
  window.removeEventListener('resize', onWindowResize)
})
</script>

<style scoped>
.svc-views {
  position: relative;
  display: inline-flex;
}

.svc-views__trigger {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  max-width: 12rem;
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
}

.svc-views__trigger:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.svc-views__trigger:focus-visible,
.svc-views__apply:focus-visible,
.svc-views__delete:focus-visible,
.svc-views__input:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-views__trigger--active {
  border-color: color-mix(in srgb, var(--color-primary) 45%, var(--color-border-default));
  color: var(--color-primary);
}

.svc-views__trigger > span:first-child {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
}

.svc-views__trigger-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-views__count {
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-views__panel {
  position: absolute;
  top: calc(100% + var(--space-1-5));
  right: 0;
  z-index: var(--z-dropdown, 40);
  display: grid;
  gap: var(--space-2);
  width: min(20rem, calc(100vw - 2rem));
  padding: var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-raised, var(--color-bg-surface));
  box-shadow: var(--shadow-lg, var(--shadow-surface));
}

.svc-views__list {
  display: grid;
  gap: 2px;
  max-height: 16rem;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.svc-views__item {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.svc-views__apply {
  display: grid;
  flex: 1 1 auto;
  gap: 1px;
  min-width: 0;
  padding: var(--space-1-5) var(--space-2);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.svc-views__apply:hover {
  background: var(--color-bg-hover);
}

.svc-views__apply--active {
  background: var(--color-primary-50);
}

.svc-views__name {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.svc-views__summary {
  overflow: hidden;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-views__delete {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.75rem;
  height: 1.75rem;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.svc-views__delete:hover {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.svc-views__empty {
  margin: 0;
  padding: var(--space-2);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-views__save {
  display: grid;
  gap: var(--space-1-5);
  padding: var(--space-2) var(--space-1) var(--space-1);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-views__save-label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-views__hint,
.svc-views__current-summary {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.4;
}

.svc-views__hint {
  color: var(--color-text-muted);
}

.svc-views__current-summary {
  overflow: hidden;
  color: var(--color-text-tertiary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-views__save-row {
  display: flex;
  gap: var(--space-1-5);
}

.svc-views__input {
  flex: 1 1 auto;
  min-width: 0;
  height: var(--control-height-sm);
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
}
</style>
