import { describe, expect, it } from 'vitest'

import { getDefaultTuning, mergeTuning, normalizeTrustedPeersList, resetTuningForProtocol } from './tuningState.js'

describe('l4 tuningState', () => {
  it('keeps only proxy_protocol tuning fields and drops legacy nginx blocks', () => {
    const defaults = getDefaultTuning('tcp')
    expect(Object.keys(defaults)).toEqual(['proxy_protocol'])
    expect(defaults.proxy_protocol).toEqual({
      decode: false,
      send: false,
      trusted_peers: [],
    })

    const merged = mergeTuning({
      listen: { reuseport: true },
      proxy: { idle_timeout: '5m' },
      upstream: { max_conns: 10 },
      limit_conn: { count: 20 },
      proxy_protocol: {
        decode: true,
        send: true,
        trusted_peers: [' 10.0.0.0/8 ', '', '127.0.0.1/32'],
      },
    }, 'tcp')

    expect(Object.keys(merged)).toEqual(['proxy_protocol'])
    expect(merged.proxy_protocol).toEqual({
      decode: true,
      send: true,
      trusted_peers: ['10.0.0.0/8', '127.0.0.1/32'],
    })
  })

  it('resets proxy_protocol tuning when switching to UDP and parses peer strings', () => {
    const tcpTuning = mergeTuning({
      proxy_protocol: { decode: true, send: true, trusted_peers: ['10.0.0.0/8'] },
    }, 'tcp')
    const udpTuning = resetTuningForProtocol(tcpTuning, 'udp')
    expect(udpTuning).toEqual({
      proxy_protocol: {
        decode: false,
        send: false,
        trusted_peers: [],
      },
    })
    expect(mergeTuning(tcpTuning, 'udp')).toEqual(udpTuning)
    expect(normalizeTrustedPeersList('10.0.0.0/8, 192.168.1.0/24\n127.0.0.1')).toEqual([
      '10.0.0.0/8',
      '192.168.1.0/24',
      '127.0.0.1',
    ])
  })
})
