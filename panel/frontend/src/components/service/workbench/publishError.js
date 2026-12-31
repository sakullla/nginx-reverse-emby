// A gateway or connection failure may occur after the write reached the server.
export function isUncertainPublish(error) {
  const status = Number(error?.status ?? error?.response?.status)
  if (status === 409 && /idempotency key|幂等/i.test(error.message || error.response?.data?.error || '')) return true
  if (status) return status === 408 || status >= 500
  return ['ECONNABORTED', 'ECONNRESET', 'ETIMEDOUT', 'ERR_NETWORK', 'ERR_CANCELED'].includes(error?.code) ||
    ['AbortError', 'TimeoutError'].includes(error?.name) ||
    /timeout|timed out|network error|failed to fetch|connection reset|超时|网络连接中断/i.test(error?.message || '')
}
