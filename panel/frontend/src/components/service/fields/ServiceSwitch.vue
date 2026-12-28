<template>
  <BaseSwitch :hint="description" />
</template>

<script setup>
// BaseSwitch for the service form: the explanation shows under the switch
// only while it has focus. Everything else passes through to BaseSwitch.
import { BaseSwitch } from '../../base'

defineProps({
  description: { type: String, default: '' }
})
</script>
