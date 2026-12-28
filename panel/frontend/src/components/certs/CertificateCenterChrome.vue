<template>
  <PageHeader class="cert-center" :title="title" compact inline-actions>
    <template #actions>
      <slot name="actions" />
      <BaseActionMenu :items="menuItems" data-testid="cert-center-menu" @select="onSelect" />
    </template>
  </PageHeader>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

// Header of the two certificate pages. The menu holds the page's occasional
// actions (`items`, emitted by id through `select`) and the way to the other
// certificate page.
const props = defineProps({
  domain: {
    type: String,
    required: true,
    validator: value => ['public', 'internal'].includes(value)
  },
  title: { type: String, required: true },
  items: { type: Array, default: () => [] }
})
const emit = defineEmits(['select'])

const { t } = useI18n()
const router = useRouter()
const other = computed(() => (props.domain === 'public'
  ? { path: '/pki', label: t('infra.certCenter.internalTab') }
  : { path: '/certs', label: t('infra.certCenter.publicTab') }))
const menuItems = computed(() => [...props.items, { id: 'other-certificates', label: other.value.label }])

function onSelect(item) {
  if (item.id === 'other-certificates') router.push(other.value.path)
  else emit('select', item.id)
}
</script>
