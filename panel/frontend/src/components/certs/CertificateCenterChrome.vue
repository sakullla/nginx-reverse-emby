<template>
  <PageHeader class="cert-center" :title="title" compact inline-actions>
    <template #actions>
      <BaseButton
        variant="ghost"
        size="sm"
        :to="other.path"
        class="cert-center__switch"
        data-testid="cert-center-switch"
      >
        <span>{{ other.label }}</span>
        <span class="i-ph-arrow-right" aria-hidden="true"></span>
      </BaseButton>
      <slot name="actions" />
    </template>
  </PageHeader>
</template>

<script setup>
import { computed } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

// Header shared by the public certificates and internal PKI pages.
// Keeps a single lightweight switch link to the sibling page without
// introducing a second "More" menu above the list toolbar.
const props = defineProps({
  domain: {
    type: String,
    required: true,
    validator: value => ['public', 'internal'].includes(value)
  },
  title: { type: String, required: true }
})

const { t } = useI18n()
const other = computed(() => (props.domain === 'public'
  ? { path: '/pki', label: t('infra.certCenter.internalTab') }
  : { path: '/certs', label: t('infra.certCenter.publicTab') }))
</script>

<style scoped>
.cert-center__switch {
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.cert-center__switch:hover {
  color: var(--color-text-primary);
}
</style>
