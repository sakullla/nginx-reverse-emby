<template>
  <svg class="brand-mark" viewBox="0 0 32 32" fill="none" aria-hidden="true">
    <!-- Routing glyph: one entry fanning out to upstream nodes. It sits on a
         flat accent fill (--color-brand-bg); no gradient, no per-accent mark. -->
    <g class="brand-mark__route">
      <path
        d="M7 16h6.5c2.2 0 3.3-1 4.4-3l1.2-2.2c1-1.8 2.1-2.8 4.4-2.8H25M13.5 16c2.2 0 3.3 1 4.4 3l1.2 2.2c1 1.8 2.1 2.8 4.4 2.8H25M13.5 16H25"
        stroke="currentColor"
        stroke-width="2.6"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
      <circle cx="7" cy="16" r="2.6" fill="currentColor" />
    </g>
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
