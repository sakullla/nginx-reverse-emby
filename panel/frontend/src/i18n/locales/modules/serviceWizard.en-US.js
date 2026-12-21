// Service publisher strings (en-US).
export default {
  serviceWizard: {
    pageTitle: 'Publish Service',
    pageDescription: 'Choose how people will connect, then review the addresses.',
    backToServices: 'Back to Services',
    exitConfirmTitle: 'Discard what you entered?',
    exitConfirmBody: 'No service is created if you leave now, and your inputs will not be saved.',
    exitStay: 'Keep Editing',
    exitLeave: 'Leave',
    guide: {
      appAddress: 'Where is the app running?',
      domain: 'Which domain should visitors use?',
      domainQuestion: 'Need a domain or help with DNS?',
      domainHelp: 'Use a domain you control. In your DNS provider’s settings, point its A or AAAA record to the public IP of {node}, or use a CNAME record for a hostname. Check the server console for its public address. Keep this page open and return when ready. Your entries will stay here.',
      dnsTarget: 'Entry host · verify the public address before using it',
      httpWarning: 'HTTP sends content and credentials without encryption. Use HTTPS to protect visitors.',
      appPort: 'Target host and port',
      host: 'Target host',
      port: 'App port',
      entryMachine: 'Which machine do visitors connect to?',
      appMachine: 'Which machine can reach the app?',
      localTarget: 'Make sure {node} can reach this address. Both localhost and 127.0.0.1 refer to that machine.',
      unknownMachine: 'Could not verify the selected machine. Check the connection or choose another.',
      options: 'More settings',
      webOptions: 'Name, extra addresses, plugin sources, HTTPS and advanced options',
      portOptions: 'Name, extra targets, bind address and advanced options',
      otherModes: 'Forward a range, route by domain or create a proxy',
      confirmLabel: 'After publishing',
      confirmWeb: 'Visitors to {access} will reach {target}.',
      confirmPort: 'Clients connect to {access}. Traffic goes to {target}.',
      autoHttps: 'Reuse a valid certificate or request one automatically. HTTPS needs a valid certificate.',
      listenScope: 'Listening on',
      allInterfaces: 'All IPv4 addresses on the entry machine. Check access in your firewall.',
      auth: 'Proxy authentication',
      password: 'Username and password required',
      noAuth: 'No authentication. Anyone who can connect to this port can use the proxy.',
      timeout: 'Publication status is unknown. Check the service list for this address before trying again.',
      checkList: 'Check services in a new tab'
    },
    actions: {
      confirmPublish: 'Publish',
      cancel: 'Cancel',
      refreshPreview: 'Recalculate',
      createService: 'Review & publish',
      creating: 'Publishing…',
      viewService: 'View Service',
      createAnother: 'Publish Another',
      backToList: 'Back to Services'
    },
    typeStep: {
      kindAria: 'Service type',
      webTitle: 'Website',
      webDescription: 'Open an app by domain',
      portTitle: 'Port Forwarding',
      portDescription: 'Connect a game or SSH',
      templatesHeading: 'Templates',
      templates: {
        webEmby: {
          title: 'Emby / Jellyfin Media Server',
          desc: 'Enables HTTPS redirect and playback acceleration.'
        },
        webNas: {
          title: 'NAS / Internal Web Panel',
          desc: 'Reverse-proxy an internal HTTP admin panel with automatic HTTPS certificate preparation.'
        },
        webSite: {
          title: 'Website / Blog / API',
          desc: 'Standard HTTPS website publishing with HTTP-to-HTTPS redirect and HTTP/3 options.'
        },
        webCustom: {
          title: 'Custom Web Service',
          desc: 'Start clean and fill in your backend URL and domain.'
        },
        portSsh: {
          title: 'SSH Remote Access (TCP)',
          desc: 'Expose an internal port 22 service via direct connection or automatic relay.'
        },
        portGameTcp: {
          title: 'Game Server (Single TCP Port)',
          desc: 'Example preset for Minecraft on TCP port 25565.'
        },
        portRange: {
          title: 'Continuous Port Range',
          desc: 'Forward up to 1,000 consecutive ports with offset or fixed backend port mapping.'
        },
        portDatabase: {
          title: 'Database (MySQL / PostgreSQL)',
          desc: 'Forward database port 3306 with automatic relay when crossing nodes.'
        },
        portTlsSni: {
          title: 'TLS SNI Multiplexing (Shared 443)',
          desc: 'Route TLS traffic by SNI hostname without terminating TLS, sharing port 443 across services.'
        },
        portProxy: {
          title: 'Proxy Entry (SOCKS / HTTP)',
          desc: 'Provide an authenticated SOCKS/HTTP proxy entry on the entry node.'
        }
      }
    },
    backendStep: {
      entryNodeLabel: 'Entry Node',
      entryNodeDesc: 'The public-facing node that clients connect to.',
      entryNodePlaceholder: 'Select entry node',
      serviceNodeLabel: 'Service Node',
      serviceNodeDesc: 'The node that reaches the backend. Leave empty to let the entry node reach it directly.',
      serviceNodeSameAsEntry: 'Same as entry node (direct)',
      localhostNoticeTitle: 'How localhost & private IPs work',
      localhostNoticeBody: 'Addresses like 127.0.0.1, localhost, or 192.168.x.x are resolved on the service node, never on the entry node itself.',
      nodeOfflineWarning: 'The selected node is currently offline and cannot apply changes immediately.',
      nodeNeedsUpgradeWarning: 'The selected node requires an upgrade to support service protocol v2. Changes are saved and apply once it is upgraded.',
      proxyNoBackendTitle: 'Proxy entries need no fixed backend',
      proxyNoBackendBody: 'Clients choose their destination through the proxy. Set the listening port and authentication.',
      nodeOnline: 'Online',
      nodeOffline: 'Offline',
      nodeNeedsUpgrade: 'Needs upgrade'
    },
    entryStep: {
      nameLabel: 'Service Name',
      nameDesc: 'Defaults to the domain or protocol and port.',
      namePlaceholderWeb: 'e.g. Emby Home Theater',
      namePlaceholderPort: 'e.g. Minecraft Server',
      portModeLabel: 'Access Mode',
      portModes: {
        single: 'Single Port',
        singleDesc: 'One public port to your backend',
        range: 'Port Range',
        rangeDesc: 'Up to 1,000 consecutive ports',
        tlsSni: 'TLS SNI Routing',
        tlsSniDesc: 'Share port 443 across services',
        proxy: 'Proxy Entry',
        proxyDesc: 'SOCKS / HTTP proxy, optional auth'
      }
    },
    composer: {
      typeTitle: 'What to publish',
      targetTitleWeb: 'Address and backend',
      targetTitlePort: 'Port and backend',
      nodesTitle: 'Nodes and path',
      nodesChange: 'Change',
      nodesDone: 'Done',
      routeOptions: 'Path options',
      nodesNone: 'No entry node selected yet',
      nodesVia: 'Served from {entry}, which reaches the backend directly',
      nodesViaRelay: 'Enters at {entry}; {service} reaches the backend (Relay)',
      nodesViaCustom: 'Enters at {entry} and follows a custom Relay path',
      moreTitle: 'More options',
      moreDesc: 'Name, tags, HTTPS redirect and advanced settings. All can be changed later.',
      moreHasError: 'More options contain something to fix',
      httpsTitle: 'HTTPS',
      httpsTipLabel: 'About HTTPS certificates',
      httpsAutoPrepare: 'A valid certificate for the domain is reused when available; otherwise one is issued with the configured HTTP-01 / DNS-01 method. A failed issuance never silently falls back to HTTP.',
      httpOnlyHint: 'The address uses http:// and needs no certificate. Switch it to https:// for HTTPS redirect and HTTP/3.',
      advancedTitle: 'Advanced settings',
      summaryTitle: 'Publish summary',
      incompleteTitle: 'Still needed',
      fixTitle: 'Fix first',
      compactIncomplete: '{count} item(s) still needed',
      compactErrors: '{count} issue(s) to fix',
      compactLoading: 'Calculating…',
      compactReady: 'Ready: {address}',
      missing: {
        entryNode: 'Entry node',
        backendUrl: 'App address',
        pluginProvider: 'Plugin instance and provider',
        frontendUrl: 'Domain',
        listenPort: 'Public port',
        portBackend: 'App host and port',
        sniHosts: 'SNI hostnames (or default fallback)',
        listenPortEnd: 'End port'
      },
      summary: {
        address: 'Address',
        backend: 'Backend',
        route: 'Request path',
        direct: 'Direct',
        relay: 'Relay',
        routeDirect: '{entry} → backend',
        routeRelay: '{entry} → {service} → backend',
        certPending: 'Shown after the plan is calculated'
      }
    },
    confirmStep: {
      loadingTitle: 'Calculating path and certificate…',
      errorTitle: 'Fix these issues before publishing',
      networkErrorTitle: 'Preview request failed',
      readyBannerTitle: 'Plan checked — ready to publish',
      backendsProxy: 'Dynamic proxy (no fixed backend)',
      dialNodeLabel: 'Node reaching the backend',
      udpUndeterminedTitle: 'UDP reachability cannot be probed automatically',
      udpUndeterminedBody: 'The direct path is used by default. If the entry node cannot reach the backend, choose Relay under "Nodes and path".',
      planListenerTitle: 'Relay listener',
      listenerSharedYes: 'Shared listener (kept as-is)',
      listenerSharedNo: 'Dedicated to this service',
      listenerActions: {
        create: 'Create new managed listener',
        reuse_dedicated: 'Reuse dedicated listener',
        reuse_shared: 'Reuse existing shared listener',
        explicit: 'Use selected listener'
      },
      planCertTitle: 'HTTPS certificate',
      certActions: {
        reuse: 'Reuse existing certificate',
        issue: 'Issue new certificate'
      },
      warningsTitle: 'Warnings',
      noListenerNeeded: 'The entry node reaches the backend directly; no Relay listener is needed.'
    },
    progressStep: {
      submittingTitle: 'Saving and dispatching service…',
      submittingBody: 'Persisting the service and allocating node revisions.',
      acceptedTitle: 'Service saved — waiting for nodes to apply',
      activeTitle: 'Service is live',
      blockedTitle: 'Service saved — waiting for node upgrade',
      degradedTitle: 'Service saved with warnings',
      failedTitle: 'Service publication failed',
      pollingHint: 'This page refreshes the status automatically.',
      serviceIdLabel: 'Service ID',
      accessUrlLabel: 'Access Address',
      operationLabel: 'Operation',
      nodesTitle: 'Node Apply Progress',
      nodeApplied: 'Applied',
      nodePending: 'Pending',
      nodeBlocked: 'Needs upgrade',
      nodeOffline: 'Offline',
      nodeFailed: 'Failed',
      nextStepsTitle: 'Next steps',
      verifyCommandLabel: 'Verify command (run from an external client)',
      portVerifyBody: 'Allow the port in the entry node firewall / security group, then verify from a client (e.g. nc / ssh / game client to {target}).',
      firewallWebBody: 'Point the domain to the entry node and allow ports 80 / 443 in its firewall or security group.',
      certHintBody: 'New certificates need DNS pointing to the entry node and a reachable validation port. Track issuance or retry from Service Details.',
      backToConfirm: 'Back to the form',
      timeline: {
        aria: 'Live publish progress',
        saved: 'Configuration saved',
        savedDesc: 'Saved to the control plane and queued for delivery',
        nodes: 'Applied on nodes',
        nodesDone: 'All required nodes have applied the latest configuration',
        nodesWaiting: 'Waiting for entry and relay nodes to apply…',
        nodesBlocked: 'A node is offline or needs an upgrade; delivery will resume automatically',
        nodesFailed: 'Node apply failed — check the error below',
        cert: 'HTTPS certificate ready',
        certDone: 'HTTPS certificate is active and ready',
        certSkipped: 'No HTTPS certificate required for this entry',
        certWaiting: 'Preparing or issuing HTTPS certificate…',
        certFailed: 'Certificate issuance failed — verify DNS and validation ports, then retry',
        ready: 'Ready for access',
        readyDone: 'Configuration and entry are ready — try opening or connecting now',
        readyWaiting: 'Available once the previous steps complete',
        readyBlocked: 'Blocked by an earlier step — resolve it to finish publishing',
        retrying: 'Retrying…',
        retryAction: 'Retry now',
        copyFirewall: 'Copy firewall command',
        editService: 'Edit configuration'
      }
    },
    validation: {
      frontendUrlRequired: 'Enter a valid http:// or https:// address',
      backendUrlRequired: 'Enter a valid http:// or https:// backend URL',
      portRequired: 'Enter a port between 1 and 65535',
      portRangeInvalid: 'End port must be >= start port and span at most 1,000 ports',
      udpSniUnsupported: 'TLS SNI routing is only supported for TCP',
      proxyTcpUdpUnsupported: 'Proxy entry does not support TCP + UDP together; choose TCP or UDP instead',
      portBackendRequired: 'Add at least one valid backend host and port (1-65535)',
      proxyAuthUsernameRequired: 'Username is required when proxy authentication is enabled'
    },
    workbench: {
      requiredAria: 'Required settings',
      confirmCreateTitle: 'Confirm publishing',
      confirmCreateSubtitle: 'Check the summary, then publish. Progress on each node shows next.',
      confirmHighRiskBadge: 'Traffic impact',
      confirmMetaOnlyBadge: 'Zero downtime',
      confirmPreviewCert: 'HTTPS Certificate',
      confirmPreviewRelay: 'Auto Relay',
      collapseAll: 'Collapse all',
      createTitle: 'Publish New Service',
      cloneTitle: 'Duplicate Service',
      editTitle: 'Edit Service',
      cloneNotice: 'Non-conflicting settings were copied. Set a new domain or port before publishing.',
      cloneNameSuffix: ' (Copy)',
      discardTitle: 'Discard unsaved changes?',
      discardBody: 'Your current edits will be lost if you close now.',
      presetLabel: 'Optional presets',
      presetApplied: 'Applied "{name}" preset: {summary}',
      presetReset: 'Clear preset',
      presetHighlights: {
        webEmby: 'HTTPS redirect + Rillight streaming acceleration',
        webNas: 'HTTPS redirect + automatic HTTPS certificate',
        webSite: 'HTTPS redirect + standard web reverse proxy'
      },
      quickPortsLabel: 'Quick port presets',
      quickPorts: {
        ssh: 'SSH (22)',
        game: 'Game (25565)',
        database: 'Database (3306)'
      },
      crossNodeToggle: 'Use another machine to reach the app',
      crossNodeHint: 'Choose a machine that can reach the app. Routing is automatic.',
      httpsAutoNotice: 'Reuses a matching certificate when available, or issues one automatically; never silently falls back to HTTP.',
      previewBar: {
        aria: 'Live traffic path preview',
        entryPlaceholderWeb: 'Enter public domain',
        entryPlaceholderPort: 'Enter public port',
        backendPlaceholder: 'Enter backend target',
        singleNode: 'Direct',
        autoRelay: 'Via {entry} → {service}',
        customRelay: 'Custom {hops}-hop relay',
        checkingHint: 'Checking conflicts & certificate…',
        certReuseHint: 'Reuses existing certificate ({domain})',
        certIssueHint: 'Will auto-issue certificate ({domain})',
        conflictHint: 'Conflict detected: {message}',
        httpsRedirectBadge: 'HTTP→HTTPS',
        authBadge: 'Auth',
        proxyEntryTarget: 'Dynamic proxy destination'
      },
      result: {
        detailsToggle: 'Show dispatch details',
        detailsHide: 'Hide dispatch details',
        done: 'Done'
      },
      portModeSwitch: {
        confirmPrompt: '"{mode}" does not support {protocol}. Switching keeps your port settings and changes the protocol to TCP. Continue?',
        confirmAction: 'Switch to TCP & continue',
        cancelAction: 'Keep current mode',
        undoAction: 'Undo',
        incompatibleNotice: 'Switched to "{mode}" ({protocol} is not supported); your port settings were kept and protocol was set to TCP.',
        tcpUdpHint: 'Listens and forwards both TCP and UDP together without creating duplicate services.'
      },
      preflight: {
        title: 'Live preflight checks (optional, never blocks saving)',
        testBackend: 'Test backend',
        testingBackend: 'Testing backend…',
        checkDns: 'Check domain DNS',
        checkingDns: 'Checking DNS…',
        runAll: 'Run preflight',
        staleHint: 'Inputs changed since the last check. Run again to refresh.',
        nonBlockingNote: 'You can still save and publish even if preflight fails (for example, if the backend starts later or DNS is still propagating).',
        backendReachable: 'Backend reachable ({node} · {latency}ms{http})',
        backendReachableTcpUdp: 'Backend TCP side reachable ({node} · {latency}ms; UDP is connectionless)',
        backendUnreachable: 'Backend unreachable ({node}): {reason}',
        backendUnsupported: 'Backend note ({node}): {reason}',
        backendUntested: 'Backend check inconclusive ({node}): {reason}',
        tlsDetailToggle: 'Show TLS error details',
        reasons: {
          connection_refused: 'Connection refused by backend host/port; confirm the backend service is listening.',
          timeout: 'Probe timed out waiting for the backend to respond.',
          dns_failed: 'Target node could not resolve the backend hostname.',
          tls_error: 'TLS verification or handshake failed when connecting to the backend; check upstream TLS settings or certificate.',
          probe_unavailable: 'Probe could not be dispatched to the target node right now.',
          unreachable: 'Target node could not reach the backend address.',
          agent_offline: 'Target node is offline; cannot probe backend reachability right now.',
          udp_connectionless: 'UDP is connectionless and cannot verify application liveness with a handshake; target host and port format are valid.',
          proxy_mode: 'Proxy entry forwards dynamically to client-requested destinations and has no fixed backend to probe.',
          plugin_backend: 'Plugin provider backend runs inside the agent plugin runtime and does not require a network probe.',
          invalid_target: 'Provide a valid backend address and port before running a reachability test.'
        },
        dnsMatched: 'Domain {domain} resolves to the entry node',
        dnsMismatch: 'Domain {domain} resolves to {resolved}, which does not match entry node {expected}',
        dnsUnresolved: 'Domain {domain} does not resolve yet',
        dnsEntryIpUnknown: 'Domain {domain} resolves to {resolved}; entry node reported no public IP to compare against',
        dnsIpLiteral: 'Direct IP address entry — no DNS record required',
        dnsTimeout: 'DNS lookup timed out. Retry or save without waiting.',
        dnsInvalidDomain: 'Enter a valid website URL or domain name before checking DNS.',
        dnsSuggestedRecord: 'Suggested {type} record target',
        dnsNoExpectedIp: 'The entry node has not reported a public IP; check your server public IP and add an A/AAAA record.',
        firewallTitleWindows: 'Windows Defender Firewall reminder (Windows entry node)',
        firewallTitleLinux: 'Linux firewall reminder',
        firewallDesc: 'If external clients cannot connect, allow the inbound port on the entry node:',
        requestFailed: 'Preflight request failed. You can retry or continue saving.'
      }
    }
  }
}
