<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <!-- Desktop only: what the panel does, on the same tinted frame as the app. -->
    <aside class="auth-intro">
      <span class="auth-intro__brand">
        <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
        {{ BRAND_NAME }}
      </span>
      <div class="auth-intro__body">
        <AuthRouteMap />
        <p class="auth-intro__tagline">{{ t('login.tagline') }}</p>
      </div>
    </aside>

    <div class="auth-sheet">
      <header class="auth-tools">
        <LanguageSwitcher compact />
        <ThemeSelector v-if="themeContext" />
      </header>

      <main class="auth-stage">
        <div class="auth-card" data-testid="auth-card">
          <div class="auth-heading">
            <span class="auth-mark auth-heading__mark" aria-hidden="true"><BrandMark /></span>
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
  </div>
</template>

<script setup>
import { ref } from 'vue'
import AuthRouteMap from './AuthRouteMap.vue'
import BrandMark from '../base/BrandMark.vue'
import ThemeSelector from '../base/ThemeSelector.vue'
import LanguageSwitcher from '../base/LanguageSwitcher.vue'
import { useOptionalTheme } from '../../context/ThemeContext'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'

defineProps({
  title: { type: String, required: true },
  setup: Boolean
})

const { t } = useI18n()
const themeContext = useOptionalTheme()
const heading = ref(null)
defineExpose({ focusHeading: () => heading.value?.focus() })
</script>

<style scoped>
.auth-shell {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(28rem, 1fr);
  min-height: 100dvh;
  box-sizing: border-box;
  background: var(--color-bg-sidebar);
  color: var(--color-text-primary);
}

.auth-intro {
  position: sticky;
  top: 0;
  display: flex;
  flex-direction: column;
  height: 100dvh;
  padding: var(--space-8) clamp(2rem, 5vw, 5rem);
  box-sizing: border-box;
}

.auth-intro__brand {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2-5);
  font-size: var(--text-xl);
  font-weight: 680;
  letter-spacing: -0.025em;
}

.auth-intro__body {
  display: grid;
  gap: var(--space-10);
  width: 100%;
  max-width: 38rem;
  margin: auto;
}

.auth-intro__tagline {
  margin: 0;
  max-width: 24em;
  color: var(--color-text-primary);
  font-size: clamp(1.25rem, 1.8vw, 1.625rem);
  font-weight: var(--font-medium);
  letter-spacing: -0.015em;
  line-height: 1.45;
  text-wrap: balance;
}

.auth-sheet {
  display: flex;
  flex-direction: column;
  min-width: 0;
  margin: var(--space-2) var(--space-2) var(--space-2) 0;
  padding: 0 var(--space-8) var(--space-8);
  border: 1px solid var(--color-sidebar-border);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
}

.auth-tools {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-1);
  flex-shrink: 0;
  margin-right: calc(-1 * var(--space-4));
  padding-block: var(--space-4);
}

.auth-tools :deep(.lang-switcher) {
  border: 0;
  background: transparent;
}

.auth-stage {
  width: 100%;
  max-width: 22rem;
  margin: auto;
  padding-block: var(--space-4) clamp(2rem, 8svh, 5rem);
}

.auth-shell--setup .auth-stage {
  max-width: 28rem;
  padding-block: var(--space-3) var(--space-6);
}

.auth-below { margin-top: var(--space-4); }

.auth-mark {
  display: flex;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
}

.auth-heading {
  display: grid;
  gap: var(--space-2);
  margin-bottom: var(--space-7);
}

/* The brand sits in the intro; the form repeats it only without one. */
.auth-heading__mark { display: none; }

.auth-heading h1 {
  margin: 0;
  outline: none;
  font-size: 1.625rem;
  font-weight: var(--font-semibold);
  letter-spacing: -0.028em;
  line-height: 1.25;
}

.auth-heading :slotted(p) {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.auth-stage :deep(.btn--lg) {
  min-height: 2.75rem;
  font-size: var(--text-base);
}

@media (max-width: 1023px) {
  .auth-shell { display: block; background: var(--color-bg-surface); }
  .auth-intro { display: none; }

  .auth-sheet {
    min-height: 100dvh;
    margin: 0;
    padding: env(safe-area-inset-top, 0px) max(var(--space-5), env(safe-area-inset-right))
      calc(var(--space-6) + env(safe-area-inset-bottom)) max(var(--space-5), env(safe-area-inset-left));
    border: 0;
    border-radius: 0;
    box-sizing: border-box;
  }

  .auth-tools { margin-right: calc(-1 * var(--space-2)); padding-block: var(--space-3); }
  .auth-heading__mark { display: flex; width: 2.75rem; height: 2.75rem; margin-bottom: var(--space-2); border-radius: var(--radius-xl); }

  .auth-stage,
  .auth-shell--setup .auth-stage {
    margin: clamp(0.5rem, 9svh, 6rem) auto auto;
    padding-block: 0;
  }

  .auth-shell--setup .auth-stage { margin-top: var(--space-2); }
}

@media (max-height: 680px) {
  .auth-stage,
  .auth-shell--setup .auth-stage {
    margin-block: var(--space-2) auto;
    padding-block: 0;
  }
  .auth-heading { margin-bottom: var(--space-5); }
}
</style>
