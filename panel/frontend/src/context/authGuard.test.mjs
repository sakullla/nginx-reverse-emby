import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clearCredentials, setAuthToken, setSessionToken } from '../api/authState'

const verifyToken = vi.fn()
const fetchCurrentActor = vi.fn()

vi.mock('../api', () => ({ verifyToken }))
vi.mock('../api/access', () => ({ fetchCurrentActor }))

const { authGuard, resetAuthVerificationCache } = await import('../router/index.js')

describe('authGuard', () => {
  beforeEach(() => {
    clearCredentials()
    localStorage.clear()
    resetAuthVerificationCache()
    verifyToken.mockReset()
    fetchCurrentActor.mockReset()
  })

  it('rejects leftover panel_session without a panel token', async () => {
    setSessionToken('session-token')

    await expect(authGuard({ name: 'dashboard' })).resolves.toEqual({ name: 'login' })
    expect(fetchCurrentActor).not.toHaveBeenCalled()
    expect(verifyToken).not.toHaveBeenCalled()
  })

  it('validates a panel token and ignores leftover panel_session', async () => {
    setSessionToken('session-token')
    setAuthToken('panel-token')
    verifyToken.mockImplementation(async () => {
      expect(localStorage.getItem('panel_session')).toBeNull()
      expect(localStorage.getItem('panel_token')).toBe('panel-token')
      return true
    })

    await expect(authGuard({ name: 'dashboard' })).resolves.toBe(true)
    expect(verifyToken).toHaveBeenCalledWith('panel-token')
    expect(localStorage.getItem('panel_session')).toBeNull()
    expect(localStorage.getItem('panel_token')).toBe('panel-token')
    expect(fetchCurrentActor).not.toHaveBeenCalled()
  })

  it('clears every credential after an unauthorized token response', async () => {
    setSessionToken('expired-session')
    setAuthToken('legacy-token')
    verifyToken.mockRejectedValue({ response: { status: 401 } })

    await expect(authGuard({ name: 'dashboard' })).resolves.toEqual({ name: 'login' })
    expect(localStorage.getItem('panel_session')).toBeNull()
    expect(localStorage.getItem('panel_token')).toBeNull()
    expect(fetchCurrentActor).not.toHaveBeenCalled()
  })

  it('sends an invalid panel token back to login', async () => {
    setAuthToken('bad-token')
    verifyToken.mockResolvedValue(false)

    await expect(authGuard({ name: 'dashboard' })).resolves.toEqual({ name: 'login' })
    expect(localStorage.getItem('panel_token')).toBeNull()
  })

  it('verifies a panel token once per page load and lets later navigations through without waiting', async () => {
    setAuthToken('panel-token')
    verifyToken.mockResolvedValue(true)

    await expect(authGuard({ name: 'dashboard' })).resolves.toBe(true)
    await expect(authGuard({ name: 'services' }, { name: 'dashboard', matched: [{}] })).resolves.toBe(true)
    await expect(authGuard({ name: 'agents' }, { name: 'services', matched: [{}] })).resolves.toBe(true)
    expect(verifyToken).toHaveBeenCalledTimes(1)
  })

  it('shares one in-flight verification between concurrent navigations', async () => {
    setAuthToken('panel-token')
    let resolveVerify
    verifyToken.mockReturnValue(new Promise((resolve) => { resolveVerify = resolve }))

    const first = authGuard({ name: 'dashboard' })
    const second = authGuard({ name: 'services' })
    resolveVerify(true)
    await expect(first).resolves.toBe(true)
    await expect(second).resolves.toBe(true)
    expect(verifyToken).toHaveBeenCalledTimes(1)
  })

  it('verifies again after the credentials change', async () => {
    setAuthToken('panel-token')
    verifyToken.mockResolvedValue(true)
    await expect(authGuard({ name: 'dashboard' })).resolves.toBe(true)

    setAuthToken('other-token')
    await expect(authGuard({ name: 'services' })).resolves.toBe(true)
    expect(verifyToken).toHaveBeenNthCalledWith(2, 'other-token')

    // A 401 on any later API call clears the credentials; the next
    // navigation goes to login instead of trusting the cached result.
    clearCredentials()
    await expect(authGuard({ name: 'agents', fullPath: '/agents' })).resolves.toEqual({ name: 'login', query: { return: '/agents' } })
    expect(verifyToken).toHaveBeenCalledTimes(2)
  })

  it('does not cache a 401 or a transport failure', async () => {
    setAuthToken('panel-token')
    verifyToken.mockRejectedValueOnce(new Error('network down'))
    await expect(authGuard({ name: 'dashboard' })).resolves.toBe(true)

    verifyToken.mockRejectedValueOnce({ response: { status: 401 } })
    await expect(authGuard({ name: 'services' })).resolves.toEqual({ name: 'login' })
    expect(localStorage.getItem('panel_token')).toBeNull()
    expect(verifyToken).toHaveBeenCalledTimes(2)
  })
})
