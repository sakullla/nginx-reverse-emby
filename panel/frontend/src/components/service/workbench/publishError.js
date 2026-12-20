// A gateway or connection failure may occur after the write reached the server.
export function isUncertainPublish(error) {
  return [408, 502, 503, 504].includes(Number(error?.status ?? error?.response?.status)) ||
    ['ECONNABORTED', 'ETIMEDOUT', 'ERR_NETWORK'].includes(error?.code) ||
    /timeout|timed out|超时/i.test(error?.message || '')
}
