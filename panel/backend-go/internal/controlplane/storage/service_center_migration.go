package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Service center migration (R11): a one-time, marker-guarded conversion of
// the rule-era tables (rules, l4_rules, access_services) into the services
// table. The conversion, listener ownership, traffic scope rewrite,
// projection self-check, marker and report commit in one transaction; the
// legacy tables are dropped afterwards in a separate, re-entrant step so a
// restart after an interruption simply finishes the drop.
//
// The drop only removes rows that are already represented by services (their
// runtime projection is identical to the service entry in the same slot).
// Legacy rows found after the marker — copied in by migrate-storage from an
// unmigrated source, written by an interim or downgraded build — are never
// dropped silently: they are converted by a guarded increment (backup first,
// one transaction with the same self-check, report appended to meta) or
// startup is refused while the legacy tables are kept.
const (
	ServiceCenterMigrationMarkerKey     = "migration.service_center.v1"
	ServiceCenterMigrationReportKey     = "migration.service_center.v1.report"
	ServiceCenterMigrationRecordVersion = 1

	// ServiceTrafficScopeType is the traffic scope of a service. Rule-era
	// http_rule/l4_rule scopes are rewritten to it with the same scope_id.
	ServiceTrafficScopeType = "service"

	serviceCenterBackupPrefix = "pre-service-center-"
)

// ServiceCenterLegacyTables lists the rule-era tables in the order they are
// dropped after a committed migration.
var ServiceCenterLegacyTables = []string{"access_service_operations", "access_services", "l4_rules", "rules"}

var serviceCenterLegacyTrafficScopeTypes = []string{"http_rule", "l4_rule"}

// serviceCenterMigrationFailpoint is a test seam. Stages: "after_backup",
// "after_write", "before_commit", "before_convert", "after_increment_backup",
// "increment_after_write", "increment_before_commit" and
// "after_drop:<table>".
var serviceCenterMigrationFailpoint func(stage string) error

func serviceCenterFailpoint(stage string) error {
	if serviceCenterMigrationFailpoint == nil {
		return nil
	}
	return serviceCenterMigrationFailpoint(stage)
}

// ServiceCenterMigrationOptions configures MigrateServiceCenter.
type ServiceCenterMigrationOptions struct {
	// BackupDir receives the pre-migration backups. Default: <data root>/backups.
	BackupDir string
	// LogicalBackup returns a v1 panel backup archive (tar.gz) of the current,
	// not yet migrated data. It is required whenever legacy rows exist: the
	// migration never runs without a backup.
	LogicalBackup func(context.Context) ([]byte, error)
	Now           func() time.Time
}

// ServiceCenterMigrationBackups are the files written before the migration.
type ServiceCenterMigrationBackups struct {
	Archive  string `json:"archive,omitempty"`
	Database string `json:"database,omitempty"`
}

func (b ServiceCenterMigrationBackups) paths() []string {
	paths := []string{}
	for _, path := range []string{b.Archive, b.Database} {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// ServiceCenterMigrationRecord is persisted under ServiceCenterMigrationReportKey.
type ServiceCenterMigrationRecord struct {
	Version                int                           `json:"version"`
	MigratedAt             string                        `json:"migrated_at"`
	Backups                ServiceCenterMigrationBackups `json:"backups"`
	TrafficScopesRewritten int64                         `json:"traffic_scopes_rewritten"`
	TrafficScopesMerged    int64                         `json:"traffic_scopes_merged"`
	Report                 ServiceMigrationReport        `json:"report"`
	// Increments lists guarded follow-up conversions of legacy rows that
	// appeared after the marker, oldest first.
	Increments []ServiceCenterMigrationIncrement `json:"increments,omitempty"`
}

// ServiceCenterMigrationIncrement records one guarded conversion of legacy
// rows found after the migration marker (for example rows copied in by
// migrate-storage from an unmigrated source). Report.Reassigned also lists
// rows moved to a fresh ID because an existing service already used theirs.
type ServiceCenterMigrationIncrement struct {
	MigratedAt             string                        `json:"migrated_at"`
	Backups                ServiceCenterMigrationBackups `json:"backups"`
	TrafficScopesRewritten int64                         `json:"traffic_scopes_rewritten"`
	TrafficScopesMerged    int64                         `json:"traffic_scopes_merged"`
	Report                 ServiceMigrationReport        `json:"report"`
}

// ServiceCenterLegacyResidual counts legacy rows that are not represented by
// services.
type ServiceCenterLegacyResidual struct {
	HTTPRules      int
	L4Rules        int
	AccessServices int
}

func residualOf(input LegacyServiceInput) ServiceCenterLegacyResidual {
	return ServiceCenterLegacyResidual{HTTPRules: len(input.HTTPRules), L4Rules: len(input.L4Rules), AccessServices: len(input.AccessServices)}
}

// Empty reports whether nothing is left to convert.
func (r ServiceCenterLegacyResidual) Empty() bool {
	return r.HTTPRules == 0 && r.L4Rules == 0 && r.AccessServices == 0
}

func (r ServiceCenterLegacyResidual) String() string {
	return fmt.Sprintf("%d HTTP rules, %d L4 rules and %d access services", r.HTTPRules, r.L4Rules, r.AccessServices)
}

// ServiceCenterMigrationResult describes one MigrateServiceCenter call.
type ServiceCenterMigrationResult struct {
	// Migrated is true when this call converted the data.
	Migrated bool
	// Increment is set when this call converted legacy rows found after the
	// marker.
	Increment *ServiceCenterMigrationIncrement
	// DroppedTables lists legacy tables dropped by this call.
	DroppedTables []string
	Record        ServiceCenterMigrationRecord
}

// ServiceCenterMigrationError reports a failed migration. The database is in
// its pre-migration state; Backups lists the backups taken before the failure.
type ServiceCenterMigrationError struct {
	Stage   string
	Backups ServiceCenterMigrationBackups
	Err     error
}

func (e *ServiceCenterMigrationError) Error() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "service center migration failed (%s): %v", e.Stage, e.Err)
	if strings.HasSuffix(e.Stage, "backup") {
		builder.WriteString("; the migration was not started and the database is unchanged")
		if strings.HasPrefix(e.Stage, "increment") {
			builder.WriteString(" (the legacy tables were kept)")
		}
	} else {
		builder.WriteString("; the transaction was rolled back and the database is unchanged")
	}
	if paths := e.Backups.paths(); len(paths) > 0 {
		fmt.Fprintf(&builder, "; pre-migration backups: %s", strings.Join(paths, ", "))
		if e.Backups.Archive != "" {
			fmt.Fprintf(&builder, "; to restore on another version import %s via Settings → Data management (v1 backup)", e.Backups.Archive)
		}
		if e.Backups.Database != "" {
			fmt.Fprintf(&builder, "; or stop the control plane and copy %s over panel.db", e.Backups.Database)
		}
	}
	return builder.String()
}

func (e *ServiceCenterMigrationError) Unwrap() error { return e.Err }

// MigrateServiceCenter runs the one-time service center migration. It is safe
// to call on every start: a committed migration only finishes dropping the
// legacy tables.
func (s *GormStore) MigrateServiceCenter(ctx context.Context, opts ServiceCenterMigrationOptions) (ServiceCenterMigrationResult, error) {
	if s == nil || s.db == nil {
		return ServiceCenterMigrationResult{}, gorm.ErrInvalidDB
	}
	if s.transactionScoped {
		return ServiceCenterMigrationResult{}, errors.New("service center migration cannot run inside a transaction")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	migrator := s.db.WithContext(ctx).Migrator()
	if !migrator.HasTable(&MetaRow{}) || !migrator.HasColumn(&ServiceRow{}, "config_version") || !migrator.HasTable(&ServiceHealthRow{}) || !migrator.HasTable(&ServiceHistoryRow{}) || !migrator.HasColumn(&RelayListenerRow{}, "managed_by_service_id") {
		if err := s.db.WithContext(ctx).AutoMigrate(&MetaRow{}, &ServiceRow{}, &RelayListenerRow{}, &ServiceHistoryRow{}, &ServiceChangeReceipt{}, &ServiceHealthRow{}); err != nil {
			return ServiceCenterMigrationResult{}, fmt.Errorf("prepare services schema: %w", err)
		}
	}

	result := ServiceCenterMigrationResult{}
	record, migrated, err := s.LoadServiceCenterMigrationRecord(ctx)
	if err != nil {
		return result, err
	}
	if !migrated {
		hasLegacy, err := s.serviceCenterLegacyDataPresent(ctx)
		if err != nil {
			return result, fmt.Errorf("inspect legacy rule tables: %w", err)
		}
		backups := ServiceCenterMigrationBackups{}
		if hasLegacy {
			backups, err = s.backupBeforeServiceCenterMigration(ctx, opts)
			if err != nil {
				return result, &ServiceCenterMigrationError{Stage: "backup", Backups: backups, Err: err}
			}
			if err := serviceCenterFailpoint("after_backup"); err != nil {
				return result, &ServiceCenterMigrationError{Stage: "backup", Backups: backups, Err: err}
			}
		}
		converted, err := s.convertServiceCenter(ctx, opts.Now().UTC(), backups)
		if err != nil {
			// Another instance sharing the database may have committed the
			// migration first (marker re-check or a key conflict). Its
			// result is authoritative; this instance's backups stay on disk.
			concurrent, marked, loadErr := s.LoadServiceCenterMigrationRecord(ctx)
			if loadErr != nil || !marked {
				return result, &ServiceCenterMigrationError{Stage: "convert", Backups: backups, Err: err}
			}
			record = concurrent
		} else {
			record = converted
			result.Migrated = true
		}
	}
	result.Record = record

	// Legacy rows that are not represented by services must never be
	// dropped silently: convert them in a guarded increment or refuse.
	residual, err := s.serviceCenterResidual(ctx)
	if err != nil {
		return result, fmt.Errorf("inspect legacy rule tables after the service center migration: %w", err)
	}
	if !residual.Empty() {
		backups, err := s.backupBeforeServiceCenterMigration(ctx, opts)
		if err != nil {
			return result, &ServiceCenterMigrationError{Stage: "increment_backup", Backups: backups,
				Err: fmt.Errorf("the legacy tables hold %s that services do not represent (written after the migration marker); a pre-conversion backup is required: %w", residual, err)}
		}
		if err := serviceCenterFailpoint("after_increment_backup"); err != nil {
			return result, &ServiceCenterMigrationError{Stage: "increment_backup", Backups: backups, Err: err}
		}
		updated, increment, err := s.convertServiceCenterIncrement(ctx, opts.Now().UTC(), backups)
		if err != nil {
			return result, &ServiceCenterMigrationError{Stage: "increment_convert", Backups: backups,
				Err: fmt.Errorf("convert %s found after the migration marker: %w", residual, err)}
		}
		result.Record = updated
		result.Increment = increment
	}
	if err := backfillServiceHistory(s.db.WithContext(ctx)); err != nil {
		return result, fmt.Errorf("record service history baseline: %w", err)
	}
	dropped, err := s.dropServiceCenterLegacyTables(ctx)
	result.DroppedTables = dropped
	if err != nil {
		return result, fmt.Errorf("service center migration is committed but dropping legacy tables failed (it is retried on the next start): %w", err)
	}
	return result, nil
}

// LoadServiceCenterMigrationRecord returns the persisted migration record.
// The boolean reports whether the migration marker exists.
func (s *GormStore) LoadServiceCenterMigrationRecord(ctx context.Context) (ServiceCenterMigrationRecord, bool, error) {
	db := s.db.WithContext(ctx)
	if !db.Migrator().HasTable(&MetaRow{}) {
		return ServiceCenterMigrationRecord{}, false, nil
	}
	return loadServiceCenterRecordFrom(db)
}

func loadMetaValues(db *gorm.DB, keys ...string) (map[string]string, error) {
	var rows []MetaRow
	if err := db.Where(clause.IN{Column: clause.Column{Name: "key"}, Values: stringsToAny(keys)}).Find(&rows).Error; err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return values, nil
}

func stringsToAny(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

// serviceCenterResidual counts legacy rows that services do not represent.
func (s *GormStore) serviceCenterResidual(ctx context.Context) (ServiceCenterLegacyResidual, error) {
	hasLegacy, err := s.serviceCenterLegacyDataPresent(ctx)
	if err != nil || !hasLegacy {
		return ServiceCenterLegacyResidual{}, err
	}
	db := s.db.WithContext(ctx)
	record, _, err := loadServiceCenterRecordFrom(db)
	if err != nil {
		return ServiceCenterLegacyResidual{}, err
	}
	input, err := loadServiceCenterLegacyInput(db)
	if err != nil {
		return ServiceCenterLegacyResidual{}, err
	}
	services, err := loadAllServices(db)
	if err != nil {
		return ServiceCenterLegacyResidual{}, err
	}
	return residualOf(ServiceCenterResidualInput(input, services, record)), nil
}

func loadServiceCenterRecordFrom(db *gorm.DB) (ServiceCenterMigrationRecord, bool, error) {
	values, err := loadMetaValues(db, ServiceCenterMigrationMarkerKey, ServiceCenterMigrationReportKey)
	if err != nil {
		return ServiceCenterMigrationRecord{}, false, err
	}
	if _, marked := values[ServiceCenterMigrationMarkerKey]; !marked {
		return ServiceCenterMigrationRecord{}, false, nil
	}
	record := ServiceCenterMigrationRecord{}
	if raw := strings.TrimSpace(values[ServiceCenterMigrationReportKey]); raw != "" {
		if err := json.Unmarshal([]byte(raw), &record); err != nil {
			return ServiceCenterMigrationRecord{}, true, fmt.Errorf("decode service center migration report: %w", err)
		}
	}
	return record, true, nil
}

func loadAllServices(db *gorm.DB) ([]Service, error) {
	if !db.Migrator().HasTable(&ServiceRow{}) {
		return nil, nil
	}
	var rows []ServiceRow
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return DecodeServiceRows(rows)
}

// ServiceCenterResidualInput returns the legacy rows that the stored services
// do not represent. A rule is represented when a service projects an entry in
// its (agent, id) slot — or in the slot it was reported as reassigned to — that
// is identical to the rule (runtime identity, published and intent snapshot,
// exactly as the migration self-check compares). An access service is
// represented when a report or a service records it and none of its rules is
// residual. Relay listeners are always carried over as context.
func ServiceCenterResidualInput(input LegacyServiceInput, services []Service, record ServiceCenterMigrationRecord) LegacyServiceInput {
	httpSlots := map[string]HTTPRuleRow{}
	l4Slots := map[string]L4RuleRow{}
	knownAccess := map[string]struct{}{}
	for _, service := range services {
		if service.State.Legacy != nil && strings.TrimSpace(service.State.Legacy.AccessServiceID) != "" {
			knownAccess[strings.TrimSpace(service.State.Legacy.AccessServiceID)] = struct{}{}
		}
		compiled, err := CompileServiceRows(service)
		if err != nil {
			// A service the compiler cannot project represents no rule.
			continue
		}
		for _, row := range compiled.HTTPRules {
			slot := serviceCenterSlotKey(row.AgentID, row.ID)
			if _, taken := httpSlots[slot]; !taken {
				httpSlots[slot] = row
			}
		}
		for _, row := range compiled.L4Rules {
			slot := serviceCenterSlotKey(row.AgentID, row.ID)
			if _, taken := l4Slots[slot]; !taken {
				l4Slots[slot] = row
			}
		}
	}
	moved := map[string]int{}
	reports := []ServiceMigrationReport{record.Report}
	for _, increment := range record.Increments {
		reports = append(reports, increment.Report)
	}
	for _, report := range reports {
		for _, item := range report.Reassigned {
			moved[serviceCenterRuleKey(item.SourceKind, item.SourceAgentID, item.SourceID)] = item.ServiceID
		}
		for _, merge := range report.Merged {
			knownAccess[strings.TrimSpace(merge.AccessServiceID)] = struct{}{}
		}
		for _, skipped := range report.Skipped {
			if id, found := strings.CutPrefix(skipped.Source, "access_service "); found {
				knownAccess[strings.TrimSpace(id)] = struct{}{}
			}
		}
	}
	slotID := func(kind, agentID string, id int) int {
		if target, found := moved[serviceCenterRuleKey(kind, agentID, id)]; found {
			return target
		}
		return id
	}

	residual := LegacyServiceInput{RelayListeners: append([]RelayListenerRow(nil), input.RelayListeners...)}
	residualHTTP := map[string]struct{}{}
	for _, row := range input.HTTPRules {
		agentID := strings.TrimSpace(row.AgentID)
		candidate := row
		candidate.ID = slotID("http_rule", agentID, row.ID)
		if existing, found := httpSlots[serviceCenterSlotKey(agentID, candidate.ID)]; found &&
			compareServiceCenterHTTP(agentID, []HTTPRuleRow{candidate}, []HTTPRuleRow{existing}) == nil {
			continue
		}
		residual.HTTPRules = append(residual.HTTPRules, row)
		residualHTTP[serviceCenterSlotKey(agentID, row.ID)] = struct{}{}
	}
	for _, row := range input.L4Rules {
		agentID := strings.TrimSpace(row.AgentID)
		candidate := row
		candidate.ID = slotID("l4_rule", agentID, row.ID)
		if existing, found := l4Slots[serviceCenterSlotKey(agentID, candidate.ID)]; found &&
			compareServiceCenterL4(agentID, []L4RuleRow{candidate}, []L4RuleRow{existing}) == nil {
			continue
		}
		residual.L4Rules = append(residual.L4Rules, row)
	}
	for _, access := range input.AccessServices {
		_, known := knownAccess[strings.TrimSpace(access.ID)]
		_, currentResidual := residualHTTP[serviceCenterSlotKey(access.RuleAgentID, access.RuleID)]
		_, pendingResidual := residualHTTP[serviceCenterSlotKey(access.PendingRuleAgentID, access.PendingRuleID)]
		if known && !currentResidual && !pendingResidual {
			continue
		}
		residual.AccessServices = append(residual.AccessServices, access)
	}
	return residual
}

func serviceCenterSlotKey(agentID string, id int) string {
	return fmt.Sprintf("%s\x00%d", strings.TrimSpace(agentID), id)
}

func (s *GormStore) serviceCenterLegacyDataPresent(ctx context.Context) (bool, error) {
	db := s.db.WithContext(ctx)
	for _, model := range []any{&HTTPRuleRow{}, &L4RuleRow{}, &AccessServiceRow{}} {
		if !db.Migrator().HasTable(model) {
			continue
		}
		var count int64
		if err := db.Model(model).Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (s *GormStore) backupBeforeServiceCenterMigration(ctx context.Context, opts ServiceCenterMigrationOptions) (ServiceCenterMigrationBackups, error) {
	backups := ServiceCenterMigrationBackups{}
	if opts.LogicalBackup == nil {
		return backups, errors.New("no v1 logical backup exporter is configured; refusing to migrate without a backup")
	}
	dir := strings.TrimSpace(opts.BackupDir)
	if dir == "" {
		if strings.TrimSpace(s.dataRoot) == "" {
			return backups, errors.New("backup directory is not configured")
		}
		dir = filepath.Join(s.dataRoot, "backups")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return backups, fmt.Errorf("create backup directory: %w", err)
	}
	stamp := opts.Now().UTC().Format("20060102T150405Z")
	base := uniqueServiceCenterBackupBase(dir, serviceCenterBackupPrefix+stamp)

	archive, err := opts.LogicalBackup(ctx)
	if err != nil {
		return backups, fmt.Errorf("export v1 logical backup: %w", err)
	}
	if len(archive) == 0 {
		return backups, errors.New("export v1 logical backup: archive is empty")
	}
	archivePath := base + ".tar.gz"
	if err := writeFileAtomically(archivePath, archive, 0o600); err != nil {
		return backups, fmt.Errorf("write v1 logical backup: %w", err)
	}
	backups.Archive = archivePath

	if s.driver == "sqlite" {
		databasePath := base + ".db"
		if err := s.vacuumSQLiteInto(ctx, databasePath); err != nil {
			return backups, fmt.Errorf("write SQLite backup: %w", err)
		}
		backups.Database = databasePath
	}
	return backups, nil
}

func uniqueServiceCenterBackupBase(dir, name string) string {
	base := filepath.Join(dir, name)
	for attempt := 1; ; attempt++ {
		_, archiveErr := os.Stat(base + ".tar.gz")
		_, databaseErr := os.Stat(base + ".db")
		if errors.Is(archiveErr, os.ErrNotExist) && errors.Is(databaseErr, os.ErrNotExist) {
			return base
		}
		base = filepath.Join(dir, fmt.Sprintf("%s-%d", name, attempt))
	}
}

func writeFileAtomically(path string, data []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, mode); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func (s *GormStore) vacuumSQLiteInto(ctx context.Context, path string) error {
	if s.databaseLifecycle != nil && s.databaseLifecycle.group != nil {
		s.databaseLifecycle.group.write.Lock()
		defer s.databaseLifecycle.group.write.Unlock()
	}
	s.sqliteWrite.Lock()
	defer s.sqliteWrite.Unlock()
	if err := s.db.WithContext(ctx).Exec("VACUUM INTO ?", path).Error; err != nil {
		_ = os.Remove(path)
		return err
	}
	return os.Chmod(path, 0o600)
}

func (s *GormStore) convertServiceCenter(ctx context.Context, now time.Time, backups ServiceCenterMigrationBackups) (ServiceCenterMigrationRecord, error) {
	record := ServiceCenterMigrationRecord{
		Version:    ServiceCenterMigrationRecordVersion,
		MigratedAt: now.Format(time.RFC3339),
		Backups:    backups,
	}
	if err := serviceCenterFailpoint("before_convert"); err != nil {
		return ServiceCenterMigrationRecord{}, err
	}
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		values, err := loadMetaValues(tx, ServiceCenterMigrationMarkerKey)
		if err != nil {
			return err
		}
		if _, marked := values[ServiceCenterMigrationMarkerKey]; marked {
			return errors.New("service center migration marker appeared concurrently")
		}
		var existing int64
		if err := tx.Model(&ServiceRow{}).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return fmt.Errorf("services table already contains %d rows without a migration marker", existing)
		}

		input, err := loadServiceCenterLegacyInput(tx)
		if err != nil {
			return fmt.Errorf("load legacy rules: %w", err)
		}
		conversion := ConvertLegacyServices(input)
		stamp := record.MigratedAt
		rows := make([]ServiceRow, 0, len(conversion.Services))
		for _, service := range conversion.Services {
			if service.CreatedAt == "" {
				service.CreatedAt = stamp
			}
			if service.UpdatedAt == "" {
				service.UpdatedAt = stamp
			}
			row, err := EncodeServiceRow(service)
			if err != nil {
				return err
			}
			rows = append(rows, row)
		}
		if len(rows) > 0 {
			if err := tx.CreateInBatches(&rows, 100).Error; err != nil {
				return fmt.Errorf("write services: %w", err)
			}
		}
		listenerIDs := make([]int, 0, len(conversion.ListenerOwnership))
		for listenerID := range conversion.ListenerOwnership {
			listenerIDs = append(listenerIDs, listenerID)
		}
		sort.Ints(listenerIDs)
		for _, listenerID := range listenerIDs {
			if err := tx.Model(&RelayListenerRow{}).Where("id = ?", listenerID).
				Update("managed_by_service_id", conversion.ListenerOwnership[listenerID]).Error; err != nil {
				return fmt.Errorf("mark relay listener %d as managed: %w", listenerID, err)
			}
		}
		// Damaged data (one ID used by two rules) moves a rule to a fresh ID:
		// its traffic history, ownership and quota follow it, as in the
		// incremental conversion.
		if err := remapServiceCenterTrafficScopeIDs(tx, conversion.Report.Reassigned); err != nil {
			return fmt.Errorf("move traffic history of reassigned rules: %w", err)
		}
		if err := remapServiceCenterEntryOwnership(tx, conversion.Report.Reassigned); err != nil {
			return fmt.Errorf("move ownership and quota of reassigned rules: %w", err)
		}
		rewritten, merged, err := rewriteServiceCenterTrafficScopes(tx)
		if err != nil {
			return fmt.Errorf("rewrite traffic scopes: %w", err)
		}
		record.TrafficScopesRewritten = rewritten
		record.TrafficScopesMerged = merged
		if err := serviceCenterFailpoint("after_write"); err != nil {
			return err
		}

		var storedRows []ServiceRow
		if err := tx.Order("id").Find(&storedRows).Error; err != nil {
			return err
		}
		stored, err := DecodeServiceRows(storedRows)
		if err != nil {
			return err
		}
		var listenersAfter []RelayListenerRow
		if err := tx.Order("id").Find(&listenersAfter).Error; err != nil {
			return err
		}
		for index := range listenersAfter {
			normalizeRelayListenerRow(&listenersAfter[index])
		}
		if err := VerifyServiceCenterProjection(input, conversion.Report, stored, listenersAfter); err != nil {
			return fmt.Errorf("projection self-check: %w", err)
		}
		if err := verifyServiceCenterListenerOwnership(listenersAfter, conversion.ListenerOwnership); err != nil {
			return fmt.Errorf("projection self-check: %w", err)
		}

		record.Report = conversion.Report
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		meta := []MetaRow{
			{Key: ServiceCenterMigrationMarkerKey, Value: record.MigratedAt},
			{Key: ServiceCenterMigrationReportKey, Value: string(data)},
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(&meta).Error; err != nil {
			return fmt.Errorf("write migration marker: %w", err)
		}
		return serviceCenterFailpoint("before_commit")
	})
	if err != nil {
		return ServiceCenterMigrationRecord{}, err
	}
	return record, nil
}

// convertServiceCenterIncrement converts legacy rows that appeared after the
// marker. Like the first conversion it runs in one transaction: residual rows
// are recomputed inside it, rows whose ID an existing service already
// occupies move to fresh IDs (listed in report.Reassigned, traffic history
// follows), the new services must project exactly like their rules, the whole
// service set must still compile without slot collisions, and the increment is
// appended to the persisted report. It returns a nil increment when another
// writer already converted everything.
func (s *GormStore) convertServiceCenterIncrement(ctx context.Context, now time.Time, backups ServiceCenterMigrationBackups) (ServiceCenterMigrationRecord, *ServiceCenterMigrationIncrement, error) {
	var (
		record    ServiceCenterMigrationRecord
		increment *ServiceCenterMigrationIncrement
	)
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		current, marked, err := loadServiceCenterRecordFrom(tx)
		if err != nil {
			return err
		}
		if !marked {
			return errors.New("service center migration marker is missing")
		}
		record = current
		input, err := loadServiceCenterLegacyInput(tx)
		if err != nil {
			return fmt.Errorf("load legacy rules: %w", err)
		}
		existing, err := loadAllServices(tx)
		if err != nil {
			return fmt.Errorf("load services: %w", err)
		}
		residual := ServiceCenterResidualInput(input, existing, record)
		if residualOf(residual).Empty() {
			return nil
		}

		residual, preassigned := reassignServiceCenterResidualIDs(residual, existing, input)
		conversion := ConvertLegacyServices(residual)

		// A listener another service already manages keeps its owner.
		managedBefore := map[int]int{}
		for _, listener := range residual.RelayListeners {
			if listener.ManagedByServiceID != nil {
				managedBefore[listener.ID] = *listener.ManagedByServiceID
			}
		}
		for listenerID, owner := range conversion.ListenerOwnership {
			currentOwner, managed := managedBefore[listenerID]
			if !managed {
				continue
			}
			delete(conversion.ListenerOwnership, listenerID)
			for index := range conversion.Services {
				if conversion.Services[index].ID == owner {
					conversion.Services[index].Routing.ManagedListenerID = 0
				}
			}
			kept := conversion.Report.ManagedListeners[:0]
			for _, item := range conversion.Report.ManagedListeners {
				if item.ListenerID != listenerID {
					kept = append(kept, item)
				}
			}
			conversion.Report.ManagedListeners = kept
			conversion.Report.Warnings = append(conversion.Report.Warnings, ServiceMigrationIssue{ServiceID: owner, Source: fmt.Sprintf("relay_listener %d", listenerID), Reason: fmt.Sprintf("listener is already managed by service %d", currentOwner)})
		}

		stamp := now.Format(time.RFC3339)
		rows := make([]ServiceRow, 0, len(conversion.Services))
		newIDs := make([]int, 0, len(conversion.Services))
		for _, service := range conversion.Services {
			if service.CreatedAt == "" {
				service.CreatedAt = stamp
			}
			if service.UpdatedAt == "" {
				service.UpdatedAt = stamp
			}
			row, err := EncodeServiceRow(service)
			if err != nil {
				return err
			}
			rows = append(rows, row)
			newIDs = append(newIDs, service.ID)
		}
		if len(rows) > 0 {
			if err := tx.CreateInBatches(&rows, 100).Error; err != nil {
				return fmt.Errorf("write services: %w", err)
			}
		}
		listenerIDs := make([]int, 0, len(conversion.ListenerOwnership))
		for listenerID := range conversion.ListenerOwnership {
			listenerIDs = append(listenerIDs, listenerID)
		}
		sort.Ints(listenerIDs)
		for _, listenerID := range listenerIDs {
			if err := tx.Model(&RelayListenerRow{}).Where("id = ?", listenerID).
				Update("managed_by_service_id", conversion.ListenerOwnership[listenerID]).Error; err != nil {
				return fmt.Errorf("mark relay listener %d as managed: %w", listenerID, err)
			}
		}
		report := conversion.Report
		report.Reassigned = append(preassigned, report.Reassigned...)
		if err := remapServiceCenterTrafficScopeIDs(tx, report.Reassigned); err != nil {
			return fmt.Errorf("move traffic history of reassigned rules: %w", err)
		}
		if err := remapServiceCenterEntryOwnership(tx, report.Reassigned); err != nil {
			return fmt.Errorf("move ownership and quota of reassigned rules: %w", err)
		}
		rewritten, merged, err := rewriteServiceCenterTrafficScopes(tx)
		if err != nil {
			return fmt.Errorf("rewrite traffic scopes: %w", err)
		}
		if err := serviceCenterFailpoint("increment_after_write"); err != nil {
			return err
		}

		// Self-check: the new services project exactly like the residual
		// rules, ownership is as planned and the full set still compiles.
		var storedRows []ServiceRow
		if len(newIDs) > 0 {
			if err := tx.Where("id IN ?", newIDs).Order("id").Find(&storedRows).Error; err != nil {
				return err
			}
		}
		stored, err := DecodeServiceRows(storedRows)
		if err != nil {
			return err
		}
		var listenersAfter []RelayListenerRow
		if err := tx.Order("id").Find(&listenersAfter).Error; err != nil {
			return err
		}
		for index := range listenersAfter {
			normalizeRelayListenerRow(&listenersAfter[index])
		}
		if err := VerifyServiceCenterProjection(residual, conversion.Report, stored, listenersAfter); err != nil {
			return fmt.Errorf("projection self-check: %w", err)
		}
		expectedOwnership := map[int]int{}
		for listenerID, owner := range managedBefore {
			expectedOwnership[listenerID] = owner
		}
		for listenerID, owner := range conversion.ListenerOwnership {
			expectedOwnership[listenerID] = owner
		}
		if err := verifyServiceCenterListenerOwnership(listenersAfter, expectedOwnership); err != nil {
			return fmt.Errorf("projection self-check: %w", err)
		}
		all, err := loadAllServices(tx)
		if err != nil {
			return err
		}
		if _, err := CompileServicesRows(all); err != nil {
			return fmt.Errorf("projection self-check: %w", err)
		}
		// Entries that collide with existing services or relay listeners on
		// the same agent are kept (they existed as rules) but reported, so
		// the operator can resolve them before the agent rejects its config.
		report.Warnings = append(report.Warnings, serviceCenterEntryConflicts(existing, stored, listenersAfter)...)

		increment = &ServiceCenterMigrationIncrement{
			MigratedAt:             stamp,
			Backups:                backups,
			TrafficScopesRewritten: rewritten,
			TrafficScopesMerged:    merged,
			Report:                 report,
		}
		record.Increments = append(record.Increments, *increment)
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		meta := []MetaRow{{Key: ServiceCenterMigrationReportKey, Value: string(data)}}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(&meta).Error; err != nil {
			return fmt.Errorf("append migration report: %w", err)
		}
		return serviceCenterFailpoint("increment_before_commit")
	})
	if err != nil {
		return ServiceCenterMigrationRecord{}, nil, err
	}
	return record, increment, nil
}

// reassignServiceCenterResidualIDs moves residual rules whose ID an existing
// service or an earlier residual rule already occupies (rule and service IDs
// share one pool) to fresh IDs above every known ID, and points access
// services at the moved rules.
func reassignServiceCenterResidualIDs(residual LegacyServiceInput, existing []Service, input LegacyServiceInput) (LegacyServiceInput, []ServiceMigrationReassigned) {
	used := map[int]struct{}{}
	maxID := 0
	for _, service := range existing {
		for _, id := range ServiceRuntimeEntryIDs(service) {
			used[id] = struct{}{}
			maxID = max(maxID, id)
		}
	}
	for _, row := range input.HTTPRules {
		maxID = max(maxID, row.ID)
	}
	for _, row := range input.L4Rules {
		maxID = max(maxID, row.ID)
	}
	out := LegacyServiceInput{
		HTTPRules:      append([]HTTPRuleRow(nil), residual.HTTPRules...),
		L4Rules:        append([]L4RuleRow(nil), residual.L4Rules...),
		AccessServices: append([]AccessServiceRow(nil), residual.AccessServices...),
		RelayListeners: residual.RelayListeners,
	}
	sort.SliceStable(out.HTTPRules, func(i, j int) bool {
		return runtimeRowLess(out.HTTPRules[i].AgentID, out.HTTPRules[i].ID, out.HTTPRules[j].AgentID, out.HTTPRules[j].ID)
	})
	sort.SliceStable(out.L4Rules, func(i, j int) bool {
		return runtimeRowLess(out.L4Rules[i].AgentID, out.L4Rules[i].ID, out.L4Rules[j].AgentID, out.L4Rules[j].ID)
	})
	reassigned := []ServiceMigrationReassigned{}
	movedHTTP := map[string]int{}
	reason := func(id int) string {
		return fmt.Sprintf("ID %d is already used by an existing service or another converted entry", id)
	}
	for index := range out.HTTPRules {
		row := &out.HTTPRules[index]
		if _, taken := used[row.ID]; !taken {
			used[row.ID] = struct{}{}
			continue
		}
		maxID++
		reassigned = append(reassigned, ServiceMigrationReassigned{SourceKind: "http_rule", SourceAgentID: row.AgentID, SourceID: row.ID, ServiceID: maxID, Reason: reason(row.ID)})
		movedHTTP[serviceCenterSlotKey(row.AgentID, row.ID)] = maxID
		row.ID = maxID
	}
	for index := range out.L4Rules {
		row := &out.L4Rules[index]
		if _, taken := used[row.ID]; !taken {
			used[row.ID] = struct{}{}
			continue
		}
		maxID++
		reassigned = append(reassigned, ServiceMigrationReassigned{SourceKind: "l4_rule", SourceAgentID: row.AgentID, SourceID: row.ID, ServiceID: maxID, Reason: reason(row.ID)})
		row.ID = maxID
	}
	for index := range out.AccessServices {
		access := &out.AccessServices[index]
		if id, moved := movedHTTP[serviceCenterSlotKey(access.RuleAgentID, access.RuleID)]; moved && access.RuleID > 0 {
			access.RuleID = id
		}
		if id, moved := movedHTTP[serviceCenterSlotKey(access.PendingRuleAgentID, access.PendingRuleID)]; moved && access.PendingRuleID > 0 {
			access.PendingRuleID = id
		}
	}
	return out, reassigned
}

// remapServiceCenterTrafficScopeIDs moves the traffic history of reassigned
// rules to their new ID before the scope type is rewritten.
func remapServiceCenterTrafficScopeIDs(tx *gorm.DB, reassigned []ServiceMigrationReassigned) error {
	if len(reassigned) == 0 {
		return nil
	}
	for _, model := range []any{&AgentTrafficRawCursorRow{}, &AgentTrafficHourlyBucketRow{}, &AgentTrafficDailySummaryRow{}, &AgentTrafficMonthlySummaryRow{}} {
		if !tx.Migrator().HasTable(model) {
			continue
		}
		for _, item := range reassigned {
			if err := tx.Model(model).
				Where("agent_id = ? AND scope_type = ? AND scope_id = ?", strings.TrimSpace(item.SourceAgentID), item.SourceKind, strconv.Itoa(item.SourceID)).
				Update("scope_id", strconv.Itoa(item.ServiceID)).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// remapServiceCenterEntryOwnership moves the resource binding and the quota
// allocations of a reassigned rule to its new service entry key. Ownership
// and quota keep their rule-era keys (http_rule / l4_rule "<agent>:<id>"),
// which name a service's runtime entry on an agent; a moved ID must carry its
// keys along so group ownership and quota usage stay unchanged. A key that the
// new ID already owns, or that another service entry still runs under, is left
// untouched.
func remapServiceCenterEntryOwnership(tx *gorm.DB, reassigned []ServiceMigrationReassigned) error {
	if len(reassigned) == 0 {
		return nil
	}
	services, err := loadAllServices(tx)
	if err != nil {
		return err
	}
	running := map[string]struct{}{}
	for _, service := range services {
		rows, err := CompileServiceRows(service)
		if err != nil {
			continue
		}
		for _, row := range rows.HTTPRules {
			running["http_rule\x00"+strings.TrimSpace(row.AgentID)+":"+strconv.Itoa(row.ID)] = struct{}{}
		}
		for _, row := range rows.L4Rules {
			running["l4_rule\x00"+strings.TrimSpace(row.AgentID)+":"+strconv.Itoa(row.ID)] = struct{}{}
		}
	}
	for _, item := range reassigned {
		agentID := strings.TrimSpace(item.SourceAgentID)
		if item.SourceKind != "http_rule" && item.SourceKind != "l4_rule" || agentID == "" || item.ServiceID <= 0 {
			continue
		}
		from := agentID + ":" + strconv.Itoa(item.SourceID)
		to := agentID + ":" + strconv.Itoa(item.ServiceID)
		if _, owned := running[item.SourceKind+"\x00"+from]; owned {
			continue
		}
		if tx.Migrator().HasTable(&ResourceBindingRow{}) {
			var existing int64
			if err := tx.Model(&ResourceBindingRow{}).Where("resource_kind = ? AND resource_id = ?", item.SourceKind, to).Count(&existing).Error; err != nil {
				return err
			}
			if existing == 0 {
				if err := tx.Model(&ResourceBindingRow{}).Where("resource_kind = ? AND resource_id = ?", item.SourceKind, from).
					Update("resource_id", to).Error; err != nil {
					return err
				}
			}
		}
		if tx.Migrator().HasTable(&QuotaAllocationRow{}) {
			var existing int64
			if err := tx.Model(&QuotaAllocationRow{}).Where("resource_kind = ? AND resource_id = ?", item.SourceKind, to).Count(&existing).Error; err != nil {
				return err
			}
			if existing == 0 {
				if err := tx.Model(&QuotaAllocationRow{}).Where("resource_kind = ? AND resource_id = ?", item.SourceKind, from).
					Update("resource_id", to).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func loadServiceCenterLegacyInput(tx *gorm.DB) (LegacyServiceInput, error) {
	input := LegacyServiceInput{}
	migrator := tx.Migrator()
	if migrator.HasTable(&HTTPRuleRow{}) {
		if err := tx.Order("agent_id, id").Find(&input.HTTPRules).Error; err != nil {
			return input, err
		}
		for index := range input.HTTPRules {
			normalizeHTTPRuleRow(&input.HTTPRules[index])
		}
	}
	if migrator.HasTable(&L4RuleRow{}) {
		if err := tx.Order("agent_id, id").Find(&input.L4Rules).Error; err != nil {
			return input, err
		}
		for index := range input.L4Rules {
			normalizeL4RuleRow(&input.L4Rules[index])
		}
	}
	if migrator.HasTable(&AccessServiceRow{}) {
		if err := tx.Order("created_at, id").Find(&input.AccessServices).Error; err != nil {
			return input, err
		}
	}
	if migrator.HasTable(&RelayListenerRow{}) {
		if err := tx.Order("id").Find(&input.RelayListeners).Error; err != nil {
			return input, err
		}
		for index := range input.RelayListeners {
			normalizeRelayListenerRow(&input.RelayListeners[index])
		}
	}
	return input, nil
}

// rewriteServiceCenterTrafficScopes renames http_rule/l4_rule traffic scopes
// to the service scope (scope_id unchanged). Rule IDs share one pool, so a
// collision only exists in damaged data; colliding buckets are summed into the
// surviving row and colliding raw cursors keep the surviving cursor.
func rewriteServiceCenterTrafficScopes(tx *gorm.DB) (int64, int64, error) {
	tables := []struct {
		model      any
		table      string
		timeColumn string
		sum        bool
	}{
		{&AgentTrafficRawCursorRow{}, "agent_traffic_raw_cursors", "", false},
		{&AgentTrafficHourlyBucketRow{}, "agent_traffic_hourly_buckets", "bucket_start", true},
		{&AgentTrafficDailySummaryRow{}, "agent_traffic_daily_summaries", "period_start", true},
		{&AgentTrafficMonthlySummaryRow{}, "agent_traffic_monthly_summaries", "period_start", true},
	}
	var rewritten, merged int64
	for _, table := range tables {
		if !tx.Migrator().HasTable(table.model) {
			continue
		}
		for _, legacyScope := range serviceCenterLegacyTrafficScopeTypes {
			match := "b.agent_id = a.agent_id AND b.scope_id = a.scope_id AND b.scope_type = ?"
			if table.timeColumn != "" {
				match += fmt.Sprintf(" AND b.%[1]s = a.%[1]s", table.timeColumn)
			}
			type collision struct {
				AgentID string `gorm:"column:agent_id"`
				ScopeID string `gorm:"column:scope_id"`
				TimeKey string `gorm:"column:time_key"`
				RXBytes uint64 `gorm:"column:rx_bytes"`
				TXBytes uint64 `gorm:"column:tx_bytes"`
			}
			timeSelect := "'' AS time_key"
			if table.timeColumn != "" {
				timeSelect = "a." + table.timeColumn + " AS time_key"
			}
			var collisions []collision
			if err := tx.Raw(fmt.Sprintf(
				"SELECT a.agent_id, a.scope_id, %s, a.rx_bytes, a.tx_bytes FROM %s a WHERE a.scope_type = ? AND EXISTS (SELECT 1 FROM %s b WHERE %s)",
				timeSelect, table.table, table.table, match,
			), legacyScope, ServiceTrafficScopeType).Scan(&collisions).Error; err != nil {
				return 0, 0, err
			}
			for _, row := range collisions {
				where := "agent_id = ? AND scope_id = ?"
				args := []any{row.AgentID, row.ScopeID}
				if table.timeColumn != "" {
					where += " AND " + table.timeColumn + " = ?"
					args = append(args, row.TimeKey)
				}
				if table.sum {
					if err := tx.Table(table.table).Where(where+" AND scope_type = ?", append(append([]any{}, args...), ServiceTrafficScopeType)...).
						Updates(map[string]any{
							"rx_bytes": gorm.Expr("rx_bytes + ?", row.RXBytes),
							"tx_bytes": gorm.Expr("tx_bytes + ?", row.TXBytes),
						}).Error; err != nil {
						return 0, 0, err
					}
				}
				if err := tx.Table(table.table).Where(where+" AND scope_type = ?", append(append([]any{}, args...), legacyScope)...).
					Delete(table.model).Error; err != nil {
					return 0, 0, err
				}
				merged++
			}
			result := tx.Table(table.table).Where("scope_type = ?", legacyScope).Update("scope_type", ServiceTrafficScopeType)
			if result.Error != nil {
				return 0, 0, result.Error
			}
			rewritten += result.RowsAffected
		}
	}
	return rewritten, merged, nil
}

func verifyServiceCenterListenerOwnership(listeners []RelayListenerRow, ownership map[int]int) error {
	for _, listener := range listeners {
		want, owned := ownership[listener.ID]
		switch {
		case owned && (listener.ManagedByServiceID == nil || *listener.ManagedByServiceID != want):
			return fmt.Errorf("relay listener %d is not marked as managed by service %d", listener.ID, want)
		case !owned && listener.ManagedByServiceID != nil:
			return fmt.Errorf("relay listener %d is unexpectedly managed by service %d", listener.ID, *listener.ManagedByServiceID)
		}
	}
	return nil
}

// VerifyServiceCenterProjection checks that the stored services project to
// the same per-agent runtime configuration as the legacy rows: identical HTTP
// and L4 snapshot rules (published and intent forms, disabled rules included
// via their identity), identical runtime identity (ID, entry token, revision,
// enabled) and identical relay listeners. IDs reassigned by the conversion
// (damaged data only, listed in report.Reassigned) are the only accepted
// identity change.
func VerifyServiceCenterProjection(input LegacyServiceInput, report ServiceMigrationReport, services []Service, listenersAfter []RelayListenerRow) error {
	compiled, err := CompileServicesRows(services)
	if err != nil {
		return err
	}
	remap := map[string]int{}
	for _, item := range report.Reassigned {
		remap[serviceCenterRuleKey(item.SourceKind, item.SourceAgentID, item.SourceID)] = item.ServiceID
	}
	legacy := ServiceRuntimeRows{HTTPRules: make([]HTTPRuleRow, 0, len(input.HTTPRules)), L4Rules: make([]L4RuleRow, 0, len(input.L4Rules))}
	for _, row := range input.HTTPRules {
		if id, moved := remap[serviceCenterRuleKey("http_rule", row.AgentID, row.ID)]; moved {
			row.ID = id
		}
		legacy.HTTPRules = append(legacy.HTTPRules, row)
	}
	for _, row := range input.L4Rules {
		if id, moved := remap[serviceCenterRuleKey("l4_rule", row.AgentID, row.ID)]; moved {
			row.ID = id
		}
		legacy.L4Rules = append(legacy.L4Rules, row)
	}

	agents := map[string]struct{}{}
	for _, rows := range []ServiceRuntimeRows{legacy, compiled} {
		for _, row := range rows.HTTPRules {
			agents[strings.TrimSpace(row.AgentID)] = struct{}{}
		}
		for _, row := range rows.L4Rules {
			agents[strings.TrimSpace(row.AgentID)] = struct{}{}
		}
	}
	agentIDs := make([]string, 0, len(agents))
	for agentID := range agents {
		agentIDs = append(agentIDs, agentID)
	}
	sort.Strings(agentIDs)
	for _, agentID := range agentIDs {
		before := sortedServiceRuntimeRows(legacy.ForAgent(agentID))
		after := sortedServiceRuntimeRows(compiled.ForAgent(agentID))
		if err := compareServiceCenterHTTP(agentID, before.HTTPRules, after.HTTPRules); err != nil {
			return err
		}
		if err := compareServiceCenterL4(agentID, before.L4Rules, after.L4Rules); err != nil {
			return err
		}
		if err := compareServiceCenterJSON(agentID, "relay listener references",
			sortedInts(referencedRelayListenerIDs(before.HTTPRules, before.L4Rules)),
			sortedInts(referencedRelayListenerIDs(after.HTTPRules, after.L4Rules))); err != nil {
			return err
		}
	}
	listenersBefore := append([]RelayListenerRow(nil), input.RelayListeners...)
	sort.Slice(listenersBefore, func(i, j int) bool { return listenersBefore[i].ID < listenersBefore[j].ID })
	listenersAfter = append([]RelayListenerRow(nil), listenersAfter...)
	sort.Slice(listenersAfter, func(i, j int) bool { return listenersAfter[i].ID < listenersAfter[j].ID })
	return compareServiceCenterJSON("*", "relay listeners", snapshotRelayListeners(listenersBefore, nil), snapshotRelayListeners(listenersAfter, nil))
}

func serviceCenterRuleKey(kind, agentID string, id int) string {
	return fmt.Sprintf("%s\x00%s\x00%d", kind, strings.TrimSpace(agentID), id)
}

func sortedServiceRuntimeRows(rows ServiceRuntimeRows) ServiceRuntimeRows {
	sort.SliceStable(rows.HTTPRules, func(i, j int) bool { return rows.HTTPRules[i].ID < rows.HTTPRules[j].ID })
	sort.SliceStable(rows.L4Rules, func(i, j int) bool { return rows.L4Rules[i].ID < rows.L4Rules[j].ID })
	return rows
}

func sortedInts(values []int) []int {
	out := append([]int{}, values...)
	sort.Ints(out)
	return out
}

type serviceCenterRuntimeIdentity struct {
	ID         int    `json:"id"`
	EntryToken string `json:"entry_token"`
	Revision   int    `json:"revision"`
	Enabled    bool   `json:"enabled"`
}

func compareServiceCenterHTTP(agentID string, before, after []HTTPRuleRow) error {
	identity := func(rows []HTTPRuleRow) []serviceCenterRuntimeIdentity {
		out := make([]serviceCenterRuntimeIdentity, 0, len(rows))
		for _, row := range rows {
			out = append(out, serviceCenterRuntimeIdentity{row.ID, row.EntryToken, row.Revision, row.Enabled})
		}
		return out
	}
	enabled := func(rows []HTTPRuleRow) []HTTPRuleRow {
		out := append([]HTTPRuleRow(nil), rows...)
		for index := range out {
			out[index].Enabled = true
		}
		return out
	}
	if err := compareServiceCenterJSON(agentID, "HTTP entry identity", identity(before), identity(after)); err != nil {
		return err
	}
	if err := compareServiceCenterJSON(agentID, "HTTP rules", snapshotHTTPRules(before, false), snapshotHTTPRules(after, false)); err != nil {
		return err
	}
	return compareServiceCenterJSON(agentID, "HTTP rule specs", snapshotHTTPRules(enabled(before), true), snapshotHTTPRules(enabled(after), true))
}

func compareServiceCenterL4(agentID string, before, after []L4RuleRow) error {
	identity := func(rows []L4RuleRow) []serviceCenterRuntimeIdentity {
		out := make([]serviceCenterRuntimeIdentity, 0, len(rows))
		for _, row := range rows {
			out = append(out, serviceCenterRuntimeIdentity{row.ID, row.EntryToken, row.Revision, row.Enabled})
		}
		return out
	}
	enabled := func(rows []L4RuleRow) []L4RuleRow {
		out := append([]L4RuleRow(nil), rows...)
		for index := range out {
			out[index].Enabled = true
		}
		return out
	}
	if err := compareServiceCenterJSON(agentID, "L4 entry identity", identity(before), identity(after)); err != nil {
		return err
	}
	if err := compareServiceCenterJSON(agentID, "L4 rules", snapshotL4Rules(filterSyncL4RuleRows(before), false), snapshotL4Rules(filterSyncL4RuleRows(after), false)); err != nil {
		return err
	}
	return compareServiceCenterJSON(agentID, "L4 rule specs", snapshotL4Rules(enabled(before), true), snapshotL4Rules(enabled(after), true))
}

func compareServiceCenterJSON(agentID, subject string, before, after any) error {
	want, err := json.Marshal(before)
	if err != nil {
		return err
	}
	got, err := json.Marshal(after)
	if err != nil {
		return err
	}
	if string(want) == string(got) {
		return nil
	}
	return fmt.Errorf("agent %q %s differ after conversion: before %s, after %s", agentID, subject, truncateServiceCenterDiff(want), truncateServiceCenterDiff(got))
}

func truncateServiceCenterDiff(data []byte) string {
	const limit = 2048
	if len(data) <= limit {
		return string(data)
	}
	return string(data[:limit]) + "…"
}

// dropServiceCenterLegacyTables drops the rule-era tables after a committed
// migration. Each drop is independent, so an interrupted run resumes on the
// next start.
func (s *GormStore) dropServiceCenterLegacyTables(ctx context.Context) ([]string, error) {
	dropped := []string{}
	// Re-check right before dropping: rows written after the conversion
	// step are kept for the next start.
	residual, err := s.serviceCenterResidual(ctx)
	if err != nil {
		// Another instance starting concurrently may have dropped some of
		// the tables while they were read: nothing is left to drop when all
		// are gone, otherwise the remaining tables are read again.
		if !s.serviceCenterLegacyTablesPresent(ctx) {
			return dropped, nil
		}
		if residual, err = s.serviceCenterResidual(ctx); err != nil {
			if !s.serviceCenterLegacyTablesPresent(ctx) {
				return dropped, nil
			}
			return dropped, fmt.Errorf("inspect legacy rule tables: %w", err)
		}
	}
	if !residual.Empty() {
		return dropped, fmt.Errorf("the legacy tables still hold %s that services do not represent; they were kept", residual)
	}
	migrator := s.db.WithContext(ctx).Migrator()
	for _, table := range ServiceCenterLegacyTables {
		if !migrator.HasTable(table) {
			continue
		}
		if err := migrator.DropTable(table); err != nil {
			// A concurrently starting instance may have dropped it first.
			if !migrator.HasTable(table) {
				s.forgetCachedTable(table)
				continue
			}
			return dropped, fmt.Errorf("drop %s: %w", table, err)
		}
		s.forgetCachedTable(table)
		dropped = append(dropped, table)
		if err := serviceCenterFailpoint("after_drop:" + table); err != nil {
			return dropped, err
		}
	}
	return dropped, nil
}

func (s *GormStore) serviceCenterLegacyTablesPresent(ctx context.Context) bool {
	migrator := s.db.WithContext(ctx).Migrator()
	for _, table := range ServiceCenterLegacyTables {
		if migrator.HasTable(table) {
			return true
		}
	}
	return false
}

func (s *GormStore) forgetCachedTable(table string) {
	owner := s
	if s.rootStore != nil {
		owner = s.rootStore
	}
	owner.knownTables.Delete(table)
}
