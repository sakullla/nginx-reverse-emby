// Area: egress profiles.
import { api, isDev, sleep } from './_shared.js'
import { withServiceUsage } from './serviceUsage.js'

function cloneEgressProfile(profile = {}) {
  return {
    ...profile,
    proxy_url: String(profile.proxy_url || '').replace(/^([^:/]+:\/\/[^/?#@]*?):[^/?#@]*@/, '$1:xxxxx@'),
    id: Number(profile.id),
    enabled: profile.enabled !== false,
    revision: Number(profile.revision) || 0
  }
}

function normalizeEgressProfilePayload(payload = {}) {
  const requestedType = String(payload.type || 'direct').trim().toLowerCase()
  const type = requestedType === 'socks' || requestedType === 'http' ? requestedType : 'direct'
  const profile = {
    name: String(payload.name || '').trim(),
    type,
    enabled: payload.enabled !== false,
    description: String(payload.description || '').trim(),
    proxy_url: ''
  }
  if (type === 'socks' || type === 'http') {
    profile.proxy_url = String(payload.proxy_url || '').trim()
  }
  return profile
}

const mockEgressProfiles = [
  {
    id: 1,
    name: 'Office SOCKS',
    type: 'socks',
    proxy_url: 'socks5://user:xxxxx@127.0.0.1:1080',
    enabled: true,
    description: 'Mock global SOCKS exit',
    revision: 1
  },
  {
    id: 2,
    name: 'Direct',
    type: 'direct',
    proxy_url: '',
    enabled: true,
    description: 'No proxy egress',
    revision: 1
  }
]
let mockEgressProfileIdCounter = 2


export async function fetchEgressProfiles() {
  if (isDev) {
    await sleep()
    return withServiceUsage(mockEgressProfiles.map(cloneEgressProfile), 'egress')
  }
  const { data } = await api.get('/egress-profiles')
  return data.profiles || []
}

export async function createEgressProfile(payload) {
  const normalized = normalizeEgressProfilePayload(payload)
  if (isDev) {
    await sleep()
    const profile = cloneEgressProfile({
      id: ++mockEgressProfileIdCounter,
      revision: 1,
      ...normalized
    })
    mockEgressProfiles.push(profile)
    return cloneEgressProfile(profile)
  }
  const { data } = await api.post('/egress-profiles', normalized)
  return data.profile
}

export async function updateEgressProfile(id, payload) {
  const normalized = normalizeEgressProfilePayload(payload)
  if (isDev) {
    await sleep()
    const idx = mockEgressProfiles.findIndex((profile) => String(profile.id) === String(id))
    if (idx === -1) return null
    const current = mockEgressProfiles[idx]
    const merged = {
      ...current,
      ...normalized,
      id: current.id,
      revision: (Number(current.revision) || 0) + 1
    }
    const profile = cloneEgressProfile(merged)
    mockEgressProfiles[idx] = profile
    return cloneEgressProfile(profile)
  }
  const { data } = await api.put(`/egress-profiles/${encodeURIComponent(id)}`, normalized)
  return data.profile
}

export async function deleteEgressProfile(id) {
  if (isDev) {
    await sleep()
    const idx = mockEgressProfiles.findIndex((profile) => String(profile.id) === String(id))
    if (idx === -1) return null
    return cloneEgressProfile(mockEgressProfiles.splice(idx, 1)[0])
  }
  const { data } = await api.delete(`/egress-profiles/${encodeURIComponent(id)}`)
  return data.profile
}
