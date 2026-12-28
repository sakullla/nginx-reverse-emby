<template>
  <component
    :is="inline ? 'div' : 'details'"
    ref="root"
    class="wiz-modes"
    :class="{ 'wiz-modes--custom': activePortMode !== 'single' }"
    :open="inline ? undefined : Boolean(error) || activePortMode !== 'single'"
  >
    <p v-if="inline" class="wiz-modes__heading">{{ t('serviceWizard.entryStep.portModeLabel') }}</p>
    <summary v-else class="wiz-modes__summary" data-testid="wizard-port-modes-toggle">
      <span class="wiz-modes__label">
        {{ activePortMode === 'single' ? t('serviceWizard.guide.otherModes') : t('serviceWizard.entryStep.portModeLabel') }}
      </span>
      <span v-if="activePortMode !== 'single'" class="wiz-modes__badge" data-testid="wizard-port-mode-active-badge">
        {{ t('serviceWizard.entryStep.portModes.' + activePortMode) }}
      </span>
      <span class="wiz-modes__chevron i-ph-caret-down" aria-hidden="true" />
    </summary>
    <div class="wiz-modes__panel">
      <div
        class="wiz-port-modes"
        role="radiogroup"
        :aria-label="t('serviceWizard.entryStep.portModeLabel')"
        :aria-invalid="Boolean(error)"
        @keydown="onModeKey"
      >
        <button
          v-for="mode in portModeCards"
          :key="mode.id"
          type="button"
          role="radio"
          class="wiz-mode-card"
          :class="{ 'wiz-mode-card--active': activePortMode === mode.id }"
          :aria-checked="activePortMode === mode.id ? 'true' : 'false'"
          :tabindex="activePortMode === mode.id ? 0 : -1"
          :title="mode.desc"
          :aria-describedby="`${groupId}-${mode.id}`"
          :data-testid="`wizard-port-mode-${mode.id}`"
          @click="selectPortMode(mode.id)"
        >
          <span class="wiz-mode-card__head">
            <span class="wiz-mode-card__dot" aria-hidden="true"></span>
            <span class="wiz-mode-card__title">{{ mode.title }}</span>
          </span>
        </button>
      </div>
      <div aria-live="polite">
        <p
          v-for="mode in portModeCards"
          v-show="activePortMode === mode.id && mode.id !== 'single'"
          :id="`${groupId}-${mode.id}`"
          :key="mode.id"
          class="wiz-mode-card__desc"
        >
          {{ mode.desc }}
          <span class="wiz-mode-card__example" :data-testid="`wizard-port-mode-example-${mode.id}`">{{ mode.example }}</span>
        </p>
      </div>
      <p v-if="error" class="wiz-modes__error" role="alert">{{ error }}</p>
    </div>
    <BaseCallout
      v-if="pendingSwitch"
      role="alert"
      tone="warning"
      compact
      class="wiz-modes__notice"
      data-testid="port-mode-switch-confirm"
    >
      {{ t('serviceWizard.workbench.portModeSwitch.confirmPrompt', { mode: pendingSwitch.modeTitle, protocol: pendingSwitch.protocolLabel }) }}
      <template #actions>
        <BaseButton
          type="button"
          variant="primary"
          size="sm"
          data-testid="port-mode-switch-confirm-btn"
          @click="confirmModeSwitch"
        >
          {{ t('serviceWizard.workbench.portModeSwitch.confirmAction') }}
        </BaseButton>
        <BaseButton
          type="button"
          variant="ghost"
          size="sm"
          data-testid="port-mode-switch-cancel-btn"
          @click="cancelModeSwitch"
        >
          {{ t('serviceWizard.workbench.portModeSwitch.cancelAction') }}
        </BaseButton>
      </template>
    </BaseCallout>
    <BaseCallout
      v-else-if="modeSwitchNotice"
      tone="info"
      compact
      class="wiz-modes__notice"
      data-testid="port-mode-switch-notice"
    >
      {{ modeSwitchNotice }}
      <template v-if="lastSwitchSnapshot" #actions>
        <BaseButton
          type="button"
          variant="ghost"
          size="sm"
          data-testid="port-mode-switch-undo-btn"
          @click="undoModeSwitch"
        >
          {{ t('serviceWizard.workbench.portModeSwitch.undoAction') }}
        </BaseButton>
      </template>
    </BaseCallout>
  </component>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import { BaseButton, BaseCallout } from '../../base'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  error: { type: String, default: '' },
  // Always open, without the disclosure row (inside advanced settings).
  inline: { type: Boolean, default: false }
})

const { t } = useI18n()
const root = ref(null)
const groupId = useId()
const pendingSwitch = ref(null)
const modeSwitchNotice = ref('')
const lastSwitchSnapshot = ref(null)

const activePortMode = computed(() => {
  if (props.draft.listen_mode === 'tls_sni') return 'tlsSni'
  if (props.draft.listen_mode === 'proxy') return 'proxy'
  if (props.draft.port_range_enabled) return 'range'
  return 'single'
})

const portModeCards = computed(() => [
  {
    id: 'single',
    title: t('serviceWizard.entryStep.portModes.single'),
    desc: t('serviceWizard.entryStep.portModes.singleDesc'),
    example: t('serviceWizard.entryStep.portModes.singleExample')
  },
  {
    id: 'range',
    title: t('serviceWizard.entryStep.portModes.range'),
    desc: t('serviceWizard.entryStep.portModes.rangeDesc'),
    example: t('serviceWizard.entryStep.portModes.rangeExample')
  },
  {
    id: 'tlsSni',
    title: t('serviceWizard.entryStep.portModes.tlsSni'),
    desc: t('serviceWizard.entryStep.portModes.tlsSniDesc'),
    example: t('serviceWizard.entryStep.portModes.tlsSniExample')
  },
  {
    id: 'proxy',
    title: t('serviceWizard.entryStep.portModes.proxy'),
    desc: t('serviceWizard.entryStep.portModes.proxyDesc'),
    example: t('serviceWizard.entryStep.portModes.proxyExample')
  }
])

function protocolDisplayLabel(protocol) {
  const normalized = String(protocol || '').trim().toLowerCase()
  if (normalized === 'tcp_udp') return 'TCP + UDP'
  if (normalized === 'udp') return 'UDP'
  return 'TCP'
}

function applyPortMode(id) {
  if (id === 'single') {
    props.draft.listen_mode = 'tcp'
    props.draft.port_range_enabled = false
  } else if (id === 'range') {
    props.draft.listen_mode = 'tcp'
    props.draft.port_range_enabled = true
  } else if (id === 'tlsSni') {
    props.draft.protocol = 'tcp'
    props.draft.listen_mode = 'tls_sni'
    props.draft.port_range_enabled = false
    if (!props.draft.listen_port) props.draft.listen_port = '443'
  } else if (id === 'proxy') {
    if (props.draft.protocol === 'tcp_udp') {
      props.draft.protocol = 'tcp'
    }
    props.draft.listen_mode = 'proxy'
    props.draft.port_range_enabled = false
    if (!props.draft.listen_port) props.draft.listen_port = '1080'
  }
}

function focusSelection() {
  nextTick(() => {
    const panel = root.value
    const target = props.inline || panel?.open ? panel?.querySelector('[aria-checked="true"]') : panel?.querySelector('summary')
    target?.focus({ preventScroll: true })
  })
}

function onModeKey(event) {
  if (event.isComposing || event.keyCode === 229 || event.ctrlKey || event.altKey || event.metaKey) return
  const modes = portModeCards.value
  const index = modes.findIndex(mode => mode.id === activePortMode.value)
  let next
  if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = modes.length - 1
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (index + modes.length - 1) % modes.length
  else if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (index + 1) % modes.length
  else return
  event.preventDefault()
  selectPortMode(modes[next].id)
}

watch(() => props.draft.protocol, () => {
  if (pendingSwitch.value && pendingSwitch.value.snapshot.protocol !== props.draft.protocol) pendingSwitch.value = null
  if (lastSwitchSnapshot.value && props.draft.protocol !== 'tcp') {
    lastSwitchSnapshot.value = null
    modeSwitchNotice.value = ''
  }
})

function selectPortMode(id) {
  pendingSwitch.value = null
  modeSwitchNotice.value = ''
  lastSwitchSnapshot.value = null

  const currentProtocol = String(props.draft.protocol || 'tcp').toLowerCase()
  const incompatibleTlsSni = id === 'tlsSni' && (currentProtocol === 'tcp_udp' || currentProtocol === 'udp')
  const incompatibleProxy = id === 'proxy' && currentProtocol === 'tcp_udp'

  if (incompatibleTlsSni || incompatibleProxy) {
    pendingSwitch.value = {
      id,
      modeTitle: t(`serviceWizard.entryStep.portModes.${id}`),
      protocolLabel: protocolDisplayLabel(currentProtocol),
      snapshot: {
        protocol: props.draft.protocol,
        listen_mode: props.draft.listen_mode,
        port_range_enabled: props.draft.port_range_enabled,
        listen_port: props.draft.listen_port
      }
    }
    nextTick(() => root.value?.querySelector('[data-testid="port-mode-switch-cancel-btn"]')?.focus())
    return
  }

  applyPortMode(id)
  focusSelection()
}

function confirmModeSwitch() {
  const pending = pendingSwitch.value
  if (!pending) return
  pending.snapshot.listen_port = props.draft.listen_port
  applyPortMode(pending.id)
  lastSwitchSnapshot.value = { ...pending.snapshot, appliedPort: props.draft.listen_port }
  modeSwitchNotice.value = t('serviceWizard.workbench.portModeSwitch.incompatibleNotice', {
    mode: pending.modeTitle,
    protocol: pending.protocolLabel
  })
  pendingSwitch.value = null
  focusSelection()
}

function cancelModeSwitch() {
  pendingSwitch.value = null
  focusSelection()
}

function undoModeSwitch() {
  const snap = lastSwitchSnapshot.value
  if (!snap) return
  props.draft.protocol = snap.protocol
  props.draft.listen_mode = snap.listen_mode
  props.draft.port_range_enabled = snap.port_range_enabled
  if (props.draft.listen_port === snap.appliedPort) props.draft.listen_port = snap.listen_port
  lastSwitchSnapshot.value = null
  modeSwitchNotice.value = ''
  focusSelection()
}
</script>

<style scoped>
.wiz-modes {
  min-width: 0;
}

.wiz-modes[open] {
  width: 100%;
}

.wiz-modes__summary {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  box-sizing: border-box;
  max-width: 100%;
  min-height: var(--control-height-sm);
  padding: var(--space-1) var(--space-2);
  margin-inline-start: calc(-1 * var(--space-2));
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.4;
  cursor: pointer;
  list-style: none;
  user-select: none;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.wiz-modes__summary::-webkit-details-marker { display: none; }
.wiz-modes__summary:hover,
.wiz-mode-card:hover { background: var(--color-bg-hover); }

.wiz-modes--custom .wiz-modes__summary,
.wiz-modes[open] .wiz-modes__summary {
  color: var(--color-primary);
}

.wiz-modes__summary:focus-visible,
.wiz-mode-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.wiz-modes__heading {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.wiz-modes__heading ~ .wiz-modes__panel { margin-top: var(--space-1-5); }

.wiz-modes__chevron {
  flex-shrink: 0;
  width: 0.9375rem;
  height: 0.9375rem;
}

.wiz-modes__label { overflow-wrap: anywhere; }
.wiz-modes__badge { font-weight: var(--font-semibold); }
.wiz-modes[open] .wiz-modes__chevron { transform: rotate(180deg); }
.wiz-modes__notice, .wiz-modes__panel { margin-top: var(--space-2-5); }

.wiz-port-modes {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-1-5);
}

.wiz-mode-card {
  min-height: var(--control-height-md);
  min-width: 0;
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  line-height: 1.35;
  text-align: start;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.wiz-mode-card--active,
.wiz-mode-card--active:hover {
  color: var(--color-primary);
  border-color: var(--color-primary-300);
  background: var(--color-primary-50);
}

.wiz-mode-card__head {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  overflow-wrap: anywhere;
}

.wiz-mode-card__dot {
  flex-shrink: 0;
  width: 0.8125rem;
  height: 0.8125rem;
  border: 1.5px solid var(--color-border-strong);
  border-radius: 50%;
  background: var(--color-bg-surface);
  box-sizing: border-box;
}

.wiz-mode-card--active .wiz-mode-card__dot {
  border: 4px solid var(--color-primary);
}

.wiz-mode-card__desc, .wiz-modes__error {
  margin: var(--space-2) 0 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.wiz-mode-card__example {
  display: block;
  color: var(--color-text-tertiary);
}

.wiz-modes__error { color: var(--color-danger-text); }

@container publisher (width < 36rem) {
  .wiz-port-modes { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .wiz-mode-card { min-height: var(--control-height-lg); }
}
@media (max-width: 640px) {
  .wiz-port-modes { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
