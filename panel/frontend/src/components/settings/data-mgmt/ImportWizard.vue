<template>
  <div class="import-wizard">
    <BaseStepper
      :steps="stepperSteps"
      :current="currentStepId"
      :aria-label="t('settings.backup.wizard.stepperAria')"
    />

    <div class="import-wizard__body">
      <template v-if="importStep === 1">
        <div
          class="dropzone"
          :class="{ active: isDragging }"
          role="button"
          tabindex="0"
          data-testid="backup-dropzone"
          @click="fileInputRef?.click()"
          @keydown.enter.prevent="fileInputRef?.click()"
          @keydown.space.prevent="fileInputRef?.click()"
          @dragover.prevent="isDragging = true"
          @dragleave="isDragging = false"
          @drop.prevent="handleDrop"
        >
          <input
            ref="fileInputRef"
            type="file"
            accept=".tar.gz,.tgz,.gz,application/gzip"
            class="backup-file-input"
            data-testid="backup-file-input"
            @change="handleFileChange"
          >
          <div v-if="!selectedFileName" class="dropzone__placeholder">
            <span class="dropzone__icon" aria-hidden="true">
              <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8">
                <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                <polyline points="17 8 12 3 7 8" />
                <line x1="12" y1="3" x2="12" y2="15" />
              </svg>
            </span>
            <p class="dropzone__text">{{ t('settings.backup.wizard.dropPrompt') }}</p>
            <p class="dropzone__hint">{{ t('settings.backup.wizard.dropHint') }}</p>
          </div>
          <div v-else class="dropzone__file">
            <span class="dropzone__filename" data-testid="backup-selected-file">{{ selectedFileName }}</span>
            <button type="button" class="text-button" @click.stop="clearFile">
              {{ t('settings.backup.wizard.removeFile') }}
            </button>
          </div>
        </div>
        <div class="import-actions">
          <BaseButton
            variant="primary"
            :loading="previewing"
            :disabled="!selectedFileName"
            data-testid="backup-preview-btn"
            @click="handlePreview"
          >
            {{ previewing ? t('settings.backup.wizard.previewing') : t('settings.backup.wizard.previewBtn') }}
          </BaseButton>
        </div>
      </template>

      <template v-if="importStep === 2 && previewResult">
        <ImportPreview :preview-result="previewResult" />
        <div class="import-actions">
          <BaseButton variant="secondary" data-testid="backup-cancel-btn" @click="resetImport">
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

      <template v-if="importStep === 3 && importResult">
        <ImportReport :import-result="importResult" />
        <div class="import-actions import-actions--center">
          <BaseButton variant="secondary" data-testid="backup-done-btn" @click="resetImport">
            {{ t('settings.backup.wizard.doneBtn') }}
          </BaseButton>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton, BaseStepper } from '../../base'
import { importBackup, importBackupPreview } from '../../../api'
import { messageStore } from '../../../stores/messages'
import { useI18n } from '../../../i18n'
import ImportPreview from './ImportPreview.vue'
import ImportReport from './ImportReport.vue'

const emit = defineEmits(['imported'])

const { t } = useI18n()

const importStep = ref(1)
const previewing = ref(false)
const importing = ref(false)
const previewResult = ref(null)
const importResult = ref(null)
const selectedFileName = ref('')
const fileInputRef = ref(null)
const isDragging = ref(false)
let selectedFile = null

const stepperSteps = computed(() => [
  { id: 'upload', label: t('settings.backup.wizard.stepUpload') },
  { id: 'preview', label: t('settings.backup.wizard.stepPreview') },
  { id: 'report', label: t('settings.backup.wizard.stepReport') }
])

const currentStepId = computed(() => {
  if (importStep.value === 2) return 'preview'
  if (importStep.value === 3) return 'report'
  return 'upload'
})

function handleFileChange(event) {
  const file = event.target.files?.[0]
  if (!file) return
  selectedFile = file
  selectedFileName.value = file.name
  importStep.value = 1
}

function handleDrop(event) {
  isDragging.value = false
  const file = event.dataTransfer?.files?.[0]
  if (file) {
    selectedFile = file
    selectedFileName.value = file.name
    importStep.value = 1
  }
}

function clearFile() {
  selectedFile = null
  selectedFileName.value = ''
  if (fileInputRef.value) fileInputRef.value.value = ''
}

async function handlePreview() {
  if (!selectedFile) return
  previewing.value = true
  try {
    previewResult.value = await importBackupPreview(selectedFile)
    importStep.value = 2
  } catch (error) {
    messageStore.error(error, t('settings.backup.wizard.previewFailed'))
  } finally {
    previewing.value = false
  }
}

async function handleConfirmImport() {
  if (!selectedFile) return
  importing.value = true
  try {
    importResult.value = await importBackup(selectedFile)
    messageStore.success(t('settings.backup.wizard.importSuccess'))
    importStep.value = 3
    emit('imported', importResult.value)
  } catch (error) {
    importResult.value = null
    messageStore.error(error, t('settings.backup.wizard.importFailed'))
  } finally {
    importing.value = false
  }
}

function resetImport() {
  importStep.value = 1
  previewResult.value = null
  importResult.value = null
  selectedFile = null
  selectedFileName.value = ''
  if (fileInputRef.value) fileInputRef.value.value = ''
}
</script>

<style scoped>
.import-wizard {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.import-wizard__body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.dropzone {
  border: 1.5px dashed var(--color-border-strong);
  border-radius: var(--radius-xl);
  padding: var(--space-8) var(--space-5);
  text-align: center;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default);
  background: var(--color-bg-subtle);
}

.dropzone:hover,
.dropzone.active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.dropzone:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.dropzone__placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-2);
}

.dropzone__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
}

.dropzone__text {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  margin: 0;
}

.dropzone__hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  margin: 0;
}

.dropzone__file {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
}

.dropzone__filename {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  word-break: break-all;
}

.backup-file-input {
  display: none;
}

.text-button {
  background: none;
  border: none;
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  padding: 0;
  font-family: inherit;
  flex-shrink: 0;
}

.text-button:hover {
  text-decoration: underline;
}

.import-actions {
  display: flex;
  gap: var(--space-2-5);
  flex-wrap: wrap;
  justify-content: flex-end;
}

.import-actions--center {
  justify-content: center;
}
</style>
