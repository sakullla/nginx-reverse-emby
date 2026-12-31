<template>
  <div class="relay-facts">
    <div v-if="row.bindHosts.length || row.listener.listen_port" class="relay-facts__item">
      <span>{{ t('infra.relayForm.bindHostsLabel') }}</span>
      <code v-for="host in row.bindHosts" :key="host">{{ host }}</code>
      <code v-if="row.listener.listen_port">{{ t('infra.relay.localPort', { port: row.listener.listen_port }) }}</code>
    </div>
    <div class="relay-facts__item">
      <span>{{ t('infra.relay.colTransport') }}</span>
      <strong>{{ row.transport }}</strong>
      <span v-if="row.options">{{ row.options }}</span>
    </div>
    <div class="relay-facts__item">
      <span>{{ t('infra.relay.colTls') }}</span>
      <strong>{{ row.trust }}</strong>
      <RouterLink
        v-if="row.listener.certificate_id"
        :to="{ path: '/certs', query: { search: '#id=' + row.listener.certificate_id, agentId: row.listener.agent_id } }"
        @click.stop
      >{{ row.certificate }} <span class="i-ph-arrow-up-right" aria-hidden="true"></span></RouterLink>
      <RouterLink v-else-if="row.listener.tls_mode === 'pki_mtls'" to="/pki" @click.stop>{{ row.certificate }}</RouterLink>
      <span v-else>{{ row.certificate }}</span>
    </div>
    <div class="relay-facts__item">
      <span>{{ t('infra.relay.idLabel') }}</span>
      <code>#{{ row.listener.id }}
        <CopyButton
          v-if="!selectable"
          :value="row.listener.id"
          :label="t('infra.relay.idLabel')"
          data-testid="relay-id-copy"
        />
      </code>
    </div>
  </div>
</template>

<script setup>
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import CopyButton from '../common/CopyButton.vue'

defineProps({ row: { type: Object, required: true }, selectable: Boolean })
const { t } = useI18n()
</script>

<style scoped>
.relay-facts {
  display: grid;
  flex: 1 1 100%;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 8.25rem), 1fr));
  align-items: start;
  gap: var(--space-3);
  min-width: 0;
  font-size: var(--text-xs);
  line-height: 1.5;
  overflow-wrap: break-word;
  word-break: normal;
}
.relay-facts__item { display: grid; grid-template-columns: minmax(0, 1fr); gap: 2px; min-width: 0; }
.relay-facts__item > * { min-width: 0; }
.relay-facts__item > span:first-child { color: var(--color-text-tertiary); margin-bottom: 2px; }
.relay-facts__item strong,
.relay-facts__item code { color: var(--color-text-primary); font-weight: var(--font-medium); }
.relay-facts__item code { font-family: var(--font-mono); white-space: normal; }
.relay-facts a { color: var(--color-primary); text-decoration: none; }
.relay-facts a:hover { text-decoration: underline; }
.relay-facts a > span { vertical-align: middle; }
@media (max-width: 440px) {
  .relay-facts { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
