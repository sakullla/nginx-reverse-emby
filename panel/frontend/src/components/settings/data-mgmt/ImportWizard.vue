<template>
  <div class="import-wizard">
    <template v-if="!preview">
      <p class="upload-hint">{{ t('settings.backup.importHint') }}</p>
      <input
        ref="fileInput"
        type="file"
        accept=".tar.gz,.tgz,.gz,application/gzip"
        hidden
        data-testid="backup-file-input"
        @change="handleFileChange"
      >
      <div
        class="dropzone"
        :class="{ active: dragging }"
        @dragover.prevent="dragging = true"
        @dragleave="dragging = false"
        @drop.prevent="handleDrop"
      >
        <button
          ref="picker"
          type="button"
          class="file-picker"
          data-testid="backup-dropzone"
          @click="fileInput?.click()"
        >
          <span class="i-ph-file-arrow-up" aria-hidden="true"></span>
          <template v-if="selectedFile">
            <bdi data-testid="backup-selected-file">{{ selectedFile.name }}</bdi>
            <span>{{ formatBytes(selectedFile.size) }} · {{ t('settings.backup.wizard.replaceFile') }}</span>
          </template>
          <template v-else>
            {{ t('settings.backup.wizard.dropPrompt') }}
            <span>{{ t('settings.backup.wizard.dropHint') }}</span>
          </template>
        </button>
        <BaseButton v-if="selectedFile" variant="ghost" size="sm" data-testid="backup-remove-file" @click="resetImport">
          {{ t('settings.backup.wizard.removeFile') }}
        </BaseButton>
      </div>
      <p v-if="errorMessage" class="import-error" role="alert">{{ errorMessage }}</p>
      <div v-if="selectedFile" class="import-actions">
        <BaseButton
          variant="primary"
          :loading="previewing"
          data-testid="backup-preview-btn"
          @click="handlePreview"
        >
          {{ previewing ? t('settings.backup.wizard.previewing') : t('settings.backup.wizard.previewBtn') }}
        </BaseButton>
      </div>
    </template>
    <template v-else>
      <div class="import-stage">
        <h3 ref="heading" tabindex="-1">
          {{ t(report ? 'settings.backup.wizard.stepReport' : 'settings.backup.wizard.stepPreview') }}
        </h3>
        <span><bdi>{{ preview.file.name }}</bdi> · {{ formatBytes(preview.file.size) }}</span>
      </div>
      <ImportSummary :key="report ? 'report' : 'preview'" :result="report || preview.result" :preview="!report" />
      <p v-if="errorMessage" class="import-error" role="alert">{{ errorMessage }}</p>
      <div v-if="report" class="import-actions">
        <BaseButton variant="secondary" data-testid="backup-done-btn" @click="resetImport">
          {{ t('settings.backup.wizard.doneBtn') }}
        </BaseButton>
      </div>
      <div v-else class="import-actions">
        <BaseButton variant="secondary" :disabled="importing" data-testid="backup-cancel-btn" @click="resetImport">
          {{ t('settings.backup.wizard.cancelBtn') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          :loading="importing"
          data-testid="backup-confirm-btn"
          @click="handleConfirmImport"
        >
          {{ importing ? t('settings.backup.wizard.importing') : t('settings.backup.wizard.confirmImportBtn') }}
        </BaseButton>
      </div>
    </template>
  </div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, ref, shallowRef } from 'vue'
import { BaseButton } from '../../base'
import { importBackup, importBackupPreview } from '../../../api'
import { formatBytes } from '../../../utils/trafficStats'
import { useI18n } from '../../../i18n'
import ImportSummary from './ImportSummary.vue'

const emit = defineEmits(['imported', 'recheck'])
const { t } = useI18n()

const fileInput = ref(null)
const picker = ref(null)
const heading = ref(null)
const dragging = ref(false)
const previewing = ref(false)
const importing = ref(false)
const preview = shallowRef(null)
const report = shallowRef(null)
const selectedFile = shallowRef(null)
const errorMessage = ref('')
let revision = 0

function chooseFiles(files) {
  if (!files?.length || importing.value) return
  resetImport()
  const file = files[0]
  if (files.length !== 1) {
    errorMessage.value = t('settings.backup.wizard.singleFile')
  } else if (!file.size) {
    errorMessage.value = t('settings.backup.wizard.emptyFile')
  } else if (file.size >= 32 * 1024 * 1024) {
    // The control plane limits the entire multipart request to 32 MiB.
    errorMessage.value = t('settings.backup.wizard.tooLarge')
  } else {
    selectedFile.value = file
  }
}

function handleFileChange(event) {
  chooseFiles(event.target.files)
  event.target.value = ''
}

function handleDrop(event) {
  dragging.value = false
  chooseFiles(event.dataTransfer?.files)
}

function failureText(error, key) {
  if (error?.response?.status === 413) return t('settings.backup.wizard.tooLarge')
  const reason = error?.response?.data?.message || error?.message
  return [t('settings.backup.wizard.' + key), reason].filter(Boolean).join(' · ')
}

function hasSummary(result) {
  return result?.ok !== false && result?.summary?.imported && typeof result.summary.imported === 'object'
}

async function handlePreview() {
  const file = selectedFile.value
  if (!file || previewing.value || preview.value) return
  const request = ++revision
  errorMessage.value = ''
  previewing.value = true
  try {
    const result = await importBackupPreview(file)
    if (request !== revision || file !== selectedFile.value) return
    if (!hasSummary(result)) {
      errorMessage.value = t('settings.backup.wizard.previewFailed')
      return
    }
    preview.value = { file, result }
    await nextTick()
    heading.value?.focus()
  } catch (error) {
    if (request === revision) errorMessage.value = failureText(error, 'previewFailed')
  } finally {
    if (request === revision) previewing.value = false
  }
}

async function handleConfirmImport() {
  const file = preview.value?.file
  if (!file || file !== selectedFile.value || importing.value || report.value) return
  importing.value = true
  errorMessage.value = ''
  const request = revision
  try {
    const result = await importBackup(file)
    if (request !== revision) return
    if (!hasSummary(result)) {
      errorMessage.value = t('settings.backup.wizard.unconfirmed')
      preview.value = null
      emit('recheck')
      return
    }
    report.value = result
    emit('imported', result)
    await nextTick()
    heading.value?.focus()
  } catch (error) {
    if (request !== revision) return
    const status = error?.response?.status
    if (!status || status >= 500) {
      preview.value = null
      errorMessage.value = t('settings.backup.wizard.unconfirmed')
      emit('recheck')
    } else {
      errorMessage.value = failureText(error, 'importFailed')
    }
  } finally {
    importing.value = false
  }
}

function resetImport() {
  if (importing.value) return
  revision++
  previewing.value = false
  preview.value = null
  report.value = null
  selectedFile.value = null
  errorMessage.value = ''
  nextTick(() => picker.value?.focus({ preventScroll: true }))
}

onBeforeUnmount(() => { revision++ })
</script>

<style scoped>
.import-wizard {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.import-wizard p,
.import-stage h3 { margin: 0; }
.upload-hint,
.import-stage span { color: var(--color-text-secondary); }
.import-error { color: var(--color-danger-text); }
.import-stage h3 {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  scroll-margin-top: 90px;
  outline: none;
}

.import-stage span,
.file-picker span:last-child {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.dropzone {
  display: grid;
  justify-items: center;
  min-width: 0;
  padding: var(--space-3);
  border: 1px dashed var(--color-border-strong);
  border-radius: var(--radius-lg);
}

.dropzone:hover,
.dropzone.active {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.file-picker {
  display: grid;
  gap: var(--space-1);
  justify-items: center;
  width: 100%;
  min-width: 0;
  border: 0;
  border-radius: var(--radius-md);
  padding: var(--space-4);
  font: inherit;
  color: var(--color-text-primary);
  background: transparent;
  cursor: pointer;
  overflow-wrap: anywhere;
}

.file-picker > * { pointer-events: none; }
.file-picker span:first-child {
  font-size: 1.5rem;
  color: var(--color-primary);
  margin-bottom: var(--space-1);
}

.import-actions {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
  justify-content: flex-end;
}
</style>
