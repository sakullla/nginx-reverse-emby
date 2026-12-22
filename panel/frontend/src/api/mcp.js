import { api } from './client'

export async function mcpAdmin(path, { method = 'GET', data, params } = {}) {
  const response = await api.request({ method, url: `/mcp/${path}`, data, params })
  return response.data
}
