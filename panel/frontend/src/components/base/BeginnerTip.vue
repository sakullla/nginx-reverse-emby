<template>
  <aside
    v-if="!dismissed"
    class="beginner-tip"
    :class="[`beginner-tip--${tone}`, { 'beginner-tip--compact': compact }]"
    role="note"
    data-testid="beginner-tip"
  >
    <span class="beginner-tip__icon" aria-hidden="true">
      <span :class="icon"></span>
    </span>
    <div class="beginner-tip__body">
      <div v-if="title || badgeText" class="beginner-tip__head">
        <span v-if="badgeText" class="beginner-tip__badge">{{ badgeText }}</span>
        <strong v-if="title" class="beginner-tip__title">{{ title }}</strong>
      </div>
      <div v-if="description || $slots.default" class="beginner-tip__content">
        <slot><p>{{ description }}</p></slot>
      </div>
      <div v-if="$slots.actions || learnMoreHref" class="beginner-tip__actions">
        <slot name="actions" />
        <a
          v-if="learnMoreHref"
          class="beginner-tip__link"
          :href="learnMoreHref"
          target="_blank"
          rel="noopener noreferrer"
        >
          <span>{{ learnMoreLabel || t('ui.field.learnMore') }}</span>
          <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
        </a>
      </div>
    </div>
    <button
      v-if="dismissible"
      type="button"
      class="beginner-tip__dismiss"
      :aria-label="t('ui.dismiss')"
      data-testid="beginner-tip-dismiss"
      @click="handleDismiss"
    >
      <span class="i-ph-x" aria-hidden="true"></span>
    </button>
  </aside>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  title: { type: String, default: '' },
  description: { type: String, default: '' },
  badge: { type: [String, Boolean], default: false },
  icon: { type: String, default: 'i-ph-sparkle' },
  tone: {
    type: String,
    default: 'accent',
    validator: (value) => ['accent', 'info', 'neutral'].includes(value),
  },
  compact: { type: Boolean, default: false },
  dismissible: { type: Boolean, default: false },
  storageKey: { type: String, default: '' },
  learnMoreHref: { type: String, default: '' },
  learnMoreLabel: { type: String, default: '' },
})

const emit = defineEmits(['dismiss'])
const { t } = useI18n()

function readDismissed() {
  if (!props.dismissible || !props.storageKey) return false
  try {
    return localStorage.getItem(props.storageKey) === '1'
  } catch {
    return false
  }
}

const dismissed = ref(readDismissed())

const badgeText = computed(() => {
  if (typeof props.badge === 'string' && props.badge.trim()) return props.badge.trim()
  if (props.badge === true) return t('ui.beginnerTip.badge')
  return ''
})

function handleDismiss() {
  dismissed.value = true
  if (props.storageKey) {
    try {
      localStorage.setItem(props.storageKey, '1')
    } catch {
      // ignore storage errors
    }
  }
  emit('dismiss')
}
</script>

<style scoped>
.beginner-tip {
  --tip-accent: var(--color-primary);
  --tip-bg: var(--color-primary-50);
  --tip-border: color-mix(in srgb, var(--color-primary) 20%, var(--color-border-subtle));
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--tip-border);
  border-radius: var(--radius-card);
  background: var(--tip-bg);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
  box-sizing: border-box;
  min-width: 0;
}

.beginner-tip--compact {
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-lg);
  font-size: var(--text-xs);
}

.beginner-tip--info {
  --tip-accent: var(--color-info-text);
  --tip-bg: var(--color-info-50);
  --tip-border: var(--color-info-border);
}

.beginner-tip--neutral {
  --tip-accent: var(--color-text-secondary);
  --tip-bg: var(--color-bg-subtle);
  --tip-border: var(--color-border-default);
}

.beginner-tip__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  border: 1px solid var(--tip-border);
  color: var(--tip-accent);
  font-size: 1.05rem;
  flex-shrink: 0;
}

.beginner-tip--compact .beginner-tip__icon {
  width: 1.625rem;
  height: 1.625rem;
  font-size: 0.9rem;
}

.beginner-tip__body {
  flex: 1 1 auto;
  min-width: 0;
  display: grid;
  gap: var(--space-1);
}

.beginner-tip__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.beginner-tip__badge {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid var(--tip-border);
  color: var(--tip-accent);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
}

.beginner-tip__title {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.beginner-tip__content :deep(p) {
  margin: 0;
}

.beginner-tip__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2-5);
  margin-top: var(--space-1-5);
}

.beginner-tip__link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.beginner-tip__link:hover {
  text-decoration: underline;
}

.beginner-tip__dismiss {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  margin: -2px -4px 0 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.beginner-tip__dismiss:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.beginner-tip__dismiss:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
</style>
