<template>
  <svg class="brand-mark" viewBox="0 0 32 32" fill="none" aria-hidden="true">
    <!-- Two connected endpoints trace the N. -->
    <path d="M6.5 23.5v-14a2 2 0 0 1 3.55-1.25l11.9 15.5a2 2 0 0 0 3.55-1.25v-14" stroke="currentColor" stroke-width="4" stroke-linejoin="round" />
    <circle cx="6.5" cy="23.5" r="3.4" fill="currentColor" />
    <circle cx="25.5" cy="8.5" r="3.4" fill="currentColor" />
  </svg>
</template>

<script setup>
// `fallback` was used by the retired per-theme marks; accepted for compatibility.
defineProps({
  fallback: { type: String, default: '' }
})
</script>

<style scoped>
.brand-mark {
  display: block;
  width: 84%;
  height: 84%;
  margin: auto;
}
</style>
