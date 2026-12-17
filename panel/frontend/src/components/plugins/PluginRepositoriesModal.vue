<script setup>
import { computed, ref, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import PluginRepositoriesBrowser from './PluginRepositoriesBrowser.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Boolean, required: true }
})
const emit = defineEmits(['update:modelValue', 'updated'])

const browserRef = ref(null)
const browserState = ref({
  inspectVisible: false,
  selectedSource: null,
  refreshingSelected: false,
  refreshingAll: false,
  hasSources: false
})

const selectedSource = computed(() => browserState.value.selectedSource)
const inspecting = computed(() => browserState.value.inspectVisible && Boolean(selectedSource.value))
const modalTitle = computed(() => (
  inspecting.value
    ? (selectedSource.value.name || selectedSource.value.id || t('plugins.repositories.fallbackSourceTitle'))
    : t('plugins.repositories.title')
))
const modalSubtitle = computed(() => (
  inspecting.value
    ? selectedSource.value.url
    : t('plugins.repositories.modalSubtitle')
))

watch(() => props.modelValue, (open) => {
  if (!open) {
    browserState.value = {
      inspectVisible: false,
      selectedSource: null,
      refreshingSelected: false,
      refreshingAll: false,
      hasSources: false
    }
  }
})

function isOfficial(source) {
  return source?.kind === 'official'
}

function onVisible(open) {
  emit('update:modelValue', open)
}

function close() {
  emit('update:modelValue', false)
}

function onStateChange(next) {
  browserState.value = next
}
</script>

<template>
  <BaseModal
    :model-value="modelValue"
    :title="modalTitle"
    :subtitle="modalSubtitle"
    size="lg"
    show-footer
    data-test="plugin-repositories-modal"
    @update:model-value="onVisible"
  >
    <div class="plugin-repositories-modal">
      <PluginRepositoriesBrowser
        ref="browserRef"
        mode="modal"
        :active="modelValue"
        @updated="emit('updated')"
        @state-change="onStateChange"
      />
    </div>
    <template #footer>
      <template v-if="inspecting">
        <BaseButton variant="ghost" size="sm" @click="browserRef?.closeInspect()">{{ t('plugins.common.back') }}</BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          :loading="browserState.refreshingSelected"
          :disabled="browserState.refreshingSelected || browserState.refreshingAll"
          @click="browserRef?.refreshSelected()"
        >
          {{ browserState.refreshingSelected ? t('plugins.common.refreshing') : t('plugins.repositories.refreshNow') }}
        </BaseButton>
        <BaseButton
          v-if="!isOfficial(selectedSource)"
          variant="ghost"
          size="sm"
          @click="browserRef?.openEdit()"
        >
          {{ t('plugins.common.edit') }}
        </BaseButton>
        <BaseButton
          v-if="!isOfficial(selectedSource)"
          variant="danger-soft"
          size="sm"
          @click="browserRef?.openDeleteConfirm()"
        >
          {{ t('plugins.repositories.deleteSource') }}
        </BaseButton>
      </template>
      <template v-else>
        <BaseButton variant="ghost" size="sm" @click="close">{{ t('plugins.common.close') }}</BaseButton>
        <BaseButton variant="primary" size="sm" @click="browserRef?.openCreate()">{{ t('plugins.repositories.addSource') }}</BaseButton>
      </template>
    </template>
  </BaseModal>
</template>

<style scoped>
.plugin-repositories-modal {
  min-width: 0;
}
</style>
