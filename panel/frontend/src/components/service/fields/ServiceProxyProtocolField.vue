<template>
  <div class="svc-field-stack" data-testid="service-proxy-protocol-field">
    <BaseCallout v-if="isUdp" tone="neutral" compact>
      {{ t('serviceFields.proxyProtocol.udpDisabledNotice') }}
    </BaseCallout>

    <template v-else>
      <ServiceSwitch
        v-model="draft.proxy_protocol.decode"
        :label="t('serviceFields.proxyProtocol.decodeLabel')"
        :description="t('serviceFields.proxyProtocol.decodeDesc')"
        data-testid="pp-decode-switch"
      />

      <ServiceSwitch
        v-model="draft.proxy_protocol.send"
        :label="t('serviceFields.proxyProtocol.sendLabel')"
        :description="t('serviceFields.proxyProtocol.sendDesc')"
        data-testid="pp-send-switch"
      />

      <ServiceField
        v-slot="{ id, describedBy }"
        :label="t('serviceFields.proxyProtocol.trustedPeersLabel')"
        :description="t('serviceFields.proxyProtocol.trustedPeersDesc')"
        :error="errors['options.tuning.proxy_protocol.trusted_peers']"
        :learn-more-href="SERVICE_DOC_LINKS.port"
      >
        <textarea
          :id="id"
          :aria-describedby="describedBy"
          v-model="draft.proxy_protocol.trusted_peers_text"
          class="svc-textarea"
          rows="2"
          :placeholder="t('serviceFields.proxyProtocol.trustedPeersPlaceholder')"
          data-testid="pp-trusted-peers"
        />
      </ServiceField>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseCallout } from '../../base'
import ServiceField from './ServiceField.vue'
import ServiceSwitch from './ServiceSwitch.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()
const isUdp = computed(() => props.draft.protocol === 'udp')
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
</style>
