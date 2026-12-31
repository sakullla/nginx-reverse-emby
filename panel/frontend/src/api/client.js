import axios from 'axios'
import {
  clearCredentials,
  credentialVersion,
  getStoredAuthToken,
  getStoredSessionToken
} from './authState'

const credentialVersionField = 'nreCredentialVersion'

function credentialIdentityChanged(config) {
  const requestVersion = config?.[credentialVersionField]
  return Number.isInteger(requestVersion) && requestVersion !== credentialVersion.value
}

function credentialIdentityChangedError() {
  const error = new Error('credential identity changed while the request was in flight')
  error.code = 'credential_identity_changed'
  error.status = 0
  return error
}

export const api = axios.create({
  baseURL: '/panel-api',
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json'
  }
})

export const longRunningRequest = {
  timeout: 0
}

api.interceptors.request.use((config) => {
  config[credentialVersionField] = credentialVersion.value
  const headers = config.headers || {}
  if (typeof FormData !== 'undefined' && config.data instanceof FormData) {
    if (typeof headers.delete === 'function') {
      headers.delete('Content-Type')
    } else {
      delete headers['Content-Type']
      delete headers['content-type']
    }
  }
  if (!headers.Authorization && !headers.authorization) {
    const session = getStoredSessionToken()
    if (session) {
      headers.Authorization = `Bearer ${session}`
    }
  }
  if (!headers.Authorization && !headers.authorization && !headers['X-Panel-Token']) {
    const token = getStoredAuthToken()
    if (token) {
      headers['X-Panel-Token'] = token
    }
  }
  config.headers = headers
  return config
})

const setupRequiredListeners = new Set()

export function onSetupRequired(listener) {
  if (typeof listener !== 'function') return () => {}
  setupRequiredListeners.add(listener)
  return () => setupRequiredListeners.delete(listener)
}

api.interceptors.response.use(
  (response) => {
    if (credentialIdentityChanged(response.config)) {
      return Promise.reject(credentialIdentityChangedError())
    }
    return response
  },
  (error) => {
    if (credentialIdentityChanged(error.config || error.response?.config)) {
      return Promise.reject(credentialIdentityChangedError())
    }
    const status = error.response?.status
    if (status === 401) {
      clearCredentials()
    }
    const message = error.response?.data?.message || error.message || '请求失败'
    const details = error.response?.data?.details
    const err = new Error(details ? `${message}: ${details}` : message)
    err.response = error.response
    err.status = status
    // With no HTTP response a write may still have reached the server.
    err.code = error.response ? error.response.data?.code : error.code
    err.context = error.response?.data?.permission_context || error.response?.data?.quota_context
    if (status === 503 && err.code === 'setup_required' && !error.config?.skipSetupRedirect) {
      for (const listener of setupRequiredListeners) {
        try {
          listener(err)
        } catch {
          // Ignore listener errors so the original API rejection is preserved.
        }
      }
    }
    return Promise.reject(err)
  }
)
