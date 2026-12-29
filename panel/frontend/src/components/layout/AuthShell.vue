<template>
  <div class="auth-shell" :class="{ 'auth-shell--setup': setup }">
    <div class="auth-frame" data-testid="auth-frame">
      <!-- Left flagship brand stage: neutral secondary surface + 1px hairline divider + live route mini-board -->
      <aside class="auth-intro">
        <div class="auth-intro__brand">
          <span class="auth-mark" aria-hidden="true"><BrandMark /></span>
          <span class="auth-intro__name">{{ BRAND_NAME }}</span>
          <span class="auth-intro__role">{{ t('brand.subtitle') }}</span>
        </div>

        <div class="auth-intro__body">
          <div class="auth-intro__copy">
            <p class="auth-intro__tagline">{{ t('login.tagline') }}</p>
            <p class="auth-intro__desc">{{ t('brand.tagline') }}</p>
          </div>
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

      <!-- Right clean authentication / setup pane -->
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
/* Engineering dot-matrix canvas with unified precision two-column facade */
.auth-shell {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100dvh;
  padding:
    max(var(--space-6), env(safe-area-inset-top, 0px))
    max(var(--space-6), env(safe-area-inset-right, 0px))
    max(var(--space-6), env(safe-area-inset-bottom, 0px))
    max(var(--space-6), env(safe-area-inset-left, 0px));
  box-sizing: border-box;
  background-color: var(--color-bg-canvas);
  background-image: radial-gradient(
    circle,
    color-mix(in srgb, var(--color-text-primary) 11%, transparent) 1px,
    transparent 1px
  );
  background-size: 20px 20px;
  color: var(--color-text-primary);
  overflow-x: clip;
}

.auth-frame {
  display: grid;
  grid-template-columns: minmax(0, 1.08fr) minmax(0, 1fr);
  width: 100%;
  max-width: 58rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xl);
  box-sizing: border-box;
}

.auth-shell--setup .auth-frame {
  max-width: 62rem;
  grid-template-columns: minmax(0, 0.94fr) minmax(0, 1.06fr);
}

.auth-intro {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: var(--space-7);
  min-width: 0;
  padding: var(--space-8);
  border-right: 1px solid var(--color-border-default);
  border-radius: calc(var(--radius-2xl) - 1px) 0 0 calc(var(--radius-2xl) - 1px);
  background: var(--color-bg-sidebar);
  box-sizing: border-box;
}

.auth-intro__brand {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}

.auth-intro__name {
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  letter-spacing: var(--tracking-tight);
  color: var(--color-text-primary);
}

.auth-intro__role {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding-left: var(--space-2-5);
  border-left: 1px solid var(--color-border-default);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-muted);
}

.auth-intro__body {
  display: grid;
  gap: var(--space-6);
  margin-block: auto;
}

.auth-intro__copy {
  display: grid;
  gap: var(--space-2-5);
}

.auth-intro__tagline {
  margin: 0;
  color: var(--color-text-primary);
  font-size: clamp(1.25rem, 1.75vw, 1.5rem);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: 1.35;
  text-wrap: balance;
}

.auth-intro__desc {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.auth-intro__map {
  min-width: 0;
}

.auth-intro__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  letter-spacing: 0.01em;
}

.auth-intro__sep {
  opacity: 0.5;
}

.auth-sheet {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: var(--space-5) var(--space-8) var(--space-8);
  border-radius: 0 calc(var(--radius-2xl) - 1px) calc(var(--radius-2xl) - 1px) 0;
  background: var(--color-bg-surface);
  box-sizing: border-box;
}

.auth-tools {
  position: relative;
  z-index: var(--z-dropdown);
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-shrink: 0;
  margin-bottom: var(--space-4);
}

.auth-tools__pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 2px;
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
}

.auth-tools :deep(.lang-switcher) {
  border: 0;
  background: transparent;
}

.auth-stage {
  display: flex;
  flex-direction: column;
  justify-content: center;
  flex: 1;
  width: 100%;
  max-width: 24rem;
  margin: 0 auto;
  padding-block: var(--space-2) var(--space-4);
}

.auth-shell--setup .auth-stage {
  max-width: 28rem;
  padding-block: var(--space-1) var(--space-2);
}

.auth-card {
  width: 100%;
  box-sizing: border-box;
}

.auth-below {
  margin-top: var(--space-4);
}

.auth-mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--color-button-bg);
  color: var(--color-button-ink);
  box-shadow: var(--shadow-xs);
}

.auth-heading {
  display: grid;
  gap: var(--space-1-5);
  margin-bottom: var(--space-6);
}

/* The brand mark sits in the left stage on desktop; shown above the heading when stacked. */
.auth-heading__mark {
  display: none;
}

.auth-heading h1 {
  margin: 0;
  outline: none;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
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
  min-height: 2.625rem;
  font-size: var(--text-base);
}

@media (max-width: 959px) {
  .auth-frame,
  .auth-shell--setup .auth-frame {
    grid-template-columns: minmax(0, 1fr);
    max-width: 28rem;
  }

  .auth-shell--setup .auth-frame {
    max-width: 32rem;
  }

  .auth-intro {
    display: none;
  }

  .auth-sheet {
    border-radius: calc(var(--radius-2xl) - 1px);
    padding: var(--space-4) var(--space-6) var(--space-7);
  }

  .auth-heading__mark {
    display: flex;
    width: 2.25rem;
    height: 2.25rem;
    margin-bottom: var(--space-1-5);
  }
}

@media (max-width: 640px) {
  .auth-shell {
    align-items: flex-start;
    padding:
      max(var(--space-4), env(safe-area-inset-top, 0px))
      max(var(--space-3-5), env(safe-area-inset-right, 0px))
      max(var(--space-6), env(safe-area-inset-bottom, 0px))
      max(var(--space-3-5), env(safe-area-inset-left, 0px));
  }

  .auth-sheet {
    padding: var(--space-4) var(--space-5) var(--space-6);
  }

  .auth-tools {
    margin-bottom: var(--space-3);
  }
}

@media (max-height: 680px) {
  .auth-intro {
    padding: var(--space-6);
    gap: var(--space-5);
  }

  .auth-sheet {
    padding: var(--space-4) var(--space-6) var(--space-6);
  }

  .auth-heading {
    margin-bottom: var(--space-4);
  }
}
</style>
