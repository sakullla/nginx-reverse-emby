import { api } from './client'

/**
 * Check whether the control plane is currently in first-run SetupMode.
 * Gracefully degrades to non-setup mode on 404 or transport errors so older
 * backends and unit tests without a mocked setup endpoint continue working.
 */
export async function fetchSetupStatus() {
  try {
    const response = await api.get('/setup/status', {
      timeout: 3000,
      skipSetupRedirect: true
    })
    const data = response?.data || {}
    return {
      ok: Boolean(data.ok ?? true),
      setup_required: Boolean(data.setup_required),
      completed: Boolean(data.completed ?? !data.setup_required)
    }
  } catch {
    return {
      ok: false,
      setup_required: false,
      completed: true
    }
  }
}

export async function completeSetup(payload) {
  const response = await api.post('/setup/complete', payload, {
    timeout: 60000,
    skipSetupRedirect: true
  })
  return response?.data || {}
}
