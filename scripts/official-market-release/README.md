# Official market release gate

`run.ps1` is the single network-enabled acceptance entry point for every
plugin in the signed official index. It resolves and validates
`official-market.lock`, downloads each immutable signed package blob, safely
extracts and validates every declared artifact, performs each published RPC
executable handshake in an isolated networkless container. Source-repository
tests and builds remain the publisher's CI responsibility and are not
duplicated here.

```powershell
pwsh -File scripts/official-market-release/run.ps1
```

For a provisioned release policy, pass `-OfficialLock <path>` or set
`PANEL_OFFICIAL_MARKET_LOCK_FILE`. The script snapshots that policy and
uses the snapshot for the branch check and every package check.

The script does not stop at an individual plugin or runtime failure. Its final
JSON contains every signed-index package result, the resolved market and source
OIDs, every batch step, and the complete failure list. It exits nonzero when
any item fails or when the tracked branch moves during the run. Ordinary Go
tests remain offline and never call this script or fetch an official
repository.

## Roll out post-quantum signing

Upgrade the hosts first. The upgraded verifier recognizes previously released
Ed25519 packages by their frozen digests. Current images bundle the publisher's
public trust lock. A deployment that provisions its own copy can mount it at the
absolute path set in `PANEL_OFFICIAL_MARKET_LOCK_FILE`. The
[`post_quantum_signer` configuration](../../TESTING.md#official-plugin-market)
identifies the ML-DSA-65 verification key.

After all hosts that consume the official market have been upgraded and configured,
the publisher can sign and publish new packages with that policy. Verify catalog
refresh, installation, and activation in isolation before publishing. If market
signature verification fails, check the deployed trust lock and release source.
The control plane retains the last verified market snapshot.

## Replay the post-quantum migration

Capture the frozen market Git repository with branch `official-market`, its
signed package archives, and a Linux amd64 control-plane binary from
`7244a87ba9df926fbbeac8cae1b02ea0bcc93f98`. The frozen catalog used for the
migration is Git commit `80e13ff74d1473954120a66196db22e64f204a73`. The gate
above can retain the downloaded `<plugin-id>.nrepkg` files with `-KeepCheckout`.

Build the current control plane and plugin validator for Linux amd64 with
`CGO_ENABLED=0`. Generate a signed candidate from the chosen plugin commit
using the isolated procedure in the plugin repository's `release/README.md`.
Keep the candidate directory, including `blobs`, `packages`, and the signed
index, and keep its public trust lock.

While the isolated signing key is available, generate the negative market
fixture from the candidate and the frozen checkout's `provenance.json`.
The command uses the provider's configured key environment. The fixture
contains a newly signed catalog which attempts to reuse the frozen DoH version.

```sh
python3 tests/official-market/pqc-frozen-version-fixture.py \
  "$isolated_provider" "$frozen_provenance" "$candidate" "$reused_version_market"
```

Run the following inside a Linux amd64 container started with
`--network none --add-host github.com:127.0.0.1`. Mount the inputs and the
repository read-only. Use an image containing Python, Git, and OpenSSL, such
as `golang:1.27.4-trixie`. The script serves the candidate and frozen Git
repositories over loopback TLS and exercises the normal panel API.

```sh
python3 tests/official-market/pqc-market-e2e.py \
  --legacy-control "$old_control" --control "$new_control" --validator "$new_validator" \
  --legacy-lock "$frozen_trust_lock" --trust-lock "$candidate_trust_lock" \
  --frozen-git "$frozen_git_directory" --frozen-blobs "$frozen_package_directory" \
  --candidate "$candidate" --reused-market "$reused_version_market"
```

Use `official-market.lock` from the legacy control-plane commit for the old host.
Extract any copied candidate archive inside Linux to preserve package modes.
The replay loads DoH through both an upgrade and a fresh install, validates
all candidate packages, and checks rejection and recovery with the same
artifacts and public policy.
