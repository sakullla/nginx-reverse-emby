<template>
  <div
    class="entry-address"
    :class="{ 'entry-address--card': card }"
    :data-testid="card ? 'service-card-entry' : 'service-row-entry'"
  >
    <span
      v-if="protocol.label"
      class="entry-address__mode"
      :class="[`entry-address__mode--${protocol.tone}`, `entry-address__mode--${protocol.proto}`]"
      :data-protocol="protocol.mode"
      :data-proto="protocol.proto"
      :title="protocol.label"
      data-testid="service-protocol-badge"
    >
      <span v-if="icon && !card" class="entry-address__symbol" :class="icon" aria-hidden="true"></span>
      {{ protocolLabel }}
    </span>
    <div class="entry-address__value">
      <a
        v-if="isWeb && address.copy"
        class="entry-address__link"
        :href="address.copy"
        target="_blank"
        rel="noopener noreferrer"
        :title="address.display"
        :aria-label="`${t('serviceCenter.actions.openEntry')} · ${address.display}`"
        :data-testid="card ? 'service-card-open' : 'service-row-open'"
      >
        <span class="entry-address__text">
          <template v-for="(part, index) in breakableUrl(webLabel)" :key="index"><wbr v-if="index" />{{ part }}</template>
        </span>
        <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
      </a>
      <span v-else-if="address.display" class="entry-address__text" :title="addressTitle">
        <template v-for="(part, index) in breakableUrl(address.display)" :key="index"><wbr v-if="index" />{{ part }}</template>
        <span v-if="address.loopback"> · {{ t('serviceCenter.guide.loopbackLabel') }}</span>
      </span>
      <span v-else class="visually-hidden">{{ t('serviceCenter.common.noAddress') }}</span>
      <CopyButton
        v-if="address.copy"
        class="entry-address__copy"
        :value="address.copy"
        :label="address.portOnly ? t('common.copyPort') : t('ui.copy.copyNamed', { name: t('serviceCenter.fields.entryAddress') })"
        :success-message="address.portOnly ? t('common.portCopied') : ''"
        :data-testid="card ? 'service-card-copy' : 'service-row-copy'"
      />
    </div>
  </div>
</template>

<script setup>
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { computed } from 'vue'
import { formatServiceProtocol } from '../../../api/serviceModel.js'
import CopyButton from '../../common/CopyButton.vue'
import { useI18n } from '../../../i18n'
import { serviceListAccess, serviceProtocolBadge } from './servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  card: { type: Boolean, default: false }
})
const { t } = useI18n()
const isWeb = computed(() => props.service.kind === 'web')
const protocol = computed(() => serviceProtocolBadge(props.service, t))
const protocolLabel = computed(() => {
  if (protocol.value.mode === 'proxy') return 'PROXY'
  if (protocol.value.proto === 'tcp' || protocol.value.proto === 'udp') {
    return formatServiceProtocol(props.service.entry?.protocol)
  }
  return protocol.value.label
})
const address = computed(() => serviceListAccess(props.service, props.agents))
const addressTitle = computed(() => {
  if (address.value.portOnly) return t('serviceCenter.guide.hostHint')
  if (address.value.loopback) return address.value.display + ' · ' + t('serviceCenter.guide.loopbackHint')
  return address.value.display
})
// The protocol is already visible beside the link. Keep the original URI
// for opening, copying, keyboard navigation and the accessible name.
const webLabel = computed(() => address.value.display.replace(/^https?:\/\//i, ''))
const icons = {
  https: 'i-ph-globe',
  http: 'i-ph-globe',
  tcp: 'i-ph-arrows-left-right',
  udp: 'i-ph-broadcast',
  proxy: 'i-ph-path',
  sni: 'i-ph-git-fork'
}
const icon = computed(() => icons[protocol.value.proto])
</script>

<style scoped>
.entry-address {
  display: flex;
  align-items: center;
  min-width: 0;
  min-height: 1.25rem;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.25rem;
  font-variant-numeric: tabular-nums;
}

.entry-address__value {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-1);
}

.entry-address__mode {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  height: 1.125rem;
  padding: 0 0.3125rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
  letter-spacing: 0.01em;
  line-height: 1;
  color: var(--color-text-secondary);
}

.entry-address__symbol { display: none; }
.entry-address__mode--https {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}

.entry-address__mode--http {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
  color: var(--color-proto-http-text);
}

.entry-address__mode--tcp {
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
  color: var(--color-proto-tcp-text);
}

.entry-address__mode--udp {
  background: var(--color-proto-udp-bg);
  border-color: var(--color-proto-udp-border);
  color: var(--color-proto-udp-text);
}

.entry-address__mode--sni {
  background: var(--color-proto-sni-bg);
  border-color: var(--color-proto-sni-border);
  color: var(--color-proto-sni-text);
}

.entry-address__mode--proxy {
  background: var(--color-proto-proxy-bg);
  border-color: var(--color-proto-proxy-border);
  color: var(--color-proto-proxy-text);
}

.entry-address__link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  border-radius: var(--radius-sm);
  min-width: 0;
  min-height: 1.5rem;
  color: inherit;
  text-decoration: none;
}

.entry-address__link:hover,
.entry-address__link:focus-visible {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.entry-address__link .i-ph-arrow-square-out {
  font-size: 0.8125rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.entry-address__link .entry-address__text { font-family: var(--font-sans); }

.entry-address__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
}

.entry-address :deep(.entry-address__copy) {
  width: 1.5rem;
  height: 1.5rem;
  flex-shrink: 0;
}

.entry-address--card {
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  padding: var(--space-1-5) var(--space-2);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  min-height: 2rem;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.entry-address--card:hover,
.entry-address--card:focus-within {
  border-color: var(--color-border-default);
  background: var(--color-bg-hover);
}

.entry-address--card .entry-address__value { flex: 1; }
.entry-address--card .entry-address__text {
  overflow-wrap: anywhere;
  white-space: normal;
  color: var(--color-text-primary);
}

.entry-address--card :deep(.entry-address__copy) {
  width: 1.625rem;
  height: 1.625rem;
  margin: 0;
  margin-inline-start: auto;
}

/* Compact lists pair the badge with the name and give the domain a full line. */
@container svc-list (38rem < width < 60rem) {
  .entry-address:not(.entry-address--card) { display: contents; }
  .entry-address__mode { grid-area: 1 / 1; }
  .entry-address__value { grid-column: 1 / -1; grid-row: 2; }
  .entry-address__link .i-ph-arrow-square-out { display: none; }
}

/* Keep common host names, ports and SNI targets readable at narrow widths. */
@container svc-list (width > 38rem) {
  .entry-address__text {
    display: -webkit-box;
    white-space: normal;
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-height: 1.25;
  }
}

/* Two lines at most where the panel can dock: rows keep their height. */
@media (min-width: 1200px) and (min-height: 520px) {
  @container svc-list (width > 38rem) {
    .entry-address__text { -webkit-line-clamp: 2; }
  }
}

/* On larger lists, reserve an aligned protocol column for scanning. */
@container svc-list (width >= 60rem) {
  .entry-address__mode {
    position: absolute;
    inset-inline-start: 0;
    top: 0.3125rem;
    box-sizing: border-box;
    height: 2.375rem;
    width: var(--svc-protocol-width);
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    padding: 2px;
    border: 0;
    border-radius: var(--radius-md);
    font-size: 0.625rem;
    letter-spacing: 0;
    line-height: 1;
    text-align: center;
  }
  .entry-address__symbol { display: inline-block; font-size: 1rem; flex-shrink: 0; }
}

@container svc-list (max-width: 38rem) {
  .entry-address {
    font-size: var(--text-xs);
    gap: var(--space-1-5);
    min-height: 1.75rem;
  }

  .entry-address__link { min-height: 2.25rem; }
  .entry-address__text {
    display: -webkit-box;
    overflow-wrap: anywhere;
    white-space: normal;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-height: 1.45;
  }
  .entry-address__link .i-ph-arrow-square-out { display: none; }
  .entry-address :deep(.entry-address__copy) {
    height: 2.25rem;
    width: 2.25rem;
    margin-block: 0;
  }
}
</style>
