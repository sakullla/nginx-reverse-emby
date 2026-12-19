<template>
  <div class="settings-panel settings-general">
    <SectionCard
      :title="t('settings.general.themeTitle')"
      :description="t('settings.general.themeDesc')"
      data-testid="pref-appearance"
    >
      <div class="theme-grid" role="group" :aria-label="t('settings.general.themeTitle')" data-testid="pref-theme">
        <button
          v-for="theme in themes"
          :key="theme.id"
          type="button"
          class="theme-card"
          :class="{ active: currentTheme === theme.id }"
          :aria-pressed="currentTheme === theme.id"
          :data-testid="`theme-mode-${theme.id}`"
          @click="setTheme(theme.id)"
        >
          <span class="theme-card__preview" aria-hidden="true">
            <span
              v-for="paneTheme in previewThemes(theme.id)"
              :key="paneTheme"
              class="theme-card__pane"
              :data-theme="paneTheme"
              :data-accent="currentAccent"
            >
              <span class="theme-card__side">
                <span class="theme-card__logo"></span>
                <span class="theme-card__nav"></span>
                <span class="theme-card__nav"></span>
              </span>
              <span class="theme-card__main">
                <span class="theme-card__line theme-card__line--title"></span>
                <span class="theme-card__panel">
                  <span class="theme-card__line"></span>
                  <span class="theme-card__line theme-card__line--short"></span>
                </span>
                <span class="theme-card__btn"></span>
              </span>
            </span>
          </span>
          <span class="theme-card__label">
            <span class="theme-card__radio" aria-hidden="true"></span>
            {{ themeLabel(theme.id) }}
          </span>
        </button>
      </div>

      <div class="settings-rows">
        <div class="settings-row" data-testid="pref-accent">
          <div class="settings-row__text">
            <h3 class="settings-row__label">{{ t('settings.general.accentTitle') }}</h3>
            <p class="settings-row__desc">{{ t('settings.general.accentDesc') }}</p>
          </div>
          <div class="accent-swatches" role="group" :aria-label="t('themes.accentGroup')">
            <button
              v-for="accent in accents"
              :key="accent.id"
              type="button"
              class="accent-pill"
              :class="{ 'accent-pill--active': currentAccent === accent.id }"
              :aria-pressed="currentAccent === accent.id"
              :data-accent-option="accent.id"
              :data-testid="`accent-option-${accent.id}`"
              @click="setAccent(accent.id)"
            >
              <span
                class="accent-pill__dot"
                :style="{ background: accentSwatchColor(accent.id) }"
                aria-hidden="true"
              ></span>
              <span>{{ accentLabel(accent.id) }}</span>
            </button>
          </div>
        </div>

        <div class="settings-row" data-testid="pref-language">
          <div class="settings-row__text">
            <h3 class="settings-row__label">{{ t('language.sectionTitle') }}</h3>
            <p class="settings-row__desc">{{ t('settings.general.languageDesc') }}</p>
          </div>
          <div class="settings-choice" role="group" :aria-label="t('language.switchAria')" data-testid="settings-language-control">
            <button
              v-for="option in localeOptions"
              :key="option.value"
              type="button"
              class="settings-choice__option"
              :class="{ 'settings-choice__option--active': locale === option.value }"
              :aria-pressed="locale === option.value"
              :data-locale="option.value"
              :data-testid="`settings-lang-${option.value}`"
              @click="setLocale(option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </div>
      </div>
    </SectionCard>

    <SectionCard
      :title="t('settings.general.behaviorTitle')"
      :description="t('settings.general.behaviorDesc')"
      data-testid="pref-behavior"
    >
      <div class="settings-rows">
        <div
          v-for="pref in preferenceDefs"
          :key="pref.key"
          class="settings-row"
          :data-testid="`pref-${pref.key}`"
        >
          <div class="settings-row__text">
            <h3 class="settings-row__label">{{ prefLabel(pref) }}</h3>
            <p v-if="pref.description" class="settings-row__desc">{{ prefDescription(pref) }}</p>
          </div>
          <div v-if="pref.type === 'enum'" class="settings-choice" role="group" :aria-label="prefLabel(pref)">
            <button
              v-for="option in pref.options"
              :key="option.value"
              type="button"
              class="settings-choice__option"
              :class="{ 'settings-choice__option--active': preferenceValues[pref.key] === option.value }"
              :aria-pressed="preferenceValues[pref.key] === option.value"
              @click="preferenceValues[pref.key] = option.value"
            >
              {{ prefOptionLabel(pref, option) }}
            </button>
          </div>
        </div>
      </div>
    </SectionCard>
  </div>
</template>

<script setup>
import { reactive } from 'vue'
import { SectionCard } from '../base'
import { SYSTEM_DARK_THEME, SYSTEM_LIGHT_THEME, useTheme } from '../../context/ThemeContext'
import { usePreference } from '../../hooks/usePreference'
import { PREFERENCE_DEFINITIONS, normalizeTrafficView } from '../../preferences/definitions'
import { useI18n } from '../../i18n'

const {
  currentThemeId: currentTheme,
  currentAccent,
  resolvedScheme,
  setTheme,
  setAccent,
  themes,
  accents
} = useTheme()
const { locale, localeOptions, setLocale, t } = useI18n()

// Swatches identify each accent option independently of the active accent,
// so they cannot read --color-primary (which follows the page accent). The
// values mirror the --color-primary tokens in styles/themes.css per scheme.
// Keep in sync with the accent blocks in styles/themes.css and ThemeContext.
const ACCENT_SWATCHES = Object.freeze({
  light: { blue: '#2563eb', violet: '#6d4fd8', green: '#15803d', orange: '#c2410c' },
  dark: { blue: '#60a5fa', violet: '#a78bfa', green: '#4ade80', orange: '#fb923c' }
})

function accentSwatchColor(id) {
  const palette = ACCENT_SWATCHES[resolvedScheme?.value === 'dark' ? 'dark' : 'light']
  return palette[id] || palette.blue
}

function themeLabel(id) {
  return t(`themes.${id}`)
}

function accentLabel(id) {
  return t(`themes.accents.${id}`)
}

function prefLabel(pref) {
  if (pref.key === 'dashboard.trafficView') return t('settings.general.trafficViewLabel')
  return pref.label
}

function prefDescription(pref) {
  if (pref.key === 'dashboard.trafficView') return t('settings.general.trafficViewDesc')
  return pref.description
}

function prefOptionLabel(pref, option) {
  if (pref.key === 'dashboard.trafficView') {
    if (option.value === 'nodes') return t('settings.general.trafficViewNodes')
    if (option.value === 'rules') return t('settings.general.trafficViewRules')
  }
  return option.label
}

function previewThemes(id) {
  return id === 'system' ? [SYSTEM_LIGHT_THEME, SYSTEM_DARK_THEME] : [id]
}

const preferenceDefs = PREFERENCE_DEFINITIONS
const preferenceValues = reactive(
  Object.fromEntries(
    preferenceDefs.map((pref) => {
      const value = usePreference(pref.key, pref.defaultValue)
      if (pref.key === 'dashboard.trafficView') {
        value.value = normalizeTrafficView(value.value, pref.defaultValue)
      }
      return [pref.key, value]
    })
  )
)
</script>

<style scoped>
.theme-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  max-width: 600px;
}

/* Option tiles: neutral hairline tiles; the selected one gets an accent ring. */
.theme-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  padding: var(--space-2) var(--space-2) var(--space-2-5);
  /* Neutral-fill radio tile, not a nested card: no hairline until selected. */
  border: 1px solid transparent;
  border-radius: var(--radius-lg);
  background: var(--color-bg-sunken);
  cursor: pointer;
  font-family: inherit;
  text-align: left;
  transition: background-color var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.theme-card:not(.active):hover {
  /* sunken and hover share a value in light, so hover shows a hairline. */
  border-color: var(--color-border-strong);
}

.theme-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.theme-card.active {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 1px var(--color-primary);
}

.theme-card__preview {
  display: flex;
  height: 72px;
  border-radius: var(--radius-md);
  overflow: hidden;
  box-shadow: 0 0 0 1px var(--color-border-default);
}

.theme-card__pane {
  flex: 1;
  display: flex;
  min-width: 0;
  background: var(--color-bg-canvas);
}

.theme-card__side {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 26%;
  padding: 7px 5px;
  background: var(--color-bg-sidebar);
  box-sizing: border-box;
}

.theme-card__logo {
  width: 10px;
  height: 10px;
  margin-bottom: 2px;
  border-radius: 3px;
  background: var(--color-brand-bg);
}

.theme-card__nav {
  height: 4px;
  border-radius: 2px;
  background: var(--color-border-strong);
}

.theme-card__nav:first-of-type {
  background: var(--color-primary);
}

.theme-card__main {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 7px;
  min-width: 0;
}

.theme-card__panel {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 5px;
  border-radius: 4px;
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}

.theme-card__line {
  height: 4px;
  border-radius: 2px;
  background: var(--color-border-strong);
}

.theme-card__line--title {
  width: 50%;
  height: 5px;
  background: var(--color-text-primary);
  opacity: 0.8;
}

.theme-card__line--short {
  width: 55%;
}

.theme-card__btn {
  align-self: flex-end;
  width: 22px;
  height: 7px;
  border-radius: 3px;
  background: var(--color-primary);
}

.theme-card__label {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: 0 var(--space-1);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.theme-card__radio {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border: 1.5px solid var(--color-border-strong);
  box-sizing: border-box;
  flex-shrink: 0;
}

.theme-card.active .theme-card__radio {
  border: 4px solid var(--color-primary);
}

.accent-swatches {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.accent-pill {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-sm);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-family: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.accent-pill:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.accent-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.accent-pill--active {
  border-color: var(--color-primary);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: 0 0 0 1px var(--color-primary);
}

.accent-pill__dot {
  width: 10px;
  height: 10px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
}

@media (max-width: 560px) {
  .theme-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-2);
  }
}
</style>
