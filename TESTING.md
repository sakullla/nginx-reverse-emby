# Test Policy

The isolated Shadowsocks capacity gate requires the plugin checkout with its
`capacity` test fixture. It opens 3000 simultaneous encrypted TCP connections,
checks every connection in three bidirectional rounds across an idle-poll
rollover, verifies a bulk-transfer hash, and checks socket reclamation. It does
not contact production nodes. Run on Linux with sufficient file descriptors:

```sh
cd go-agent
CGO_ENABLED=0 NRE_SS_PLUGIN_ROOT=/path/to/sakullla-plugins NRE_SS_CAPACITY=3000 \
  go test -exec 'sudo -n --preserve-env=NRE_SS_PLUGIN_ROOT,NRE_SS_CAPACITY --' -tags=integration,ssplugin -count=1 -timeout=5m \
  -run '^TestIntegrationRealShadowsocksManagedHostProcess$' -v ./internal/plugins/rpc
```

`NRE_SS_CAPACITY` accepts 3000 through 4096 and only controls this opt-in test.
The fixture reports peak host and plugin-tree RSS; these measurements are not a
bandwidth guarantee for a particular VPS.

For an explicit read-only Docker metadata diagnostic on an Agent, compile the
`go-agent/internal/plugins/dockerproxy` tests for that host and run
`TestLiveDockerProxyReadOnlyMetadata` with `NRE_DOCKER_APP_LIVE_IMAGES` containing
space-separated, already installed image references. It exercises the command
handler and real Docker daemon without pulling images or changing containers.
This is a test-only input; ordinary runs skip the diagnostic when it is unset.

Run tests by module. The fast commands are:

```sh
cd plugin-sdk && go test -p=16 -tags=fast -short -count=1 -timeout=30s ./...
cd go-agent && go test -p=16 -tags=fast -short -count=1 -timeout=30s ./cmd/nre-agent ./internal/app ./internal/control ./internal/core ./internal/generation ./internal/model ./internal/module ./internal/modules/certs ./internal/modules/channel ./internal/modules/ddns ./internal/modules/diagnostics ./internal/modules/egress ./internal/modules/hostmetrics ./internal/modules/http ./internal/modules/l4 ./internal/modules/relay ./internal/modules/relay/relayplan ./internal/modules/traffic/... ./internal/neterr ./internal/observability ./internal/plugins/dockerproxy ./internal/plugins/hostapi ./internal/plugins/network ./internal/plugins/policy ./internal/plugins/process ./internal/plugins/rpc ./internal/plugins/wasm ./pkg/acmeflow ./pkg/acmeflow/cloudflare
cd panel/backend-go && go test -p=16 -tags=fast -short -count=1 -timeout=30s ./cmd/nre-control-plane ./cmd/nre-plugin-validator ./internal/controlplane/config ./internal/controlplane/dependency ./internal/controlplane/embeddedassets ./internal/controlplane/http ./internal/controlplane/localagent ./internal/controlplane/marketplace ./internal/controlplane/observability ./internal/controlplane/pluginhost ./internal/controlplane/plugins ./internal/controlplane/service ./internal/controlplane/service/legacy ./internal/controlplane/service/servicecompile ./internal/controlplane/service/servicespec ./internal/controlplane/storage
cd panel/frontend && npm test
```

Run the affected Go module's complete untagged tier before release:

```sh
cd go-agent && go test -p=16 -count=1 -timeout=30s ./cmd/nre-agent ./internal/app ./internal/control ./internal/core ./internal/generation ./internal/model ./internal/module ./internal/modules/certs ./internal/modules/channel ./internal/modules/ddns ./internal/modules/diagnostics ./internal/modules/egress ./internal/modules/hostmetrics ./internal/modules/http ./internal/modules/l4 ./internal/modules/pki ./internal/modules/relay ./internal/modules/relay/relayplan ./internal/modules/traffic/... ./internal/neterr ./internal/observability ./internal/plugins/dockerproxy ./internal/plugins/hostapi ./internal/plugins/network ./internal/plugins/policy ./internal/plugins/process ./internal/plugins/rpc ./internal/plugins/wasm ./pkg/acmeflow ./pkg/acmeflow/cloudflare
cd panel/backend-go && go test -p=16 -count=1 -timeout=30s ./cmd/nre-control-plane ./cmd/nre-plugin-validator ./internal/controlplane/authz ./internal/controlplane/config ./internal/controlplane/coordinator ./internal/controlplane/dependency ./internal/controlplane/embeddedassets ./internal/controlplane/http ./internal/controlplane/localagent ./internal/controlplane/marketplace ./internal/controlplane/observability ./internal/controlplane/pluginhost ./internal/controlplane/plugins ./internal/controlplane/mcpserver ./internal/controlplane/revision ./internal/controlplane/service ./internal/controlplane/service/legacy ./internal/controlplane/service/servicecompile ./internal/controlplane/service/servicespec ./internal/controlplane/storage
```

Run the integration packages when changing persistence, certificate lifecycle, or process handoff:

```sh
cd go-agent && go test -p=16 -tags=integration -count=1 -timeout=30s -run '^TestIntegration' ./embedded ./internal/app ./internal/core ./internal/hotrestart ./internal/modules/certs ./internal/modules/diagnostics ./internal/modules/http ./internal/modules/l4 ./internal/modules/traffic ./internal/plugins/network ./internal/plugins/process ./pkg/acmeflow ./pkg/acmeflow/cloudflare
cd panel/backend-go && go test -p=16 -tags=integration -count=1 -timeout=30s -run '^TestIntegration' ./cmd/nre-control-plane ./internal/controlplane/coordinator ./internal/controlplane/revision ./internal/controlplane/storage
```

To compare HTTP health check overhead, run the following from the repository root on an idle machine. Use the same hardware and Go version for every run. The test uses two loopback origins, eight workers and 4000 requests per mode. It reports latency in microseconds, allocations per request, failures and peak probe concurrency. The test-only variable has no effect on the running agent.

```sh
for mode in off monitor isolate
do
  NRE_TEST_HEALTH_MODE="$mode" go -C go-agent test -tags=integration -v -count=1 -run '^TestIntegrationServiceHealthLoad$' ./internal/modules/http
done
```

The backend integration command requires a disposable PostgreSQL database in
addition to the ACME fixture documented below. Set `NRE_TEST_POSTGRES_DSN` to
that database before running the command. A missing DSN is a gate failure, not
a skipped success. Scheduled CI provisions the database automatically.

The frontend has one behavior suite rather than separate fast and full commands. The Go fast and full tiers use an explicit package manifest so packages with no canonical tests do not pay a test-binary link and startup cost. The `fast` tag also prevents full-tier SQLite and filesystem fixtures from being compiled into the fast binaries. The integration tier selects only packages that own canonical `integration`-tagged tests and uses the repository-wide `TestIntegration` prefix, avoiding a second run of unrelated unit packages.

Large compatibility matrices removed from the time-bounded tiers remain available for focused investigations with the `exhaustive` tag. They are not release gates and have no runtime SLA:

```sh
cd go-agent && go test -tags=exhaustive -count=1 ./...
cd panel/backend-go && go test -tags=exhaustive -count=1 ./...
cd panel/backend-go && go test -tags='exhaustive integration' -count=1 -run '^TestIntegration' ./internal/controlplane/storage
```

The canonical Go commands use 16 package workers so package compilation and execution overlap on developer and CI machines. Tests that own isolated temporary stores use `t.Parallel`; process environment, fixed-port, and shared router-state tests remain serial. On constrained machines, reduce `-p` to the logical CPU count; the package manifest, not oversubscription, is the primary speedup.

Go's `-timeout=30s` bounds each package's test binary. CI gives each fast, full, and integration test step 10 minutes overall so dependency downloads and compilation on a cold cache do not consume a 30-second shell timeout. The per-binary test timeout remains active on both cold and warm caches.

On Linux, run the full and integration tiers with `CGO_ENABLED=0`. Compilation runs as the invoking user. The test parent needs root privileges to allocate separate UIDs and isolate the sandboxed RPC children. Static binaries can run inside the isolated filesystem without a host dynamic loader.

- For untagged full tests, add `-exec 'sudo -n --'` to `go test`.
- For integration tests, add `-exec 'sudo -n --preserve-env=SSL_CERT_FILE,NRE_ACME_TEST_DIRECTORY_URL,NRE_ACME_TEST_MANAGEMENT_URL,NRE_ACME_TEST_CHALLTESTSRV_URL --'`. For the panel, append `,NRE_TEST_POSTGRES_DSN` to the variable list. Explicit names keep the fixture settings available on runners where sudo-rs ignores `-E`.

The fast tier needs neither sudo nor a sandbox. The SQLite-backed local revision and scoped-secret lifecycle fixtures belong to the full tier and are excluded from fast builds and short runs.

Both `.github/workflows/tests.yml` and the `Run Go release tests` step in `.github/workflows/docker-build.yml` run the full Go tier. Keep their static compilation and privileged test execution settings aligned when changing sandbox test requirements.

## Official Plugin Market

The official-market unit suite is offline. It verifies the frozen official
index and provenance, creates independently signed ML-DSA-65 fixtures, and
checks package digests, purpose binding, historical version reuse, signed
SDK provenance, and tamper rejection without contacting GitHub.

```sh
cd panel/backend-go
go test ./internal/controlplane/plugins/... -run 'Official|Frozen' -count=1
go test ./internal/controlplane/marketplace/... -count=1
```

The release acceptance command is intentionally separate and requires network
access. It resolves the current `official-market` branch through the repository
root policy file, validates the isolated checkout, and reports the exact Git OID
that was consumed:

```sh
cd panel/backend-go
go run ./cmd/nre-plugin-validator --official-lock ../../official-market.lock
```

Run that command only as an explicit release/integration gate. Ordinary unit and
short test tiers never fetch the official repository.

An authenticated deployment can supply an absolute official lock path via
`PANEL_OFFICIAL_MARKET_LOCK_FILE`. The optional `post_quantum_signer` object
binds a distinct `key_id` and `public_key` containing the canonical base64
encoding of the raw ML-DSA-65 verification key. Keep signing keys with
the publisher and use an isolated key for acceptance. A local release
fixture can be checked against its trusted lock before deployment.

```sh
go run ./cmd/nre-plugin-validator --official-trust-lock "$verifier_lock" --market "$market_directory/market.yaml"
go run ./cmd/nre-plugin-validator --official-trust-lock "$verifier_lock" --root "$package_directory" --id "$plugin_id" --version "$plugin_version" --sha256 "$package_sha256"
```

The complete official-market release gate has one network-enabled entry point:

```powershell
pwsh -File scripts/official-market-release/run.ps1
```

The script validates the signed packages and every declared artifact,
performs all published RPC handshakes in networkless containers, and aggregates
all package and runtime failures before returning. The Go tests themselves
never fetch a repository.

The script snapshots one trusted lock for both branch and package validation.
Pass `-OfficialLock <path>` or set `PANEL_OFFICIAL_MARKET_LOCK_FILE` to test a
provisioned ML-DSA policy. The default uses the repository-root lock. See the
[release gate instructions](scripts/official-market-release/README.md) for the
networkless cross-repository migration replay.

## Internal PKI Multi-Process E2E

The internal PKI harness is a third, standalone Go module. Its canonical entry point is identical on Windows and Linux and does not require a shell, WSL, Docker, or the local ACME fixture:

```sh
cd tests/internal-pki
go test -tags=integration -count=1 ./...
```

The harness builds the control-plane and agent integration-tag binaries, starts them below `t.TempDir()` on dynamically allocated loopback ports, and observes only public CLI, HTTP, listener, exit-status, and persisted-file boundaries. It owns the multi-process assertions for enrollment replay, remote/embedded identity separation, relay mTLS attacks and convergence, crash-safe generations, protected backup and migration, epoch fencing, cooperative single-active behavior, and the token-authenticated control-protocol boundary. Product binaries do not expose the harness clock or fault barriers in release builds.

The product binaries are built once in parallel per harness process and shared read-only by all scenarios; per-test data and processes remain isolated. This standalone multi-process acceptance suite is not part of the 10-second package-integration SLA because product compilation and real process convergence are intentional parts of its contract.

On POSIX systems, `scripts/test-internal-pki-e2e.sh` is only a convenience adapter: it resolves the repository root, changes to the standalone module, and `exec`s the canonical Go command. Windows runs the Go command directly. The scheduled and manually dispatched CI integration tier uses a separate Ubuntu job for this module; it is not added to the two-product-module matrix and does not share the Pebble Docker fixture.

Integration test names use the `TestInternalPKI` prefix. Before using a focused `-run` expression, confirm the intended name is present so a successful `no tests to run` result cannot be mistaken for coverage:

```sh
cd tests/internal-pki
go test -tags=integration -list '^TestInternalPKI' ./...
```

The production regression for a degraded PKI heartbeat with no revision update remains in `go-agent/internal/app/pki_sync_lifecycle_test.go`: it exercises App to SyncController to Runtime, closes the active relay listener and session, and preserves ordinary token-authenticated heartbeat and revision pull. The standalone E2E module treats that product-level regression as a dependency rather than importing or copying either product module's `internal` packages.

## Local ACME Fixture

Real ACME lifecycle tests use the test-only Pebble fixture in `scripts/acme-integration`. Start it before the Go integration tier:

```sh
docker compose -f scripts/acme-integration/docker-compose.yaml up -d --wait --wait-timeout 60
pebble_ca="${TMPDIR:-/tmp}/nre-pebble.minica.pem"
docker compose -f scripts/acme-integration/docker-compose.yaml cp pebble:/test/certs/pebble.minica.pem "$pebble_ca"
export SSL_CERT_FILE="$pebble_ca"
export NRE_ACME_TEST_DIRECTORY_URL=https://127.0.0.1:14000/dir
export NRE_ACME_TEST_MANAGEMENT_URL=https://127.0.0.1:15000
export NRE_ACME_TEST_CHALLTESTSRV_URL=http://127.0.0.1:8055
```

The fixture pins Pebble and `pebble-challtestsrv` to `v2.10.1`, advertises `default` and `shortlived` certificate profiles, and performs real challenge validation without production credentials. It does not mount repository runtime data. The three `NRE_ACME_TEST_*_URL` variables and `SSL_CERT_FILE` are integration-test inputs, not product runtime configuration.

Host ports default to `14000`, `15000`, and `8055` on `127.0.0.1`. Set the matching `NRE_ACME_TEST_DIRECTORY_PORT`, `NRE_ACME_TEST_MANAGEMENT_PORT`, or `NRE_ACME_TEST_CHALLTESTSRV_PORT` compose variable before startup when a port is occupied, and update the corresponding test URL. See `scripts/acme-integration/README.md` for the full fixture contract.

Always clean up the fixture, including after a failed test run:

```sh
docker compose -f scripts/acme-integration/docker-compose.yaml down --volumes --remove-orphans
```

The scheduled and manually dispatched CI integration tier performs the same start, health wait, test, and unconditional cleanup sequence. Fast and untagged full tests never start or require the fixture.

## What Belongs In The Fast Tier

- Pure transformations, validation, and state-machine invariants.
- Regression tests for a concrete failure mode.
- Service behavior using fakes or in-memory collaborators.
- Frontend tests that exercise a user action, request payload, navigation, or state transition.

## What Belongs In The Full Tier

- Cross-package lifecycle scenarios that use local fakes and temporary files.
- Tests that are meaningful without an external service or platform-specific build tag.

## What Belongs In The Integration Tier

- Real process handoff or listener lifecycle tests.
- Real certificate issuance, key generation, and durable certificate recovery.
- SQLite transaction, migration, concurrent writer, and restart scenarios.
- Cross-component browser behavior that cannot be expressed as a pure helper test.

Do not add tests that inspect source text with regular expressions, duplicate type or constant declarations, or assert implementation details without an observable contract. Prefer one scenario with all relevant assertions over many tests that repeat the same setup. Use channels, fake clocks, and explicit synchronization instead of sleeps.
