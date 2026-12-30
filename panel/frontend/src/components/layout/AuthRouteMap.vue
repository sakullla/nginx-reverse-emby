<template>
  <div class="route-board" aria-hidden="true">
    <div class="route-board__hosts">
      <span v-for="route in routes" :key="route.host">{{ route.host }}</span>
    </div>
    <div class="route-board__routes">
      <svg viewBox="0 0 120 156" preserveAspectRatio="none" fill="none">
        <g v-for="(route, index) in routes" :key="route.host">
          <path class="route-board__line" :d="route.path" />
          <path
            class="route-board__signal"
            :d="route.path"
            pathLength="100"
            :style="{ animationDelay: (index * -1.1) + 's' }"
          />
          <circle cx="4" :cy="route.y" r="3" />
          <path :d="'M110 ' + (route.y - 4) + 'l5 4-5 4'" class="route-board__arrow" />
        </g>
      </svg>
      <span class="route-board__hub"><BrandMark /></span>
    </div>
    <div class="route-board__targets">
      <div v-for="route in routes" :key="route.host" class="route-board__target">
        <span class="route-board__icon" :class="route.icon"></span>
        <span>{{ route.service }}</span>
        <span class="route-board__port">{{ route.port }}</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import BrandMark from '../base/BrandMark.vue'

// These examples illustrate the mapping without revealing any account data.
const routes = [
  { host: 'media.example.com', service: 'Emby', port: ':8096', icon: 'i-ph-play-circle-duotone', y: 24, path: 'M4 24H16C40 24 22 78 60 78S80 24 104 24H115' },
  { host: 'photos.example.com', service: 'Immich', port: ':2283', icon: 'i-ph-images-square-duotone', y: 78, path: 'M4 78H115' },
  { host: 'play.example.com', service: 'Game', port: ':25565', icon: 'i-ph-game-controller-duotone', y: 132, path: 'M4 132H16C40 132 22 78 60 78S80 132 104 132H115' }
]
</script>

<style scoped>
.route-board {
  --path-ink: color-mix(in srgb, var(--color-button-bg) 35%, white);
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr) max-content;
  align-items: center;
  gap: var(--space-2);
  font-family: var(--font-mono);
  font-size: clamp(0.6875rem, 2.85cqi, 0.8125rem);
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
  white-space: nowrap;
}

.route-board__hosts,
.route-board__targets {
  display: grid;
  grid-template-rows: repeat(3, 3rem);
  align-items: center;
  gap: 0.375rem;
}

.route-board__hosts { color: #dde6ff; }

.route-board__routes {
  position: relative;
  min-width: 0;
  display: grid;
  place-items: center;
}

.route-board__routes > svg {
  width: 100%;
  height: 9.75rem;
  display: block;
}

.route-board__routes circle {
  fill: var(--path-ink);
}

.route-board__line,
.route-board__signal,
.route-board__arrow {
  stroke: var(--path-ink);
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-linejoin: round;
  vector-effect: non-scaling-stroke;
}

.route-board__line { opacity: 0.4; }

.route-board__signal {
  stroke-dasharray: 12 88;
  stroke-dashoffset: 12;
  stroke-width: 2;
  animation: route-flow 3.3s linear infinite;
}

@keyframes route-flow {
  78%, 100% { stroke-dashoffset: -100; }
}

.route-board__hub {
  position: absolute;
  display: grid;
  place-items: center;
  width: clamp(2.375rem, 12cqi, 3.125rem);
  aspect-ratio: 1;
  padding: 0.125rem;
  border-radius: 32%;
  background: white;
  box-shadow: 0 0 0 6px rgb(255 255 255 / 0.10), 0 0 40px 4px var(--color-button-bg);
  color: var(--color-button-bg);
}

.route-board__hub .brand-mark { height: 84%; }

.route-board__target {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  height: 2.375rem;
  padding: 0 var(--space-2-5);
  border: 1px solid rgb(210 226 255 / 0.2);
  border-radius: var(--radius-control);
  background: rgb(197 211 252 / 0.085);
  box-shadow: 0 2px 6px rgb(0 0 0 / 0.08);
  font-family: var(--font-sans);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.route-board__port {
  color: #b7c6e4;
  font-family: var(--font-mono);
  font-size: 0.6875rem;
}

.route-board__icon {
  width: 1.125rem;
  height: 1.125rem;
  margin-inline-end: var(--space-0-5);
  color: #a8c7ff;
}

.route-board__target:nth-child(2) .route-board__icon { color: #72e3cb; }
.route-board__target:nth-child(3) .route-board__icon { color: #d3b4ff; }

@container (max-width: 375px) {
  .route-board__target { padding-inline: var(--space-2); }
  .route-board__icon { display: none; }
}

@media (prefers-reduced-motion: reduce) {
  .route-board__signal { animation: none; stroke-dasharray: none; opacity: 0.5; }
}
</style>
