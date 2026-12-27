import { defineConfig, presetWind, presetIcons } from 'unocss'

export default defineConfig({
  presets: [
    presetWind(),
    presetIcons({
      scale: 1.2,
      extraProperties: {
        display: 'inline-block',
        'vertical-align': 'middle'
      }
    })
  ],
  safelist: [
    'i-ph-globe-simple',
    'i-ph-shield-check',
    'i-ph-broadcast',
    'i-ph-sliders-horizontal',
    'i-ph-puzzle-piece'
  ],
  theme: {
    // Share the neutral cool-grey CSS variable tokens from styles/themes.css
    // (single accent: `accent` is an alias of `primary`).
    colors: {
      primary: 'var(--color-primary)',
      accent: 'var(--color-accent)',
      surface: 'var(--color-bg-surface)',
      raised: 'var(--color-bg-surface-raised)',
      canvas: 'var(--color-bg-canvas)',
      sidebar: 'var(--color-bg-sidebar)',
      'sidebar-hover': 'var(--color-sidebar-hover)',
      'sidebar-active': 'var(--color-sidebar-active-bg)',
      'sidebar-border': 'var(--color-sidebar-border)',
      sunken: 'var(--color-bg-sunken)',
      subtle: 'var(--color-bg-subtle)',
      hover: 'var(--color-bg-hover)',
      active: 'var(--color-bg-active)',
      default: 'var(--color-border-default)',
      hairline: 'var(--color-border-subtle)',
      strong: 'var(--color-border-strong)',
      success: 'var(--color-success)',
      warning: 'var(--color-warning)',
      danger: 'var(--color-danger)',
      info: 'var(--color-info)',
      ink: {
        DEFAULT: 'var(--color-text-primary)',
        secondary: 'var(--color-text-secondary)',
        tertiary: 'var(--color-text-tertiary)',
        muted: 'var(--color-text-muted)'
      }
    },
    borderRadius: {
      card: 'var(--radius-card)',
      container: 'var(--radius-container)',
      control: 'var(--radius-control)',
      pill: 'var(--radius-pill)'
    },
    fontFamily: {
      sans: 'var(--font-sans)',
      mono: 'var(--font-mono)'
    }
  },
  shortcuts: {
    // Buttons are defined once in styles/utilities.css; no shape shortcuts here
    // so the stylesheet stays the single source of truth.
    'card': 'bg-surface rounded-card border border-hairline',
    'input-base': 'w-full px-3 py-2 rounded-lg bg-surface border border-default shadow-none text-sm outline-none focus:border-primary transition-all duration-150'
  }
})
