<template>
  <div class="auth-shell" :class="`auth-shell--${variant}`">
    <aside class="auth-showcase" :aria-label="t('brand.subtitle')">
      <div class="auth-showcase__grid" aria-hidden="true"></div>
      <div class="auth-showcase__wash" aria-hidden="true"></div>

      <div class="auth-showcase__inner">
        <header class="auth-brand">
          <span class="auth-brand__mark" aria-hidden="true"><BrandMark /></span>
          <span class="auth-brand__name">{{ BRAND_NAME }}</span>
          <span class="auth-brand__sep" aria-hidden="true"></span>
          <span class="auth-brand__sub">{{ t('brand.subtitle') }}</span>
        </header>

        <div class="auth-showcase__body">
          <p class="auth-showcase__headline">
            <span>{{ headlineLine1 }}</span>
            <br>
            <span class="auth-showcase__headline-accent">{{ headlineLine2 }}</span>
          </p>
          <p v-if="lede" class="auth-showcase__lede">{{ lede }}</p>

          <div class="auth-schematic" aria-hidden="true">
            <div class="auth-schematic__bar">
              <span class="auth-schematic__status">
                <span class="auth-schematic__pulse"></span>
                <span>{{ variant === 'setup' ? 'CONTROL PLANE · BOOTSTRAP' : 'EDGE ROUTING · HTTP / L4' }}</span>
              </span>
              <span class="auth-schematic__chip">{{ variant === 'setup' ? '0600 VAULT' : 'TLS 1.3' }}</span>
            </div>

            <svg
              v-if="variant === 'setup'"
              class="auth-schematic__svg"
              viewBox="0 0 460 132"
              fill="none"
              focusable="false"
            >
              <line class="schematic-guide" x1="132" y1="66" x2="172" y2="66" />
              <line class="schematic-guide schematic-guide--active" x1="288" y1="66" x2="328" y2="66" />
              <polygon class="schematic-arrow" points="168,62 174,66 168,70" />
              <polygon class="schematic-arrow schematic-arrow--active" points="324,62 330,66 324,70" />

              <rect class="schematic-node" x="16" y="30" width="116" height="72" rx="10" />
              <path class="schematic-glyph" d="M32 54l6 5-6 5M42 66h12" />
              <text class="schematic-label" x="32" y="84">SETUP CODE</text>
              <text class="schematic-meta" x="32" y="95">32-HEX · ONCE</text>

              <rect class="schematic-core" x="172" y="24" width="116" height="84" rx="12" />
              <rect class="schematic-core-badge" x="186" y="38" width="28" height="28" rx="7" />
              <path class="schematic-core-glyph" d="M193 52h5c1.5 0 2.2-.7 3-2l.8-1.5c.7-1.2 1.4-1.9 3-1.9h1.2M198 52c1.5 0 2.2.7 3 2l.8 1.5c.7 1.2 1.4 1.9 3 1.9h1.2M198 52h8" />
              <circle class="schematic-core-dot" cx="193" cy="52" r="1.7" />
              <text class="schematic-label schematic-label--core" x="186" y="84">SECRET VAULT</text>
              <text class="schematic-meta" x="186" y="96">256-BIT KEYS</text>

              <rect class="schematic-node" x="328" y="30" width="116" height="72" rx="10" />
              <circle class="schematic-ok-ring" cx="350" cy="57" r="10" />
              <path class="schematic-ok-check" d="M346 57l2.8 2.8 5.4-5.6" />
              <text class="schematic-label" x="344" y="84">CONTROL PLANE</text>
              <text class="schematic-meta" x="344" y="95">LOCKED · READY</text>
            </svg>

            <svg
              v-else
              class="auth-schematic__svg"
              viewBox="0 0 460 156"
              fill="none"
              focusable="false"
            >
              <path class="schematic-trace schematic-trace--active" d="M112 78H194" />
              <path class="schematic-trace schematic-trace--active" d="M266 78C296 78 302 32 334 32" />
              <path class="schematic-trace" d="M266 78H334" />
              <path class="schematic-trace" d="M266 78C296 78 302 124 334 124" />

              <circle class="schematic-signal" cx="152" cy="78" r="3" />
              <circle class="schematic-signal schematic-signal--delayed" cx="300" cy="54" r="2.5" />

              <rect class="schematic-node" x="14" y="48" width="98" height="60" rx="10" />
              <circle class="schematic-dot schematic-dot--accent" cx="30" cy="66" r="3" />
              <text class="schematic-label" x="40" y="70">INGRESS</text>
              <text class="schematic-meta" x="28" y="92">443 · L4 EDGE</text>

              <rect class="schematic-core" x="194" y="42" width="72" height="72" rx="14" />
              <rect class="schematic-core-badge" x="212" y="54" width="36" height="36" rx="9" />
              <path class="schematic-core-glyph" d="M220 72h6.8c2.2 0 3.3-1 4.4-3l1.1-2c1-1.8 2.1-2.8 4.4-2.8h1.5M226.8 72c2.2 0 3.3 1 4.4 3l1.1 2c1 1.8 2.1 2.8 4.4 2.8h1.5M226.8 72h11.4" />
              <circle class="schematic-core-dot" cx="220" cy="72" r="2.2" />
              <text class="schematic-meta schematic-meta--center" x="230" y="104">NRE CORE</text>

              <rect class="schematic-node" x="334" y="14" width="112" height="36" rx="8" />
              <circle class="schematic-dot schematic-dot--accent" cx="348" cy="32" r="3" />
              <text class="schematic-label" x="358" y="36">HTTP / HTTPS</text>

              <rect class="schematic-node" x="334" y="60" width="112" height="36" rx="8" />
              <circle class="schematic-dot schematic-dot--ok" cx="348" cy="78" r="3" />
              <text class="schematic-label" x="358" y="82">L4 TCP · UDP</text>

              <rect class="schematic-node" x="334" y="106" width="112" height="36" rx="8" />
              <circle class="schematic-dot schematic-dot--ok" cx="348" cy="124" r="3" />
              <text class="schematic-label" x="358" y="128">ACME · PKI</text>
            </svg>
          </div>

          <div v-if="$slots.highlights" class="auth-highlights">
            <slot name="highlights" />
          </div>
        </div>

        <footer class="auth-showcase__footer">
          <span>{{ BRAND_NAME }} · {{ t('brand.tagline') }}</span>
        </footer>
      </div>
    </aside>

    <div class="auth-workbench">
      <header class="auth-topbar">
        <div class="auth-topbar__brand">
          <span class="auth-brand__mark auth-brand__mark--sm" aria-hidden="true"><BrandMark /></span>
          <span class="auth-brand__name">{{ BRAND_NAME }}</span>
        </div>
        <div class="auth-topbar__actions">
          <LanguageSwitcher compact />
          <ThemeSelector v-if="themeContext" />
        </div>
      </header>

      <main class="auth-stage" :class="{ 'auth-stage--wide': wide }">
        <slot />
        <p class="auth-mobile-tagline">{{ BRAND_NAME }} · {{ t('brand.tagline') }}</p>
      </main>
    </div>
  </div>
</template>

<script setup>
import BrandMark from '../base/BrandMark.vue'
import ThemeSelector from '../base/ThemeSelector.vue'
import LanguageSwitcher from '../base/LanguageSwitcher.vue'
import { useOptionalTheme } from '../../context/ThemeContext'
import { BRAND_NAME } from '../../constants/brand'
import { useI18n } from '../../i18n'

defineProps({
  variant: {
    type: String,
    default: 'login',
    validator: (value) => value === 'login' || value === 'setup'
  },
  headlineLine1: {
    type: String,
    required: true
  },
  headlineLine2: {
    type: String,
    required: true
  },
  lede: {
    type: String,
    default: ''
  },
  wide: {
    type: Boolean,
    default: false
  }
})

const themeContext = useOptionalTheme()
const { t } = useI18n()
</script>

<style scoped>
/* Split-console authentication shell — neutral cool grey surfaces separated
   by hairlines, a subtle architectural dot grid, and token-only colours so
   both schemes and all four accents stay crisp without hard-coded values. */
.auth-shell {
  min-height: 100dvh;
  display: grid;
  grid-template-columns: minmax(420px, 47%) minmax(0, 1fr);
  background: var(--color-bg-canvas);
  color: var(--color-text-primary);
}

.auth-showcase {
  position: relative;
  display: flex;
  flex-direction: column;
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-border-default);
  overflow: hidden;
  isolation: isolate;
}

.auth-showcase__grid {
  position: absolute;
  inset: 0;
  z-index: -2;
  pointer-events: none;
  background-image: radial-gradient(
    circle,
    color-mix(in srgb, var(--color-border-strong) 65%, transparent) 1px,
    transparent 1px
  );
  background-size: 24px 24px;
  mask-image: radial-gradient(ellipse 90% 80% at 32% 38%, var(--color-text-primary) 25%, transparent 100%);
}

.auth-showcase__wash {
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
  background:
    radial-gradient(
      circle at 14% 12%,
      color-mix(in srgb, var(--color-primary) 12%, transparent) 0%,
      transparent 52%
    ),
    linear-gradient(
      180deg,
      transparent 0%,
      color-mix(in srgb, var(--color-bg-sunken) 45%, transparent) 100%
    );
}

.auth-showcase__inner {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: var(--space-8);
  width: 100%;
  max-width: 540px;
  margin: 0 auto;
  padding: clamp(2rem, 4vw, 3.25rem);
  box-sizing: border-box;
}

.auth-brand {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}

.auth-brand__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: var(--radius-lg);
  background: var(--color-brand-bg);
  color: var(--color-brand-ink);
  box-shadow: var(--shadow-xs);
  flex-shrink: 0;
}

.auth-brand__mark--sm {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-md);
}

.auth-brand__name {
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  color: var(--color-text-primary);
}

.auth-brand__sep {
  width: 1px;
  height: 14px;
  background: var(--color-border-strong);
}

.auth-brand__sub {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.auth-showcase__body {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  margin: auto 0;
}

.auth-showcase__headline {
  margin: 0;
  font-size: clamp(1.625rem, 2.2vw, 2.125rem);
  font-weight: var(--font-semibold);
  line-height: 1.2;
  letter-spacing: -0.028em;
  color: var(--color-text-primary);
}

.auth-showcase__headline-accent {
  color: var(--color-primary);
}

.auth-showcase__lede {
  margin: 0;
  max-width: 44ch;
  font-size: var(--text-base);
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.auth-schematic {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-sm);
  overflow: hidden;
}

.auth-schematic__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-3-5);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  letter-spacing: 0.04em;
  color: var(--color-text-tertiary);
}

.auth-schematic__status {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.auth-schematic__pulse {
  width: 7px;
  height: 7px;
  border-radius: var(--radius-full);
  background: var(--color-success-solid);
  box-shadow: 0 0 0 3px var(--color-success-subtle);
  flex-shrink: 0;
}

.auth-schematic__chip {
  padding: 1px var(--space-1-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
  flex-shrink: 0;
}

.auth-schematic__svg {
  display: block;
  width: 100%;
  height: auto;
  padding: var(--space-2) var(--space-2) var(--space-2-5);
  box-sizing: border-box;
}

.schematic-node {
  fill: var(--color-bg-subtle);
  stroke: var(--color-border-default);
  stroke-width: 1.25;
}

.schematic-core {
  fill: color-mix(in srgb, var(--color-primary) 7%, var(--color-bg-surface));
  stroke: color-mix(in srgb, var(--color-primary) 42%, var(--color-border-default));
  stroke-width: 1.4;
}

.schematic-core-badge {
  fill: var(--color-brand-bg);
}

.schematic-core-glyph {
  stroke: var(--color-brand-ink);
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.schematic-core-dot {
  fill: var(--color-brand-ink);
}

.schematic-trace {
  stroke: var(--color-border-strong);
  stroke-width: 1.5;
  stroke-dasharray: 4 4;
  stroke-linecap: round;
}

.schematic-trace--active {
  stroke: var(--color-primary);
  stroke-dasharray: none;
}

.schematic-guide {
  stroke: var(--color-border-strong);
  stroke-width: 1.5;
  stroke-dasharray: 3 4;
}

.schematic-guide--active {
  stroke: var(--color-primary);
  stroke-dasharray: none;
}

.schematic-arrow {
  fill: var(--color-border-strong);
}

.schematic-arrow--active {
  fill: var(--color-primary);
}

.schematic-glyph {
  stroke: var(--color-primary);
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.schematic-ok-ring {
  fill: var(--color-success-soft);
  stroke: var(--color-success-border);
  stroke-width: 1.25;
}

.schematic-ok-check {
  stroke: var(--color-success-text);
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.schematic-dot {
  fill: var(--color-text-muted);
}

.schematic-dot--accent {
  fill: var(--color-primary);
}

.schematic-dot--ok {
  fill: var(--color-success-solid);
}

.schematic-signal {
  fill: var(--color-primary);
  animation: auth-signal-pulse 2.4s var(--ease-default) infinite;
}

.schematic-signal--delayed {
  animation-delay: 1.2s;
}

.schematic-label {
  fill: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.03em;
}

.schematic-label--core {
  fill: var(--color-primary);
}

.schematic-meta {
  fill: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: 9.5px;
  letter-spacing: 0.02em;
}

.schematic-meta--center {
  text-anchor: middle;
}

.auth-highlights {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
}

.auth-showcase__footer {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  line-height: 1.5;
}

.auth-workbench {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  background: var(--color-bg-canvas);
}

.auth-topbar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-6);
}

.auth-topbar__brand {
  display: none;
  align-items: center;
  gap: var(--space-2);
  margin-right: auto;
}

.auth-topbar__actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
}

.auth-stage {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-5);
  padding: var(--space-4) var(--space-6) var(--space-10);
}

.auth-stage--wide {
  padding-inline: var(--space-6);
}

.auth-mobile-tagline {
  display: none;
  max-width: 420px;
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  text-align: center;
  line-height: 1.5;
}

@keyframes auth-signal-pulse {
  0%, 100% {
    opacity: 0.35;
  }
  50% {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .schematic-signal {
    animation: none;
    opacity: 0.9;
  }
}

@media (max-width: 959px) {
  .auth-shell {
    grid-template-columns: minmax(0, 1fr);
  }

  .auth-showcase {
    display: none;
  }

  .auth-topbar {
    justify-content: space-between;
    padding: var(--space-3) var(--space-4);
    border-bottom: 1px solid var(--color-border-subtle);
    background: var(--color-bg-surface);
  }

  .auth-topbar__brand {
    display: inline-flex;
  }

  .auth-stage {
    padding: var(--space-8) var(--space-4) var(--space-8);
  }

  .auth-mobile-tagline {
    display: block;
  }
}

@media (max-width: 640px) {
  .auth-stage {
    justify-content: flex-start;
    padding: var(--space-6) var(--space-4) var(--space-6);
  }
}
</style>
