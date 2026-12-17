<template>
  <div class="settings-general">
    <header class="task-header">
      <div>
        <h2 class="task-header__title">{{ t('settings.general.title') }}</h2>
        <p class="task-header__desc">{{ t('settings.general.desc') }}</p>
      </div>
    </header>

    <section class="settings-section" data-testid="pref-language">
      <div class="settings-section__header">
        <div class="settings-section__header-text">
          <h3 class="settings-section__title">{{ t('language.sectionTitle') }}</h3>
          <p class="settings-section__desc">{{ t('language.sectionDesc') }}</p>
        </div>
      </div>
      <div class="settings-section__body settings-prefs">
        <div class="settings-pref">
          <div class="settings-pref__text">
            <h4 class="settings-pref__label">{{ t('language.label') }}</h4>
          </div>
          <div class="settings-pref__control" role="group" :aria-label="t('language.switchAria')" data-testid="settings-language-control">
            <button
              v-for="option in localeOptions"
              :key="option.value"
              type="button"
              class="settings-pref__option"
              :class="{ 'settings-pref__option--active': locale === option.value }"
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
    </section>

    <section class="settings-section">
      <div class="settings-section__header">
        <div class="settings-section__header-text">
          <h3 class="settings-section__title">{{ t('settings.general.themeTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.general.themeDesc') }}</p>
        </div>
      </div>
      <div class="settings-section__body">
        <div class="theme-grid" data-testid="pref-theme">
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

        <div class="accent-row" data-testid="pref-accent">
          <div class="settings-pref__text">
            <h4 class="settings-pref__label">{{ t('settings.general.accentTitle') }}</h4>
            <p class="settings-pref__desc">{{ t('settings.general.accentDesc') }}</p>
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
              <span class="accent-pill__dot" :style="{ background: accentSwatchColor(accent.id) }" aria-hidden="true"></span>
              <span>{{ accentLabel(accent.id) }}</span>
            </button>
          </div>
        </div>
      </div>
    </section>

    <section class="settings-section">
      <div class="settings-section__header">
        <div class="settings-section__header-text">
          <h3 class="settings-section__title">{{ t('settings.general.behaviorTitle') }}</h3>
          <p class="settings-section__desc">{{ t('settings.general.behaviorDesc') }}</p>
        </div>
      </div>
      <div class="settings-section__body settings-prefs">
        <div
          v-for="pref in preferenceDefs"
          :key="pref.key"
          class="settings-pref"
          :data-testid="`pref-${pref.key}`"
        >
          <div class="settings-pref__text">
            <h4 class="settings-pref__label">{{ prefLabel(pref) }}</h4>
            <p v-if="pref.description" class="settings-pref__desc">{{ prefDescription(pref) }}</p>
          </div>
          <div v-if="pref.type === 'enum'" class="settings-pref__control" role="group" :aria-label="prefLabel(pref)">
            <button
              v-for="option in pref.options"
              :key="option.value"
              type="button"
              class="settings-pref__option"
              :class="{ 'settings-pref__option--active': preferenceValues[pref.key] === option.value }"
              :aria-pressed="preferenceValues[pref.key] === option.value"
              @click="preferenceValues[pref.key] = option.value"
            >
              {{ prefOptionLabel(pref, option) }}
            </button>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { reactive } from 'vue'
import { SYSTEM_DARK_THEME, SYSTEM_LIGHT_THEME, useTheme } from '../../context/ThemeContext'
import { usePreference } from '../../hooks/usePreference'
import { PREFERENCE_DEFINITIONS, normalizeTrafficView } from '../../preferences/definitions'
import { useI18n } from '../../i18n'

const {
  currentThemeId: currentTheme,
  currentAccent,
  setTheme,
  setAccent,
  themes,
  accents
} = useTheme()
const { locale, localeOptions, setLocale, t } = useI18n()

const ACCENT_SWATCHES = Object.freeze({
  indigo: '#5e6ad2',
  sakura: '#d95b8b',
  green: '#16a34a',
  ocean: '#0284c7'
})

function accentSwatchColor(id) {
  return ACCENT_SWATCHES[id] || ACCENT_SWATCHES.indigo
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
.settings-general {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.task-header__title {
  margin: 0 0 var(--space-1);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  color: var(--color-text-primary);
}

.task-header__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.settings-prefs {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.settings-pref {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.settings-pref__text {
  min-width: 0;
  flex: 1 1 12rem;
}

.settings-pref__label {
  margin: 0 0 2px;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.settings-pref__desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.settings-pref__control {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  background: var(--color-bg-canvas);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  flex-shrink: 0;
}

.settings-pref__option {
  min-width: 4.5rem;
  padding: 0.375rem 0.75rem;
  border: 1px solid transparent;
  border-radius: calc(var(--radius-md) - 2px);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  font-family: inherit;
  transition: background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.settings-pref__option:hover:not(.settings-pref__option--active) {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.settings-pref__option:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.settings-pref__option--active {
  background: var(--color-bg-surface);
  border-color: var(--color-border-default);
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-xs);
}

.theme-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  max-width: 640px;
}

.theme-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  padding: var(--space-1-5) var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  cursor: pointer;
  font-family: inherit;
  text-align: left;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.theme-card:hover {
  border-color: var(--color-border-strong);
}

.theme-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.theme-card.active {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-100);
}

.theme-card__preview {
  display: flex;
  height: 76px;
  border-radius: var(--radius-md);
  overflow: hidden;
  border: 1px solid var(--color-border-subtle);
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
  border-right: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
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
  border: 1px solid var(--color-border-default);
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

.accent-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-4);
  flex-wrap: wrap;
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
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
  padding: var(--space-1-5) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-family: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.accent-pill:hover {
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.accent-pill:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.accent-pill--active {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.accent-pill__dot {
  width: 10px;
  height: 10px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
  box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.12);
}

@media (max-width: 560px) {
  .theme-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-2);
  }
}
</style>
