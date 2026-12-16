<template>
  <section
    class="l4-flow"
    :class="{ 'l4-flow--disabled': !enabled }"
    :aria-label="t('l4Workbench.flow.ariaLabel')"
    data-test="l4-flow-preview"
  >
    <!-- Stage 1: Listen Entry -->
    <div class="l4-flow__node l4-flow__node--listen" data-test="l4-flow-listen">
      <div class="l4-flow__node-top">
        <span class="l4-flow__kicker">{{ t('l4Workbench.flow.listen') }}</span>
        <div class="l4-flow__pills">
          <BaseBadge tone="primary" size="sm" mono>{{ protocolUpper }}</BaseBadge>
          <BaseBadge tone="neutral" subtone="secondary" size="sm">{{ modeLabel }}</BaseBadge>
          <BaseBadge v-if="!enabled" tone="warning" size="sm">{{ t('l4Workbench.flow.disabledBadge') }}</BaseBadge>
        </div>
      </div>

      <div
        class="l4-flow__endpoint"
        :class="{ 'l4-flow__endpoint--placeholder': !hasListenPort }"
      >
        {{ listenEndpointText }}
      </div>

      <div v-if="listenSubBadges.length" class="l4-flow__submeta">
        <BaseBadge
          v-for="item in listenSubBadges"
          :key="item.key"
          :tone="item.tone"
          size="sm"
          mono
        >
          {{ item.label }}
        </BaseBadge>
      </div>
    </div>

    <div class="l4-flow__arrow" aria-hidden="true">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <line x1="5" y1="12" x2="19" y2="12" />
        <polyline points="13 6 19 12 13 18" />
      </svg>
    </div>

    <!-- Stage 2: Policy & Relay Pipeline -->
    <div class="l4-flow__node l4-flow__node--pipeline" data-test="l4-flow-pipeline">
      <div class="l4-flow__node-top">
        <span class="l4-flow__kicker">{{ t('l4Workbench.flow.pipeline') }}</span>
      </div>

      <div v-if="pipelineChips.length" class="l4-flow__chips">
        <button
          v-for="chip in pipelineChips"
          :key="chip.id"
          type="button"
          class="l4-flow__chip"
          :class="`l4-flow__chip--${chip.tone}`"
          :data-test="`l4-flow-chip-${chip.id}`"
          :title="t('l4Workbench.flow.jumpHint', { section: chip.sectionLabel })"
          :aria-label="t('l4Workbench.flow.jumpHint', { section: chip.sectionLabel })"
          @click="emit('jump', chip.sectionId)"
        >
          <span class="l4-flow__chip-dot" aria-hidden="true" />
          <span class="l4-flow__chip-text">{{ chip.label }}</span>
        </button>
      </div>
      <div v-else class="l4-flow__direct">
        <BaseBadge tone="neutral" subtone="muted" size="sm">
          {{ t('l4Workbench.flow.directForward') }}
        </BaseBadge>
      </div>
    </div>

    <div class="l4-flow__arrow" aria-hidden="true">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <line x1="5" y1="12" x2="19" y2="12" />
        <polyline points="13 6 19 12 13 18" />
      </svg>
    </div>

    <!-- Stage 3: Forward Target / Proxy Egress -->
    <div class="l4-flow__node l4-flow__node--target" data-test="l4-flow-target">
      <div class="l4-flow__node-top">
        <span class="l4-flow__kicker">{{ t('l4Workbench.flow.target') }}</span>
        <div v-if="targetBadges.length" class="l4-flow__pills">
          <BaseBadge
            v-for="badge in targetBadges"
            :key="badge.key"
            :tone="badge.tone"
            size="sm"
            :mono="badge.mono"
          >
            {{ badge.label }}
          </BaseBadge>
        </div>
      </div>

      <div
        class="l4-flow__endpoint"
        :class="{ 'l4-flow__endpoint--placeholder': !hasTargetPrimary }"
      >
        {{ targetPrimaryText }}
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import BaseBadge from '../base/BaseBadge.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  protocol: { type: String, default: 'tcp' },
  listenMode: { type: String, default: 'tcp' },
  listenHost: { type: String, default: '0.0.0.0' },
  listenPort: { type: [Number, String], default: '' },
  listenPortEnd: { type: [Number, String], default: '' },
  backendPortMode: { type: String, default: 'offset' },
  backends: { type: Array, default: () => [] },
  loadBalancingStrategy: { type: String, default: 'adaptive' },
  sniHosts: { type: Array, default: () => [] },
  sniDefault: { type: Boolean, default: false },
  proxyAuthEnabled: { type: Boolean, default: false },
  proxyProtocolDecode: { type: Boolean, default: false },
  proxyProtocolSend: { type: Boolean, default: false },
  policyId: { type: String, default: '' },
  relayHopCount: { type: Number, default: 0 },
  egressLabel: { type: String, default: '' },
  accessLogMode: { type: String, default: 'inherit' },
  enabled: { type: Boolean, default: true },
})

const emit = defineEmits(['jump'])

const LB_SHORT = {
  adaptive: 'ADP',
  round_robin: 'RR',
  random: 'RND',
}

const protocolUpper = computed(() => String(props.protocol || 'tcp').toUpperCase())

const modeLabel = computed(() => {
  if (props.listenMode === 'tls_sni') return t('l4Workbench.mode.tlsSni.title')
  if (props.listenMode === 'proxy') return t('l4Workbench.mode.proxy.title')
  return t('l4Workbench.mode.tcp.title')
})

const parsedListenPort = computed(() => {
  const n = Number(props.listenPort)
  return Number.isInteger(n) && n >= 1 && n <= 65535 ? n : 0
})

const parsedListenPortEnd = computed(() => {
  if (props.listenMode !== 'tcp') return 0
  const n = Number(props.listenPortEnd)
  return Number.isInteger(n) && n > parsedListenPort.value && n <= 65535 ? n : 0
})

const hasListenPort = computed(() => parsedListenPort.value > 0)

const listenEndpointText = computed(() => {
  if (!hasListenPort.value) return t('l4Workbench.flow.emptyListen')
  const host = String(props.listenHost || '0.0.0.0').trim() || '0.0.0.0'
  if (parsedListenPortEnd.value > parsedListenPort.value) {
    return `${host}:${parsedListenPort.value}-${parsedListenPortEnd.value}`
  }
  return `${host}:${parsedListenPort.value}`
})

const listenSubBadges = computed(() => {
  const badges = []
  if (parsedListenPortEnd.value > parsedListenPort.value) {
    const count = parsedListenPortEnd.value - parsedListenPort.value + 1
    badges.push({
      key: 'port-range',
      tone: 'neutral',
      label: t('l4Workbench.flow.portRangeBadge', { count }),
    })
  }
  if (props.listenMode === 'tls_sni') {
    if (props.sniHosts.length > 0) {
      badges.push({
        key: 'sni-hosts',
        tone: 'primary',
        label: t('l4Workbench.flow.sniHostsCount', { count: props.sniHosts.length }),
      })
    }
    if (props.sniDefault) {
      badges.push({
        key: 'sni-default',
        tone: 'success',
        label: t('l4Workbench.flow.sniDefault'),
      })
    }
  }
  return badges
})

const pipelineChips = computed(() => {
  const chips = []
  if (props.listenMode === 'proxy' && props.proxyAuthEnabled) {
    chips.push({
      id: 'proxy-auth',
      tone: 'primary',
      label: t('l4Workbench.flow.proxyAuth'),
      sectionId: 'core-proxy-auth',
      sectionLabel: t('l4Workbench.core.proxyAuthTitle'),
    })
  }
  if (props.protocol === 'tcp' && (props.proxyProtocolDecode || props.proxyProtocolSend)) {
    const ppLabel = props.proxyProtocolDecode && props.proxyProtocolSend
      ? t('l4Workbench.flow.proxyProtocolBoth')
      : (props.proxyProtocolDecode
        ? t('l4Workbench.flow.proxyProtocolDecode')
        : t('l4Workbench.flow.proxyProtocolSend'))
    chips.push({
      id: 'proxy-protocol',
      tone: 'primary',
      label: ppLabel,
      sectionId: 'proxy_protocol',
      sectionLabel: t('l4Workbench.sections.proxyProtocol.title'),
    })
  }
  if (props.policyId) {
    chips.push({
      id: 'security',
      tone: 'success',
      label: t('l4Workbench.flow.securityPlugin'),
      sectionId: 'security',
      sectionLabel: t('l4Workbench.sections.security.title'),
    })
  }
  if (props.relayHopCount > 0) {
    chips.push({
      id: 'relay',
      tone: 'primary',
      label: t('l4Workbench.flow.relayHops', { count: props.relayHopCount }),
      sectionId: 'routing',
      sectionLabel: t('l4Workbench.sections.routing.title'),
    })
  }
  if (props.egressLabel) {
    chips.push({
      id: 'egress',
      tone: 'neutral',
      label: `${t('l4Workbench.flow.egress')}: ${props.egressLabel}`,
      sectionId: 'routing',
      sectionLabel: t('l4Workbench.sections.routing.title'),
    })
  }
  if (props.accessLogMode === 'enabled' || props.accessLogMode === 'disabled') {
    chips.push({
      id: 'access-log',
      tone: props.accessLogMode === 'enabled' ? 'success' : 'warning',
      label: props.accessLogMode === 'enabled'
        ? t('l4Workbench.flow.accessLogOn')
        : t('l4Workbench.flow.accessLogOff'),
      sectionId: 'routing',
      sectionLabel: t('l4Workbench.sections.routing.title'),
    })
  }
  return chips
})

const validBackends = computed(() => (
  (props.backends || [])
    .map((item) => String(item || '').trim())
    .filter(Boolean)
))

const hasTargetPrimary = computed(() => (
  props.listenMode === 'proxy' || validBackends.value.length > 0
))

const targetPrimaryText = computed(() => {
  if (props.listenMode === 'proxy') {
    return props.egressLabel
      ? `${t('l4Workbench.flow.proxyExit')} · ${props.egressLabel}`
      : t('l4Workbench.flow.proxyExit')
  }
  if (!validBackends.value.length) return t('l4Workbench.flow.emptyTarget')
  return validBackends.value[0]
})

const targetBadges = computed(() => {
  const badges = []
  if (props.listenMode === 'proxy') return badges
  if (validBackends.value.length > 1) {
    badges.push({
      key: 'count',
      tone: 'primary',
      mono: false,
      label: t('l4Workbench.flow.backendsCount', { count: validBackends.value.length }),
    })
    badges.push({
      key: 'lb',
      tone: 'neutral',
      mono: true,
      label: LB_SHORT[props.loadBalancingStrategy] || 'ADP',
    })
  }
  if (parsedListenPortEnd.value > parsedListenPort.value) {
    badges.push({
      key: 'port-mode',
      tone: 'neutral',
      mono: true,
      label: props.backendPortMode === 'fixed' ? 'FIXED' : 'OFFSET',
    })
  }
  return badges
})
</script>

<style scoped>
.l4-flow {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) auto minmax(0, 1fr) auto minmax(0, 1.15fr);
  align-items: stretch;
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid color-mix(in srgb, var(--color-primary) 18%, var(--color-border-default));
  border-radius: var(--radius-xl);
  background:
    linear-gradient(
      135deg,
      color-mix(in srgb, var(--color-primary-subtle) 42%, var(--color-bg-surface)) 0%,
      var(--color-bg-subtle) 100%
    );
  box-shadow: var(--shadow-xs);
  box-sizing: border-box;
  min-width: 0;
}

.l4-flow--disabled {
  opacity: 0.78;
}

.l4-flow__node {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: var(--space-1-5);
  min-width: 0;
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  box-sizing: border-box;
}

.l4-flow__node-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5);
  flex-wrap: wrap;
  min-width: 0;
}

.l4-flow__kicker {
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.l4-flow__pills {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-wrap: wrap;
}

.l4-flow__endpoint {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.l4-flow__endpoint--placeholder {
  font-family: var(--font-sans);
  font-weight: var(--font-normal);
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.l4-flow__submeta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.l4-flow__arrow {
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.l4-flow__chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  min-width: 0;
}

.l4-flow__chip {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  max-width: 100%;
  padding: 0.2rem 0.5rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  font-weight: var(--font-semibold);
  line-height: 1.25;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.l4-flow__chip:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-50);
}

.l4-flow__chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.l4-flow__chip--primary {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 24%, transparent);
  color: var(--color-primary);
}

.l4-flow__chip--success {
  background: var(--color-success-50);
  border-color: color-mix(in srgb, var(--color-success) 24%, transparent);
  color: var(--color-success);
}

.l4-flow__chip--warning {
  background: var(--color-warning-50);
  border-color: color-mix(in srgb, var(--color-warning) 26%, transparent);
  color: var(--color-warning);
}

.l4-flow__chip-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  flex-shrink: 0;
}

.l4-flow__chip-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.l4-flow__direct {
  display: flex;
  align-items: center;
}

@media (max-width: 720px) {
  .l4-flow {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-1-5);
    padding: var(--space-2-5);
  }

  .l4-flow__arrow {
    height: 1rem;
  }

  .l4-flow__arrow svg {
    transform: rotate(90deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .l4-flow__chip {
    transition: none;
  }
}
</style>
