<template>
  <FilterToolbar
    class="infra-toolbar"
    :search="search"
    :search-placeholder="searchPlaceholder"
    :search-label="searchPlaceholder"
    :segments="segments"
    :segment="segment"
    :segment-label="segmentLabel"
    :chips="chips"
    @update:search="$emit('update:search', $event)"
    @update:segment="$emit('update:segment', $event)"
    @remove-chip="removeChip"
    @clear-all="clearFields"
  >
    <template v-if="fields.length" #filters>
      <InfraFilterFields :fields="fields" :values="values" @update="$emit('update:filter', $event)" />
    </template>
    <template #actions>
      <AgentSearchSelect
        v-if="showAgentSelect"
        class="infra-toolbar__agent"
        :model-value="agentId"
        :agents="agents"
        @update:model-value="$emit('update:agentId', $event)"
      />
      <ViewToggle v-if="showViewToggle" :view="view" @update:view="$emit('update:view', $event)" />
      <slot name="actions" />
    </template>
  </FilterToolbar>
</template>

<script setup>
import { computed } from 'vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import AgentSearchSelect from '../common/AgentSearchSelect.vue'
import ViewToggle from '../common/ViewToggle.vue'
import InfraFilterFields from './InfraFilterFields.vue'
import { buildFilterChips, filterBaseline, filterPunctuation } from './infraFilters.js'
import { useI18n } from '../../i18n'

// List toolbar shared by the certificate and Relay listener pages: search,
// node scope and view switch stay visible; the remaining conditions live in
// the Filters panel and show up as removable chips.
const props = defineProps({
  search: { type: String, default: '' },
  searchPlaceholder: { type: String, default: '' },
  segments: { type: Array, default: () => [] },
  segment: { type: [String, Number], default: '' },
  segmentLabel: { type: String, default: '' },
  fields: { type: Array, default: () => [] },
  values: { type: Object, default: () => ({}) },
  showAgentSelect: { type: Boolean, default: true },
  agentId: { type: String, default: '' },
  agents: { type: Array, default: () => [] },
  showViewToggle: { type: Boolean, default: false },
  view: { type: String, default: 'list' },
})

const emit = defineEmits(['update:search', 'update:segment', 'update:filter', 'update:agentId', 'update:view', 'clear-filters'])
const { locale, t } = useI18n()

const chips = computed(() => buildFilterChips(props.fields, props.values, filterPunctuation(locale.value)))

function removeChip(key) {
  const field = props.fields.find((item) => item.key === key)
  if (!field) return
  emit('update:filter', { key, value: filterBaseline(field) })
}

// The owner resets every panel field at once (one URL update).
function clearFields() {
  emit('clear-filters', chips.value.map((chip) => chip.key))
}
</script>

<style scoped>
.infra-toolbar {
  margin-bottom: var(--space-4);
}

.infra-toolbar__agent {
  width: 13rem;
  min-width: 0;
}

.infra-toolbar__agent :deep(.agent-search-select__trigger) {
  min-height: var(--control-height-md);
  border-width: 1px;
  border-radius: var(--radius-control);
  box-shadow: var(--shadow-xs);
}

@media (max-width: 640px) {
  .infra-toolbar :deep(.filter-toolbar__tools) {
    flex: 1 1 100%;
    margin-left: 0;
  }

  .infra-toolbar__agent {
    flex: 1 1 auto;
    width: auto;
  }
}
</style>
