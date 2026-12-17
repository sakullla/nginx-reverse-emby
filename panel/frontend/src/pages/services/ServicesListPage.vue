<template>
  <div class="services-list-page" data-testid="services-list-page">
    <PageHeader :title="t('serviceShell.list.title')" :description="t('serviceShell.list.description')">
      <template #actions>
        <RouterLink class="btn btn--primary" :to="createLink" data-testid="services-create">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
          {{ t('serviceShell.list.create') }}
        </RouterLink>
      </template>
    </PageHeader>

    <div class="services-list-page__toolbar">
      <BaseSegmented
        :model-value="kind"
        :options="kindOptions"
        :aria-label="t('serviceShell.list.kindAria')"
        data-testid="services-kind"
        @update:model-value="setKind"
      />
    </div>

    <EmptyState
      :title="t('serviceShell.list.emptyTitle')"
      :description="t('serviceShell.list.emptyDescription')"
      data-testid="services-empty"
    >
      <template #icon>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M4 5h16v5H4z" /><path d="M4 14h16v5H4z" /><path d="M8 7.5h.01M8 16.5h.01" /></svg>
      </template>
      <template #action>
        <div class="services-list-page__examples">
          <RouterLink
            v-for="example in examples"
            :key="example.kind"
            class="services-list-page__example"
            :to="{ name: 'service-create', query: { kind: example.kind } }"
            :data-testid="`services-example-${example.kind}`"
          >
            <span class="services-list-page__example-title">{{ example.title }}</span>
            <span class="services-list-page__example-desc">{{ example.description }}</span>
          </RouterLink>
        </div>
      </template>
    </EmptyState>
  </div>
</template>

<script setup>
// Placeholder owned by the shell task; the full list replaces this file.
import { computed } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import PageHeader from '../../components/base/PageHeader.vue'
import BaseSegmented from '../../components/base/BaseSegmented.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import { useI18n } from '../../i18n'

const KINDS = ['all', 'web', 'port']

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const kind = computed(() => {
  const raw = Array.isArray(route.query.kind) ? route.query.kind[0] : route.query.kind
  return KINDS.includes(raw) ? raw : 'all'
})

const kindOptions = computed(() => KINDS.map((value) => ({ value, label: t(`serviceShell.kinds.${value}`) })))

const createLink = computed(() => (kind.value === 'all'
  ? { name: 'service-create' }
  : { name: 'service-create', query: { kind: kind.value } }))

const examples = computed(() => [
  { kind: 'web', title: t('serviceShell.list.exampleWebTitle'), description: t('serviceShell.list.exampleWebDesc') },
  { kind: 'port', title: t('serviceShell.list.examplePortTitle'), description: t('serviceShell.list.examplePortDesc') },
])

function setKind(next) {
  const query = { ...route.query }
  if (next === 'all') delete query.kind
  else query.kind = next
  router.replace({ query })
}
</script>

<style scoped>
.services-list-page__toolbar {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  margin-bottom: var(--space-4);
}

.services-list-page__examples {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 15rem));
  gap: var(--space-3);
}

.services-list-page__example {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  color: inherit;
  text-align: left;
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.services-list-page__example:hover {
  border-color: var(--color-primary-300);
  box-shadow: var(--shadow-sm);
}

.services-list-page__example-title {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.services-list-page__example-desc {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

@media (max-width: 640px) {
  .services-list-page__examples {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
