package storage

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// Test seams shared with the external SQLite lifecycle scenarios in
// service_center_migration_integration_test.go.

// SetServiceCenterMigrationFailpointForTest installs a migration failpoint for
// the duration of the test. Tests using it must not run in parallel.
func SetServiceCenterMigrationFailpointForTest(t testing.TB, fn func(stage string) error) {
	t.Helper()
	previous := serviceCenterMigrationFailpoint
	serviceCenterMigrationFailpoint = fn
	t.Cleanup(func() { serviceCenterMigrationFailpoint = previous })
}

// RawDBForTest exposes the store connection for fixture setup and assertions.
func RawDBForTest(store *GormStore) *gorm.DB { return store.db }

func TestVerifyServiceCenterProjectionAcceptsConvertedRules(t *testing.T) {
	httpRows, l4Rows := compileTestRows()
	listeners := []RelayListenerRow{{ID: 5, AgentID: "edge-b"}, {ID: 6, AgentID: "edge-b"}, {ID: 7, AgentID: "edge-c"}}
	input := LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows, RelayListeners: listeners}
	conversion := ConvertLegacyServices(input)
	if err := VerifyServiceCenterProjection(input, conversion.Report, conversion.Services, listeners); err != nil {
		t.Fatalf("converted rules must project identically: %v", err)
	}
}

func TestVerifyServiceCenterProjectionRejectsDrift(t *testing.T) {
	httpRows, l4Rows := compileTestRows()
	listeners := []RelayListenerRow{{ID: 5, AgentID: "edge-b"}, {ID: 6, AgentID: "edge-b"}, {ID: 7, AgentID: "edge-c"}}
	input := LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows, RelayListeners: listeners}
	tests := []struct {
		name   string
		mutate func(services []Service, listeners []RelayListenerRow) []RelayListenerRow
		want   string
	}{
		{"http spec", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			services[0].Entry.FrontendURL = "https://other.example.com"
			return l
		}, "HTTP rules"},
		{"disabled l4 spec", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			services[1].Entry.ListenPort = 101
			return l
		}, "L4 rule specs"},
		{"entry token", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			services[0].EntryToken = "changed"
			return l
		}, "HTTP entry identity"},
		{"enabled flag", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			services[1].Enabled = true
			return l
		}, "L4 entry identity"},
		{"moved agent", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			services[0].EntryAgentID = "edge-z"
			return l
		}, "HTTP entry identity"},
		{"relay path", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			services[0].Routing.PathMode = ServicePathDirect
			return l
		}, "HTTP rules"},
		{"relay listener", func(services []Service, l []RelayListenerRow) []RelayListenerRow {
			l = append([]RelayListenerRow(nil), l...)
			l[0].ListenPort = 9999
			return l
		}, "relay listeners"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conversion := ConvertLegacyServices(input)
			after := tt.mutate(conversion.Services, listeners)
			err := VerifyServiceCenterProjection(input, conversion.Report, conversion.Services, after)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("drift must be reported as %q, got %v", tt.want, err)
			}
		})
	}
}

func TestVerifyServiceCenterProjectionAllowsReportedReassignment(t *testing.T) {
	httpRows, l4Rows := compileTestRows()
	l4Rows[0].ID = httpRows[0].ID // damaged data: one ID used by two rules
	input := LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows}
	conversion := ConvertLegacyServices(input)
	if len(conversion.Report.Reassigned) != 1 {
		t.Fatalf("reassigned = %+v", conversion.Report.Reassigned)
	}
	if err := VerifyServiceCenterProjection(input, conversion.Report, conversion.Services, nil); err != nil {
		t.Fatalf("a reported reassignment is the only accepted identity change: %v", err)
	}
	conversion.Report.Reassigned = nil
	if err := VerifyServiceCenterProjection(input, conversion.Report, conversion.Services, nil); err == nil {
		t.Fatalf("an unreported ID change must fail the self-check")
	}
}

func TestServiceCenterMigrationErrorNamesBackups(t *testing.T) {
	err := &ServiceCenterMigrationError{
		Stage:   "convert",
		Backups: ServiceCenterMigrationBackups{Archive: "/data/backups/pre-service-center-x.tar.gz", Database: "/data/backups/pre-service-center-x.db"},
		Err:     errors.New("boom"),
	}
	message := err.Error()
	for _, want := range []string{"boom", "rolled back", "/data/backups/pre-service-center-x.tar.gz", "/data/backups/pre-service-center-x.db", "v1 backup", "panel.db"} {
		if !strings.Contains(message, want) {
			t.Fatalf("error %q must mention %q", message, want)
		}
	}
	if !errors.Is(err, err.Err) {
		t.Fatalf("cause must be unwrappable")
	}
	backup := (&ServiceCenterMigrationError{Stage: "backup", Err: errors.New("no exporter")}).Error()
	if !strings.Contains(backup, "not started") || strings.Contains(backup, "pre-migration backups") {
		t.Fatalf("backup failure message = %q", backup)
	}
}
