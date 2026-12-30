<template>
  <SectionCard
    class="settings-general"
    :title="t('settings.general.themeTitle')"
    data-testid="pref-appearance"
  >
    <template #actions>
      <BaseButton
        variant="ghost"
        size="sm"
        data-testid="reset-appearance"
        :aria-label="t('settings.general.resetAppearance')"
        :title="t('settings.general.resetAppearance')"
        :disabled="currentThemeId === 'system' && currentAccent === DEFAULT_ACCENT"
        @click="resetAppearance"
      >
        <span class="i-ph-arrow-counter-clockwise" aria-hidden="true" />
        <span class="reset-label">{{ t('settings.general.resetAppearance') }}</span>
      </BaseButton>
    </template>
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
        <ThemeModePreview :schemes="previewThemes(theme.id)" :accent="currentAccent" />
        <span class="theme-option__footer">
          <span class="theme-option__label">{{ theme.id === 'system' ? t('settings.general.systemMode') : t('themes.' + theme.id) }}</span>
          <span v-if="currentThemeId === theme.id" class="theme-option__check" aria-hidden="true">
            <span class="i-ph-check-bold"></span>
          </span>
        </span>
      </button>
    </div>

    <div class="preference-studio" data-testid="pref-accent">
      <h3>{{ t('settings.general.accentTitle') }}</h3>
      <div class="theme-accents" role="group" :aria-label="t('settings.general.accentTitle')">
        <button
          v-for="accent in accents"
          :key="accent.id"
          type="button"
          class="theme-accent"
          :title="t('themes.accentDescriptions.' + accent.id)"
          :aria-pressed="currentAccent === accent.id"
          :data-accent-option="accent.id"
          :data-testid="'accent-option-' + accent.id"
          @click="setAccent(accent.id)"
        >
          <span class="theme-accent__swatch" :data-theme="resolvedScheme" :data-accent="accent.id" aria-hidden="true">
            <span v-if="currentAccent === accent.id" class="i-ph-check-bold"></span>
          </span>
          <span>{{ t('themes.accents.' + accent.id) }}</span>
        </button>
      </div>
    </div>

    <div class="preference-row" data-testid="pref-language">
      <div class="preference-row__label">
        <h3>{{ t('language.sectionTitle') }}</h3>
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
    <p class="settings-general__hint">
      <span class="i-ph-device-mobile" aria-hidden="true" />
      {{ t('settings.general.behaviorDesc') }}
    </p>
  </SectionCard>
</template>

<script setup>
import { computed, reactive } from 'vue'
import ThemeModePreview from './ThemeModePreview.vue'
import { BaseButton, BaseSegmented, SectionCard } from '../base'
import { DEFAULT_ACCENT, SYSTEM_DARK_THEME, SYSTEM_LIGHT_THEME, useTheme } from '../../context/ThemeContext'
import { usePreference } from '../../hooks/usePreference'
import { PREFERENCE_DEFINITIONS, normalizeTrafficView } from '../../preferences/definitions'
import { useI18n } from '../../i18n'

const { currentThemeId, currentAccent, resolvedScheme, setTheme, setAccent, themes, accents } = useTheme()
const { locale, localeOptions, setLocale, t } = useI18n()

const languages = localeOptions.map(({ value, fullLabel }) => ({ value, label: fullLabel, locale: value, testId: 'settings-lang-' + value }))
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

function resetAppearance() {
  setTheme('system')
  setAccent(DEFAULT_ACCENT)
}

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
.settings-general :deep(.section-block__header) { flex-flow: row wrap; align-items: center; justify-content: space-between; gap: var(--space-1); }
.settings-general :deep(.section-block__actions) { width: auto; }
.settings-general :deep(.section-block__body) { gap: var(--space-5); }

.theme-options,
.theme-accents {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: clamp(var(--space-2), 2cqi, var(--space-4));
}

.theme-option,
.theme-accent {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-2);
  text-align: left;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: border-color var(--duration-fast), background-color var(--duration-fast), box-shadow var(--duration-fast);
}

.theme-option :deep(.theme-preview svg) { background: var(--color-bg-canvas); }

.theme-option:hover,
.theme-accent:hover { background: var(--color-bg-subtle); border-color: var(--color-border-strong); }
.theme-option:focus-visible,
.theme-accent:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 3px; }
.theme-option[aria-pressed="true"],
.theme-accent[aria-pressed="true"] {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: inset 0 0 0 1px var(--color-primary);
  color: var(--color-primary);
}

.theme-option__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1);
  min-height: 1.5rem;
  padding-inline: var(--space-1);
  overflow-wrap: anywhere;
}
.theme-option__check,
.theme-accent__swatch {
  display: inline-grid;
  flex-shrink: 0;
  place-items: center;
  width: 1.125rem;
  height: 1.125rem;
  border-radius: 50%;
  background: var(--color-button-bg);
  color: var(--color-button-ink);
  font-size: var(--text-xs);
}

.preference-studio { display: grid; gap: var(--space-3); min-width: 0; }
.theme-accents { grid-template-columns: repeat(5, minmax(0, 1fr)); }
.theme-accent {
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  padding: var(--space-3);
  min-height: 3.25rem;
  overflow-wrap: anywhere;
}

.theme-accent__swatch { width: 1.625rem; height: 1.625rem; font-size: var(--text-sm); }
.preference-row {
  display: flex;
  gap: var(--space-3);
  justify-content: space-between;
  align-items: center;
  min-width: 0;
  padding-top: var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
}
.preference-row :deep(.base-segmented) { flex-shrink: 0; }
.preference-row__label { display: grid; gap: var(--space-1); min-width: 0; }
.settings-general h3 { margin: 0; font-size: var(--text-base); font-weight: var(--font-semibold); color: var(--color-text-primary); }
.settings-general p { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); line-height: 1.5; }
.settings-general .settings-general__hint { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-xs); }
.settings-general__hint > span { font-size: 1rem; flex-shrink: 0; }

/* All five themes stay on one row; the swatch moves above the name first. */
@container preferences (max-width: 44rem) {
  .theme-accents { gap: var(--space-1-5); }
  .theme-accent {
    grid-template-columns: minmax(0, 1fr);
    justify-items: center;
    gap: var(--space-1-5);
    padding: var(--space-2) var(--space-1);
    text-align: center;
  }
}

@container preferences (max-width: 30rem) {
  .theme-option { gap: var(--space-1); padding: var(--space-1-5); }
  .theme-option__footer { padding: 0; font-size: var(--text-xs); }
  .theme-option__check { width: 1rem; height: 1rem; }
  .theme-accent { font-size: var(--text-xs); }
  .preference-row { align-items: stretch; flex-direction: column; gap: var(--space-2); padding-top: var(--space-4); }
  .preference-row :deep(.base-segmented__item) { flex: 1 1 0; }
  .settings-general :deep(.section-block__body) { gap: var(--space-4); }
  .settings-general h3 { font-size: var(--text-sm); }
}

@container preferences (max-width: 18rem) {
  .reset-label { display: none; }
  .theme-option { position: relative; }
  .theme-option__check { position: absolute; top: var(--space-1); right: var(--space-1); }
  .theme-option__footer { justify-content: center; }
  .theme-accents { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
</style>
