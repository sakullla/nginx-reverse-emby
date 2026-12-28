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
  display: flex;
  flex-direction: column;
  min-height: 100dvh;
  box-sizing: border-box;
  background:
    radial-gradient(
      ellipse 68% 42% at 50% 0%,
      color-mix(in srgb, var(--color-primary) 4.5%, transparent),
      transparent 72%
    ),
    var(--color-bg-canvas);
  color: var(--color-text-primary);
  padding: env(safe-area-inset-top, 0px) max(var(--space-5), env(safe-area-inset-right))
    calc(var(--space-10) + env(safe-area-inset-bottom)) max(var(--space-5), env(safe-area-inset-left));
}

.auth-tools {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
  max-width: var(--page-max-width);
  margin-inline: auto;
  padding-block: var(--space-4);
  flex-shrink: 0;
}

.auth-tools :deep(.lang-switcher) {
  border: 0;
  background: transparent;
}

.auth-stage {
  width: 100%;
  max-width: 24rem;
  margin: auto;
  padding-block: var(--space-6) clamp(2.5rem, 9svh, 5.5rem);
}

.auth-shell--setup .auth-stage {
  max-width: 28.5rem;
  padding-block: var(--space-4) clamp(1.5rem, 6svh, 4rem);
}

.auth-heading {
  display: grid;
  justify-items: center;
  gap: var(--space-2-5);
  margin-bottom: var(--space-7);
  text-align: center;
  text-wrap: balance;
}

.auth-mark {
  display: flex;
  width: 2.75rem;
  height: 2.75rem;
  margin-bottom: var(--space-2);
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow: 0 0 0 6px var(--color-primary-50);
}

.auth-heading h1 {
  font-size: clamp(1.375rem, 3.6vw, var(--text-3xl));
  font-weight: var(--font-semibold);
  line-height: 1.28;
  letter-spacing: -0.03em;
  margin: 0;
  outline: none;
}

.auth-heading :slotted(p) {
  margin: 0;
  max-width: 36ch;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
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
    margin: clamp(1.5rem, 16svh, 5rem) auto auto;
    padding-block: 0;
  }

  .auth-shell--setup .auth-stage {
    margin: var(--space-4) auto auto;
    padding-block: 0;
  }
}

@media (max-height: 680px) {
  .auth-stage, .auth-shell--setup .auth-stage {
    margin: var(--space-3) auto auto;
    padding-block: 0;
  }

  .auth-heading {
    margin-bottom: var(--space-5);
    gap: var(--space-2);
  }

  .auth-mark {
    width: 2.5rem;
    height: 2.5rem;
    margin-bottom: var(--space-1);
  }
}
</style>
