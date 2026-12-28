<template>
  <FilterToolbar
    class="infra-toolbar"
    compact
    :search="search"
    :search-placeholder="searchPlaceholder"
    :search-label="searchPlaceholder"
    :chips="chips"
    @update:search="$emit('update:search', $event)"
    @remove-chip="removeChip"
    @clear-all="$emit('clear-filters', chips.map((chip) => chip.key))"
  >
    <template v-if="fields.length" #filters>
      <InfraFilterFields :fields="fields" :values="values" @update="$emit('update:filter', $event)" @open="$emit('filters-open')" />
    </template>
    <template #more>
      <ListMoreMenu
        :can-bulk="canBulk"
        :bulk-mode="bulkMode"
        :bulk-disabled="busy"
        :view="showViewToggle ? view : ''"
        :items="moreItems"
        @toggle-bulk="$emit('toggle-bulk')"
        @update:view="$emit('update:view', $event)"
        @select="$emit('select-more', $event)"
      />
    </template>
  </FilterToolbar>
</template>

<script setup>
import { computed } from 'vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import InfraFilterFields from './InfraFilterFields.vue'
import { buildFilterChips, filterBaseline, filterPunctuation } from './infraFilters.js'
import { useI18n } from '../../i18n'

// List toolbar shared by the certificate and Relay listener pages: search,
// Filters and More. Every condition, including the node scope, lives in the
// Filters panel and shows up as a removable chip; bulk selection and the
// list/card layout are in the More menu.
const props = defineProps({
  search: { type: String, default: '' },
  searchPlaceholder: { type: String, default: '' },
  fields: { type: Array, default: () => [] },
  values: { type: Object, default: () => ({}) },
  canBulk: { type: Boolean, default: false },
  bulkMode: { type: Boolean, default: false },
  busy: { type: Boolean, default: false },
  showViewToggle: { type: Boolean, default: false },
  view: { type: String, default: 'list' },
  moreItems: { type: Array, default: () => [] },
})

// clear-filters carries the active keys; the owner resets them in one URL update.
const emit = defineEmits(['update:search', 'update:filter', 'update:view', 'toggle-bulk', 'clear-filters', 'filters-open', 'select-more'])
const { locale } = useI18n()

const chips = computed(() => buildFilterChips(props.fields, props.values, filterPunctuation(locale.value)))

function removeChip(key) {
  const field = props.fields.find((item) => item.key === key)
  if (field) emit('update:filter', { key, value: filterBaseline(field) })
}
</script>

<style scoped>
.infra-toolbar {
  margin-bottom: var(--space-4);
}
</style>
