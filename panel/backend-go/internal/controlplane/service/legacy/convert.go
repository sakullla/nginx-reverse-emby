// Package legacy converts rule-era data (HTTP rules, L4 rules, access
// services and their relay listeners) into services. The pure conversion core
// is storage.ConvertLegacyServices so the storage-side startup migration can
// call it directly; this package is the service-layer entry point used by the
// v1 backup import and documents the report types.
package legacy

import "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"

type (
	// Report documents a conversion: converted and merged items, managed
	// listeners, reassigned IDs, and every unmapped (kept verbatim in
	// options.legacy_unmapped), skipped or notable source object.
	Report     = storage.ServiceMigrationReport
	Item       = storage.ServiceMigrationItem
	Merge      = storage.ServiceMigrationMerge
	Issue      = storage.ServiceMigrationIssue
	Reassigned = storage.ServiceMigrationReassigned
)

// ConvertToServices converts rule-era rows into services. Every HTTP rule
// becomes a web service and every L4 rule a port service keeping its ID,
// agent, entry token, revision and runtime fields; access services are folded
// into their rule's service (name, service agent, relay port/host, probes,
// client confirmation, managed listener; an in-flight entry move becomes a
// replace cutover). listenerOwnership maps relay listener IDs to the owning
// service (relay_listeners.managed_by_service_id).
func ConvertToServices(
	httpRules []storage.HTTPRuleRow,
	l4Rules []storage.L4RuleRow,
	accessServices []storage.AccessServiceRow,
	listeners []storage.RelayListenerRow,
) (services []storage.Service, listenerOwnership map[int]int, report Report) {
	result := storage.ConvertLegacyServices(storage.LegacyServiceInput{
		HTTPRules:      httpRules,
		L4Rules:        l4Rules,
		AccessServices: accessServices,
		RelayListeners: listeners,
	})
	return result.Services, result.ListenerOwnership, result.Report
}
