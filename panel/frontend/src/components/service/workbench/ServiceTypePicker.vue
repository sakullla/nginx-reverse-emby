<template>
  <div class="service-type-picker">
    <div class="service-type-picker__type" data-testid="workbench-kind-tier">
      <span class="service-type-picker__label">{{ t('serviceWizard.typeStep.kindAria') }}</span>
      <BaseSegmented
        class="service-type-picker__switch"
        :model-value="kind"
        :options="kindOptions"
        :aria-label="t('serviceWizard.typeStep.kindAria')"
        data-testid="workbench-kind-group"
        block
        @update:model-value="$emit('select-kind', $event)"
      />
    </div>
    <div
      v-if="showPresets"
      class="service-type-picker__presets"
      :data-testid="web ? 'workbench-web-presets' : 'workbench-quick-ports'"
    >
      <div class="service-type-picker__heading" data-testid="workbench-preset-tier">
        <span class="service-type-picker__label">{{ t('serviceWizard.workbench.quickPresetsTitle') }}</span>
        <span class="service-type-picker__hint">{{ t('serviceWizard.workbench.quickPresetsHint') }}</span>
      </div>
      <div
        class="svc-wb__preset-cards"
        :class="{ 'svc-wb__preset-cards--ports': !web }"
        role="group"
        :aria-label="t(web ? 'serviceWizard.workbench.presetLabel' : 'serviceWizard.workbench.quickPortsLabel')"
      >
        <button
          v-for="item in choices"
          :key="item.id"
          type="button"
          class="svc-wb__preset-card"
          :data-preset-tone="visuals[item.id].tone"
          :aria-pressed="selected === item.id"
          :title="item.detail"
          :data-testid="(web ? 'wizard-template-' : 'quick-port-') + item.id"
          @click="choose(item.id)"
        >
          <span class="svc-wb__preset-icon-tray" aria-hidden="true">
            <span :class="visuals[item.id].icon"></span>
          </span>
          <span class="svc-wb__preset-title">{{ item.title }}</span>
          <span class="svc-wb__preset-desc" :class="{ 'svc-wb__preset-desc--mono': item.ports }">{{ item.hint }}</span>
          <span v-if="selected === item.id" class="svc-wb__preset-check" aria-hidden="true">
            <span class="i-ph-check-bold"></span>
          </span>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseSegmented } from '../../base'
import { useI18n } from '../../../i18n'
import { getWebScenePresets, PORT_QUICK_PRESETS } from '../composer/serviceTemplates.js'

const props = defineProps({
  kind: { type: String, required: true },
  showPresets: { type: Boolean, default: true },
  selected: { type: String, default: '' }
})
const emit = defineEmits(['select-kind', 'select-web', 'select-port', 'select-proxy'])
const { t } = useI18n()
const web = computed(() => props.kind === 'web')
const kindOptions = computed(() => ['web', 'port'].map(kind => ({
  value: kind,
  label: t(`serviceWizard.typeStep.${kind}Title`),
  iconClass: kind === 'web' ? 'i-ph-globe' : 'i-ph-arrows-left-right',
  testId: `wizard-kind-${kind}`
})))

const visuals = {
  webEmby: { icon: 'i-ph-film-strip', tone: 'udp' },
  webNas: { icon: 'i-ph-hard-drives', tone: 'http' },
  webSite: { icon: 'i-ph-globe-simple', tone: 'https' },
  portSsh: { icon: 'i-ph-terminal-window', tone: 'tcp' },
  portGameTcp: { icon: 'i-ph-game-controller', tone: 'https' },
  portDatabase: { icon: 'i-ph-database', tone: 'quic' },
  portProxy: { icon: 'i-ph-shield-check', tone: 'proxy' }
}

function scenario(id) {
  return {
    id,
    title: id === 'portProxy' ? t('serviceWizard.workbench.quickPorts.proxy') : t(`serviceWizard.typeStep.templates.${id}.title`),
    hint: t(`serviceWizard.workbench.presetHints.${id}`),
    detail: t(`serviceWizard.typeStep.templates.${id}.desc`)
  }
}

const choices = computed(() => {
  if (web.value) return getWebScenePresets().map(item => scenario(item.id))
  return [...PORT_QUICK_PRESETS.map(preset => {
    const name = t(preset.labelKey)
    return {
      id: preset.id,
      title: name,
      hint: `:${preset.listen_port} → :${preset.backend_port}`,
      ports: true,
      detail: t('serviceWizard.workbench.portPresetApplied', { name, entry: preset.listen_port, target: preset.backend_port })
    }
  }), scenario('portProxy')]
})

function choose(id) {
  if (web.value) emit('select-web', id)
  else if (id === 'portProxy') emit('select-proxy')
  else emit('select-port', id)
}
</script>

<style scoped>
.service-type-picker {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  padding-bottom: var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.service-type-picker__type,
.service-type-picker__presets {
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
}

.service-type-picker__heading {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
}

.service-type-picker__label {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.service-type-picker__hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.service-type-picker__switch :deep(.base-segmented__item) {
  gap: var(--space-1-5);
  min-height: 2.25rem;
  font-weight: var(--font-medium);
}

.svc-wb__preset-cards {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
}

.svc-wb__preset-cards--ports { grid-template-columns: repeat(4, minmax(0, 1fr)); }

.svc-wb__preset-card {
  --preset-color: var(--color-proto-https-text);
  --preset-bg: var(--color-proto-https-bg);
  position: relative;
  min-width: 0;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-content: center;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  padding: var(--space-3);
  text-align: left;
  box-shadow: var(--shadow-xs);
  font: inherit;
  cursor: pointer;
  transition: border-color var(--duration-fast), background-color var(--duration-fast), box-shadow var(--duration-fast);
}
.svc-wb__preset-card[data-preset-tone="udp"] {
  --preset-color: var(--color-proto-udp-text);
  --preset-bg: var(--color-proto-udp-bg);
}
.svc-wb__preset-card[data-preset-tone="http"],
.svc-wb__preset-card[data-preset-tone="quic"] {
  --preset-color: var(--color-proto-sni-text);
  --preset-bg: var(--color-proto-sni-bg);
}
.svc-wb__preset-card[data-preset-tone="tcp"] {
  --preset-color: var(--color-proto-tcp-text);
  --preset-bg: var(--color-proto-tcp-bg);
}
.svc-wb__preset-card[data-preset-tone="proxy"] {
  --preset-color: var(--color-proto-proxy-text);
  --preset-bg: var(--color-proto-proxy-bg);
}

.svc-wb__preset-card:hover { background: var(--color-bg-hover); border-color: var(--color-primary); }
.svc-wb__preset-card[aria-pressed="true"] {
  border-color: var(--color-primary);
  box-shadow: inset 0 0 0 1px var(--color-primary);
  background: var(--color-primary-50);
}
.svc-wb__preset-card[aria-pressed="true"] .svc-wb__preset-title { color: var(--color-primary); }

.svc-wb__preset-icon-tray {
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: 2.125rem;
  grid-row: span 2;
  border-radius: var(--radius-md);
  background: var(--preset-bg);
  color: var(--preset-color);
  font-size: 1.125rem;
}

.svc-wb__preset-title {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  line-height: 1.35;
}

.svc-wb__preset-desc {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.4;
  text-wrap: balance;
  overflow-wrap: anywhere;
}
.svc-wb__preset-desc--mono { font-family: var(--font-mono); }

.svc-wb__preset-check {
  position: absolute;
  top: -0.25rem;
  right: -0.25rem;
  width: 1.125rem;
  height: 1.125rem;
  display: grid;
  place-items: center;
  border-radius: var(--radius-full);
  background: var(--color-button-bg);
  color: var(--color-button-ink);
  font-size: 0.625rem;
  box-shadow: 0 0 0 2px var(--wb-surface);
}

.svc-wb__preset-cards--ports .svc-wb__preset-card {
  align-content: start;
  gap: var(--space-1) var(--space-1-5);
}
.svc-wb__preset-cards--ports .svc-wb__preset-icon-tray { grid-row: 1; width: 1.5rem; height: 1.5rem; font-size: 1rem; }
.svc-wb__preset-cards--ports .svc-wb__preset-desc { grid-column: 1 / -1; }

@container publisher (width < 40rem) {
  .svc-wb__preset-cards--ports { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .svc-wb__preset-card { padding: var(--space-2); gap: var(--space-1) var(--space-1-5); }
  .svc-wb__preset-title { font-size: var(--text-xs); }
}

@container publisher (width < 32rem) {
  .service-type-picker { gap: var(--space-3); padding-bottom: var(--space-3); }
  .service-type-picker__type > .service-type-picker__label,
  .svc-wb__preset-cards:not(.svc-wb__preset-cards--ports) .svc-wb__preset-desc {
    position: absolute;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
    overflow: hidden;
    white-space: nowrap;
  }
  .svc-wb__preset-cards:not(.svc-wb__preset-cards--ports) .svc-wb__preset-card {
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    justify-items: center;
    text-align: center;
    padding: var(--space-2) var(--space-1);
  }
  .svc-wb__preset-icon-tray { width: 1.875rem; height: 1.875rem; font-size: 1.125rem; }
  .svc-wb__preset-desc { font-size: 0.6875rem; }
  .svc-wb__preset-title { text-wrap: balance; overflow-wrap: anywhere; }
}

@container publisher (width < 20rem) {
  .service-type-picker__switch :deep(.base-segmented__item) { font-size: var(--text-xs); padding-inline: var(--space-1); gap: var(--space-1); }
  .service-type-picker__switch :deep(.base-segmented__glyph) { display: none; }
  .service-type-picker__hint { font-size: 0.6875rem; }
  .svc-wb__preset-cards--ports .svc-wb__preset-card { padding: var(--space-1-5); }
}
</style>
