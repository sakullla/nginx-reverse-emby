<template>
  <dl class="base-kv" :class="[`base-kv--cols-${columns}`, { 'base-kv--dense': dense }]">
    <div v-for="item in items" :key="item.key" class="base-kv__item" :data-key="item.key">
      <dt class="base-kv__label">{{ item.label }}</dt>
      <dd class="base-kv__value" :class="{ 'base-kv__value--mono': item.mono }">
        <slot :name="`value-${item.key}`" :item="item" :value="item.value">
          <CopyField
            v-if="item.copy && hasValue(item.value)"
            :value="item.value"
            :label="item.label"
            :mono="item.mono !== false"
            inline
          />
          <template v-else>{{ hasValue(item.value) ? item.value : placeholder }}</template>
        </slot>
      </dd>
    </div>
  </dl>
</template>

<script setup>
import CopyField from './CopyField.vue'

defineProps({
  items: {
    type: Array,
    required: true,
    validator: (list) => Array.isArray(list) && list.every((item) => item && item.key !== undefined && typeof item.label === 'string'),
  },
  columns: {
    type: Number,
    default: 2,
    validator: (value) => [1, 2, 3].includes(value),
  },
  dense: { type: Boolean, default: false },
  placeholder: { type: String, default: '—' },
})

function hasValue(value) {
  return value !== null && value !== undefined && value !== ''
}
</script>

<style scoped>
.base-kv {
  display: grid;
  gap: var(--space-3) var(--space-6);
  margin: 0;
}

.base-kv--cols-1 { grid-template-columns: minmax(0, 1fr); }
.base-kv--cols-2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.base-kv--cols-3 { grid-template-columns: repeat(3, minmax(0, 1fr)); }

.base-kv--dense {
  gap: var(--space-2) var(--space-4);
}

.base-kv__item {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.base-kv__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.base-kv__value {
  margin: 0;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.base-kv__value--mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

@media (max-width: 720px) {
  .base-kv--cols-2,
  .base-kv--cols-3 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
