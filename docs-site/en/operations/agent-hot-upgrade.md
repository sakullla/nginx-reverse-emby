---
description: Zero-downtime hot upgrades for standalone Linux amd64/arm64 Agents via FD handoff, plus manual upgrade paths for clearing needs_upgrade version gates.
---

# Standalone Agent Hot Upgrade

`hot_upgrade` applies only to standalone `nre-agent` binaries advertising self-update capability. The embedded `local` Agent upgrades with the control-plane container image. Full listener/packet FD handoff is currently supported on:

- `linux/amd64` (version policy platform: `linux-amd64`)
- `linux/arm64` (version policy platform: `linux-arm64`)

Non-Linux platforms or unsupported architectures are rejected cleanly in preflight without falling back to disruptive restarts.

::: tip Clearing Service Center `needs_upgrade` Gates
Version policy and package delivery remain active even while a remote Agent is gated (`config_blocked: "needs_upgrade"`). Pushing a new Linux version policy upgrades the node with zero downtime; alternatively, run `join-agent.sh repair-systemd` on Linux or replace binaries from `/panel-api/public/agent-assets/` on macOS/Windows. See [Service Center Upgrade Guide](./upgrade-service-center.md#upgrading-remote-agents).
:::

## Updating only the panel

Compare the per-platform Agent manifest SHA-256 values in both images before replacing the panel. When a policy has no explicit package for the platform, heartbeats offer the bundled binary. A new digest can trigger automatic replacement on remote agents even when their target version and service configuration stay the same.

For a panel-only rollout, verify each policy and running digest first. If the agents already match the existing bundled assets, preserve the old container's entire `/opt/nginx-reverse-emby/panel/public/agent-assets` directory, including compressed binaries and manifests. Mount it read-only at the same path in the new container. Use the configured path if you set `NRE_PUBLIC_AGENT_ASSETS_DIR`. Check explicit policy packages separately. Confirm each remote digest still matches the offered package and plan for possible agent upgrades before removing the mount.

## Package Staging & Generation Handoff

1. The control plane bundles platform binaries in `/panel-api/public/agent-assets/`. Setting a Version Policy with an empty `packages` list selects the matching bundled binary and generates full `version_package_meta` (URL, SHA-256, platform, filename, size).
2. The Agent stages and verifies packages asynchronously via a single-flight coordinator without blocking periodic heartbeats or consuming apply lease time.
3. Once verified ready, the parent launches the child binary bound to the target revision/generation, transfers stream and packet FD authority cleanly, and drains old sessions per `drain_timeout`.
4. On any child readiness, authority, or identity failure, the parent keeps serving the last-known-good generation and restores the previous binary pointer.

## Automatic Package Garbage Collection

After activation (and before staging new packages), the Agent automatically prunes unreferenced packages in `updates/packages/` older than 24 hours while preserving `current.json`, `previous.json`, any binary currently running/draining in Linux `/proc`, and in-flight staged packages.

## Rollout Checklist

1. Verify target node platform/arch, current package SHA-256, capabilities, and recent heartbeat under **Nodes**.
2. Confirm the target binary exists in public agent assets and verify `version_package_meta`.
3. Update the node's `desired_version` (returns a `202` operation).
4. Monitor operation `status_url`, Agent revision status, and `nre_hot_restart_upgrade_total`.
5. Confirm revision is `applied` and drain completed (`drained` or `forced`).
