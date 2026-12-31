<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <header class="auth-tools">
      <div class="auth-tools__brand">
        <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
        <span class="auth-tools__name">{{ BRAND_NAME }}</span>
        <span class="auth-tools__role">{{ t('brand.subtitle') }}</span>
      </div>
      <div class="auth-tools__actions">
        <LanguageSwitcher compact />
        <ThemeSelector v-if="themeContext" />
      </div>
    </header>

    <div class="auth-frame" data-testid="auth-frame">
      <aside class="auth-intro">
        <p class="auth-intro__tagline">{{ t('login.tagline') }}</p>
        <AuthRouteMap />
      </aside>

      <main class="auth-stage">
        <div class="auth-card" data-testid="auth-card">
          <div class="auth-heading">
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
  --auth-gutter: clamp(1.25rem, 5vw, 4rem);
  display: flex;
  flex-direction: column;
  align-items: center;
  min-height: 100dvh;
  padding:
    max(var(--space-6), env(safe-area-inset-top, 0px))
    max(var(--auth-gutter), env(safe-area-inset-right, 0px))
    max(var(--space-8), env(safe-area-inset-bottom, 0px))
    max(var(--auth-gutter), env(safe-area-inset-left, 0px));
  box-sizing: border-box;
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
}

.auth-tools {
  position: relative;
  z-index: var(--z-dropdown);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  width: min(100%, 90rem);
}

.auth-tools__brand,
.auth-tools__actions {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
}

.auth-tools__name {
  font-size: 1.25rem;
  font-weight: 750;
  letter-spacing: -0.04em;
}

.auth-tools__role {
  padding-inline-start: var(--space-3);
  border-inline-start: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.auth-mark {
  display: grid;
  place-items: center;
  width: 2.125rem;
  aspect-ratio: 1;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
}

.auth-frame {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
  gap: clamp(2.5rem, 7.5vw, 7.5rem);
  width: min(100%, 68rem);
  padding-block: var(--space-8) clamp(2rem, 9vh, 6rem);
  margin-block: auto;
}

.auth-intro {
  display: grid;
  align-content: center;
  gap: clamp(2.5rem, 5vw, 4rem);
  min-width: 0;
  padding: clamp(2.5rem, 8vh, 5rem) clamp(1.75rem, 3.5vw, 3rem);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-sidebar);
  color: var(--color-sidebar-strong);
  container-type: inline-size;
}

.auth-intro__tagline {
  margin: 0;
  font-size: clamp(1.375rem, 6.6cqi, 1.75rem);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: 1.42;
  text-wrap: balance;
  white-space: pre-line;
}

.auth-stage {
  min-width: 0;
  width: 100%;
  max-width: 25rem;
  margin-inline: auto;
}

.auth-shell--setup .auth-stage { max-width: 29rem; }

.auth-card {
  width: 100%;
  box-sizing: border-box;
}

.auth-below { margin-top: var(--space-4); }

.auth-heading {
  display: grid;
  gap: var(--space-2);
  margin-bottom: var(--space-6);
}

.auth-heading h1 {
  margin: 0;
  outline: none;
  font-size: clamp(1.5rem, 2.2vw, 1.75rem);
  font-weight: var(--font-display);
  letter-spacing: var(--tracking-tight);
  line-height: 1.25;
  color: var(--color-text-primary);
}

.auth-heading :slotted(p) {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-base);
  line-height: 1.6;
}

.auth-stage :deep(.btn--lg) {
  min-height: 2.875rem;
  border-radius: var(--radius-control-lg);
  font-size: var(--text-base);
}

@media (max-width: 939px) {
  .auth-frame { grid-template-columns: minmax(0, 1fr); }
  .auth-intro { display: none; }
}

@media (max-width: 640px) {
  .auth-shell { padding-top: max(var(--space-4), env(safe-area-inset-top, 0px)); }
  .auth-tools__role { display: none; }
  .auth-tools__actions { gap: var(--space-1); }
  .auth-tools__brand { gap: var(--space-2); }
  .auth-frame { padding-block: clamp(2rem, 12vh, 6rem) var(--space-3); margin-block: 0; }
  .auth-heading { margin-bottom: var(--space-5); }
}

@media (max-height: 680px) {
  .auth-frame { padding-block: var(--space-6) 0; margin-block: 0; }
  .auth-intro { padding-block: var(--space-6); gap: var(--space-6); }
  .auth-heading { margin-bottom: var(--space-4); }
}
</style>
