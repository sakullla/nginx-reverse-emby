// Built-in Beginner Guide tabs and Beginner Glossary cards for HelpDrawer.
export default {
  help: {
    tabsAria: 'Help sections',
    tabs: {
      quickstart: 'Current Page & Start',
      glossary: 'Beginner Glossary',
      troubleshooting: 'Troubleshooting'
    },
    glossaryTitle: 'Key Concepts in Plain Language',
    glossaryDesc: 'No networking jargon required—each card explains what it does and where to use it.',
    glossaryJumpHint: 'Unsure about Reverse Proxy, DNS-01, or Relay Chains?',
    glossaryJumpAction: 'Browse Beginner Glossary',
    glossary: {
      reverseProxy: {
        title: 'Reverse Proxy',
        tag: 'Core concept',
        summary: 'Visitors reach your domain through NRE, which terminates HTTPS automatically and forwards requests safely to your internal app.',
        example: 'https://emby.example.com → http://127.0.0.1:8096',
        cta: 'Publish a Web Service'
      },
      webVsPort: {
        title: 'Web Service (HTTP/HTTPS) vs L4 Port Forwarding',
        tag: 'Choosing types',
        summary: 'Use Web Service for browser apps and Emby/Jellyfin (routed by domain). Use Port Forwarding for games, SSH, or databases over TCP/UDP.',
        example: 'Web: media.example.com · Port: TCP 25565',
        cta: 'Publish a Service'
      },
      autoHttps: {
        title: 'Auto HTTPS & DNS-01 Wildcards',
        tag: 'Certificates',
        summary: 'Single domains auto-issue over port 80 (HTTP-01). If port 80 is blocked or you want a *.example.com wildcard, switch to DNS-01 validation.',
        example: 'Auto-renewed · HTTP-01 & DNS-01',
        cta: 'Open Certificates'
      },
      localVsRemote: {
        title: 'Local Node vs Remote Node',
        tag: 'Topology',
        summary: 'The embedded Local Node serves apps on this host. Enroll a Remote Node on a VPS or home NAS whenever traffic needs to cross networks.',
        example: 'Entry Node (Public) ↔ Service Node (Home LAN)',
        cta: 'Manage & Enroll Nodes'
      },
      relayChain: {
        title: 'Relay Chain',
        tag: 'Multi-node',
        summary: 'When an entry node cannot reach your backend directly, NRE chains encrypted relay hops between nodes automatically—manual listeners are optional.',
        example: 'Visitor → Public VPS → Encrypted Relay → Home App',
        cta: 'View Relay Listeners'
      }
    }
  }
}
