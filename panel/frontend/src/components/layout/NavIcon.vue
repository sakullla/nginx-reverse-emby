<template>
  <span class="nav-icon-glyph" :class="iconClass" aria-hidden="true"></span>
</template>

<script setup>
import { computed } from 'vue'

// Phosphor icons for the navigation config (navigation.js). Class names are
// spelled out here so UnoCSS picks them up from this file.
const ICONS = {
  overview: 'i-ph-squares-four',
  services: 'i-ph-stack',
  create: 'i-ph-plus-circle',
  guide: 'i-ph-book-open-text',
  media: 'i-ph-film-strip',
  game: 'i-ph-game-controller',
  attention: 'i-ph-warning-circle',
  nodes: 'i-ph-hard-drives',
  certificates: 'i-ph-shield-check',
  logs: 'i-ph-file-text',
  notifications: 'i-ph-bell',
  alertRule: 'i-ph-bell-ringing',
  theme: 'i-ph-moon',
  language: 'i-ph-translate',
  plugins: 'i-ph-puzzle-piece',
  pluginPage: 'i-ph-arrow-up-right',
  pluginApps: 'i-ph-app-window',
  arrowUpRight: 'i-ph-arrow-up-right',
  chevronRight: 'i-ph-caret-right',
  relay: 'i-ph-arrows-left-right',
  egress: 'i-ph-globe',
  pki: 'i-ph-key',
  marketplace: 'i-ph-storefront',
  settings: 'i-ph-gear-six',
  advanced: 'i-ph-sliders-horizontal',
  more: 'i-ph-dots-three-outline'
}

const FILLED = {
  overview: 'i-ph-squares-four-fill',
  services: 'i-ph-stack-fill',
  nodes: 'i-ph-hard-drives-fill',
  more: 'i-ph-dots-three-outline-fill',
  certificates: 'i-ph-shield-check-fill',
  relay: 'i-ph-arrows-left-right-bold',
  notifications: 'i-ph-bell-fill',
  logs: 'i-ph-file-text-fill',
  plugins: 'i-ph-puzzle-piece-fill',
  settings: 'i-ph-gear-six-fill'
}

const props = defineProps({
  name: { type: String, required: true },
  filled: { type: Boolean, default: false }
})

const iconClass = computed(() => (props.filled && FILLED[props.name]) || ICONS[props.name] || ICONS.overview)
</script>

<style scoped>
.nav-icon-glyph {
  flex-shrink: 0;
  width: 1.125rem;
  height: 1.125rem;
}
</style>
