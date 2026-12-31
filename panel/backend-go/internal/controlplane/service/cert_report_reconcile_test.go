package service

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestCertificateReportCapableAgentDoesNotInferIssuanceFromApply(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rules := []storage.HTTPRuleRow{{ID: 2, Enabled: true, FrontendURL: "https://media.example.com"}}
	for _, status := range []string{"pending", "error", "active"} {
		t.Run(status, func(t *testing.T) {
			cert := ManagedCertificate{
				ID: 1, Domain: "media.example.com", Enabled: true, Scope: "domain",
				IssuerMode: "local_http01", CertificateType: "acme", TargetAgentIDs: []string{"local"},
				Revision: 1, Status: status, LastError: "authorization failed",
				BackoffClass: "persistent", RetryCount: 1, NextRetryAtUnix: now.Add(time.Hour).Unix(),
			}
			rows := []storage.ManagedCertificateRow{managedCertificateToRow(cert)}
			// A previously applied revision can succeed without this certificate.
			// Its heartbeat must not claim that the current HTTPS rule was issued.
			got, changed := reconcileLocalHTTP01CertificatesForAgent(rows, "local", defaultLocalCapabilities,
				rules, 5, "success", "", nil, now)
			if changed || !reflect.DeepEqual(got, rows) {
				t.Fatalf("missing certificate report fabricated issuance: changed=%v certificate=%+v", changed, got[0])
			}
		})
	}
}

func TestCertificateHeartbeatMatchesOnlyOneIdentity(t *testing.T) {
	t.Parallel()
	const host = "media.example.com"
	first := storage.ManagedCertificateRow{ID: 1, Domain: host, Enabled: true, IssuerMode: "local_http01", TargetAgentIDs: `["local"]`}
	other := storage.ManagedCertificateRow{ID: 2, Domain: "MEDIA.example.com.", Enabled: true, IssuerMode: "master_cf_dns", TargetAgentIDs: `["remote"]`}
	disabled, remote := first, first
	disabled.ID, disabled.Enabled = 3, false
	remote.ID, remote.TargetAgentIDs = 4, `["remote"]`
	legacy := ManagedCertificateHeartbeatReport{Domain: host, Status: "active", MaterialHash: "legacy"}
	explicit := ManagedCertificateHeartbeatReport{ID: 1, Domain: "MEDIA.EXAMPLE.COM.:443", Status: "active", MaterialHash: "issued"}
	for _, tc := range []struct {
		name    string
		rows    []storage.ManagedCertificateRow
		reports []ManagedCertificateHeartbeatReport
		wantID  int
		hash    string
	}{
		{"explicit", []storage.ManagedCertificateRow{first, other}, []ManagedCertificateHeartbeatReport{explicit}, 1, "issued"},
		{"unknown ID", []storage.ManagedCertificateRow{first}, []ManagedCertificateHeartbeatReport{{ID: 7, Domain: host, Status: "active"}}, 0, ""},
		{"old domain", []storage.ManagedCertificateRow{first}, []ManagedCertificateHeartbeatReport{{ID: 1, Domain: "old.example.org", Status: "error"}}, 0, ""},
		{"late alongside current", []storage.ManagedCertificateRow{first}, []ManagedCertificateHeartbeatReport{explicit, {ID: 1, Domain: "old.example.org", Status: "error"}}, 1, "issued"},
		{"implicit master", []storage.ManagedCertificateRow{first, other}, []ManagedCertificateHeartbeatReport{{ID: 2, Domain: host, Status: "active", MaterialHash: "dns"}}, 2, "dns"},
		{"unique legacy", []storage.ManagedCertificateRow{other, disabled, remote}, []ManagedCertificateHeartbeatReport{legacy}, 2, "legacy"},
		{"ambiguous legacy", []storage.ManagedCertificateRow{first, other}, []ManagedCertificateHeartbeatReport{legacy}, 0, ""},
		{"conflicting legacy", []storage.ManagedCertificateRow{first}, []ManagedCertificateHeartbeatReport{legacy, {Domain: host, Status: "error"}}, 0, ""},
		{"explicit wins", []storage.ManagedCertificateRow{first}, []ManagedCertificateHeartbeatReport{explicit, legacy}, 1, "issued"},
		{"ambiguous extra", []storage.ManagedCertificateRow{first, other}, []ManagedCertificateHeartbeatReport{legacy, explicit}, 1, "issued"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, ids, alerts, changed := applyManagedCertificateHeartbeatReportsWithAlerts(tc.rows, "local", tc.reports, time.Unix(123, 0))
			if changed != (tc.wantID != 0) || len(alerts) != 0 || tc.wantID == 0 && !reflect.DeepEqual(tc.rows, rows) {
				t.Errorf("unexpected change: %+v %+v", rows, alerts)
			}
			for _, row := range rows {
				_, matched := ids[row.ID]
				report, ok := managedCertificateFromRow(row).AgentReports["local"]
				if matched != (row.ID == tc.wantID) || ok != matched || ok && (report.MaterialHash != tc.hash || report.identity.ID != row.ID || report.identity.Domain != host) {
					t.Errorf("certificate %d matched=%v report=%+v", row.ID, matched, report)
				}
			}
		})
	}
}

func TestCertificateReportIdentityIsPrivateAndSurvivesRenewal(t *testing.T) {
	t.Parallel()
	cert := ManagedCertificate{ID: 7, Domain: "media.example.com", Enabled: true, IssuerMode: "master_cf_dns", Status: "active"}
	report := ManagedCertificateHeartbeatReport{ID: cert.ID, Domain: cert.Domain, Status: "active", MaterialHash: "installed", NotAfter: "2026-01-02T03:04:05Z"}
	rows, _, _, _ := applyManagedCertificateHeartbeatReportsWithAlerts([]storage.ManagedCertificateRow{managedCertificateToRow(cert)}, "local",
		[]ManagedCertificateHeartbeatReport{report}, time.Unix(123, 0))
	stored := managedCertificateFromRow(rows[0])
	public := marshalJSON(stored.AgentReports, "{}")
	if strings.Contains(public, "certificate_id") || strings.Contains(public, "certificate_domain") || !strings.Contains(public, report.MaterialHash) {
		t.Errorf("unexpected public agent report: %s", public)
	}
	domain := "MEDIA.EXAMPLE.COM."
	echo := stored.AgentReports["local"]
	echo.identity = certificateReportIdentity{}
	updated, err := normalizeManagedCertificateInput(ManagedCertificateInput{Domain: &domain,
		AgentReports: &map[string]ManagedCertificateAgentReport{"local": echo}}, stored, cert.ID, "local", false)
	if err != nil {
		t.Fatal(err)
	}
	updated.Status = "issuing"
	row := managedCertificateToRow(updated)
	reloaded := managedCertificateFromRow(row)
	got := reloaded.AgentReports["local"]
	if row.Domain != cert.Domain || got.identity.ID != cert.ID || got.identity.Domain != cert.Domain || got.NotAfter != report.NotAfter {
		t.Errorf("renewal lost report: %+v", reloaded)
	}
	wrongID, wrongDomain := row, row
	wrongID.ID++
	wrongDomain.Domain = "other.example.com"
	for _, stale := range []storage.ManagedCertificateRow{wrongID, wrongDomain} {
		if len(managedCertificateFromRow(stale).AgentReports) != 0 {
			t.Errorf("stored report transferred to %d %s", stale.ID, stale.Domain)
		}
	}
}

func TestCertificateReportResetOnDomainChange(t *testing.T) {
	t.Parallel()
	cert := ManagedCertificate{ID: 1, Domain: "media.example.com", Enabled: true, IssuerMode: "local_http01", Status: "active",
		MaterialHash: "old", LastIssueAt: "2026-01-01T00:00:00Z", NotAfter: "2026-04-01T00:00:00Z",
		ACMEInfo: ManagedCertificateACMEInfo{MainDomain: "media.example.com"}, RetryCount: 1, NextRetryAtUnix: 10, BackoffClass: "persistent",
		AgentReports: map[string]ManagedCertificateAgentReport{"local": {Status: "active", MaterialHash: "old"}}}
	for _, domain := range []string{"MEDIA.example.com.", "new.example.com"} {
		next, err := normalizeManagedCertificateInput(ManagedCertificateInput{Domain: &domain, AgentReports: &cert.AgentReports}, cert, cert.ID, "local", false)
		if err != nil {
			t.Fatal(err)
		}
		if domain == "new.example.com" {
			if len(next.AgentReports) != 0 || next.Status != "pending" || next.NotAfter != "" || next.LastIssueAt != "" || next.MaterialHash != "" ||
				next.ACMEInfo.MainDomain != "" || next.NextRetryAtUnix != 0 || next.RetryCount != 0 || next.BackoffClass != "" {
				t.Errorf("installation survived a domain change: %+v", next)
			}
		} else if !reflect.DeepEqual(cert.AgentReports, next.AgentReports) || next.Status != "active" || next.NotAfter != cert.NotAfter {
			t.Errorf("same domain lost its installed leaf: %+v", next)
		}
	}
}

func TestCertificateReconcilePreservesExplicitReportAndLegacyFallback(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cert := ManagedCertificate{
		ID: 1, Domain: "media.example.com", Enabled: true, Scope: "domain",
		IssuerMode: "local_http01", CertificateType: "acme", TargetAgentIDs: []string{"local"},
		Revision: 1, Status: "pending",
	}
	rows := []storage.ManagedCertificateRow{managedCertificateToRow(cert)}
	rules := []storage.HTTPRuleRow{{ID: 2, Enabled: true, FrontendURL: "https://media.example.com"}}
	legacy, changed := reconcileLocalHTTP01CertificatesForAgent(rows, "local", []string{"cert_install", "local_acme"},
		rules, 5, "success", "", nil, now)
	if !changed || legacy[0].Status != "active" {
		t.Fatal("legacy agent without certificate reports lost compatibility")
	}
	report := ManagedCertificateHeartbeatReport{
		ID: 1, Status: "active", MaterialHash: "issued-material", LastIssueAt: now.Format(time.RFC3339),
		NotAfter: now.Add(90 * 24 * time.Hour).Format(time.RFC3339),
	}
	reported, ids, changed := applyManagedCertificateHeartbeatReports(rows, "local", []ManagedCertificateHeartbeatReport{report}, now)
	if !changed || reported[0].Status != "active" || reported[0].MaterialHash != report.MaterialHash {
		t.Fatal("explicit issuance report was not applied")
	}
	got, changed := reconcileLocalHTTP01CertificatesForAgent(reported, "local", defaultLocalCapabilities,
		rules, 5, "success", "", ids, now.Add(time.Minute))
	if changed || !reflect.DeepEqual(got, reported) {
		t.Fatal("configuration heartbeat rewrote certificate issuance metadata")
	}
}
