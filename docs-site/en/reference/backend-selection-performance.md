# Backend Selection & DNS Cache Performance

This engineering note documents optimizations on the Go Agent's shared backend selection path used across HTTP, L4, and Relay forwarding, preserving existing interfaces with no new configuration flags.

## Implementation Changes

- `backends_dns.go` handles DNS resolution, caching, and in-flight coalescing per hostname. Waiters can cancel independently; if the originator cancels, remaining waiters re-initiate resolution. Distinct hostnames do not block each other, and the cache lock is not held during network lookups.
- Cached DNS entries are immutable internally, avoiding IP slice copies on cache hits while still returning an independent `Candidate` slice to callers. `Clone` copies only completed cache entries and never shares in-flight lookups.
- DNS TTL is measured from resolution completion. Stale-fallback windows also measure from completion; canceled lookups never return stale addresses. Responses with no usable IPs may still fall back within the existing stale window, and failures are not negatively cached.
- `backends_selection.go` consolidates round-robin, random, adaptive selection, and exploration. Round-robin fills the target slice directly, and exploration rotates on the per-request slice.
- Backend and IP selection share a stable comparator, eliminating string normalization and map lookups during sorting. Single-IP backends skip score snapshot creation.
- Observation summaries aggregate 24-hour buckets once and reuse snapshot scores; the previous scoring implementation is retained only in tests as an independent regression baseline.

## Verification

Go 1.27.0 on Linux amd64. The following checks passed:

```sh
cd go-agent
go test -race -count=1 -timeout=30s ./internal/model
go vet ./internal/model
go build ./cmd/nre-agent
go test -count=1 -timeout=30s ./internal/model ./internal/modules/http ./internal/modules/l4 ./internal/modules/relay
```

Eleven new tests cover concurrent coalescing, cancellation isolation, failure retry, cross-hostname isolation, TTL/stale windows, `Clone` isolation, randomized comparison against the previous scorer, round-robin/exploration rotation, and summary scoring consistency.

Running the root `TESTING.md` Agent fast-tier command passed 22 of 24 packages; `internal/plugins/process` and `internal/plugins/rpc` failed in the test container because UID ownership operations (`chown/lchown`) were unsupported there (reproduced identically on the baseline commit). Full fast-tier verification requires a CI/host environment supporting UID isolation.

## Benchmark Reproduction

Baseline commit: `8d700075d31b861610f30a37fbed92260e2b4492`. Copy `go-agent/internal/model/backends_perf_bench_test.go` onto the baseline tree with all other files unchanged, and run sequentially to avoid parallel noise:

```sh
cd go-agent
go test -run '^$' -bench 'Benchmark(BackendSelection|DNSCacheHit|ObservationSummary)$' -benchmem -benchtime=300ms -count=3 ./internal/model
```

Median of three runs on AMD EPYC 9V74 (8 logical CPUs in Go). Microbenchmarks measure only these functions and do not directly translate to overall proxy throughput, time-to-first-frame, or public-network latency. Concurrency tests confirm 17 simultaneous waiters trigger a single resolver call.

| Scenario | Before (ns/op) | After (ns/op) | Delta | Before → After (B/op) | Before → After (allocs/op) |
|---|---:|---:|---:|---:|---:|
| round_robin/1 | 28.8 | 32.9 | +13.9% | 48 → 48 | 1 → 1 |
| adaptive/1 | 29.0 | 33.5 | +15.4% | 48 → 48 | 1 → 1 |
| resolved/1 | 914.3 | 33.7 | -96.3% | 1512 → 48 | 5 → 1 |
| round_robin/4 | 168.2 | 123.0 | -26.9% | 280 → 160 | 1 → 1 |
| adaptive/4 | 2424.0 | 2333.0 | -3.8% | 2056 → 1696 | 6 → 3 |
| resolved/4 | 2451.0 | 2273.0 | -7.3% | 2504 → 1696 | 7 → 3 |
| round_robin/16 | 554.3 | 320.3 | -42.2% | 1364 → 704 | 1 → 1 |
| adaptive/16 | 12322.0 | 12083.0 | -1.9% | 7720 → 7488 | 6 → 3 |
| resolved/16 | 13483.0 | 10944.0 | -18.8% | 9872 → 7488 | 9 → 3 |
| round_robin/64 | 2391.0 | 1126.0 | -52.9% | 5334 → 2688 | 1 → 1 |
| adaptive/64 | 53287.0 | 53310.0 | +0.0% | 29544 → 27264 | 6 → 3 |
| resolved/64 | 59791.0 | 52184.0 | -12.7% | 37712 → 27264 | 9 → 3 |
| DNSCacheHit | 353.4 | 315.7 | -10.7% | 197 → 160 | 7 → 5 |
| ObservationSummary | 623.8 | 335.5 | -46.2% | 0 → 0 | 0 → 0 |
