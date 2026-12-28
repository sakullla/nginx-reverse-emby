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

let field = null
let pressed = false
let hideTimer = null

function onFocusIn() {
  clearTimeout(hideTimer)
  if (focused.value) return
  focused.value = true
  document.addEventListener('pointerdown', onPointerDown, true)
  document.addEventListener('pointerup', onPointerEnd, true)
  document.addEventListener('pointercancel', onPointerEnd, true)
}

function onFocusOut(event) {
  if (event.relatedTarget && field.contains(event.relatedTarget)) return
  // Hiding moves everything below the field. While the mouse is down that
  // would pull the button out from under the pointer and lose the click.
  if (!pressed) hide()
}

function onPointerDown() {
  pressed = true
}

function onPointerEnd() {
  pressed = false
  clearTimeout(hideTimer)
  // After the click that belongs to this press.
  hideTimer = setTimeout(() => {
    if (!field?.contains(document.activeElement)) hide()
  })
}

function hide() {
  clearTimeout(hideTimer)
  pressed = false
  focused.value = false
  document.removeEventListener('pointerdown', onPointerDown, true)
  document.removeEventListener('pointerup', onPointerEnd, true)
  document.removeEventListener('pointercancel', onPointerEnd, true)
}

onMounted(() => {
  field = hintRef.value?.parentElement
  field?.addEventListener('focusin', onFocusIn)
  field?.addEventListener('focusout', onFocusOut)
  if (field?.contains(document.activeElement)) onFocusIn()
})

onBeforeUnmount(() => {
  hide()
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
  text-decoration: none;
  white-space: nowrap;
}

.field-hint-line__link:hover {
  text-decoration: underline;
}
</style>
