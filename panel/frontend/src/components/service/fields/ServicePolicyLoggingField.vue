<template>
  <div class="svc-field-stack" data-testid="service-policy-logging-field">
    <template v-if="showPolicy">
      <InlinePluginCapabilityCard
        :plugin-ids="capabilityPluginIds"
        :agent-id="resolvedAgentId"
        :extension-point="capabilityExtensionPoint"
        :title="t('serviceFields.policyLogging.visualTitle')"
        :description="t(draft.kind === 'port' ? 'serviceFields.policyLogging.portDesc' : 'serviceFields.policyLogging.visualDesc')"
        :model-value="policyCardModel"
        :allow-site-mode="canEditSiteMode"
        bindable
        compact
        @update:model-value="handlePolicyCardUpdate"
      />

      <div class="svc-manual-policy" data-testid="policy-manual-override">
        <button
          type="button"
          class="svc-manual-policy__trigger"
          :aria-expanded="manualOpen ? 'true' : 'false'"
          data-testid="policy-manual-override-toggle"
          @click="manualOpen = !manualOpen"
        >
          <span>{{ t('serviceFields.policyLogging.manualOverrideTitle') }}</span>
          <span
            class="svc-manual-policy__chevron"
            :class="{ 'svc-manual-policy__chevron--open': manualOpen }"
            aria-hidden="true"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="6 9 12 15 18 9" />
            </svg>
          </span>
        </button>

        <div v-show="manualOpen" class="svc-manual-policy__body" data-testid="policy-manual-override-panel">
          <ServiceField
            v-slot="{ id, describedBy }"
            :label="t('serviceFields.policyLogging.policyIdLabel')"
            :description="t('serviceFields.policyLogging.policyIdDesc')"
            :error="policyIdError"
            :learn-more-href="SERVICE_DOC_LINKS.plugins"
            optional
          >
            <BaseInput
              :id="id"
              :aria-describedby="describedBy"
              :model-value="draft.policy_ref_id"
              @update:model-value="updatePolicyId"
              mono
              :invalid="Boolean(policyIdError)"
              :placeholder="t('serviceFields.policyLogging.policyIdPlaceholder')"
              data-testid="policy-ref-id-input"
            />
          </ServiceField>

          <ServiceField
            v-slot="{ id, describedBy }"
            v-if="draft.policy_ref_id"
            :label="t('serviceFields.policyLogging.policyOverlayLabel')"
            :description="t('serviceFields.policyLogging.policyOverlayDesc')"
            :error="overlayError || errors['policy_ref.overlay']"
            optional
          >
            <textarea
              :id="id"
              :aria-describedby="describedBy"
              v-model="draft.policy_ref_overlay_text"
              class="svc-textarea"
              rows="3"
              :placeholder="t('serviceFields.policyLogging.policyOverlayPlaceholder')"
              :aria-invalid="(overlayError || errors['policy_ref.overlay']) ? 'true' : undefined"
              data-testid="policy-ref-overlay-textarea"
            />
          </ServiceField>
        </div>
      </div>
    </template>

    <template v-if="showAccessLog">
      <ServiceField
        v-slot="{ describedBy }"
        :label="t('serviceFields.policyLogging.accessLogLabel')"
        :description="t('serviceFields.policyLogging.accessLogDesc')"
        :learn-more-href="SERVICE_DOC_LINKS.observability"
      >
        <BaseSegmented
          :aria-describedby="describedBy"
          v-model="draft.access_log_mode"
          :options="accessLogOptions"
          :aria-label="t('serviceFields.policyLogging.accessLogLabel')"
          data-testid="access-log-segmented"
        />
      </ServiceField>
    </template>

    <template v-if="showTags">
      <ServiceField
        v-slot="{ describedBy }"
        :label="t('serviceFields.policyLogging.tagsLabel')"
        :description="t('serviceFields.policyLogging.tagsDesc')"
        optional
      >
        <ServiceTagsInput
          :aria-describedby="describedBy"
          v-model="draft.tags_text"
          role="group"
          :placeholder="t('serviceFields.policyLogging.tagsInputPlaceholder')"
        />
      </ServiceField>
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
import { computed, ref, watch } from 'vue'
import { BaseCallout, BaseInput, BaseSegmented } from '../../base'
import ServiceField from './ServiceField.vue'
import InlinePluginCapabilityCard from '../../plugins/InlinePluginCapabilityCard.vue'
import ServiceTagsInput from '../workbench/ServiceTagsInput.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { parsePolicyOverlay } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  entryAgentId: { type: String, default: '' },
  showPolicy: { type: Boolean, default: true },
  showAccessLog: { type: Boolean, default: true },
  showTags: { type: Boolean, default: true },
  showLegacyUnmapped: { type: Boolean, default: true }
})

const { t } = useI18n()

const resolvedAgentId = computed(() => (
  String(props.entryAgentId || props.draft?.entry_agent_id || '').trim()
))

const capabilityPluginIds = ['waf', 'rate-limit']

const capabilityExtensionPoint = computed(() => (
  props.draft?.kind === 'port' ? 'l4.accept' : 'http.request'
))

const policyCardModel = computed(() => {
  const id = String(props.draft?.policy_ref_id || '').trim()
  if (!id) return null
  const parsed = parsePolicyOverlay(props.draft?.policy_ref_overlay_text)
  return parsed.ok && parsed.value !== undefined
    ? { id, overlay: parsed.value }
    : { id }
})

function updatePolicyId(value) {
  const nextId = String(value || '')
  if (nextId.trim() !== String(props.draft.policy_ref_id || '').trim()) {
    props.draft.policy_ref_overlay_text = ''
  }
  props.draft.policy_ref_id = nextId
}

const canEditSiteMode = computed(() => {
  const original = props.draft?._original_policy_ref
  if (original && original.id === props.draft.policy_ref_id &&
    Object.keys(original).some((key) => key !== 'id' && key !== 'overlay')) return false
  return parsePolicyOverlay(props.draft?.policy_ref_overlay_text).ok
})

function handlePolicyCardUpdate(nextValue) {
  updatePolicyId(nextValue?.id)
  if (nextValue && Object.hasOwn(nextValue, 'overlay')) {
    props.draft.policy_ref_overlay_text = nextValue.overlay == null ? '' : JSON.stringify(nextValue.overlay, null, 2)
  }
}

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

function needsManualEditor(raw) {
  if (!String(raw || '').trim()) return false
  const { ok, value } = parsePolicyOverlay(raw)
  return !ok || !value || !['observe', 'deny', 'off'].includes(value.mode) || Object.keys(value).length !== 1
}

const manualOpen = ref(Boolean(
  needsManualEditor(props.draft?.policy_ref_overlay_text) ||
  props.errors?.policy_ref ||
  props.errors?.['policy_ref.overlay']
))

watch(
  () => [policyIdError.value, overlayError.value, props.errors?.['policy_ref.overlay'], props.draft?.policy_ref_overlay_text],
  ([idErr, ovErr, serverOvErr, overlayText]) => {
    if (idErr || ovErr || serverOvErr || needsManualEditor(overlayText)) {
      manualOpen.value = true
    }
  }
)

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

.svc-manual-policy {
  display: grid;
  gap: var(--space-2-5);
  padding-block: var(--space-1);
  min-width: 0;
}

.svc-manual-policy__trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-align: left;
  cursor: pointer;
}

.svc-manual-policy__trigger:hover {
  color: var(--color-text-primary);
}

.svc-manual-policy__chevron {
  display: inline-flex;
  transition: transform var(--duration-fast) var(--ease-default);
}

.svc-manual-policy__chevron--open {
  transform: rotate(180deg);
}

.svc-manual-policy__body {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-2);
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
