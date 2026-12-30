<template>
  <span class="route-line" :data-state="hop.state" :title="hop.label" data-testid="service-route-line">
    <span class="visually-hidden">{{ hop.label }}</span>
  </span>
</template>

<script setup>
// Short line between two stages of a list route. Same reading as the diagram:
// solid green only when confirmed, red dashes for a fault, grey dashes otherwise.
defineProps({ hop: { type: Object, required: true } })
</script>

<style scoped>
.route-line {
  flex: none;
  align-self: center;
  width: var(--route-line-width, 1.125rem);
  border-block-start: 2px dashed var(--color-neutral-mark);
}
.route-line[data-state="ok"] { border-block-start: 2px solid var(--color-success-mark); }
.route-line[data-state="failed"] { border-block-start-color: var(--color-danger-mark); }
</style>
