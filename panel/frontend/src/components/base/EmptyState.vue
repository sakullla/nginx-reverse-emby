<template>
  <div
    class="empty-state-container"
    :class="{ 'empty-state-container--compact': compact }"
    role="status"
  >
    <div class="empty-state-icon" aria-hidden="true">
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

const props = defineProps({
  icon: {
    type: String,
    default: '📋'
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
  text-align: center;
  padding: var(--space-16) var(--space-6);
  animation: fadeIn 0.5s ease-out;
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
  margin-bottom: var(--space-5);
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs), 0 0 0 6px var(--color-bg-subtle);
  font-size: var(--text-3xl);
  color: var(--color-text-tertiary);
}

.empty-state-icon :deep(svg) {
  width: 28px;
  height: 28px;
}

.empty-state-container--compact .empty-state-icon {
  margin-bottom: var(--space-3);
}

.empty-state-title {
  font-size: var(--text-lg);
  letter-spacing: -0.02em;
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin-bottom: var(--space-2);
}

.empty-state-container--compact .empty-state-title {
  font-size: var(--text-base);
}

.empty-state-description {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  margin-bottom: var(--space-6);
  max-width: 400px;
  margin-left: auto;
  margin-right: auto;
  line-height: 1.625;
}

.empty-state-container--compact .empty-state-description {
  font-size: var(--text-sm);
  margin-bottom: var(--space-4);
}

.empty-state-action {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--space-3);
  margin-top: var(--space-6);
}

.empty-state-learn {
  color: var(--color-primary);
  font-size: var(--text-sm);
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
    padding: var(--space-12) var(--space-4);
  }

  .empty-state-icon {
    font-size: var(--text-2xl);
  }

  .empty-state-title {
    font-size: var(--text-lg);
  }

  .empty-state-description {
    font-size: var(--text-sm);
  }
}

@media (prefers-reduced-motion: reduce) {
  .empty-state-container {
    animation: none;
  }
}
</style>
