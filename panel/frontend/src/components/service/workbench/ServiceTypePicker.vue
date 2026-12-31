<template>
  <div class="service-type-picker">
    <div class="service-type-picker__type" data-testid="workbench-kind-tier">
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
      <span class="service-type-picker__preset-label" data-testid="workbench-preset-tier">
        {{ t('serviceWizard.workbench.presetLabel') }}
      </span>
      <div
        class="svc-wb__preset-pills"
        :class="{ 'svc-wb__preset-pills--port': !web }"
        role="group"
        :aria-label="t(web ? 'serviceWizard.workbench.presetLabel' : 'serviceWizard.workbench.quickPortsLabel')"
      >
        <button
          v-for="item in choices"
          :key="item.id"
          type="button"
          class="svc-wb__preset-pill"
          :aria-pressed="selected === item.id"
          :title="item.detail"
          :data-testid="(web ? 'wizard-template-' : 'quick-port-') + item.id"
          @click="choose(item.id)"
        >
          <span>{{ item.title }}</span>
          <span v-if="item.ports" class="svc-wb__preset-pill-port">{{ item.shortPort }}</span>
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
const kindOptions = computed(() => ['web', 'port'].map((kind) => ({
  value: kind,
  label: t(`serviceWizard.typeStep.${kind}Title`),
  iconClass: kind === 'web' ? 'i-ph-globe' : 'i-ph-arrows-left-right',
  testId: `wizard-kind-${kind}`
})))

function scenario(id) {
  return {
    id,
    title: id === 'portProxy' ? t('serviceWizard.workbench.quickPorts.proxy') : t(`serviceWizard.typeStep.templates.${id}.title`),
    detail: t(`serviceWizard.typeStep.templates.${id}.desc`)
  }
}

const choices = computed(() => {
  if (web.value) return getWebScenePresets().map((item) => scenario(item.id))
  return [...PORT_QUICK_PRESETS.map((preset) => {
    const name = t(preset.labelKey)
    return {
      id: preset.id,
      title: name,
      shortPort: `:${preset.backend_port}`,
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
  gap: var(--space-2);
  min-width: 0;
}

.service-type-picker__type {
  min-width: 0;
}

.service-type-picker__switch :deep(.base-segmented__item) {
  gap: var(--space-1-5);
  min-height: 2.5rem;
  font-weight: var(--font-medium);
}

.service-type-picker__presets {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.service-type-picker__preset-label {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.svc-wb__preset-pills {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-wb__preset-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 2.25rem;
  padding: 0 var(--space-2-5);
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.svc-wb__preset-pill:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.svc-wb__preset-pill[aria-pressed="true"] {
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.svc-wb__preset-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-wb__preset-pill-port {
  font-family: var(--font-mono);
  font-size: 0.7rem;
  color: var(--color-text-tertiary);
}

.svc-wb__preset-pill[aria-pressed="true"] .svc-wb__preset-pill-port {
  color: var(--color-primary);
}

@container publisher (width <= 27rem) {
  .service-type-picker__switch :deep(.base-segmented__item),
  .svc-wb__preset-pill {
    min-height: 2.75rem;
  }

  .service-type-picker__preset-label { display: none; }
  .svc-wb__preset-pills { flex: 1; gap: var(--space-1); justify-content: space-between; }
  .svc-wb__preset-pills--port { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .svc-wb__preset-pills--port .svc-wb__preset-pill { justify-content: center; }
  .svc-wb__preset-pill { padding-inline: var(--space-1); }
}
</style>
