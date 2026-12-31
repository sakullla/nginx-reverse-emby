<template>
  <div
    v-if="items.length"
    class="resource-tags"
    :class="{ 'resource-tags--expanded': expanded, 'resource-tags--card': card }"
    @keydown.esc="collapse"
  >
    <button
      v-for="tag in expanded ? items : items.slice(0, limit)"
      :key="tag"
      type="button"
      class="resource-tags__tag"
      :title="t('serviceCenter.filters.filterByTag', { tag })"
      :aria-label="t('serviceCenter.filters.filterByTag', { tag })"
      :data-testid="testPrefix + '-tag'"
      @click.stop="$emit('select', tag)"
    >#{{ tag }}</button>
    <button
      v-if="hidden"
      ref="more"
      type="button"
      class="resource-tags__more"
      :aria-expanded="expanded"
      :aria-label="moreLabel"
      :title="moreLabel"
      :data-testid="testPrefix + '-tags-more'"
      @click.stop="expanded = !expanded"
    >
      <span v-if="expanded" class="i-ph-caret-up" aria-hidden="true"></span>
      <template v-else>+{{ hidden }}</template>
    </button>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  tags: { type: Array, required: true },
  limit: { type: Number, default: 2 },
  testPrefix: { type: String, default: 'resource' },
  card: { type: Boolean, default: false }
})
defineEmits(['select'])
const { t } = useI18n()
const expanded = ref(false)
const more = ref(null)
const items = computed(() => [...new Set(props.tags.map(tag => String(tag).trim()).filter(Boolean))])
const hidden = computed(() => Math.max(0, items.value.length - props.limit))
const moreLabel = computed(() => expanded.value
  ? t('serviceCenter.filters.hideTags')
  : t('serviceCenter.filters.showTags', { count: hidden.value }))

function collapse(event) {
  if (!expanded.value) return
  event.stopPropagation()
  expanded.value = false
  more.value?.focus({ preventScroll: true })
}
</script>

<style scoped>
.resource-tags {
  display: flex;
  gap: var(--space-0-5);
  min-width: 0;
  align-items: center;
  max-width: 45%;
}

.resource-tags--expanded,
.resource-tags--card {
  max-width: 100%;
  flex-wrap: wrap;
}

.resource-tags button {
  display: block;
  min-width: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  padding: 0 var(--space-0-5);
  color: var(--color-text-tertiary);
  font: var(--font-medium) 0.6875rem/1.125rem var(--font-sans);
  cursor: pointer;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.resource-tags .resource-tags__more {
  flex-shrink: 0;
  font-weight: var(--font-semibold);
  min-width: 1.375rem;
}

.resource-tags--expanded button,
.resource-tags--card button {
  max-width: 100%;
  padding: 0 var(--space-1-5);
  font-size: var(--text-xs);
  line-height: 1.5rem;
  white-space: normal;
  overflow-wrap: break-word;
  word-break: normal;
}

.resource-tags button:hover,
.resource-tags button:focus-visible {
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.resource-tags__more > span { vertical-align: middle; }

@container svc-list (max-width: 38rem) {
  .resource-tags { max-width: none; }
  .resource-tags button {
    font-size: var(--text-xs);
    min-height: 2rem;
    padding: 0 var(--space-1-5);
  }
}
</style>
