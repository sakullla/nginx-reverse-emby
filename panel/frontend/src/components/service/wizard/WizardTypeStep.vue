<template>
  <div class="wiz-step" data-testid="wizard-step-type">
    <div class="wiz-step__intro">
      <h2 class="wiz-step__title">{{ t('serviceWizard.typeStep.heading') }}</h2>
      <p class="wiz-step__subtitle">{{ t('serviceWizard.typeStep.subtitle') }}</p>
    </div>

    <div class="wiz-kind-grid" role="radiogroup" :aria-label="t('serviceWizard.typeStep.heading')">
      <button
        type="button"
        role="radio"
        class="wiz-kind-card"
        :class="{ 'wiz-kind-card--active': draft.kind === 'web' }"
        :aria-checked="draft.kind === 'web' ? 'true' : 'false'"
        data-testid="wizard-kind-web"
        @click="$emit('select-kind', 'web')"
      >
        <div class="wiz-kind-card__head">
          <span class="wiz-kind-card__icon" aria-hidden="true">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="12" cy="12" r="9" />
              <path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" />
            </svg>
          </span>
          <span class="wiz-kind-card__title">{{ t('serviceWizard.typeStep.webTitle') }}</span>
        </div>
        <p class="wiz-kind-card__desc">{{ t('serviceWizard.typeStep.webDescription') }}</p>
        <p class="wiz-kind-card__examples">{{ t('serviceWizard.typeStep.webExamples') }}</p>
      </button>

      <button
        type="button"
        role="radio"
        class="wiz-kind-card"
        :class="{ 'wiz-kind-card--active': draft.kind === 'port' }"
        :aria-checked="draft.kind === 'port' ? 'true' : 'false'"
        data-testid="wizard-kind-port"
        @click="$emit('select-kind', 'port')"
      >
        <div class="wiz-kind-card__head">
          <span class="wiz-kind-card__icon" aria-hidden="true">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="3" y="4" width="18" height="16" rx="2" />
              <path d="m7 9 3 3-3 3M13 15h4" />
            </svg>
          </span>
          <span class="wiz-kind-card__title">{{ t('serviceWizard.typeStep.portTitle') }}</span>
        </div>
        <p class="wiz-kind-card__desc">{{ t('serviceWizard.typeStep.portDescription') }}</p>
        <p class="wiz-kind-card__examples">{{ t('serviceWizard.typeStep.portExamples') }}</p>
      </button>
    </div>

    <div class="wiz-templates">
      <div class="wiz-templates__head">
        <h3 class="wiz-templates__title">{{ t('serviceWizard.typeStep.templatesHeading') }}</h3>
        <p class="wiz-templates__subtitle">{{ t('serviceWizard.typeStep.templatesSubtitle') }}</p>
      </div>

      <div class="wiz-templates__grid">
        <button
          v-for="tpl in visibleTemplates"
          :key="tpl.id"
          type="button"
          class="wiz-template-card"
          :class="{ 'wiz-template-card--active': selectedTemplate === tpl.id }"
          :data-testid="`wizard-template-${tpl.id}`"
          @click="$emit('select-template', tpl.id)"
        >
          <div class="wiz-template-card__top">
            <span class="wiz-template-card__title">{{ t(`serviceWizard.typeStep.templates.${tpl.id}.title`) }}</span>
            <BaseBadge v-if="selectedTemplate === tpl.id" tone="primary" size="sm">
              {{ t('serviceWizard.typeStep.templateSelected') }}
            </BaseBadge>
          </div>
          <p class="wiz-template-card__desc">{{ t(`serviceWizard.typeStep.templates.${tpl.id}.desc`) }}</p>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge } from '../../base'
import { WIZARD_TEMPLATES } from './wizardTemplates'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  selectedTemplate: { type: String, default: '' }
})

defineEmits(['select-kind', 'select-template'])

const { t } = useI18n()

const visibleTemplates = computed(() => (
  WIZARD_TEMPLATES.filter((item) => item.kind === props.draft.kind)
))
</script>

<style scoped>
.wiz-step {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
}

.wiz-step__intro {
  display: grid;
  gap: var(--space-1);
}

.wiz-step__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-step__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.wiz-kind-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3-5);
}

.wiz-kind-card {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-4);
  border: 1.5px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.wiz-kind-card:hover {
  border-color: var(--color-primary-300);
  background: var(--color-bg-hover);
}

.wiz-kind-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: 0 0 0 1px var(--color-primary);
}

.wiz-kind-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.wiz-kind-card__head {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
}

.wiz-kind-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-primary);
  flex-shrink: 0;
}

.wiz-kind-card--active .wiz-kind-card__icon {
  background: var(--color-primary);
  color: var(--color-on-primary);
}

.wiz-kind-card__title {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-kind-card__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.wiz-kind-card__examples {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.wiz-templates {
  display: grid;
  gap: var(--space-3);
}

.wiz-templates__head {
  display: grid;
  gap: 2px;
}

.wiz-templates__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-templates__subtitle {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.wiz-templates__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2-5);
}

.wiz-template-card {
  display: grid;
  gap: var(--space-1-5);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background var(--duration-fast) var(--ease-default);
}

.wiz-template-card:hover {
  border-color: var(--color-primary-300);
  background: var(--color-bg-hover);
}

.wiz-template-card--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
}

.wiz-template-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.wiz-template-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.wiz-template-card__title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-template-card__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

@media (max-width: 720px) {
  .wiz-kind-grid,
  .wiz-templates__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
