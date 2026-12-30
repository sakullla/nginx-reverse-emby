<template>
  <div role="search" class="help-search">
    <span class="i-ph-magnifying-glass" aria-hidden="true"></span>
    <input
      ref="field"
      v-model="query"
      type="search"
      :placeholder="label"
      :aria-label="label"
      :aria-describedby="hint ? hintId : undefined"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      maxlength="1200"
      :data-testid="testId"
      @keydown.esc="onEscape"
    >
    <button v-if="query" type="button" :aria-label="t('help.clearSearch')" @click="clear">
      <span class="i-ph-x" aria-hidden="true"></span>
    </button>
  </div>
  <p v-if="hint" :id="hintId" class="help-search__hint">{{ hint }}</p>
  <span role="status" :class="empty && query.trim() ? 'help-search__empty' : 'visually-hidden'">
    {{ query.trim() ? status : '' }}
  </span>
</template>

<script setup>
import { ref, useId } from 'vue'
import { useI18n } from '../../i18n'

defineProps({
  label: { type: String, required: true },
  testId: { type: String, required: true },
  hint: { type: String, default: '' },
  empty: { type: Boolean, default: false },
  status: { type: String, required: true }
})
const query = defineModel({ type: String, required: true })
const { t } = useI18n()
const hintId = useId()
const field = ref(null)

function onEscape(event) {
  if (!query.value || event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  event.stopPropagation()
  clear()
}

function clear() {
  query.value = ''
  field.value?.focus({ preventScroll: true })
}
</script>

<style scoped>
.help-search {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: 0 var(--space-1) 0 var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  color: var(--color-text-tertiary);
  background: var(--color-bg-surface);
  font-size: 1.125rem;
}
.help-search:focus-within { box-shadow: var(--shadow-focus); border-color: var(--color-border-focus); }
.help-search input {
  min-width: 0;
  flex: 1;
  min-height: 2.5rem;
  outline: none;
  border: 0;
  background: none;
  padding: 0;
  font-size: var(--text-base);
  color: var(--color-text-primary);
}
.help-search input::-webkit-search-cancel-button { display: none; }
.help-search button {
  display: grid;
  place-items: center;
  width: 2.25rem;
  height: 2.25rem;
  border: 0;
  border-radius: var(--radius-md);
  background: none;
  color: inherit;
  font-size: 0.9375rem;
  cursor: pointer;
}
.help-search button:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.help-search__hint { margin: 0; font-size: var(--text-xs); color: var(--color-text-tertiary); }
.help-search__empty { padding-block: var(--space-5); text-align: center; font-size: var(--text-sm); color: var(--color-text-secondary); }

@media (max-width: 640px), (pointer: coarse) {
  .help-search input { font-size: 1rem; min-height: 2.75rem; }
  .help-search button { width: 2.5rem; height: 2.5rem; }
}
</style>
