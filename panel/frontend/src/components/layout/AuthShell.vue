<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <!-- Desktop flagship brand stage: theme-coordinated aurora + dot matrix + live route showcase -->
    <aside class="auth-intro">
      <div class="auth-intro__backdrop" aria-hidden="true"></div>
      <span class="auth-intro__brand">
        <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
        <span class="auth-intro__name">{{ BRAND_NAME }}</span>
      </span>
      <div class="auth-intro__body">
        <div class="auth-intro__map">
          <AuthRouteMap />
        </div>
        <p class="auth-intro__tagline">{{ t('login.tagline') }}</p>
      </div>
    </aside>

    <div class="auth-sheet">
      <header class="auth-tools">
        <div class="auth-tools__pill">
          <LanguageSwitcher compact />
          <ThemeSelector v-if="themeContext" />
        </div>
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
  grid-template-columns: minmax(0, 1.15fr) minmax(29rem, 1fr);
  min-height: 100dvh;
  box-sizing: border-box;
  background: var(--color-bg-sidebar);
  color: var(--color-text-primary);
  overflow-x: clip;
}

.auth-intro {
  position: sticky;
  top: 0;
  display: flex;
  flex-direction: column;
  height: 100dvh;
  padding: var(--space-8) clamp(2rem, 4.5vw, 4.5rem);
  box-sizing: border-box;
  overflow: hidden;
  isolation: isolate;
  background:
    radial-gradient(64% 48% at 14% 12%, color-mix(in srgb, var(--color-button-bg) 22%, transparent) 0%, transparent 72%),
    radial-gradient(56% 44% at 88% 84%, color-mix(in srgb, var(--color-chart-2) 18%, transparent) 0%, transparent 70%),
    radial-gradient(48% 36% at 62% 28%, color-mix(in srgb, var(--color-chart-3) 14%, transparent) 0%, transparent 72%),
    var(--color-bg-sidebar);
}

.auth-intro__backdrop {
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
  background-image: radial-gradient(
    circle,
    color-mix(in srgb, var(--color-text-primary) 13%, transparent) 1px,
    transparent 1px
  );
  background-size: 22px 22px;
  mask-image: radial-gradient(ellipse 84% 78% at 50% 48%, #000 35%, transparent 100%);
  -webkit-mask-image: radial-gradient(ellipse 84% 78% at 50% 48%, #000 35%, transparent 100%);
}

.auth-intro__brand {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2-5);
  width: fit-content;
  font-size: var(--text-xl);
  font-weight: 700;
  letter-spacing: -0.025em;
  color: var(--color-sidebar-strong);
}

.auth-intro__body {
  display: grid;
  gap: var(--space-8);
  width: 100%;
  max-width: 40rem;
  margin: auto;
}

.auth-intro__map {
  padding: clamp(1.25rem, 2.4vw, 2rem);
  border-radius: var(--radius-3xl);
  border: 1px solid var(--color-glass-border);
  background: color-mix(in srgb, var(--color-bg-surface) 56%, transparent);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.14),
    var(--shadow-lg);
}

.auth-intro__tagline {
  margin: 0;
  max-width: 24em;
  color: var(--color-sidebar-strong);
  font-size: clamp(1.25rem, 1.75vw, 1.5625rem);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
  line-height: 1.45;
  text-wrap: balance;
}

.auth-sheet {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  margin: var(--space-2) var(--space-2) var(--space-2) 0;
  padding: 0 clamp(1.5rem, 3vw, 2.5rem) var(--space-8);
  border: 1px solid var(--color-sidebar-border);
  border-radius: var(--radius-2xl);
  background:
    var(--gradient-atmosphere),
    var(--color-bg-canvas);
  box-shadow: var(--shadow-sm);
}

.auth-tools {
  position: relative;
  z-index: var(--z-dropdown);
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-shrink: 0;
  padding-block: var(--space-4);
}

.auth-tools__pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1);
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-glass-border);
  background: var(--color-glass-bg);
  backdrop-filter: blur(var(--chrome-blur));
  -webkit-backdrop-filter: blur(var(--chrome-blur));
  box-shadow: var(--shadow-xs);
}

.auth-tools :deep(.lang-switcher) {
  border: 0;
  background: transparent;
}

.auth-stage {
  width: 100%;
  max-width: 26rem;
  margin: auto;
  padding-block: var(--space-3) clamp(1.5rem, 6svh, 4rem);
}

.auth-shell--setup .auth-stage {
  max-width: 31rem;
  padding-block: var(--space-2) var(--space-6);
}

.auth-card {
  position: relative;
  overflow: hidden;
  padding: var(--space-7);
  border-radius: var(--radius-2xl);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  box-shadow:
    var(--surface-highlight),
    var(--shadow-xl);
  box-sizing: border-box;
}

.auth-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 3px;
  background: var(--gradient-brand);
}

.auth-below { margin-top: var(--space-4); }

.auth-mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 2.125rem;
  height: 2.125rem;
  border-radius: var(--radius-md);
  background: var(--gradient-brand);
  color: var(--color-button-ink);
  box-shadow: var(--shadow-btn-primary);
}

.auth-heading {
  display: grid;
  gap: var(--space-2);
  margin-bottom: var(--space-6);
}

/* The brand sits in the intro; the form repeats it only when stacked on mobile/tablet. */
.auth-heading__mark { display: none; }

.auth-heading h1 {
  margin: 0;
  outline: none;
  font-size: 1.5rem;
  font-weight: var(--font-bold);
  letter-spacing: -0.025em;
  line-height: 1.25;
  color: var(--color-text-primary);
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
  .auth-shell {
    display: block;
    background: var(--color-bg-canvas);
  }
  .auth-intro { display: none; }

  .auth-sheet {
    min-height: 100dvh;
    margin: 0;
    padding: env(safe-area-inset-top, 0px) max(var(--space-5), env(safe-area-inset-right))
      calc(var(--space-6) + env(safe-area-inset-bottom)) max(var(--space-5), env(safe-area-inset-left));
    border: 0;
    border-radius: 0;
    box-shadow: none;
    background:
      var(--gradient-atmosphere),
      radial-gradient(circle, color-mix(in srgb, var(--color-text-primary) 9%, transparent) 1px, transparent 1px),
      var(--color-bg-canvas);
    background-size: auto, 22px 22px, auto;
    box-sizing: border-box;
  }

  .auth-tools { padding-block: var(--space-3); }
  .auth-heading__mark {
    display: flex;
    width: 2.75rem;
    height: 2.75rem;
    margin-bottom: var(--space-1-5);
    border-radius: var(--radius-xl);
  }

  .auth-stage,
  .auth-shell--setup .auth-stage {
    margin: clamp(0.75rem, 8svh, 4.5rem) auto auto;
    padding-block: 0;
  }

  .auth-shell--setup .auth-stage { margin-top: var(--space-2); }
}

@media (max-width: 640px) {
  .auth-sheet {
    padding-inline: max(var(--space-3-5), env(safe-area-inset-left)) max(var(--space-3-5), env(safe-area-inset-right));
  }

  .auth-card {
    padding: var(--space-6) var(--space-5);
  }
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
