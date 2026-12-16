export default {
  l4Workbench: {
    createTitle: 'New L4 Rule',
    editTitle: 'Edit L4 Rule',
    copyTitle: 'Copy L4 Rule',
    flow: {
      ariaLabel: 'Live forwarding flow preview',
      listen: 'Listen Entry',
      pipeline: 'Policy & Relay',
      target: 'Forward Target',
      directForward: 'Direct Forward',
      proxyExit: 'Proxy Egress',
      proxyAuth: 'Entry Auth',
      proxyProtocol: 'PROXY Protocol',
      securityPlugin: 'Security Plugin',
      relayHops: 'Relay {count} hop(s)',
      egress: 'Egress Profile',
      backendsCount: '{count} backend(s)',
      emptyListen: 'Enter listen port',
      emptyTarget: 'Enter target backend',
      jumpHint: 'Click to jump to "{section}"'
    },
    mode: {
      label: 'Operating Mode',
      tcp: {
        title: 'Port Forward',
        desc: 'Forward single TCP/UDP ports or contiguous port ranges directly to backends'
      },
      tlsSni: {
        title: 'TLS SNI Routing',
        desc: 'Route TLS traffic by SNI hostname without terminating certificates',
        tcpOnlyBadge: 'TCP only'
      },
      proxy: {
        title: 'Proxy Entry',
        desc: 'Expose a SOCKS / HTTP proxy entry with optional username/password auth (no backends required)'
      }
    },
    core: {
      listenTitle: 'Listen Entry',
      portRangeToggle: 'Enable Port Range',
      sniTitle: 'TLS SNI Routing',
      proxyAuthTitle: 'Proxy Entry Auth',
      udpProxyHint: 'UDP proxy entry requires a matching TCP proxy rule on the same host and port (SOCKS5 UDP Associate).',
      backendsTitle: 'Target Backends',
      statusAndTags: 'Status & Tags'
    },
    sections: {
      proxyProtocol: {
        title: 'PROXY Protocol',
        summary: 'Configure PROXY Protocol decode/send and trusted peer CIDRs (TCP only)'
      },
      security: {
        title: 'Security Protection Plugins',
        summary: 'Bind official security policies (IP Policy / Rate Limit) to protect L4 entry points'
      },
      routing: {
        title: 'Relay Chain, Egress & Logging',
        summary: 'Configure Relay chain, load balancing, egress profile, and proxy access logging'
      }
    }
  }
}
