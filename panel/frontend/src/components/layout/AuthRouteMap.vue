<template>
  <div class="route-board" aria-hidden="true">
    <div class="route-board__head">
      <span>EDGE INGRESS</span>
      <span>UPSTREAM</span>
    </div>

    <div class="route-board__rows">
      <div v-for="(item, index) in routes" :key="item.host" class="route-board__row">
        <span class="route-board__host">{{ item.host }}</span>

        <svg class="route-board__arrow" viewBox="0 0 48 12" fill="none">
          <line class="route-board__track" x1="1" y1="6" x2="41" y2="6" />
          <line
            class="route-board__pulse"
            x1="1"
            y1="6"
            x2="41"
            y2="6"
            pathLength="100"
            :style="{ animationDelay: `${index * -0.9}s` }"
          />
          <polyline class="route-board__head-mark" points="37,2.5 42.5,6 37,9.5" />
        </svg>

        <span class="route-board__target">
          <span class="route-board__dot"></span>
          <span class="route-board__service">{{ item.service }}</span>
          <span v-if="item.port" class="route-board__port">{{ item.port }}</span>
        </span>
      </div>
    </div>
  </div>
</template>

<script setup>
// Compact live route showcase rendered in the AuthShell brand stage.
const routes = [
  { host: 'media.example.com', service: 'Emby', port: ':8096' },
  { host: 'photos.example.com', service: 'Immich', port: ':2283' },
  { host: 'game.example.com:25565', service: 'Minecraft', port: '' }
]
</script>

<style scoped>
.route-board {
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.route-board__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-bottom: var(--space-2);
  margin-bottom: var(--space-2);
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-muted);
  font-size: 0.625rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.08em;
}

.route-board__rows {
  display: grid;
  gap: var(--space-2-5);
}

.route-board__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 3rem auto;
  align-items: center;
  gap: var(--space-2-5);
  font-size: var(--text-xs);
  line-height: 1.4;
}

.route-board__host {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.route-board__arrow {
  display: block;
  width: 3rem;
  height: 0.75rem;
  flex-shrink: 0;
}

.route-board__track {
  stroke: var(--color-border-strong);
  stroke-width: 1.25;
  stroke-linecap: round;
}

.route-board__pulse {
  stroke: var(--color-primary);
  stroke-width: 1.75;
  stroke-linecap: round;
  stroke-dasharray: 24 76;
  stroke-dashoffset: 24;
  animation: route-board-flow 2.8s linear infinite;
}

.route-board__head-mark {
  stroke: var(--color-primary);
  stroke-width: 1.4;
  stroke-linecap: round;
  stroke-linejoin: round;
}

@keyframes route-board-flow {
  0% { stroke-dashoffset: 24; }
  60%, 100% { stroke-dashoffset: -100; }
}

.route-board__target {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-1-5);
  white-space: nowrap;
}

.route-board__dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-success-solid);
  flex-shrink: 0;
}

.route-board__service {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.route-board__port {
  color: var(--color-text-muted);
}

@media (prefers-reduced-motion: reduce) {
  .route-board__pulse {
    animation: none;
    stroke-dasharray: none;
    stroke-dashoffset: 0;
    opacity: 0.65;
  }
}
</style>
