// Static guard: node (agent) and Relay listener choices go through NodePicker
// / RelayListenerPicker (server-side search, virtual list), never a
// BaseSelect fed a client-side option array of agents or listeners. A
// BaseSelect whose :options binding names an agent/node/relay/listener list
// fails this test.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const here = dirname(fileURLToPath(import.meta.url))
const srcRoot = join(here, '..', '..')

// Option bindings that carry fleet-sized lists.
const FLEET_OPTIONS = /(agent|relay|listener|fleet)/i

function vueFiles(dir) {
  const out = []
  for (const name of readdirSync(dir)) {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) out.push(...vueFiles(path))
    else if (name.endsWith('.vue')) out.push(path)
  }
  return out
}

// Every <BaseSelect ...> opening tag with its :options expression.
export function fleetBaseSelectBindings(source) {
  const template = source.split(/<script[\s>]/)[0]
  const hits = []
  const tagPattern = /<BaseSelect\b([\s\S]*?)\/?>/g
  let match
  while ((match = tagPattern.exec(template))) {
    const options = /:options="([^"]+)"/.exec(match[1])
    if (options && FLEET_OPTIONS.test(options[1])) hits.push(options[1].trim())
  }
  return hits
}

describe('node and Relay listener selection', () => {
  it('detects a BaseSelect bound to an agent or listener option array', () => {
    expect(fleetBaseSelectBindings('<template><BaseSelect v-model="a" :options="agentOptions" /></template>')).toEqual(['agentOptions'])
    expect(fleetBaseSelectBindings('<template><BaseSelect\n  :options="relayListenerOptions"\n/></template>')).toEqual(['relayListenerOptions'])
    expect(fleetBaseSelectBindings('<template><BaseSelect :options="levelOptions" /></template>')).toEqual([])
  })

  it('no .vue under src binds BaseSelect to agent or Relay listener options', () => {
    const offenders = []
    for (const file of vueFiles(srcRoot)) {
      const hits = fleetBaseSelectBindings(readFileSync(file, 'utf8'))
      for (const hit of hits) offenders.push(`${relative(srcRoot, file).replace(/\\/g, '/')}: :options="${hit}"`)
    }
    expect(offenders).toEqual([])
  })
})
