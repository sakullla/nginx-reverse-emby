<template>
  <div class="sensitive-input" :class="{ 'sensitive-input--toggle': sensitive }">
    <BaseInput
      v-bind="$attrs"
      :model-value="modelValue"
      :input-type="sensitive && !visible ? 'password' : 'text'"
      :autocomplete="sensitive ? 'new-password' : 'off'"
      @update:model-value="emit('update:modelValue', $event)"
    />
    <button
      v-if="sensitive"
      type="button"
      class="sensitive-input__toggle"
      :aria-label="toggleLabel"
      :title="toggleLabel"
      :aria-pressed="visible"
      @click="visible = !visible"
    >
      <span :class="visible ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
    </button>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import BaseInput from '../base/BaseInput.vue'

defineOptions({ inheritAttrs: false })

const props = defineProps({
  modelValue: { type: String, default: '' },
  field: { type: String, required: true },
  sensitive: { type: Boolean, default: true }
})
const emit = defineEmits(['update:modelValue'])
const { t } = useI18n()
const visible = ref(false)
const toggleLabel = computed(() => t(visible.value ? 'ui.maskInput' : 'ui.revealInput', { field: props.field }))

watch(() => [props.field, props.sensitive], () => { visible.value = false })
</script>

<style scoped>
.sensitive-input { position: relative; min-width: 0; }
.sensitive-input--toggle :deep(input) { padding-inline-end: 2.75rem; }
.sensitive-input__toggle {
  position: absolute;
  inset-block: 1px;
  inset-inline-end: 1px;
  width: 2.5rem;
  display: grid;
  place-items: center;
  border: 0;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 1.125rem;
  cursor: pointer;
  border-radius: var(--radius-control);
}
.sensitive-input__toggle:hover, .sensitive-input__toggle[aria-pressed="true"] {
  color: var(--color-primary);
  background: var(--color-bg-hover);
}
.sensitive-input__toggle:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: -2px; }
</style>
