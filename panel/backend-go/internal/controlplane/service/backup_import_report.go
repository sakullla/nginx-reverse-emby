package service

import "encoding/json"

type BackupImportResult struct {
	Manifest BackupManifest      `json:"manifest"`
	Summary  BackupImportSummary `json:"summary"`
	Report   BackupImportReport  `json:"report"`
}

type BackupImportSummary struct {
	Imported               BackupCounts `json:"imported"`
	SkippedConflict        BackupCounts `json:"skipped_conflict"`
	SkippedInvalid         BackupCounts `json:"skipped_invalid"`
	SkippedMissingMaterial BackupCounts `json:"skipped_missing_material"`
	// Converted counts v1 rules converted into services; Unconvertible counts
	// values that could not be represented as-is (see BackupImportReport).
	Converted     int `json:"converted"`
	Unconvertible int `json:"unconvertible"`
}

type BackupImportReport struct {
	Imported               []BackupImportItem `json:"imported"`
	SkippedConflict        []BackupImportItem `json:"skipped_conflict"`
	SkippedInvalid         []BackupImportItem `json:"skipped_invalid"`
	SkippedMissingMaterial []BackupImportItem `json:"skipped_missing_material"`
	// Converted lists every v1 HTTP/L4 rule that became a service, with the
	// source rule identity and the resulting service.
	Converted []BackupConvertedItem `json:"converted"`
	// Unconvertible lists what could not become (part of) a service: v1 rules
	// rejected by validation (also listed in skipped_invalid), rule-era values
	// kept verbatim in options.legacy_unmapped (preserved=true), conversion
	// warnings, and v2 state that is not restored such as an in-flight cutover
	// (preserved=false).
	Unconvertible []BackupUnconvertibleItem `json:"unconvertible"`
	// Notes explains package-level limits of the import that are not tied
	// to a single item, such as what a v1 package cannot restore.
	Notes []BackupImportNote `json:"notes"`
}

// BackupImportNoteV1NoAccessServices: a v1 package carries no access service
// grouping, so merged services and service-managed relay listeners cannot be
// restored from it.
const BackupImportNoteV1NoAccessServices = "v1_no_access_services"

// BackupImportNote is a package-level remark about the import.
type BackupImportNote struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type BackupImportItem struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Reason string `json:"reason,omitempty"`
}

// BackupConvertedItem records one v1 rule converted into a service.
type BackupConvertedItem struct {
	SourceKind    string `json:"source_kind"`
	SourceKey     string `json:"source_key"`
	SourceAgentID string `json:"source_agent_id"`
	SourceID      int    `json:"source_id"`
	ServiceID     int    `json:"service_id"`
	ServiceKind   string `json:"service_kind"`
	Name          string `json:"name"`
	EntryAgentID  string `json:"entry_agent_id"`
	PathMode      string `json:"path_mode"`
}

// BackupUnconvertibleItem records a value that could not be converted or
// restored as-is.
type BackupUnconvertibleItem struct {
	SourceKind string          `json:"source_kind"`
	SourceKey  string          `json:"source_key"`
	ServiceID  int             `json:"service_id,omitempty"`
	Field      string          `json:"field,omitempty"`
	Value      json.RawMessage `json:"value,omitempty"`
	Reason     string          `json:"reason"`
	Preserved  bool            `json:"preserved"`
}

func newBackupImportResult(manifest BackupManifest) BackupImportResult {
	return BackupImportResult{
		Manifest: manifest,
		Summary:  BackupImportSummary{},
		Report: BackupImportReport{
			Imported:               []BackupImportItem{},
			SkippedConflict:        []BackupImportItem{},
			SkippedInvalid:         []BackupImportItem{},
			SkippedMissingMaterial: []BackupImportItem{},
			Converted:              []BackupConvertedItem{},
			Unconvertible:          []BackupUnconvertibleItem{},
			Notes:                  []BackupImportNote{},
		},
	}
}

func (r *BackupImportResult) addImported(kind string, key string) {
	r.Report.Imported = append(r.Report.Imported, BackupImportItem{Kind: kind, Key: key})
	r.Summary.Imported.increment(kind)
}

func (r *BackupImportResult) addSkippedConflict(kind string, key string, reason string) {
	r.Report.SkippedConflict = append(r.Report.SkippedConflict, BackupImportItem{Kind: kind, Key: key, Reason: reason})
	r.Summary.SkippedConflict.increment(kind)
}

func (r *BackupImportResult) addSkippedInvalid(kind string, key string, reason string) {
	r.Report.SkippedInvalid = append(r.Report.SkippedInvalid, BackupImportItem{Kind: kind, Key: key, Reason: reason})
	r.Summary.SkippedInvalid.increment(kind)
}

func (r *BackupImportResult) addSkippedMissingMaterial(kind string, key string, reason string) {
	r.Report.SkippedMissingMaterial = append(r.Report.SkippedMissingMaterial, BackupImportItem{Kind: kind, Key: key, Reason: reason})
	r.Summary.SkippedMissingMaterial.increment(kind)
}

func (r *BackupImportResult) addConverted(item BackupConvertedItem) {
	r.Report.Converted = append(r.Report.Converted, item)
	r.Summary.Converted++
}

func (r *BackupImportResult) addUnconvertible(item BackupUnconvertibleItem) {
	r.Report.Unconvertible = append(r.Report.Unconvertible, item)
	r.Summary.Unconvertible++
}

func (r *BackupImportResult) addNote(code string, message string) {
	r.Report.Notes = append(r.Report.Notes, BackupImportNote{Code: code, Message: message})
}

func (c *BackupCounts) increment(kind string) {
	switch kind {
	case "agent":
		c.Agents++
	case "service":
		c.Services++
	case "http_rule":
		c.HTTPRules++
	case "l4_rule":
		c.L4Rules++
	case "egress_profile":
		c.EgressProfiles++
	case "relay_listener":
		c.RelayListeners++
	case "certificate":
		c.Certificates++
	case "version_policy":
		c.VersionPolicies++
	case "traffic_policy":
		c.TrafficPolicies++
	case "traffic_baseline":
		c.TrafficBaselines++
	}
}
