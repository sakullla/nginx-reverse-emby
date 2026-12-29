<template>
  <SectionCard
    class="settings-general"
    :title="t('settings.general.themeTitle')"
    data-testid="pref-appearance"
  >
    <div class="theme-options" role="group" :aria-label="t('settings.general.themeTitle')" data-testid="pref-theme">
      <button
        v-for="theme in themes"
        :key="theme.id"
        type="button"
        class="theme-option"
        :aria-pressed="currentThemeId === theme.id"
        :data-testid="'theme-mode-' + theme.id"
        @click="setTheme(theme.id)"
      >
        <span class="theme-preview" aria-hidden="true">
          <span
            v-for="scheme in previewThemes(theme.id)"
            :key="scheme"
            class="theme-preview__pane"
            :data-theme="scheme"
            :data-accent="currentAccent"
          >
            <span class="theme-preview__navigation"></span>
            <span class="theme-preview__content">
              <span class="theme-preview__card theme-preview__card--hero"></span>
              <span class="theme-preview__card theme-preview__card--body"></span>
            </span>
          </span>
        </span>
        <span>{{ t('themes.' + theme.id) }}</span>
      </button>
    </div>

    <div class="preference-row" data-testid="pref-accent">
      <h3>{{ t('settings.general.accentTitle') }}</h3>
      <div class="accent-options" role="group" :aria-label="t('themes.accentGroup')">
        <button
          v-for="accent in accents"
          :key="accent.id"
          type="button"
          class="accent-option"
          :title="t('themes.accents.' + accent.id)"
          :aria-label="t('themes.accents.' + accent.id)"
          :aria-pressed="currentAccent === accent.id"
          :data-accent-option="accent.id"
          :data-testid="'accent-option-' + accent.id"
          @click="setAccent(accent.id)"
        >
          <span class="accent-color" :data-theme="resolvedScheme" :data-accent="accent.id" aria-hidden="true">
            <span v-if="currentAccent === accent.id" class="i-ph-check-bold"></span>
          </span>
        </button>
      </div>
    </div>

    <div class="preference-row" data-testid="pref-language">
      <h3>{{ t('language.sectionTitle') }}</h3>
      <BaseSegmented
        :model-value="locale"
        :options="languages"
        :aria-label="t('language.switchAria')"
        data-testid="settings-language-control"
        @update:model-value="setLocale"
      />
    </div>

    <div v-for="pref in preferences" :key="pref.key" class="preference-row" :data-testid="'pref-' + pref.key">
      <h3>{{ pref.label }}</h3>
      <BaseSegmented
        v-if="pref.type === 'enum'"
        v-model="preferenceValues[pref.key]"
        :options="pref.options"
        :aria-label="pref.label"
      />
    </div>
    <p class="settings-general__hint">{{ t('settings.general.behaviorDesc') }}</p>
  </SectionCard>
</template>

<script setup>
import { computed, reactive } from 'vue'
import { BaseSegmented, SectionCard } from '../base'
import { SYSTEM_DARK_THEME, SYSTEM_LIGHT_THEME, useTheme } from '../../context/ThemeContext'
import { usePreference } from '../../hooks/usePreference'
import { PREFERENCE_DEFINITIONS, normalizeTrafficView } from '../../preferences/definitions'
import { useI18n } from '../../i18n'

const { currentThemeId, currentAccent, resolvedScheme, setTheme, setAccent, themes, accents } = useTheme()
const { locale, localeOptions, setLocale, t } = useI18n()

const languages = localeOptions.map(({ value, label }) => ({ value, label, locale: value, testId: 'settings-lang-' + value }))
const preferences = computed(() => PREFERENCE_DEFINITIONS.map(pref => {
  if (pref.key !== 'dashboard.trafficView') return pref
  return {
    ...pref,
    label: t('settings.general.trafficViewLabel'),
    options: pref.options.map(option => ({
      ...option,
      label: t(option.value === 'nodes' ? 'settings.general.trafficViewNodes' : 'settings.general.trafficViewRules')
    }))
  }
}))

function previewThemes(id) {
  return id === 'system' ? [SYSTEM_LIGHT_THEME, SYSTEM_DARK_THEME] : [id]
}

const preferenceValues = reactive(Object.fromEntries(PREFERENCE_DEFINITIONS.map(pref => {
  const value = usePreference(pref.key, pref.defaultValue)
  if (pref.key === 'dashboard.trafficView') {
    value.value = normalizeTrafficView(value.value, pref.defaultValue)
  }
  return [pref.key, value]
})))
</script>

<style scoped>
.settings-general { container: preferences / inline-size; }
.settings-general :deep(.section-block__body) { gap: 0; }

.theme-options {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: clamp(var(--space-2), 3cqi, var(--space-5));
  margin: var(--space-1) 0 var(--space-4);
}

.theme-option {
  display: grid;
  align-content: start;
  gap: var(--space-2-5);
  min-width: 0;
  padding: 0;
  background: transparent;
  border: 0;
  border-radius: var(--radius-control);
  font: inherit;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.theme-option[aria-pressed='true'] { color: var(--color-primary); font-weight: var(--font-semibold); }
.theme-option:hover { color: var(--color-text-primary); }

.theme-preview {
  display: flex;
  height: clamp(3.5rem, 14cqi, 6.75rem);
  border-radius: var(--radius-control);
  overflow: hidden;
  box-shadow: 0 0 0 1px var(--color-border-default);
}

.theme-option:hover .theme-preview { box-shadow: 0 0 0 1px var(--color-border-strong); }
.theme-option[aria-pressed='true'] .theme-preview {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.theme-preview__pane {
  display: flex;
  flex: 1;
  min-width: 0;
  background: var(--color-bg-canvas);
}

.theme-preview__navigation {
  position: relative;
  width: 24%;
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-sidebar-border);
  box-sizing: border-box;
}

.theme-preview__navigation::before {
  content: '';
  display: block;
  width: 74%;
  margin: 46% auto 0;
  height: 15%;
  background: var(--color-sidebar-active-bg);
  border-left: 2px solid var(--color-primary);
  border-radius: 2px;
  box-sizing: border-box;
}

.theme-preview__navigation::after {
  content: '';
  display: block;
  width: 60%;
  margin: 18% auto 0;
  height: 8%;
  background: var(--color-sidebar-muted);
  opacity: 0.32;
  border-radius: 2px;
}

.theme-preview__content {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8%;
  flex: 1;
  padding: 9%;
  box-sizing: border-box;
}

.theme-preview__card {
  display: block;
  border-radius: 3px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-xs);
  box-sizing: border-box;
}

.theme-preview__card--hero {
  position: relative;
  height: 36%;
}

.theme-preview__card--hero::before {
  content: '';
  position: absolute;
  left: 12%;
  top: 34%;
  width: 34%;
  height: 28%;
  border-radius: 2px;
  background: var(--color-primary);
}

.theme-preview__card--body {
  position: relative;
  flex: 1;
}

.theme-preview__card--body::before,
.theme-preview__card--body::after {
  content: '';
  position: absolute;
  left: 12%;
  height: 16%;
  border-radius: 2px;
  background: var(--color-text-primary);
}

.theme-preview__card--body::before {
  top: 24%;
  width: 48%;
  opacity: 0.65;
}

.theme-preview__card--body::after {
  top: 56%;
  width: 68%;
  opacity: 0.18;
}

.preference-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-4);
  padding-block: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.preference-row h3 {
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  margin: 0;
}

.preference-row :deep(.base-segmented__item) { min-width: 4.75rem; }
.accent-options { display: flex; gap: 2px; }

.accent-option {
  display: grid;
  place-items: center;
  background: transparent;
  border: 0;
  padding: 0;
  height: 2.5rem;
  width: 2.5rem;
  cursor: pointer;
  border-radius: var(--radius-control);
}

.accent-color {
  display: grid;
  place-items: center;
  width: 1.625rem;
  height: 1.625rem;
  color: var(--color-on-primary);
  background: var(--color-button-bg);
  border-radius: 50%;
  font-size: 1rem;
}

.accent-option:hover .accent-color, .accent-option[aria-pressed='true'] .accent-color {
  outline: 2px solid var(--color-button-bg);
  outline-offset: 2px;
}

.settings-general__hint {
  margin: var(--space-2) 0 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

@container preferences (max-width: 360px) {
  .theme-option { font-size: var(--text-xs); }
  .preference-row { padding-block: var(--space-3); }
  .preference-row :deep(.base-segmented__item) { min-width: 3.5rem; padding-inline: var(--space-2); }
  .preference-row:has(.base-segmented) { align-items: start; flex-direction: column; }
  .preference-row .base-segmented { width: 100%; }
  .preference-row :deep(.base-segmented__item) { flex: 1; }
}
</style>
