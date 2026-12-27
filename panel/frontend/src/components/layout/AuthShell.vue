<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <header class="auth-tools">
      <LanguageSwitcher compact />
      <ThemeSelector v-if="themeContext" />
    </header>

    <main class="auth-stage">
      <div class="auth-heading">
        <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
        <h1 ref="heading" tabindex="-1">{{ title }}</h1>
        <slot name="subtitle" />
      </div>
      <slot />
    </main>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import BrandMark from '../base/BrandMark.vue'
import ThemeSelector from '../base/ThemeSelector.vue'
import LanguageSwitcher from '../base/LanguageSwitcher.vue'
import { useOptionalTheme } from '../../context/ThemeContext'

defineProps({
  title: { type: String, required: true },
  setup: Boolean
})

const themeContext = useOptionalTheme()
const heading = ref(null)
defineExpose({ focusHeading: () => heading.value?.focus() })
</script>

<style scoped>
.auth-shell {
  min-height: 100dvh;
  box-sizing: border-box;
  background: var(--color-bg-canvas);
  color: var(--color-text-primary);
  padding: env(safe-area-inset-top, 0px) max(var(--space-5), env(safe-area-inset-right))
    calc(var(--space-10) + env(safe-area-inset-bottom)) max(var(--space-5), env(safe-area-inset-left));
}

.auth-tools {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  padding-block: var(--space-4);
}

.auth-tools :deep(.lang-switcher) {
  border: 0;
  background: transparent;
}

.auth-stage {
  width: 100%;
  max-width: 23rem;
  margin: clamp(1.5rem, 32svh - 6rem, 17rem) auto 0;
}

.auth-shell--setup .auth-stage {
  max-width: 28rem;
  margin-top: clamp(1rem, 21svh - 6.5rem, 11rem);
}

.auth-heading {
  display: grid;
  justify-items: center;
  gap: var(--space-3);
  margin-bottom: var(--space-8);
  text-align: center;
  text-wrap: balance;
}

.auth-mark {
  display: flex;
  width: 2.75rem;
  height: 2.75rem;
  margin-bottom: var(--space-1-5);
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
}

.auth-heading h1 {
  font-size: clamp(1.5rem, 4vw, var(--text-3xl));
  line-height: 1.3;
  letter-spacing: -0.035em;
  margin: 0;
  outline: none;
}

.auth-heading :slotted(p) {
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.auth-stage :deep(.btn--lg) {
  min-height: 2.875rem;
  font-size: var(--text-base);
}

@media (max-width: 600px) {
  .auth-tools {
    margin-inline-end: calc(-1 * var(--space-2));
    padding-block: var(--space-3);
  }

  .auth-stage {
    margin-top: clamp(1.5rem, 24svh - 5rem, 9rem);
  }

  .auth-shell--setup .auth-stage {
    margin-top: var(--space-5);
  }
}

@media (max-height: 680px) {
  .auth-stage, .auth-shell--setup .auth-stage {
    margin-top: var(--space-3);
  }

  .auth-heading {
    margin-bottom: var(--space-6);
    gap: var(--space-2);
  }

  .auth-mark {
    width: 2.5rem;
    height: 2.5rem;
  }
}
</style>
