<template>
  <nav
    v-if="total > 0"
    class="list-pagination"
    :class="{ 'list-pagination--single': totalPages <= 1 }"
    :aria-label="t('ui.pagination.label')"
  >
    <div class="list-pagination__info">
      <span class="list-pagination__meta" role="status" aria-live="polite">{{ summary || metaLabel }}</span>
      <slot name="settings" />
    </div>
    <div v-if="totalPages > 1" class="list-pagination__controls">
      <button
        type="button"
        class="list-pagination__btn"
        :aria-label="t('ui.pagination.previous')"
        :title="t('ui.pagination.previous')"
        :data-testid="testPrefix ? `${testPrefix}-prev-page` : undefined"
        :disabled="page <= 1 || busy"
        @click="emitPage(page - 1)"
      >
        <span class="i-ph-caret-left" aria-hidden="true"></span>
        <span class="list-pagination__direction">{{ t('ui.pagination.previous') }}</span>
      </button>
      <div class="list-pagination__numbers">
        <template v-for="item in pageNumbers" :key="item">
          <span v-if="typeof item !== 'number'" class="list-pagination__gap" aria-hidden="true">…</span>
          <button
            v-else
            type="button"
            class="list-pagination__number"
            :aria-label="t('ui.pagination.page', { page: item })"
            :aria-current="item === page ? 'page' : undefined"
            :disabled="busy"
            @click="emitPage(item)"
          >{{ item }}</button>
        </template>
      </div>
      <form
        class="list-pagination__jump"
        :class="{ 'list-pagination__jump--long': totalPages > 7 }"
        @submit.prevent="jump"
      >
        <input
          ref="pageInput"
          v-model="draft"
          type="text"
          inputmode="numeric"
          enterkeyhint="go"
          autocomplete="off"
          :aria-label="t('ui.pagination.jump', { pages: totalPages })"
          :aria-invalid="invalid || undefined"
          :aria-describedby="invalid ? errorId : undefined"
          :disabled="busy"
          :size="Math.max(2, String(totalPages).length)"
          @focus="$event.target.select()"
          @input="invalid = false"
          @keydown.esc="resetJump"
          @keydown.enter="guardComposition"
        />
        <span class="list-pagination__total">/ {{ totalPages }}</span>
        <button
          type="submit"
          class="list-pagination__go"
          :title="t('ui.pagination.jump', { pages: totalPages })"
          :disabled="busy"
        >{{ t('ui.pagination.go') }}</button>
      </form>
      <button
        type="button"
        class="list-pagination__btn"
        :aria-label="t('ui.pagination.next')"
        :title="t('ui.pagination.next')"
        :data-testid="testPrefix ? `${testPrefix}-next-page` : undefined"
        :disabled="page >= totalPages || busy"
        @click="emitPage(page + 1)"
      >
        <span class="list-pagination__direction">{{ t('ui.pagination.next') }}</span>
        <span class="i-ph-caret-right" aria-hidden="true"></span>
      </button>
    </div>
    <span v-if="invalid" :id="errorId" class="list-pagination__error" role="alert">{{ t('ui.pagination.jump', { pages: totalPages }) }}</span>
  </nav>
</template>

<script setup>
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 20 },
  total: { type: Number, default: 0 },
  summary: { type: String, default: '' },
  busy: { type: Boolean, default: false },
  testPrefix: { type: String, default: '' }
})

const emit = defineEmits(['update:page'])
const { t } = useI18n()
const pageInput = ref(null)
const errorId = `page-error-${useId()}`
const draft = ref(String(props.page))
const invalid = ref(false)
const totalPages = computed(() => {
  const size = props.pageSize > 0 ? props.pageSize : 20
  return Math.max(1, Math.ceil(Math.max(0, props.total) / size))
})
const metaLabel = computed(() => {
  const count = t('ui.pagination.count', { count: props.total })
  return totalPages.value > 1
    ? t('ui.pagination.summary', { count, page: props.page, pages: totalPages.value })
    : count
})

// Never allocate a button for every page on large fleets.
const pageNumbers = computed(() => {
  const last = totalPages.value
  const current = props.page
  if (last <= 7) return Array.from({ length: last }, (_, i) => i + 1)
  if (current <= 4) return [1, 2, 3, 4, 5, 'right', last]
  if (current >= last - 3) return [1, 'left', last - 4, last - 3, last - 2, last - 1, last]
  return [1, 'left', current - 1, current, current + 1, 'right', last]
})

function resetJump(event) {
  if (event?.isComposing || event?.keyCode === 229) return
  event?.preventDefault()
  event?.stopPropagation()
  draft.value = String(props.page)
  invalid.value = false
}

function guardComposition(event) {
  if (event.isComposing || event.keyCode === 229) event.preventDefault()
}

function jump() {
  if (props.busy) return
  const value = draft.value.trim().normalize('NFKC')
  const next = Number(value)
  if (!/^\d+$/.test(value) || !Number.isSafeInteger(next) || next < 1 || next > totalPages.value) {
    invalid.value = true
    pageInput.value?.focus()
    pageInput.value?.select()
    return
  }
  emitPage(next)
}

function emitPage(next) {
  if (props.busy) return
  resetJump()
  if (next !== props.page && next > 0 && next <= totalPages.value) emit('update:page', next)
}

watch([() => props.page, totalPages], () => resetJump())
</script>

<style scoped>
.list-pagination {
  container: pager / inline-size;
  display: flex;
  align-items: center;
  gap: var(--space-2) var(--space-4);
  flex-wrap: wrap;
  min-width: 0;
  margin-top: var(--space-4);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-tertiary);
}

.list-pagination__info,
.list-pagination__controls,
.list-pagination__jump,
.list-pagination__numbers {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: var(--space-1);
}

.list-pagination__info { gap: var(--space-3); }
.list-pagination__meta { line-height: 1.4; }
.list-pagination__controls { margin-left: auto; }
.list-pagination__gap { padding-inline: var(--space-1); }

.list-pagination button,
.list-pagination input {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  margin: 0;
  min-height: 2rem;
  min-width: 2rem;
  padding: 0 var(--space-1-5);
  box-sizing: border-box;
  background: transparent;
  color: var(--color-text-secondary);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  font: inherit;
  font-weight: var(--font-medium);
  transition: background var(--duration-fast), color var(--duration-fast);
}

.list-pagination button { cursor: pointer; }
.list-pagination .list-pagination__btn,
.list-pagination input {
  background: var(--color-bg-surface);
  border-color: var(--color-border-control);
}

.list-pagination input {
  text-align: center;
  min-width: 3rem;
  max-width: 5.25rem;
}

.list-pagination button:disabled { opacity: 0.45; cursor: not-allowed; }

.list-pagination button:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.list-pagination button[aria-current="page"],
.list-pagination button[aria-current="page"]:hover:not(:disabled) {
  color: var(--color-text-primary);
  background: var(--color-bg-active);
  font-weight: var(--font-semibold);
  cursor: default;
}

.list-pagination__jump {
  display: none;
  gap: var(--space-1-5);
  margin-inline: var(--space-1);
}
.list-pagination__jump--long { display: flex; order: 1; margin-left: var(--space-3); }
.list-pagination .list-pagination__go { color: var(--color-primary); }
.list-pagination input[aria-invalid="true"] { border-color: var(--color-danger); }
.list-pagination__error { color: var(--color-danger-text); width: 100%; text-align: right; }

@container pager (max-width: 54rem) {
  .list-pagination__info { flex: 1 0 100%; justify-content: space-between; }
  .list-pagination__controls { margin-inline: auto; }
}
@container pager (max-width: 38rem) {
  .list-pagination__numbers,
  .list-pagination__direction { display: none; }
  .list-pagination__jump { display: flex; order: 0; margin: 0; }
  .list-pagination__controls { width: 100%; justify-content: space-between; }
  .list-pagination__error { text-align: center; }
}
@media (pointer: coarse) {
  .list-pagination button,
  .list-pagination input { min-width: 2.375rem; min-height: 2.375rem; }
  .list-pagination input { font-size: var(--text-md); }
}
</style>
