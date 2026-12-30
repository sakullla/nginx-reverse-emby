import { t } from '../../i18n'

// Match controlplane/marketplace.ValidateSource field limits (UTF-8 bytes).
const fieldLimits = {
  name: 190,
  url: 2048,
  ref_name: 512,
  signer_key_id: 190,
  signer_secret_ref: 190,
  credential_ref: 190
}

function repositoryUrl(value) {
  if (!/^https:\/\/[^/?#@\s\\]+(?:\/[^?#\\]*)?$/i.test(value) || /[\r\n\t]/.test(value)) return null
  try {
    return new URL(value)
  } catch {
    return null
  }
}

// Legacy repository records may contain embedded credentials or signed
// queries. Do not put those URLs back into the list, copy action or editor.
export function repositoryDisplayURL(value) {
  const raw = String(value || '').trim()
  return repositoryUrl(raw) && !raw.includes('[REDACTED]') ? raw : ''
}

export function suggestedRepositoryIdentity(value) {
  const url = repositoryUrl(value.trim())
  if (!url) return null
  const last = url.pathname.split('/').filter(Boolean).at(-1)
  if (!last) return null
  let name
  try {
    name = decodeURIComponent(last).replace(/\.git$/i, '').trim()
  } catch {
    return null
  }
  if (!name || /[\r\n\t/]/.test(name)) return null
  const id = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+/, '').slice(0, 63).replace(/-+$/, '')
  return { name, id: id === 'official' ? '' : id }
}

export function validateRepositorySource(form, source) {
  const errors = {}
  const key = 'plugins.repositories.form.errors.'
  const id = form.id.trim().toLowerCase()
  const name = form.name.trim()
  const url = form.url.trim()
  const ref = form.ref_name.trim()
  const signerKey = form.signer_key_id.trim()
  const signerRef = form.signer_secret_ref.trim()
  const interval = form.refresh_interval.trim()
  const editing = Boolean(source?.id)

  if (!editing) {
    if (!id) errors.id = t(key + 'idRequired')
    else if (!/^[a-z][a-z0-9-]{0,62}$/.test(id) || id === 'official') errors.id = t(key + 'invalidId')
  }
  if (!name) errors.name = t(key + 'nameRequired')
  else if (/^official$|sakullla official|官方/i.test(name)) errors.name = t(key + 'invalidName')
  if (!url) errors.url = t(key + 'urlRequired')
  else if (!repositoryUrl(url)) errors.url = t(key + 'invalidUrl')
  if (!ref) {
    errors.ref_name = t(key + 'refRequired', {
      kind: form.ref_kind === 'tag' ? t('plugins.repositories.refTag') : t('plugins.repositories.refBranch')
    })
  } else if (/^refs\/|\.\.|\.lock$|[\0\r\n]/.test(ref)) {
    errors.ref_name = t(key + 'invalidRef')
  }

  const signerChanged = editing && signerKey !== (source.signer_key_id || '')
  if (!signerKey && (!editing || signerRef || signerChanged)) errors.signer_key_id = t(key + 'signerKeyRequired')
  else if (signerKey && !/^[a-z][a-z0-9]*(?:[.-][a-z0-9]+)*$/.test(signerKey)) {
    errors.signer_key_id = t(key + 'invalidSignerKey')
  }
  if (!signerRef && !editing) errors.signer_secret_ref = t(key + 'signerSecretRequired')
  if (!signerRef && signerChanged) errors.signer_secret_ref = t(key + 'signerSecretOnKeyChange')

  // Go durations can use fractional or combined units, e.g. 1.5h or 1h30m.
  if (interval && !/^\+?(?:0|(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+)$/.test(interval)) {
    errors.refresh_interval = t(key + 'invalidDuration')
  }
  const encoder = new TextEncoder()
  for (const [field, bytes] of Object.entries(fieldLimits)) {
    if (field === 'credential_ref' && form.clear_credential) continue
    if (encoder.encode(form[field].trim()).length > bytes) {
      errors[field] = t(key + 'tooLong', { bytes })
    }
  }
  const revision = Number(source?.config_revision)
  if (editing && (!Number.isSafeInteger(revision) || revision <= 0)) errors.submit = t(key + 'invalidRevision')
  return errors
}

export function repositorySourcePayload(form, source) {
  const editing = Boolean(source?.id)
  const payload = {
    name: form.name.trim(),
    url: form.url.trim(),
    purpose: form.purpose,
    ref_kind: form.ref_kind,
    ref_name: form.ref_name.trim(),
    // PATCH parses every present interval, including an empty string.
    refresh_interval: form.refresh_interval.trim() || (editing ? '0s' : '')
  }
  if (editing) payload.config_revision = Number(source.config_revision)
  else payload.id = form.id.trim().toLowerCase()
  if (form.clear_credential) payload.credential_ref = ''
  else if (form.credential_ref.trim()) payload.credential_ref = form.credential_ref.trim()
  if (!editing || form.signer_secret_ref.trim()) {
    payload.signer_key_id = form.signer_key_id.trim()
    payload.signer_secret_ref = form.signer_secret_ref.trim()
  }
  return payload
}
