---
description: "Learn the unified Service Center: managing Web and Port services together, status semantics, detail tabs, entry cutovers (replace / parallel), and shared-resource protection on delete."
---

# Service Center Overview

Open **Services** (`/services`) and find an app by address or name. Each service records how visitors get in, where their traffic goes and which certificates, nodes and policies apply. Return to the same service to change its settings.

| Goal | Next step |
| --- | --- |
| Start with a fresh installation | [Publish a service](../getting-started/quickstart.md) |
| Open an app over HTTPS | [Websites](./services-web.md) or [media libraries](./emby-jellyfin.md) |
| Let a game or another client connect | [Port forwarding and protocols](./services-port.md) |
| Investigate an outage | [Troubleshoot by symptom](../operations/troubleshooting.md) |
| Tune more options | [Fields and limits](./services-advanced.md) |

## List View & Daily Operations

Open **Services** in the left sidebar (or **Services** in the mobile bottom bar):

- **Kind Segments**: Switch between **All / Web / Port** with total counts independent of active filters.
- **Search & Filters**: Search by name, domain, port, backend, or Service ID; filter by **Node**, **Status**, and **Tag**, and sort by last updated, ID, name, or status.
- **Card / Table Toggle & Pagination**: Card view surfaces entry URL, path summary, status, certificate expiry, and traffic at a glance; Table view scales to dense fleets.
- **Batch Mode**: Multi-select services to **Enable**, **Disable**, or **Delete** in one action (`POST /api/services/batch`).
- **Guided Empty State**: Fresh workspaces show example cards for both **Publish a Website** and **Forward a Port** that launch the wizard pre-selected.

![Service Center List](/screenshots/panel-services-list.png)

::: tip Legacy Bookmarks
Legacy bookmarks `/rules` and `/l4` automatically redirect to `/services?kind=web` and `/services?kind=port`.
:::

## Service Status Semantics

The Service Center strictly separates "saved", "applied on nodes", "certificate/probe health", and "external client reachability":

| Status (`status`) | UI Label | Meaning |
| --- | --- | --- |
| `active` | Active | Every involved node applied the required revision and the HTTPS certificate (when applicable) is ready |
| `pending` | Pending | Configuration is saved and a revision was created; waiting for nodes to apply or for ACME certificate issuance |
| `degraded` | Degraded | Partially applied or a dependency/probe needs attention (e.g., in-flight cutover, failed probe, or certificate preparing) |
| `failed` | Failed | Apply failed on a node or a critical dependency errored; last-known-good config stays running and **Retry** is available |
| `disabled` | Disabled | Service is disabled; agents do not serve its entry |
| `blocked` | Needs upgrade | One or more remote nodes lack the `service_snapshot_v2` capability or are offline; changes are held while the node keeps its last applied config |
| `deleting` | Deleting | Removal was dispatched and is waiting for all involved nodes to apply (offline nodes keep the service visible as Deleting) |

## Service Detail Tabs

Open any service (`/services/:id`) to access six focused tabs:

1. **Overview**:
   - **Topology Diagram**: Visualizes Client → Entry Node → (optional Relay / Service Node) → Backend(s).
   - **Access Address & Verification**: Open or copy the public URL, or copy client verification commands (`nc` / client hints) for Port Services.
   - **Node Apply Progress**: Per-node `required_revision` vs. `applied_revision` and role (`entry`, `previous_entry`, `relay`, `retiring`).
   - **System Checks**: Apply, certificate, reachability probe, path, and cutover checks — each with check **location** and **timestamp**. Probes are marked **Stale** when a node goes offline or the configuration changes.
   - **Client Access Confirmation (`client_check`)**: Record your own real-client verification separately from node-side system probes; automatically flagged as stale after config edits.
2. **Settings**:
   - Collapsible topic groups (Basic & Nodes, Access & Security, Request & Response, Performance & Protocol, Upstream & Timeouts, Routing & Relay, Policy & Logging).
   - Groups diverging from defaults display a **Customized** badge and summary. Clicking **Review Diff & Save** opens a structured change diff before committing.
3. **Traffic**: Displays `service`-scoped traffic trends with clear scope labeling; unknown/disabled collection is shown explicitly rather than faking `0`.
4. **Logs**: Reuses the Logs Center component pre-filtered to this `service_id`.
5. **Diagnostics**: Dispatches live diagnostics (`POST /api/services/{id}/diagnose`) to the entry node for Web services and TCP Port services.
6. **Related**: Lists linked nodes, certificates, managed/shared Relay listeners, Egress Profile, and bound WASM plugin policies with direct links.

![Service Detail Overview and Topology](/screenshots/panel-service-detail.png)

![Service Advanced Settings](/screenshots/panel-service-settings.png)

## Editing & Entry Cutover

- **Zero-disruption metadata edits**: Updating `name`, `tags`, or `client_check` never allocates a revision, reloads listeners, or re-issues certificates.
- **Same-node entry edits**: Changing domain, port, or protocol on the same entry node applies atomically in one revision.
- **Cross-node entry moves**: Changing `entry_agent_id` supports two `cutover_mode` strategies:
  - **Automatic Replace (`replace`, default)**: Deploys the new entry on the target node first (and waits for HTTPS certificate readiness). Once live, the old entry is automatically retired. If the new entry fails, the old entry keeps serving.
  - **Smooth Cutover (`parallel`, advanced option)**: Keeps old and new entries running simultaneously while you move DNS and verify from clients. Click **Complete Cutover** (`POST /api/services/{id}/cutover/complete`) to retire the old entry, or **Cancel Cutover** (`POST /api/services/{id}/cutover/cancel`) to revert.

## Safe Deletion & Shared Resource Protection

Before deleting, the confirmation dialog explicitly lists:

1. **Entries to Stop**: Public domains or ports that will close.
2. **Dedicated Resources to Clean Up**: Service-managed Relay listeners (`managed_by_service_id`) that are no longer referenced by any other service.
3. **Shared Resources Retained**: Shared Relay listeners, certificates, and nodes are always preserved with clear reasons so other services are unaffected.

Once confirmed, the service enters `deleting` until every involved node applies the removal. If a node is offline, the service stays `deleting` (with Retry available) rather than vanishing prematurely.
