<template>
  <ul v-if="changes.length" class="change-list" :class="{ 'change-list--compact': compact }">
    <li v-for="item in changes" :key="item.key" class="change-list__item" :data-change-key="item.key">
      <div class="change-list__heading">
        <strong>{{ item.label }}</strong>
        <span v-if="item.highRisk" class="change-list__risk">{{ t('serviceWizard.workbench.confirmHighRiskBadge') }}</span>
      </div>
      <dl class="change-list__values">
        <div>
          <dt>{{ t('serviceWizard.workbench.currentValue') }}</dt>
          <dd>{{ item.beforeText }}</dd>
        </div>
        <div>
          <dt>{{ t(draft ? 'serviceWizard.workbench.draftValue' : 'serviceWizard.workbench.newValue') }}</dt>
          <dd>{{ item.afterText }}</dd>
        </div>
      </dl>
    </li>
  </ul>
</template>

<script setup>
import { useI18n } from '../../../i18n'

defineProps({
  changes: { type: Array, default: () => [] },
  draft: Boolean,
  compact: Boolean
})
const { t } = useI18n()
</script>

<style scoped>
.change-list {
  container: changes / inline-size;
  min-width: 0;
  width: 100%;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--text-sm);
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.change-list__item + .change-list__item { margin-top: var(--space-3); }

.change-list__heading {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-1-5);
}

.change-list__heading strong { font-weight: var(--font-semibold); }

.change-list__risk {
  padding: 1px var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
}

.change-list__values {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  margin: 0;
  gap: 2px;
  border-radius: var(--radius-md);
  overflow: hidden;
}

.change-list__values > div {
  display: grid;
  align-content: start;
  gap: 2px;
  padding: var(--space-2) var(--space-3);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
}

.change-list__values > div + div {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.change-list__values dt { font-size: var(--text-xs); font-weight: var(--font-medium); }
.change-list__values dd { margin: 0; text-wrap: balance; }
.change-list__values > div + div dd { font-weight: var(--font-semibold); color: var(--color-text-primary); }
.change-list--compact .change-list__values > div { padding-block: var(--space-1); }

@container changes (width < 25rem) {
  .change-list__values { grid-template-columns: minmax(0, 1fr); }
  .change-list__values > div {
    grid-template-columns: minmax(4.25rem, 26%) minmax(0, 1fr);
    align-items: baseline;
    gap: var(--space-2);
    padding-inline: var(--space-2);
  }
}
</style>
