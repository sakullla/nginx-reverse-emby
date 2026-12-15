//go:build !integration

package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/acmeflow"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type delegatedPluginPropagation struct {
	cnameTarget string
	cnameErr    error
	authority   string
	authErr     error
	waitErr     error
	waitedName  string
	waitedValue string
	waitedZone  string
}

func (p *delegatedPluginPropagation) ResolveCNAME(context.Context, string) (string, error) {
	return p.cnameTarget, p.cnameErr
}

func (p *delegatedPluginPropagation) DiscoverAuthority(context.Context, string) (string, []string, error) {
	return p.authority, nil, p.authErr
}

func (p *delegatedPluginPropagation) WaitTXT(_ context.Context, fqdn, value, zone string) error {
	p.waitedName = fqdn
	p.waitedValue = value
	p.waitedZone = zone
	return p.waitErr
}

func TestPluginDNS01SolverLifecycleAndCNAMEDelegation(t *testing.T) {
	t.Parallel()
	records := &scriptedDNSRecords{}
	propagation := &delegatedPluginPropagation{
		cnameTarget: "_acme-challenge.delegated.auth.example",
		authority:   "auth.example",
	}
	solver, err := newPluginDNS01Solver(pluginDNS01Config{
		Domain:      "*.App.Example.ORG.",
		Records:     records,
		Propagation: propagation,
	})
	if err != nil {
		t.Fatal(err)
	}
	challenge := acmeflow.Challenge{
		Type:       acmeflow.ChallengeDNS01,
		Identifier: acmeflow.Identifier{Type: acmeflow.IdentifierDNS, Value: "*.App.Example.ORG."},
		DNSValue:   "txt-digest-value",
	}
	if err := solver.Present(t.Context(), challenge); err != nil {
		t.Fatal(err)
	}
	if len(records.ensured) != 1 || records.ensured[0].domain != "app.example.org" || records.ensured[0].name != "_acme-challenge.delegated.auth.example" || records.ensured[0].ttl != 120 {
		t.Fatalf("ensured = %+v", records.ensured)
	}
	if err := solver.Wait(t.Context(), challenge); err != nil {
		t.Fatal(err)
	}
	if propagation.waitedName != "_acme-challenge.delegated.auth.example" || propagation.waitedValue != "txt-digest-value" || propagation.waitedZone != "auth.example" {
		t.Fatalf("waited = (%q, %q, %q)", propagation.waitedName, propagation.waitedValue, propagation.waitedZone)
	}
	if err := solver.Cleanup(t.Context(), challenge); err != nil {
		t.Fatal(err)
	}
	if len(records.deleted) != 1 || records.deleted[0].domain != "app.example.org" || records.deleted[0].name != "_acme-challenge.delegated.auth.example" || records.deleted[0].content != "txt-digest-value" {
		t.Fatalf("deleted = %+v", records.deleted)
	}
	// Second cleanup is a no-op once session is removed.
	if err := solver.Cleanup(t.Context(), challenge); err != nil || len(records.deleted) != 1 {
		t.Fatalf("second cleanup err=%v deleted=%d", err, len(records.deleted))
	}

	// Secret-bearing errors are sanitized.
	records.ensureErr = errors.New("upstream rejected token=super-secret-value")
	if err := solver.Present(t.Context(), challenge); err == nil || strings.Contains(err.Error(), "super-secret-value") || !strings.Contains(err.Error(), "upstream rejected") {
		t.Fatalf("sanitized err = %v", err)
	}
}

func TestGeneralizedNonCloudflareProvidersRouteACMEAndDDNSThroughPluginRecords(t *testing.T) {
	t.Parallel()
	providers := []string{"route53", "digitalocean", "hetzner", "porkbun", "webhook", "custom-dns"}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	for _, provider := range providers {
		provider := provider
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			domain := "edge." + provider + ".example"
			records := &scriptedDNSRecords{byDomain: map[string]DNSCredential{
				domain: {Provider: provider, Mapped: true},
			}}
			propagation := &fakePluginDNSPropagation{}
			issuer := &masterCFDNSManagedCertificateIssuer{
				directoryURL: "https://ca.example/directory",
				email:        "ops@example.com",
				dataDir:      t.TempDir(),
				engine:       &invokingMasterACMEEngine{inner: &fakeMasterACMEEngine{now: now}},
				openState: func(dataDir string) (masterACMEStateStore, error) {
					return openMasterACMEAccountStore(dataDir)
				},
				newSolver: func(masterACMEStateStore, string, string) (acmeflow.ChallengeSolver, error) {
					t.Fatalf("provider %s unexpectedly used Cloudflare solver", provider)
					return nil, errors.New("cloudflare solver")
				},
				records:     records,
				propagation: propagation,
				now:         func() time.Time { return now },
			}

			// Certificate submission must not require ACME_DNS_PROVIDER=cf for plugin-managed providers.
			certSvc := &certificateService{renewalIssuer: issuer}
			if err := certSvc.assertManagedDNSSubmissionAllowed(t.Context(), domain); err != nil {
				t.Fatalf("assertManagedDNSSubmissionAllowed(%s) err = %v", provider, err)
			}

			// ACME DNS-01 issuance routes TXT ensure/delete through the plugin record provider.
			issued, err := issuer.Issue(t.Context(), ManagedCertificate{Domain: domain, IssuerMode: "master_cf_dns"})
			if err != nil {
				t.Fatalf("Issue(%s) err = %v", provider, err)
			}
			if !issued.Changed || len(records.ensured) != 1 || len(records.deleted) != 1 {
				t.Fatalf("ACME %s issued=%v ensured=%+v deleted=%+v", provider, issued.Changed, records.ensured, records.deleted)
			}
			if records.ensured[0].recordType != "TXT" || records.ensured[0].name != "_acme-challenge."+domain {
				t.Fatalf("ACME %s ensured = %+v", provider, records.ensured[0])
			}
			if records.deleted[0].recordType != "TXT" || records.deleted[0].name != "_acme-challenge."+domain {
				t.Fatalf("ACME %s deleted = %+v", provider, records.deleted[0])
			}

			// DDNS routes A/AAAA upserts through the plugin record provider without touching Cloudflare.
			rawCfg, _ := json.Marshal(storage.DDNSConfig{
				Enabled: true,
				Domain:  domain,
				IPv4:    storage.DDNSFamily{Enabled: true, Source: "public_api"},
				IPv6:    storage.DDNSFamily{Enabled: true, Source: "public_api"},
			})
			store := &domesticDDNSStore{rows: map[string]storage.AgentRow{
				"agent-1": {ID: "agent-1", DdnsConfigJSON: string(rawCfg), LastSeenIPv4: "203.0.113.10", LastSeenIPv6: "2001:db8::10"},
			}}
			cf := &domesticCFClient{}
			ddnsSvc := NewDDNSService(config.Config{DDNS: config.DDNSRuntimeConfig{TTL: 300}}, store, cf, func() time.Time { return now })
			ddnsSvc.SetRecordProvider(records)
			ddnsSvc.reconcileAgent(t.Context(), "agent-1")
			if cf.calls != 0 {
				t.Fatalf("DDNS %s called Cloudflare client %d times", provider, cf.calls)
			}
			if status := store.status("agent-1"); status.Status != "ok" || status.LastResolvedIPv4 != "203.0.113.10" || status.LastResolvedIPv6 != "2001:db8::10" {
				t.Fatalf("DDNS %s status = %+v", provider, status)
			}
			// 1 TXT from ACME + 1 A + 1 AAAA from DDNS.
			if len(records.ensured) != 3 || records.ensured[1].recordType != "A" || records.ensured[2].recordType != "AAAA" || records.ensured[1].ttl != 300 {
				t.Fatalf("DDNS %s ensured records = %+v", provider, records.ensured)
			}
		})
	}
}

func TestGeneralizedDNSRoutingPreservesCloudflareFallbackAndRejectsInvalidProvider(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	// Unmapped domain falls back to CF_TOKEN env token for both ACME and DDNS.
	host := &fakePluginDNSProviderHost{
		fakePluginDNSTokenHost: fakePluginDNSTokenHost{active: true, err: pluginhost.ErrDNSTokenNotMapped},
	}
	resolver := NewPluginDNSTokenResolver(host, "env-cf-fallback")

	var gotACMEToken string
	issuer := &masterCFDNSManagedCertificateIssuer{
		directoryURL: "https://ca.example/directory",
		dataDir:      t.TempDir(),
		engine:       &fakeMasterACMEEngine{now: now},
		openState: func(dataDir string) (masterACMEStateStore, error) {
			return openMasterACMEAccountStore(dataDir)
		},
		newSolver: func(_ masterACMEStateStore, dnsToken, _ string) (acmeflow.ChallengeSolver, error) {
			gotACMEToken = dnsToken
			return fakeMasterDNS01Solver{}, nil
		},
		records:           resolver,
		cloudflareEnabled: true,
		now:               func() time.Time { return now },
	}
	if _, err := issuer.Issue(t.Context(), ManagedCertificate{Domain: "fallback.example.com", IssuerMode: "master_cf_dns"}); err != nil {
		t.Fatalf("ACME fallback Issue err = %v", err)
	}
	if gotACMEToken != "env-cf-fallback" || host.ensured != 0 {
		t.Fatalf("ACME fallback token=%q plugin ensured=%d", gotACMEToken, host.ensured)
	}

	rawCfg, _ := json.Marshal(storage.DDNSConfig{
		Enabled: true,
		Domain:  "fallback.example.com",
		IPv4:    storage.DDNSFamily{Enabled: true, Source: "public_api"},
	})
	store := &domesticDDNSStore{rows: map[string]storage.AgentRow{
		"agent-1": {ID: "agent-1", DdnsConfigJSON: string(rawCfg), LastSeenIPv4: "203.0.113.20"},
	}}
	cf := &domesticCFClient{}
	ddnsSvc := NewDDNSService(config.Config{DDNS: config.DDNSRuntimeConfig{Token: "env-cf-fallback", TTL: 120}}, store, cf, func() time.Time { return now })
	ddnsSvc.SetTokenResolver(resolver.Resolve, resolver.Ready)
	ddnsSvc.SetRecordProvider(resolver)
	ddnsSvc.reconcileAgent(t.Context(), "agent-1")
	if len(cf.recorded) != 1 || cf.recorded[0].token != "env-cf-fallback" || host.ensured != 0 {
		t.Fatalf("DDNS fallback cf=%+v plugin ensured=%d", cf.recorded, host.ensured)
	}

	// Invalid provider IDs are rejected fail-closed in submission, ACME solver selection, and DDNS.
	invalidRecords := &scriptedDNSRecords{byDomain: map[string]DNSCredential{
		"bad.example": {Provider: "bad/provider", Token: "cf-like-token", Mapped: true},
	}}
	invalidIssuer := &masterCFDNSManagedCertificateIssuer{records: invalidRecords, cloudflareEnabled: true}
	certSvc := &certificateService{renewalIssuer: invalidIssuer}
	if err := certSvc.assertManagedDNSSubmissionAllowed(t.Context(), "bad.example"); err == nil {
		t.Fatal("assertManagedDNSSubmissionAllowed accepted invalid provider ID")
	}
	if _, err := invalidIssuer.solverFor(t.Context(), "bad.example"); err == nil {
		t.Fatal("solverFor accepted invalid provider ID")
	}
	badDDNS := NewDDNSService(config.Config{DDNS: config.DDNSRuntimeConfig{TTL: 120}}, store, cf, func() time.Time { return now })
	badDDNS.SetRecordProvider(invalidRecords)
	if err := badDDNS.upsertDomain(t.Context(), "bad.example", []desiredRecord{{recordType: "A", content: "203.0.113.20"}}); err == nil {
		t.Fatal("DDNS upsertDomain accepted invalid provider ID")
	}
}
