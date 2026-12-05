<template>
  <BaseModal
    :model-value="modelValue"
    :title="isEditing ? '编辑仓库源' : '新增仓库源'"
    subtitle="仓库源固定到可复现的分支或标签；刷新后会记录实际解析的提交 OID。"
    size="md"
    :close-on-click-modal="false"
    :prevent-close="saving"
    :before-close="guardBeforeClose"
    show-footer
    data-test="repository-source-form"
    @update:model-value="handleModalUpdate"
  >
    <form class="repository-form__body" novalidate @submit.prevent="submit">
      <div v-if="!isEditing" class="repository-form__field">
        <label for="repository-id">标识</label>
        <input
          id="repository-id"
          :ref="(el) => setFieldRef('id', el)"
          v-model.trim="form.id"
          class="repository-form__input"
          :class="{ 'repository-form__input--invalid': Boolean(errors.id) }"
          autocomplete="off"
          placeholder="team-plugins"
          :disabled="saving"
          :aria-invalid="errors.id ? 'true' : undefined"
          :aria-describedby="errors.id ? errorIds.id : undefined"
          @input="errors.id = ''"
        >
        <FieldError v-if="errors.id" :id="errorIds.id" data-test="repository-error-id">{{ errors.id }}</FieldError>
      </div>

      <fieldset class="repository-form__field">
        <legend>用途</legend>
        <div class="repository-form__segments" data-field="purpose">
          <button
            v-for="option in purposeOptions"
            :key="option.value"
            type="button"
            :class="['repository-form__segment', { 'repository-form__segment--active': form.purpose === option.value }]"
            :aria-pressed="form.purpose === option.value"
            :disabled="saving"
            @click="form.purpose = option.value"
          >
            <strong>{{ option.label }}</strong>
            <small>{{ option.hint }}</small>
          </button>
        </div>
      </fieldset>

      <div class="repository-form__field">
        <label for="repository-name">名称</label>
        <input
          id="repository-name"
          :ref="(el) => setFieldRef('name', el)"
          v-model="form.name"
          class="repository-form__input"
          :class="{ 'repository-form__input--invalid': Boolean(errors.name) }"
          autocomplete="off"
          placeholder="团队插件仓库"
          :disabled="saving"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? errorIds.name : undefined"
          @input="errors.name = ''"
        >
        <FieldError v-if="errors.name" :id="errorIds.name" data-test="repository-error-name">{{ errors.name }}</FieldError>
      </div>

      <div class="repository-form__field">
        <label for="repository-url">Git URL</label>
        <input
          id="repository-url"
          :ref="(el) => setFieldRef('url', el)"
          v-model="form.url"
          class="repository-form__input"
          :class="{ 'repository-form__input--invalid': Boolean(errors.url) }"
          autocomplete="url"
          placeholder="https://git.example.com/team/plugins.git"
          :disabled="saving"
          :aria-invalid="errors.url ? 'true' : undefined"
          :aria-describedby="errors.url ? errorIds.url : undefined"
          @input="errors.url = ''"
        >
        <FieldError v-if="errors.url" :id="errorIds.url" data-test="repository-error-url">{{ errors.url }}</FieldError>
      </div>

      <div class="repository-form__ref-row">
        <fieldset class="repository-form__field">
          <legend>引用类型</legend>
          <div class="repository-form__segments repository-form__segments--compact" data-field="ref-kind">
            <button
              v-for="option in refKindOptions"
              :key="option.value"
              type="button"
              :class="['repository-form__segment', { 'repository-form__segment--active': form.ref_kind === option.value }]"
              :aria-pressed="form.ref_kind === option.value"
              :disabled="saving"
              @click="selectRefKind(option.value)"
            >{{ option.label }}</button>
          </div>
        </fieldset>
        <div class="repository-form__field">
          <label for="repository-ref">{{ form.ref_kind === 'tag' ? '标签' : '分支' }}</label>
          <input
            id="repository-ref"
            :ref="(el) => setFieldRef('ref_name', el)"
            v-model="form.ref_name"
            class="repository-form__input"
            :class="{ 'repository-form__input--invalid': Boolean(errors.ref_name) }"
            autocomplete="off"
            :placeholder="form.ref_kind === 'tag' ? 'v1.0.0' : 'main'"
            :disabled="saving"
            :aria-invalid="errors.ref_name ? 'true' : undefined"
            :aria-describedby="errors.ref_name ? errorIds.ref_name : undefined"
            @input="errors.ref_name = ''"
          >
          <FieldError v-if="errors.ref_name" :id="errorIds.ref_name" data-test="repository-error-ref">{{ errors.ref_name }}</FieldError>
        </div>
      </div>

      <div class="repository-form__field">
        <label for="repository-credential">Git 凭据引用（可选）</label>
        <input
          id="repository-credential"
          v-model="form.credential_ref"
          class="repository-form__input"
          autocomplete="off"
          placeholder="secret://git/team"
          :disabled="saving"
        >
        <p v-if="isEditing && source?.credential_configured" class="repository-form__hint">已配置凭据。留空会保留现有值。</p>
        <label v-if="isEditing && source?.credential_configured" class="repository-form__check">
          <input v-model="form.clear_credential" type="checkbox" :disabled="saving">
          清除现有 Git 凭据
        </label>
      </div>

      <div class="repository-form__signer-row">
        <div class="repository-form__field">
          <label for="repository-signer-key">签名密钥 ID</label>
          <input
            id="repository-signer-key"
            :ref="(el) => setFieldRef('signer_key_id', el)"
            v-model="form.signer_key_id"
            class="repository-form__input"
            :class="{ 'repository-form__input--invalid': Boolean(errors.signer_key_id) }"
            autocomplete="off"
            :disabled="saving"
            :aria-invalid="errors.signer_key_id ? 'true' : undefined"
            :aria-describedby="errors.signer_key_id ? errorIds.signer_key_id : undefined"
            @input="onSignerKeyInput"
          >
          <FieldError
            v-if="errors.signer_key_id"
            :id="errorIds.signer_key_id"
            data-test="repository-error-signer-key"
          >{{ errors.signer_key_id }}</FieldError>
        </div>
        <div class="repository-form__field">
          <label for="repository-signer-secret">签名密钥引用</label>
          <input
            id="repository-signer-secret"
            :ref="(el) => setFieldRef('signer_secret_ref', el)"
            v-model="form.signer_secret_ref"
            class="repository-form__input"
            :class="{ 'repository-form__input--invalid': Boolean(errors.signer_secret_ref) }"
            autocomplete="off"
            placeholder="secret://signing/team"
            :disabled="saving"
            :aria-invalid="errors.signer_secret_ref ? 'true' : undefined"
            :aria-describedby="errors.signer_secret_ref ? errorIds.signer_secret_ref : undefined"
            @input="errors.signer_secret_ref = ''"
          >
          <FieldError
            v-if="errors.signer_secret_ref"
            :id="errorIds.signer_secret_ref"
            data-test="repository-error-signer-secret"
          >{{ errors.signer_secret_ref }}</FieldError>
          <p v-if="isEditing && source?.signer_fingerprint" class="repository-form__hint">已配置签名材料。留空会保留现有值。</p>
        </div>
      </div>

      <div class="repository-form__field">
        <label for="repository-refresh">自动刷新间隔（可选）</label>
        <input
          id="repository-refresh"
          v-model="form.refresh_interval"
          class="repository-form__input"
          autocomplete="off"
          placeholder="30m"
          :disabled="saving"
        >
        <p class="repository-form__hint">使用持续时间，例如 15m、2h；留空表示不自动刷新。</p>
      </div>

      <FieldError v-if="errors.submit" block data-test="repository-error-submit">{{ errors.submit }}</FieldError>
      <button type="submit" class="repository-form__sr-submit" tabindex="-1" aria-hidden="true">保存</button>
    </form>

    <template #footer>
      <BaseButton
        variant="secondary"
        :disabled="saving"
        data-test="repository-form-cancel"
        @click="requestCancel"
      >
        取消
      </BaseButton>
      <BaseButton
        variant="primary"
        :loading="saving"
        :disabled="saving"
        data-test="repository-form-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存' }}
      </BaseButton>
    </template>
  </BaseModal>

  <ConfirmDialog
    v-model="confirmOpen"
    :title="confirmTitle"
    :message="confirmMessage"
    :confirm-text="confirmText"
    :cancel-text="cancelText"
    tone="danger"
    data-test="repository-form-unsaved-confirm"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<script setup>
import { computed, nextTick, reactive, useId, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'

const props = defineProps({
  modelValue: { type: Boolean, default: true },
  source: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  submitError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'save', 'cancel'])

const purposeOptions = [
  { value: 'market', label: '市场索引', hint: '读取市场目录，不编辑市场条目' },
  { value: 'plugin', label: '插件包', hint: '仓库根目录是一份插件包' }
]
const refKindOptions = [
  { value: 'branch', label: '分支' },
  { value: 'tag', label: '标签' }
]
const FIELD_ORDER = ['id', 'name', 'url', 'ref_name', 'signer_key_id', 'signer_secret_ref']

const idPrefix = useId()
const errorIds = {
  id: `${idPrefix}-id-error`,
  name: `${idPrefix}-name-error`,
  url: `${idPrefix}-url-error`,
  ref_name: `${idPrefix}-ref-error`,
  signer_key_id: `${idPrefix}-signer-key-error`,
  signer_secret_ref: `${idPrefix}-signer-secret-error`
}

const fieldElements = {}
function setFieldRef(field, el) {
  if (el) fieldElements[field] = el
  else delete fieldElements[field]
}

const form = reactive(defaultForm())
const errors = reactive({
  id: '',
  name: '',
  url: '',
  ref_name: '',
  signer_key_id: '',
  signer_secret_ref: '',
  submit: ''
})

const isEditing = computed(() => Boolean(props.source?.id))

const { isDirty, markClean } = useDirtySnapshot(() => ({
  id: form.id,
  name: form.name,
  url: form.url,
  purpose: form.purpose,
  ref_kind: form.ref_kind,
  ref_name: form.ref_name,
  credential_ref: form.credential_ref,
  clear_credential: form.clear_credential,
  signer_key_id: form.signer_key_id,
  signer_secret_ref: form.signer_secret_ref,
  refresh_interval: form.refresh_interval
}))

const {
  confirmOpen,
  confirmTitle,
  confirmMessage,
  confirmText,
  cancelText,
  requestLeave,
  confirmLeave,
  cancelLeave,
  guardBeforeClose,
  reset: resetUnsavedGuard
} = useUnsavedGuard({ isDirty })

function defaultForm() {
  return {
    id: '',
    name: '',
    url: '',
    purpose: 'market',
    ref_kind: 'branch',
    ref_name: 'main',
    credential_ref: '',
    clear_credential: false,
    signer_key_id: '',
    signer_secret_ref: '',
    refresh_interval: ''
  }
}

function clearAllErrors() {
  errors.id = ''
  errors.name = ''
  errors.url = ''
  errors.ref_name = ''
  errors.signer_key_id = ''
  errors.signer_secret_ref = ''
  errors.submit = ''
}

function resetForm(source = props.source) {
  Object.assign(form, defaultForm(), source ? {
    id: source.id || '',
    name: source.name || '',
    url: source.url || '',
    purpose: source.purpose || 'market',
    ref_kind: source.ref_kind || 'branch',
    ref_name: source.ref_name || '',
    signer_key_id: source.signer_key_id || '',
    refresh_interval: durationFromNanoseconds(source.refresh_interval_ns)
  } : {})
  clearAllErrors()
  errors.submit = props.submitError || ''
  markClean()
  resetUnsavedGuard()
}

watch(() => props.source, (source) => {
  resetForm(source)
}, { immediate: true })

watch(() => props.modelValue, (open) => {
  if (open) {
    resetForm(props.source)
  } else {
    resetUnsavedGuard()
  }
})

watch(() => props.submitError, (value) => {
  errors.submit = value || ''
}, { immediate: true })

function durationFromNanoseconds(value) {
  const nanoseconds = Number(value) || 0
  if (nanoseconds <= 0) return ''
  if (nanoseconds % 3_600_000_000_000 === 0) return `${nanoseconds / 3_600_000_000_000}h`
  if (nanoseconds % 60_000_000_000 === 0) return `${nanoseconds / 60_000_000_000}m`
  if (nanoseconds % 1_000_000_000 === 0) return `${nanoseconds / 1_000_000_000}s`
  return `${nanoseconds}ns`
}

function selectRefKind(value) {
  form.ref_kind = value
  errors.ref_name = ''
}

function onSignerKeyInput() {
  errors.signer_key_id = ''
  if (isEditing.value && form.signer_key_id.trim() === (props.source?.signer_key_id || '')) {
    errors.signer_secret_ref = ''
  }
}

function emitClose() {
  resetUnsavedGuard()
  emit('update:modelValue', false)
  emit('cancel')
}

function handleModalUpdate(open) {
  if (open) {
    emit('update:modelValue', true)
    return
  }
  emitClose()
}

async function requestCancel() {
  if (props.saving) return
  await requestLeave(() => {
    emitClose()
  })
}

async function focusFirstError() {
  await nextTick()
  for (const field of FIELD_ORDER) {
    if (!errors[field]) continue
    const el = fieldElements[field]
    if (el && typeof el.focus === 'function') {
      el.focus()
      if (typeof el.scrollIntoView === 'function') {
        el.scrollIntoView({ block: 'nearest' })
      }
      return
    }
  }
}

async function submit() {
  if (props.saving) return
  clearAllErrors()
  if (!isEditing.value && !form.id.trim()) errors.id = '请输入仓库源标识'
  if (!form.name.trim()) errors.name = '请输入仓库源名称'
  if (!form.url.trim()) errors.url = '请输入 Git URL'
  if (!form.ref_name.trim()) errors.ref_name = `请输入${form.ref_kind === 'tag' ? '标签' : '分支'}名称`

  if (!isEditing.value) {
    if (!form.signer_key_id.trim()) errors.signer_key_id = '请输入签名密钥 ID'
    if (!form.signer_secret_ref.trim()) errors.signer_secret_ref = '请输入签名密钥引用'
  }

  const configRevision = Number(props.source?.config_revision)
  if (isEditing.value && (!Number.isSafeInteger(configRevision) || configRevision <= 0)) {
    errors.submit = '仓库源版本信息无效，请重新打开编辑表单'
  }

  const signerKeyChanged = isEditing.value && form.signer_key_id.trim() !== (props.source?.signer_key_id || '')
  if (signerKeyChanged && !form.signer_secret_ref.trim()) {
    errors.signer_secret_ref = '更换签名密钥 ID 时必须同时提供签名密钥引用'
  }

  if (FIELD_ORDER.some((field) => Boolean(errors[field]))) {
    await focusFirstError()
    return
  }
  if (errors.submit) return

  const payload = {
    name: form.name.trim(),
    url: form.url.trim(),
    purpose: form.purpose,
    ref_kind: form.ref_kind,
    ref_name: form.ref_name.trim(),
    refresh_interval: form.refresh_interval.trim()
  }
  if (!isEditing.value) payload.id = form.id.trim()
  if (isEditing.value) payload.config_revision = configRevision
  if (form.credential_ref.trim()) payload.credential_ref = form.credential_ref.trim()
  if (form.clear_credential) payload.credential_ref = ''
  if (!isEditing.value || form.signer_secret_ref.trim()) payload.signer_key_id = form.signer_key_id.trim()
  if (form.signer_secret_ref.trim()) payload.signer_secret_ref = form.signer_secret_ref.trim()
  emit('save', payload)
}
</script>

<style scoped>
.repository-form__body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.repository-form__field {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
  border: 0;
  margin: 0;
  padding: 0;
}

.repository-form__field label,
.repository-form__field legend {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.repository-form__input {
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  transition: border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.repository-form__input:focus-visible {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.repository-form__input--invalid {
  border-color: var(--color-danger);
}

.repository-form__input--invalid:focus-visible {
  border-color: var(--color-danger);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-danger) 20%, transparent);
}

.repository-form__segments {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
}

.repository-form__segment {
  display: flex;
  flex-direction: column;
  gap: var(--space-0-5);
  align-items: flex-start;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  cursor: pointer;
  text-align: left;
}

.repository-form__segment:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.repository-form__segment small {
  color: var(--color-text-muted);
}

.repository-form__segment--active {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.repository-form__segments--compact .repository-form__segment {
  align-items: center;
}

.repository-form__ref-row,
.repository-form__signer-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.repository-form__hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.repository-form__check {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-weight: normal !important;
}

.repository-form__sr-submit {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (max-width: 680px) {
  .repository-form__ref-row,
  .repository-form__signer-row {
    grid-template-columns: 1fr;
  }
}
</style>
