---
description: Join and manage remote Linux, macOS, and Windows Agent nodes — including one-line PowerShell installation (/join-agent.ps1), NAT support, PKI pinning, and uninstallation.
---

# Agent Nodes (Linux / macOS / Windows)

Agents execute Web Services, Port Services, Relay listeners, and Agent-scoped plugins. Each control-plane container includes an embedded `local` Agent; to scale across additional servers, join remote Agents from **Nodes → Join Agent**.

The **Nodes** list displays each node's online status, `services_count` (Web / Port services), and upgrade status; clicking a node opens its detail page showing **Services on this node** (entry and service-side roles), runtime logs, DDNS, and metrics.

::: warning Agent Protocol v2 Version Gate (`needs_upgrade`)
Remote Agents must report the `service_snapshot_v2` capability to receive Service Center snapshots. Older Agents show a **Needs upgrade** (`config_blocked: "needs_upgrade"`) badge: the control plane holds new revisions while the node continues running its last applied config. Upgrading the Agent clears the gate immediately.
:::

Agents always initiate outbound connections to the control plane, so servers behind NAT or strict inbound firewalls require zero open management ports.

![Agent Nodes List](/screenshots/panel-agents.png)

## Lock a remote agent version

Under **Nodes → Edit Node**, turn on **Lock version** and save. The panel stops sending new agent binaries to this node. Service configuration continues to sync. The embedded agent updates with the panel and has no lock switch.

- The lock uses the full SHA-256 digest of the running executable. If the switch is disabled, wait for the node to report its package. If the executable changes while you edit, reopen the dialog to review it.
- Nodes pinned to a named version keep their existing policy. The panel pauses updates if the package is missing, targets a different platform, or the locked executable was replaced manually.
- To follow the panel again, turn off the switch and choose **Save and unlock**. If the package differs, the node downloads the new binary and performs a hot restart.

The node details and Telegram card show a short package digest because the original installation label can outlive a hot restart. When all remote nodes follow the panel and run the same package, the card shows the shared digest once.

## Downloading through a relay

When a node sends heartbeats reliably but downloads slowly, choose a single [Relay](./relay.md) on another node that has a better connection to the panel.

1. Enable a standalone Relay listener. Check that the slow node can reach its advertised address and port and that the relay can reach the panel.
2. Open **Nodes → Edit node → Download relay**, search by node, listener name or address, and save. The picker excludes listeners managed by services.
3. New downloads use the selection after the next successful heartbeat. Clear the selection to connect directly.

The relay handles plugins, datasets and Agent updates from the panel. Heartbeats, commands, service traffic and third-party downloads keep their existing routes. Authenticated downloads require HTTPS or the encrypted control tunnel. On plain HTTP only public Agent assets can use the relay. Package digest checks still apply.

When using the control tunnel, the Agent downloads plugins over a separate encrypted connection. For full plugin downloads of at least 512 KiB, the panel and Agent negotiate gzip compression. Interrupted transfers resume at the saved offset in the uncompressed file. The Agent verifies the complete file before applying it. Docker image pulls still use Docker’s own proxy and registry settings.

If the relay connection fails, the Agent retries directly and skips the relay for 30 seconds. HTTP errors, invalid resume ranges and failed integrity checks remain errors. Disabling the listener temporarily restores direct downloads. Deleting the listener or its node clears the selection.

## Linux (`amd64` / `arm64`)

Copy the command with a one-time enrollment token from **Nodes → Join Agent → Linux**:

![Join Agent](/screenshots/panel-join-agent.png)

```bash
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
  --register-token '<one-time-enrollment-token>' \
  --install-systemd
```

For NAT / edge servers, add a descriptive name and tags:

```bash
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
  --register-token '<one-time-enrollment-token>' \
  --agent-name nat-edge-01 \
  --tags nat,edge \
  --install-systemd
```

The systemd installer automatically prepares the cgroup v2 subtree used by the built-in Linux plugin sandbox — no bubblewrap, Docker, or external sidecars are required for Agent plugins.

## macOS (`amd64` / `arm64`)

```bash
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
  --register-token '<one-time-enrollment-token>' \
  --install-launchd
```

## Windows (`amd64` / `arm64`) — PowerShell One-Liner

The Docker image prebuilds `nre-agent.exe` (`windows/amd64` and `windows/arm64`) along with `.manifest.json` integrity manifests into `panel/public/agent-assets/`, and the control plane serves `/join-agent.ps1` (also reachable at `/panel-api/public/join-agent.ps1` and `/api/public/join-agent.ps1`).

Open **Nodes → Join Agent → Windows** to copy the ready-to-run PowerShell command (compatible with Windows PowerShell 5.1 and PowerShell 7+):

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
```

When authenticated PKI enrollment with a pinned CA fingerprint is active, the panel automatically includes `-MasterUrl` and `-ControlCaSha256`:

```powershell
& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -MasterUrl 'https://panel.example.com' -ControlCaSha256 '<ca_sha256>' -RegisterToken '<one-time-enrollment-token>' -InstallService
```

### What `join-agent.ps1` Does

- Detects `amd64` or `arm64` automatically, downloads `nre-agent.exe` and its `.manifest.json`, and verifies exact file size and SHA-256 digest before installing.
- Supports one-time PKI enrollment tokens (generating a local ECDSA P-256 private key and PKCS#10 CSR in pure .NET) as well as `-FixedRegisterToken` for legacy reusable master tokens.
- Applies restricted Windows ACLs to configuration and PKI directories (default install dir: `%ProgramData%\nre-agent` when elevated, `%LOCALAPPDATA%\nre-agent` otherwise).
- `-InstallService` installs and starts a background service (using NSSM if present, otherwise a native Windows Scheduled Task named `NRE-Agent`); pass `-InstallTask` to explicitly use the Scheduled Task.

### Key `join-agent.ps1` Parameters

| Parameter | Description |
| --- | --- |
| `-RegisterToken` | Required. One-time PKI enrollment token or legacy master register token |
| `-MasterUrl` | Control-plane URL (auto-populated when served by the panel) |
| `-ControlUrl` / `-ControlCaSha256` | Dedicated Agent HTTPS control origin and trusted CA SHA-256 fingerprint |
| `-ControlTransportMode` | Control transport policy (`compat` or `strict`) |
| `-AgentName` / `-Tags` / `-DataDir` | Display name (defaults to hostname), comma-separated tags, install directory |
| `-FixedRegisterToken` | Use legacy reusable `MASTER_REGISTER_TOKEN` (without Relay mTLS) |
| `-ForcePkiReenroll` | Re-enroll tunnel certificate using a bound recovery token |
| `-InstallService` / `-InstallTask` | Install and start background service / Scheduled Task |
| `-Uninstall` | Stop and remove the local Windows Agent runtime |

## Authenticated PKI Control Channel & Re-Enrollment

For deployments using a dedicated Agent TLS control listener (`NRE_AGENT_CONTROL_LISTEN`) or Internal PKI auto-migration:

```bash
curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sudo sh -s -- \
  --master-url https://panel.example.com \
  --register-token '<one-time-enrollment-token>' \
  --control-url https://agent-control.example.com:8444 \
  --control-ca-sha256 '<ca_sha256>' \
  --control-transport-mode strict \
  --install-systemd
```

To recover an existing Agent's PKI identity, mint a bound re-enrollment token in **Advanced → Internal PKI** and run the join script against the original data directory with `--force-pki-reenroll` (Linux/macOS) or `-ForcePkiReenroll` (Windows).

## Upgrading Remote Agents {#upgrading-remote-agents}

When a remote node shows **Needs upgrade** (`config_blocked: "needs_upgrade"`) or you want to roll out a newer Agent build:

- **Linux (`systemd`)**: Run the repair/upgrade command to update the binary in place while keeping the existing data directory and node identity:
  ```bash
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sudo sh -s -- repair-systemd
  ```
  Linux `amd64`/`arm64` nodes also support zero-downtime upgrades via Version Policies — see [Standalone Agent Hot Upgrade](../operations/agent-hot-upgrade.md).
- **macOS / Windows**: Download the latest platform binary and `.manifest.json` from `/panel-api/public/agent-assets/`, verify SHA-256, replace `nre-agent` / `nre-agent.exe`, and restart the launchd / Windows service or scheduled task.

Once upgraded, the Agent advertises `service_snapshot_v2` on its next heartbeat and immediately syncs pending Service Center revisions.

## Bulk Actions & Uninstallation

The **Nodes** page supports multi-select bulk actions (with per-node partial-failure reporting).

- **Linux / macOS uninstall**:
  ```bash
  /usr/local/bin/nginx-reverse-emby-agent-uninstall.sh
  # or remotely:
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- uninstall-agent
  ```
- **Windows uninstall**:
  ```powershell
  .\join-agent.ps1 -Uninstall
  ```

Uninstalling cleans up host files and services; delete the node entry from the panel afterward if it is permanently retired.
