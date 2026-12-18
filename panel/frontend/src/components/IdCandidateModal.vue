<template>
  <BaseModal
    :model-value="visible"
    :title="t('infra.idCandidate.title', { id })"
    :subtitle="t('infra.idCandidate.subtitle')"
    size="md"
    show-footer
    @update:model-value="$emit('update:visible', $event)"
  >
    <ul class="candidate-list">
      <li v-for="(candidate, index) in candidates" :key="index">
        <button
          type="button"
          class="candidate-item"
          data-testid="id-candidate"
          @click="handleSelect(candidate)"
        >
          <span class="candidate-item__icon i-ph-hard-drives" aria-hidden="true"></span>
          <span class="candidate-item__main">
            <span class="candidate-item__value">{{ candidate.record?.name || candidate.record?.domain || `#${id}` }}</span>
            <span class="candidate-item__meta">{{ t('infra.idCandidate.nodeLabel') }} {{ candidate.agentId }} · {{ typeLabel(candidate.type) }}</span>
          </span>
          <span class="candidate-item__go i-ph-caret-right" aria-hidden="true"></span>
        </button>
      </li>
    </ul>

    <template #footer>
      <BaseButton variant="secondary" @click="$emit('update:visible', false)">{{ t('infra.common.cancel') }}</BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import BaseButton from './base/BaseButton.vue'
import BaseModal from './base/BaseModal.vue'
import { useI18n } from '../i18n'

defineProps({
  visible: { type: Boolean, default: false },
  id: { type: String, default: '' },
  candidates: { type: Array, default: () => [] }
})

const emit = defineEmits(['update:visible', 'select'])
const { t } = useI18n()

function typeLabel(type) {
  const key = `infra.idCandidate.types.${type}`
  const translated = t(key)
  return translated === key ? type : translated
}

function handleSelect(candidate) {
  emit('select', candidate)
  emit('update:visible', false)
}
</script>

<style scoped>
.candidate-list {
  display: grid;
  gap: var(--space-1);
  margin: 0;
  padding: 0;
  list-style: none;
}

.candidate-item {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  width: 100%;
  padding: var(--space-2-5) var(--space-3);
  border: 0;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default);
}

.candidate-item:hover {
  background: var(--color-primary-50);
}

.candidate-item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.candidate-item__icon {
  flex-shrink: 0;
  width: 1.125rem;
  height: 1.125rem;
  color: var(--color-primary);
}

.candidate-item__main {
  display: grid;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.candidate-item__value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.candidate-item__meta {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.candidate-item__go {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
}
</style>
