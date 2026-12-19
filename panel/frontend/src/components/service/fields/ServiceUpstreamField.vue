<template>
  <div class="svc-field-stack" :data-testid="`service-upstream-field-${part}`">
    <!-- 媒体优化 -->
    <template v-if="part === 'media'">
      <ServiceSwitch
        v-model="draft.rillight_acceleration"
        :label="t('serviceFields.upstream.rillightLabel')"
        :description="t('serviceFields.upstream.rillightDesc')"
        data-testid="rillight-switch"
      />
    </template>

    <!-- 访问与安全: trusted proxy ranges -->
    <template v-else-if="part === 'trustedProxies'">
      <ServiceField
        :label="t('serviceFields.upstream.trustedProxyLabel')"
        :description="t('serviceFields.upstream.trustedProxyDesc')"
        :error="errors['options.trusted_proxy_ranges']"
      >
        <template #default="{ id, describedBy }">
          <textarea
            :id="id"
            v-model="draft.trusted_proxy_ranges_text"
            class="svc-textarea"
            rows="2"
            :aria-describedby="describedBy"
            :placeholder="t('serviceFields.upstream.trustedProxyPlaceholder')"
            data-testid="trusted-proxy-ranges"
          />
        </template>
      </ServiceField>
    </template>

    <!-- 后端连接: proxy headers, redirect rewrite, User-Agent, TLS, timeouts -->
    <template v-else>
      <ServiceSwitch
        v-model="draft.pass_proxy_headers"
        :label="t('serviceFields.upstream.passProxyHeadersLabel')"
        :description="t('serviceFields.upstream.passProxyHeadersDesc')"
        data-testid="pass-proxy-headers-switch"
      />

      <ServiceSwitch
        v-model="draft.proxy_redirect"
        :label="t('serviceFields.upstream.proxyRedirectLabel')"
        :description="t('serviceFields.upstream.proxyRedirectDesc')"
        data-testid="proxy-redirect-switch"
      />

      <div class="svc-grid-2">
        <ServiceField :label="t('serviceFields.upstream.userAgentPresetLabel')">
          <BaseSelect
            :model-value="matchedUaPreset"
            :options="uaPresetOptions"
            :aria-label="t('serviceFields.upstream.userAgentPresetLabel')"
            data-testid="user-agent-preset"
            @update:model-value="applyUaPreset"
          />
        </ServiceField>

        <ServiceField
          :label="t('serviceFields.upstream.userAgentLabel')"
          :description="t('serviceFields.upstream.userAgentDesc')"
        >
          <BaseInput
            v-model="draft.user_agent"
            mono
            :placeholder="t('serviceFields.upstream.userAgentCustomPlaceholder')"
            data-testid="user-agent-input"
          />
        </ServiceField>
      </div>

      <div class="svc-field-group" data-testid="upstream-tls-section">
        <h4 class="svc-field-group__title">{{ t('serviceFields.upstream.tlsTitle') }}</h4>
        <ServiceSwitch
          v-model="draft.upstream_tls.insecure_skip_verify"
          :label="t('serviceFields.upstream.tlsInsecureLabel')"
          :description="t('serviceFields.upstream.tlsInsecureDesc')"
          data-testid="upstream-tls-insecure-switch"
        />
        <ServiceField
          :label="t('serviceFields.upstream.tlsServerNameLabel')"
          :description="t('serviceFields.upstream.tlsServerNameDesc')"
          :error="errors['options.upstream_tls']"
        >
          <BaseInput
            v-model="draft.upstream_tls.server_name"
            mono
            :placeholder="t('serviceFields.upstream.tlsServerNamePlaceholder')"
            data-testid="upstream-tls-server-name"
          />
        </ServiceField>
      </div>

      <div class="svc-field-group" data-testid="upstream-timeouts-section">
        <h4 class="svc-field-group__title">
          {{ t('serviceFields.upstream.timeoutsTitle') }}
          <InfoTip
            :content="t('serviceFields.upstream.timeoutsDesc', { dial: TIMEOUT_DEFAULT_SECONDS.dial_ms, tls: TIMEOUT_DEFAULT_SECONDS.tls_handshake_ms, header: TIMEOUT_DEFAULT_SECONDS.response_header_ms })"
            :label="t('serviceFields.common.aboutField', { field: t('serviceFields.upstream.timeoutsTitle') })"
            placement="bottom"
          />
        </h4>
        <div class="svc-grid-3">
          <ServiceField
            v-for="item in timeoutFields"
            :key="item.key"
            :label="item.label"
            :error="item.key === 'dial_ms' ? errors['options.timeouts'] : ''"
          >
            <template #default="{ id, describedBy, invalid }">
              <div class="svc-unit-input">
                <BaseInput
                  :id="id"
                  class="svc-unit-input__control"
                  :model-value="timeoutSeconds(item.key)"
                  input-type="number"
                  inputmode="decimal"
                  mono
                  :placeholder="t('serviceFields.upstream.timeoutDefaultPlaceholder', { seconds: TIMEOUT_DEFAULT_SECONDS[item.key] })"
                  :aria-describedby="describedBy"
                  :invalid="invalid"
                  :data-testid="item.testId"
                  @update:model-value="setTimeoutSeconds(item.key, $event)"
                />
                <span class="svc-unit" aria-hidden="true">{{ t('serviceFields.upstream.secondsUnit') }}</span>
              </div>
            </template>
          </ServiceField>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, reactive } from 'vue'
import { BaseInput, BaseSelect, InfoTip } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { TIMEOUT_DEFAULT_SECONDS, USER_AGENT_PRESETS, msToSecondsText, secondsTextToMs } from './serviceFormModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  // media (Rillight) | connection (backend connection) | trustedProxies
  part: {
    type: String,
    default: 'connection',
    validator: (value) => ['media', 'connection', 'trustedProxies'].includes(value)
  }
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

// Timeouts are edited in seconds; the draft (and the API) keep milliseconds.
const timeoutFields = computed(() => [
  { key: 'dial_ms', label: t('serviceFields.upstream.timeoutDial'), testId: 'timeout-dial-seconds' },
  { key: 'tls_handshake_ms', label: t('serviceFields.upstream.timeoutTls'), testId: 'timeout-tls-seconds' },
  { key: 'response_header_ms', label: t('serviceFields.upstream.timeoutRespHeader'), testId: 'timeout-response-header-seconds' }
])

// What the user typed, kept while it still means the stored value, so
// intermediate input such as "1." is not rewritten under the cursor.
const typedSeconds = reactive({})

function timeoutSeconds(key) {
  const stored = String(props.draft.timeouts?.[key] ?? '')
  const typed = typedSeconds[key]
  if (typed !== undefined && secondsTextToMs(typed) === secondsTextToMs(msToSecondsText(stored))) return typed
  return msToSecondsText(stored)
}

function setTimeoutSeconds(key, value) {
  if (!props.draft.timeouts || typeof props.draft.timeouts !== 'object') props.draft.timeouts = {}
  typedSeconds[key] = String(value ?? '')
  props.draft.timeouts[key] = secondsTextToMs(value)
}
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
  overflow-anchor: none;
}

/* A titled run of fields inside the group: a heading and a hairline, no
   second container. */
.svc-field-group {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.svc-field-group__title {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.svc-unit-input {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-unit-input__control {
  flex: 1 1 auto;
  min-width: 0;
}

.svc-unit {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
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
