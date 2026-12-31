<template>
  <div class="agent-ddns-form" :aria-busy="saving">
    <!-- Current DDNS status summary -->
    <div v-if="hasStatusInfo" class="agent-ddns-form__status" :data-tone="statusBadge.tone" data-testid="agent-ddns-form-status">
      <div class="agent-ddns-form__status-head">
        <span class="agent-ddns-form__status-dot" :class="statusIcon" aria-hidden="true"></span>
        <div class="agent-ddns-form__status-main">
          <div class="agent-ddns-form__status-title-row">
            <span class="agent-ddns-form__status-badge" data-testid="agent-ddns-form-status-badge">{{ status?.status ? statusBadge.label : t('agents.ddns.noStatus') }}</span>
            <span class="agent-ddns-form__status-domain" data-testid="agent-ddns-form-status-domain">{{ activeDomains }}</span>
          </div>
          <span v-if="lastSuccessText !== '—'" class="agent-ddns-form__status-updated" data-testid="agent-ddns-form-status-updated">
            {{ t('agents.ddns.statusUpdated', { time: lastSuccessText }) }}
          </span>
        </div>
      </div>
      <div v-if="status?.last_resolved_ipv4 || status?.last_resolved_ipv6" class="agent-ddns-form__status-ips">
        <span v-if="status?.last_resolved_ipv4" class="agent-ddns-form__status-ip" data-testid="agent-ddns-form-status-ipv4">
          <span class="agent-ddns-form__status-ip-label">IPv4</span>
          <span class="agent-ddns-form__status-ip-value">{{ status.last_resolved_ipv4 }}</span>
        </span>
        <span v-if="status?.last_resolved_ipv6" class="agent-ddns-form__status-ip" data-testid="agent-ddns-form-status-ipv6">
          <span class="agent-ddns-form__status-ip-label">IPv6</span>
          <span class="agent-ddns-form__status-ip-value">{{ status.last_resolved_ipv6 }}</span>
        </span>
      </div>
      <p v-if="errorText" class="agent-ddns-form__status-error" data-testid="agent-ddns-form-status-error">{{ errorText }}</p>
      <p v-if="nextRetry" class="agent-ddns-form__status-updated">{{ t('agents.ddns.retryAt', { time: nextRetry }) }}</p>
    </div>

    <section class="agent-ddns-form__panel">
      <!-- Master switch -->
      <label class="agent-ddns-form__switch">
        <span class="agent-ddns-form__switch-label">{{ t('agents.ddns.enableLabel') }}</span>
        <input
          :checked="modelValue.enabled"
          role="switch"
          :disabled="saving"
          class="agent-ddns-form__checkbox agent-ddns-form__checkbox--switch"
          type="checkbox"
          :aria-describedby="`${uid}-enable`"
          data-testid="agent-ddns-form-enabled"
          @change="updateField('enabled', $event.target.checked)"
        >
        <FieldHint class="agent-ddns-form__switch-hint" :id="`${uid}-enable`" :text="t('agents.ddns.enableHint')" :show="!modelValue.enabled && Boolean(modelValue.domain)" />
      </label>

      <fieldset class="agent-ddns-form__config" :disabled="saving || !modelValue.enabled" data-testid="agent-ddns-form-config">
        <label class="agent-ddns-form__field agent-ddns-form__field--domain">
          <span class="agent-ddns-form__label">{{ t('agents.ddns.domainLabel') }}</span>
          <textarea
            :value="modelValue.domain"
            class="agent-ddns-form__input agent-ddns-form__input--domains"
            rows="2"
            spellcheck="false"
            autocapitalize="off"
            :aria-invalid="domainMissing || undefined"
            :placeholder="t('agents.ddns.domainPlaceholder')"
            :aria-describedby="`${uid}-domain`"
            data-testid="agent-ddns-form-domain"
            @input="updateField('domain', $event.target.value)"
          ></textarea>
          <FieldHint :id="`${uid}-domain`" :text="t('agents.ddns.domainMultipleHelp')" data-testid="agent-ddns-form-domain-multiple" />
          <span v-if="domainMissing" role="alert" class="agent-ddns-form__hint" data-testid="agent-ddns-form-domain-required">
            {{ t('agents.ddns.domainRequired') }}
          </span>
        </label>

        <div class="agent-ddns-form__families">
          <div
            v-for="family in families"
            :key="family.key"
            class="agent-ddns-form__family"
            :data-testid="`agent-ddns-form-family-${family.key}`"
          >
            <label class="agent-ddns-form__check">
              <input
                :checked="modelValue[family.key].enabled"
                class="agent-ddns-form__checkbox"
                type="checkbox"
                :data-testid="`agent-ddns-form-${family.key}-enabled`"
                @change="updateFamily(family.key, 'enabled', $event.target.checked)"
              >
              <span class="agent-ddns-form__check-label">{{ family.label }}</span>
              <span class="agent-ddns-form__record">{{ family.record }}</span>
            </label>
            <div v-if="modelValue[family.key].enabled" class="agent-ddns-form__family-body">
              <div class="agent-ddns-form__field">
                <label :for="`agent-ddns-source-${family.key}`" class="agent-ddns-form__label">{{ t('agents.ddns.sourceLabel') }}</label>
                <BaseSelect
                  :id="`agent-ddns-source-${family.key}`"
                  :model-value="modelValue[family.key].source"
                  :name="`ddns-${family.key}-source`"
                  :aria-label="t('agents.ddns.sourceAria', { label: family.label })"
                  :disabled="saving || !modelValue.enabled"
                  :options="sourceOptions"
                  class="agent-ddns-form__select"
                  :data-testid="`agent-ddns-form-${family.key}-source`"
                  @update:model-value="updateFamily(family.key, 'source', $event)"
                />
              </div>
              <label v-if="modelValue[family.key].source === 'interface'" class="agent-ddns-form__field">
                <span class="agent-ddns-form__label">{{ t('agents.ddns.interfaceLabel') }}</span>
                <input
                  :value="modelValue[family.key].interface"
                  class="agent-ddns-form__input"
                  type="text"
                  :placeholder="t('agents.ddns.interfacePlaceholder')"
                  :aria-invalid="familyInterfaceMissing(family.key)"
                  autocomplete="off"
                  autocapitalize="off"
                  spellcheck="false"
                  :data-testid="`agent-ddns-form-${family.key}-interface`"
                  @input="updateFamily(family.key, 'interface', $event.target.value)"
                >
                <span
                  v-if="familyInterfaceMissing(family.key)"
                  class="agent-ddns-form__hint"
                  :data-testid="`agent-ddns-form-${family.key}-interface-required`"
                >{{ t('agents.ddns.interfaceRequired') }}</span>
              </label>
            </div>
          </div>
        </div>
        <div v-if="modelValue.enabled" class="ddns-preview" data-testid="ddns-preview">
          <div class="ddns-preview__head">
            <span class="i-ph-globe" aria-hidden="true"></span>
            <span v-if="!anyEnabled">{{ t('agents.ddns.noFamily') }}</span>
            <span v-else-if="domainMissing || interfaceMissing">{{ t('agents.ddns.incomplete') }}</span>
            <span v-else>{{ t('agents.ddns.preview', { domains: domains.length, count: recordCount }) }}</span>
          </div>
          <ul v-if="canSave && anyEnabled" class="ddns-preview__list">
            <li v-for="domain in domains" :key="domain">
              <code>{{ domain }}</code>
              <span v-if="modelValue.ipv4.enabled">A</span>
              <span v-if="modelValue.ipv6.enabled">AAAA</span>
            </li>
          </ul>
        </div>
      </fieldset>
    </section>

    <p class="agent-ddns-form__note">{{ t('agents.ddns.configModalSubtitle') }}</p>
    <InlinePluginCapabilityCard
      data-test="ddns-plugin-capabilities"
      :title="t('agents.ddns.pluginTitle')"
      :plugin-ids="DDNS_PLUGIN_IDS"
      compact
    />

    <div class="agent-ddns-form__footer">
      <p v-if="saveError" class="agent-ddns-form__save-error" role="alert">{{ saveError }}</p>
      <BaseButton
        variant="secondary"
        class="agent-ddns-form__cancel"
        :disabled="saving"
        data-testid="agent-ddns-form-cancel"
        @click="$emit('cancel')"
      >{{ t('agents.ddns.cancel') }}</BaseButton>
      <BaseButton
        variant="primary"
        class="agent-ddns-form__save"
        :loading="saving"
        :disabled="saving || !canSave"
        data-testid="agent-ddns-form-save"
        @click="$emit('save')"
      >{{ saving ? t('agents.ddns.saving') : t('agents.ddns.save') }}</BaseButton>
    </div>
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import { useI18n } from '../../i18n/index.js'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import FieldHint from '../base/FieldHint.vue'
import InlinePluginCapabilityCard from '../plugins/InlinePluginCapabilityCard.vue'
import { localizedDdnsStatusBadge } from './agentUpgrade.js'
import { splitDdnsDomains } from '../../utils/agentHelpers'
import { sanitizePluginText } from '../../api/pluginSecurity'

const { t, locale } = useI18n()
const uid = `agent-ddns-${useId()}`

const DDNS_PLUGIN_IDS = ['cloudflare-dns']

const sourceOptions = computed(() => [
  { value: 'public_api', label: t('agents.ddns.sourcePublicApi') },
  { value: 'interface', label: t('agents.ddns.sourceInterface') }
])

const props = defineProps({
  modelValue: { type: Object, required: true },
  saving: { type: Boolean, default: false },
  status: { type: Object, default: null },
  activeDomain: { type: String, default: '' },
  saveError: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'save', 'cancel'])

const families = [
  { key: 'ipv4', label: 'IPv4', record: 'A' },
  { key: 'ipv6', label: 'IPv6', record: 'AAAA' }
]

const anyEnabled = computed(() => !!(props.modelValue.ipv4?.enabled || props.modelValue.ipv6?.enabled))
// Same case folding, trailing-dot handling and de-duplication as ddnsDomains.
// Keep the user's actual text for editing and submission.
function recordNames(value) {
  return [...new Set(splitDdnsDomains(value).map(name => name.toLowerCase().replace(/\.+$/, '')).filter(Boolean))]
}

const domains = computed(() => recordNames(props.modelValue.domain))
const activeDomains = computed(() => recordNames(props.activeDomain).join(', '))
const recordCount = computed(() => domains.value.length * families.filter(({ key }) => props.modelValue[key].enabled).length)
const domainMissing = computed(() => props.modelValue.enabled && anyEnabled.value && !domains.value.length)
const interfaceMissing = computed(() => families.some(({ key }) => familyInterfaceMissing(key)))
const canSave = computed(() => !domainMissing.value && !interfaceMissing.value)

const statusBadge = computed(() => localizedDdnsStatusBadge(props.status?.status, t))
const hasStatusInfo = computed(() => !!(String(props.activeDomain || '').trim() || String(props.status?.status || '').trim()))
const statusIcon = computed(() => ({
  success: 'i-ph-check-circle', danger: 'i-ph-warning-circle', warning: 'i-ph-clock'
})[statusBadge.value.tone] || 'i-ph-globe')
const errorText = computed(() => {
  const message = String(props.status?.last_error || '').trim()
  if (message === 'ddns disabled by agent switch') return t('agents.ddns.enableHint')
  if (message === 'cloudflare token not configured') return t('agents.ddns.noProvider')
  return sanitizePluginText(message)
})

function formatTime(value) {
  const time = new Date(Number(value) * 1000)
  return time.getTime() > 0 ? time.toLocaleString(locale.value) : ''
}

const lastSuccessText = computed(() => formatTime(props.status?.last_success_at_unix) || '—')
const nextRetry = computed(() => props.status?.status === 'error' && formatTime(props.status.next_retry_at_unix))

function updateField(key, value) {
  emit('update:modelValue', { ...props.modelValue, [key]: value })
}

function updateFamily(family, key, value) {
  emit('update:modelValue', {
    ...props.modelValue,
    [family]: { ...props.modelValue[family], [key]: value }
  })
}

function familyInterfaceMissing(key) {
  const family = props.modelValue[key]
  return !!props.modelValue.enabled && !!family?.enabled && family.source === 'interface' && !String(family.interface || '').trim()
}
</script>

<style scoped>
.agent-ddns-form {
  container: ddns / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  line-height: 1.5;
  font-size: var(--text-sm);
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}
.agent-ddns-form :is(p, ul) { margin: 0; }
.agent-ddns-form__status {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}
.agent-ddns-form__status[data-tone="danger"] { background: var(--color-danger-soft); color: var(--color-danger-text); }
.agent-ddns-form__status[data-tone="success"] { background: var(--color-success-soft); color: var(--color-success-text); }
.agent-ddns-form__status-head, .agent-ddns-form__status-title-row {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  min-width: 0;
}
.agent-ddns-form__status-dot { flex: none; margin-top: 2px; font-size: var(--text-lg); }
.agent-ddns-form__status-title-row { flex-wrap: wrap; align-items: baseline; gap: var(--space-1) var(--space-2-5); }
.agent-ddns-form__status-badge { font-weight: var(--font-semibold); }
.agent-ddns-form__status-domain, .agent-ddns-form__status-ip-value {
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  user-select: all;
}
.agent-ddns-form__status-updated, .agent-ddns-form__note {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.agent-ddns-form__status-ips, .agent-ddns-form__status-ip {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1-5) var(--space-4);
  min-width: 0;
  font-size: var(--text-xs);
}
.agent-ddns-form__status-ip { gap: var(--space-1-5); }
.agent-ddns-form__status-error { font-size: var(--text-xs); white-space: pre-line; }
.agent-ddns-form__panel, .agent-ddns-form__config, .agent-ddns-form__family-body, .agent-ddns-form__field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-3);
  margin: 0;
  padding: 0;
  border: 0;
}
.agent-ddns-form__switch {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  cursor: pointer;
  min-height: 2.5rem;
}
.agent-ddns-form__switch-label, .agent-ddns-form__check-label {
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}
.agent-ddns-form__switch-hint { grid-column: 1 / -1; }
.agent-ddns-form__checkbox {
  flex-shrink: 0;
  margin: 0;
  width: 1.0625rem;
  height: 1.0625rem;
  accent-color: var(--color-primary);
  cursor: pointer;
}
.agent-ddns-form__checkbox--switch {
  appearance: none;
  display: inline-flex;
  align-items: center;
  padding: 3px;
  width: 2.625rem;
  height: 1.5rem;
  background: var(--color-switch-off);
  border-radius: var(--radius-full);
}
.agent-ddns-form__checkbox--switch::after {
  content: '';
  width: 1.125rem;
  height: 1.125rem;
  background: var(--color-switch-thumb);
  border-radius: 50%;
  box-shadow: var(--shadow-xs);
  transition: transform var(--duration-fast) var(--ease-default);
}
.agent-ddns-form__checkbox--switch:checked { background: var(--color-switch-on); }
.agent-ddns-form__checkbox--switch:checked::after { transform: translateX(100%); }
.agent-ddns-form__checkbox:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 3px; }
.agent-ddns-form__checkbox:disabled, .agent-ddns-form__config:disabled .agent-ddns-form__check { cursor: not-allowed; }
.agent-ddns-form__field { gap: var(--space-1-5); }
.agent-ddns-form__label { color: var(--color-text-secondary); font-weight: var(--font-medium); }
.agent-ddns-form__input {
  width: 100%;
  min-width: 0;
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  padding: var(--space-2) var(--space-3);
  font: var(--text-sm)/1.5 var(--font-mono);
  min-height: 2.5rem;
  box-sizing: border-box;
}
.agent-ddns-form__input:focus { outline: 0; border-color: var(--color-primary); box-shadow: var(--shadow-focus); }
.agent-ddns-form__input[aria-invalid="true"] { border-color: var(--color-danger); }
.agent-ddns-form__input:disabled {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  cursor: not-allowed;
}
.agent-ddns-form__input--domains {
  min-height: 4.125rem;
  field-sizing: content;
  max-height: min(12rem, 25dvh);
  resize: vertical;
}
.agent-ddns-form :deep(:is(input, button, textarea, summary, a)) { scroll-margin-block: var(--space-3) 5rem; }
.agent-ddns-form__families {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: start;
}
.agent-ddns-form__family {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  min-width: 0;
}
.agent-ddns-form__family:has(input:checked:enabled) {
  border-color: var(--color-primary-200);
  background: var(--color-primary-50);
}
.agent-ddns-form__check {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  min-height: 2.875rem;
  padding-inline: var(--space-3);
  cursor: pointer;
}
.agent-ddns-form__record, .ddns-preview__list span {
  font: var(--font-medium) var(--text-xs)/1.5 var(--font-mono);
  padding: 1px var(--space-1-5);
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  border-radius: var(--radius-sm);
}
.agent-ddns-form__record { margin-left: auto; }
.agent-ddns-form__config:disabled :is(.agent-ddns-form__record, .agent-ddns-form__check-label) {
  color: var(--color-text-secondary);
  background: transparent;
}
.agent-ddns-form__family-body { padding: 0 var(--space-3) var(--space-3); gap: var(--space-2); }
.agent-ddns-form__hint, .agent-ddns-form__save-error {
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}
.ddns-preview { display: grid; gap: var(--space-1-5); min-width: 0; }
.ddns-preview__head, .ddns-preview__list li {
  display: flex;
  gap: var(--space-1-5);
  align-items: center;
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.ddns-preview__head [aria-hidden] { font-size: 1rem; flex: none; color: var(--color-primary); }
.ddns-preview__list {
  display: grid;
  gap: var(--space-1-5);
  max-height: 8rem;
  overflow: auto;
  list-style: none;
  padding: 0;
}
.ddns-preview__list code { margin-right: auto; }
.ddns-preview__list span { flex: none; }
.agent-ddns-form__note {
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}
.agent-ddns-form__footer {
  position: sticky;
  z-index: 2;
  bottom: calc(-1 * var(--space-4));
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--modal-pad-block-footer, var(--space-3)) var(--modal-pad-inline, 0px);
  margin-inline: calc(-1 * var(--modal-pad-inline, 0px));
  margin-bottom: calc(-1 * var(--space-4));
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface-raised);
}
.agent-ddns-form__save-error { flex-basis: 100%; }
.agent-ddns-form__save { min-width: 5.75rem; }

@container ddns (width < 30rem) {
  .agent-ddns-form__families { grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
  .agent-ddns-form__footer > button { flex: 1; }
}
@media (pointer: coarse) {
  .agent-ddns-form__input { font-size: 1rem; }
}
@media (forced-colors: active) {
  .agent-ddns-form__checkbox--switch { appearance: auto; }
  .agent-ddns-form__checkbox--switch::after { display: none; }
}
</style>
