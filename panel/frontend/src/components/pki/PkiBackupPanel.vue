<template>
  <SectionCard class="backup-panel" :aria-label="t('infra.pki.backupSectionAria')">
    <BaseSegmented
      :model-value="mode"
      :options="modes"
      :aria-label="t('infra.pki.backupSectionAria')"
      class="backup-panel__modes"
      data-test="pki-backup-mode"
      @update:model-value="switchMode"
    />

    <template v-if="mode === 'export'">
      <div v-if="hasArchive" class="backup-ready" role="status">
        <span>{{ t('infra.pki.backupExportReady') }}</span>
        <BaseButton data-test="download-pki" @click="emit('download')">
          <span class="i-ph-download-simple" aria-hidden="true"></span>
          {{ t('infra.pki.backupDownloadClear') }}
        </BaseButton>
      </div>

      <form v-else ref="formEl" class="backup-card" novalidate @submit.prevent="submitExport">
        <p class="backup-hint">{{ t('infra.pki.backupExportDesc') }}</p>
        <div class="form-group">
          <label class="form-label" for="pki-export">{{ t('infra.pki.backupExportPassphrase') }}</label>
          <input
            id="pki-export"
            :value="exportPassphrase"
            data-test="export-passphrase"
            class="input"
            type="password"
            autocomplete="new-password"
            :disabled="busy"
            :aria-invalid="Boolean(errors.export)"
            :aria-describedby="errors.export ? 'pki-export-error' : undefined"
            required
            @input="update('exportPassphrase', $event.target.value)"
          >
          <FieldError v-if="errors.export" id="pki-export-error">{{ errors.export }}</FieldError>
        </div>
        <div class="form-group">
          <label class="form-label" for="pki-export-confirm">{{ t('infra.pki.backupExportConfirm') }}</label>
          <input
            id="pki-export-confirm"
            :value="exportPassphraseConfirm"
            class="input"
            type="password"
            autocomplete="new-password"
            :disabled="busy"
            :aria-invalid="Boolean(errors.match)"
            :aria-describedby="errors.match ? 'pki-match-error' : undefined"
            required
            @input="update('exportPassphraseConfirm', $event.target.value)"
          >
          <FieldError v-if="errors.match" id="pki-match-error">{{ errors.match }}</FieldError>
        </div>
        <BaseButton type="submit" :loading="busy">{{ t('infra.pki.backupExportSubmit') }}</BaseButton>
      </form>
    </template>

    <form v-else ref="formEl" class="backup-card backup-card--import" novalidate @submit.prevent="reviewImport">
      <p class="backup-hint">{{ t('infra.pki.backupImportDesc') }}</p>
      <div class="form-group">
        <label class="form-label" for="pki-archive">{{ t('infra.pki.backupImportFile') }}</label>
        <div
          class="file-picker"
          :class="{ 'file-picker--over': dragOver }"
          @dragover.prevent="dragOver = !busy"
          @dragleave="dragOver = false"
          @drop.prevent="selectFile($event.dataTransfer?.files?.[0])"
        >
          <input
            id="pki-archive"
            ref="fileInput"
            data-test="import-archive"
            class="file-picker__native"
            type="file"
            accept=".nre-pki,.bin,application/octet-stream"
            :disabled="busy"
            :aria-invalid="Boolean(errors.file)"
            :aria-describedby="errors.file ? 'pki-file-error' : 'pki-file-name'"
            @change="selectFile($event.target.files?.[0])"
          >
          <span class="i-ph-file-arrow-up" aria-hidden="true"></span>
          <span id="pki-file-name">{{ fileName || t('infra.pki.backupNoFile') }}</span>
          <BaseButton v-if="fileName" variant="ghost" size="sm" :disabled="busy" @click="clearFile">
            {{ t('infra.pki.backupClearFile') }}
          </BaseButton>
        </div>
        <FieldError v-if="errors.file" id="pki-file-error">{{ errors.file }}</FieldError>
      </div>
      <div class="form-group">
        <label class="form-label" for="pki-import">{{ t('infra.pki.backupImportPassphrase') }}</label>
        <input
          id="pki-import"
          :value="importPassphrase"
          data-test="import-passphrase"
          class="input"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
          :aria-invalid="Boolean(errors.import)"
          :aria-describedby="errors.import ? 'pki-import-error' : undefined"
          required
          @input="update('importPassphrase', $event.target.value)"
        >
        <FieldError v-if="errors.import" id="pki-import-error">{{ errors.import }}</FieldError>
      </div>
      <div class="form-group">
        <label class="form-label" for="pki-reason">{{ t('infra.pki.backupImportReason') }}</label>
        <input
          id="pki-reason"
          :value="importReason"
          data-test="import-reason"
          class="input"
          :disabled="busy"
          :aria-invalid="Boolean(errors.reason)"
          :aria-describedby="errors.reason ? 'pki-reason-error' : undefined"
          :placeholder="t('infra.pki.backupImportReasonPlaceholder')"
          required
          @input="update('importReason', $event.target.value)"
        >
        <FieldError v-if="errors.reason" id="pki-reason-error">{{ errors.reason }}</FieldError>
      </div>
      <BaseButton type="submit" variant="danger" :disabled="!fileName" :loading="busy">
        {{ t('infra.pki.backupImportSubmit') }}
      </BaseButton>
    </form>

    <FieldError v-if="message && messageKind === 'error'">{{ message }}</FieldError>
    <p v-else-if="message" class="backup-hint" role="status">{{ message }}</p>

    <ConfirmDialog
      v-model="confirmOpen"
      :title="t('infra.pki.backupRestoreConfirm')"
      :message="t('infra.pki.backupImportDesc')"
      :detail="fileName"
      :confirm-text="t('infra.pki.backupConfirm')"
      tone="danger"
      data-test="pki-restore-confirm"
      @confirm="confirmImport"
    />
  </SectionCard>
</template>

<script setup>
import { computed, ref } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseSegmented from '../base/BaseSegmented.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import SectionCard from '../base/SectionCard.vue'
import { focusInvalidField } from '../common/focusInvalidField'
import { useI18n } from '../../i18n'

const props = defineProps({
  busy: { type: Boolean, default: false },
  exportPassphrase: { type: String, default: '' },
  exportPassphraseConfirm: { type: String, default: '' },
  importPassphrase: { type: String, default: '' },
  importReason: { type: String, default: '' },
  hasArchive: { type: Boolean, default: false },
  message: { type: String, default: '' },
  messageKind: { type: String, default: 'success' }
})

const emit = defineEmits([
  'export', 'import', 'download', 'select-file', 'clear-message',
  'update:exportPassphrase', 'update:exportPassphraseConfirm', 'update:importPassphrase', 'update:importReason'
])

const { t } = useI18n()
const mode = ref('export')
const modes = computed(() => [
  { value: 'export', label: t('infra.pki.backupExportLabel'), disabled: props.busy },
  { value: 'import', label: t('infra.pki.backupImportLabel'), disabled: props.busy }
])
const confirmOpen = ref(false)
const formEl = ref(null)
const errors = ref({})
const fileInput = ref(null)
const fileName = ref('')
const dragOver = ref(false)

function switchMode(value) {
  if (props.busy) return
  clearFile()
  emit('update:importPassphrase', '')
  emit('update:importReason', '')
  emit('update:exportPassphrase', '')
  emit('update:exportPassphraseConfirm', '')
  errors.value = {}
  mode.value = value
}

function update(key, value) {
  if (props.busy) return
  if (key.startsWith('export')) errors.value.match = ''
  if (key === 'exportPassphrase') errors.value.export = ''
  if (key === 'importPassphrase') errors.value.import = ''
  if (key === 'importReason') errors.value.reason = ''
  emit('clear-message')
  emit('update:' + key, value)
}

function selectFile(file) {
  dragOver.value = false
  if (props.busy || !file) return
  clearFile()
  if (!file.size || file.size > 32 * 1024 * 1024) {
    errors.value.file = t('infra.pki.backupInvalidSize')
    return
  }
  fileName.value = file.name
  emit('select-file', file)
}

function clearFile() {
  fileName.value = ''
  if (fileInput.value) fileInput.value.value = ''
  errors.value.file = ''
  emit('clear-message')
  emit('select-file', null)
}

function submitExport() {
  if (props.busy || props.hasArchive) return
  if (!props.exportPassphrase.trim()) errors.value.export = t('infra.pki.backupMissingPassphrase')
  if (props.exportPassphrase !== props.exportPassphraseConfirm) errors.value.match = t('infra.pki.backupMismatchError')
  if (errors.value.export || errors.value.match) {
    focusInvalidField(formEl.value)
    return
  }
  emit('export')
}

function reviewImport() {
  if (props.busy || !fileName.value) return
  if (!props.importPassphrase.trim()) errors.value.import = t('infra.pki.backupMissingPassphrase')
  if (!props.importReason.trim()) errors.value.reason = t('infra.pki.backupMissingReason')
  if (errors.value.import || errors.value.reason) {
    focusInvalidField(formEl.value)
    return
  }
  confirmOpen.value = true
}

function confirmImport() {
  if (!confirmOpen.value || props.busy) return
  confirmOpen.value = false
  emit('import')
}

defineExpose({ clearFile })
</script>

<style scoped src="../common/resource-form.css"></style>
<style scoped>
.backup-panel { width: min(100%, 38rem); }
.backup-panel__modes { justify-self: start; }
.backup-card,
.backup-ready {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}
.backup-ready, .backup-hint {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
}
.backup-card > .btn, .backup-ready > .btn { justify-self: start; }
.input[aria-invalid='true'] { border-color: var(--color-danger); }
.file-picker {
  position: relative;
  padding: var(--space-3-5) var(--space-4);
  border-radius: var(--radius-md);
  border: 1px dashed var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 4rem;
  overflow-wrap: anywhere;
  transition: border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}
.file-picker:focus-within { box-shadow: var(--shadow-focus); }
.file-picker:hover, .file-picker--over { border-color: var(--color-primary); color: var(--color-primary); }
.file-picker__native {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
  overflow: hidden;
}
.file-picker .btn { position: relative; margin-inline-start: auto; flex: none; }
.file-picker .i-ph-file-arrow-up { flex: none; }
@media (max-width: 640px) {
  .backup-panel__modes { justify-self: stretch; }
  .backup-panel__modes :deep(.base-segmented__item) { flex: 1 1 auto; }
  .backup-card > .btn, .backup-ready > .btn { justify-self: stretch; }
}
</style>
