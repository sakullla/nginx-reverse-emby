// Central documentation-site links for in-panel help entries.
// Keep every route in sync with the VitePress sidebar in docs-site/.vitepress/config.mjs.
export const DOCS_BASE = 'https://sakullla.github.io/nginx-reverse-emby'

export const DOC_LINKS = {
  deploy: `${DOCS_BASE}/getting-started/deploy`,
  httpRules: `${DOCS_BASE}/guides/services-web`,
  l4Rules: `${DOCS_BASE}/guides/services-port`,
  certificates: `${DOCS_BASE}/guides/certificates`,
  agents: `${DOCS_BASE}/guides/agents`,
  relay: `${DOCS_BASE}/guides/relay`
}

// Service-center field & wizard help links (every route exists in docs-site sidebar).
export const SERVICE_DOC_LINKS = Object.freeze({
  services: `${DOCS_BASE}/guides/services`,
  web: `${DOCS_BASE}/guides/services-web`,
  port: `${DOCS_BASE}/guides/services-port`,
  advanced: `${DOCS_BASE}/guides/services-advanced`,
  emby: `${DOCS_BASE}/guides/emby-jellyfin`,
  certificates: `${DOCS_BASE}/guides/certificates`,
  agents: `${DOCS_BASE}/guides/agents`,
  relay: `${DOCS_BASE}/guides/relay`,
  egress: `${DOCS_BASE}/guides/egress-profiles`,
  plugins: `${DOCS_BASE}/guides/plugins`,
  observability: `${DOCS_BASE}/guides/observability`,
  api: `${DOCS_BASE}/reference/api`,
  upgrade: `${DOCS_BASE}/operations/upgrade-service-center`,
  troubleshooting: `${DOCS_BASE}/operations/troubleshooting`
})
