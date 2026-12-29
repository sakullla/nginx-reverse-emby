<template>
  <SectionCard
    class="settings-general"
    :title="t('settings.general.themeTitle')"
    :description="t('settings.general.themeDesc')"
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
            <span class="theme-preview__navigation">
              <span class="theme-preview__brand"></span>
              <span class="theme-preview__nav-active"></span>
              <span class="theme-preview__nav-line"></span>
            </span>
            <span class="theme-preview__content">
              <span class="theme-preview__top">
                <span class="theme-preview__title"></span>
                <span class="theme-preview__cta"></span>
              </span>
              <span class="theme-preview__card theme-preview__card--hero">
                <span class="theme-preview__bar theme-preview__bar--a"></span>
                <span class="theme-preview__bar theme-preview__bar--b"></span>
                <span class="theme-preview__bar theme-preview__bar--c"></span>
              </span>
              <span class="theme-preview__card theme-preview__card--body"></span>
            </span>
          </span>
        </span>
        <span class="theme-option__footer">
          <span class="theme-option__label">{{ t('themes.' + theme.id) }}</span>
          <span v-if="currentThemeId === theme.id" class="theme-option__check" aria-hidden="true">
            <span class="i-ph-check-bold"></span>
          </span>
        </span>
      </button>
    </div>

    <div class="preference-studio" data-testid="pref-accent">
      <div class="preference-studio__head">
        <div class="preference-studio__title-row">
          <h3>{{ t('settings.general.themeStudioTitle') }}</h3>
          <span class="preference-studio__tag">{{ t('settings.general.accentTitle') }}</span>
        </div>
        <p class="preference-studio__desc">{{ t('settings.general.themeStudioDesc') }}</p>
      </div>

      <div class="theme-preset-grid" role="group" :aria-label="t('themes.presetGroup')">
        <button
          v-for="accent in accents"
          :key="accent.id"
          type="button"
          class="theme-preset-card"
          :title="t('themes.accents.' + accent.id)"
          :aria-label="t('themes.accents.' + accent.id)"
          :aria-pressed="currentAccent === accent.id"
          :data-accent-option="accent.id"
          :data-testid="'accent-option-' + accent.id"
          @click="setAccent(accent.id)"
        >
          <span
            class="theme-preset-card__preview"
            :data-theme="resolvedScheme"
            :data-accent="accent.id"
            aria-hidden="true"
          >
            <span class="preset-mini__sidebar">
              <span class="preset-mini__brand"></span>
              <span class="preset-mini__nav preset-mini__nav--active"></span>
              <span class="preset-mini__nav"></span>
              <span class="preset-mini__nav preset-mini__nav--short"></span>
            </span>
            <span class="preset-mini__canvas">
              <span class="preset-mini__head">
                <span class="preset-mini__heading"></span>
                <span class="preset-mini__btn"></span>
              </span>
              <span class="preset-mini__cards">
                <span class="preset-mini__card">
                  <span class="preset-mini__kpi-dot preset-mini__kpi-dot--ok"></span>
                  <span class="preset-mini__kpi-line"></span>
                </span>
                <span class="preset-mini__card">
                  <span class="preset-mini__kpi-dot preset-mini__kpi-dot--primary"></span>
                  <span class="preset-mini__kpi-line"></span>
                </span>
              </span>
              <span class="preset-mini__palette">
                <span class="preset-mini__swatch preset-mini__swatch--1"></span>
                <span class="preset-mini__swatch preset-mini__swatch--2"></span>
                <span class="preset-mini__swatch preset-mini__swatch--3"></span>
                <span class="preset-mini__swatch preset-mini__swatch--4"></span>
                <span class="preset-mini__swatch preset-mini__swatch--5"></span>
                <span class="preset-mini__swatch preset-mini__swatch--6"></span>
              </span>
            </span>
          </span>

          <span class="theme-preset-card__footer">
            <span class="theme-preset-card__info">
              <strong class="theme-preset-card__name">{{ t('themes.accents.' + accent.id) }}</strong>
              <span class="theme-preset-card__desc">{{ t('themes.accentDescriptions.' + accent.id) }}</span>
            </span>
            <span
              class="theme-preset-card__badge"
              :data-theme="resolvedScheme"
              :data-accent="accent.id"
              aria-hidden="true"
            >
              <span v-if="currentAccent === accent.id" class="i-ph-check-bold"></span>
            </span>
          </span>
        </button>
      </div>
    </div>

    <div class="preference-row" data-testid="pref-language">
      <div class="preference-row__label">
        <h3>{{ t('language.sectionTitle') }}</h3>
        <p>{{ t('settings.general.languageDesc') }}</p>
      </div>
      <BaseSegmented
        :model-value="locale"
        :options="languages"
        :aria-label="t('language.switchAria')"
        data-testid="settings-language-control"
        @update:model-value="setLocale"
      />
    </div>

    <div v-for="pref in preferences" :key="pref.key" class="preference-row" :data-testid="'pref-' + pref.key">
      <div class="preference-row__label">
        <h3>{{ pref.label }}</h3>
        <p v-if="pref.key === 'dashboard.trafficView'">{{ t('settings.general.trafficViewDesc') }}</p>
      </div>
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

/* ---------- Appearance mode selector cards ---------- */
.theme-options {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: clamp(var(--space-2-5), 2.5cqi, var(--space-4));
  margin: var(--space-1) 0 var(--space-5);
}

.theme-option {
  display: grid;
  align-content: start;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-2);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  font: inherit;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.theme-option:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
  color: var(--color-text-primary);
  transform: translateY(-1px);
}

.theme-option[aria-pressed='true'] {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-bg-surface) 92%, var(--color-primary-subtle));
  box-shadow:
    0 0 0 1px var(--color-primary),
    var(--shadow-surface-hover);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.theme-option:focus-visible,
.theme-preset-card:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.theme-option__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: 0 var(--space-1);
}

.theme-option__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.theme-option__check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.125rem;
  height: 1.125rem;
  border-radius: var(--radius-full);
  background: var(--gradient-btn-primary);
  color: var(--color-button-ink);
  font-size: 0.6875rem;
  flex-shrink: 0;
}

.theme-preview {
  display: flex;
  height: clamp(4.25rem, 14cqi, 6.75rem);
  border-radius: var(--radius-lg);
  overflow: hidden;
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
}

.theme-preview__pane {
  display: flex;
  flex: 1;
  min-width: 0;
  background: var(--gradient-atmosphere), var(--color-bg-canvas);
}

.theme-preview__navigation {
  display: flex;
  flex-direction: column;
  gap: 10%;
  width: 26%;
  padding: 10% 8%;
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-sidebar-border);
  box-sizing: border-box;
}

.theme-preview__brand {
  width: 42%;
  aspect-ratio: 1;
  border-radius: 3px;
  background: var(--gradient-brand);
}

.theme-preview__nav-active {
  position: relative;
  width: 100%;
  height: 14%;
  border-radius: 3px;
  background: var(--color-sidebar-active-bg);
  box-shadow: inset 2px 0 0 var(--color-primary);
}

.theme-preview__nav-line {
  width: 72%;
  height: 9%;
  border-radius: 2px;
  background: var(--color-sidebar-muted);
  opacity: 0.34;
}

.theme-preview__content {
  display: flex;
  flex-direction: column;
  gap: 8%;
  flex: 1;
  padding: 9%;
  box-sizing: border-box;
}

.theme-preview__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8%;
  height: 18%;
}

.theme-preview__title {
  width: 42%;
  height: 62%;
  border-radius: 2px;
  background: var(--color-text-primary);
  opacity: 0.72;
}

.theme-preview__cta {
  width: 28%;
  height: 100%;
  border-radius: 3px;
  background: var(--gradient-btn-primary);
}

.theme-preview__card {
  display: flex;
  align-items: flex-end;
  gap: 6%;
  padding: 8%;
  border-radius: 4px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  box-sizing: border-box;
}

.theme-preview__card--hero {
  height: 36%;
}

.theme-preview__bar {
  flex: 1;
  border-radius: 2px;
}

.theme-preview__bar--a { height: 70%; background: var(--color-chart-1); }
.theme-preview__bar--b { height: 100%; background: var(--color-chart-2); }
.theme-preview__bar--c { height: 55%; background: var(--color-chart-4); }

.theme-preview__card--body {
  position: relative;
  flex: 1;
}

.theme-preview__card--body::before,
.theme-preview__card--body::after {
  content: '';
  position: absolute;
  left: 10%;
  height: 18%;
  border-radius: 2px;
  background: var(--color-text-primary);
}

.theme-preview__card--body::before {
  top: 26%;
  width: 46%;
  opacity: 0.56;
}

.theme-preview__card--body::after {
  top: 58%;
  width: 68%;
  opacity: 0.18;
}

/* ---------- Visual Theme Studio (4 preset cards) ---------- */
.preference-studio {
  display: grid;
  gap: var(--space-3-5);
  padding-block: var(--space-4-5);
  border-top: 1px solid var(--color-border-subtle);
}

.preference-studio__head {
  display: grid;
  gap: var(--space-1);
}

.preference-studio__title-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.preference-studio__head h3 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.preference-studio__tag {
  padding: 0.0625rem var(--space-2);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-primary-200);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  line-height: 1.5;
}

.preference-studio__desc {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.theme-preset-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3-5);
}

.theme-preset-card {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  text-align: left;
  font: inherit;
  color: var(--color-text-primary);
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.theme-preset-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
  transform: translateY(-2px);
}

.theme-preset-card[aria-pressed='true'] {
  border-color: var(--color-primary);
  background: color-mix(in srgb, var(--color-bg-surface) 92%, var(--color-primary-subtle));
  box-shadow:
    0 0 0 1px var(--color-primary),
    var(--shadow-surface-hover);
}

.theme-preset-card__preview {
  display: flex;
  height: 5.75rem;
  border-radius: var(--radius-lg);
  overflow: hidden;
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-canvas);
}

.preset-mini__sidebar {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  width: 24%;
  padding: 0.5rem 0.4375rem;
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-sidebar-border);
  box-sizing: border-box;
}

.preset-mini__brand {
  width: 0.875rem;
  height: 0.875rem;
  border-radius: 4px;
  background: var(--gradient-brand);
  margin-bottom: 0.125rem;
}

.preset-mini__nav {
  height: 0.375rem;
  width: 78%;
  border-radius: 3px;
  background: var(--color-sidebar-muted);
  opacity: 0.28;
}

.preset-mini__nav--short { width: 58%; }

.preset-mini__nav--active {
  width: 100%;
  height: 0.6875rem;
  opacity: 1;
  background: var(--color-sidebar-active-bg);
  box-shadow: inset 2.5px 0 0 var(--color-primary), 0 1px 2px rgb(0 0 0 / 0.08);
}

.preset-mini__canvas {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 0.4375rem;
  flex: 1;
  min-width: 0;
  padding: 0.5rem 0.625rem;
  background: var(--gradient-atmosphere), var(--color-bg-canvas);
  box-sizing: border-box;
}

.preset-mini__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.preset-mini__heading {
  width: 38%;
  height: 0.4375rem;
  border-radius: 3px;
  background: var(--color-text-primary);
  opacity: 0.72;
}

.preset-mini__btn {
  width: 2.375rem;
  height: 0.75rem;
  border-radius: 4px;
  background: var(--gradient-btn-primary);
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.25);
}

.preset-mini__cards {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.375rem;
  flex: 1;
}

.preset-mini__card {
  display: flex;
  align-items: center;
  gap: 0.3125rem;
  padding: 0.3125rem 0.4375rem;
  border-radius: 5px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
}

.preset-mini__kpi-dot {
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: var(--radius-full);
  flex-shrink: 0;
}

.preset-mini__kpi-dot--ok { background: var(--color-success-solid); }
.preset-mini__kpi-dot--primary { background: var(--color-primary); }

.preset-mini__kpi-line {
  flex: 1;
  height: 0.3125rem;
  border-radius: 2px;
  background: var(--color-text-secondary);
  opacity: 0.35;
}

.preset-mini__palette {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 0.25rem;
  height: 0.375rem;
}

.preset-mini__swatch { border-radius: var(--radius-full); }
.preset-mini__swatch--1 { background: var(--color-chart-1); }
.preset-mini__swatch--2 { background: var(--color-chart-2); }
.preset-mini__swatch--3 { background: var(--color-chart-3); }
.preset-mini__swatch--4 { background: var(--color-chart-4); }
.preset-mini__swatch--5 { background: var(--color-chart-5); }
.preset-mini__swatch--6 { background: var(--color-chart-6); }

.theme-preset-card__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: 0 var(--space-1) var(--space-0-5);
}

.theme-preset-card__info {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.theme-preset-card__name {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.theme-preset-card__desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.theme-preset-card__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.625rem;
  height: 1.625rem;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--gradient-btn-primary);
  color: var(--color-button-ink);
  font-size: 0.875rem;
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.28), var(--shadow-xs);
}

.theme-preset-card[aria-pressed='true'] .theme-preset-card__badge {
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.3),
    0 0 0 2px var(--color-bg-surface),
    0 0 0 4px var(--color-button-bg);
}

/* ---------- Other preference rows ---------- */
.preference-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-4);
  padding-block: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}

.preference-row__label {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.preference-row h3 {
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  margin: 0;
}

.preference-row__label p {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.preference-row :deep(.base-segmented__item) { min-width: 4.75rem; }

.settings-general__hint {
  margin: var(--space-2) 0 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

@container preferences (max-width: 520px) {
  .theme-preset-grid { grid-template-columns: minmax(0, 1fr); }
}

@container preferences (max-width: 360px) {
  .theme-option { font-size: var(--text-xs); padding: var(--space-1-5); }
  .preference-row { padding-block: var(--space-3); }
  .preference-row :deep(.base-segmented__item) { min-width: 3.5rem; padding-inline: var(--space-2); }
  .preference-row:has(.base-segmented) { align-items: start; flex-direction: column; }
  .preference-row .base-segmented { width: 100%; }
  .preference-row :deep(.base-segmented__item) { flex: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .theme-option,
  .theme-preset-card { transition: none; }
  .theme-option:hover,
  .theme-preset-card:hover { transform: none; }
}
</style>
