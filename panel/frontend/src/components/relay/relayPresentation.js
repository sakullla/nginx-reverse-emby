import { listenerEndpoint, normalizeBindHosts } from './endpointState.mjs'
import { isManagedListener, resolveListenerServiceLinks } from './serviceReferences'

function formatTrust(listener, t) {
  if (listener.tls_mode === 'pki_mtls') return 'mTLS'
  if (listener.trust_mode_source === 'auto') return t('infra.relay.trustAutoLabel')
  if (listener.tls_mode === 'pin_and_ca') return t('infra.relay.trustPinCaLabel')
  if (listener.tls_mode === 'pin_only') return t('infra.relay.trustPinOnlyLabel')
  if (listener.tls_mode === 'ca_only') return t('infra.relay.trustCaOnlyLabel')
  return t('infra.relay.trustCompatLabel')
}

export function listenerKey(listener) {
  return `${listener?.agent_id ?? ''}:${listener?.id ?? ''}`
}

export function relayActions(t, managed = false) {
  return [
    { id: 'traffic', label: t('infra.relay.actionTraffic'), icon: 'i-ph-chart-line' },
    ...(managed ? [] : [
      { id: 'edit', label: t('infra.common.edit'), icon: 'i-ph-pencil-simple' },
      { id: 'delete', label: t('infra.common.delete'), icon: 'i-ph-trash', tone: 'danger', separatorBefore: true }
    ])
  ]
}

export function presentListener(listener, t, links = {}) {
  const quic = listener.transport_mode === 'quic'
  const fallback = resolveListenerServiceLinks(listener)
  const owner = links?.managedBy || fallback.managedBy
  const references = links?.referencedBy || fallback.referencedBy
  const transport = quic ? 'QUIC' : 'TLS/TCP'
  const trust = formatTrust(listener, t)
  const endpoint = listenerEndpoint(listener)
  const bindHosts = normalizeBindHosts(listener.bind_hosts?.length ? listener.bind_hosts : listener.listen_host)
  const localPort = Number(listener.listen_port)
  const publicPort = Number(listener.public_port) || localPort
  const options = []
  if (quic) {
    options.push(t(listener.allow_transport_fallback === false ? 'infra.relay.fallbackOffLabel' : 'infra.relay.fallbackOnLabel'))
  } else if (listener.obfs_mode === 'early_window_v2') {
    options.push(t('infra.relay.obfsLabel'))
  }
  if (listener.allow_self_signed) options.push(t('infra.relay.selfSignedLabel'))
  return {
    listener,
    key: listenerKey(listener),
    name: listener.name || `#${listener.id}`,
    endpoint,
    bindHosts,
    portMapping: localPort > 0 && (!endpoint || publicPort !== localPort) ? localPort : null,
    transport,
    trust,
    options: options.join(' · '),
    status: t(listener.enabled ? 'infra.common.enabled' : 'infra.common.disabled'),
    managed: Boolean(owner) || isManagedListener(listener),
    toggleLabel: t(listener.enabled ? 'infra.relay.toggleDisableAria' : 'infra.relay.toggleEnableAria'),
    certificate: listener.certificate_id
      ? t('infra.relay.certChipLabel', { id: listener.certificate_id })
      : listener.tls_mode === 'pki_mtls' ? t('infra.pki.title') : t('infra.relay.certMissingLabel'),
    tags: Array.isArray(listener.tags) ? listener.tags : [],
    owner: owner && !owner.name ? references.find(service => service.id === owner.id) || owner : owner,
    services: references.filter(service => service.id !== owner?.id)
  }
}
