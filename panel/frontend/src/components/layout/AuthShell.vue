<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <div class="auth-shell__backdrop" aria-hidden="true"></div>

    <header class="auth-tools">
      <div class="auth-tools__pill">
        <LanguageSwitcher compact />
        <ThemeSelector v-if="themeContext" />
      </div>
    </header>

    <main class="auth-stage">
      <div class="auth-card" data-testid="auth-card">
        <div class="auth-heading">
          <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
          <h1 ref="heading" tabindex="-1">{{ title }}</h1>
          <slot name="subtitle" />
        </div>
        <slot />
      </div>
      <div v-if="$slots.below" class="auth-below">
        <slot name="below" />
      </div>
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
  position: relative;
  isolation: isolate;
  display: flex;
  flex-direction: column;
  min-height: 100dvh;
  box-sizing: border-box;
  overflow-x: clip;
  background:
    radial-gradient(
      ellipse 72% 48% at 50% -6%,
      color-mix(in srgb, var(--color-primary) 11%, transparent),
      transparent 70%
    ),
    radial-gradient(
      ellipse 52% 38% at 50% 104%,
      color-mix(in srgb, var(--color-primary) 5%, transparent),
      transparent 72%
    ),
    var(--color-bg-canvas);
  color: var(--color-text-primary);
  padding: env(safe-area-inset-top, 0px) max(var(--space-5), env(safe-area-inset-right))
    calc(var(--space-8) + env(safe-area-inset-bottom)) max(var(--space-5), env(safe-area-inset-left));
}

/* Soft architectural micro-grid framing the center stage without visual noise */
.auth-shell__backdrop {
  position: fixed;
  inset: 0;
  z-index: -1;
  pointer-events: none;
  background-image:
    linear-gradient(
      to right,
      color-mix(in srgb, var(--color-border-strong) 34%, transparent) 1px,
      transparent 1px
    ),
    linear-gradient(
      to bottom,
      color-mix(in srgb, var(--color-border-strong) 34%, transparent) 1px,
      transparent 1px
    );
  background-size: 36px 36px;
  -webkit-mask-image: radial-gradient(ellipse 68% 62% at 50% 36%, #000 18%, transparent 78%);
  mask-image: radial-gradient(ellipse 68% 62% at 50% 36%, #000 18%, transparent 78%);
}

.auth-tools {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  width: 100%;
  max-width: var(--page-max-width);
  margin-inline: auto;
  padding-block: var(--space-4);
  flex-shrink: 0;
}

.auth-tools__pill {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: color-mix(in srgb, var(--color-bg-surface) 84%, transparent);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  box-shadow: var(--shadow-xs);
}

.auth-tools :deep(.lang-switcher) {
  border: 0;
  background: transparent;
}

.auth-stage {
  width: 100%;
  max-width: 26.5rem;
  margin: auto;
  padding-block: var(--space-4) clamp(2rem, 7svh, 4.5rem);
}

.auth-shell--setup .auth-stage {
  max-width: 31rem;
  padding-block: var(--space-3) clamp(1.5rem, 5svh, 3.5rem);
}

.auth-card {
  position: relative;
  padding: var(--space-8) var(--space-7);
  border-radius: var(--radius-2xl);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xl), var(--surface-highlight);
  box-sizing: border-box;
}

.auth-below {
  margin-top: var(--space-4);
}

.auth-heading {
  display: grid;
  justify-items: center;
  gap: var(--space-2);
  margin-bottom: var(--space-6);
  text-align: center;
  text-wrap: balance;
}

.auth-mark {
  display: flex;
  width: 3rem;
  height: 3rem;
  margin-bottom: var(--space-1-5);
  border-radius: 0.875rem;
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.22),
    0 0 0 1px color-mix(in srgb, var(--color-primary) 26%, transparent),
    0 10px 24px -8px color-mix(in srgb, var(--color-primary) 45%, transparent);
}

.auth-heading h1 {
  font-size: clamp(1.375rem, 3vw, 1.625rem);
  font-weight: var(--font-semibold);
  line-height: 1.25;
  letter-spacing: -0.028em;
  margin: 0;
  outline: none;
}

.auth-heading :slotted(p) {
  margin: 0;
  max-width: 38ch;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.auth-stage :deep(.btn--lg) {
  min-height: 2.75rem;
  font-size: var(--text-base);
}

@media (max-width: 600px) {
  .auth-shell {
    padding-inline: max(var(--space-4), env(safe-area-inset-left)) max(var(--space-4), env(safe-area-inset-right));
  }

  .auth-tools {
    padding-block: var(--space-3);
  }

  .auth-stage {
    margin: clamp(1rem, 8svh, 3rem) auto auto;
    padding-block: 0;
  }

  .auth-shell--setup .auth-stage {
    margin: var(--space-3) auto auto;
    padding-block: 0;
  }

  .auth-card {
    padding: var(--space-6) var(--space-5);
    border-radius: var(--radius-xl);
  }
}

@media (max-height: 680px) {
  .auth-stage,
  .auth-shell--setup .auth-stage {
    margin: var(--space-2) auto auto;
    padding-block: 0;
  }

  .auth-card {
    padding: var(--space-6);
  }

  .auth-heading {
    margin-bottom: var(--space-5);
    gap: var(--space-1-5);
  }

  .auth-mark {
    width: 2.5rem;
    height: 2.5rem;
    margin-bottom: var(--space-1);
  }
}
</style>
