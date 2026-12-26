<template>
  <RouterLink
    class="list-back-link"
    :to="destination"
    :aria-label="label"
    :title="label"
    @click.capture="returnToList"
  >
    <span class="i-ph-arrow-left" aria-hidden="true" />
  </RouterLink>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'

const props = defineProps({
  to: { type: String, required: true },
  label: { type: String, required: true },
})
const router = useRouter()

// Reuse the previous list entry, including its filters and scroll position.
// A direct link or navigation from a different page falls back to the list.
const destination = computed(() => {
  const previous = window.history.state?.back
  return typeof previous === 'string' && previous.split(/[?#]/, 1)[0] === props.to ? previous : props.to
})

function returnToList(event) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0) return
  if (window.history.state?.back !== destination.value) return
  event.preventDefault()
  router.back()
}
</script>

<style scoped>
.list-back-link {
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  width: 2.25rem;
  height: 2.25rem;
  margin-left: calc(-1 * var(--space-2));
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  font-size: 1.1875rem;
  text-decoration: none;
}

.list-back-link:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

@media (pointer: coarse) {
  .list-back-link { width: 2.5rem; height: 2.5rem; }
}
</style>
