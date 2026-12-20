<template>
  <BaseButton
    v-if="id"
    variant="ghost"
    size="sm"
    class="service-return"
    data-testid="service-return"
    :to="{ name: 'service-detail', params: { id } }"
  >
    <span class="i-ph-arrow-left" aria-hidden="true"></span>
    {{ t('routes.serviceDetail') }} #{{ id }}
  </BaseButton>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'

const route = useRoute()
const { t } = useI18n()
const id = computed(() => {
  const value = route?.query?.service_id
  return typeof value === 'string' && /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)) ? value : ''
})
</script>

<style scoped>
.service-return {
  justify-self: start;
  align-self: flex-start;
}
</style>
