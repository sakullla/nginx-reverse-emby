<template>
  <section class="service-starters" aria-labelledby="service-starters-title">
    <header class="service-starters__header">
      <h2 id="service-starters-title">{{ t('serviceCenter.list.starterTitle') }}</h2>
      <p>{{ t('serviceCenter.list.emptyDescription') }}</p>
    </header>

    <div class="service-starters__grid" data-testid="services-starter-grid">
      <button
        v-for="item in starters"
        :key="item.id"
        type="button"
        class="service-starters__item"
        :data-testid="`services-example-${item.id}`"
        @click="$emit('choose', { kind: item.kind, templateId: item.templateId })"
      >
        <ServiceScenarioArt class="service-starters__art" :kind="item.id === 'emby' ? 'media' : item.id" />
        <span class="service-starters__copy">
          <span class="service-starters__title">
            {{ t(meta[item.id].title) }}
            <span v-if="item.id === 'emby'" class="service-starters__recommended">
              <span class="i-ph-star-fill" aria-hidden="true"></span>
              {{ t('serviceCenter.list.starterRecommended') }}
            </span>
          </span>
          <span class="service-starters__description">{{ t(meta[item.id].description) }}</span>
        </span>
        <span class="service-starters__arrow i-ph-arrow-right" aria-hidden="true"></span>
      </button>
    </div>
    <details class="service-starters__help">
      <summary>
        <span class="i-ph-lightbulb" aria-hidden="true"></span>
        {{ t('serviceCenter.list.starterBeginnerTipTitle') }}
        <span class="service-starters__caret i-ph-caret-down" aria-hidden="true"></span>
      </summary>
      <p>{{ t('serviceCenter.list.starterBeginnerTipBody') }}</p>
    </details>
  </section>
</template>

<script setup>
import { useI18n } from '../../../i18n'
import ServiceScenarioArt from '../ServiceScenarioArt.vue'
import { EMPTY_STARTER_CARDS } from '../composer/serviceTemplates.js'

defineEmits(['choose'])
const { t } = useI18n()
const starters = [
  { id: 'emby', kind: 'web', templateId: 'webEmby' },
  ...EMPTY_STARTER_CARDS
]

const meta = {
  emby: {
    title: 'serviceCenter.list.starterEmbyTitle',
    description: 'serviceCenter.list.starterEmbyDesc'
  },
  web: {
    title: 'serviceCenter.list.starterWebTitle',
    description: 'serviceCenter.list.starterWebDesc'
  },
  port: {
    title: 'serviceCenter.list.starterPortTitle',
    description: 'serviceCenter.list.starterPortDesc'
  },
  proxy: {
    title: 'serviceCenter.list.starterProxyTitle',
    description: 'serviceCenter.list.starterProxyDesc'
  }
}
</script>

<style scoped>
.service-starters {
  container: starters / inline-size;
  width: min(100%, 76rem);
  margin: clamp(var(--space-3), 6vh, 5rem) auto 0;
  color: var(--color-text-primary);
}

.service-starters__header { margin-bottom: var(--space-6); text-align: center; }
.service-starters h2 {
  margin: 0 0 var(--space-2);
  font-size: var(--text-3xl);
  line-height: 1.3;
  letter-spacing: -0.025em;
}

.service-starters p {
  margin: 0;
  font-size: var(--text-base);
  line-height: 1.65;
  color: var(--color-text-secondary);
}

.service-starters__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-4);
}

.service-starters__item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  grid-template-rows: auto 1fr;
  align-items: start;
  gap: var(--space-4) var(--space-1);
  padding: var(--space-5);
  background: var(--color-bg-surface);
  color: inherit;
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-tile);
  border: 0;
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: box-shadow var(--duration-fast) var(--ease-default);
}
.service-starters__item:is(:hover, :focus-visible) {
  box-shadow: 0 0 0 1px var(--color-primary), var(--shadow-surface-hover);
}

.service-starters__art {
  grid-column: 1 / -1;
  justify-self: center;
  max-width: 10rem;
  transition: transform var(--duration-normal) var(--ease-default);
}
.service-starters__item:is(:hover, :focus-visible) .service-starters__art { transform: translateY(-3px); }

.service-starters__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  line-height: 1.4;
}

.service-starters__recommended {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.service-starters__description {
  display: block;
  margin-top: var(--space-2);
  line-height: 1.6;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.service-starters__arrow {
  font-size: 1.125rem;
  color: var(--color-text-muted);
  margin-block-start: var(--space-0-5);
}
.service-starters__item:is(:hover, :focus-visible) .service-starters__arrow { color: var(--color-primary); }

.service-starters__help {
  margin: var(--space-5) auto 0;
  max-width: 44rem;
  font-size: var(--text-sm);
}
.service-starters__help summary {
  width: fit-content;
  max-width: 100%;
  margin-inline: auto;
  display: flex;
  gap: var(--space-2);
  align-items: center;
  list-style: none;
  border-radius: var(--radius-sm);
  cursor: pointer;
  min-height: 2.5rem;
  color: var(--color-primary);
}
.service-starters__help summary::-webkit-details-marker { display: none; }
.service-starters__help summary span { font-size: 1rem; flex: none; }
.service-starters__help[open] .service-starters__caret { transform: rotate(180deg); }
.service-starters__help p { font-size: var(--text-sm); text-align: center; }

@container starters (width >= 61rem) {
  .service-starters__item { position: relative; }
  .service-starters__copy { grid-area: 2 / 1 / 3 / -1; }
  .service-starters__title { padding-inline-end: var(--space-5); }
  .service-starters__arrow { grid-area: 2 / 2; align-self: start; }
  .service-starters__recommended {
    position: absolute;
    top: var(--space-2);
    inset-inline-start: var(--space-2);
    padding: var(--space-1) var(--space-2);
    border-radius: var(--radius-pill);
    background: var(--color-primary-subtle);
  }
}

@container starters (width < 61rem) {
  .service-starters__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .service-starters__item {
    grid-template-columns: clamp(4rem, 11cqi, 6.75rem) minmax(0, 1fr) auto;
    grid-template-rows: auto;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-4);
  }
  .service-starters__art { grid-column: 1; }
  .service-starters__arrow { margin-top: 0; }
}

@container starters (width < 45rem) {
  .service-starters__header { text-align: left; margin-bottom: var(--space-4); }
  .service-starters h2 { font-size: var(--text-xl); margin-bottom: var(--space-1); }
  .service-starters p { font-size: var(--text-sm); }
  .service-starters__grid { grid-template-columns: minmax(0, 1fr); gap: var(--space-3); }
  .service-starters__item {
    grid-template-columns: clamp(3.75rem, 21cqi, 6rem) minmax(0, 1fr) auto;
    padding: var(--space-3);
  }
  .service-starters__title { font-size: var(--text-base); }
  .service-starters__description { font-size: var(--text-xs); margin-top: var(--space-1); }
  .service-starters__help { margin-top: var(--space-2); }
  .service-starters__help p { text-align: left; }
}

@media (max-width: 780px), (max-height: 700px) {
  .service-starters { margin-top: var(--space-2); }
}
</style>
