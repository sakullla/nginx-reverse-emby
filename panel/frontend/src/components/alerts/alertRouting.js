// Index explicit rule destinations only. A channel's own subscriptions
// do not make it a fallback destination for an unrelated rule.
export function indexAlertRouting(rules, channels) {
  const enabled = new Set(channels.filter(channel => channel.enabled).map(channel => channel.id))
  const linked = new Map()
  const unserved = new Set()
  for (const rule of rules) {
    const destinations = Array.from(new Set(rule.channel_ids || []))
    const active = destinations.filter(id => enabled.has(id))
    if (rule.enabled && !active.length) unserved.add(rule.id)
    for (const id of destinations) {
      if (!linked.has(id)) linked.set(id, { rules: [], dependent: [] })
      const group = linked.get(id)
      group.rules.push(rule)
      if (rule.enabled && active.length === 1 && active[0] === id) group.dependent.push(rule)
    }
  }
  return { linked, unserved }
}

export function channelChipTone(type, preset) {
  if (type === 'telegram') return 'sky'
  if (type === 'smtp') return 'indigo'
  if (type === 'bark') return 'amber'
  if (type === 'webhook') {
    if (preset === 'feishu') return 'cyan'
    if (preset === 'dingtalk') return 'sky'
    if (preset === 'wecom' || preset === 'ntfy') return 'emerald'
    if (preset === 'discord') return 'violet'
    if (preset === 'slack') return 'fuchsia'
    return 'relay'
  }
  return 'neutral'
}
