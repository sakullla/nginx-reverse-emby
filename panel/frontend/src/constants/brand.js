import { DOCS_BASE, DOC_LINKS } from './docLinks'

export const BRAND_NAME = 'NRE'
export const BRAND_FULL_NAME = 'Nginx Reverse Emby'
export const BRAND_APPLICATION_NAME = 'Nginx Reverse Emby Panel'

export const BRAND_SUBTITLE = Object.freeze({
  'zh-CN': '反向代理控制台',
  'en-US': 'Reverse Proxy Console'
})

export const BRAND_TAGLINE = Object.freeze({
  'zh-CN': '通用 HTTP/HTTPS 反代 + L4 TCP/UDP 转发控制面板',
  'en-US': 'Universal HTTP/HTTPS Reverse Proxy & L4 TCP/UDP Control Panel'
})

export const BRAND_URLS = Object.freeze({
  docs: `${DOCS_BASE}/`,
  docsEn: `${DOCS_BASE}/en/`,
  repo: 'https://github.com/sakullla/nginx-reverse-emby',
  issues: 'https://github.com/sakullla/nginx-reverse-emby/issues'
})

export const BRAND = Object.freeze({
  name: BRAND_NAME,
  fullName: BRAND_FULL_NAME,
  applicationName: BRAND_APPLICATION_NAME,
  subtitle: BRAND_SUBTITLE,
  tagline: BRAND_TAGLINE,
  urls: BRAND_URLS,
  docLinks: DOC_LINKS
})

export function buildDocumentTitle(pageTitle, brandName = BRAND_NAME) {
  const cleanTitle = String(pageTitle || '').trim()
  return cleanTitle ? `${cleanTitle} · ${brandName}` : brandName
}

export function getBrandSubtitle(locale = 'zh-CN') {
  return BRAND_SUBTITLE[locale] || BRAND_SUBTITLE['zh-CN']
}

export function getBrandTagline(locale = 'zh-CN') {
  return BRAND_TAGLINE[locale] || BRAND_TAGLINE['zh-CN']
}

export function getBrandDocsUrl(locale = 'zh-CN') {
  return locale === 'en-US' ? BRAND_URLS.docsEn : BRAND_URLS.docs
}
