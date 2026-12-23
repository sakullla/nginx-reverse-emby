<template>
  <div
    class="empty-state-container"
    :class="{
      'empty-state-container--compact': compact,
      'empty-state-container--illustrated': Boolean(illustration),
    }"
    role="status"
  >
    <EmptyIllustration
      v-if="illustration"
      class="empty-state-illustration"
      :name="illustration"
      :size="compact ? 'sm' : 'md'"
    />
    <div v-else class="empty-state-icon" aria-hidden="true">
      <slot name="icon">{{ icon }}</slot>
    </div>
    <h3 class="empty-state-title">{{ title || t('ui.empty.title') }}</h3>
    <p v-if="resolvedDescription" class="empty-state-description">{{ resolvedDescription }}</p>
    <div v-if="$slots.action || learnMoreHref" class="empty-state-action">
      <slot name="action" />
      <a
        v-if="learnMoreHref"
        class="empty-state-learn"
        :href="learnMoreHref"
        target="_blank"
        rel="noopener noreferrer"
      >{{ learnMoreLabel || t('ui.field.learnMore') }}</a>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import EmptyIllustration from './EmptyIllustration.vue'

const props = defineProps({
  icon: {
    type: String,
    default: '📋'
  },
  // Token-coloured scene instead of the icon tile: services, nodes, certs,
  // logs, search, plugins or generic. Empty keeps the icon / #icon slot.
  illustration: {
    type: String,
    default: ''
  },
  // Empty string falls back to the generic localized title.
  title: {
    type: String,
    default: ''
  },
  // undefined → generic localized hint; '' hides the description.
  description: {
    type: String,
    default: undefined
  },
  compact: {
    type: Boolean,
    default: false
  },
  learnMoreHref: {
    type: String,
    default: ''
  },
  learnMoreLabel: {
    type: String,
    default: ''
  }
})

const { t } = useI18n()
const resolvedDescription = computed(() => (props.description === undefined ? t('ui.empty.description') : props.description))
</script>

<style scoped>
.empty-state-container {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: var(--space-12) var(--space-6);
  border-radius: var(--radius-card);
  animation: fadeIn var(--duration-slow) var(--ease-default);
}

.empty-state-container--compact {
  padding: var(--space-8) var(--space-4);
}

.empty-state-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  margin-bottom: var(--space-4);
  border-radius: var(--radius-2xl);
  background: var(--color-primary-50);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-primary) 22%, var(--color-border-default));
  font-size: var(--text-3xl);
  color: var(--color-primary);
}

.empty-state-icon :deep(svg) {
  width: 28px;
  height: 28px;
}

.empty-state-illustration {
  margin-bottom: var(--space-4);
}

.empty-state-container--compact .empty-state-icon {
  width: 52px;
  height: 52px;
  margin-bottom: var(--space-3);
  font-size: var(--text-2xl);
}

.empty-state-container--compact .empty-state-illustration {
  margin-bottom: var(--space-3);
}

.empty-state-title {
  margin: 0 0 var(--space-1-5);
  font-size: var(--text-lg);
  letter-spacing: -0.015em;
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.empty-state-container--compact .empty-state-title {
  font-size: var(--text-base);
}

.empty-state-description {
  margin: 0 auto;
  max-width: 30rem;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.65;
  text-wrap: pretty;
}

.empty-state-action {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-3);
  margin-top: var(--space-5);
}

.empty-state-learn {
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.empty-state-learn:hover {
  text-decoration: underline;
}

.empty-state-container--compact .empty-state-action {
  margin-top: var(--space-4);
}

@media (max-width: 768px) {
  .empty-state-container {
    padding: var(--space-10) var(--space-4);
  }
}

@media (prefers-reduced-motion: reduce) {
  .empty-state-container {
    animation: none;
  }
}
</style>
