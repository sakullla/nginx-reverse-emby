package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	goagent "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"golang.org/x/crypto/bcrypt"
)

func r1BoolPtr(v bool) *bool    { return &v }
func r1IntPtr(v int) *int       { return &v }
func r1StrPtr(v string) *string { return &v }

func newR1TestRuleService(t *testing.T) (*ruleService, *storage.GormStore) {
	t.Helper()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewRuleService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store), store
}

func TestHTTPRuleR1RedirectValidationAndConflictDetection(t *testing.T) {
	ctx := context.Background()
	svc, _ := newR1TestRuleService(t)
	base := HTTPRule{
		AgentID:     "local",
		FrontendURL: "https://media.example.com/emby",
		Backends:    []HTTPRuleBackend{{URL: "http://127.0.0.1:8096"}},
	}

	// Default status is 301 when redirect_http_to_https is enabled.
	got, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		RedirectHTTPToHTTPS: r1BoolPtr(true),
	}, base, 1)
	if err != nil {
		t.Fatalf("normalizeHTTPRuleInput() error = %v", err)
	}
	if !got.RedirectHTTPToHTTPS || got.RedirectHTTPStatus != 301 {
		t.Fatalf("got redirect=(%t, %d), want (true, 301)", got.RedirectHTTPToHTTPS, got.RedirectHTTPStatus)
	}

	// 308 is accepted.
	got308, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		RedirectHTTPToHTTPS: r1BoolPtr(true),
		RedirectHTTPStatus:  r1IntPtr(308),
	}, base, 1)
	if err != nil || got308.RedirectHTTPStatus != 308 {
		t.Fatalf("expected 308 redirect, got=%+v err=%v", got308, err)
	}

	// Invalid status code 302 rejected.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		RedirectHTTPToHTTPS: r1BoolPtr(true),
		RedirectHTTPStatus:  r1IntPtr(302),
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for status 302, got %v", err)
	}

	// Plain http:// frontend rejected.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		FrontendURL:         r1StrPtr("http://media.example.com/emby"),
		RedirectHTTPToHTTPS: r1BoolPtr(true),
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for http:// redirect, got %v", err)
	}

	// https:// on port 80 with redirect enabled rejected.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		FrontendURL:         r1StrPtr("https://media.example.com:80/emby"),
		RedirectHTTPToHTTPS: r1BoolPtr(true),
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for https://:80 redirect, got %v", err)
	}

	// Conflict detection: explicit :80 HTTP rule vs HTTPS redirect_http_to_https on same host+path.
	httpsRedirectRow := httpRuleToRow(got)
	httpsRedirectRow.ID = 10
	explicit80Row := storage.HTTPRuleRow{
		ID:          11,
		AgentID:     "local",
		FrontendURL: "http://media.example.com/emby",
		Enabled:     true,
	}
	if err := validateUniqueHTTPFrontendBinding([]storage.HTTPRuleRow{httpsRedirectRow, explicit80Row}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when explicit :80 rule collides with HTTPS redirect, got %v", err)
	}
	if err := validateUniqueHTTPFrontendBinding([]storage.HTTPRuleRow{explicit80Row, httpsRedirectRow}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict in reverse order, got %v", err)
	}

	// Non-conflicting explicit :80 rule on a different host is allowed.
	otherHost80Row := storage.HTTPRuleRow{
		ID:          12,
		AgentID:     "local",
		FrontendURL: "http://other.example.com/emby",
		Enabled:     true,
	}
	if err := validateUniqueHTTPFrontendBinding([]storage.HTTPRuleRow{httpsRedirectRow, otherHost80Row}); err != nil {
		t.Fatalf("unexpected conflict for different host: %v", err)
	}

	// HTTPS listener on port 80 conflicts with any rule synthesizing an HTTP redirect on port 80 (both orderings).
	httpsPort80Row := storage.HTTPRuleRow{
		ID:          13,
		AgentID:     "local",
		FrontendURL: "https://other.example.com:80/",
		Enabled:     true,
	}
	if err := validateUniqueHTTPFrontendBinding([]storage.HTTPRuleRow{httpsPort80Row, httpsRedirectRow}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when another rule binds https://...:80 alongside redirect_http_to_https, got %v", err)
	}
	if err := validateUniqueHTTPFrontendBinding([]storage.HTTPRuleRow{httpsRedirectRow, httpsPort80Row}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict in reverse order for https://...:80 vs redirect_http_to_https, got %v", err)
	}
}

func TestHTTPRuleR1HTTP3TriState(t *testing.T) {
	ctx := context.Background()
	svc, _ := newR1TestRuleService(t)
	base := HTTPRule{
		ID:          2,
		AgentID:     "local",
		FrontendURL: "https://h3.example.com/",
		Backends:    []HTTPRuleBackend{{URL: "http://127.0.0.1:8096"}},
	}

	// Set explicit true via JSON.
	var inTrue HTTPRuleInput
	if err := json.Unmarshal([]byte(`{"http3_enabled":true}`), &inTrue); err != nil {
		t.Fatal(err)
	}
	rTrue, err := svc.normalizeHTTPRuleInput(ctx, inTrue, base, 2)
	if err != nil || rTrue.HTTP3Enabled == nil || !*rTrue.HTTP3Enabled {
		t.Fatalf("expected http3_enabled=true, got=%+v err=%v", rTrue.HTTP3Enabled, err)
	}

	// Omitted field preserves existing true.
	var inOmitted HTTPRuleInput
	if err := json.Unmarshal([]byte(`{"enabled":true}`), &inOmitted); err != nil {
		t.Fatal(err)
	}
	rPreserved, err := svc.normalizeHTTPRuleInput(ctx, inOmitted, rTrue, 2)
	if err != nil || rPreserved.HTTP3Enabled == nil || !*rPreserved.HTTP3Enabled {
		t.Fatalf("expected omitted http3_enabled to preserve true, got=%+v err=%v", rPreserved.HTTP3Enabled, err)
	}

	// Explicit null resets to inherit (nil).
	var inNull HTTPRuleInput
	if err := json.Unmarshal([]byte(`{"http3_enabled":null}`), &inNull); err != nil {
		t.Fatal(err)
	}
	rInherit, err := svc.normalizeHTTPRuleInput(ctx, inNull, rTrue, 2)
	if err != nil || rInherit.HTTP3Enabled != nil {
		t.Fatalf("expected explicit null to reset http3_enabled to nil, got=%+v err=%v", rInherit.HTTP3Enabled, err)
	}

	// http:// frontend rejects http3_enabled=true.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		FrontendURL:  r1StrPtr("http://plain.example.com/"),
		HTTP3Enabled: OptionalBool{Set: true, Value: r1BoolPtr(true)},
	}, base, 2); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for http3_enabled on http:// rule, got %v", err)
	}
}

func TestHTTPRuleR1BasicAuthHashingPreservationAndRedaction(t *testing.T) {
	ctx := context.Background()
	svc, _ := newR1TestRuleService(t)
	base := HTTPRule{
		AgentID:     "local",
		FrontendURL: "https://auth.example.com/",
		Backends:    []HTTPRuleBackend{{URL: "http://127.0.0.1:8096"}},
	}

	// Create rule with Basic Auth user.
	created, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		BasicAuth: &HTTPBasicAuthInput{
			Enabled: true,
			Realm:   "Emby Vault",
			Users: []HTTPBasicAuthUserInput{
				{Username: "alice", Password: "top-secret-password"},
			},
		},
	}, base, 5)
	if err != nil {
		t.Fatalf("create basic_auth error = %v", err)
	}
	if created.BasicAuth == nil || len(created.BasicAuth.Users) != 1 {
		t.Fatalf("unexpected basic_auth: %+v", created.BasicAuth)
	}
	origHash := created.BasicAuth.Users[0].PasswordHash
	if err := bcrypt.CompareHashAndPassword([]byte(origHash), []byte("top-secret-password")); err != nil {
		t.Fatalf("stored hash does not match password: %v", err)
	}

	// Redaction and JSON marshaling MUST NOT expose plaintext password or bcrypt hash.
	redacted := redactHTTPRule(created)
	if redacted.BasicAuth.Users[0].PasswordHash != "" || !redacted.BasicAuth.Users[0].HasPassword {
		t.Fatalf("expected redacted user with HasPassword=true and empty hash, got %+v", redacted.BasicAuth.Users[0])
	}
	wireJSON, err := json.Marshal(redacted)
	if err != nil {
		t.Fatal(err)
	}
	wireStr := string(wireJSON)
	if strings.Contains(wireStr, "top-secret-password") || strings.Contains(wireStr, "$2a$") || strings.Contains(wireStr, "$2b$") || strings.Contains(wireStr, "password_hash") {
		t.Fatalf("redacted API JSON leaked secret material: %s", wireStr)
	}

	// Persist to row and reload unredacted, then edit without re-entering password -> hash must be preserved.
	row := httpRuleToRow(created)
	reloaded := httpRuleFromRow(row)
	updated, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		BasicAuth: &HTTPBasicAuthInput{
			Enabled: true,
			Realm:   "Emby Vault Updated",
			Users: []HTTPBasicAuthUserInput{
				{Username: "alice", Password: ""},
			},
		},
	}, reloaded, 5)
	if err != nil {
		t.Fatalf("update preserving password error = %v", err)
	}
	if updated.BasicAuth.Users[0].PasswordHash != origHash {
		t.Fatalf("expected existing bcrypt hash to be preserved on blank password edit")
	}

	// New user without password must be rejected.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		BasicAuth: &HTTPBasicAuthInput{
			Enabled: true,
			Users:   []HTTPBasicAuthUserInput{{Username: "bob", Password: ""}},
		},
	}, reloaded, 5); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for new user without password, got %v", err)
	}

	// Enabled with 0 users must be rejected.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		BasicAuth: &HTTPBasicAuthInput{Enabled: true, Users: nil},
	}, reloaded, 5); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for enabled basic_auth with no users, got %v", err)
	}
}

func TestHTTPRuleR1HeadersSecurityCORSUpstreamValidationAndSnapshotRoundTrip(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	svc := NewRuleService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	base := HTTPRule{
		AgentID:     "local",
		FrontendURL: "https://full.example.com:8443/app",
		Backends:    []HTTPRuleBackend{{URL: "https://10.0.0.5:8920"}},
	}

	// Validation errors.
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		ResponseHeaders: &[]HTTPResponseHeader{{Name: "Bad Header:", Value: "x"}},
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected invalid header name error, got %v", err)
	}
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		ResponseHeaders: &[]HTTPResponseHeader{{Name: "X-Test", Value: "a\r\nb"}},
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected CR/LF header value error, got %v", err)
	}
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		SecurityHeaders: &HTTPSecurityHeaders{XFrameOptions: "ALLOWALL"},
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected invalid x_frame_options error, got %v", err)
	}
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		CORS: &HTTPCORSConfig{Enabled: true, AllowOrigins: []string{"*"}, AllowCredentials: true},
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected CORS wildcard+credentials error, got %v", err)
	}
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		UpstreamTLS: &HTTPUpstreamTLS{ServerName: "https://bad:443"},
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected invalid upstream_tls server_name error, got %v", err)
	}
	if _, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		Timeouts: &HTTPTimeouts{DialMs: -1},
	}, base, 1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected negative timeout error, got %v", err)
	}

	// Full valid R1 rule round-trip: normalize -> SQLite -> List (redacted) & Snapshot -> go-agent Snapshot.
	rule, err := svc.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		RedirectHTTPToHTTPS: r1BoolPtr(true),
		RedirectHTTPStatus:  r1IntPtr(308),
		HTTP3Enabled:        OptionalBool{Set: true, Value: r1BoolPtr(true)},
		BasicAuth: &HTTPBasicAuthInput{
			Enabled: true,
			Realm:   "Media",
			Users:   []HTTPBasicAuthUserInput{{Username: "viewer", Password: "pass123"}},
		},
		ResponseHeaders: &[]HTTPResponseHeader{
			{Name: "X-Frame-Custom", Value: "yes", Operation: "set"},
			{Name: "Server", Operation: "delete"},
		},
		SecurityHeaders: &HTTPSecurityHeaders{
			HSTS:                  true,
			HSTSMaxAge:            31536000,
			HSTSIncludeSubDomains: true,
			XFrameOptions:         "SAMEORIGIN",
			ReferrerPolicy:        "strict-origin-when-cross-origin",
		},
		CORS: &HTTPCORSConfig{
			Enabled:          true,
			AllowOrigins:     []string{"https://web.example.com"},
			AllowMethods:     []string{"GET", "POST"},
			AllowHeaders:     []string{"Authorization"},
			ExposeHeaders:    []string{"X-Req-Id"},
			AllowCredentials: true,
			MaxAge:           3600,
		},
		UpstreamTLS: &HTTPUpstreamTLS{
			InsecureSkipVerify: true,
			ServerName:         "origin.internal",
		},
		Timeouts: &HTTPTimeouts{
			DialMs:           2000,
			TLSHandshakeMs:   3000,
			ResponseHeaderMs: 15000,
		},
	}, base, 99)
	if err != nil {
		t.Fatalf("normalize valid R1 rule error = %v", err)
	}
	if err := store.SaveHTTPRules(ctx, "local", []storage.HTTPRuleRow{httpRuleToRow(rule)}); err != nil {
		t.Fatalf("SaveHTTPRules() error = %v", err)
	}

	// RuleService.List returns redacted BasicAuth.
	listed, err := svc.List(ctx, "local")
	if err != nil || len(listed) != 1 {
		t.Fatalf("List() rules=%+v err=%v", listed, err)
	}
	if listed[0].BasicAuth == nil || len(listed[0].BasicAuth.Users) != 1 || listed[0].BasicAuth.Users[0].PasswordHash != "" || !listed[0].BasicAuth.Users[0].HasPassword {
		t.Fatalf("List() did not properly redact basic_auth: %+v", listed[0].BasicAuth)
	}

	// Snapshot delivered to agent preserves bcrypt hash and all R1 fields.
	snap, err := store.LoadLocalSnapshot(ctx, "local")
	if err != nil {
		t.Fatalf("LoadLocalSnapshot() error = %v", err)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	var agentSnap goagent.Snapshot
	if err := json.Unmarshal(raw, &agentSnap); err != nil {
		t.Fatal(err)
	}
	if len(agentSnap.Rules) != 1 {
		t.Fatalf("expected 1 rule in agent snapshot, got %d", len(agentSnap.Rules))
	}
	ar := agentSnap.Rules[0]
	if !ar.RedirectHTTPToHTTPS || ar.RedirectHTTPStatus != 308 || ar.HTTP3Enabled == nil || !*ar.HTTP3Enabled {
		t.Fatalf("redirect/http3 mismatch in agent snapshot: %+v", ar)
	}
	if ar.BasicAuth == nil || !ar.BasicAuth.Enabled || len(ar.BasicAuth.Users) != 1 || bcrypt.CompareHashAndPassword([]byte(ar.BasicAuth.Users[0].PasswordHash), []byte("pass123")) != nil {
		t.Fatalf("basic_auth bcrypt hash missing/invalid in agent snapshot: %+v", ar.BasicAuth)
	}
	if len(ar.ResponseHeaders) != 2 || ar.SecurityHeaders == nil || !ar.SecurityHeaders.HSTS || ar.CORS == nil || !ar.CORS.Enabled || ar.UpstreamTLS == nil || ar.UpstreamTLS.ServerName != "origin.internal" || ar.Timeouts == nil || ar.Timeouts.ResponseHeaderMs != 15000 {
		t.Fatalf("R1 fields mismatch in agent snapshot: %+v", ar)
	}
}

func TestHTTPRuleR1BackupExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	srcCfg := config.Config{LocalAgentID: "local", EnableLocalAgent: true, DataDir: t.TempDir()}
	srcStore, err := storage.NewSQLiteStore(srcCfg.DataDir, "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srcStore.Close() })

	srcRules := NewRuleService(srcCfg, srcStore)
	base := HTTPRule{
		AgentID:     "local",
		FrontendURL: "https://backup-r1.example.com:8443/app",
		Backends:    []HTTPRuleBackend{{URL: "https://10.0.0.9:8920"}},
	}
	normalized, err := srcRules.normalizeHTTPRuleInput(ctx, HTTPRuleInput{
		RedirectHTTPToHTTPS: r1BoolPtr(true),
		RedirectHTTPStatus:  r1IntPtr(308),
		HTTP3Enabled:        OptionalBool{Set: true, Value: r1BoolPtr(true)},
		BasicAuth: &HTTPBasicAuthInput{
			Enabled: true,
			Realm:   "Backup Vault",
			Users:   []HTTPBasicAuthUserInput{{Username: "ops", Password: "backup-secret-password"}},
		},
		ResponseHeaders: &[]HTTPResponseHeader{
			{Name: "X-Edge", Value: "nre", Operation: "set"},
			{Name: "X-Powered-By", Operation: "delete"},
		},
		SecurityHeaders: &HTTPSecurityHeaders{
			HSTS:                  true,
			HSTSMaxAge:            63072000,
			HSTSIncludeSubDomains: true,
			HSTSPreload:           true,
			XFrameOptions:         "DENY",
			ReferrerPolicy:        "no-referrer",
		},
		CORS: &HTTPCORSConfig{
			Enabled:          true,
			AllowOrigins:     []string{"https://console.example.com"},
			AllowMethods:     []string{"GET", "POST"},
			AllowHeaders:     []string{"Authorization"},
			ExposeHeaders:    []string{"X-Trace-Id"},
			AllowCredentials: true,
			MaxAge:           900,
		},
		UpstreamTLS: &HTTPUpstreamTLS{
			InsecureSkipVerify: true,
			ServerName:         "origin.backup.internal",
		},
		Timeouts: &HTTPTimeouts{
			DialMs:           1500,
			TLSHandshakeMs:   2500,
			ResponseHeaderMs: 12000,
		},
	}, base, 7)
	if err != nil {
		t.Fatalf("normalizeHTTPRuleInput() error = %v", err)
	}
	origHash := normalized.BasicAuth.Users[0].PasswordHash
	if err := srcStore.SaveHTTPRules(ctx, "local", []storage.HTTPRuleRow{httpRuleToRow(normalized)}); err != nil {
		t.Fatalf("SaveHTTPRules() error = %v", err)
	}

	// A rule-era (v1) backup of the rule imports as a service.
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

	res, err := NewBackupService(dstCfg, dstStore).Import(ctx, archive)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if res.Summary.Imported.Services != 1 || res.Summary.Converted != 1 {
		t.Fatalf("expected 1 imported service, got summary=%+v report=%+v", res.Summary, res.Report)
	}

	services, err := dstStore.ListServices(ctx)
	if err != nil || len(services) != 1 {
		t.Fatalf("dst ListServices() services=%d err=%v", len(services), err)
	}
	compiled, err := storage.CompileServiceRows(services[0])
	if err != nil || len(compiled.HTTPRules) != 1 {
		t.Fatalf("CompileServiceRows() rows=%+v err=%v", compiled, err)
	}
	restored := httpRuleFromRow(compiled.HTTPRules[0])
	if !restored.RedirectHTTPToHTTPS || restored.RedirectHTTPStatus != 308 {
		t.Fatalf("restored redirect mismatch: %+v", restored)
	}
	if restored.HTTP3Enabled == nil || !*restored.HTTP3Enabled {
		t.Fatalf("restored http3_enabled mismatch: %+v", restored.HTTP3Enabled)
	}
	if restored.BasicAuth == nil || !restored.BasicAuth.Enabled || restored.BasicAuth.Realm != "Backup Vault" || len(restored.BasicAuth.Users) != 1 {
		t.Fatalf("restored basic_auth mismatch: %+v", restored.BasicAuth)
	}
	if restored.BasicAuth.Users[0].PasswordHash != origHash {
		t.Fatalf("expected backup import to preserve exact bcrypt hash without re-hashing")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(restored.BasicAuth.Users[0].PasswordHash), []byte("backup-secret-password")); err != nil {
		t.Fatalf("restored bcrypt hash verification failed: %v", err)
	}
	if len(restored.ResponseHeaders) != 2 || restored.ResponseHeaders[0].Name != "X-Edge" || restored.ResponseHeaders[1].Operation != "delete" {
		t.Fatalf("restored response_headers mismatch: %+v", restored.ResponseHeaders)
	}
	if restored.SecurityHeaders == nil || !restored.SecurityHeaders.HSTS || restored.SecurityHeaders.HSTSMaxAge != 63072000 || !restored.SecurityHeaders.HSTSPreload || restored.SecurityHeaders.XFrameOptions != "DENY" || restored.SecurityHeaders.ReferrerPolicy != "no-referrer" {
		t.Fatalf("restored security_headers mismatch: %+v", restored.SecurityHeaders)
	}
	if restored.CORS == nil || !restored.CORS.Enabled || !restored.CORS.AllowCredentials || restored.CORS.MaxAge != 900 || len(restored.CORS.AllowOrigins) != 1 {
		t.Fatalf("restored cors mismatch: %+v", restored.CORS)
	}
	if restored.UpstreamTLS == nil || !restored.UpstreamTLS.InsecureSkipVerify || restored.UpstreamTLS.ServerName != "origin.backup.internal" {
		t.Fatalf("restored upstream_tls mismatch: %+v", restored.UpstreamTLS)
	}
	if restored.Timeouts == nil || restored.Timeouts.DialMs != 1500 || restored.Timeouts.TLSHandshakeMs != 2500 || restored.Timeouts.ResponseHeaderMs != 12000 {
		t.Fatalf("restored timeouts mismatch: %+v", restored.Timeouts)
	}

	// Malformed non-bcrypt password_hash in backup must be rejected.
	if _, err := normalizeBackupHTTPBasicAuth(&storage.HTTPBasicAuth{
		Enabled: true,
		Users:   []storage.HTTPBasicAuthUser{{Username: "ops", PasswordHash: "not-a-bcrypt-hash"}},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for invalid bcrypt hash in backup, got %v", err)
	}
}
