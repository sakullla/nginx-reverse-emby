<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <div class="auth-frame" data-testid="auth-frame">
      <aside class="auth-intro">
        <div class="auth-intro__brand">
          <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
          <span class="auth-intro__name">{{ BRAND_NAME }}</span>
          <span class="auth-intro__role">{{ t('brand.subtitle') }}</span>
        </div>

        <div class="auth-intro__body">
          <p class="auth-intro__tagline">{{ t('login.tagline') }}</p>
          <div class="auth-intro__map">
            <AuthRouteMap />
          </div>
        </div>

        <div class="auth-intro__meta" aria-hidden="true">
          <span>HTTP/HTTPS</span>
          <span class="auth-intro__sep">·</span>
          <span>L4 TCP/UDP</span>
          <span class="auth-intro__sep">·</span>
          <span>TLS</span>
          <span class="auth-intro__sep">·</span>
          <span>Relay</span>
        </div>
      </aside>

      <div class="auth-sheet">
        <header class="auth-tools">
          <div class="auth-tools__brand" aria-hidden="true">
            <span class="auth-mark"><BrandMark /></span>
            <span class="auth-intro__name">{{ BRAND_NAME }}</span>
          </div>
          <div class="auth-tools__pill">
            <LanguageSwitcher compact />
            <ThemeSelector v-if="themeContext" />
          </div>
        </header>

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
  --auth-radius: var(--radius-3xl);
  --auth-pad: clamp(2rem, 3.25vw, 3.5rem);
  display: grid;
  place-items: center;
  grid-template-columns: minmax(0, 1fr);
  min-height: 100dvh;
  padding:
    max(var(--space-6), env(safe-area-inset-top, 0px))
    max(var(--space-6), env(safe-area-inset-right, 0px))
    max(var(--space-6), env(safe-area-inset-bottom, 0px))
    max(var(--space-6), env(safe-area-inset-left, 0px));
  box-sizing: border-box;
  color: var(--color-text-primary);
  background-color: var(--color-bg-canvas);
  background-image: radial-gradient(circle, color-mix(in srgb, var(--color-text-muted) 15%, transparent) 0.8px, transparent 1px);
  background-size: 20px 20px;
}

.auth-frame {
  display: grid;
  grid-template-columns: minmax(0, 1.04fr) minmax(0, 1fr);
  width: 100%;
  max-width: 65rem;
  min-height: 34rem;
  border-radius: var(--auth-radius);
  background: var(--color-bg-surface);
  box-shadow: 0 0 0 1px var(--color-border-subtle), var(--shadow-xl);
}

.auth-shell--setup .auth-frame {
  max-width: 67.5rem;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.06fr);
}

.auth-intro {
  position: relative;
  isolation: isolate;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: var(--space-10);
  min-width: 0;
  padding: var(--auth-pad);
  border-radius: var(--auth-radius) 0 0 var(--auth-radius);
  background:
    radial-gradient(ellipse at 40% 100%, color-mix(in srgb, var(--color-button-bg) 36%, transparent), transparent 68%),
    linear-gradient(145deg, #182745, #10192b 85%);
  box-shadow: inset 0 0 0 1px rgb(219 229 255 / 0.08);
  color: #ffffff;
  box-sizing: border-box;
  container-type: inline-size;
}

.auth-intro::before {
  content: '';
  position: absolute;
  z-index: -1;
  inset: 0;
  border-radius: inherit;
  background-image:
    linear-gradient(rgb(215 228 255 / 0.06) 1px, transparent 1px),
    linear-gradient(to right, rgb(215 228 255 / 0.06) 1px, transparent 1px);
  background-size: 2rem 2rem;
  mask-image: linear-gradient(145deg, transparent 16%, black 92%);
  pointer-events: none;
}

.auth-intro__brand,
.auth-tools__brand {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
}

.auth-intro__name {
  font-size: 1.4375rem;
  font-weight: 750;
  letter-spacing: -0.045em;
}

.auth-mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  background: var(--color-button-bg);
  color: var(--color-button-ink);
  box-shadow: var(--shadow-btn-primary);
}

.auth-intro__role {
  padding-left: var(--space-3);
  border-left: 1px solid rgb(220 231 255 / 0.24);
  color: #c4d1eb;
  font-size: var(--text-sm);
}

.auth-intro__body {
  display: grid;
  gap: clamp(2rem, 9cqi, 3rem);
  margin-block: auto;
}

.auth-intro__tagline {
  margin: 0;
  font-size: clamp(1.625rem, 7.5cqi, 2.125rem);
  font-weight: var(--font-display);
  letter-spacing: var(--tracking-tight);
  line-height: 1.35;
  text-wrap: balance;
  white-space: pre-line;
}

.auth-intro__map { min-width: 0; }

.auth-intro__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  color: #b8c8e7;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.auth-intro__sep { color: #8296bf; }

.auth-sheet {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: var(--space-6) var(--auth-pad) var(--auth-pad);
  box-sizing: border-box;
}

.auth-tools {
  position: relative;
  z-index: var(--z-dropdown);
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-shrink: 0;
  margin-bottom: var(--space-5);
}

.auth-tools__brand { display: none; }

.auth-tools__pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
}

.auth-tools :deep(.lang-switcher) {
  border-color: var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.auth-stage {
  display: flex;
  flex-direction: column;
  justify-content: center;
  flex: 1;
  width: 100%;
  max-width: 25rem;
  margin: 0 auto;
  padding-block: var(--space-2) var(--space-6);
}

.auth-shell--setup .auth-stage {
  max-width: 29rem;
  padding-block: var(--space-1) 0;
}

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
  font-size: clamp(1.5rem, 2.2vw, 1.875rem);
  font-weight: var(--font-display);
  letter-spacing: var(--tracking-tight);
  line-height: 1.25;
  color: var(--color-text-primary);
}

.auth-heading :slotted(p) {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-base);
  line-height: 1.6;
}

.auth-stage :deep(.btn--lg) {
  min-height: 2.875rem;
  border-radius: var(--radius-control-lg);
  font-size: var(--text-base);
}

@media (max-width: 939px) {
  .auth-frame,
  .auth-shell--setup .auth-frame {
    grid-template-columns: minmax(0, 1fr);
    max-width: 30rem;
    min-height: 0;
  }

  .auth-shell--setup .auth-frame { max-width: 33rem; }
  .auth-intro { display: none; }
  .auth-sheet { padding: var(--space-6) var(--space-8) var(--space-8); }
  .auth-tools {
    justify-content: space-between;
    margin-bottom: var(--space-8);
  }
  .auth-tools__brand { display: flex; gap: var(--space-2); }
  .auth-tools__brand .auth-mark { width: 2.125rem; height: 2.125rem; border-radius: var(--radius-control); }
  .auth-tools__brand .auth-intro__name { font-size: 1.3125rem; }
  .auth-stage { max-width: none; padding-block: 0; }
}

@media (max-width: 640px) {
  .auth-shell {
    --auth-radius: var(--radius-2xl);
    padding:
      max(var(--space-4), env(safe-area-inset-top, 0px))
      max(var(--space-3-5), env(safe-area-inset-right, 0px))
      max(var(--space-6), env(safe-area-inset-bottom, 0px))
      max(var(--space-3-5), env(safe-area-inset-left, 0px));
  }

  .auth-sheet { padding: var(--space-5) clamp(1rem, 5.2vw, 1.75rem) var(--space-6); }
  .auth-tools { margin-bottom: var(--space-7); }
  .auth-tools__pill { gap: var(--space-1); }
  .auth-heading { margin-bottom: var(--space-5); }
}

@media (max-height: 680px) {
  .auth-shell { align-items: start; }
  .auth-intro { padding: var(--space-6); gap: var(--space-5); }
  .auth-heading { margin-bottom: var(--space-4); }
}
</style>
