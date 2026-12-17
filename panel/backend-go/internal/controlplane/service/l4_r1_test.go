package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func newR1TestL4Service(t *testing.T) (*l4Service, *storage.GormStore) {
	t.Helper()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewL4RuleService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store), store
}

type quotaRecordingL4Store struct {
	*storage.GormStore
	limit      int64
	used       int64
	deltas     []int64
	lastMetric string
}

func (s *quotaRecordingL4Store) ConsumeQuotaForResource(ctx context.Context, resourceKind, resourceID, ownerKind, ownerID, metric string, delta int64) (storage.QuotaDecision, error) {
	s.lastMetric = metric
	if s.limit > 0 && s.used+delta > s.limit {
		return storage.QuotaDecision{Allowed: false}, storage.ErrQuotaExceeded
	}
	s.used += delta
	s.deltas = append(s.deltas, delta)
	return storage.QuotaDecision{Allowed: true, Metric: metric}, nil
}

func (s *quotaRecordingL4Store) AuthorizeResource(ctx context.Context, resourceKind, resourceID string) error {
	return nil
}

func TestL4RuleR1PortRangeValidationAndNormalization(t *testing.T) {
	base := L4Rule{
		AgentID:    "local",
		Protocol:   "tcp",
		ListenHost: "0.0.0.0",
		ListenPort: 10000,
		Backends:   []L4Backend{{Host: "127.0.0.1", Port: 20000}},
	}

	// Default backend_port_mode is "offset" when listen_port_end > listen_port.
	got, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd: r1IntPtr(10009),
	}, base, 1)
	if err != nil {
		t.Fatalf("normalizeL4RuleInput() error = %v", err)
	}
	if got.ListenPort != 10000 || got.ListenPortEnd != 10009 || got.BackendPortMode != "offset" {
		t.Fatalf("got range=(%d..%d, %q), want (10000..10009, offset)", got.ListenPort, got.ListenPortEnd, got.BackendPortMode)
	}
	if got.Name != "TCP 10000-10009" {
		t.Fatalf("got default name %q, want TCP 10000-10009", got.Name)
	}

	// Fixed backend_port_mode is accepted and allows backend ports near 65535.
	fixed, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd:   r1IntPtr(10010),
		BackendPortMode: r1StrPtr("fixed"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 65535}},
	}, base, 2)
	if err != nil {
		t.Fatalf("fixed mode error = %v", err)
	}
	if fixed.BackendPortMode != "fixed" {
		t.Fatalf("got backend_port_mode=%q, want fixed", fixed.BackendPortMode)
	}

	// Offset mode rejects backend port overflow beyond 65535.
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd:   r1IntPtr(10010),
		BackendPortMode: r1StrPtr("offset"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 65530}},
	}, base, 3); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for offset port overflow, got %v", err)
	}

	// listen_port_end == listen_port canonicalizes to single port (0) and clears backend_port_mode.
	single, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd:   r1IntPtr(10000),
		BackendPortMode: r1StrPtr("fixed"),
	}, base, 4)
	if err != nil {
		t.Fatalf("single-port canonicalization error = %v", err)
	}
	if single.ListenPortEnd != 0 || single.BackendPortMode != "" {
		t.Fatalf("expected canonical single port, got end=%d mode=%q", single.ListenPortEnd, single.BackendPortMode)
	}

	// listen_port_end < listen_port rejected.
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd: r1IntPtr(9999),
	}, base, 5); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for end < start, got %v", err)
	}

	// Range exceeding 1000 ports rejected; exactly 1000 ports accepted.
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd: r1IntPtr(10999),
	}, base, 6); err != nil {
		t.Fatalf("expected 1000-port range to succeed, got %v", err)
	}
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd: r1IntPtr(11000),
	}, base, 7); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for 1001-port range, got %v", err)
	}

	// Invalid backend_port_mode rejected.
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenPortEnd:   r1IntPtr(10005),
		BackendPortMode: r1StrPtr("random"),
	}, base, 8); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for invalid backend_port_mode, got %v", err)
	}

	// Proxy mode rejects port ranges.
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode:    r1StrPtr("proxy"),
		ListenPortEnd: r1IntPtr(10005),
	}, base, 9); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for proxy mode port range, got %v", err)
	}

	// TLS SNI mode rejects port ranges.
	sniHosts := []string{"app.example.com"}
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode:    r1StrPtr("tls_sni"),
		ListenPortEnd: r1IntPtr(10005),
		SNIHosts:      &sniHosts,
	}, base, 10); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for tls_sni mode port range, got %v", err)
	}
}

func TestL4RuleR1IntervalConflictDetection(t *testing.T) {
	existing := []L4Rule{
		{
			ID:            1,
			Protocol:      "tcp",
			ListenHost:    "0.0.0.0",
			ListenPort:    10000,
			ListenPortEnd: 10010,
			ListenMode:    "tcp",
			Enabled:       true,
		},
	}

	// Overlapping range fails.
	if err := ensureUniqueL4Listen(existing, L4Rule{
		Protocol:      "tcp",
		ListenHost:    "0.0.0.0",
		ListenPort:    10005,
		ListenPortEnd: 10015,
		ListenMode:    "tcp",
		Enabled:       true,
	}, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for overlapping range, got %v", err)
	}

	// Single port inside range fails.
	if err := ensureUniqueL4Listen(existing, L4Rule{
		Protocol:   "tcp",
		ListenHost: "0.0.0.0",
		ListenPort: 10010,
		ListenMode: "tcp",
		Enabled:    true,
	}, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for boundary port collision, got %v", err)
	}

	// Adjacent range succeeds.
	if err := ensureUniqueL4Listen(existing, L4Rule{
		Protocol:      "tcp",
		ListenHost:    "0.0.0.0",
		ListenPort:    10011,
		ListenPortEnd: 10020,
		ListenMode:    "tcp",
		Enabled:       true,
	}, 0); err != nil {
		t.Fatalf("unexpected conflict for adjacent range: %v", err)
	}

	// Same port range on UDP does not conflict with TCP.
	if err := ensureUniqueL4Listen(existing, L4Rule{
		Protocol:      "udp",
		ListenHost:    "0.0.0.0",
		ListenPort:    10000,
		ListenPortEnd: 10010,
		ListenMode:    "tcp",
		Enabled:       true,
	}, 0); err != nil {
		t.Fatalf("unexpected conflict across tcp/udp protocols: %v", err)
	}
}

func TestL4RuleR1PortRangeQuotaAccounting(t *testing.T) {
	baseStore, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = baseStore.Close() })

	qStore := &quotaRecordingL4Store{GormStore: baseStore, limit: 10}
	svc := &l4Service{
		cfg:   config.Config{LocalAgentID: "local", EnableLocalAgent: true},
		store: qStore,
	}
	ctx := WithSystemMutationPrincipal(context.Background(), "system:test")

	// Creating a 5-port range consumes 5 public_port_count.
	created, err := svc.createLegacy(ctx, "local", L4RuleInput{
		Protocol:        r1StrPtr("tcp"),
		ListenHost:      r1StrPtr("0.0.0.0"),
		ListenPort:      r1IntPtr(20000),
		ListenPortEnd:   r1IntPtr(20004),
		BackendPortMode: r1StrPtr("offset"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 30000}},
	})
	if err != nil {
		t.Fatalf("createLegacy() error = %v", err)
	}
	if qStore.used != 5 || qStore.lastMetric != "public_port_count" {
		t.Fatalf("after create: used=%d metric=%q, want used=5 metric=public_port_count", qStore.used, qStore.lastMetric)
	}

	// Expanding from 5 ports to 12 ports exceeds limit 10 and is rejected.
	if _, err := svc.updateLegacy(ctx, "local", created.ID, L4RuleInput{
		ListenPortEnd: r1IntPtr(20011),
	}); !errors.Is(err, storage.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded when expanding to 12 ports, got %v", err)
	}
	if qStore.used != 5 {
		t.Fatalf("quota should remain 5 after rejected expansion, got %d", qStore.used)
	}

	// Expanding from 5 ports to 8 ports consumes delta +3.
	updated, err := svc.updateLegacy(ctx, "local", created.ID, L4RuleInput{
		ListenPortEnd: r1IntPtr(20007),
	})
	if err != nil {
		t.Fatalf("updateLegacy() expand error = %v", err)
	}
	if updated.ListenPortEnd != 20007 || qStore.used != 8 {
		t.Fatalf("after expand: end=%d used=%d, want end=20007 used=8", updated.ListenPortEnd, qStore.used)
	}

	// Shrinking to single port releases delta -7 (used=1).
	shrunk, err := svc.updateLegacy(ctx, "local", created.ID, L4RuleInput{
		ListenPortEnd: r1IntPtr(0),
	})
	if err != nil {
		t.Fatalf("updateLegacy() shrink error = %v", err)
	}
	if shrunk.ListenPortEnd != 0 || qStore.used != 1 {
		t.Fatalf("after shrink: end=%d used=%d, want end=0 used=1", shrunk.ListenPortEnd, qStore.used)
	}

	// Expanding back to 4 ports then deleting releases all 4 ports back to 0.
	if _, err := svc.updateLegacy(ctx, "local", created.ID, L4RuleInput{
		ListenPortEnd: r1IntPtr(20003),
	}); err != nil {
		t.Fatalf("updateLegacy() re-expand error = %v", err)
	}
	if qStore.used != 4 {
		t.Fatalf("after re-expand: used=%d, want 4", qStore.used)
	}
	if _, err := svc.deleteLegacy(ctx, "local", created.ID); err != nil {
		t.Fatalf("deleteLegacy() error = %v", err)
	}
	if qStore.used != 0 {
		t.Fatalf("after delete: used=%d, want 0", qStore.used)
	}
}

func TestL4RuleR1TLSSNIValidationAndConflictDetection(t *testing.T) {
	base := L4Rule{
		AgentID:    "local",
		Protocol:   "tcp",
		ListenHost: "0.0.0.0",
		ListenPort: 443,
		Backends:   []L4Backend{{Host: "127.0.0.1", Port: 8443}},
	}

	// UDP rejects tls_sni.
	hosts := []string{"app.example.com"}
	if _, err := normalizeL4RuleInput(L4RuleInput{
		Protocol:   r1StrPtr("udp"),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &hosts,
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for UDP tls_sni, got %v", err)
	}

	// tls_sni without sni_hosts and without sni_default rejected.
	if _, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode: r1StrPtr("tls_sni"),
	}, base, 2); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for empty tls_sni hosts without default, got %v", err)
	}

	// Invalid SNI entries (IP literal, mid-wildcard, port) rejected.
	for _, bad := range []string{"127.0.0.1", "a.*.example.com", "app.example.com:443", "*"} {
		badList := []string{bad}
		if _, err := normalizeL4RuleInput(L4RuleInput{
			ListenMode: r1StrPtr("tls_sni"),
			SNIHosts:   &badList,
		}, base, 3); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("expected ErrInvalidArgument for bad SNI %q, got %v", bad, err)
		}
	}

	// Valid SNI normalization lowercases, trims trailing dot, and deduplicates.
	rawHosts := []string{" App.Example.COM. ", "app.example.com", "*.Media.Example.com."}
	ruleA, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &rawHosts,
	}, base, 10)
	if err != nil {
		t.Fatalf("normalizeL4RuleInput() error = %v", err)
	}
	wantHosts := []string{"app.example.com", "*.media.example.com"}
	if !reflect.DeepEqual(ruleA.SNIHosts, wantHosts) {
		t.Fatalf("got SNIHosts=%v, want %v", ruleA.SNIHosts, wantHosts)
	}

	// Non-colliding tls_sni rule on the SAME port (with exact host matching wildcard + sni_default) is allowed.
	otherHosts := []string{"api.example.com", "live.media.example.com"}
	ruleB, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &otherHosts,
		SNIDefault: r1BoolPtr(true),
	}, base, 11)
	if err != nil {
		t.Fatalf("normalizeL4RuleInput() ruleB error = %v", err)
	}
	if err := ensureUniqueL4Listen([]L4Rule{ruleA}, ruleB, 0); err != nil {
		t.Fatalf("expected non-colliding tls_sni rules on same port to coexist, got %v", err)
	}

	// Duplicate SNI host on same port rejected.
	dupHost := []string{"APP.EXAMPLE.COM"}
	ruleDupHost, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &dupHost,
	}, base, 12)
	if err != nil {
		t.Fatalf("normalizeL4RuleInput() ruleDupHost error = %v", err)
	}
	if err := ensureUniqueL4Listen([]L4Rule{ruleA, ruleB}, ruleDupHost, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate SNI host, got %v", err)
	}

	// Duplicate sni_default on same port rejected.
	ruleDupDefault, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode: r1StrPtr("tls_sni"),
		SNIDefault: r1BoolPtr(true),
	}, base, 13)
	if err != nil {
		t.Fatalf("normalizeL4RuleInput() ruleDupDefault error = %v", err)
	}
	if err := ensureUniqueL4Listen([]L4Rule{ruleA, ruleB}, ruleDupDefault, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate sni_default, got %v", err)
	}

	// Ordinary TCP rule cannot share port with tls_sni rule.
	rulePlainTCP, err := normalizeL4RuleInput(L4RuleInput{
		ListenMode: r1StrPtr("tcp"),
	}, base, 14)
	if err != nil {
		t.Fatalf("normalizeL4RuleInput() rulePlainTCP error = %v", err)
	}
	if err := ensureUniqueL4Listen([]L4Rule{ruleA}, rulePlainTCP, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for tcp + tls_sni on same port, got %v", err)
	}
	if err := ensureUniqueL4Listen([]L4Rule{rulePlainTCP}, ruleA, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for tls_sni + tcp on same port, got %v", err)
	}
}

func TestL4RuleR1StorageSnapshotAndFilterSupported(t *testing.T) {
	ctx := context.Background()
	_, store := newR1TestL4Service(t)

	rangeRule, err := normalizeL4RuleInput(L4RuleInput{
		Protocol:        r1StrPtr("udp"),
		ListenHost:      r1StrPtr("0.0.0.0"),
		ListenPort:      r1IntPtr(30000),
		ListenPortEnd:   r1IntPtr(30005),
		BackendPortMode: r1StrPtr("fixed"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 5000}},
	}, L4Rule{AgentID: "local"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	sniHosts := []string{"a.example.com", "*.b.example.com"}
	sniRule, err := normalizeL4RuleInput(L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniHosts,
		SNIDefault: r1BoolPtr(true),
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 8443}},
		Tuning: &L4Tuning{
			ProxyProtocol: L4ProxyProtocolTuning{
				Decode:       true,
				Send:         true,
				TrustedPeers: []string{"10.0.0.0/8", "192.168.1.1"},
			},
		},
	}, L4Rule{AgentID: "local"}, 2)
	if err != nil {
		t.Fatal(err)
	}

	if err := store.SaveL4Rules(ctx, "local", []storage.L4RuleRow{l4RuleToRow(rangeRule), l4RuleToRow(sniRule)}); err != nil {
		t.Fatalf("SaveL4Rules() error = %v", err)
	}

	snapshot, err := store.LoadLocalSnapshot(ctx, "local")
	if err != nil {
		t.Fatalf("LoadLocalSnapshot() error = %v", err)
	}
	filtered, changed := storage.FilterSupportedSnapshotResources(snapshot)
	if changed {
		t.Fatalf("expected all R1 L4 rules to be supported in snapshot, changed=true")
	}
	if len(filtered.L4Rules) != 2 {
		t.Fatalf("expected 2 L4 rules in snapshot, got %d", len(filtered.L4Rules))
	}
	if filtered.L4Rules[0].ListenPortEnd != 30005 || filtered.L4Rules[0].BackendPortMode != "fixed" {
		t.Fatalf("snapshot range rule mismatch: %+v", filtered.L4Rules[0])
	}
	if filtered.L4Rules[1].ListenMode != "tls_sni" || !filtered.L4Rules[1].SNIDefault || !reflect.DeepEqual(filtered.L4Rules[1].SNIHosts, sniHosts) {
		t.Fatalf("snapshot tls_sni rule mismatch: %+v", filtered.L4Rules[1])
	}
	if !filtered.L4Rules[1].Tuning.ProxyProtocol.Decode || len(filtered.L4Rules[1].Tuning.ProxyProtocol.TrustedPeers) != 2 {
		t.Fatalf("snapshot proxy protocol trusted peers mismatch: %+v", filtered.L4Rules[1].Tuning.ProxyProtocol)
	}
}

func TestL4RuleR1BackupExportPreviewImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	srcCfg := config.Config{LocalAgentID: "local", EnableLocalAgent: true, DataDir: t.TempDir()}
	srcStore, err := storage.NewSQLiteStore(srcCfg.DataDir, "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srcStore.Close() })

	rangeRule, err := normalizeL4RuleInput(L4RuleInput{
		Name:            r1StrPtr("game-range"),
		Protocol:        r1StrPtr("tcp"),
		ListenHost:      r1StrPtr("0.0.0.0"),
		ListenPort:      r1IntPtr(10000),
		ListenPortEnd:   r1IntPtr(10010),
		BackendPortMode: r1StrPtr("offset"),
		Backends:        &[]L4Backend{{Host: "10.0.0.10", Port: 20000}},
		Tuning: &L4Tuning{
			ProxyProtocol: L4ProxyProtocolTuning{
				Decode:       true,
				Send:         false,
				TrustedPeers: []string{"10.0.0.0/8", "172.16.0.1/32"},
			},
		},
	}, L4Rule{AgentID: "local"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	sniAHosts := []string{"alpha.example.com", "*.alpha.example.com"}
	sniRuleA, err := normalizeL4RuleInput(L4RuleInput{
		Name:       r1StrPtr("sni-alpha"),
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniAHosts,
		SNIDefault: r1BoolPtr(false),
		Backends:   &[]L4Backend{{Host: "10.0.0.20", Port: 8443}},
	}, L4Rule{AgentID: "local"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	sniBHosts := []string{"beta.example.com"}
	sniRuleB, err := normalizeL4RuleInput(L4RuleInput{
		Name:       r1StrPtr("sni-beta-default"),
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniBHosts,
		SNIDefault: r1BoolPtr(true),
		Backends:   &[]L4Backend{{Host: "10.0.0.21", Port: 9443}},
	}, L4Rule{AgentID: "local"}, 3)
	if err != nil {
		t.Fatal(err)
	}

	if err := srcStore.SaveL4Rules(ctx, "local", []storage.L4RuleRow{
		l4RuleToRow(rangeRule),
		l4RuleToRow(sniRuleA),
		l4RuleToRow(sniRuleB),
	}); err != nil {
		t.Fatalf("SaveL4Rules() error = %v", err)
	}

	// A rule-era (v1) backup of the rules imports as services.
	archive, _, err := ExportLegacyV1Backup(ctx, srcCfg, srcStore)
	if err != nil {
		t.Fatalf("ExportLegacyV1Backup() error = %v", err)
	}

	dstCfg := config.Config{LocalAgentID: "local", EnableLocalAgent: true, DataDir: t.TempDir()}
	dstStore, err := storage.NewSQLiteStore(dstCfg.DataDir, "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dstStore.Close() })
	if err := dstStore.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	dstBackup := NewBackupService(dstCfg, dstStore)

	// Preview must report all 3 L4 rules as importable (including 2 coexisting tls_sni rules on port 443).
	preview, err := dstBackup.Preview(ctx, archive)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if preview.Summary.Imported.Services != 3 {
		t.Fatalf("expected preview to import 3 port services, got summary=%+v report=%+v", preview.Summary, preview.Report)
	}

	// Import must persist all new R1 L4 fields faithfully.
	res, err := dstBackup.Import(ctx, archive)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if res.Summary.Imported.Services != 3 {
		t.Fatalf("expected import to import 3 port services, got summary=%+v report=%+v", res.Summary, res.Report)
	}

	services, err := dstStore.ListServices(ctx)
	if err != nil || len(services) != 3 {
		t.Fatalf("dst ListServices() len=%d err=%v", len(services), err)
	}
	compiled, err := storage.CompileServicesRows(services)
	if err != nil || len(compiled.L4Rules) != 3 {
		t.Fatalf("CompileServicesRows() rows=%+v err=%v", compiled, err)
	}
	byName := make(map[string]L4Rule, len(compiled.L4Rules))
	for _, row := range compiled.L4Rules {
		rule := l4RuleFromRow(row)
		byName[rule.Name] = rule
	}

	gotRange := byName["game-range"]
	if gotRange.ListenPort != 10000 || gotRange.ListenPortEnd != 10010 || gotRange.BackendPortMode != "offset" {
		t.Fatalf("restored range rule mismatch: %+v", gotRange)
	}
	if !gotRange.Tuning.ProxyProtocol.Decode || !reflect.DeepEqual(gotRange.Tuning.ProxyProtocol.TrustedPeers, []string{"10.0.0.0/8", "172.16.0.1/32"}) {
		t.Fatalf("restored proxy_protocol trusted_peers mismatch: %+v", gotRange.Tuning.ProxyProtocol)
	}

	gotSNIA := byName["sni-alpha"]
	if gotSNIA.ListenMode != "tls_sni" || gotSNIA.SNIDefault || !reflect.DeepEqual(gotSNIA.SNIHosts, sniAHosts) {
		t.Fatalf("restored sni-alpha mismatch: %+v", gotSNIA)
	}

	gotSNIB := byName["sni-beta-default"]
	if gotSNIB.ListenMode != "tls_sni" || !gotSNIB.SNIDefault || !reflect.DeepEqual(gotSNIB.SNIHosts, sniBHosts) {
		t.Fatalf("restored sni-beta-default mismatch: %+v", gotSNIB)
	}
}

func isL4ConflictErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrConflict) {
		return true
	}
	var revErr *revision.Error
	return errors.As(err, &revErr) && revErr.Code == revision.ErrorCodeConflict
}

func TestL4RuleR1MutationExecutorAndSnapshotValidation(t *testing.T) {
	ctx := WithSystemMutationPrincipal(context.Background(), "system:test")
	svc, store := newR1TestL4Service(t)

	// Seed an HTTP rule on :10005 and a Relay listener on 127.0.0.1:10008 and 0.0.0.0:13007.
	if err := store.SaveHTTPRules(ctx, "local", []storage.HTTPRuleRow{
		{
			ID:           501,
			AgentID:      "local",
			FrontendURL:  "http://web.example.com:10005",
			BackendsJSON: `[{"url":"http://127.0.0.1:8080"}]`,
			Enabled:      true,
			Revision:     1,
		},
		{
			ID:           502,
			AgentID:      "local",
			FrontendURL:  "https://tls.example.com:8443",
			BackendsJSON: `[{"url":"http://127.0.0.1:8081"}]`,
			Enabled:      true,
			Revision:     1,
		},
	}); err != nil {
		t.Fatalf("SaveHTTPRules() error = %v", err)
	}
	if err := store.SaveRelayListeners(ctx, "local", []storage.RelayListenerRow{
		{
			ID:            601,
			AgentID:       "local",
			Name:          "relay-loopback",
			ListenHost:    "127.0.0.1",
			BindHostsJSON: `["127.0.0.1"]`,
			ListenPort:    10008,
			PublicHost:    "127.0.0.1",
			PublicPort:    10008,
			Enabled:       true,
			TransportMode: "tls_tcp",
			Revision:      1,
		},
		{
			ID:            602,
			AgentID:       "local",
			Name:          "relay-any",
			ListenHost:    "0.0.0.0",
			BindHostsJSON: `["0.0.0.0"]`,
			ListenPort:    13007,
			PublicHost:    "0.0.0.0",
			PublicPort:    13007,
			Enabled:       true,
			TransportMode: "tls_tcp",
			Revision:      1,
		},
	}); err != nil {
		t.Fatalf("SaveRelayListeners() error = %v", err)
	}

	// 1. Coexisting tls_sni rules on the exact same (tcp, 0.0.0.0, 443) succeed through real mutationExecutor + FullSnapshotValidator.
	sniAlpha := []string{"alpha.example.com"}
	rule1, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniAlpha,
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 9441}},
	})
	if err != nil {
		t.Fatalf("Create(tls_sni rule1) error = %v", err)
	}

	sniBeta := []string{"*.media.example.com"}
	rule2, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniBeta,
		SNIDefault: r1BoolPtr(true),
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 9442}},
	})
	if err != nil {
		t.Fatalf("Create(coexisting tls_sni rule2) error = %v", err)
	}

	// 2. Updating rule2 with another non-colliding SNI host succeeds through mutationExecutor.
	sniBetaUpdated := []string{"*.media.example.com", "gamma.example.com"}
	if _, err := svc.Update(ctx, "local", rule2.ID, L4RuleInput{
		SNIHosts: &sniBetaUpdated,
	}); err != nil {
		t.Fatalf("Update(coexisting tls_sni rule2) error = %v", err)
	}

	// 3. Updating rule2 to collide with rule1's SNI host fails with conflict.
	sniCollide := []string{"ALPHA.EXAMPLE.COM"}
	if _, err := svc.Update(ctx, "local", rule2.ID, L4RuleInput{
		SNIHosts: &sniCollide,
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict updating rule2 to duplicate SNI host, got %v", err)
	}

	// 4. Creating tls_sni on different-but-overlapping host (127.0.0.1:443 vs 0.0.0.0:443) fails with conflict.
	sniDelta := []string{"delta.example.com"}
	if _, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("127.0.0.1"),
		ListenPort: r1IntPtr(443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniDelta,
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 9443}},
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict for tls_sni on overlapping bind host 127.0.0.1:443 vs 0.0.0.0:443, got %v", err)
	}

	// 5. Creating tls_sni on HTTP-occupied port 8443 fails via FullSnapshotValidator.
	if _, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(8443),
		ListenMode: r1StrPtr("tls_sni"),
		SNIHosts:   &sniDelta,
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 9443}},
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict for tls_sni on HTTP-occupied port 8443, got %v", err)
	}

	// 6. Port range colliding with HTTP rule at :10005 fails via FullSnapshotValidator.
	if _, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:        r1StrPtr("tcp"),
		ListenHost:      r1StrPtr("0.0.0.0"),
		ListenPort:      r1IntPtr(10000),
		ListenPortEnd:   r1IntPtr(10006),
		BackendPortMode: r1StrPtr("fixed"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 20000}},
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict for L4 range 10000-10006 overlapping HTTP :10005, got %v", err)
	}

	// 7. Port range on 0.0.0.0 colliding with Relay listener on 127.0.0.1:10008 fails via FullSnapshotValidator.
	if _, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:        r1StrPtr("tcp"),
		ListenHost:      r1StrPtr("0.0.0.0"),
		ListenPort:      r1IntPtr(10007),
		ListenPortEnd:   r1IntPtr(10010),
		BackendPortMode: r1StrPtr("fixed"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 20001}},
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict for L4 range 10007-10010 on 0.0.0.0 overlapping Relay 127.0.0.1:10008, got %v", err)
	}

	// 8. Port range on 0.0.0.0:12000-12010 succeeds; overlapping L4 on 127.0.0.1:12005 is rejected.
	if _, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:        r1StrPtr("tcp"),
		ListenHost:      r1StrPtr("0.0.0.0"),
		ListenPort:      r1IntPtr(12000),
		ListenPortEnd:   r1IntPtr(12010),
		BackendPortMode: r1StrPtr("offset"),
		Backends:        &[]L4Backend{{Host: "127.0.0.1", Port: 22000}},
	}); err != nil {
		t.Fatalf("Create(range 12000-12010) error = %v", err)
	}
	if _, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("127.0.0.1"),
		ListenPort: r1IntPtr(12005),
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 22005}},
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict for 127.0.0.1:12005 overlapping 0.0.0.0:12000-12010, got %v", err)
	}

	// 9. Expanding an existing L4 rule via Update into Relay-occupied port 13007 fails via FullSnapshotValidator.
	expandable, err := svc.Create(ctx, "local", L4RuleInput{
		Protocol:   r1StrPtr("tcp"),
		ListenHost: r1StrPtr("0.0.0.0"),
		ListenPort: r1IntPtr(13000),
		Backends:   &[]L4Backend{{Host: "127.0.0.1", Port: 23000}},
	})
	if err != nil {
		t.Fatalf("Create(expandable 13000) error = %v", err)
	}
	if _, err := svc.Update(ctx, "local", expandable.ID, L4RuleInput{
		ListenPortEnd: r1IntPtr(13010),
	}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict expanding L4 rule into Relay-occupied port 13007, got %v", err)
	}
	_ = rule1
}

func TestFullSnapshotValidatorR1L4RangeAndSNIClaims(t *testing.T) {
	validator := FullSnapshotValidator{}
	target := revision.Target{AgentID: "local"}
	ctx := context.Background()

	// Valid coexisting tls_sni rules on the exact same normalized host ("*" and "0.0.0.0" both normalize to "0.0.0.0").
	validSnap := storage.Snapshot{
		L4Rules: []storage.L4Rule{
			{
				ID: 1, AgentID: "local", Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 443,
				ListenMode: "tls_sni", SNIHosts: []string{"a.example.com"},
				Backends: []storage.L4Backend{{Host: "127.0.0.1", Port: 8443}},
			},
			{
				ID: 2, AgentID: "local", Protocol: "tcp", ListenHost: "*", ListenPort: 443,
				ListenMode: "tls_sni", SNIHosts: []string{"b.example.com"}, SNIDefault: true,
				Backends: []storage.L4Backend{{Host: "127.0.0.1", Port: 8444}},
			},
		},
	}
	if err := validator.Validate(ctx, revision.SnapshotValidation{Target: target, Snapshot: validSnap}); err != nil {
		t.Fatalf("expected valid coexisting tls_sni snapshot to pass, got %v", err)
	}

	// Reject tls_sni rules on different-but-overlapping hosts (0.0.0.0 vs 127.0.0.1).
	overlapHostSNI := storage.Snapshot{
		L4Rules: []storage.L4Rule{
			validSnap.L4Rules[0],
			{
				ID: 2, AgentID: "local", Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 443,
				ListenMode: "tls_sni", SNIHosts: []string{"b.example.com"},
				Backends: []storage.L4Backend{{Host: "127.0.0.1", Port: 8444}},
			},
		},
	}
	if err := validator.Validate(ctx, revision.SnapshotValidation{Target: target, Snapshot: overlapHostSNI}); !isL4ConflictErr(err) {
		t.Fatalf("expected conflict for tls_sni on 0.0.0.0 vs 127.0.0.1, got %v", err)
	}

	// Reject malformed snapshot with tls_sni + port range.
	badRangeSNI := storage.Snapshot{
		L4Rules: []storage.L4Rule{{
			ID: 1, AgentID: "local", Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 443, ListenPortEnd: 445,
			ListenMode: "tls_sni", SNIHosts: []string{"a.example.com"},
			Backends: []storage.L4Backend{{Host: "127.0.0.1", Port: 8443}},
		}},
	}
	if err := validator.Validate(ctx, revision.SnapshotValidation{Target: target, Snapshot: badRangeSNI}); err == nil {
		t.Fatalf("expected error for tls_sni with ListenPortEnd > ListenPort")
	}
}
