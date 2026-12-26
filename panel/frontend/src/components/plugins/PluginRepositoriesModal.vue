<script setup>
import { computed, ref, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import PluginRepositoriesBrowser from './PluginRepositoriesBrowser.vue'
import RepositorySourceActions from './RepositorySourceActions.vue'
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
    fit-content-on-mobile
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
      <RepositorySourceActions
        v-if="inspecting"
        in-modal
        :source="selectedSource"
        :refreshing="browserState.refreshingSelected"
        :disabled="browserState.refreshingAll"
        @close="browserRef?.closeInspect()"
        @refresh="browserRef?.refreshSelected()"
        @edit="browserRef?.openEdit()"
        @delete="browserRef?.openDeleteConfirm()"
      />
      <template v-else>
        <BaseButton variant="ghost" size="sm" @click="close">{{ t('plugins.common.close') }}</BaseButton>
        <BaseButton variant="primary" data-test="repositories-modal-add" @click="browserRef?.openCreate()">{{ t('plugins.repositories.addSource') }}</BaseButton>
      </template>
    </template>
  </BaseModal>
</template>

<style scoped>
.plugin-repositories-modal {
  min-width: 0;
}
</style>
