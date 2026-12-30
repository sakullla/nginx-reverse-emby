<script setup>
defineProps({
  schemes: { type: Array, required: true },
  accent: { type: String, required: true }
})
</script>

<template>
  <span class="theme-preview" aria-hidden="true">
    <svg
      v-for="scheme in schemes"
      :key="scheme"
      viewBox="0 0 204 110"
      preserveAspectRatio="none"
      :data-theme="scheme"
      :data-accent="accent"
    >
      <path d="M0 0H39V110H0Z" fill="var(--color-bg-sidebar)" />
      <path d="M39 0V110" stroke="var(--color-sidebar-border)" />
      <rect x="6" y="7" width="9" height="9" rx="3" fill="var(--color-button-bg)" />
      <path d="M8 13.5v-4l5 4v-4" stroke="var(--color-button-ink)" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" fill="none" />
      <path d="M19 11.5h12" stroke="var(--color-sidebar-strong)" stroke-width="3" stroke-linecap="round" />
      <rect x="4" y="23" width="31" height="11" rx="3" fill="var(--color-sidebar-active-bg)" />
      <path d="M9 28.5H24" stroke="var(--color-sidebar-active-text)" stroke-width="2.5" stroke-linecap="round" />
      <path d="M9 42h15M9 54h20M9 66h12M9 78h17" stroke="var(--color-sidebar-muted)" stroke-width="2.6" stroke-linecap="round" opacity=".7" />
      <rect x="48" y="10" width="29" height="5" rx="2" fill="var(--color-text-primary)" />
      <rect x="167" y="7" width="29" height="11" rx="3" fill="var(--color-button-bg)" />
      <g v-for="x in [47, 99, 151]" :key="x" :transform="'translate(' + x + ' 25)'">
        <rect width="45" height="24" rx="4" fill="var(--color-bg-surface)" stroke="var(--color-border-subtle)" />
        <rect x="6" y="6" width="22" height="3" rx="1.5" fill="var(--color-text-tertiary)" opacity=".6" />
        <rect x="6" y="13" width="14" height="5" rx="2" fill="var(--color-text-primary)" opacity=".8" />
        <circle cx="37" cy="8" r="2.5" fill="var(--color-chart-1)" />
      </g>
      <rect x="47" y="55" width="149" height="48" rx="4" fill="var(--color-bg-surface)" stroke="var(--color-border-subtle)" />
      <path d="M54 69H188M54 82H188M54 95H188" stroke="var(--color-border-subtle)" fill="none" />
      <path d="M54 88L69 76L84 82L101 66L116 79L131 71L145 76L163 62L178 69L189 65V95H54Z" fill="var(--color-chart-1)" opacity=".13" />
      <path d="M54 88L69 76L84 82L101 66L116 79L131 71L145 76L163 62L178 69L189 65" fill="none" stroke="var(--color-chart-1)" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
  </span>
</template>

<style scoped>
.theme-preview {
  position: relative;
  display: block;
  width: 100%;
  aspect-ratio: 1.85;
  min-height: 3rem;
  max-height: 8rem;
  overflow: hidden;
  border-radius: var(--radius-md);
}

.theme-preview svg { position: absolute; inset: 0; width: 100%; height: 100%; }
.theme-preview svg + svg { clip-path: inset(0 0 0 50%); }
</style>
