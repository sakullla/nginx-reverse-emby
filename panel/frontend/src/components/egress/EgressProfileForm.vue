<template>
  <form ref="formEl" class="egress-form resource-form" novalidate @submit.prevent="handleSubmit">
    <div class="resource-form__body" :inert="isLoading">
      <div class="form-group">
        <label :for="uid + '-name'" class="form-label form-label--required">{{ t('infra.egressForm.nameLabel') }}</label>
        <input
          :id="uid + '-name'"
          v-model="form.name"
          name="name"
          class="input"
          :class="{ 'input--error': errors.name }"
          :placeholder="t('infra.egressForm.namePlaceholder')"
          :aria-invalid="Boolean(errors.name)"
          :aria-describedby="errors.name ? uid + '-name-error' : undefined"
          required
          autocomplete="off"
          @input="errors.name = ''"
        >
        <FieldError v-if="errors.name" :id="uid + '-name-error'">{{ t('infra.egressForm.' + errors.name) }}</FieldError>
      </div>

      <div class="form-group">
        <span class="form-label">{{ t('infra.egressForm.typeLabel') }}</span>
        <BaseSegmented
          v-model="form.type"
          :aria-label="t('infra.egressForm.typeLabel')"
          :options="profileTypeOptions"
          block
          @change="errors.proxy = ''"
        />
        <p class="field-hint">{{ t('infra.egressForm.connection.' + form.type) }}</p>
      </div>

      <EgressProxyField
        v-if="usesProxy"
        :key="form.type"
        v-model="form.proxies[form.type]"
        :type="form.type"
        :original="form.type === initialData?.type ? initialData.proxy_url : ''"
        :error="errors.proxy"
        @update:model-value="errors.proxy = ''"
      />
      <p v-else-if="initialData?.proxy_url" class="egress-form__warning">
        <span class="i-ph-warning" aria-hidden="true"></span>
        {{ t('infra.egressForm.directHint') }}
      </p>

      <div class="form-group">
        <label :for="uid + '-description'" class="form-label">{{ t('infra.egressForm.descriptionLabel') }}</label>
        <textarea
          :id="uid + '-description'"
          v-model="form.description"
          name="description"
          rows="2"
          class="input egress-form__description"
          :placeholder="t('infra.egressForm.descriptionPlaceholder')"
        ></textarea>
      </div>
      <BaseSwitch v-model="form.enabled" :label="t('infra.egressForm.enabledLabel')" />
    </div>

    <div class="resource-form__footer">
      <FieldError v-if="submitError" class="resource-form__submit-error">{{ submitError }}</FieldError>
      <BaseButton variant="secondary" :disabled="isLoading" @click="emit('cancel')">
        {{ t('infra.common.cancel') }}
      </BaseButton>
      <BaseButton type="submit" class="resource-form__submit" :loading="isLoading">
        {{ initialData ? t('infra.common.save') : t('infra.common.create') }}
      </BaseButton>
    </div>
    <ResourceImpactDialog
      v-if="reviewOpen"
      show
      kind="egress"
      :items="[initialData]"
      :require-unused="disabling"
      :message="t(disabling ? 'infra.impact.disable' : 'infra.impact.egressReplace')"
      :confirm-text="t(disabling ? 'infra.impact.confirmDisable' : 'infra.impact.confirmReplace')"
      @cancel="reviewOpen = false"
      @confirm="handleSubmit(true)"
    >
      <strong v-if="!disabling">{{ t('infra.impact.after') }} · {{ parseProxyAddress(proxyUrl)?.address || t('infra.egress.noProxy') }}</strong>
    </ResourceImpactDialog>
  </form>
</template>

<script setup>
import { computed, reactive, ref, useId, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import BaseSegmented from '../base/BaseSegmented.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import FieldError from '../base/FieldError.vue'
import { focusInvalidField } from '../common/focusInvalidField'
import { useDirtySnapshot } from '../../composables/useUnsavedGuard'
import { useI18n } from '../../i18n'
import EgressProxyField from './EgressProxyField.vue'
import { parseProxyAddress, proxyAddressError } from './proxyAddress'
import ResourceImpactDialog from '../certs/ResourceImpactDialog.vue'

const props = defineProps({
  initialData: { type: Object, default: null },
  isLoading: { type: Boolean, default: false },
  submitError: { type: String, default: '' }
})

const emit = defineEmits(['submit', 'cancel', 'dirty-change', 'clear-error'])
const { t } = useI18n()
const uid = useId()
const formEl = ref(null)
const profileTypeOptions = computed(() => [
  { value: 'direct', label: t('infra.egressForm.typeDirect') },
  { value: 'socks', label: t('infra.egressForm.typeSocks') },
  { value: 'http', label: t('infra.egressForm.typeHttp') }
])

function createFormState(data) {
  const type = data?.type === 'socks5' ? 'socks' : data?.type || 'direct'
  return {
    name: data?.name || '',
    type,
    proxies: {
      socks: type === 'socks' ? data.proxy_url || '' : '',
      http: type === 'http' ? data.proxy_url || '' : ''
    },
    enabled: data?.enabled !== false,
    description: data?.description || ''
  }
}

const form = ref(createFormState(props.initialData))
const reviewOpen = ref(false)
const disabling = computed(() => props.initialData?.enabled !== false && !form.value.enabled)
const errors = reactive({ name: '', proxy: '' })
const usesProxy = computed(() => form.value.type !== 'direct')
const proxyUrl = computed(() => (form.value.proxies[form.value.type] || '').trim())
const { isDirty, markClean } = useDirtySnapshot(form)
watch(isDirty, dirty => emit('dirty-change', dirty), { immediate: true })
watch(form, () => {
  if (props.submitError) emit('clear-error')
}, { deep: true })

watch(() => props.initialData, data => {
  reviewOpen.value = false
  form.value = createFormState(data)
  markClean()
  errors.name = ''
  errors.proxy = ''
})

async function handleSubmit(reviewed = false) {
  if (props.isLoading || (reviewed === true && !reviewOpen.value)) return
  const { name, type, enabled, description } = form.value
  errors.name = name.trim() ? '' : 'nameRequired'
  errors.proxy = usesProxy.value ? proxyAddressError(type, proxyUrl.value, props.initialData?.proxy_url) : ''
  if (errors.name || errors.proxy) {
    const invalid = await focusInvalidField(formEl.value)
    if (errors.proxy === 'proxyPasswordRequired' && !errors.name && invalid?.name === 'proxy_url') {
      const start = invalid.value.indexOf(':xxxxx@')
      if (start >= 0) invalid.setSelectionRange(start + 1, start + 6)
    }
    return
  }
  if (props.initialData && reviewed !== true) {
    const original = createFormState(props.initialData)
    if (disabling.value || type !== original.type || proxyUrl.value !== (original.proxies[type] || '').trim()) {
      reviewOpen.value = true
      return
    }
  }
  reviewOpen.value = false
  emit('submit', {
    name: name.trim(),
    type,
    proxy_url: usesProxy.value ? proxyUrl.value : '',
    enabled,
    description: description.trim()
  })
}
</script>

<style scoped src="../common/resource-form.css"></style>
<style scoped>
.egress-form__warning {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  margin: 0;
  padding: var(--space-2-5);
  color: var(--color-warning-text);
  background: var(--color-warning-subtle);
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}
.egress-form__warning > span { font-size: 1.125rem; flex-shrink: 0; }
.egress-form__description {
  resize: vertical;
  line-height: 1.55;
}

.egress-form :deep(.base-segmented__item) {
  padding-inline: var(--space-1-5);
  flex-basis: auto;
}
</style>
