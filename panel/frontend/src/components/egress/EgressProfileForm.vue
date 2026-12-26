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
      </div>

      <div v-if="usesProxy" class="form-group">
        <label :for="uid + '-proxy'" class="form-label form-label--required">{{ t('infra.egressForm.proxyUrlLabel') }}</label>
        <input
          :id="uid + '-proxy'"
          v-model="form.proxies[form.type]"
          name="proxy_url"
          class="input input--mono"
          :class="{ 'input--error': errors.proxy }"
          :placeholder="form.type === 'http' ? 'http://127.0.0.1:8080' : 'socks5://127.0.0.1:1080'"
          :aria-invalid="Boolean(errors.proxy)"
          :aria-describedby="errors.proxy || isRedacted ? uid + '-proxy-hint' : undefined"
          required
          inputmode="url"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          @input="errors.proxy = ''"
        >
        <FieldError v-if="errors.proxy" :id="uid + '-proxy-hint'">{{ t('infra.egressForm.' + errors.proxy) }}</FieldError>
        <p v-else-if="isRedacted" :id="uid + '-proxy-hint'" class="field-hint">{{ t('infra.egressForm.proxyPasswordHint') }}</p>
      </div>
      <p v-else-if="initialData?.proxy_url" class="field-hint">{{ t('infra.egressForm.directHint') }}</p>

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
import { parseProxyAddress, proxyAddressError } from './proxyAddress'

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
  const type = data?.type || 'direct'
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
const errors = reactive({ name: '', proxy: '' })
const usesProxy = computed(() => form.value.type !== 'direct')
const proxyUrl = computed(() => (form.value.proxies[form.value.type] || '').trim())
const isRedacted = computed(() => parseProxyAddress(proxyUrl.value)?.redacted)
const { isDirty, markClean } = useDirtySnapshot(form)
watch(isDirty, dirty => emit('dirty-change', dirty), { immediate: true })
watch(form, () => {
  if (props.submitError) emit('clear-error')
}, { deep: true })

watch(() => props.initialData, data => {
  form.value = createFormState(data)
  markClean()
  errors.name = ''
  errors.proxy = ''
})

async function handleSubmit() {
  if (props.isLoading) return
  const { name, type, enabled, description } = form.value
  errors.name = name.trim() ? '' : 'nameRequired'
  errors.proxy = usesProxy.value ? proxyAddressError(type, proxyUrl.value, props.initialData?.proxy_url) : ''
  if (errors.name || errors.proxy) {
    const invalid = await focusInvalidField(formEl.value)
    if (errors.proxy === 'proxyPasswordRequired' && !errors.name && invalid) {
      const start = invalid.value.indexOf(':xxxxx@')
      if (start >= 0) invalid.setSelectionRange(start + 1, start + 6)
    }
    return
  }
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
.egress-form__description {
  resize: vertical;
  line-height: 1.55;
}

.egress-form :deep(.base-segmented__item) {
  padding-inline: var(--space-1-5);
  flex-basis: auto;
}
</style>
