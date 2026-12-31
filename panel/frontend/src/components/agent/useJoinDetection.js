import { onScopeDispose, ref } from 'vue'
import { fetchAgentOptions } from '../../api'

const CHECK_INTERVAL = 3000

// Record identities, not the first page of a changing "last seen" sort.
// Otherwise an existing node moving onto that page can look newly enrolled.
async function baselineIds() {
  try {
    const page = await fetchAgentOptions({ idsOnly: true })
    const ids = page?.ids ?? page?.items?.map(item => item.id)
    if (!Array.isArray(ids) || page.truncated || page.total > ids.length) return null
    return new Set(ids.map(String))
  } catch {
    return null
  }
}

export function useJoinDetection(onJoined) {
  const waiting = ref(false)
  const joined = ref(null)
  const candidates = ref([])
  const issue = ref('')
  const slow = ref(false)
  let baseline
  const dismissed = new Set()
  let session = 0
  let timer
  let hintTimer

  function stop() {
    session++
    clearTimeout(timer)
    clearTimeout(hintTimer)
    waiting.value = false
    slow.value = false
    issue.value = ''
    candidates.value = []
  }

  function reset() {
    stop()
    baseline = null
    dismissed.clear()
    joined.value = null
  }

  function prepare() {
    reset()
    baseline = baselineIds()
  }

  function accept(node) {
    if (!node || joined.value) return
    stop()
    joined.value = node
    onJoined(node)
  }

  function skipCandidates() {
    for (const node of candidates.value) dismissed.add(String(node.id))
    candidates.value = []
    start()
  }

  async function check(id) {
    const previous = await baseline
    if (id !== session) return
    if (!previous) {
      stop()
      issue.value = 'unavailable'
      return
    }

    try {
      let result = await fetchAgentOptions({ page: 1, pageSize: 200, sort: '-last_seen_at' })
      if (id !== session) return
      // With a large fleet a newly enrolled node can already be outside
      // the first page. Resolve just the new IDs, never one fetch per row.
      if (result?.total > result?.items?.length) {
        const current = await baselineIds()
        if (id !== session) return
        if (!current) {
          stop()
          issue.value = 'unavailable'
          return
        }
        const ids = [...current].filter(key => !previous.has(key) && !dismissed.has(key))
        if (ids.length > 200) {
          stop()
          issue.value = 'unavailable'
          return
        }
        result = ids.length ? await fetchAgentOptions({ ids, pageSize: 200 }) : { items: [] }
        if (id !== session) return
      }
      issue.value = ''
      const matches = (result?.items || []).filter(item =>
        item?.id && !previous.has(String(item.id)) && !dismissed.has(String(item.id)) &&
        (item.online === true || (item.online == null && item.status === 'online'))
      )
      if (matches.length === 1) {
        accept(matches[0])
        return
      }
      if (matches.length > 1) {
        stop()
        candidates.value = matches
        return
      }
    } catch {
      if (id !== session) return
      issue.value = 'retrying'
    }
    timer = setTimeout(() => check(id), CHECK_INTERVAL)
  }

  function start() {
    if (joined.value || waiting.value || !baseline || candidates.value.length) return
    waiting.value = true
    issue.value = ''
    const id = ++session
    timer = setTimeout(() => check(id), CHECK_INTERVAL)
    hintTimer = setTimeout(() => { slow.value = true }, 30_000)
  }

  onScopeDispose(reset)
  return { waiting, joined, candidates, issue, slow, prepare, start, stop, reset, accept, skipCandidates }
}
