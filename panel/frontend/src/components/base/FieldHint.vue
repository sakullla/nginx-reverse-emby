<template>
  <p v-show="visible" ref="hintRef" class="field-hint-line" data-testid="field-hint">
    <span :id="id"><slot>{{ text }}</slot></span>
    <a
      v-if="learnMoreHref"
      class="field-hint-line__link"
      :href="learnMoreHref"
      target="_blank"
      rel="noopener noreferrer"
    >{{ learnMoreLabel || t('ui.field.learnMore') }}</a>
  </p>
</template>

<script setup>
// Field explanation that appears under a control while the field has focus or
// an error, instead of an "i" icon or a permanent line of text.
//
// Preferred: <BaseField hint="…"> and <BaseSwitch hint="…"> wire it up.
// In hand-written markup, place it in the element that wraps the control and
// point the control at its id, whether or not the hint is showing:
//
//   <div class="form-group">
//     <label for="domain">…</label>
//     <input id="domain" aria-describedby="domain-hint" />
//     <FieldHint id="domain-hint" :text="t('…')" :show="Boolean(error)" />
//   </div>
//
// - The parent element is the field: focus anywhere in it shows the hint.
// - `show` keeps it visible; bind it to the error state.
// - Screen readers read the hint through aria-describedby even while it is
//   hidden, so never make the id conditional on visibility.
// - Do not use it for risks, failures or blocking conditions. Those have to
//   be visible without focus (BaseCallout, FieldError).
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  id: { type: String, required: true },
  text: { type: String, default: '' },
  show: { type: Boolean, default: false },
  learnMoreHref: { type: String, default: '' },
  learnMoreLabel: { type: String, default: '' },
})

const { t } = useI18n()
const hintRef = ref(null)
const focused = ref(false)
const visible = computed(() => props.show || focused.value)

// Showing or hiding the hint moves everything below it, and a centred dialog
// moves as a whole. While a press is under way that would pull the control out
// from under the pointer and lose the click, so changes wait until the press
// has settled. On touch the focus only moves after pointerup, just before the
// click, which is why pointerup alone does not end a press.
const CLICK_GRACE_MS = 350

let field = null
let pressing = false
let settleTimer = null

function onFocusIn() {
  if (!pressing) focused.value = true
}

function onFocusOut(event) {
  if (event.relatedTarget && field.contains(event.relatedTarget)) return
  if (!pressing && !popupOpen()) focused.value = false
}

// An open option list belongs to the field although it is rendered elsewhere
// and takes the focus. The hint stays as it is until the list closes, so the
// control does not move away from its list.
function popupOpen() {
  return Boolean(field?.querySelector('[aria-haspopup="listbox"][aria-expanded="true"]'))
}

// Tabbing out of the list never passes through the field.
function onDocumentFocusIn(event) {
  if (focused.value && !pressing && !field?.contains(event.target)) settleAfter(0)
}

function onPointerDown() {
  clearTimeout(settleTimer)
  if (pressing) return
  pressing = true
  document.addEventListener('pointerup', onPointerUp, true)
  document.addEventListener('pointercancel', onPressEnd, true)
  document.addEventListener('click', onPressEnd, true)
}

function onPointerUp() {
  // No click follows when the pointer was released elsewhere.
  settleAfter(CLICK_GRACE_MS)
}

function onPressEnd() {
  // After the handlers of this click.
  settleAfter(0)
}

function settleAfter(delay) {
  clearTimeout(settleTimer)
  settleTimer = setTimeout(() => {
    endPress()
    if (!popupOpen()) focused.value = Boolean(field?.contains(document.activeElement))
  }, delay)
}

function endPress() {
  clearTimeout(settleTimer)
  pressing = false
  document.removeEventListener('pointerup', onPointerUp, true)
  document.removeEventListener('pointercancel', onPressEnd, true)
  document.removeEventListener('click', onPressEnd, true)
}

onMounted(() => {
  field = hintRef.value?.parentElement
  field?.addEventListener('focusin', onFocusIn)
  field?.addEventListener('focusout', onFocusOut)
  document.addEventListener('pointerdown', onPointerDown, true)
  document.addEventListener('focusin', onDocumentFocusIn)
  if (field?.contains(document.activeElement)) focused.value = true
})

onBeforeUnmount(() => {
  endPress()
  document.removeEventListener('pointerdown', onPointerDown, true)
  document.removeEventListener('focusin', onDocumentFocusIn)
  field?.removeEventListener('focusin', onFocusIn)
  field?.removeEventListener('focusout', onFocusOut)
})
</script>

<style scoped>
.field-hint-line {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.field-hint-line__link {
  margin-left: var(--space-1-5);
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 0.15em;
  white-space: nowrap;
}

.field-hint-line__link:hover {
  text-decoration-thickness: 2px;
}
</style>
