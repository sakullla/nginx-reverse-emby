<template>
  <BaseModal
    :model-value="modelValue"
    :title="modalTitle"
    :subtitle="modalSubtitle"
    size="md"
    show-footer
    data-test="service-confirm-save-modal"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="svc-confirm" data-testid="service-confirm-save-content">
      <dl v-if="isCreate" class="svc-confirm__summary" data-testid="confirm-create-summary">
        <div
          v-for="item in summary"
          :key="item.key"
          class="svc-confirm__summary-row"
          :data-summary-key="item.key"
        >
          <dt>{{ item.label }}</dt>
          <dd :class="{ 'svc-confirm__mono': item.mono }">{{ item.value || '—' }}</dd>
        </div>
      </dl>

      <template v-else>
      <BaseCallout
        v-if="diff.hasNodeMove"
        tone="warning"
        compact
        data-testid="confirm-entry-move-notice"
      >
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

      <div v-if="diff.hasNodeMove" class="svc-confirm__cutover" data-testid="confirm-cutover-picker">
        <BaseField
          :label="t('serviceFields.editor.cutover.title')"
          :description="t('serviceFields.editor.cutover.desc')"
        >
          <div
            class="svc-cutover-options"
            role="radiogroup"
            :aria-label="t('serviceFields.editor.cutover.title')"
          >
            <button
              type="button"
              role="radio"
              class="svc-cutover-card"
              :class="{ 'svc-cutover-card--active': cutoverMode === 'replace' }"
              :aria-checked="cutoverMode === 'replace' ? 'true' : 'false'"
              data-testid="cutover-replace-radio"
              @click="$emit('update:cutoverMode', 'replace')"
            >
              <span class="svc-cutover-card__dot" aria-hidden="true" />
              <span class="svc-cutover-card__body">
                <span class="svc-cutover-card__title">{{ t('serviceFields.editor.cutover.replace') }}</span>
                <span class="svc-cutover-card__desc">{{ t('serviceFields.editor.cutover.replaceDesc') }}</span>
              </span>
            </button>

            <button
              type="button"
              role="radio"
              class="svc-cutover-card"
              :class="{ 'svc-cutover-card--active': cutoverMode === 'parallel' }"
              :aria-checked="cutoverMode === 'parallel' ? 'true' : 'false'"
              data-testid="cutover-parallel-radio"
              @click="$emit('update:cutoverMode', 'parallel')"
            >
              <span class="svc-cutover-card__dot" aria-hidden="true" />
              <span class="svc-cutover-card__body">
                <span class="svc-cutover-card__title">{{ t('serviceFields.editor.cutover.parallel') }}</span>
                <span class="svc-cutover-card__desc">{{ t('serviceFields.editor.cutover.parallelDesc') }}</span>
              </span>
            </button>
          </div>
        </BaseField>
      </div>

      <ul v-if="humanChanges.length" class="svc-confirm__list" data-testid="confirm-human-changes">
        <li
          v-for="item in humanChanges"
          :key="item.key"
          class="svc-confirm__row"
          :class="{ 'svc-confirm__row--high-risk': item.highRisk }"
          :data-change-key="item.key"
        >
          <div class="svc-confirm__row-head">
            <span class="svc-confirm__label">{{ item.label }}</span>
            <BaseBadge v-if="item.highRisk" tone="warning" size="sm">{{ t('serviceWizard.workbench.confirmHighRiskBadge') }}</BaseBadge>
          </div>
          <div class="svc-confirm__values">
            <span class="svc-confirm__before">{{ item.beforeText }}</span>
            <span class="svc-confirm__arrow i-ph-arrow-right" aria-hidden="true" />
            <span class="svc-confirm__after">{{ item.afterText }}</span>
          </div>
        </li>
      </ul>
      <div v-if="diff.isMetaOnly" class="svc-confirm__meta-note" data-testid="confirm-meta-only-note">
        <BaseBadge tone="success" size="sm">{{ t('serviceWizard.workbench.confirmMetaOnlyBadge') }}</BaseBadge>
        <span class="svc-confirm__note">{{ t('serviceFields.editor.diff.metaOnlyNotice') }}</span>
      </div>
      </template>
      <BaseCallout v-if="checkError" tone="warning" role="alert">
        {{ checkError }}
        <template v-if="conflict">
          <strong>{{ en ? 'Current → Draft' : '当前值 → 草稿' }}</strong>
          <div v-for="row in conflict" :key="row.key">{{ row.label }} · {{ row.beforeText }} → {{ row.afterText }}</div>
          <div v-if="chooseBackends" class="svc-confirm__choice">
            {{ en ? 'Backend edits conflict. Choose which values to keep. If the targets cannot be matched, the selected list replaces the other list.' : '后端修改存在冲突，请选择要保留的值。无法逐项对应时，将保留所选的整份列表。' }}
            <BaseButton variant="secondary" data-testid="choose-backends-latest" @click="$emit('rebase', 'latest')">
              {{ en ? 'Keep current backends' : '保留当前后端' }}
            </BaseButton>
            <BaseButton variant="secondary" data-testid="choose-backends-draft" @click="$emit('rebase', 'draft')">
              {{ en ? 'Keep draft backends' : '保留草稿后端' }}
            </BaseButton>
          </div>
          <div v-else>{{ en ? 'Keep edited fields on top of the latest version and review again.' : '只保留你改过的字段，合并最新配置后再次确认。' }}</div>
        </template>
      </BaseCallout>
      <div v-else-if="checking" role="status">{{ en ? 'Checking impact…' : '正在校验影响范围…' }}</div>
      <ServiceImpact v-else :impact="impact" />
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="loading" @click="$emit('update:modelValue', false)">
        {{ t('common.cancel') }}
      </BaseButton>
      <BaseButton v-if="conflict && !chooseBackends" variant="primary" data-testid="review-latest" @click="$emit('rebase')">
        {{ en ? 'Merge and review' : '合并并复核' }}
      </BaseButton>
      <BaseButton
        v-else-if="!conflict"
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
import ServiceImpact from '../editor/ServiceImpact.vue'
import { BaseBadge, BaseButton, BaseCallout, BaseField, BaseModal } from '../../base'
import { buildHumanReadableChanges } from '../editor/serviceDiff'
import { useI18n } from '../../../i18n'

const props = defineProps({
  impact: Object,
  checking: Boolean,
  checkError: String,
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

defineEmits(['update:modelValue', 'update:cutoverMode', 'confirm', 'rebase'])

const { t, isEnglish: en } = useI18n()

const isCreate = computed(() => props.mode === 'create')

const modalTitle = computed(() => {
  if (isCreate.value) return t('serviceWizard.workbench.confirmCreateTitle')
  if (props.diff?.hasNodeMove) return t('serviceFields.editor.confirm.nodeMoveTitle')
  if (props.diff?.hasEntryChange || props.diff?.hasPublicAddressChange) return t('serviceFields.editor.confirm.title')
  return t('serviceFields.editor.confirm.changesTitle')
})

const modalSubtitle = computed(() => {
  if (isCreate.value) return t('serviceWizard.workbench.confirmCreateSubtitle')
  if (props.diff?.hasNodeMove || props.diff?.hasEntryChange || props.diff?.hasPublicAddressChange) return t('serviceFields.editor.confirm.subtitle')
  return t('serviceFields.editor.confirm.changesSubtitle')
})

const humanChanges = computed(() => (
  buildHumanReadableChanges(props.diff, {
    t,
    agents: props.agents,
    egressProfiles: props.egressProfiles
  })
))
</script>

<style scoped>
.svc-confirm__choice {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-top: var(--space-2);
}

.svc-confirm {
  overflow-wrap: anywhere;
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-cutover-options {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.svc-cutover-card {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.svc-cutover-card:hover {
  border-color: var(--color-primary-300);
}

.svc-cutover-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.svc-cutover-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-cutover-card__dot {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  margin-top: 2px;
  border: 2px solid var(--color-border-strong);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  box-sizing: border-box;
}

.svc-cutover-card--active .svc-cutover-card__dot {
  border-color: var(--color-primary);
  border-width: 5px;
}

.svc-cutover-card__body {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-cutover-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-cutover-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.svc-confirm__summary {
  display: grid;
  margin: 0;
  padding: var(--space-1) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-confirm__summary-row {
  display: grid;
  grid-template-columns: minmax(6rem, 8.5rem) minmax(0, 1fr);
  gap: var(--space-3);
  padding: var(--space-2-5) 0;
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.svc-confirm__summary-row:last-child {
  border-bottom: 0;
}

.svc-confirm__summary-row dt {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  padding-top: 1px;
}

.svc-confirm__summary-row dd {
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  word-break: break-word;
}

.svc-confirm__summary-row[data-summary-key='mapping'] dd {
  font-weight: var(--font-semibold);
}

.svc-confirm__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.svc-confirm__meta-note {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.svc-confirm__row-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-confirm__note {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-confirm__list {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.svc-confirm__row {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-confirm__row--high-risk {
  border-color: color-mix(in srgb, var(--color-warning) 35%, var(--color-border-subtle));
  background: color-mix(in srgb, var(--color-warning-50) 65%, var(--color-bg-subtle));
}

.svc-confirm__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.svc-confirm__values {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  line-height: 1.45;
  word-break: break-word;
}

.svc-confirm__before {
  color: var(--color-text-tertiary);
  text-decoration: line-through;
}

.svc-confirm__arrow {
  flex-shrink: 0;
  width: 0.85rem;
  height: 0.85rem;
  color: var(--color-text-muted);
}

.svc-confirm__after {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

@media (max-width: 640px) {
  .svc-cutover-options {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-confirm__summary {
    padding: var(--space-1) var(--space-3);
  }

  .svc-confirm__summary-row {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
}
</style>
