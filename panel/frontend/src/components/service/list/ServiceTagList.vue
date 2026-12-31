<template>
  <ResourceTags
    :tags="serviceDisplayTags(service).all"
    :limit="card ? 2 : 1"
    :card="card"
    :test-prefix="card ? 'service-card' : 'service-row'"
    @select="$emit('select', $event)"
  />
</template>

<script setup>
import ResourceTags from '../../common/ResourceTags.vue'
import { serviceDisplayTags } from './servicePresenter'

defineProps({
  service: { type: Object, required: true },
  card: { type: Boolean, default: false }
})
defineEmits(['select'])
</script>
