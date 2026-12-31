<template>
  <BaseModal
    :model-value="modelValue"
    :title="isEditing ? t('plugins.repositories.form.titleEdit') : t('plugins.repositories.form.titleCreate')"
    :subtitle="isEditing ? source.id + (source.config_revision ? ' · ' + t('plugins.repositories.revisionTarget', { revision: source.config_revision }) : '') : ''"
    fit-content-on-mobile
    size="md"
    :close-on-click-modal="false"
    :prevent-close="saving"
    :before-close="guardBeforeClose"
    show-footer
    data-test="repository-source-form"
    @update:model-value="handleModalUpdate"
  >
    <form :id="idPrefix" ref="formRef" class="repository-form" novalidate @submit.prevent="submit">
      <div>
        <BaseInput
          id="repository-url"
          required
          v-model="form.url"
          :label="t('plugins.repositories.form.urlLabel')"
          :error="errors.url"
          input-type="url"
          :aria-describedby="!isEditing && !errors.url ? 'repository-url-hint' : ''"
          autocomplete="off"
          placeholder="https://git.example.com/repo.git"
          :disabled="saving"
          @update:model-value="clearError('url')"
          @blur="suggestIdentity"
        />
        <p v-if="!isEditing && !errors.url" id="repository-url-hint" class="repository-form__hint">{{ t('plugins.repositories.identityHint') }}</p>
      </div>

      <div class="repository-form__pair">
        <BaseInput
          v-if="!isEditing"
          id="repository-id"
          required
          v-model="form.id"
          :label="t('plugins.repositories.form.idLabel')"
          :error="errors.id"
          autocomplete="off"
          placeholder="team-plugins"
          :disabled="saving"
          @update:model-value="editIdentity('id')"
        />
        <BaseInput
          id="repository-name"
          required
          v-model="form.name"
          :label="t('plugins.repositories.form.nameLabel')"
          :error="errors.name"
          :placeholder="t('plugins.repositories.form.namePlaceholder')"
          autocomplete="off"
          :disabled="saving"
          @update:model-value="editIdentity('name')"
        />
      </div>

      <fieldset class="repository-form__purpose" :disabled="saving">
        <legend>{{ t('plugins.repositories.form.purposeLabel') }}</legend>
        <div class="repository-form__choices" data-field="purpose">
          <label v-for="option in purposeOptions" :key="option.value" class="repository-form__choice">
            <input v-model="form.purpose" type="radio" :name="`${idPrefix}-purpose`" :value="option.value">
            <span>{{ option.label }}<small>{{ option.hint }}</small></span>
          </label>
        </div>
      </fieldset>

      <div class="repository-form__reference">
        <label class="repository-form__ref-kind">
          {{ t('plugins.repositories.form.refKindLabel') }}
          <select :value="form.ref_kind" data-field="ref-kind" :disabled="saving" @change="selectRefKind($event.target.value)">
            <option v-for="option in refKindOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
        <BaseInput
          id="repository-ref"
          required
          v-model="form.ref_name"
          :label="form.ref_kind === 'tag' ? t('plugins.repositories.form.tagName') : t('plugins.repositories.form.branchName')"
          :error="errors.ref_name"
          autocomplete="off"
          :placeholder="form.ref_kind === 'tag' ? 'v1.0.0' : 'main'"
          :disabled="saving"
          @update:model-value="clearError('ref_name')"
        />
      </div>

      <div>
        <div class="repository-form__pair">
          <BaseInput
            id="repository-signer-key"
            :required="!isEditing"
            v-model="form.signer_key_id"
            :label="t('plugins.repositories.form.signerKeyLabel')"
            :error="errors.signer_key_id"
            autocomplete="off"
            placeholder="team-release"
            :disabled="saving"
            @update:model-value="onSignerKeyInput"
          />
          <BaseInput
            id="repository-signer-secret"
            :required="!isEditing"
            v-model="form.signer_secret_ref"
            :label="t('plugins.repositories.form.signerSecretLabel')"
            :error="errors.signer_secret_ref"
            autocomplete="off"
            :placeholder="t('plugins.repositories.form.secretPlaceholder')"
            :disabled="saving"
            @update:model-value="clearError('signer_secret_ref')"
          />
        </div>
        <p v-if="!isEditing || form.signer_secret_ref" class="repository-form__hint">{{ t('plugins.repositories.signingHelp') }}</p>
        <p v-if="isEditing && source?.signer_fingerprint && !form.signer_secret_ref" class="repository-form__hint">{{ t('plugins.repositories.form.signerHint') }}</p>
      </div>

      <details ref="optionalRef" class="repository-form__optional">
        <summary>
          {{ t('plugins.repositories.form.optional') }}
          <small v-if="optionalSummary">{{ optionalSummary }}</small>
          <span class="i-ph-caret-down" aria-hidden="true"></span>
        </summary>
        <div class="repository-form__pair">
          <div>
            <BaseInput
              id="repository-credential"
              v-model="form.credential_ref"
              :label="t('plugins.repositories.form.credentialLabel')"
              :error="errors.credential_ref"
              :placeholder="t('plugins.repositories.form.secretPlaceholder')"
              :disabled="saving || form.clear_credential"
              autocomplete="off"
              @update:model-value="clearError('credential_ref')"
            />
            <template v-if="isEditing && source?.credential_configured">
              <p v-if="!form.clear_credential && !form.credential_ref" class="repository-form__hint">{{ t('plugins.repositories.form.credentialHint') }}</p>
              <label class="repository-form__check">
                <input v-model="form.clear_credential" type="checkbox" :disabled="saving" @change="clearError('credential_ref')">
                {{ t('plugins.repositories.form.clearCredential') }}
              </label>
            </template>
          </div>
          <div>
            <BaseInput
              id="repository-refresh"
              v-model="form.refresh_interval"
              :label="t('plugins.repositories.form.refreshIntervalLabel')"
              :error="errors.refresh_interval"
              aria-describedby="repository-refresh-hint"
              autocomplete="off"
              placeholder="30m"
              :disabled="saving"
              @update:model-value="clearError('refresh_interval')"
            />
            <div class="repository-form__presets" role="group" :aria-label="t('plugins.repositories.intervalPresets')">
              <button
                v-for="option in ['', '15m', '1h', '6h']"
                :key="option"
                type="button"
                :data-test="'refresh-preset-' + (option || 'manual')"
                :aria-pressed="form.refresh_interval === option"
                :disabled="saving"
                @click="setIntervalPreset(option)"
              >{{ option || t('plugins.repositories.manualShort') }}</button>
            </div>
            <FieldHint id="repository-refresh-hint" :text="t('plugins.repositories.form.refreshIntervalHint')" :show="Boolean(errors.refresh_interval)" />
          </div>
        </div>
      </details>
      <BaseCallout v-if="form.clear_credential" tone="warning" compact live>
        {{ t('plugins.repositories.credentialRemoval') }}
      </BaseCallout>
    </form>

    <template #footer>
      <FieldError v-if="errors.submit" class="repository-form__error" block data-test="repository-error-submit">{{ errors.submit }}</FieldError>
      <BaseButton
        variant="secondary"
        :disabled="saving"
        data-test="repository-form-cancel"
        @click="requestCancel"
      >
        {{ t('plugins.common.cancel') }}
      </BaseButton>
      <BaseButton
        variant="primary"
        :loading="saving"
        :disabled="saving"
        data-test="repository-form-submit"
        type="submit"
        :form="idPrefix"
      >
        {{ saving ? t('plugins.common.saving') : t('plugins.common.save') }}
      </BaseButton>
    </template>
  </BaseModal>

  <ConfirmDialog
    v-model="confirmOpen"
    :title="t('plugins.unsaved.title')"
    :message="t('plugins.unsaved.message')"
    :confirm-text="t('plugins.unsaved.confirm')"
    :cancel-text="t('plugins.unsaved.cancel')"
    tone="danger"
    data-test="repository-form-unsaved-confirm"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<script setup>
import { computed, ref, reactive, useId, watch } from 'vue'
import BaseInput from '../base/BaseInput.vue'
import { focusInvalidField } from '../common/focusInvalidField'
import { repositoryDisplayURL, repositorySourcePayload, suggestedRepositoryIdentity, validateRepositorySource } from './repositorySourceForm'
import BaseCallout from '../base/BaseCallout.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import FieldHint from '../base/FieldHint.vue'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Boolean, default: true },
  source: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  submitError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'save', 'cancel'])

const purposeOptions = computed(() => [
  { value: 'market', label: t('plugins.repositories.purposeMarket'), hint: t('plugins.repositories.form.purposeMarketHint') },
  { value: 'plugin', label: t('plugins.repositories.purposePlugin'), hint: t('plugins.repositories.form.purposePluginHint') }
])
const refKindOptions = computed(() => [
  { value: 'branch', label: t('plugins.repositories.refBranch') },
  { value: 'tag', label: t('plugins.repositories.refTag') }
])
const idPrefix = `repository-source-${useId()}`
const formRef = ref(null)
const optionalRef = ref(null)
const form = reactive(defaultForm())
const errors = ref({})
const isEditing = computed(() => Boolean(props.source?.id))
const optionalSummary = computed(() => {
  const hasCredential = form.credential_ref || props.source?.credential_configured
  const credential = form.clear_credential
    ? t('plugins.repositories.form.clearing')
    : hasCredential ? t('plugins.repositories.configured') : ''
  return [credential, form.refresh_interval].filter(Boolean).join(' · ')
})
const refs = reactive({ branch: 'main', tag: '' })
const editedIdentity = new Set()

const { isDirty, markClean } = useDirtySnapshot(() => ({ ...form, refs: { ...refs, [form.ref_kind]: form.ref_name } }))

const {
  confirmOpen,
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

function editIdentity(field) {
  editedIdentity.add(field)
  clearError(field)
}

function clearError(field) {
  delete errors.value[field]
  delete errors.value.submit
}

function resetForm(source = props.source) {
  Object.assign(form, defaultForm(), source ? {
    id: source.id || '',
    name: source.name || '',
    url: repositoryDisplayURL(source.url),
    purpose: source.purpose || 'market',
    ref_kind: source.ref_kind || 'branch',
    ref_name: source.ref_name || '',
    signer_key_id: source.signer_key_id || '',
    refresh_interval: durationFromNanoseconds(source.refresh_interval_ns)
  } : {})
  editedIdentity.clear()
  Object.assign(refs, { branch: 'main', tag: '', [form.ref_kind]: form.ref_name })
  errors.value = { submit: props.submitError }
  if (optionalRef.value) optionalRef.value.open = false
  markClean()
  resetUnsavedGuard()
}

watch(() => props.source, source => resetForm(source), { immediate: true })
watch(() => props.modelValue, open => {
  if (open) resetForm()
  else resetUnsavedGuard()
})

watch(() => props.submitError, value => { errors.value.submit = value })

function suggestIdentity() {
  if (isEditing.value) return
  const next = suggestedRepositoryIdentity(form.url)
  if (!next) return
  for (const field of ['id', 'name']) {
    if (!editedIdentity.has(field) && next[field]) {
      form[field] = next[field]
      clearError(field)
    }
  }
}

function durationFromNanoseconds(value) {
  const nanoseconds = Number(value) || 0
  if (nanoseconds <= 0) return ''
  if (nanoseconds % 3_600_000_000_000 === 0) return `${nanoseconds / 3_600_000_000_000}h`
  if (nanoseconds % 60_000_000_000 === 0) return `${nanoseconds / 60_000_000_000}m`
  if (nanoseconds % 1_000_000_000 === 0) return `${nanoseconds / 1_000_000_000}s`
  return `${nanoseconds}ns`
}

function setIntervalPreset(value) {
  form.refresh_interval = value
  clearError('refresh_interval')
}

function selectRefKind(value) {
  refs[form.ref_kind] = form.ref_name
  form.ref_kind = value
  form.ref_name = refs[value]
  clearError('ref_name')
}

function onSignerKeyInput() {
  clearError('signer_key_id')
  if (isEditing.value && form.signer_key_id.trim() === (props.source?.signer_key_id || '')) {
    clearError('signer_secret_ref')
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

async function submit() {
  if (props.saving) return
  suggestIdentity()
  errors.value = validateRepositorySource(form, props.source)
  if (Object.keys(errors.value).length) {
    if (errors.value.credential_ref || errors.value.refresh_interval) optionalRef.value.open = true
    await focusInvalidField(formRef.value)
    return
  }
  emit('save', repositorySourcePayload(form, props.source))
}
</script>

<style scoped>
.repository-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  container: source-form / inline-size;
}

.repository-form__pair,
.repository-form__reference,
.repository-form__choices {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
}

.repository-form__pair > :only-child { grid-column: 1 / -1; }
.repository-form__purpose { margin: 0; padding: 0; border: 0; min-width: 0; }
.repository-form__purpose legend { margin-bottom: var(--space-2); padding: 0; font-weight: var(--font-medium); }

.repository-form__choice, .repository-form__check {
  display: flex;
  gap: var(--space-2);
  cursor: pointer;
}

.repository-form__choice input,
.repository-form__check input {
  width: 1rem;
  height: 1rem;
  margin: 0.15rem 0 0;
  accent-color: var(--color-primary);
  flex-shrink: 0;
}

.repository-form__choice {
  box-sizing: border-box;
  min-width: 0;
  min-height: 100%;
  padding: var(--space-2-5);
  line-height: 1.5;
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  overflow-wrap: break-word; word-break: normal;
}
.repository-form__choice > :not(input) { min-width: 0; }
.repository-form__choice:has(:checked) {
  background: var(--color-primary-50);
  border-color: var(--color-primary);
  color: var(--color-primary);
}
.repository-form__choice:has(:focus-visible) { box-shadow: var(--shadow-focus); }
.repository-form__choices { align-items: stretch; gap: var(--space-2); }
.repository-form__presets {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  margin-top: var(--space-2);
}
.repository-form__presets button {
  padding: var(--space-1) var(--space-2);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  font: inherit;
  font-size: var(--text-xs);
  min-height: 1.875rem;
  cursor: pointer;
}
.repository-form__presets button:hover,
.repository-form__presets button[aria-pressed="true"] {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
}
.repository-form__presets button:disabled { opacity: 0.6; cursor: default; }
@media (pointer: coarse) {
  .repository-form__presets button { min-height: 2.375rem; min-width: 2.5rem; }
}
.repository-form__choice small { display: block; margin-top: 0.15rem; }
.repository-form small, .repository-form__hint { color: var(--color-text-secondary); font-size: var(--text-xs); }
.repository-form__reference { grid-template-columns: minmax(6rem, 32%) minmax(0, 1fr); }
.repository-form__ref-kind { display: grid; min-width: 0; gap: var(--space-1-5); font-weight: var(--font-medium); }

.repository-form__ref-kind select {
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  min-height: var(--control-height-md);
  border-radius: var(--radius-md);
  background-color: var(--color-bg-surface);
  border: 1px solid var(--color-border-control);
  padding: var(--space-1-5) var(--space-2);
  font-size: var(--text-base);
  color: inherit;
}

.repository-form__ref-kind select:focus-visible { outline: 2px solid var(--color-focus-ring); }
.repository-form__hint { line-height: 1.5; margin: var(--space-1) 0 0; }
.repository-form__check { margin-top: var(--space-2); padding-block: var(--space-1); line-height: 1.5; }
.repository-form__optional { border-top: 1px solid var(--color-border-subtle); }
.repository-form__optional summary {
  display: flex;
  min-width: 0;
  min-height: 2.75rem;
  padding-top: var(--space-1);
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  font-weight: var(--font-medium);
  line-height: 1.5;
  cursor: pointer;
  list-style: none;
  overflow-wrap: anywhere;
}

.repository-form__optional summary small { margin-inline-start: auto; max-width: 45%; font-weight: var(--font-normal); }
.repository-form__optional summary::-webkit-details-marker { display: none; }
.repository-form__optional summary:hover { color: var(--color-primary); }
.repository-form__optional summary span { flex-shrink: 0; }
.repository-form__optional[open] summary span { transform: rotate(180deg); }
.repository-form__optional .repository-form__pair { margin-block: var(--space-2); }

.repository-form__error {
  margin-inline-end: auto;
  min-width: 0;
  flex: 1 1 14rem;
  max-height: min(15dvh, 5rem);
  overflow: auto;
  overflow-wrap: break-word; word-break: normal;
}

@container source-form (max-width: 420px) {
  .repository-form__pair { grid-template-columns: minmax(0, 1fr); }
}
@container source-form (max-width: 300px) {
  .repository-form__choices { grid-template-columns: minmax(0, 1fr); }
}
</style>
