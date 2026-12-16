<template>
  <div
    class="lang-switcher"
    :class="{ 'lang-switcher--compact': compact }"
    role="group"
    :aria-label="t('language.switchAria')"
    data-testid="language-switcher"
  >
    <button
      v-for="option in localeOptions"
      :key="option.value"
      type="button"
      class="lang-switcher__btn"
      :class="{ 'lang-switcher__btn--active': locale === option.value }"
      :aria-pressed="locale === option.value ? 'true' : 'false'"
      :data-locale="option.value"
      :data-testid="`lang-option-${option.value}`"
      :title="option.fullLabel"
      @click="setLocale(option.value)"
    >
      {{ option.label }}
    </button>
  </div>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({
  compact: { type: Boolean, default: false }
})

const { locale, localeOptions, setLocale, t } = useI18n()
</script>

<style scoped>
.lang-switcher {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  height: var(--control-height-icon);
  box-sizing: border-box;
  flex-shrink: 0;
}

.lang-switcher__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  padding: 0 var(--space-2);
  border: 0;
  border-radius: calc(var(--radius-md) - 2px);
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  line-height: 1;
  cursor: pointer;
  white-space: nowrap;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.lang-switcher__btn:hover:not(.lang-switcher__btn--active) {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}

.lang-switcher__btn--active {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.lang-switcher--compact .lang-switcher__btn {
  padding: 0 var(--space-1-5);
}
</style>
