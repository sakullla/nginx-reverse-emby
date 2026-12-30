<template>
  <svg
    class="service-art"
    :class="'service-art--' + kind"
    xmlns="http://www.w3.org/2000/svg"
    aria-hidden="true"
    focusable="false"
    viewBox="0 0 192 120"
    stroke-linecap="round"
    stroke-linejoin="round"
    fill="none"
  >
    <ellipse cx="96" cy="103" rx="64" ry="6" fill="currentColor" opacity=".09" />
    <g stroke="currentColor" stroke-width="2.5" opacity=".46">
      <path d="M22 40h8m-4-4v8m137-14h10m-5-5v10M19 82h5m-2.5-2.5v5" />
      <circle cx="146" cy="13" r="2.5" />
      <circle cx="167" cy="78" r="3.5" />
    </g>

    <g v-if="kind === 'media'">
      <g transform="rotate(8 100 55)" fill="currentColor">
        <rect x="51" y="16" width="99" height="70" rx="8" opacity=".23" />
        <rect x="59" y="23" width="83" height="55" rx="4" opacity=".24" />
      </g>
      <g transform="rotate(-6 92 63)">
        <rect x="37" y="25" width="113" height="78" rx="10" fill="currentColor" opacity=".15" />
        <rect x="36" y="21" width="113" height="78" rx="10" class="service-art__paper" stroke="currentColor" stroke-width="2.5" />
        <rect x="42" y="27" width="101" height="54" rx="5" fill="currentColor" opacity=".18" />
        <circle cx="61" cy="42" r="7" fill="currentColor" opacity=".42" />
        <path d="m42 71 21-17 19 16 28-29 33 30v5a5 5 0 0 1-5 5H47a5 5 0 0 1-5-5z" fill="currentColor" opacity=".36" />
        <circle cx="92.5" cy="54" r="18" fill="currentColor" />
        <path d="M89 46v16l12-8z" class="service-art__paper" stroke="var(--art-paper)" stroke-width="2" />
        <path d="M46 90h93" stroke="currentColor" opacity=".23" stroke-width="3" />
        <path d="M46 90h39" stroke="currentColor" stroke-width="3" />
        <circle cx="85" cy="90" r="4" fill="currentColor" />
      </g>
    </g>

    <g v-else-if="kind === 'web'">
      <g transform="rotate(-5 96 60)">
        <rect x="40" y="20" width="113" height="80" rx="10" fill="currentColor" opacity=".18" />
        <rect x="36" y="15" width="113" height="80" rx="10" class="service-art__paper" stroke="currentColor" stroke-width="2.5" />
        <path d="M36 34v-9a10 10 0 0 1 10-10h93a10 10 0 0 1 10 10v9z" fill="currentColor" />
        <g class="service-art__paper">
          <circle cx="47" cy="25" r="2.4" />
          <circle cx="55" cy="25" r="2.4" />
          <circle cx="63" cy="25" r="2.4" />
        </g>
        <rect x="77" y="22" width="59" height="6" rx="3" class="service-art__paper" opacity=".4" />
        <rect x="46" y="43" width="40" height="42" rx="5" fill="currentColor" opacity=".13" />
        <g stroke="currentColor" stroke-width="2">
          <circle cx="66" cy="64" r="13" />
          <ellipse cx="66" cy="64" rx="6" ry="13" />
          <path d="M53 64h26" />
        </g>
        <path d="M97 48h32" stroke="currentColor" stroke-width="5" />
        <path d="M97 59h38m-38 8h22" stroke="currentColor" stroke-width="3.5" opacity=".32" />
        <rect x="95" y="76" width="22" height="8" rx="4" fill="currentColor" />
        <path d="m122 70 11 34 6-13 13 11 6-7-12-11 13-3z" fill="currentColor" stroke="var(--art-paper)" stroke-width="3" />
      </g>
    </g>

    <g v-else-if="kind === 'game'">
      <g transform="rotate(-8 96 59)">
        <path d="M96 38V25q0-11 12-11h12" stroke="currentColor" stroke-width="4" />
        <path d="M63 33c-12 0-19 11-22 22l-8 32c-4 17 13 23 24 11l16-17h46l16 17c11 12 28 6 24-11l-8-32c-3-11-10-22-22-22z" fill="currentColor" opacity=".23" />
        <path d="M63 28c-12 0-19 11-22 22l-8 32c-4 17 13 23 24 11l16-17h46l16 17c11 12 28 6 24-11l-8-32c-3-11-10-22-22-22z" class="service-art__paper" stroke="currentColor" stroke-width="3" />
        <path d="M53 54h21M63.5 43.5v21" stroke="currentColor" stroke-width="8" />
        <g fill="currentColor">
          <circle cx="127" cy="45" r="5" />
          <circle cx="137" cy="55" r="5" opacity=".6" />
          <circle cx="117" cy="55" r="5" opacity=".6" />
          <circle cx="127" cy="65" r="5" />
          <rect x="85" y="60" width="8" height="4" rx="2" opacity=".5" />
          <rect x="99" y="60" width="8" height="4" rx="2" opacity=".5" />
        </g>
      </g>
    </g>

    <g v-else-if="kind === 'proxy'">
      <g stroke="currentColor" stroke-width="3">
        <path d="M24 69h20l13-22h20m41 18h16l12-22h16" stroke-dasharray="5 6" />
        <circle cx="26" cy="69" r="7" class="service-art__paper" />
        <circle cx="164" cy="43" r="7" class="service-art__paper" />
      </g>
      <g transform="rotate(6 94 56)">
        <path d="M94 18q16 12 40 15v28q0 30-40 48-40-18-40-48V33q24-3 40-15z" fill="currentColor" opacity=".25" />
        <path d="M94 12q16 12 40 15v28q0 30-40 48-40-18-40-48V27q24-3 40-15z" class="service-art__paper" stroke="currentColor" stroke-width="3" />
        <path d="M94 21q15 10 32 12v22q0 25-32 40-32-15-32-40V33q17-2 32-12z" fill="currentColor" opacity=".18" />
        <path d="M81 52V46a13 13 0 0 1 26 0v6" stroke="currentColor" stroke-width="5" />
        <rect x="74" y="48" width="40" height="28" rx="7" fill="currentColor" />
        <circle cx="94" cy="60" r="4" class="service-art__paper" />
        <path d="M94 63v4" stroke="var(--art-paper)" stroke-width="4" />
      </g>
    </g>

    <g v-else>
      <g transform="rotate(5 118 50)">
        <rect x="86" y="19" width="66" height="62" rx="8" fill="currentColor" opacity=".26" />
        <g v-for="y in [15, 44]" :key="y" :transform="'translate(83 ' + y + ')'">
          <rect width="66" height="25" rx="6" class="service-art__paper" stroke="currentColor" stroke-width="2.5" />
          <circle cx="12" cy="12.5" r="4" fill="currentColor" />
          <path d="M39 12.5h4m7 0h5" stroke="currentColor" stroke-width="4" opacity=".55" />
        </g>
      </g>
      <path d="M108 88h26q9 0 9-9" stroke="currentColor" stroke-width="3" stroke-dasharray="5 6" />
      <path d="m135 83 8-8 7 9" stroke="currentColor" stroke-width="3" />
      <g transform="rotate(-6 70 70)">
        <rect x="36" y="44" width="75" height="60" rx="9" fill="currentColor" opacity=".24" />
        <rect x="34" y="39" width="75" height="60" rx="9" fill="currentColor" stroke="var(--art-paper)" stroke-width="3" />
        <path d="M34 53h75" stroke="var(--art-paper)" stroke-width="2" opacity=".35" />
        <path d="M46 46h1m6 0h1m6 0h1" stroke="var(--art-paper)" stroke-width="3" />
        <path d="m51 65 10 10-10 10m18-1h19" stroke="var(--art-paper)" stroke-width="4.5" />
      </g>
    </g>
  </svg>
</template>

<script setup>
defineProps({
  kind: { type: String, required: true }
})
</script>

<style scoped>
.service-art {
  --art-paper: var(--color-bg-surface-raised);
  display: block;
  width: 100%;
  height: auto;
  color: var(--color-art-port);
}

.service-art--media { color: var(--color-art-media); }
.service-art--web { color: var(--color-art-web); }
.service-art--game, .service-art--proxy { color: var(--color-art-game); }
.service-art__paper { fill: var(--art-paper); }
</style>
