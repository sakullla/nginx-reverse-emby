<template>
  <div class="import-wizard">
    <ol class="restore-steps" :aria-label="t('settings.backup.wizard.restoreFlow')">
      <li
        v-for="(key, i) in ['file', 'review', 'results']"
        :key="key"
        :class="{ completed: stage > i }"
        :aria-current="stage === i ? 'step' : undefined"
      >
        <span aria-hidden="true"><span v-if="stage > i" class="i-ph-check-bold" /><template v-else>{{ i + 1 }}</template></span>
        {{ t('settings.backup.wizard.' + key) }}
      </li>
    </ol>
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
        :class="{ active: dragging, selected: selectedFile }"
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
          <span :class="selectedFile ? 'i-ph-file-zip' : 'i-ph-file-arrow-up'" aria-hidden="true"></span>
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
    </template>
    <div v-if="errorMessage" ref="errorNotice" class="import-error" role="alert" tabindex="-1">
      {{ errorMessage }}
    </div>
    <details v-if="failure" class="import-attempt" data-testid="backup-failure-report">
      <summary>{{ t(failure.unknown ? 'settings.backup.wizard.pendingDetails' : 'settings.backup.wizard.failureDetails') }}</summary>
      <p>
        {{ t(failure.preview ? 'settings.backup.wizard.previewStep' : 'settings.backup.wizard.writeStep') }}
        · {{ formatPanelDateTime(failure.at) }} · {{ panelTimeZone }}
        <span v-if="failure.status"> · HTTP {{ failure.status }}</span>
      </p>
      <p>{{ t('settings.backup.wizard.' + failure.hint) }}</p>
      <template v-if="failure.previous">
        <h4>{{ t('settings.backup.wizard.lastPreview') }}</h4>
        <ImportSummary :result="failure.previous" preview />
      </template>
    </details>
    <template v-if="!preview">
      <div v-if="selectedFile" class="import-actions">
        <small class="import-reassurance">{{ t('settings.backup.wizard.noWrite') }}</small>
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
      <div class="import-stage" :class="{ 'is-report': report }">
        <h3 ref="heading" tabindex="-1">
          <span v-if="report" class="i-ph-check-circle-fill" aria-hidden="true" />
          {{ t(report ? 'settings.backup.wizard.stepReport' : 'settings.backup.wizard.stepPreview') }}
        </h3>
        <span><bdi>{{ preview.file.name }}</bdi> · {{ formatBytes(preview.file.size) }}</span>
      </div>
      <ImportSummary :key="report ? 'report' : 'preview'" :result="report || preview.result" :preview="!report" />
      <div v-if="report" class="import-actions">
        <BaseButton variant="secondary" data-testid="backup-done-btn" @click="resetImport">
          {{ t('settings.backup.wizard.doneBtn') }}
        </BaseButton>
      </div>
      <div v-else-if="nothingToRestore" class="import-actions import-actions--review">
        <p class="import-reassurance" role="status">{{ t('settings.backup.wizard.nothingToRestore') }}</p>
        <BaseButton variant="secondary" data-testid="backup-cancel-btn" @click="resetImport">
          {{ t('settings.backup.wizard.useAnother') }}
        </BaseButton>
        <BaseButton variant="secondary" data-testid="backup-recheck-btn" @click="checkAgain">
          {{ t('settings.backup.wizard.checkAgain') }}
        </BaseButton>
      </div>
      <div v-else class="import-actions import-actions--review">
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
import { computed, nextTick, onBeforeUnmount, ref, shallowRef } from 'vue'
import { BaseButton } from '../../base'
import { importBackup, importBackupPreview } from '../../../api'
import { formatBytes } from '../../../utils/trafficStats'
import { formatPanelDateTime, panelTimeZone } from '../../../utils/panelDateTime'
import { redactText } from '../../../utils/redactText'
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
const nothingToRestore = computed(() => {
  const counts = preview.value?.result.summary.imported
  return counts && !Object.values(counts).some(value => Number(value) > 0)
})
const stage = computed(() => report.value ? 2 : preview.value ? 1 : 0)
const selectedFile = shallowRef(null)
const errorMessage = ref('')
const errorNotice = ref(null)
const failure = shallowRef(null)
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
  const reason = redactText(error?.response?.data?.message || error?.message)
  return [t('settings.backup.wizard.' + key), reason].filter(Boolean).join(' · ')
}

function recordFailure(phase, error) {
  const status = error?.response?.status
  const isPreview = phase === 'preview'
  // A lost response doesn't establish whether the write was applied. Never
  // display the previous preview as a restore report or reuse it for retry.
  const unknown = !isPreview && (!status || status >= 500 || status === 408)
  failure.value = {
    preview: isPreview,
    status,
    unknown,
    at: new Date().toISOString(),
    hint: isPreview ? 'previewOnly' : unknown ? 'noResult' : 'declined',
    previous: unknown ? preview.value?.result : null
  }
  if (unknown) {
    errorMessage.value = t('settings.backup.wizard.unconfirmed')
    preview.value = null
    emit('recheck')
  } else {
    errorMessage.value = failureText(error, isPreview ? 'previewFailed' : 'importFailed')
  }
  nextTick(() => errorNotice.value?.focus())
}

function hasSummary(result) {
  const counts = result?.summary?.imported
  if (result?.ok === false || !counts || typeof counts !== 'object' || Array.isArray(counts)) return false
  const values = Object.values(counts)
  return values.length > 0 && values.every(value => Number.isSafeInteger(value) && value >= 0)
}

async function handlePreview() {
  const file = selectedFile.value
  if (!file || previewing.value || preview.value) return
  const request = ++revision
  errorMessage.value = ''
  failure.value = null
  previewing.value = true
  try {
    const result = await importBackupPreview(file)
    if (request !== revision || file !== selectedFile.value) return
    if (!hasSummary(result)) {
      recordFailure('preview')
      return
    }
    preview.value = { file, result }
    await nextTick()
    heading.value?.focus()
  } catch (error) {
    if (request === revision) recordFailure('preview', error)
  } finally {
    if (request === revision) previewing.value = false
  }
}

function checkAgain() {
  if (!nothingToRestore.value || importing.value || report.value) return
  preview.value = null
  handlePreview()
}

async function handleConfirmImport() {
  const file = preview.value?.file
  if (!file || file !== selectedFile.value || importing.value || report.value || nothingToRestore.value) return
  importing.value = true
  errorMessage.value = ''
  failure.value = null
  const request = revision
  try {
    const result = await importBackup(file)
    if (request !== revision) return
    if (!hasSummary(result)) {
      recordFailure('write')
      return
    }
    report.value = result
    emit('imported', result)
    await nextTick()
    heading.value?.focus()
  } catch (error) {
    if (request === revision) recordFailure('write', error)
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
  failure.value = null
  selectedFile.value = null
  errorMessage.value = ''
  nextTick(() => picker.value?.focus({ preventScroll: true }))
}

onBeforeUnmount(() => { revision++ })
</script>

<style scoped>
.import-wizard {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  container: backup-restore / inline-size;
  min-width: 0;
  font-size: var(--text-sm);
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.import-wizard p,
.import-stage h3 { margin: 0; }
.upload-hint,
.import-stage span { color: var(--color-text-secondary); }
.restore-steps {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.restore-steps li { display: flex; align-items: center; gap: var(--space-1-5); }
.restore-steps li:not(:last-child) { flex: 1; }
.restore-steps li:not(:last-child)::after { content: ''; height: 1px; background: var(--color-border-default); flex: 1; }
.restore-steps li > span {
  display: grid;
  place-items: center;
  width: 1.625rem;
  height: 1.625rem;
  border-radius: 50%;
  font-weight: var(--font-semibold);
  background: var(--color-bg-sunken);
}
.restore-steps li[aria-current] { color: var(--color-primary); font-weight: var(--font-semibold); }
.restore-steps li[aria-current] > span { color: var(--color-button-ink); background: var(--color-button-bg); }
.restore-steps li.completed > span { color: var(--color-success-text); background: var(--color-success-soft); }
.import-error { color: var(--color-danger-text); border-radius: var(--radius-md); background: var(--color-danger-soft); padding: var(--space-2) var(--space-3); }
.import-stage.is-report h3 { display: flex; gap: var(--space-1-5); align-items: center; }
.import-stage.is-report h3 > span { font-size: 1.25rem; color: var(--color-success-text); }
.import-reassurance { color: var(--color-text-secondary); margin-right: auto; align-self: center; font-size: var(--text-xs); }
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

.import-attempt {
  border-block: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}
.import-attempt summary {
  cursor: pointer;
  color: var(--color-primary);
  padding-block: var(--space-3);
  font-weight: var(--font-medium);
}
.import-attempt summary:focus-visible { outline: 2px solid var(--color-focus-ring); }
.import-attempt p { margin: 0 0 var(--space-2); }
.import-attempt h4 { margin-block: var(--space-3) var(--space-2); color: var(--color-text-primary); }

.dropzone {
  display: grid;
  justify-items: center;
  min-width: 0;
  padding: var(--space-3);
  background: var(--color-bg-subtle);
  border: 1px dashed var(--color-border-strong);
  border-radius: var(--radius-lg);
}

.dropzone.selected { border-style: solid; border-color: var(--color-primary-300); }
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
  font-size: 2rem;
  color: var(--color-primary);
  margin-bottom: var(--space-1);
}

.import-actions {
  display: flex;
  gap: var(--space-2);
  flex-wrap: wrap;
  justify-content: flex-end;
}
.file-picker:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.import-actions--review > .import-reassurance {
  flex: 1 1 15rem;
  align-self: center;
  margin: 0;
}

.import-actions--review {
  background: var(--color-bg-surface);
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-3);
}
@container backup-restore (max-width: 29rem) {
  .import-actions:not(.import-actions--review) > .btn { flex: 1 0 100%; justify-content: center; }
  .import-actions--review > .btn { flex: 1 1 auto; }
  .restore-steps, .restore-steps li { gap: var(--space-1); }
  .restore-steps li > span { width: 1.375rem; height: 1.375rem; }
  .file-picker { padding: var(--space-3); }
}
</style>
