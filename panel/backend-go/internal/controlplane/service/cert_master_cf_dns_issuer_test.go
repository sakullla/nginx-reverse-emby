//go:build !integration

package service

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/acmeflow"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const fakeMasterCrashCanary = "raw-registration-provider-body-canary"

type fakeMasterACMEEngine struct {
	crashFirst                bool
	now                       time.Time
	requests                  []acmeflow.IssueRequest
	accountKey                []byte
	accountURIs               []string
	successfulCertificateKeys [][]byte
}

func (engine *fakeMasterACMEEngine) Issue(ctx context.Context, request acmeflow.IssueRequest) (acmeflow.IssueResult, error) {
	engine.requests = append(engine.requests, request)
	lookup := acmeflow.AccountLookup{DirectoryURL: request.DirectoryURL, Email: request.Email}
	record, err := request.AccountStore.LoadAccount(ctx, lookup)
	if errors.Is(err, acmeflow.ErrAccountNotFound) {
		if len(engine.accountKey) == 0 {
			engine.accountKey, err = generateTestPrivateKeyPEM()
			if err != nil {
				return acmeflow.IssueResult{}, err
			}
		}
		if err := request.AccountStore.SaveAccountKey(ctx, lookup, engine.accountKey); err != nil {
			return acmeflow.IssueResult{}, err
		}
		record.KeyPEM = append([]byte(nil), engine.accountKey...)
	} else if err != nil {
		return acmeflow.IssueResult{}, err
	}
	if len(engine.accountKey) == 0 {
		engine.accountKey = append([]byte(nil), record.KeyPEM...)
	}
	if !bytes.Equal(record.KeyPEM, engine.accountKey) {
		return acmeflow.IssueResult{}, errors.New("account key changed during recovery")
	}
	if engine.crashFirst && len(engine.requests) == 1 {
		return acmeflow.IssueResult{}, acmeflow.WrapError(acmeflow.CategoryAccount, "account_recover", errors.New(fakeMasterCrashCanary))
	}
	metadata := record.Metadata
	if metadata.URI == "" {
		metadata = acmeflow.AccountMetadata{
			Version:      acmeflow.AccountMetadataVersion,
			DirectoryURL: lookup.DirectoryURL,
			Email:        lookup.Email,
			URI:          "https://ca.example/account/7",
			Contact:      []string{"mailto:" + lookup.Email},
		}
		if err := request.AccountStore.SaveAccountMetadata(ctx, metadata); err != nil {
			return acmeflow.IssueResult{}, err
		}
	}
	if len(request.Identifiers) != 1 {
		return acmeflow.IssueResult{}, errors.New("unexpected identifier count")
	}
	engine.accountURIs = append(engine.accountURIs, metadata.URI)
	certificatePEM, privateKeyPEM, err := generateTestMasterCertificate(request.Identifiers[0].Value, engine.now, int64(len(engine.successfulCertificateKeys)+1))
	if err != nil {
		return acmeflow.IssueResult{}, err
	}
	engine.successfulCertificateKeys = append(engine.successfulCertificateKeys, append([]byte(nil), privateKeyPEM...))
	return acmeflow.IssueResult{
		CertificatePEM: certificatePEM,
		PrivateKeyPEM:  privateKeyPEM,
		AccountKeyPEM:  append([]byte(nil), engine.accountKey...),
		Account:        metadata,
	}, nil
}

type invokingMasterACMEEngine struct {
	inner      *fakeMasterACMEEngine
	cleanupErr error
	presentErr error
}

func (engine *invokingMasterACMEEngine) Issue(ctx context.Context, request acmeflow.IssueRequest) (acmeflow.IssueResult, error) {
	challenge := acmeflow.Challenge{
		Type:       acmeflow.ChallengeDNS01,
		Identifier: request.Identifiers[0],
		DNSValue:   "challenge-digest",
	}
	if err := request.Solver.Present(ctx, challenge); err != nil {
		return acmeflow.IssueResult{}, err
	}
	if err := request.Solver.Wait(ctx, challenge); err != nil {
		return acmeflow.IssueResult{}, err
	}
	if err := request.Solver.Cleanup(ctx, challenge); err != nil || engine.cleanupErr != nil {
		if err == nil {
			err = engine.cleanupErr
		}
		return acmeflow.IssueResult{}, err
	}
	return engine.inner.Issue(ctx, request)
}

type scriptedDNSRecords struct {
	byDomain  map[string]DNSCredential
	err       error
	domainErr map[string]error
	ensureErr error
	deleteErr error
	ensured   []scriptedDNSCall
	deleted   []scriptedDNSCall
}

type scriptedDNSCall struct {
	domain, recordType, name, content string
	ttl                               int
}

func (s *scriptedDNSRecords) ResolveCredential(_ context.Context, domain string) (DNSCredential, error) {
	if s.err != nil {
		return DNSCredential{}, s.err
	}
	if err := s.domainErr[domain]; err != nil {
		return DNSCredential{}, err
	}
	if credential, ok := s.byDomain[domain]; ok {
		return credential, nil
	}
	return DNSCredential{}, fmt.Errorf("%w: %s", errDNSCredentialUnavailable, domain)
}

func (s *scriptedDNSRecords) EnsureRecord(_ context.Context, domain, recordType, name, content string, ttl int) error {
	s.ensured = append(s.ensured, scriptedDNSCall{domain, recordType, name, content, ttl})
	return s.ensureErr
}

func (s *scriptedDNSRecords) DeleteRecord(_ context.Context, domain, recordType, name, content string) error {
	s.deleted = append(s.deleted, scriptedDNSCall{domain: domain, recordType: recordType, name: name, content: content})
	return s.deleteErr
}

func TestDomesticMappingIssuesThroughPluginWithoutCloudflareSolver(t *testing.T) {
	records := &scriptedDNSRecords{byDomain: map[string]DNSCredential{
		"*.example.cn":  {Provider: pluginhost.DNSProviderAliyun, Mapped: true},
		"ok.example.cn": {Provider: pluginhost.DNSProviderTencentDNS, Mapped: true},
	}}
	propagation := &fakePluginDNSPropagation{}
	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	issuer := &masterCFDNSManagedCertificateIssuer{
		directoryURL: "https://ca.example/directory",
		email:        "ops@example.com",
		dataDir:      t.TempDir(),
		engine:       &invokingMasterACMEEngine{inner: &fakeMasterACMEEngine{now: now}},
		openState: func(dataDir string) (masterACMEStateStore, error) {
			return openMasterACMEAccountStore(dataDir)
		},
		newSolver: func(masterACMEStateStore, string, string) (acmeflow.ChallengeSolver, error) {
			t.Fatal("domestic mapping used the Cloudflare solver")
			return nil, errors.New("cloudflare solver")
		},
		records:     records,
		propagation: propagation,
		now:         func() time.Time { return now },
	}
	issued, err := issuer.Issue(context.Background(), ManagedCertificate{Domain: "*.example.cn", IssuerMode: "master_cf_dns"})
	if err != nil {
		t.Fatal(err)
	}
	if !issued.Changed || len(records.ensured) != 1 || len(records.deleted) != 1 {
		t.Fatalf("issued=%v ensured=%+v deleted=%+v", issued.Changed, records.ensured, records.deleted)
	}
	if records.ensured[0].domain != "example.cn" || records.ensured[0].recordType != "TXT" || records.ensured[0].name != "_acme-challenge.example.cn" || records.ensured[0].content != "challenge-digest" || records.ensured[0].ttl != 120 {
		t.Fatalf("ensure = %+v", records.ensured[0])
	}
	if records.deleted[0].name != "_acme-challenge.example.cn" || records.deleted[0].content != "challenge-digest" {
		t.Fatalf("delete = %+v", records.deleted[0])
	}
	if len(propagation.waited) != 1 || !strings.Contains(propagation.waited[0], "_acme-challenge.example.cn") {
		t.Fatalf("wait = %+v", propagation.waited)
	}

	records.ensureErr = errors.New("permission denied token=super-secret-dns-token")
	if _, err := issuer.Issue(context.Background(), ManagedCertificate{Domain: "ok.example.cn"}); err == nil || !strings.Contains(err.Error(), "permission denied") || strings.Contains(err.Error(), "super-secret-dns-token") {
		t.Fatalf("provider failure = %v", err)
	}
	records.ensureErr = nil
	records.deleteErr = errors.New("cleanup refused")
	if _, err := issuer.Issue(context.Background(), ManagedCertificate{Domain: "ok.example.cn"}); err == nil || !strings.Contains(err.Error(), "cleanup refused") {
		t.Fatalf("cleanup failure = %v", err)
	}
}

func TestManagedDNSResolutionFailureIsPersisted(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed managed DNS scenarios run in the full test tier")
	}
	const secret = "super-secret-dns-token"
	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	records := &scriptedDNSRecords{err: fmt.Errorf("vault unavailable token=%s", secret)}
	issuer := &masterCFDNSManagedCertificateIssuer{records: records}
	store := openManagedDNSTestStore(t)
	issuing := ManagedCertificate{
		ID: 11, Domain: "www.example.cn", Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns",
		CertificateType: "acme", Status: "issuing", Revision: 1,
	}
	if err := store.SaveManagedCertificates(context.Background(), []storage.ManagedCertificateRow{managedCertificateToRow(issuing)}); err != nil {
		t.Fatal(err)
	}
	service := newManagedDNSTestService(store, issuer, now)
	_, err := service.issueManagedCertificateInBackground(context.Background(), nil, 0, issuing, 1)
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("issue err = %v", err)
	}
	failed := mustManagedCertificate(t, store, issuing.ID)
	if failed.Status != "error" || failed.LastError == "" || strings.Contains(failed.LastError, secret) || !strings.Contains(failed.LastError, "unavailable") {
		t.Fatalf("issuing certificate = %+v", failed)
	}

	renewStore := openManagedDNSTestStore(t)
	solverCalls := 0
	renewRecords := &scriptedDNSRecords{
		byDomain: map[string]DNSCredential{
			"www.example.com": {Provider: pluginhost.DNSProviderCloudflare, Token: secret, Mapped: true},
		},
		domainErr: map[string]error{
			"broken.example.cn": fmt.Errorf("%w token=%s", pluginhost.ErrDNSProviderUnavailable, secret),
		},
	}
	renewIssuer := &masterCFDNSManagedCertificateIssuer{
		records: renewRecords,
		newSolver: func(masterACMEStateStore, string, string) (acmeflow.ChallengeSolver, error) {
			solverCalls++
			return nil, errors.New("cloudflare solver")
		},
	}
	renewAt := now.Add(-time.Hour).Format(time.RFC3339)
	if err := renewStore.SaveManagedCertificates(context.Background(), []storage.ManagedCertificateRow{
		managedCertificateToRow(ManagedCertificate{
			ID: 1, Domain: "broken.example.cn", Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns",
			CertificateType: "acme", Status: "active", Revision: 1,
			ACMEInfo: ManagedCertificateACMEInfo{Renew: renewAt},
		}),
		managedCertificateToRow(ManagedCertificate{
			ID: 2, Domain: "www.example.com", Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns",
			CertificateType: "acme", Status: "active", Revision: 2,
			ACMEInfo: ManagedCertificateACMEInfo{Renew: renewAt},
		}),
	}); err != nil {
		t.Fatal(err)
	}
	renewService := newManagedDNSTestService(renewStore, renewIssuer, now)
	err = renewService.RunRenewalPass(context.Background())
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("renewal err = %v", err)
	}
	broken := mustManagedCertificate(t, renewStore, 1)
	if broken.Status != "error" || broken.LastError == "" || strings.Contains(broken.LastError, secret) || !strings.Contains(broken.LastError, "unavailable") {
		t.Fatalf("renewed certificate = %+v", broken)
	}
	cloudflare := mustManagedCertificate(t, renewStore, 2)
	if cloudflare.Status != "active" || cloudflare.LastError != "" || solverCalls != 0 || len(renewRecords.ensured) != 0 {
		t.Fatalf("cloudflare certificate = %+v solver=%d ensured=%d", cloudflare, solverCalls, len(renewRecords.ensured))
	}

	issueStore := openManagedDNSTestStore(t)
	cloudflareIssuing := ManagedCertificate{
		ID: 3, Domain: "www.example.com", Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns",
		CertificateType: "acme", Status: "issuing", Revision: 1,
	}
	if err := issueStore.SaveManagedCertificates(context.Background(), []storage.ManagedCertificateRow{managedCertificateToRow(cloudflareIssuing)}); err != nil {
		t.Fatal(err)
	}
	_, err = newManagedDNSTestService(issueStore, renewIssuer, now).issueManagedCertificateInBackground(context.Background(), nil, 0, cloudflareIssuing, 1)
	if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "ACME_DNS_PROVIDER=cf") {
		t.Fatalf("issuing cloudflare err = %v", err)
	}
	stuck := mustManagedCertificate(t, issueStore, cloudflareIssuing.ID)
	if stuck.Status != "error" || stuck.LastError == "" || strings.Contains(stuck.LastError, secret) {
		t.Fatalf("issuing cloudflare certificate = %+v", stuck)
	}
}

func openManagedDNSTestStore(t *testing.T) *storage.GormStore {
	t.Helper()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func newManagedDNSTestService(store storage.Store, issuer managedCertificateRenewalIssuer, now time.Time) *certificateService {
	service := newCertificateServiceWithRenewal(config.Config{}, store, issuer)
	service.revisionMutation = true
	service.now = func() time.Time { return now }
	return service
}

func mustManagedCertificate(t *testing.T, store storage.Store, id int) ManagedCertificate {
	t.Helper()
	rows, err := store.ListManagedCertificates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cert, _, found := findManagedCertificateByID(rows, id)
	if !found {
		t.Fatalf("certificate %d not found", id)
	}
	return cert
}

type fakePluginDNSPropagation struct {
	waited []string
}

func (f *fakePluginDNSPropagation) ResolveCNAME(context.Context, string) (string, error) {
	return "", nil
}

func (f *fakePluginDNSPropagation) WaitTXT(_ context.Context, name, value, zone string) error {
	f.waited = append(f.waited, name+" "+value+" "+zone)
	return nil
}

func generateTestPrivateKeyPEM() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

func generateTestMasterCertificate(domain string, now time.Time, serial int64) ([]byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(90 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	parent := &x509.Certificate{
		SerialNumber:          big.NewInt(serial + 1000),
		Subject:               pkix.Name{CommonName: "Test CA"},
		NotBefore:             template.NotBefore,
		NotAfter:              template.NotAfter,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}
