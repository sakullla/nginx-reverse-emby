<template>
  <BaseModal
    :model-value="modelValue"
    :title="modalTitle"
    :subtitle="modalSubtitle"
    size="md"
    show-footer
    :prevent-close="loading"
    data-test="service-confirm-save-modal"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="svc-confirm" data-testid="service-confirm-save-content">
      <dl v-if="isCreate" class="svc-confirm__summary" data-testid="confirm-create-summary">
        <div
          v-for="item in summary"
          :key="item.key"
          class="svc-confirm__summary-row"
          :class="{ 'svc-confirm__summary-row--warning': item.warning }"
          :data-summary-key="item.key"
        >
          <dt>
            <span v-if="item.warning" class="i-ph-warning" aria-hidden="true"></span>
            <span v-else-if="item.key === 'mapping'" class="i-ph-flow-arrow" aria-hidden="true"></span>
            {{ item.label }}
          </dt>
          <dd :class="{ 'svc-confirm__mono': item.mono }">
            {{ item.value || '—' }}
            <details v-if="item.targets?.length > 1" class="svc-confirm__targets">
              <summary>{{ t('serviceWizard.workbench.confirmBackends', { count: item.targets.length }) }}</summary>
              <ol>
                <li v-for="(target, index) in item.targets" :key="index">{{ target }}</li>
              </ol>
            </details>
          </dd>
        </div>
      </dl>

      <template v-else>
        <p v-if="conflict" class="svc-confirm__notice" role="alert" data-testid="workbench-check-error">
          {{ t(chooseBackends ? 'serviceWizard.workbench.conflictChoice' : 'serviceWizard.workbench.conflictReview') }}
        </p>
        <BaseCallout v-else-if="diff.hasNodeMove" tone="warning" compact data-testid="confirm-entry-move-notice">
          {{ t('serviceFields.editor.diff.entryChangeNotice') }}
        </BaseCallout>
        <BaseCallout
          v-else-if="diff.hasEntryChange || diff.hasPublicAddressChange"
          tone="info"
          compact
          data-testid="confirm-entry-change-notice"
        >
          {{ t('serviceFields.editor.diff.sameNodeEntryNotice') }}
        </BaseCallout>

        <fieldset v-if="!conflict && diff.hasNodeMove" class="svc-cutover" data-testid="confirm-cutover-picker">
          <legend>{{ t('serviceFields.editor.cutover.title') }}</legend>
          <p class="svc-confirm__note">{{ t('serviceFields.editor.cutover.desc') }}</p>
          <label
            v-for="option in ['replace', 'parallel']"
            :key="option"
            class="svc-cutover__option"
            :class="{ 'svc-cutover__option--selected': cutoverMode === option }"
          >
            <input
              type="radio"
              name="cutover-mode"
              :checked="cutoverMode === option"
              :disabled="loading"
              :data-testid="'cutover-' + option + '-radio'"
              @change="$emit('update:cutoverMode', option)"
            >
            <span>
              <strong>{{ t('serviceFields.editor.cutover.' + option) }}</strong>
              <span class="svc-confirm__note">{{ t('serviceFields.editor.cutover.' + option + 'Desc') }}</span>
            </span>
          </label>
        </fieldset>

        <ServiceChangeList :changes="changes" :draft="Boolean(conflict)" data-testid="confirm-human-changes" />
        <p v-if="!conflict && diff.isMetaOnly" class="svc-confirm__note" data-testid="confirm-meta-only-note">
          {{ t('serviceFields.editor.diff.metaOnlyNotice') }}
        </p>
      </template>

      <BaseCallout v-if="checkError && !conflict" tone="warning" role="alert" data-testid="workbench-check-error">
        {{ checkError }}
        <RouterLink
          v-if="checkServiceId"
          class="svc-confirm__owner"
          :to="{ name: 'service-detail', params: { id: checkServiceId } }"
          target="_blank"
          rel="noopener noreferrer"
          data-testid="workbench-conflict-service"
        >
          {{ t('serviceWizard.workbench.occupied.open', { id: checkServiceId }) }}
          <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
        </RouterLink>
      </BaseCallout>
      <div v-else-if="checking" class="svc-confirm__checking" role="status">
        <span class="i-ph-circle-notch" aria-hidden="true" />
        {{ t('serviceWizard.workbench.checkingImpact') }}
      </div>
      <ServiceImpact v-else-if="!conflict" :impact="impact" :agents="agents" />
    </div>

    <template #footer>
      <BaseButton :variant="conflict && chooseBackends ? 'ghost' : 'secondary'" :disabled="loading" @click="$emit('update:modelValue', false)">
        {{ t('common.cancel') }}
      </BaseButton>
      <template v-if="conflict && chooseBackends">
        <BaseButton variant="secondary" data-testid="choose-backends-latest" @click="$emit('rebase', 'latest')">
          {{ t('serviceWizard.workbench.useLatest') }}
        </BaseButton>
        <BaseButton variant="secondary" data-testid="choose-backends-draft" @click="$emit('rebase', 'draft')">
          {{ t('serviceWizard.workbench.useDraft') }}
        </BaseButton>
      </template>
      <BaseButton v-else-if="conflict" data-testid="review-latest" @click="$emit('rebase')">
        {{ t('serviceWizard.workbench.mergeReview') }}
      </BaseButton>
      <BaseButton
        v-else-if="checkError && !conflict"
        variant="primary"
        :disabled="checking"
        data-testid="retry-workbench-check"
        @click="checkField ? $emit('fix-field') : $emit('retry')"
      >
        {{ checkField ? t('serviceWizard.workbench.fixField') : t('common.retry') }}
      </BaseButton>
      <BaseButton
        v-else
        variant="primary"
        :loading="loading || checking"
        :disabled="Boolean(checkError) || checking || (!isCreate && !diff.hasChanges)"
        data-testid="confirm-save-btn"
        @click="$emit('confirm')"
      >
        {{ isCreate ? t('serviceWizard.actions.confirmPublish') : t('serviceFields.common.confirmSave') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ServiceChangeList from '../editor/ServiceChangeList.vue'
import ServiceImpact from '../editor/ServiceImpact.vue'
import { BaseButton, BaseCallout, BaseModal } from '../../base'
import { buildHumanReadableChanges } from '../editor/serviceDiff'
import { useI18n } from '../../../i18n'

const props = defineProps({
  impact: Object,
  checking: Boolean,
  checkError: String,
  checkField: String,
  checkServiceId: String,
  conflict: Array,
  chooseBackends: Boolean,
  modelValue: { type: Boolean, required: true },
  // create: what will be published (summary); edit: what changes (diff).
  mode: { type: String, default: 'edit' },
  summary: { type: Array, default: () => [] },
  diff: {
    type: Object,
    default: () => ({ changes: [], hasChanges: false, hasEntryChange: false, hasNodeMove: false, requiresConfirm: false, isMetaOnly: false })
  },
  agents: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  cutoverMode: { type: String, default: 'replace' },
  loading: { type: Boolean, default: false }
})

defineEmits(['update:modelValue', 'update:cutoverMode', 'confirm', 'rebase', 'retry', 'fix-field'])

const { t } = useI18n()

const isCreate = computed(() => props.mode === 'create')

const modalTitle = computed(() => {
  if (props.conflict) return t(props.chooseBackends ? 'serviceWizard.workbench.backendConflictTitle' : 'serviceWizard.workbench.conflictTitle')
  if (isCreate.value) return t('serviceWizard.workbench.confirmCreateTitle')
  if (props.diff?.hasNodeMove) return t('serviceFields.editor.confirm.nodeMoveTitle')
  if (props.diff?.hasEntryChange || props.diff?.hasPublicAddressChange) return t('serviceFields.editor.confirm.title')
  return t('serviceFields.editor.confirm.changesTitle')
})

const modalSubtitle = computed(() => {
  if (props.conflict) return ''
  if (isCreate.value) return t('serviceWizard.workbench.confirmCreateSubtitle')
  if (props.diff?.hasNodeMove) return ''
  if (props.diff?.hasEntryChange || props.diff?.hasPublicAddressChange) return t('serviceFields.editor.confirm.subtitle')
  return ''
})

const changes = computed(() => props.conflict || (
  buildHumanReadableChanges(props.diff, {
    t,
    agents: props.agents,
    egressProfiles: props.egressProfiles
  })
))
</script>

<style scoped>
.svc-confirm__owner {
  display: flex;
  align-items: center;
  width: fit-content;
  gap: var(--space-1);
  min-height: 1.75rem;
  color: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-underline-offset: 0.15em;
}

.svc-confirm__checking {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.svc-confirm__checking > span {
  color: var(--color-primary);
  animation: checking-impact 850ms linear infinite;
}

@keyframes checking-impact { to { transform: rotate(360deg); } }

.svc-confirm {
  overflow-wrap: anywhere;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.svc-confirm__notice, .svc-confirm__note {
  display: block;
  margin: 0;
  color: var(--color-text-secondary);
}

.svc-confirm__note { font-size: var(--text-xs); }

.svc-cutover {
  border: 0;
  min-width: 0;
  margin: 0;
  padding: 0;
}

.svc-cutover legend {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  padding: 0;
}

.svc-cutover__option {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  margin-top: var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  padding: var(--space-2-5) var(--space-3);
  cursor: pointer;
}

.svc-cutover__option:hover {
  border-color: var(--color-primary-300);
}

.svc-cutover__option--selected,
.svc-cutover__option--selected:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.svc-cutover__option--selected strong { color: var(--color-primary); }

.svc-cutover__option input {
  width: 1rem;
  height: 1rem;
  margin: 0.2em 0 0;
  accent-color: var(--color-primary);
  flex: none;
}

.svc-confirm__summary {
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-confirm__summary-row {
  display: grid;
  grid-template-columns: minmax(5rem, 26%) minmax(0, 1fr);
  gap: var(--space-3);
}

.svc-confirm__summary-row + .svc-confirm__summary-row { margin-top: var(--space-2-5); }
.svc-confirm dt { color: var(--color-text-secondary); }
.svc-confirm dd { min-width: 0; margin: 0; color: var(--color-text-primary); }
.svc-confirm__mono { font-family: var(--font-mono); }

.svc-confirm__summary-row:is([data-summary-key="mapping"], [data-summary-key="address"], .svc-confirm__summary-row--warning) {
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  padding: var(--space-3);
  background: var(--color-primary-50);
  border: 1px solid var(--color-primary-200);
  border-radius: var(--radius-lg);
}

.svc-confirm__summary-row:is([data-summary-key="mapping"], [data-summary-key="address"]) dt {
  display: flex;
  gap: var(--space-1-5);
  align-items: center;
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.svc-confirm__summary-row:is([data-summary-key="mapping"], [data-summary-key="address"]) dd {
  font-weight: var(--font-semibold);
  text-wrap: pretty;
}

.svc-confirm__summary-row.svc-confirm__summary-row--warning {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
}

.svc-confirm__summary-row--warning dt {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  font-weight: var(--font-semibold);
  color: var(--color-warning-text);
}

.svc-confirm__targets {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-confirm__targets summary {
  cursor: pointer;
  color: var(--color-primary);
  padding-top: var(--space-1);
  line-height: 2;
}

.svc-confirm__targets ol {
  padding-inline-start: var(--space-5);
  margin: var(--space-1) 0 0;
  font-family: var(--font-mono);
  line-height: 1.8;
}

.svc-confirm :deep(.impact) {
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-3);
}

@media (max-width: 480px) {
  .svc-confirm__summary-row { grid-template-columns: minmax(0, 1fr); gap: 2px; }
}
</style>
