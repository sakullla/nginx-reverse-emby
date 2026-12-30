// Built-in Beginner Guide tabs and Beginner Glossary cards for HelpDrawer.
export default {
  help: {
    tabsAria: 'Help sections',
    tabs: {
      quickstart: 'This page',
      glossary: 'Glossary',
      troubleshooting: 'Troubleshoot'
    },
    pageNotesTitle: 'About this page',
    notesTitle: 'How features work',
    // Facts that used to sit behind "i" icons next to page titles.
    notes: {
      agentUpgradeGate: {
        title: 'What happens when a node needs an upgrade?',
        body: 'When a node runs an older agent protocol, the panel pauses pushing new configuration while its last applied setup keeps running. After upgrading and restarting the agent, the gate clears automatically and the latest configuration syncs.'
      },
      alertMute: {
        title: 'What does global alert mute affect?',
        body: 'Temporary mute pauses automatic notifications across all channels until the deadline expires. Manual test sends and delivery retries still work while muted.'
      },
      logTypes: {
        title: 'Which log should I check?',
        body: 'Access logs record visitor requests with status codes and timing. Runtime logs record events on the node itself, such as certificate issuance and config sync. The audit log records who changed what in the panel.'
      },
      logLimit: {
        title: 'Why do I only see some entries?',
        body: 'Access and runtime logs read the latest {count} matching entries from the selected node. Totals and paging cover only those {count} entries. Narrow the time range to reach older ones. The audit log is stored in the panel and can be paged through.'
      },
      certRenewal: {
        title: 'Are certificates renewed automatically?',
        body: 'Publishing an HTTPS site issues a certificate and renews it before it expires. If issuance fails, the service does not fall back to HTTP. Check the reason and retry on the certificates page.'
      },
      certUpload: {
        title: 'When do I add a certificate myself?',
        body: 'Create one with DNS-01 for wildcard domains (*.example.com) or when the entry cannot open port 80. You can also upload an existing PEM certificate. Uploaded certificates are not renewed automatically, so replace them before they expire.'
      },
      pkiRotation: {
        title: 'Do I need to replace internal node certificates?',
        body: 'No. They are issued and rotated automatically. Use Routine CA Rotation for a planned change of the trust root. Use Emergency CA Rotation only if the root may be compromised, because it can interrupt node connections.'
      },
      pkiArchive: {
        title: 'What should I back up before rotating the root?',
        body: 'Export an encrypted archive from Protected Backup on the internal PKI page. It holds the internal CA keys and the full panel database. The panel does not store the passphrase, and the archive cannot be restored without it. Only panels using SQLite support this.'
      },
      relayAuto: {
        title: 'Do I need to create relay listeners?',
        body: 'Usually not. Publishing a service across nodes reuses a matching listener and creates one only when none is available. Automatic listeners are removed once no service uses them.'
      },
      relayManual: {
        title: 'When should I configure a relay myself?',
        body: 'Create a listener for multi-hop paths, for standby listeners on the same hop, or to choose the port, transport or trust settings. Then select it in the advanced settings of the service. Listeners still used by a service cannot be disabled or deleted.'
      },
      egress: {
        title: 'How do nodes reach a backend?',
        body: 'They connect directly by default, with no egress profile. To go through a SOCKS or HTTP proxy, create a profile and select it in the advanced settings of the service. Profiles still used by a service cannot be disabled or deleted.'
      },
      pluginPublish: {
        title: 'What comes after installing a plugin?',
        body: 'Deploy it to a node. Plugins that serve HTTP also need a published domain before visitors can open them. Policy plugins must be assigned to the services they protect.'
      },
      pluginAttention: {
        title: 'What does Needs Attention mean for a plugin?',
        body: 'The plugin is not deployed, has no published domain yet, or is not running properly. Open its details to see the next step.'
      },
      pluginRepositories: {
        title: 'What are plugin repositories for?',
        body: 'They are the sources of the marketplace. After you add a Git repository and refresh it, its plugins appear in the marketplace. Adding a repository installs nothing. Check the source and permissions before installing a plugin.'
      }
    },
    glossaryPlaceholder: 'Find a term or feature',
    glossaryCount: '{count} matching entry | {count} matching entries',
    glossaryEmpty: 'No matching entries. Try “certificate”, “relay” or “backup”.',
    glossaryTitle: 'Key Concepts in Plain Language',
    glossaryDesc: 'Look up a feature, see an example and find where to use it.',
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
