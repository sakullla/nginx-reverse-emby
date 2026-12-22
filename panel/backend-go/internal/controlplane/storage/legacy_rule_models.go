package storage

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// Legacy rule-era row models. The service center stores every published
// service in the services table (see service_models.go); these rows remain only
// so the one-time service center migration, v1 backup import and the remaining
// legacy readers can load the pre-migration rules, l4_rules, access_services and
// access_service_operations tables.

type AccessServiceRow struct {
	ID                       string `gorm:"column:id;primaryKey"`
	Name                     string `gorm:"column:name;not null;default:''"`
	EntryAgentID             string `gorm:"column:entry_agent_id;not null;default:''"`
	ServiceAgentID           string `gorm:"column:service_agent_id;not null;default:''"`
	BackendURL               string `gorm:"column:backend_url;not null;default:''"`
	EntryURL                 string `gorm:"column:entry_url;not null;default:''"`
	RuleAgentID              string `gorm:"column:rule_agent_id;not null;default:''"`
	RuleID                   int    `gorm:"column:rule_id;not null;default:0"`
	PendingRuleAgentID       string `gorm:"column:pending_rule_agent_id;not null;default:''"`
	PendingRuleID            int    `gorm:"column:pending_rule_id;not null;default:0"`
	DedicatedListenerAgentID string `gorm:"column:dedicated_listener_agent_id;not null;default:''"`
	DedicatedListenerID      int    `gorm:"column:dedicated_listener_id;not null;default:0"`
	SwitchPhase              string `gorm:"column:switch_phase;not null;default:''"`
	PathMode                 string `gorm:"column:path_mode;not null;default:''"`
	PathSummary              string `gorm:"column:path_summary;not null;default:''"`
	ProbeJSON                string `gorm:"column:probes;not null;default:'[]'"`
	ClientConfirmJSON        string `gorm:"column:client_confirmation;not null;default:''"`
	BaselineJSON             string `gorm:"column:rule_baseline;not null;default:''"`
	RelayListenPort          int    `gorm:"column:relay_listen_port;not null;default:0"`
	RelayPublicHost          string `gorm:"column:relay_public_host;not null;default:''"`
	DeletionPending          bool   `gorm:"column:deletion_pending;not null;default:false"`
	DeletionJSON             string `gorm:"column:deletion;not null;default:''"`
	RetiredRuleAgentID       string `gorm:"column:retired_rule_agent_id;not null;default:''"`
	RetiredRevision          int    `gorm:"column:retired_revision;not null;default:0"`
	LastError                string `gorm:"column:last_error;not null;default:''"`
	CreatedAt                string `gorm:"column:created_at;not null;default:''"`
	UpdatedAt                string `gorm:"column:updated_at;not null;default:''"`
}

func (AccessServiceRow) TableName() string { return "access_services" }

type AccessServiceOperationRow struct {
	IdempotencyKey string `gorm:"column:idempotency_key;primaryKey"`
	Fingerprint    string `gorm:"column:fingerprint;not null"`
	ServiceID      string `gorm:"column:service_id;not null;default:'';index:idx_access_service_operations_service"`
	Operation      string `gorm:"column:operation;not null"`
	ResponseJSON   string `gorm:"column:response_json;not null"`
	CreatedAt      string `gorm:"column:created_at;not null"`
}

func (AccessServiceOperationRow) TableName() string { return "access_service_operations" }

type HTTPRuleRow struct {
	HealthCheck *HealthCheck `gorm:"-" json:"health_check,omitempty"`

	ID                     int    `gorm:"column:id;primaryKey"`
	AgentID                string `gorm:"column:agent_id;primaryKey;index:idx_rules_agent"`
	EntryToken             string `gorm:"column:entry_token;size:64;not null;default:''" json:"-"`
	FrontendURL            string `gorm:"column:frontend_url"`
	BackendURL             string `gorm:"column:backend_url"`
	BackendsJSON           string `gorm:"column:backends"`
	LoadBalancingJSON      string `gorm:"column:load_balancing"`
	Enabled                bool   `gorm:"column:enabled"`
	TagsJSON               string `gorm:"column:tags"`
	ProxyRedirect          bool   `gorm:"column:proxy_redirect"`
	RillightAcceleration   bool   `gorm:"column:rillight_acceleration;not null;default:false"`
	RelayChainJSON         string `gorm:"column:relay_chain"`
	RelayLayersJSON        string `gorm:"column:relay_layers"`
	RelayObfs              bool   `gorm:"column:relay_obfs"`
	PassProxyHeaders       bool   `gorm:"column:pass_proxy_headers"`
	UserAgent              string `gorm:"column:user_agent"`
	CustomHeadersJSON      string `gorm:"column:custom_headers"`
	EgressProfileID        *int   `gorm:"column:egress_profile_id"`
	TrustedProxyRangesJSON string `gorm:"column:trusted_proxy_ranges;not null;default:'[]'"`
	PolicyRefJSON          string `gorm:"column:policy_ref;not null;default:''"`
	RedirectHTTPToHTTPS    bool   `gorm:"column:redirect_http_to_https;not null;default:false"`
	RedirectHTTPStatus     int    `gorm:"column:redirect_http_status;not null;default:0"`
	HTTP3Enabled           *bool  `gorm:"column:http3_enabled"`
	BasicAuthJSON          string `gorm:"column:basic_auth;not null;default:''"`
	ResponseHeadersJSON    string `gorm:"column:response_headers;not null;default:'[]'"`
	SecurityHeadersJSON    string `gorm:"column:security_headers;not null;default:''"`
	CORSJSON               string `gorm:"column:cors;not null;default:''"`
	UpstreamTLSJSON        string `gorm:"column:upstream_tls;not null;default:''"`
	TimeoutsJSON           string `gorm:"column:timeouts;not null;default:''"`
	AccessLogEnabled       *bool  `gorm:"column:access_log_enabled"`
	Revision               int    `gorm:"column:revision"`
}

type L4RuleRow struct {
	HealthCheck *HealthCheck `gorm:"-" json:"health_check,omitempty"`

	ID                 int    `gorm:"column:id;primaryKey"`
	AgentID            string `gorm:"column:agent_id;primaryKey;index:idx_l4_rules_agent"`
	EntryToken         string `gorm:"column:entry_token;size:64;not null;default:''" json:"-"`
	Name               string `gorm:"column:name"`
	Protocol           string `gorm:"column:protocol"`
	ListenHost         string `gorm:"column:listen_host"`
	ListenPort         int    `gorm:"column:listen_port"`
	ListenPortEnd      int    `gorm:"column:listen_port_end;not null;default:0"`
	BackendPortMode    string `gorm:"column:backend_port_mode;not null;default:''"`
	UpstreamHost       string `gorm:"column:upstream_host"`
	UpstreamPort       int    `gorm:"column:upstream_port"`
	BackendsJSON       string `gorm:"column:backends"`
	LoadBalancingJSON  string `gorm:"column:load_balancing"`
	TuningJSON         string `gorm:"column:tuning"`
	RelayChainJSON     string `gorm:"column:relay_chain"`
	RelayLayersJSON    string `gorm:"column:relay_layers"`
	RelayObfs          bool   `gorm:"column:relay_obfs"`
	ListenMode         string `gorm:"column:listen_mode;not null;default:'tcp'"`
	SNIHostsJSON       string `gorm:"column:sni_hosts;not null;default:'[]'"`
	SNIDefault         bool   `gorm:"column:sni_default;not null;default:false"`
	EgressProfileID    *int   `gorm:"column:egress_profile_id"`
	ProxyEntryAuthJSON string `gorm:"column:proxy_entry_auth;not null;default:'{}'"`
	PolicyRefJSON      string `gorm:"column:policy_ref;not null;default:''"`
	AccessLogEnabled   *bool  `gorm:"column:access_log_enabled"`
	Enabled            bool   `gorm:"column:enabled"`
	TagsJSON           string `gorm:"column:tags"`
	Revision           int    `gorm:"column:revision"`
}

func (HTTPRuleRow) TableName() string {
	return "rules"
}

func (L4RuleRow) TableName() string {
	return "l4_rules"
}

// legacyRuleModels are the rule-era tables. Bootstrap never creates them; an
// existing pre-migration database keeps them until the service center
// migration converts and drops them.
func legacyRuleModels() []any {
	return []any{&HTTPRuleRow{}, &L4RuleRow{}, &AccessServiceRow{}, &AccessServiceOperationRow{}}
}

// upgradeExistingLegacyRuleTables brings rule-era tables that still exist up
// to the last rule-era column set so the migration can read them. Missing
// tables are left missing.
func upgradeExistingLegacyRuleTables(tx *gorm.DB) error {
	for _, model := range legacyRuleModels() {
		if !tx.Migrator().HasTable(model) {
			continue
		}
		if err := tx.AutoMigrate(model); err != nil {
			return err
		}
	}
	return nil
}

// runtimeRuleRowsForBootstrap returns every runtime entry the bootstrap
// backfills and storage readers must see: the compiled services and, only
// before the service center migration marker exists, the rule-era rows. After
// the marker the services table is the only source of truth; legacy rows that
// survive an interrupted table drop are already represented by services and
// are never read as live entries.
func runtimeRuleRowsForBootstrap(tx *gorm.DB) ([]HTTPRuleRow, []L4RuleRow, error) {
	httpRows := []HTTPRuleRow{}
	l4Rows := []L4RuleRow{}
	migrated, err := serviceCenterMarkerPresent(tx)
	if err != nil {
		return nil, nil, err
	}
	if !migrated && tx.Migrator().HasTable(&HTTPRuleRow{}) {
		if err := tx.Find(&httpRows).Error; err != nil {
			return nil, nil, err
		}
	}
	if !migrated && tx.Migrator().HasTable(&L4RuleRow{}) {
		if err := tx.Find(&l4Rows).Error; err != nil {
			return nil, nil, err
		}
	}
	if !tx.Migrator().HasTable(&ServiceRow{}) {
		return httpRows, l4Rows, nil
	}
	var serviceRows []ServiceRow
	if err := tx.Order("id").Find(&serviceRows).Error; err != nil {
		return nil, nil, err
	}
	services, err := DecodeServiceRows(serviceRows)
	if err != nil {
		return nil, nil, err
	}
	compiled, err := CompileServicesRows(services)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]struct{}{}
	for _, row := range httpRows {
		seen[fmt.Sprintf("%s\x00%d", row.AgentID, row.ID)] = struct{}{}
	}
	for _, row := range compiled.HTTPRules {
		if _, dup := seen[fmt.Sprintf("%s\x00%d", row.AgentID, row.ID)]; !dup {
			httpRows = append(httpRows, row)
		}
	}
	seen = map[string]struct{}{}
	for _, row := range l4Rows {
		seen[fmt.Sprintf("%s\x00%d", row.AgentID, row.ID)] = struct{}{}
	}
	for _, row := range compiled.L4Rules {
		if _, dup := seen[fmt.Sprintf("%s\x00%d", row.AgentID, row.ID)]; !dup {
			l4Rows = append(l4Rows, row)
		}
	}
	return httpRows, l4Rows, nil
}

// serviceCenterMarkerPresent reports whether the service center migration
// marker is committed.
func serviceCenterMarkerPresent(tx *gorm.DB) (bool, error) {
	if !tx.Migrator().HasTable(&MetaRow{}) {
		return false, nil
	}
	values, err := loadMetaValues(tx, ServiceCenterMigrationMarkerKey)
	if err != nil {
		return false, err
	}
	_, marked := values[ServiceCenterMigrationMarkerKey]
	return marked, nil
}

// runtimeRuleEntryExists reports whether agentID runs the HTTP (http=true) or
// L4 runtime entry id, in a rule-era table or a compiled service.
func runtimeRuleEntryExists(tx *gorm.DB, http bool, agentID string, id int) (bool, error) {
	httpRows, l4Rows, err := runtimeRuleRowsForBootstrap(tx)
	if err != nil {
		return false, err
	}
	if http {
		for _, row := range httpRows {
			if row.AgentID == agentID && row.ID == id {
				return true, nil
			}
		}
		return false, nil
	}
	for _, row := range l4Rows {
		if row.AgentID == agentID && row.ID == id {
			return true, nil
		}
	}
	return false, nil
}

// ListLegacyRuleRows reads every row of the rule-era rules and l4_rules
// tables, across all agents including agents that no longer exist. It is
// used by the pre-migration v1 backup; missing tables read as empty.
func (s *GormStore) ListLegacyRuleRows(ctx context.Context) ([]HTTPRuleRow, []L4RuleRow, error) {
	httpRows := []HTTPRuleRow{}
	l4Rows := []L4RuleRow{}
	db := s.db.WithContext(ctx)
	if db.Migrator().HasTable(&HTTPRuleRow{}) {
		if err := db.Order("agent_id, id").Find(&httpRows).Error; err != nil {
			return nil, nil, err
		}
	}
	if db.Migrator().HasTable(&L4RuleRow{}) {
		if err := db.Order("agent_id, id").Find(&l4Rows).Error; err != nil {
			return nil, nil, err
		}
	}
	for index := range httpRows {
		normalizeHTTPRuleRow(&httpRows[index])
	}
	for index := range l4Rows {
		normalizeL4RuleRow(&l4Rows[index])
	}
	return httpRows, l4Rows, nil
}

// InsertLegacyRuleRows writes rule-era rows into the legacy tables, creating
// them when missing. It exists for migration fixtures and tooling that need a
// pre-service-center database; the control plane itself never writes them.
func (s *GormStore) InsertLegacyRuleRows(ctx context.Context, httpRows []HTTPRuleRow, l4Rows []L4RuleRow) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&HTTPRuleRow{}, &L4RuleRow{}); err != nil {
			return err
		}
		for _, row := range httpRows {
			if row.EntryToken == "" {
				token, err := newPolicyEntryToken()
				if err != nil {
					return err
				}
				row.EntryToken = token
			}
			normalizeHTTPRuleRow(&row)
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		for _, row := range l4Rows {
			if row.EntryToken == "" {
				token, err := newPolicyEntryToken()
				if err != nil {
					return err
				}
				row.EntryToken = token
			}
			normalizeL4RuleRow(&row)
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// InsertLegacyAccessServiceRows writes rule-era access service rows (fixture
// and tooling helper, see InsertLegacyRuleRows).
func (s *GormStore) InsertLegacyAccessServiceRows(ctx context.Context, rows []AccessServiceRow) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&AccessServiceRow{}, &AccessServiceOperationRow{}); err != nil {
			return err
		}
		for _, row := range rows {
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// deleteRuntimeEntryOwnerTx removes the runtime entry (agentID, id): the
// service that compiles to it and, while it still exists, the rule-era row.
func deleteRuntimeEntryOwnerTx(tx *gorm.DB, http bool, agentID string, id int) error {
	if http && tx.Migrator().HasTable(&HTTPRuleRow{}) {
		if err := tx.Where("agent_id = ? AND id = ?", agentID, id).Delete(&HTTPRuleRow{}).Error; err != nil {
			return err
		}
	}
	if !http && tx.Migrator().HasTable(&L4RuleRow{}) {
		if err := tx.Where("agent_id = ? AND id = ?", agentID, id).Delete(&L4RuleRow{}).Error; err != nil {
			return err
		}
	}
	if !tx.Migrator().HasTable(&ServiceRow{}) {
		return nil
	}
	var serviceRows []ServiceRow
	if err := tx.Order("id").Find(&serviceRows).Error; err != nil {
		return err
	}
	for _, row := range serviceRows {
		service, err := DecodeServiceRow(row)
		if err != nil {
			return err
		}
		compiled, err := CompileServiceRows(service)
		if err != nil {
			return err
		}
		owns := false
		if http {
			for _, entry := range compiled.HTTPRules {
				owns = owns || (entry.AgentID == agentID && entry.ID == id)
			}
		} else {
			for _, entry := range compiled.L4Rules {
				owns = owns || (entry.AgentID == agentID && entry.ID == id)
			}
		}
		if owns {
			if err := deleteServiceHistory(tx, row.ID); err != nil {
				return err
			}
			if err := tx.Where("id = ?", row.ID).Delete(&ServiceRow{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
