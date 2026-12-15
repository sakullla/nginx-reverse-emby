export function getDefaultTuning(_protocol = 'tcp') {
  return {
    proxy_protocol: {
      decode: false,
      send: false,
      trusted_peers: [],
    },
  }
}

export function normalizeTrustedPeersList(value) {
  if (Array.isArray(value)) {
    return value
      .map((item) => String(item || '').trim())
      .filter(Boolean)
  }
  if (typeof value === 'string') {
    return value
      .split(/[\s,]+/)
      .map((item) => item.trim())
      .filter(Boolean)
  }
  return []
}

export function mergeTuning(saved, protocol = 'tcp') {
  const defaults = getDefaultTuning(protocol)
  if (!saved || typeof saved !== 'object' || String(protocol || '').toLowerCase() === 'udp') {
    return defaults
  }
  const pp = saved.proxy_protocol && typeof saved.proxy_protocol === 'object'
    ? saved.proxy_protocol
    : {}
  return {
    proxy_protocol: {
      decode: Boolean(pp.decode),
      send: Boolean(pp.send),
      trusted_peers: normalizeTrustedPeersList(pp.trusted_peers),
    },
  }
}

export function resetTuningForProtocol(_currentTuning, protocol) {
  return getDefaultTuning(protocol)
}
