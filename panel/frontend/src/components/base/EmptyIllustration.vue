<template>
  <span
    class="empty-illustration"
    :class="[`empty-illustration--${size}`]"
    :data-illustration="resolvedName"
    :role="title ? 'img' : undefined"
    :aria-label="title || undefined"
    :aria-hidden="title ? undefined : 'true'"
  >
    <svg
      class="empty-illustration__svg"
      viewBox="0 0 160 120"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      focusable="false"
      aria-hidden="true"
    >
      <!-- soft floor shadow shared by every scene -->
      <ellipse class="ei-muted" cx="80" cy="106" rx="50" ry="5" />

      <g v-if="resolvedName === 'services'">
        <rect class="ei-surface" x="26" y="22" width="108" height="72" rx="12" />
        <path class="ei-line-soft" d="M26 38h108" />
        <circle class="ei-muted-solid" cx="38" cy="30" r="2.5" />
        <circle class="ei-muted-solid" cx="46" cy="30" r="2.5" />
        <circle class="ei-muted-solid" cx="54" cy="30" r="2.5" />
        <circle class="ei-accent-soft" cx="62" cy="64" r="16" />
        <circle class="ei-stroke-accent" cx="62" cy="64" r="10" />
        <path class="ei-stroke-accent" d="M52 64h20M62 54c4 4 4 16 0 20M62 54c-4 4-4 16 0 20" />
        <rect class="ei-muted-solid" x="86" y="54" width="34" height="6" rx="3" />
        <rect class="ei-muted-solid" x="86" y="66" width="24" height="6" rx="3" />
        <circle class="ei-accent" cx="128" cy="22" r="11" />
        <path class="ei-stroke-on-accent" d="M123.5 22h9M128 17.5v9" />
      </g>

      <g v-else-if="resolvedName === 'nodes'">
        <path class="ei-line-dash" d="M52 52 80 34M108 52 80 34M52 52h56" />
        <rect class="ei-surface" x="64" y="18" width="32" height="30" rx="9" />
        <rect class="ei-surface" x="28" y="46" width="44" height="40" rx="10" />
        <rect class="ei-surface" x="88" y="46" width="44" height="40" rx="10" />
        <rect class="ei-accent-soft" x="70" y="26" width="20" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="70" y="35" width="13" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="36" y="56" width="28" height="6" rx="3" />
        <rect class="ei-muted-solid" x="36" y="68" width="20" height="6" rx="3" />
        <rect class="ei-muted-solid" x="96" y="56" width="28" height="6" rx="3" />
        <rect class="ei-muted-solid" x="96" y="68" width="20" height="6" rx="3" />
        <circle class="ei-accent" cx="64" cy="80" r="3" />
        <circle class="ei-secondary" cx="124" cy="80" r="3" />
      </g>

      <g v-else-if="resolvedName === 'certs'">
        <rect class="ei-surface" x="30" y="24" width="84" height="64" rx="12" />
        <rect class="ei-muted-solid" x="42" y="38" width="44" height="6" rx="3" />
        <rect class="ei-muted-solid" x="42" y="50" width="32" height="6" rx="3" />
        <rect class="ei-muted-solid" x="42" y="62" width="38" height="6" rx="3" />
        <path class="ei-accent-soft" d="M112 40 130 46v14c0 12-8 20-18 24-10-4-18-12-18-24V46l18-6Z" />
        <path class="ei-accent" d="M112 46 124 50v10c0 8-5 13-12 16-7-3-12-8-12-16V50l12-4Z" />
        <path class="ei-stroke-on-accent" d="m106.5 60 4 4 7-8" />
      </g>

      <g v-else-if="resolvedName === 'logs'">
        <rect class="ei-surface" x="44" y="16" width="72" height="84" rx="12" />
        <rect class="ei-accent-soft" x="54" y="28" width="30" height="6" rx="3" />
        <rect class="ei-muted-solid" x="54" y="42" width="52" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="54" y="53" width="44" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="54" y="64" width="50" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="54" y="75" width="36" height="5" rx="2.5" />
        <circle class="ei-secondary" cx="116" cy="78" r="13" />
        <path class="ei-stroke-on-accent" d="M116 71v7l5 3" />
      </g>

      <g v-else-if="resolvedName === 'search'">
        <rect class="ei-surface" x="24" y="26" width="80" height="18" rx="9" />
        <rect class="ei-surface" x="24" y="50" width="80" height="18" rx="9" />
        <rect class="ei-surface" x="24" y="74" width="80" height="18" rx="9" />
        <rect class="ei-muted-solid" x="34" y="32.5" width="40" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="34" y="56.5" width="30" height="5" rx="2.5" />
        <rect class="ei-muted-solid" x="34" y="80.5" width="36" height="5" rx="2.5" />
        <circle class="ei-accent-soft" cx="112" cy="52" r="22" />
        <circle class="ei-stroke-accent-bold" cx="112" cy="52" r="14" />
        <path class="ei-stroke-accent-bold" d="m122 62 12 12" />
      </g>

      <g v-else-if="resolvedName === 'plugins'">
        <rect class="ei-surface" x="30" y="30" width="44" height="44" rx="11" />
        <rect class="ei-accent-soft" x="82" y="30" width="44" height="44" rx="11" />
        <rect class="ei-surface" x="56" y="58" width="44" height="40" rx="11" />
        <circle class="ei-accent" cx="104" cy="52" r="8" />
        <circle class="ei-muted-solid" cx="52" cy="52" r="8" />
        <path class="ei-stroke-accent" d="M70 78h16M78 70v16" />
        <circle class="ei-secondary" cx="128" cy="26" r="5" />
      </g>

      <g v-else>
        <rect class="ei-muted-solid" x="44" y="22" width="72" height="20" rx="10" />
        <rect class="ei-surface" x="34" y="34" width="92" height="58" rx="12" />
        <rect class="ei-accent-soft" x="46" y="48" width="22" height="22" rx="7" />
        <rect class="ei-muted-solid" x="76" y="50" width="38" height="6" rx="3" />
        <rect class="ei-muted-solid" x="76" y="62" width="26" height="6" rx="3" />
        <circle class="ei-accent" cx="57" cy="59" r="4" />
      </g>
    </svg>
  </span>
</template>

<script setup>
import { computed } from 'vue'

// Small token-coloured scenes for empty states. Every fill and stroke comes
// from the --illus-* tokens, so the drawing follows the theme and accent.
const ILLUSTRATIONS = Object.freeze(['services', 'nodes', 'certs', 'logs', 'search', 'plugins', 'generic'])

const props = defineProps({
  name: { type: String, default: 'generic' },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md', 'lg'].includes(value),
  },
  // Accessible name. Omit for decorative use next to a visible title.
  title: { type: String, default: '' },
})

const resolvedName = computed(() => (ILLUSTRATIONS.includes(props.name) ? props.name : 'generic'))
</script>

<style scoped>
.empty-illustration {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 9rem;
  aspect-ratio: 4 / 3;
  border-radius: var(--radius-3xl);
  background: var(--illus-plate);
  flex-shrink: 0;
}

.empty-illustration--sm { width: 6rem; border-radius: var(--radius-2xl); }
.empty-illustration--lg { width: 12rem; }

.empty-illustration__svg {
  width: 88%;
  height: auto;
  overflow: visible;
}

.ei-surface {
  fill: var(--illus-surface);
  stroke: var(--illus-line);
  stroke-width: 1.5;
}

.ei-muted { fill: var(--illus-muted); }
.ei-muted-solid { fill: var(--illus-muted); }
.ei-accent { fill: var(--illus-accent); }
.ei-accent-soft { fill: var(--illus-accent-soft); }
.ei-secondary { fill: var(--illus-secondary); }

.ei-line-soft {
  stroke: var(--illus-line);
  stroke-width: 1.5;
}

.ei-line-dash {
  stroke: var(--illus-line);
  stroke-width: 1.5;
  stroke-dasharray: 4 4;
}

.ei-stroke-accent,
.ei-stroke-accent-bold,
.ei-stroke-on-accent {
  fill: none;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.ei-stroke-accent { stroke: var(--illus-accent); stroke-width: 2; }
.ei-stroke-accent-bold { stroke: var(--illus-accent); stroke-width: 4; }
.ei-stroke-on-accent { stroke: var(--illus-surface); stroke-width: 2.25; }
</style>
