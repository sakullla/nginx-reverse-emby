// Scenario switches for the DEV mock fixtures, read from the
// `panel_dev_mock_flags` localStorage JSON (see readDevMockFlags). They are
// applied once when the fixtures are built, so set the flag and reload:
//
//   localStorage.setItem('panel_dev_mock_flags', JSON.stringify({ allHealthy: true }))
//
//   emptyServices  no services at all (empty list, every total is 0)
//   allHealthy     every node online and synced, every service active, no
//                  expiring or failed certificates, nothing needs attention
//   singleNode     only the local node (and only what runs on it)
//   scale          deterministic scale fleet from scripts/capture/scale.mjs:
//                  5000 agents, 5000 relay listeners, 1000 services
//
// Without flags the default fixtures are unchanged. Flags combine.
import { readDevMockFlags } from './_shared.js'

export const MOCK_SCENARIO_FLAGS = Object.freeze(['emptyServices', 'allHealthy', 'singleNode', 'scale'])

export function readMockScenario() {
  const flags = readDevMockFlags() || {}
  return Object.fromEntries(MOCK_SCENARIO_FLAGS.map((flag) => [flag, flags[flag] === true]))
}

export const LOCAL_AGENT_ID = 'local'

/** singleNode: drop every agent except the local one (in place). */
export function keepOnlyLocalAgent(agents) {
  for (let index = agents.length - 1; index >= 0; index -= 1) {
    if (agents[index].id !== LOCAL_AGENT_ID) agents.splice(index, 1)
  }
}

/** allHealthy: online, synced, applied, current runtime package, not blocked. */
export function makeAgentHealthy(agent) {
  agent.status = 'online'
  agent.last_seen_at = new Date().toISOString()
  agent.version = '1.0.0'
  agent.runtime_package_version = '1.0.0'
  agent.desired_package_sha256 = agent.runtime_package_sha256
  agent.package_sync_status = 'aligned'
  const revision = Math.max(Number(agent.desired_revision) || 1, Number(agent.current_revision) || 1)
  agent.desired_revision = revision
  agent.current_revision = revision
  agent.last_apply_revision = revision
  agent.last_apply_status = 'success'
  agent.last_apply_message = ''
  delete agent.config_blocked
}

/** allHealthy: enabled, applied, certificate ready, no cutover or deletion. */
export function makeServiceHealthy(service) {
  service.enabled = true
  const state = { ...(service.state || {}) }
  delete state.cutover
  delete state.deletion
  delete state.mock_pending
  delete state.mock_changed
  if (state.certificate) {
    state.certificate = { ...state.certificate, state: 'ready', last_error: '' }
  }
  service.state = state
}

/** allHealthy: issued, valid for another 90 days, no error. */
export function makeCertificateHealthy(certificate, farNotAfter) {
  certificate.status = 'active'
  certificate.last_error = ''
  certificate.not_after = farNotAfter
  if (!certificate.last_issue_at) certificate.last_issue_at = new Date().toISOString()
}
