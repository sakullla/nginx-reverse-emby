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
        <span class="service-starters__icon" aria-hidden="true">
          <span :class="meta[item.id].icon"></span>
        </span>
        <span class="service-starters__copy">
          <span class="service-starters__title">
            {{ t(meta[item.id].title) }}
            <span v-if="item.id === 'emby'" class="service-starters__recommended">
              {{ t('serviceCenter.list.starterRecommended') }}
            </span>
          </span>
          <span class="service-starters__description">{{ t(meta[item.id].description) }}</span>
        </span>
        <span class="service-starters__arrow i-ph-arrow-right" aria-hidden="true"></span>
      </button>
    </div>
    <details class="service-starters__help">
      <summary>{{ t('serviceCenter.list.starterBeginnerTipTitle') }}</summary>
      <p>{{ t('serviceCenter.list.starterBeginnerTipBody') }}</p>
    </details>
  </section>
</template>

<script setup>
import { useI18n } from '../../../i18n'
import { EMPTY_STARTER_CARDS } from '../composer/serviceTemplates.js'

defineEmits(['choose'])
const { t } = useI18n()
const starters = [
  { id: 'emby', kind: 'web', templateId: 'webEmby' },
  ...EMPTY_STARTER_CARDS
]

const meta = {
  emby: {
    icon: 'i-ph-film-strip',
    title: 'serviceCenter.list.starterEmbyTitle',
    description: 'serviceCenter.list.starterEmbyDesc'
  },
  web: {
    icon: 'i-ph-globe-simple',
    title: 'serviceCenter.list.starterWebTitle',
    description: 'serviceCenter.list.starterWebDesc'
  },
  port: {
    icon: 'i-ph-plugs-connected',
    title: 'serviceCenter.list.starterPortTitle',
    description: 'serviceCenter.list.starterPortDesc'
  },
  proxy: {
    icon: 'i-ph-shield-check',
    title: 'serviceCenter.list.starterProxyTitle',
    description: 'serviceCenter.list.starterProxyDesc'
  }
}
</script>

<style scoped>
.service-starters {
  width: min(100%, 55rem);
  margin: clamp(var(--space-6), 8vh, 6rem) auto 0;
  color: var(--color-text-primary);
}

.service-starters__header { margin-bottom: var(--space-6); }
.service-starters h2 {
  margin: 0 0 var(--space-2);
  font-size: var(--text-2xl);
  line-height: 1.3;
  letter-spacing: -0.025em;
}

.service-starters p {
  margin: 0;
  font-size: var(--text-base);
  line-height: 1.65;
  color: var(--color-text-tertiary);
}

.service-starters__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-4);
}

.service-starters__item {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: start;
  gap: var(--space-3);
  padding: var(--space-5);
  background: var(--color-bg-surface);
  color: inherit;
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  border: 1px solid transparent;
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: box-shadow var(--duration-fast), border-color var(--duration-fast);
}

.service-starters__item:hover,
.service-starters__item:focus-visible {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-sm);
}

.service-starters__icon {
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  border-radius: var(--radius-lg);
  font-size: 1.3125rem;
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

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
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.service-starters__description {
  display: block;
  margin-top: var(--space-1-5);
  line-height: 1.6;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.service-starters__arrow {
  font-size: 1.0625rem;
  color: var(--color-text-muted);
  align-self: center;
}
.service-starters__item:hover .service-starters__arrow { color: var(--color-primary); }

.service-starters__help {
  margin-top: var(--space-5);
  font-size: var(--text-sm);
}
.service-starters__help summary {
  width: fit-content;
  cursor: pointer;
  padding-block: var(--space-2);
  color: var(--color-primary);
}
.service-starters__help p { font-size: var(--text-sm); }

@media (max-width: 760px) {
  .service-starters { margin-top: var(--space-3); }
  .service-starters__header { margin-bottom: var(--space-4); }
  .service-starters h2 { font-size: var(--text-lg); margin-bottom: var(--space-1); }
  .service-starters p { font-size: var(--text-sm); }
  .service-starters__grid { grid-template-columns: minmax(0, 1fr); gap: var(--space-2-5); }
  .service-starters__item { align-items: center; padding: var(--space-3-5); }
  .service-starters__title { font-size: var(--text-base); }
  .service-starters__description { font-size: var(--text-xs); margin-top: var(--space-1); }
  .service-starters__help { margin-top: var(--space-2); }
}

@media (max-width: 359px) {
  .service-starters { margin-top: var(--space-2); }
  .service-starters__icon { width: 2rem; height: 2rem; font-size: 1.125rem; }
  .service-starters__item { gap: var(--space-2); padding: var(--space-2-5); }
}
</style>
