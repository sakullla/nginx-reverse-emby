<template>
  <div class="composer-type" data-testid="composer-type">
    <div class="composer-type__kinds" role="radiogroup" :aria-label="t('serviceWizard.typeStep.kindAria')">
      <button
        v-for="item in kinds"
        :key="item.id"
        type="button"
        role="radio"
        class="composer-type__kind"
        :class="{ 'composer-type__kind--active': draft.kind === item.id }"
        :aria-checked="draft.kind === item.id ? 'true' : 'false'"
        :tabindex="draft.kind === item.id ? 0 : -1"
        :data-testid="`wizard-kind-${item.id}`"
        @click="$emit('select-kind', item.id)"
        @keydown.left.prevent="$emit('select-kind', otherKind)"
        @keydown.right.prevent="$emit('select-kind', otherKind)"
      >
        <span class="composer-type__kind-icon" :class="item.icon" aria-hidden="true"></span>
        <span class="composer-type__kind-text">
          <span class="composer-type__kind-title">{{ item.title }}</span>
          <span class="composer-type__kind-desc">{{ item.desc }}</span>
        </span>
      </button>
    </div>

    <div class="composer-type__templates">
      <span :id="templatesLabelId" class="composer-type__templates-label">{{ t('serviceWizard.typeStep.templatesHeading') }}</span>
      <div class="composer-type__chips" role="group" :aria-labelledby="templatesLabelId">
        <button
          v-for="tpl in visibleTemplates"
          :key="tpl.id"
          type="button"
          class="composer-type__chip"
          :class="{ 'composer-type__chip--active': selectedTemplate === tpl.id }"
          :aria-pressed="selectedTemplate === tpl.id ? 'true' : 'false'"
          :title="t(`serviceWizard.typeStep.templates.${tpl.id}.desc`)"
          :data-testid="`wizard-template-${tpl.id}`"
          @click="$emit('select-template', tpl.id)"
        >
          <span v-if="selectedTemplate === tpl.id" class="composer-type__chip-check i-ph-check-bold" aria-hidden="true"></span>
          {{ t(`serviceWizard.typeStep.templates.${tpl.id}.title`) }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import { WIZARD_TEMPLATES } from './serviceTemplates'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  selectedTemplate: { type: String, default: '' }
})

defineEmits(['select-kind', 'select-template'])

const { t } = useI18n()
const templatesLabelId = `composer-templates-${useId()}`

const kinds = computed(() => [
  { id: 'web', icon: 'i-ph-globe-simple', title: t('serviceWizard.typeStep.webTitle'), desc: t('serviceWizard.typeStep.webDescription') },
  { id: 'port', icon: 'i-ph-plugs-connected', title: t('serviceWizard.typeStep.portTitle'), desc: t('serviceWizard.typeStep.portDescription') }
])

const otherKind = computed(() => (props.draft.kind === 'web' ? 'port' : 'web'))

const visibleTemplates = computed(() => (
  WIZARD_TEMPLATES.filter((item) => item.kind === props.draft.kind)
))
</script>

<style scoped>
.composer-type {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.composer-type__kinds {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.composer-type__kind {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.composer-type__kind:hover {
  background: var(--color-bg-hover);
}

.composer-type__kind--active,
.composer-type__kind--active:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.composer-type__kind:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.composer-type__kind-icon {
  flex-shrink: 0;
  width: 1.5rem;
  height: 1.5rem;
  color: var(--color-text-tertiary);
}

.composer-type__kind--active .composer-type__kind-icon {
  color: var(--color-primary);
}

.composer-type__kind-text {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.composer-type__kind-title {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.composer-type__kind-desc {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.composer-type__templates {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.composer-type__templates-label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.composer-type__chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.composer-type__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 2rem;
  max-width: 100%;
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.composer-type__chip:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.composer-type__chip--active,
.composer-type__chip--active:hover {
  border-color: transparent;
  background: var(--color-primary-100);
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.composer-type__chip:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.composer-type__chip-check {
  width: 0.875rem;
  height: 0.875rem;
}

@media (max-width: 640px) {
  .composer-type__kind {
    padding: var(--space-2-5) var(--space-3);
  }

  .composer-type__kind-desc {
    display: none;
  }
}
</style>
