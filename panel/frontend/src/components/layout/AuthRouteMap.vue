<template>
  <svg class="route-map" viewBox="0 0 600 340" fill="none" aria-hidden="true">
    <defs>
      <linearGradient :id="hubGradId" x1="0%" y1="0%" x2="100%" y2="100%">
        <stop offset="0%" class="route-map__stop-start" />
        <stop offset="100%" class="route-map__stop-end" />
      </linearGradient>
      <linearGradient :id="flowGradId" gradientUnits="userSpaceOnUse" x1="187" y1="0" x2="413" y2="0">
        <stop offset="0%" class="route-map__flow-start" />
        <stop offset="50%" class="route-map__flow-mid" />
        <stop offset="100%" class="route-map__flow-end" />
      </linearGradient>
      <filter :id="hubGlowId" x="-30%" y="-30%" width="160%" height="160%">
        <feGaussianBlur stdDeviation="5" result="blur" />
        <feMerge>
          <feMergeNode in="blur" />
          <feMergeNode in="SourceGraphic" />
        </feMerge>
      </filter>
      <filter :id="flowGlowId" filterUnits="userSpaceOnUse" x="160" y="0" width="280" height="340">
        <feGaussianBlur stdDeviation="4" result="blur" />
        <feMerge>
          <feMergeNode in="blur" />
          <feMergeNode in="SourceGraphic" />
        </feMerge>
      </filter>
    </defs>

    <g class="route-map__lines">
      <path v-for="line in lines" :key="line" :d="line" pathLength="100" />
    </g>
    <g class="route-map__flow-glow" :filter="`url(#${flowGlowId})`">
      <path
        v-for="(line, index) in lines"
        :key="`glow-${line}`"
        :d="line"
        :stroke="`url(#${flowGradId})`"
        pathLength="100"
        :style="{ animationDelay: `${(index % 3) * -1.3 - (index > 2 ? 0 : 0.55)}s` }"
      />
    </g>
    <g class="route-map__flow">
      <path
        v-for="(line, index) in lines"
        :key="`flow-${line}`"
        :d="line"
        :stroke="`url(#${flowGradId})`"
        pathLength="100"
        :style="{ animationDelay: `${(index % 3) * -1.3 - (index > 2 ? 0 : 0.55)}s` }"
      />
    </g>

    <g v-for="entry in entries" :key="entry.host" :transform="`translate(0 ${entry.y})`">
      <rect class="route-map__box" x="0.5" y="0.5" width="186" height="46" rx="11" />
      <circle class="route-map__proto-dot" :class="`route-map__proto-dot--${entry.tone}`" cx="16" cy="23.5" r="4" />
      <text class="route-map__host" x="27" y="27.5">{{ entry.host }}</text>
    </g>

    <g transform="translate(262 132)">
      <rect class="route-map__halo" x="-8" y="-8" width="92" height="92" rx="26" />
      <rect class="route-map__hub" :fill="`url(#${hubGradId})`" :filter="`url(#${hubGlowId})`" width="76" height="76" rx="20" />
      <rect class="route-map__hub-rim" x="1" y="1" width="74" height="74" rx="19" />
      <g class="route-map__mark" transform="translate(10 10) scale(1.75)">
        <path d="M7 16h6.5c2.2 0 3.3-1 4.4-3l1.2-2.2c1-1.8 2.1-2.8 4.4-2.8H25M13.5 16c2.2 0 3.3 1 4.4 3l1.2 2.2c1 1.8 2.1 2.8 4.4 2.8H25M13.5 16H25" />
        <circle cx="7" cy="16" r="2.6" />
      </g>
    </g>

    <g v-for="target in targets" :key="target.name" :transform="`translate(413 ${target.y})`">
      <rect class="route-map__box" x="0.5" y="0.5" width="186" height="58" rx="12" />
      <rect class="route-map__accent-bar" :class="`route-map__accent-bar--${target.tone}`" x="0.5" y="10" width="3.5" height="38" rx="2" />
      <circle class="route-map__live-dot" cx="170" cy="20" r="3.5" />
      <text class="route-map__name" x="16" y="25">{{ target.name }}</text>
      <text class="route-map__address" x="16" y="45">{{ target.address }}</text>
    </g>
  </svg>
</template>

<script setup>
import { useId } from 'vue'

// What the panel does, as one picture: public addresses enter one node and
// fan out to the applications behind it. Uses pure color-token SVG gradients
// so the hub and flowing beams adapt across all 4 theme presets × light/dark.
const uid = useId()
const hubGradId = `route-map-hub-${uid}`
const flowGradId = `route-map-flow-${uid}`
const hubGlowId = `route-map-hub-glow-${uid}`
const flowGlowId = `route-map-flow-glow-${uid}`

const entries = [
  { host: 'media.example.com', y: 27, tone: 'https' },
  { host: 'photos.example.com', y: 147, tone: 'https' },
  { host: 'game.example.com:25565', y: 267, tone: 'tcp' }
]
const targets = [
  { name: 'Emby', address: '192.168.1.20:8096', y: 21, tone: 'c1' },
  { name: 'Immich', address: '192.168.1.21:2283', y: 141, tone: 'c2' },
  { name: 'Minecraft', address: '192.168.1.30:25565', y: 261, tone: 'c4' }
]
const lines = [
  'M187 50 C 232 50 226 160 262 160',
  'M187 170 L 262 170',
  'M187 290 C 232 290 226 180 262 180',
  'M338 160 C 374 160 368 50 413 50',
  'M338 170 L 413 170',
  'M338 180 C 374 180 368 290 413 290'
]
</script>

<style scoped>
.route-map {
  display: block;
  width: 100%;
  height: auto;
  overflow: visible;
}

.route-map__stop-start { stop-color: var(--color-button-bg); }
.route-map__stop-end { stop-color: var(--color-chart-3); }
.route-map__flow-start { stop-color: var(--color-chart-2); }
.route-map__flow-mid { stop-color: var(--color-button-bg); }
.route-map__flow-end { stop-color: var(--color-chart-4); }

.route-map__lines path {
  stroke: var(--color-border-strong);
  stroke-width: 1.5;
  opacity: 0.72;
}

.route-map__flow-glow path {
  stroke-width: 4.5;
  stroke-linecap: round;
  stroke-dasharray: 16 84;
  stroke-dashoffset: 16;
  opacity: 0.34;
  animation: route-map-flow 3.8s linear infinite;
}

.route-map__flow path {
  stroke-width: 2.5;
  stroke-linecap: round;
  stroke-dasharray: 16 84;
  stroke-dashoffset: 16;
  animation: route-map-flow 3.8s linear infinite;
}

@keyframes route-map-flow {
  0% { stroke-dashoffset: 16; }
  48%, 100% { stroke-dashoffset: -100; }
}

.route-map__box {
  fill: var(--color-bg-surface);
  stroke: var(--color-border-default);
}

.route-map__proto-dot--https { fill: var(--color-success-solid); }
.route-map__proto-dot--tcp { fill: var(--color-chart-3); }

.route-map__accent-bar--c1 { fill: var(--color-chart-1); }
.route-map__accent-bar--c2 { fill: var(--color-chart-2); }
.route-map__accent-bar--c4 { fill: var(--color-chart-4); }

.route-map__live-dot {
  fill: var(--color-success-solid);
}

.route-map__halo {
  fill: var(--color-primary-subtle);
  stroke: var(--color-primary-200);
  stroke-width: 1;
}

.route-map__hub-rim {
  fill: none;
  stroke: rgba(255, 255, 255, 0.28);
  stroke-width: 1;
}

.route-map__mark path {
  stroke: var(--color-button-ink);
  stroke-width: 2.6;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.route-map__mark circle { fill: var(--color-button-ink); }

.route-map__host,
.route-map__address {
  fill: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 11.5px;
}

.route-map__name {
  fill: var(--color-text-primary);
  font-family: var(--font-sans);
  font-size: 14px;
  font-weight: 600;
}

.route-map__address { fill: var(--color-text-tertiary); }

@media (prefers-reduced-motion: reduce) {
  .route-map__flow,
  .route-map__flow-glow { display: none; }
}
</style>
