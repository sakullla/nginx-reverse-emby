<template>
  <div
    ref="viewportRef"
    class="virtual-list"
    :style="{ height: `${viewportHeight}px` }"
    @scroll.passive="onScroll"
  >
    <div class="virtual-list__spacer" role="presentation" :style="{ height: `${totalHeight}px` }">
      <div class="virtual-list__window" role="presentation" :style="{ transform: `translateY(${start * itemHeight}px)` }">
        <template v-for="(item, offset) in visibleItems" :key="keyOf(item, start + offset)">
          <slot :item="item" :index="start + offset" />
        </template>
      </div>
    </div>
  </div>
</template>

<script setup>
// Fixed-row-height virtual scroller: only the rows inside the viewport plus
// `overscan` rows on each side are rendered, so thousands of items keep a
// bounded DOM. The viewport height comes from props (not layout), which keeps
// the window math deterministic in tests and on first paint.
import { computed, nextTick, ref, watch } from 'vue'

const props = defineProps({
  items: { type: Array, default: () => [] },
  itemHeight: { type: Number, default: 40 },
  // Maximum viewport height in px; shorter lists shrink to their content.
  height: { type: Number, default: 320 },
  overscan: { type: Number, default: 6 },
  // Index kept in view (keyboard navigation); -1 for none.
  activeIndex: { type: Number, default: -1 },
  // Emit reach-end when the bottom edge is within this many rows of the end.
  endThreshold: { type: Number, default: 5 },
  itemKey: { type: [String, Function], default: '' }
})

const emit = defineEmits(['reach-end', 'scroll'])

const viewportRef = ref(null)
const scrollTop = ref(0)

const totalHeight = computed(() => props.items.length * props.itemHeight)
const viewportHeight = computed(() => Math.max(0, Math.min(totalHeight.value, props.height)))
const visibleCount = computed(() => Math.ceil(Math.max(props.height, props.itemHeight) / props.itemHeight))

const start = computed(() => {
  const first = Math.floor(scrollTop.value / props.itemHeight)
  return Math.max(0, Math.min(first, props.items.length) - props.overscan)
})
const end = computed(() => {
  const first = Math.floor(scrollTop.value / props.itemHeight)
  return Math.min(props.items.length, first + visibleCount.value + props.overscan)
})
const visibleItems = computed(() => props.items.slice(start.value, end.value))

function keyOf(item, index) {
  if (typeof props.itemKey === 'function') return props.itemKey(item, index)
  if (props.itemKey && item && typeof item === 'object' && item[props.itemKey] !== undefined) return item[props.itemKey]
  return index
}

// The enclosing popover may shrink when a soft keyboard opens.
function visibleHeight() {
  return viewportRef.value?.clientHeight || viewportHeight.value
}

function maxScrollTop() {
  return Math.max(0, totalHeight.value - visibleHeight())
}

function checkEnd() {
  if (!props.items.length) return
  const bottom = scrollTop.value + visibleHeight()
  if (bottom >= totalHeight.value - props.endThreshold * props.itemHeight) emit('reach-end')
}

function applyScrollTop(value) {
  const next = Math.max(0, Math.min(Math.round(value), maxScrollTop()))
  scrollTop.value = next
  if (viewportRef.value && viewportRef.value.scrollTop !== next) viewportRef.value.scrollTop = next
  checkEnd()
}

function onScroll(event) {
  scrollTop.value = Math.max(0, Number(event.target?.scrollTop) || 0)
  emit('scroll', scrollTop.value)
  checkEnd()
}

/** Scroll the minimum distance that brings row `index` fully into view. */
function scrollToIndex(index) {
  if (!Number.isInteger(index) || index < 0 || index >= props.items.length) return
  const top = index * props.itemHeight
  const bottom = top + props.itemHeight
  if (top < scrollTop.value) applyScrollTop(top)
  else if (bottom > scrollTop.value + visibleHeight()) applyScrollTop(bottom - visibleHeight())
}

function scrollToTop() {
  applyScrollTop(0)
}

watch(() => props.activeIndex, (index) => {
  if (index >= 0) scrollToIndex(index)
})

// A shrinking list (new search) must not leave the window past its end; a
// list too short to scroll still asks for the next page.
watch(() => [props.items.length, props.height], () => {
  if (scrollTop.value > maxScrollTop()) applyScrollTop(maxScrollTop())
  nextTick(checkEnd)
}, { immediate: true })

defineExpose({ scrollToIndex, scrollToTop, range: () => ({ start: start.value, end: end.value }) })
</script>

<style scoped>
.virtual-list {
  position: relative;
  overflow-y: auto;
  overscroll-behavior: contain;
  -webkit-overflow-scrolling: touch;
}

.virtual-list__spacer {
  position: relative;
  width: 100%;
}

.virtual-list__window {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  will-change: transform;
}
</style>
