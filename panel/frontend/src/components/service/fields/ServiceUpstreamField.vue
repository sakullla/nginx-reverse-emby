<template>
  <div class="svc-field-stack" data-testid="service-upstream-field">
    <template v-if="showProxyBehavior">
      <BaseSwitch
        v-model="draft.rillight_acceleration"
        :label="t('serviceFields.upstream.rillightLabel')"
        :description="t('serviceFields.upstream.rillightDesc')"
        data-testid="rillight-switch"
      />

      <BaseSwitch
        v-model="draft.proxy_redirect"
        :label="t('serviceFields.upstream.proxyRedirectLabel')"
        :description="t('serviceFields.upstream.proxyRedirectDesc')"
        data-testid="proxy-redirect-switch"
      />

      <BaseSwitch
        v-model="draft.pass_proxy_headers"
        :label="t('serviceFields.upstream.passProxyHeadersLabel')"
        :description="t('serviceFields.upstream.passProxyHeadersDesc')"
        data-testid="pass-proxy-headers-switch"
      />

      <div class="svc-grid-2">
        <BaseField :label="t('serviceFields.upstream.userAgentPresetLabel')">
          <BaseSelect
            :model-value="matchedUaPreset"
            :options="uaPresetOptions"
            :aria-label="t('serviceFields.upstream.userAgentPresetLabel')"
            data-testid="user-agent-preset"
            @update:model-value="applyUaPreset"
          />
        </BaseField>

        <BaseField
          :label="t('serviceFields.upstream.userAgentLabel')"
          :description="t('serviceFields.upstream.userAgentDesc')"
        >
          <BaseInput
            v-model="draft.user_agent"
            mono
            :placeholder="t('serviceFields.upstream.userAgentCustomPlaceholder')"
            data-testid="user-agent-input"
          />
        </BaseField>
      </div>
    </template>

    <template v-if="showTrustedProxies">
      <BaseField
        :label="t('serviceFields.upstream.trustedProxyLabel')"
        :description="t('serviceFields.upstream.trustedProxyDesc')"
        :error="errors['options.trusted_proxy_ranges']"
      >
        <textarea
          v-model="draft.trusted_proxy_ranges_text"
          class="svc-textarea"
          rows="2"
          :placeholder="t('serviceFields.upstream.trustedProxyPlaceholder')"
          data-testid="trusted-proxy-ranges"
        />
      </BaseField>
    </template>

    <template v-if="showTlsAndTimeouts">
      <div class="svc-subcard" data-testid="upstream-tls-section">
        <h4 class="svc-subcard__title">{{ t('serviceFields.upstream.tlsTitle') }}</h4>
        <BaseSwitch
          v-model="draft.upstream_tls.insecure_skip_verify"
          :label="t('serviceFields.upstream.tlsInsecureLabel')"
          :description="t('serviceFields.upstream.tlsInsecureDesc')"
          data-testid="upstream-tls-insecure-switch"
        />
        <BaseField
          :label="t('serviceFields.upstream.tlsServerNameLabel')"
          :error="errors['options.upstream_tls']"
        >
          <BaseInput
            v-model="draft.upstream_tls.server_name"
            mono
            :placeholder="t('serviceFields.upstream.tlsServerNamePlaceholder')"
            data-testid="upstream-tls-server-name"
          />
        </BaseField>
      </div>

      <div class="svc-subcard" data-testid="upstream-timeouts-section">
        <h4 class="svc-subcard__title">{{ t('serviceFields.upstream.timeoutsTitle') }}</h4>
        <div class="svc-grid-3">
          <BaseField :label="t('serviceFields.upstream.timeoutDial')" :error="errors['options.timeouts']">
            <BaseInput
              v-model="draft.timeouts.dial_ms"
              input-type="number"
              inputmode="numeric"
              mono
              placeholder="0"
              data-testid="timeout-dial-ms"
            />
          </BaseField>
          <BaseField :label="t('serviceFields.upstream.timeoutTls')">
            <BaseInput
              v-model="draft.timeouts.tls_handshake_ms"
              input-type="number"
              inputmode="numeric"
              mono
              placeholder="0"
              data-testid="timeout-tls-ms"
            />
          </BaseField>
          <BaseField :label="t('serviceFields.upstream.timeoutRespHeader')">
            <BaseInput
              v-model="draft.timeouts.response_header_ms"
              input-type="number"
              inputmode="numeric"
              mono
              placeholder="0"
              data-testid="timeout-response-header-ms"
            />
          </BaseField>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseField, BaseInput, BaseSelect, BaseSwitch } from '../../base'
import { USER_AGENT_PRESETS } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  showProxyBehavior: { type: Boolean, default: true },
  showTrustedProxies: { type: Boolean, default: false },
  showTlsAndTimeouts: { type: Boolean, default: true }
})

const { t } = useI18n()

const uaPresetOptions = computed(() => [
  { value: 'pass', label: t('serviceFields.upstream.userAgentPresetPass') },
  { value: 'chrome', label: 'Chrome Desktop' },
  { value: 'emby', label: 'Emby/4.8.0' },
  { value: 'curl', label: 'curl/8.7.1' }
])

const matchedUaPreset = computed(() => {
  const hit = USER_AGENT_PRESETS.find((item) => item.value === (props.draft.user_agent || ''))
  return hit ? hit.id : 'pass'
})

function applyUaPreset(id) {
  const preset = USER_AGENT_PRESETS.find((item) => item.id === id)
  if (preset) props.draft.user_agent = preset.value
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
  overflow-anchor: none;
}

/* Grouped options inside a page card: tinted, without a border, so no
   bordered card sits inside another card. */
.svc-subcard {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.svc-subcard__title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.svc-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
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

@media (max-width: 720px) {
  .svc-grid-2,
  .svc-grid-3 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
