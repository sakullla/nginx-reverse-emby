<template>
  <div class="form-group material">
    <div class="material__heading">
      <label
        :for="field.id"
        class="form-label"
        :class="{ 'form-label--required': field.required }"
      >{{ field.label }}</label>
      <div class="material__tools">
        <input
          ref="picker"
          hidden
          type="file"
          :accept="secret ? '.key,.pem,.txt' : '.cer,.crt,.pem,.txt'"
          :data-testid="field.id + '-file'"
          @change="readFile"
        />
        <button
          v-if="secret"
          type="button"
          :aria-label="visibilityLabel"
          :title="visibilityLabel"
          :aria-controls="field.id"
          :aria-pressed="revealed"
          data-testid="cert-key-visibility"
          @click="revealed = !revealed"
        >
          <span :class="revealed ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
        </button>
        <button
          type="button"
          :disabled="reading"
          :aria-label="t('infra.certForm.fileFor', { name: field.label })"
          @click="picker.click()"
        >
          <span class="i-ph-folder-open" aria-hidden="true"></span>
          {{ reading ? t('common.loading') : t('infra.certForm.readFile') }}
        </button>
      </div>
    </div>
    <div class="material__input">
      <textarea
        :id="field.id"
        ref="editor"
        :value="modelValue"
        class="input textarea"
        :class="{ 'input--error': error, 'material__hidden': secret && !revealed && modelValue }"
        :placeholder="field.placeholder"
        :rows="field.key === 'ca_pem' ? 2 : 4"
        :aria-required="field.required || undefined"
        :aria-invalid="error ? 'true' : undefined"
        :aria-describedby="error ? field.id + '-error' : undefined"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        @input="change($event.target.value)"
        @paste="guardPaste"
      ></textarea>
      <span v-if="secret && !revealed && modelValue" class="material__mask" aria-hidden="true">
        <span class="i-ph-lock-key" aria-hidden="true"></span>
        {{ t('infra.certForm.keyMasked') }}
      </span>
    </div>
    <FieldError v-if="error" :id="field.id + '-error'">{{ error }}</FieldError>
    <button v-if="rejected" type="button" class="material__discard" data-testid="cert-ignore-file" @click="emit('error', '')">
      {{ t('infra.certForm.ignoreFile') }}
    </button>
    <div v-if="modelValue" class="material__loaded">
      <span role="status">{{ t('infra.certForm.materialLines', { count: lineCount }) }}</span>
      <button type="button" :aria-label="t('infra.certForm.clearField', { name: field.label })" @click="clear">
        {{ t('infra.certForm.clearMaterial') }}
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from '../../i18n'
import FieldError from '../base/FieldError.vue'
import { materialProblem } from './certificateInput.js'

const props = defineProps({
  modelValue: { type: String, default: '' },
  field: { type: Object, required: true },
  rejected: Boolean,
  error: { type: String, default: '' }
})
const emit = defineEmits(['update:modelValue', 'error', 'pending'])
const { t } = useI18n()
const picker = ref(null)
const editor = ref(null)
const secret = computed(() => props.field.key === 'private_key_pem')
const revealed = ref(false)
const reading = ref(false)
const visibilityLabel = computed(() => t(revealed.value ? 'infra.certForm.hideKey' : 'infra.certForm.showKey'))
const lineCount = computed(() => props.modelValue.trim().split(/\r?\n/).length)
let readVersion = 0

function setReading(value) {
  if (value === reading.value) return
  reading.value = value
  emit('pending', value)
}

function change(value) {
  readVersion += 1
  setReading(false)
  emit('update:modelValue', value)
  emit('error', '')
}

function clear() {
  revealed.value = false
  change('')
  editor.value?.focus()
}

function guardPaste(event) {
  const text = event.clipboardData?.getData('text/plain')
  if (!text) return
  const problem = materialProblem(props.field.key, text)
  if (!problem) return
  event.preventDefault()
  emit('error', t('infra.certForm.' + problem))
}

async function readFile(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  if (!file.size || file.size >= 32 * 1024 * 1024) {
    emit('error', t('infra.certForm.fileSize'))
    return
  }
  // Replacing a file, typing or changing modes must win over a slow read.
  const version = ++readVersion
  setReading(true)
  try {
    const text = (await file.text()).trim()
    if (version !== readVersion) return
    const problem = materialProblem(props.field.key, text, true)
    if (problem) {
      emit('error', t('infra.certForm.' + problem))
      return
    }
    revealed.value = false
    change(text)
  } catch {
    if (version === readVersion) emit('error', t('infra.certForm.fileReadError'))
  } finally {
    if (version === readVersion) setReading(false)
  }
}

onBeforeUnmount(() => {
  readVersion += 1
  setReading(false)
})
</script>

<style scoped src="../common/resource-form.css"></style>
<style scoped>
.material__heading,
.material__tools,
.material__loaded,
.material button {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}
.material__heading, .material__loaded { justify-content: space-between; flex-wrap: wrap; }
.material__tools { flex-shrink: 0; margin-left: auto; }
.material button {
  justify-content: center;
  border: none;
  padding: 0 var(--space-1-5);
  min-height: 1.75rem;
  min-width: 1.75rem;
  border-radius: var(--radius-sm);
  background: transparent;
  font-weight: var(--font-medium);
  cursor: pointer;
}
.material__loaded, .material button {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.material button.material__discard { align-self: start; color: var(--color-primary); }
.material button:hover { color: var(--color-primary); background: var(--color-primary-subtle); }
.material button:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.material button span { font-size: 1rem; }
.material__input { position: relative; display: grid; min-width: 0; }
.material .textarea { display: block; overflow-wrap: anywhere; white-space: pre-wrap; }
.material__hidden, .material__hidden::selection {
  color: transparent;
  -webkit-text-fill-color: transparent;
  text-shadow: none;
  caret-color: var(--color-text-primary);
  forced-color-adjust: none;
}
.material__mask {
  position: absolute;
  inset: 2px 1rem 2px 2px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  pointer-events: none;
}
.material__mask > span { font-size: 1rem; }
.material__loaded { margin: -2px 0; }
@media (pointer: coarse) {
  .material button { min-width: 2.25rem; min-height: 2.25rem; }
}
</style>
