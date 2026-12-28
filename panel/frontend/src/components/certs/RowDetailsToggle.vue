<template>
  <button
    type="button"
    class="row-details-toggle"
    :class="{ 'row-details-toggle--open': open }"
    :aria-expanded="open ? 'true' : 'false'"
    :aria-controls="controls"
    :aria-label="`${label} · ${name}`"
    :title="label"
    data-testid="row-details-toggle"
    @click.stop="$emit('toggle')"
  >
    <span class="i-ph-caret-down" aria-hidden="true"></span>
  </button>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

// Opens the technical details below a list row. It sits right after the row
// title and shows on hover, on keyboard focus, while open and on touch.
const props = defineProps({
  open: { type: Boolean, default: false },
  controls: { type: String, required: true },
  name: { type: String, default: '' }
})
defineEmits(['toggle'])
const { t } = useI18n()
const label = computed(() => t(props.open ? 'infra.common.hideReferences' : 'infra.certs.details'))
</script>

<style scoped>
.row-details-toggle {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  margin-block: -0.25rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  cursor: pointer;
}

.row-details-toggle:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }
.row-details-toggle:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.row-details-toggle--open span { transform: rotate(180deg); }

@media (hover: hover) {
  .resource-row:not(:hover, :focus-within) .row-details-toggle:not(.row-details-toggle--open) { opacity: 0; }
}
</style>
