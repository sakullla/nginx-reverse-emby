<template>
  <div
    class="svc-field-stack"
    :class="{ 'svc-field-stack--pair': !showListenMode && !showListenHost && !draft.port_range_enabled }"
    data-testid="service-port-entry-field"
  >
    <div :class="showListenMode ? 'svc-grid-2' : 'svc-grid-1'">
      <ServiceField
        v-slot="{ describedBy }"
        :label="t('serviceFields.portEntry.protocolLabel')"
        :description="draft.protocol === 'tcp_udp' ? t('serviceWizard.workbench.portModeSwitch.tcpUdpHint') : t('serviceFields.portEntry.protocolDesc')"
        :error="errors['entry.protocol']"
        required
      >
        <BaseSegmented
          :aria-describedby="describedBy"
          v-model="draft.protocol"
          :options="protocolOptions"
          :aria-label="t('serviceFields.portEntry.protocolLabel')"
          data-testid="port-protocol-segmented"
        />
      </ServiceField>

      <ServiceField
        v-if="showListenMode"
        :label="t('serviceFields.portEntry.listenModeLabel')"
        :error="errors['entry.listen_mode']"
        :learn-more-href="SERVICE_DOC_LINKS.port"
      >
        <BaseSelect
          v-model="draft.listen_mode"
          :options="listenModeOptions"
          :aria-label="t('serviceFields.portEntry.listenModeLabel')"
          name="listen-mode"
          class="svc-select-fill"
          data-testid="port-listen-mode-select"
        />
      </ServiceField>
    </div>

    <div :class="portGridClass">
      <ServiceField
        v-slot="{ id, describedBy }"
        v-if="showListenHost"
        :label="t('serviceFields.portEntry.listenHostLabel')"
        :description="t('serviceFields.portEntry.listenHostDesc')"
        :error="errors['entry.listen_host']"
      >
        <BaseInput
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.listen_host"
          :invalid="Boolean(errors['entry.listen_host'])"
          mono
          :placeholder="t('serviceFields.portEntry.listenHostPlaceholder')"
          data-testid="port-listen-host-input"
        />
      </ServiceField>

      <ServiceField
        v-slot="{ id, describedBy }"
        :label="portLabel"
        :description="loopback ? t('serviceCenter.guide.loopbackHint') : portHint"
        :error="errors['entry.listen_port']"
        required
      >
        <BaseInput
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.listen_port"
          :aria-label="portLabel"
          input-type="text"
          inputmode="numeric"
          mono
          placeholder="25565"
          :invalid="Boolean(errors['entry.listen_port'])"
          data-testid="port-listen-port-input"
        />
        <p v-if="cloneHint" class="svc-clone-hint" data-testid="clone-port-incremented-hint">
          {{ cloneHint }}
        </p>
      </ServiceField>

      <ServiceField
        v-slot="{ id, describedBy }"
        v-if="draft.listen_mode === 'tcp' && draft.port_range_enabled"
        :label="t('serviceFields.portEntry.listenPortEndLabel')"
        :description="t('serviceFields.portEntry.listenPortRangeDesc')"
        :error="errors['entry.listen_port_end']"
        required
      >
        <BaseInput
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.listen_port_end"
          input-type="text"
          inputmode="numeric"
          mono
          placeholder="30100"
          :invalid="Boolean(errors['entry.listen_port_end'])"
          data-testid="port-listen-port-end-input"
        />
      </ServiceField>
    </div>

    <template v-if="draft.listen_mode === 'tcp'">
      <ServiceSwitch
        v-if="showRangeToggle"
        v-model="draft.port_range_enabled"
        :label="t('serviceFields.portEntry.rangeToggle')"
        :description="t('serviceFields.portEntry.listenPortRangeDesc')"
        data-testid="port-range-switch"
      />

      <ServiceField
        v-slot="{ id, describedBy }"
        v-if="draft.port_range_enabled"
        :label="t('serviceFields.portEntry.backendPortModeLabel')"
        :description="t('serviceFields.portEntry.backendPortModeDesc')"
        :error="errors['entry.backend_port_mode']"
      >
        <BaseSelect
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.backend_port_mode"
          :options="backendPortModeOptions"
          :aria-label="t('serviceFields.portEntry.backendPortModeLabel')"
          name="backend-port-mode"
          class="svc-select-fill"
          data-testid="backend-port-mode-select"
        />
      </ServiceField>
    </template>

    <template v-if="draft.listen_mode === 'tls_sni'">
      <ServiceField
        :label="t('serviceFields.portEntry.sniHostsLabel')"
        :description="t('serviceFields.portEntry.sniHostsDesc')"
        :error="errors['entry.sni_hosts']"
        :learn-more-href="SERVICE_DOC_LINKS.port"
      >
        <template #default="{ id, describedBy, invalid }">
          <textarea
            :id="id"
            v-model="draft.sni_hosts_text"
            class="svc-textarea"
            rows="3"
            :placeholder="t('serviceFields.portEntry.sniHostsPlaceholder')"
            :aria-invalid="invalid ? 'true' : undefined"
            :aria-describedby="describedBy"
            data-testid="sni-hosts-textarea"
          />
        </template>
      </ServiceField>

      <ServiceSwitch
        v-model="draft.sni_default"
        :label="t('serviceFields.portEntry.sniDefaultLabel')"
        :description="t('serviceFields.portEntry.sniDefaultDesc')"
        data-testid="sni-default-switch"
      />
    </template>

    <template v-if="draft.listen_mode === 'proxy'">
      <BaseCallout v-if="draft.protocol === 'udp'" tone="warning" compact>
        {{ t('serviceFields.portEntry.udpProxyNotice') }}
      </BaseCallout>

      <div class="svc-subcard" data-testid="proxy-entry-auth-card">
        <ServiceSwitch
          v-model="draft.proxy_entry_auth.enabled"
          :label="t('serviceFields.portEntry.proxyAuthEnable')"
          :description="t('serviceFields.portEntry.proxyAuthDesc')"
          data-testid="proxy-auth-switch"
        />
        <div v-if="draft.proxy_entry_auth.enabled" class="svc-grid-2">
          <ServiceField
            v-slot="{ id, describedBy, invalid }"
            :label="t('serviceFields.portEntry.proxyAuthUsername')"
            :error="errors['entry.proxy_entry_auth.username']"
            required
          >
            <BaseInput
              v-model="draft.proxy_entry_auth.username"
              :id="id"
              :aria-describedby="describedBy"
              :invalid="invalid"
              required
              autocomplete="off"
              data-testid="proxy-auth-username"
            />
          </ServiceField>
          <ServiceField
            v-slot="{ id, describedBy, invalid }"
            :label="t('serviceFields.portEntry.proxyAuthPassword')"
            :error="errors['entry.proxy_entry_auth.password']"
          >
            <BaseInput
              v-model="draft.proxy_entry_auth.password"
              :id="id"
              :aria-describedby="describedBy"
              :invalid="invalid"
              input-type="password"
              autocomplete="new-password"
              :placeholder="isEdit
                ? t('serviceFields.portEntry.proxyAuthPasswordEditPlaceholder')
                : t('serviceFields.portEntry.proxyAuthPasswordNewPlaceholder')"
              data-testid="proxy-auth-password"
            />
          </ServiceField>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { isLoopbackHost } from '../serviceHosts.js'
import { BaseCallout, BaseInput, BaseSegmented, BaseSelect } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
  portHint: { type: String, default: '' },
  cloneHint: { type: String, default: '' },
  showListenMode: { type: Boolean, default: true },
  showRangeToggle: { type: Boolean, default: true },
  showListenHost: { type: Boolean, default: true },
  isEdit: { type: Boolean, default: false }
})

const { t } = useI18n()

const loopback = computed(() => isLoopbackHost(props.draft.listen_host))
const portLabel = computed(() => {
  if (props.draft.port_range_enabled && props.draft.listen_mode === 'tcp') return t('serviceFields.portEntry.listenPortStartLabel')
  return t(loopback.value ? 'serviceCenter.guide.loopbackPort' : 'serviceFields.portEntry.listenPortLabel')
})

const protocolOptions = computed(() => [
  { value: 'tcp', label: 'TCP' },
  { value: 'udp', label: 'UDP' },
  {
    value: 'tcp_udp',
    label: 'TCP + UDP',
    disabled: props.draft.listen_mode === 'tls_sni' || props.draft.listen_mode === 'proxy'
  }
])

const listenModeOptions = computed(() => [
  { value: 'tcp', label: t('serviceFields.portEntry.listenModeTcp') },
  { value: 'tls_sni', label: t('serviceFields.portEntry.listenModeTlsSni'), disabled: props.draft.protocol !== 'tcp' },
  { value: 'proxy', label: t('serviceFields.portEntry.listenModeProxy'), disabled: props.draft.protocol === 'tcp_udp' }
])

const backendPortModeOptions = computed(() => [
  { value: 'offset', label: t('serviceFields.portEntry.backendPortModeOffset') },
  { value: 'fixed', label: t('serviceFields.portEntry.backendPortModeFixed') }
])

const portGridClass = computed(() => {
  const cols =
    (props.showListenHost ? 1 : 0) +
    1 +
    (props.draft.listen_mode === 'tcp' && props.draft.port_range_enabled ? 1 : 0)
  if (cols >= 3) return 'svc-grid-3'
  if (cols === 2) return 'svc-grid-2'
  return 'svc-grid-1'
})
</script>

<style scoped>
.svc-field-stack {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
}

@container publisher (min-width: 19rem) {
  .svc-field-stack--pair {
    grid-template-columns: max-content minmax(0, 1fr);
    align-items: start;
    gap: var(--space-3);
  }

  .svc-field-stack--pair > :nth-child(n + 3) {
    grid-column: 1 / -1;
  }
}

@container publisher (19rem <= width < 25rem) {
  .svc-field-stack--pair :deep(.base-segmented__item) {
    padding-inline: var(--space-1-5);
  }
}

.svc-grid-1 {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
}

.svc-grid-2 {
  display: grid;
  align-items: start;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-grid-3 {
  display: grid;
  align-items: start;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-select-fill {
  display: flex;
  width: 100%;
  max-width: 100%;
  min-width: 0;
}

.svc-clone-hint {
  margin: var(--space-1-5) 0 0;
  font-size: var(--text-xs);
  color: var(--color-primary);
  line-height: 1.45;
}

.svc-subcard {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.svc-textarea {
  width: 100%;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-control);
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

@media (max-width: 760px) {
  .svc-grid-3 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .svc-grid-2,
  .svc-grid-3 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
