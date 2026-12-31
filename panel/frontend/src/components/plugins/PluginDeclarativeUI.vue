<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import PluginDeclarativeComponent from './PluginDeclarativeComponent.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import { assignOwnJSON, collectHiddenPointers, prunePointer, resolvePointer, setPointer } from '../../api/pluginCondition.js'
import { collectDeclarativeConstraintErrors, sanitizePluginText } from '../../api/pluginSecurity.js'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  document: { type: Object, required: true },
  config: { type: Object, default: () => ({}) },
  secretFields: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
  actionBusy: { type: Boolean, default: false },
  canConfigure: { type: Boolean, default: false },
  canAct: { type: Boolean, default: false },
  hideSubmitAction: { type: Boolean, default: false }
})
const emit = defineEmits(['submit', 'dynamic'])
const rootRef = ref(null)
const model = reactive({})
const targets = reactive({})
const secretReplacements = reactive({})
const forceValidate = ref(false)
const validationTick = ref(0)
// Pending reset/dynamic action awaiting host-dialog confirmation instead of window.confirm.
const pendingConfirm = ref(null)
const visibleActions = computed(() => (props.document.actions || []).filter((item) => {
  if (item.type === 'dynamic') return props.canAct
  if (!props.canConfigure) return false
  if (props.hideSubmitAction && item.type === 'submit') return false
  return true
}))
watch(() => props.config, reset, { immediate: true, deep: true })
function clone(value) { return JSON.parse(JSON.stringify(value || {})) }
function reset() {
  forceValidate.value = false
  for (const key of Object.keys(model)) delete model[key]
  for (const key of Object.keys(secretReplacements)) delete secretReplacements[key]
  assignOwnJSON(model, clone(props.config))
  seedDefaults()
}

// Fill missing leaf pointers with their synthesized schema defaults so a fresh
// config still shows (and can save) declared defaults and boolean false.
function seedDefaults() {
  const walk = (components, basePointer) => {
    for (const component of components || []) {
      if (!component || typeof component !== 'object') continue
      const full = basePointer + (component.binding || '')
      if (component.type === 'section' || component.type === 'grid') {
        walk(component.children || [], basePointer)
      } else if (component.type === 'array') {
        let items = resolvePointer(model, full)
        if (items === undefined && component.default !== undefined) {
          setValue(full, clone(component.default))
          items = resolvePointer(model, full)
        }
        if (Array.isArray(items) && Array.isArray(component.children) && component.children.length) {
          items.forEach((item, index) => walk(component.children, `${full}/${index}`))
        }
      } else if (component.binding && component.type !== 'secret') {
        const current = resolvePointer(model, full)
        if (component.type === 'toggle') {
          if (current === undefined) setValue(full, component.default === undefined ? false : component.default)
        } else if (component.default !== undefined && current === undefined) {
          setValue(full, component.default)
        }
      }
    }
  }
  walk(props.document.components || [], '')
}
function secretPresent(pointer) { return props.secretFields.some((field) => field.pointer === pointer && field.present) }
function setSecret(pointer, value) {
  if (value === '') delete secretReplacements[pointer]
  else secretReplacements[pointer] = value
}
function setValue(pointer, value) {
  setPointer(model, pointer, value)
}

async function focusFirstError(firstPointer) {
  await nextTick()
  await nextTick()
  const root = rootRef.value
  if (!root) return
  let container = null
  if (firstPointer) {
    const candidates = root.querySelectorAll('[data-pointer]')
    for (const node of candidates) {
      if (node.getAttribute('data-pointer') === firstPointer) {
        container = node
        break
      }
    }
  }
  if (!container) {
    container = root.querySelector('[data-invalid="true"]')
      || root.querySelector('.declarative-error')?.closest('.declarative-field, .declarative-array')
  }
  if (!container) return
  if (typeof container.scrollIntoView === 'function') {
    container.scrollIntoView({ behavior: 'smooth', block: 'center' })
  }
  const focusable = container.querySelector(
    'input:not([disabled]):not([type="hidden"]), textarea:not([disabled]), select:not([disabled]), button.base-select__trigger:not([disabled]), button:not([disabled]), [tabindex]:not([tabindex="-1"])'
  )
  if (focusable && typeof focusable.focus === 'function') {
    focusable.focus({ preventScroll: true })
  }
}

function submitForm() {
  if (!props.canConfigure) return false
  const hidden = collectHiddenPointers(props.document.components || [], model)
  const errors = collectDeclarativeConstraintErrors(props.document.components || [], model, {
    secretFields: props.secretFields,
    secretReplacements
  }).filter((item) => !hidden.includes(item.pointer))
  if (errors.length) {
    forceValidate.value = true
    validationTick.value += 1
    void focusFirstError(errors[0]?.pointer)
    return false
  }
  const config = clone(model)
  for (const pointer of hidden) prunePointer(config, pointer)
  const secret_replacements = clone(secretReplacements)
  for (const pointer of hidden) delete secret_replacements[pointer]
  emit('submit', { config, secret_replacements })
  return true
}

function action(item) {
  if (item.type === 'dynamic' ? !props.canAct : !props.canConfigure) return
  if (item.type === 'submit') {
    submitForm()
  }
  else if (item.confirm) pendingConfirm.value = { action: item, confirmText: sanitizePluginText(item.confirm) }
  else runAction(item)
}

function runAction(action) {
  if (action.type === 'reset') reset()
  else if (action.type === 'dynamic') emit('dynamic', { action, target_id: targets[action.id] || '', confirmed: true })
}

function confirmPendingAction() {
  const pending = pendingConfirm.value
  pendingConfirm.value = null
  if (pending) runAction(pending.action)
}

function cancelPendingAction() {
  pendingConfirm.value = null
}

defineExpose({ submit: submitForm })
</script>

<template>
  <section ref="rootRef" class="declarative-ui">
    <header v-if="document.title || document.description" class="declarative-ui__header">
      <h3 v-if="document.title">{{ document.title }}</h3>
      <p v-if="document.description">{{ document.description }}</p>
    </header>
    <div v-if="canConfigure" class="declarative-ui__body">
      <PluginDeclarativeComponent v-for="component in document.components || []" :key="component.id" :component="component" :model="model" :secret-replacements="secretReplacements" :secret-present="secretPresent" :force-validate="forceValidate" :validation-tick="validationTick" @change="setValue" @secret="setSecret" />
    </div>
    <div v-if="visibleActions.length" class="declarative-actions">
      <template v-for="item in visibleActions" :key="item.id">
        <label v-if="item.type === 'dynamic'" class="declarative-target"><span>{{ item.target_kind }} ID</span><input v-model="targets[item.id]" type="text" autocomplete="off"></label>
        <BaseButton
          :variant="item.type === 'submit' ? 'primary' : 'secondary'"
          :data-test="item.type === 'submit' ? 'declarative-submit' : undefined"
          :disabled="saving || actionBusy || (item.type === 'dynamic' && !targets[item.id])"
          @click="action(item)"
        >
          {{ item.label }}
        </BaseButton>
      </template>
    </div>
    <p class="declarative-boundary">{{ t('plugins.declarative.boundaryNotice') }}</p>

    <BaseModal
      :model-value="!!pendingConfirm"
      :title="t('plugins.declarative.confirmTitle')"
      size="sm"
      show-footer
      :close-on-click-modal="false"
      data-test="declarative-confirm-modal"
      @update:model-value="(open) => { if (!open) cancelPendingAction() }"
    >
      <p class="declarative-confirm__message">{{ pendingConfirm?.confirmText }}</p>
      <template #footer>
        <BaseButton variant="secondary" data-test="declarative-confirm-cancel" @click="cancelPendingAction">{{ t('plugins.common.cancel') }}</BaseButton>
        <BaseButton variant="primary" data-test="declarative-confirm-accept" @click="confirmPendingAction">{{ pendingConfirm?.action?.label || t('plugins.common.confirm') }}</BaseButton>
      </template>
    </BaseModal>
  </section>
</template>

<style scoped>
.declarative-ui { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-5); min-width: 0; }
.declarative-ui__header { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
.declarative-ui__header h3, .declarative-ui__header p { margin: 0; }
.declarative-ui__header h3 { font-size: var(--text-base); }
.declarative-ui__header p, .declarative-boundary { color: var(--color-text-muted); }
.declarative-ui__header p, .declarative-boundary { font-size: var(--text-sm); }
.declarative-ui__body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-4); min-width: 0; }
.declarative-boundary { margin: 0; font-size: var(--text-xs); }
.declarative-actions {
  display: flex; align-items: end; flex-wrap: wrap; gap: var(--space-3);
  padding-top: var(--space-4); border-top: 1px solid var(--color-border-subtle);
}
.declarative-target { min-width: 12rem; display: grid; gap: var(--space-1); color: var(--color-text-secondary); font-size: var(--text-sm); }
.declarative-target input { padding: var(--space-2-5) var(--space-3); border: 1px solid var(--color-border-control); border-radius: var(--radius-md); background: var(--color-bg-surface); color: var(--color-text-primary); }
.declarative-confirm__message { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); line-height: 1.65; overflow-wrap: break-word; word-break: normal; }
</style>
