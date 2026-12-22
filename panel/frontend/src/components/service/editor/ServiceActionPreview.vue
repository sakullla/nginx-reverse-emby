<template>
  <BaseModal :model-value="open" :title="title" show-footer @update:model-value="close(null)">
    <div v-if="loading" role="status">{{ en ? 'Checking impact…' : '正在校验影响范围…' }}</div>
    <BaseCallout v-if="error" tone="warning" role="alert">{{ error }}</BaseCallout>
    <section v-for="{ service, preview } in rows" :key="service.id">
      <h4>{{ service.name }} · #{{ service.id }}</h4>
      <ServiceImpact :impact="preview.impact" compare />
    </section>
    <template #footer>
      <BaseButton variant="secondary" @click="close(null)">{{ t('common.cancel') }}</BaseButton>
      <BaseButton variant="primary" :disabled="loading || !!error" data-testid="apply-service-action" @click="confirm">{{ title }}</BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from '../../../i18n'
import { previewService } from '../../../api'
import { BaseButton, BaseCallout, BaseModal } from '../../base'
import ServiceImpact from './ServiceImpact.vue'
import { protectionError } from './serviceChanges'

const { t, isEnglish: en } = useI18n()
const open = ref(false)
const error = ref('')
const title = ref('')
const loading = ref(false)
const rows = ref([])
let resolve
let request
let batch

function confirm() {
  if (loading.value || error.value || !rows.value.length) return
  close(batch
    ? Object.fromEntries(rows.value.map(({ service, preview }) => [service.id, preview.plan_token]))
    : rows.value[0].preview.plan_token)
}

function close(token) {
  request?.abort()
  open.value = false
  resolve?.(token)
  resolve = null
}

async function inspect(all, action, signal) {
  try {
    for (const service of all) {
      const preview = await previewService({}, { id: service.id, version: service.version, action, signal })
      if (signal.aborted) return
      if (!preview?.valid || !preview.plan_token) throw preview || new Error()
      rows.value.push({ service, preview })
    }
  } catch (err) {
    if (!signal.aborted) error.value = protectionError(err, en.value)
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

function review(target, action) {
  batch = Array.isArray(target)
  const all = batch ? target : [target]
  if (!all.some(item => item.version)) return Promise.resolve('')
  close(null)
  const labels = {
    enable: ['启用服务', 'Enable service'], disable: ['停用服务', 'Disable service'],
    retry: ['重新下发', 'Retry deployment'], 'cutover/complete': ['完成切换', 'Complete cutover'],
    'cutover/cancel': ['取消切换', 'Cancel cutover']
  }
  title.value = labels[action][en.value ? 1 : 0]
  open.value = true
  loading.value = true
  rows.value = []
  error.value = ''
  request = new AbortController()
  inspect(all, action, request.signal)
  return new Promise(done => { resolve = done })
}

onBeforeUnmount(() => close(null))
defineExpose({ review })
</script>
