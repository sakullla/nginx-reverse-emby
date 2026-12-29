<template>
  <svg class="route-map" viewBox="0 0 600 340" fill="none" aria-hidden="true">
    <g class="route-map__lines">
      <path v-for="line in lines" :key="line" :d="line" pathLength="100" />
    </g>
    <g class="route-map__flow">
      <path v-for="(line, index) in lines" :key="line" :d="line" pathLength="100" :style="{ animationDelay: `${(index % 3) * -1.3 - (index > 2 ? 0 : 0.55)}s` }" />
    </g>

    <g v-for="entry in entries" :key="entry.host" :transform="`translate(0 ${entry.y})`">
      <rect class="route-map__box" x="0.5" y="0.5" width="186" height="44" rx="10" />
      <text class="route-map__host" x="16" y="27">{{ entry.host }}</text>
    </g>

    <g transform="translate(264 134)">
      <rect class="route-map__hub" width="72" height="72" rx="18" />
      <g class="route-map__mark" transform="translate(8 8) scale(1.75)">
        <path d="M7 16h6.5c2.2 0 3.3-1 4.4-3l1.2-2.2c1-1.8 2.1-2.8 4.4-2.8H25M13.5 16c2.2 0 3.3 1 4.4 3l1.2 2.2c1 1.8 2.1 2.8 4.4 2.8H25M13.5 16H25" />
        <circle cx="7" cy="16" r="2.6" />
      </g>
    </g>

    <g v-for="target in targets" :key="target.name" :transform="`translate(413 ${target.y})`">
      <rect class="route-map__box" x="0.5" y="0.5" width="186" height="56" rx="10" />
      <text class="route-map__name" x="16" y="24">{{ target.name }}</text>
      <text class="route-map__address" x="16" y="43">{{ target.address }}</text>
    </g>
  </svg>
</template>

<script setup>
// What the panel does, as one picture: public addresses enter one node and
// fan out to the applications behind it. Same glyph as the brand mark.
const entries = [
  { host: 'media.example.com', y: 28 },
  { host: 'photos.example.com', y: 148 },
  { host: 'game.example.com:25565', y: 268 }
]
const targets = [
  { name: 'Emby', address: '192.168.1.20:8096', y: 22 },
  { name: 'Immich', address: '192.168.1.21:2283', y: 142 },
  { name: 'Minecraft', address: '192.168.1.30:25565', y: 262 }
]
const lines = [
  'M187 50 C 232 50 226 160 264 160',
  'M187 170 L 264 170',
  'M187 290 C 232 290 226 180 264 180',
  'M336 160 C 374 160 368 50 413 50',
  'M336 170 L 413 170',
  'M336 180 C 374 180 368 290 413 290'
]
</script>

<style scoped>
.route-map {
  display: block;
  width: 100%;
  height: auto;
  overflow: visible;
}

.route-map__lines path {
  stroke: var(--color-border-strong);
  stroke-width: 1.5;
}

.route-map__flow path {
  stroke: var(--color-primary);
  stroke-width: 2.5;
  stroke-linecap: round;
  stroke-dasharray: 14 86;
  stroke-dashoffset: 14;
  animation: route-map-flow 3.9s linear infinite;
}

@keyframes route-map-flow {
  0% { stroke-dashoffset: 14; }
  45%, 100% { stroke-dashoffset: -100; }
}

.route-map__box {
  fill: var(--color-bg-surface);
  stroke: var(--color-border-default);
}

.route-map__hub { fill: var(--color-brand-bg); }
.route-map__mark path {
  stroke: var(--color-brand-ink);
  stroke-width: 2.6;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.route-map__mark circle { fill: var(--color-brand-ink); }

.route-map__host,
.route-map__address {
  fill: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 12px;
}

.route-map__name {
  fill: var(--color-text-primary);
  font-family: var(--font-sans);
  font-size: 14px;
  font-weight: 600;
}

.route-map__address { fill: var(--color-text-tertiary); }

@media (prefers-reduced-motion: reduce) {
  .route-map__flow { display: none; }
}
</style>
