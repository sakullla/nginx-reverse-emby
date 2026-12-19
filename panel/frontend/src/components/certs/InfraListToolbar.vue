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
      <InfraFilterFields :fields="fields" :values="values" @update="$emit('update:filter', $event)" @open="$emit('filters-open')" />
    </template>
    <template #actions>
      <NodePicker
        v-if="showAgentSelect"
        class="infra-toolbar__agent"
        :kind="pickerKind"
        :model-value="pickerValue"
        :placeholder="t('infra.common.allNodes')"
        :aria-label="t('infra.common.nodeScopeLabel')"
        data-testid="infra-toolbar-node"
        @update:model-value="onNodeChange"
      />
      <ViewToggle v-if="showViewToggle" :view="view" @update:view="$emit('update:view', $event)" />
      <slot name="actions" />
    </template>
  </FilterToolbar>
</template>

<script setup>
import { computed } from 'vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import NodePicker from '../pickers/NodePicker.vue'
import ViewToggle from '../common/ViewToggle.vue'
import InfraFilterFields from './InfraFilterFields.vue'
import { buildFilterChips, filterBaseline, filterPunctuation } from './infraFilters.js'
import { useI18n } from '../../i18n'
import { ALL_AGENTS_FILTER, isAllAgentsFilter, normalizeAgentFilter } from '../../utils/agentFilter.js'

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
  // Concrete node id, or the all-nodes sentinel / empty for every node.
  agentId: { type: String, default: '' },
  // Recent picks of the node scope are kept per list (nre_picker_recent_<kind>).
  pickerKind: { type: String, default: 'node' },
  showViewToggle: { type: Boolean, default: false },
  view: { type: String, default: 'list' },
})

const emit = defineEmits(['update:search', 'update:segment', 'update:filter', 'update:agentId', 'update:view', 'clear-filters', 'filters-open'])
const { locale, t } = useI18n()

// The node scope is a NodePicker (GET /agents/options, searchable and
// virtualized); clearing it means every node.
const pickerValue = computed(() => {
  const value = normalizeAgentFilter(props.agentId)
  return value && !isAllAgentsFilter(value) ? value : ''
})

function onNodeChange(value) {
  const next = normalizeAgentFilter(value)
  emit('update:agentId', next || ALL_AGENTS_FILTER)
}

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
