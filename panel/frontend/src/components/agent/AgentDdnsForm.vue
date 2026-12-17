<template>
  <div class="agent-ddns-form">
    <!-- Current DDNS status summary -->
    <div
      class="agent-ddns-form__status"
      :class="{ 'agent-ddns-form__status--empty': !hasStatusInfo }"
      data-testid="agent-ddns-form-status"
    >
      <template v-if="hasStatusInfo">
        <div class="agent-ddns-form__status-head">
          <span class="agent-ddns-form__status-dot" :data-tone="statusBadge.tone" aria-hidden="true" />
          <div class="agent-ddns-form__status-main">
            <div class="agent-ddns-form__status-title-row">
              <span class="agent-ddns-form__status-badge" data-testid="agent-ddns-form-status-badge">{{ statusBadge.label }}</span>
              <span class="agent-ddns-form__status-domain" data-testid="agent-ddns-form-status-domain">{{ activeDomain || '—' }}</span>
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
        <p v-if="status?.last_error" class="agent-ddns-form__status-error" data-testid="agent-ddns-form-status-error">{{ status.last_error }}</p>
      </template>
      <p v-else class="agent-ddns-form__status-empty" data-testid="agent-ddns-form-status-empty">
        {{ t('agents.ddns.statusEmpty') }}
      </p>
    </div>

    <section class="agent-ddns-form__panel">
      <!-- Master switch -->
      <label class="agent-ddns-form__switch">
        <span class="agent-ddns-form__switch-copy">
          <span class="agent-ddns-form__switch-label">{{ t('agents.ddns.enableLabel') }}</span>
          <span class="agent-ddns-form__switch-hint">{{ t('agents.ddns.enableHint') }}</span>
        </span>
        <input
          :checked="modelValue.enabled"
          class="agent-ddns-form__checkbox agent-ddns-form__checkbox--switch"
          type="checkbox"
          data-testid="agent-ddns-form-enabled"
          @change="updateField('enabled', $event.target.checked)"
        >
      </label>

      <fieldset class="agent-ddns-form__config" :disabled="!modelValue.enabled" data-testid="agent-ddns-form-config">
        <label class="agent-ddns-form__field agent-ddns-form__field--domain">
          <span class="agent-ddns-form__label">{{ t('agents.ddns.domainLabel') }}</span>
          <textarea
            :value="modelValue.domain"
            class="agent-ddns-form__input agent-ddns-form__input--domains"
            rows="2"
            :placeholder="t('agents.ddns.domainPlaceholder')"
            data-testid="agent-ddns-form-domain"
            @input="updateField('domain', $event.target.value)"
          ></textarea>
          <span class="agent-ddns-form__help" data-testid="agent-ddns-form-domain-multiple">
            {{ t('agents.ddns.domainMultipleHelp') }}
          </span>
          <span v-if="domainMissing" class="agent-ddns-form__hint" data-testid="agent-ddns-form-domain-required">
            {{ t('agents.ddns.domainRequired') }}
          </span>
        </label>

        <div class="agent-ddns-form__families">
          <div
            v-for="family in families"
            :key="family.key"
            class="agent-ddns-form__family"
            :class="{ 'agent-ddns-form__family--active': modelValue[family.key].enabled }"
            :data-testid="`agent-ddns-form-family-${family.key}`"
          >
            <div class="agent-ddns-form__family-head">
              <label class="agent-ddns-form__check">
                <input
                  :checked="modelValue[family.key].enabled"
                  class="agent-ddns-form__checkbox"
                  type="checkbox"
                  :data-testid="`agent-ddns-form-${family.key}-enabled`"
                  @change="updateFamily(family.key, 'enabled', $event.target.checked)"
                >
                <span class="agent-ddns-form__check-label">{{ t('agents.ddns.familyExtract', { label: family.label }) }}</span>
              </label>
              <span class="agent-ddns-form__family-tag">{{ family.short }}</span>
            </div>
            <div v-if="modelValue[family.key].enabled" class="agent-ddns-form__family-body">
              <div class="agent-ddns-form__field">
                <label :for="`agent-ddns-source-${family.key}`" class="agent-ddns-form__label">{{ t('agents.ddns.sourceLabel') }}</label>
                <BaseSelect
                  :id="`agent-ddns-source-${family.key}`"
                  :model-value="modelValue[family.key].source"
                  :name="`ddns-${family.key}-source`"
                  :aria-label="t('agents.ddns.sourceAria', { label: family.label })"
                  :disabled="!modelValue.enabled"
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
            <p v-else class="agent-ddns-form__family-idle">{{ t('agents.ddns.familyIdle') }}</p>
          </div>
        </div>
      </fieldset>
    </section>

    <InlinePluginCapabilityCard
      data-test="ddns-plugin-capabilities"
      :title="t('agents.ddns.pluginTitle')"
      :description="t('agents.ddns.pluginDesc')"
      :plugin-ids="DDNS_PLUGIN_IDS"
      compact
    />

    <div class="agent-ddns-form__footer">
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
import { computed } from 'vue'
import { useI18n } from '../../i18n/index.js'
import BaseButton from '../base/BaseButton.vue'
import BaseSelect from '../base/BaseSelect.vue'
import InlinePluginCapabilityCard from '../plugins/InlinePluginCapabilityCard.vue'
import { localizedDdnsStatusBadge } from './agentUpgrade.js'

const { t, locale } = useI18n()

const DDNS_PLUGIN_IDS = ['cloudflare-dns']

const sourceOptions = computed(() => [
  { value: 'public_api', label: t('agents.ddns.sourcePublicApi') },
  { value: 'interface', label: t('agents.ddns.sourceInterface') }
])

const props = defineProps({
  modelValue: { type: Object, required: true },
  saving: { type: Boolean, default: false },
  status: { type: Object, default: null },
  activeDomain: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'save', 'cancel'])

const families = [
  { key: 'ipv4', label: 'IPv4', short: 'A' },
  { key: 'ipv6', label: 'IPv6', short: 'AAAA' }
]

const anyEnabled = computed(() => !!(props.modelValue.ipv4?.enabled || props.modelValue.ipv6?.enabled))
const domainMissing = computed(() => !!props.modelValue.enabled && anyEnabled.value && !String(props.modelValue.domain || '').trim())
const interfaceMissing = computed(() => families.some(({ key }) => familyInterfaceMissing(key)))
const canSave = computed(() => !domainMissing.value && !interfaceMissing.value)

const statusBadge = computed(() => localizedDdnsStatusBadge(props.status?.status, t))
const hasStatusInfo = computed(() => !!(String(props.activeDomain || '').trim() || String(props.status?.status || '').trim()))
const lastSuccessText = computed(() => {
  const unix = Number(props.status?.last_success_at_unix)
  if (!unix) return '—'
  return new Date(unix * 1000).toLocaleString(locale.value)
})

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
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.agent-ddns-form__status {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 0.75rem 0.875rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.agent-ddns-form__status--empty {
  padding: 0.625rem 0.875rem;
}

.agent-ddns-form__status-head {
  display: flex;
  align-items: flex-start;
  gap: 0.625rem;
  min-width: 0;
}

.agent-ddns-form__status-main {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
  flex: 1;
}

.agent-ddns-form__status-title-row {
  display: flex;
  align-items: baseline;
  gap: 0.5rem;
  min-width: 0;
  flex-wrap: wrap;
}

.agent-ddns-form__status-badge {
  color: var(--color-text-primary);
  font-size: 0.8125rem;
  font-weight: 650;
  line-height: 1.35;
  flex-shrink: 0;
}

.agent-ddns-form__status-domain {
  min-width: 0;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-ddns-form__status-updated {
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.35;
}

.agent-ddns-form__status-ips {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.375rem 0.75rem;
}

.agent-ddns-form__status-ip {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  min-width: 0;
  padding: 0.375rem 0.5rem;
  border-radius: var(--radius-md);
  background: color-mix(in srgb, var(--color-bg-surface) 80%, transparent);
}

.agent-ddns-form__status-ip-label {
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.agent-ddns-form__status-ip-value {
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-ddns-form__status-error {
  margin: 0;
  color: var(--color-danger, #dc2626);
  font-size: 0.75rem;
  line-height: 1.4;
  word-break: break-all;
}

.agent-ddns-form__status-empty {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 0.8125rem;
  line-height: 1.45;
}

.agent-ddns-form__status-dot {
  display: inline-block;
  width: 0.5rem;
  height: 0.5rem;
  flex-shrink: 0;
  margin-top: 0.35rem;
  border-radius: 50%;
  background: var(--color-text-muted);
}

.agent-ddns-form__status-dot[data-tone='success'] { background: var(--color-success); }
.agent-ddns-form__status-dot[data-tone='danger'] { background: var(--color-danger); }
.agent-ddns-form__status-dot[data-tone='warning'] { background: var(--color-warning); }
.agent-ddns-form__status-dot[data-tone='neutral'] { background: var(--color-text-muted); }

.agent-ddns-form__panel {
  display: flex;
  flex-direction: column;
  gap: 0.875rem;
  padding: 0.875rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}

.agent-ddns-form__switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  min-height: 2.5rem;
  padding-bottom: 0.75rem;
  border-bottom: 1px solid var(--color-border-subtle);
  cursor: pointer;
}

.agent-ddns-form__switch-copy {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.agent-ddns-form__switch-label {
  color: var(--color-text-primary);
  font-size: 0.875rem;
  font-weight: 650;
  line-height: 1.3;
}

.agent-ddns-form__switch-hint {
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.35;
}

.agent-ddns-form__config {
  display: flex;
  flex-direction: column;
  gap: 0.875rem;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: none;
}

.agent-ddns-form__config:disabled {
  opacity: 0.55;
}

.agent-ddns-form__field {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 0.3rem;
  min-width: 0;
}

.agent-ddns-form__label {
  display: block;
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1.3;
}

.agent-ddns-form__select {
  width: 100%;
}

.agent-ddns-form__input {
  display: block;
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  padding: 0.5rem 0.625rem;
  font-size: 0.875rem;
  line-height: 1.35;
  min-height: 2.25rem;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.agent-ddns-form__input:focus {
  outline: none;
  border-color: color-mix(in srgb, var(--color-primary, #3b82f6) 55%, var(--color-border-default));
  box-shadow: var(--shadow-focus);
}

.agent-ddns-form__input:disabled {
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  cursor: not-allowed;
}

.agent-ddns-form__input--domains {
  min-height: 3.5rem;
  resize: vertical;
}

.agent-ddns-form__families {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.625rem;
}

.agent-ddns-form__family {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  min-width: 0;
  padding: 0.7rem 0.75rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.agent-ddns-form__family--active {
  border-color: color-mix(in srgb, var(--color-primary, #3b82f6) 28%, var(--color-border-subtle));
  background: color-mix(in srgb, var(--color-primary, #3b82f6) 4%, var(--color-bg-surface));
}

.agent-ddns-form__family-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.agent-ddns-form__family-tag {
  flex-shrink: 0;
  padding: 0.1rem 0.375rem;
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, var(--color-bg-surface) 80%, var(--color-border-default));
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: 650;
  letter-spacing: 0.04em;
  line-height: 1.3;
}

.agent-ddns-form__check {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
  min-height: 1.75rem;
  cursor: pointer;
}

.agent-ddns-form__checkbox {
  flex: 0 0 auto;
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary, #3b82f6);
}

.agent-ddns-form__checkbox--switch {
  width: 1.05rem;
  height: 1.05rem;
}

.agent-ddns-form__check-label {
  color: var(--color-text-primary);
  font-size: 0.875rem;
  font-weight: 650;
  line-height: 1.3;
}

.agent-ddns-form__family-body {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  padding-top: 0.45rem;
  border-top: 1px solid color-mix(in srgb, var(--color-border-subtle) 90%, transparent);
}

.agent-ddns-form__family-idle {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.35;
}

.agent-ddns-form__hint {
  margin: 0;
  color: var(--color-warning, #d97706);
  font-size: 0.75rem;
  line-height: 1.4;
}

.agent-ddns-form__help {
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.4;
}

.agent-ddns-form__footer {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
  padding-top: 0.125rem;
}

.agent-ddns-form__save {
  min-width: 5.75rem;
}

@media (max-width: 560px) {
  .agent-ddns-form__families,
  .agent-ddns-form__status-ips {
    grid-template-columns: 1fr;
  }

  .agent-ddns-form__panel {
    padding: 0.75rem;
  }

  .agent-ddns-form__switch {
    align-items: flex-start;
  }
}
</style>
