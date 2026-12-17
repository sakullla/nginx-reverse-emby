<template>
  <div class="svc-field-stack" data-testid="service-policy-logging-field">
    <template v-if="showPolicy">
      <BaseField
        :label="t('serviceFields.policyLogging.policyIdLabel')"
        :description="t('serviceFields.policyLogging.policyIdDesc')"
        :error="policyIdError"
        :learn-more-href="SERVICE_DOC_LINKS.plugins"
        optional
      >
        <BaseInput
          v-model="draft.policy_ref_id"
          mono
          :placeholder="t('serviceFields.policyLogging.policyIdPlaceholder')"
          data-testid="policy-ref-id-input"
        />
      </BaseField>

      <BaseField
        v-if="draft.policy_ref_id"
        :label="t('serviceFields.policyLogging.policyOverlayLabel')"
        :description="t('serviceFields.policyLogging.policyOverlayDesc')"
        :error="overlayError || errors['policy_ref.overlay']"
        optional
      >
        <textarea
          v-model="draft.policy_ref_overlay_text"
          class="svc-textarea"
          rows="3"
          :placeholder="t('serviceFields.policyLogging.policyOverlayPlaceholder')"
          :aria-invalid="(overlayError || errors['policy_ref.overlay']) ? 'true' : undefined"
          data-testid="policy-ref-overlay-textarea"
        />
      </BaseField>
    </template>

    <template v-if="showAccessLog">
      <BaseField
        :label="t('serviceFields.policyLogging.accessLogLabel')"
        :description="t('serviceFields.policyLogging.accessLogDesc')"
        :learn-more-href="SERVICE_DOC_LINKS.observability"
      >
        <BaseSegmented
          v-model="draft.access_log_mode"
          :options="accessLogOptions"
          :aria-label="t('serviceFields.policyLogging.accessLogLabel')"
          data-testid="access-log-segmented"
        />
      </BaseField>
    </template>

    <template v-if="showTags">
      <BaseField
        :label="t('serviceFields.policyLogging.tagsLabel')"
        :description="t('serviceFields.policyLogging.tagsDesc')"
        optional
      >
        <BaseInput
          v-model="draft.tags_text"
          :placeholder="t('serviceFields.policyLogging.tagsPlaceholder')"
          data-testid="service-tags-input"
        />
      </BaseField>
    </template>

    <BaseCallout
      v-if="showLegacyUnmapped && hasLegacyUnmapped"
      tone="neutral"
      :title="t('serviceFields.policyLogging.legacyUnmappedTitle')"
      data-testid="legacy-unmapped-callout"
    >
      <p>{{ t('serviceFields.policyLogging.legacyUnmappedDesc') }}</p>
      <pre class="svc-legacy-pre">{{ legacyUnmappedText }}</pre>
    </BaseCallout>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseCallout, BaseField, BaseInput, BaseSegmented } from '../../base'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { parsePolicyOverlay } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  showPolicy: { type: Boolean, default: true },
  showAccessLog: { type: Boolean, default: true },
  showTags: { type: Boolean, default: true },
  showLegacyUnmapped: { type: Boolean, default: true }
})

const { t } = useI18n()

const accessLogOptions = computed(() => [
  { value: 'inherit', label: t('serviceFields.common.inherit') },
  { value: 'on', label: t('serviceFields.common.enabled') },
  { value: 'off', label: t('serviceFields.common.disabled') }
])

const overlayError = computed(() => {
  if (!props.draft.policy_ref_overlay_text?.trim()) return ''
  const parsed = parsePolicyOverlay(props.draft.policy_ref_overlay_text)
  return parsed.ok ? '' : t('serviceFields.policyLogging.policyOverlayInvalid')
})

const policyIdError = computed(() => {
  const err = props.errors?.policy_ref || ''
  if (!err) return ''
  if (overlayError.value && err === overlayError.value) return ''
  return err
})

const hasLegacyUnmapped = computed(() => (
  Boolean(props.draft.legacy_unmapped && Object.keys(props.draft.legacy_unmapped).length > 0)
))

const legacyUnmappedText = computed(() => (
  hasLegacyUnmapped.value ? JSON.stringify(props.draft.legacy_unmapped, null, 2) : ''
))
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
}

.svc-textarea {
  width: 100%;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.5;
  resize: vertical;
  box-sizing: border-box;
}

.svc-textarea:focus {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.svc-textarea[aria-invalid='true'] {
  border-color: var(--color-danger);
}

.svc-legacy-pre {
  margin: var(--space-2) 0 0;
  padding: var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  font-family: var(--font-mono);
  font-size: var(--text-2xs);
  overflow-x: auto;
  max-width: 100%;
}
</style>
