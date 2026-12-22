package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// EnsureServicesSchema creates the services table and the relay listener
// ownership column on stores whose bootstrap does not migrate them yet.
func (s *GormStore) EnsureServicesSchema(ctx context.Context) error {
	return s.db.WithContext(ctx).AutoMigrate(&ServiceRow{}, &RelayListenerRow{}, &ServiceHistoryRow{}, &ServiceChangeReceipt{}, &ServiceHealthRow{})
}

func (s *GormStore) servicesTableExists() bool {
	return s.db.Migrator().HasTable(&ServiceRow{})
}

// ListServices returns every service ordered by ID. Before the services table
// exists (pre service-center schema) it returns an empty list.
func (s *GormStore) ListServices(ctx context.Context) ([]Service, error) {
	if !s.servicesTableExists() {
		return []Service{}, nil
	}
	var rows []ServiceRow
	if err := s.db.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return DecodeServiceRows(rows)
}

// ListServicesForAgent returns services whose current or previous (cutover)
// entry runs on agentID.
func (s *GormStore) ListServicesForAgent(ctx context.Context, agentID string) ([]Service, error) {
	services, err := s.ListServices(ctx)
	if err != nil {
		return nil, err
	}
	agentID = strings.TrimSpace(agentID)
	filtered := make([]Service, 0, len(services))
	for _, service := range services {
		for _, entryAgentID := range ServiceEntryAgentIDs(service) {
			if entryAgentID == agentID {
				filtered = append(filtered, service)
				break
			}
		}
	}
	return filtered, nil
}

func (s *GormStore) GetService(ctx context.Context, id int) (Service, bool, error) {
	if !s.servicesTableExists() {
		return Service{}, false, nil
	}
	var row ServiceRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Service{}, false, nil
	}
	if err != nil {
		return Service{}, false, err
	}
	service, err := DecodeServiceRow(row)
	if err != nil {
		return Service{}, false, err
	}
	return service, true, nil
}

// SaveService inserts or replaces one service. The entry token identifies the
// entry incarnation: a stored service keeps its token (a caller-supplied token
// never replaces it) until its policy entry kind changes (web/tcp/udp), which
// rotates the token and retires the plugin policy entry modes of the old
// incarnation. A new service keeps a supplied token or gets a fresh one.
func (s *GormStore) SaveService(ctx context.Context, service Service) error {
	return s.SaveServices(ctx, []Service{service})
}

// SaveServices inserts or replaces services in one transaction.
func (s *GormStore) SaveServices(ctx context.Context, services []Service) error {
	return s.SaveServiceChanges(ctx, services, ServiceChange{})
}

// SaveServiceChanges persists the new versions and attribution in the caller's
// transaction. The caller receives the stamped rows for its response.
func (s *GormStore) SaveServiceChanges(ctx context.Context, services []Service, change ServiceChange) error {
	if len(services) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ids := make([]int, 0, len(services))
		for _, service := range services {
			if service.ID <= 0 {
				return fmt.Errorf("service id must be positive")
			}
			ids = append(ids, service.ID)
		}
		var existing []ServiceRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Find(&existing).Error; err != nil {
			return err
		}
		stored := make(map[int]Service, len(existing))
		for _, row := range existing {
			service, err := DecodeServiceRow(row)
			if err != nil {
				return err
			}
			stored[row.ID] = service
		}
		rows := make([]ServiceRow, 0, len(services))
		seen := make(map[int]struct{}, len(services))
		for index, service := range services {
			if _, duplicate := seen[service.ID]; duplicate {
				return fmt.Errorf("service id %d is duplicated", service.ID)
			}
			seen[service.ID] = struct{}{}
			if previous, found := stored[service.ID]; found {
				service.EntryToken = previous.EntryToken
				previousNode, previousKind := servicePolicyEntry(previous)
				node, kind := servicePolicyEntry(service)
				rotated := previousNode != node || previousKind != kind
				if rotated {
					service.EntryToken = ""
				}
				currentEntries := map[servicePolicyEntryKey]struct{}{}
				for _, entry := range servicePolicyEntries(service) {
					currentEntries[entry] = struct{}{}
				}
				for _, prevEntry := range servicePolicyEntries(previous) {
					if _, kept := currentEntries[prevEntry]; rotated || !kept {
						if err := deletePluginPolicyEntryModesTx(tx, prevEntry.node, prevEntry.kind, []string{prevEntry.entryID}); err != nil {
							return err
						}
					}
				}
			}
			if strings.TrimSpace(service.EntryToken) == "" {
				token, err := newPolicyEntryToken()
				if err != nil {
					return err
				}
				service.EntryToken = token
			}
			for _, entry := range servicePolicyEntries(service) {
				if err := tx.Model(&PluginPolicyEntryModeRow{}).Where("node_id = ? AND kind = ? AND entry_id = ? AND entry_token = ''", entry.node, entry.kind, entry.entryID).Update("entry_token", service.EntryToken).Error; err != nil {
					return err
				}
			}
			if err := recordServiceChange(tx, stored[service.ID], &service, change); err != nil {
				return err
			}
			if ctx.Value(mcpCommitKey{}) != nil {
				if err := s.transactionView(tx).commitMCP(ctx, stored[service.ID], service, change); err != nil {
					return err
				}
			}
			if change.Action != "" {
				services[index] = service
			}
			row, err := EncodeServiceRow(service)
			if err != nil {
				return err
			}
			rows = append(rows, row)
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&rows).Error
	})
}

// DeleteService removes one service, retires the plugin policy entry modes of
// its entry incarnation and cascades its traffic history (R15).
func (s *GormStore) DeleteService(ctx context.Context, id int) error {
	if !s.servicesTableExists() {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row ServiceRow
		if err := tx.Where("id = ?", id).Limit(1).Find(&row).Error; err != nil || row.ID == 0 {
			return err
		}
		service, decodeErr := DecodeServiceRow(row)
		if decodeErr == nil {
			for _, entry := range servicePolicyEntries(service) {
				if err := deletePluginPolicyEntryModesTx(tx, entry.node, entry.kind, []string{entry.entryID}); err != nil {
					return err
				}
			}
		} else {
			service = Service{ID: id}
		}
		if err := deleteServiceTrafficTx(tx, service); err != nil {
			return err
		}
		if err := deleteServiceHistory(tx, id); err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&ServiceRow{}).Error
	})
}

// deleteServiceTrafficTx removes the traffic history of a service: every
// service-scope bucket and raw cursor under its ID (on any node the service
// ever ran on) and, while a cutover keeps a previous entry under another ID,
// that entry's history on its node.
func deleteServiceTrafficTx(tx *gorm.DB, service Service) error {
	models := append(trafficScopedDataModels(), &AgentTrafficRawCursorRow{})
	if service.ID > 0 {
		if _, err := deleteTrafficRows(tx, models, "scope_type = ? AND scope_id = ?", ServiceTrafficScopeType, strconv.Itoa(service.ID)); err != nil {
			return err
		}
	}
	if service.State.SecondaryEntryID > 0 && service.State.SecondaryEntryID != service.ID {
		if _, err := deleteTrafficRows(tx, models, "scope_type = ? AND scope_id = ?", ServiceTrafficScopeType, strconv.Itoa(service.State.SecondaryEntryID)); err != nil {
			return err
		}
	}
	if previous := servicePreviousEntry(service); previous != nil {
		agentID := strings.TrimSpace(previous.Config.EntryAgentID)
		if agentID != "" {
			if previous.EntryID > 0 && previous.EntryID != service.ID {
				if _, err := deleteTrafficRows(tx, models, "agent_id = ? AND scope_type = ? AND scope_id = ?", agentID, ServiceTrafficScopeType, strconv.Itoa(previous.EntryID)); err != nil {
					return err
				}
			}
			if previous.SecondaryEntryID > 0 && previous.SecondaryEntryID != service.ID && previous.SecondaryEntryID != service.State.SecondaryEntryID {
				if _, err := deleteTrafficRows(tx, models, "agent_id = ? AND scope_type = ? AND scope_id = ?", agentID, ServiceTrafficScopeType, strconv.Itoa(previous.SecondaryEntryID)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type servicePolicyEntryKey struct {
	node    string
	kind    string
	entryID string
}

// servicePolicyEntries returns every plugin policy entry (node, kind, entryID)
// a service compiles to (one for web/tcp/udp, two for tcp_udp).
func servicePolicyEntries(service Service) []servicePolicyEntryKey {
	node, primaryKind := servicePolicyEntry(service)
	entries := []servicePolicyEntryKey{{node: node, kind: primaryKind, entryID: strconv.Itoa(service.ID)}}
	if service.Kind == ServiceKindPort &&
		strings.EqualFold(strings.TrimSpace(service.Entry.Protocol), ServiceProtocolTCPUDP) &&
		service.State.SecondaryEntryID > 0 && service.State.SecondaryEntryID != service.ID {
		entries = append(entries, servicePolicyEntryKey{
			node:    node,
			kind:    pluginsdk.PolicyEntryUDP,
			entryID: strconv.Itoa(service.State.SecondaryEntryID),
		})
	}
	return entries
}

// servicePolicyEntry is the plugin policy entry (node and kind) a service
// compiles to: web services are HTTP entries, port services TCP or UDP
// entries on the entry agent.
func servicePolicyEntry(service Service) (string, string) {
	if service.Kind == ServiceKindWeb {
		return strings.TrimSpace(service.EntryAgentID), pluginsdk.PolicyEntryHTTP
	}
	if strings.EqualFold(strings.TrimSpace(service.Entry.Protocol), "udp") {
		return strings.TrimSpace(service.EntryAgentID), pluginsdk.PolicyEntryUDP
	}
	return strings.TrimSpace(service.EntryAgentID), pluginsdk.PolicyEntryTCP
}

// SetRelayListenerManagedBy marks (serviceID > 0) or releases (serviceID <= 0)
// service ownership of a relay listener.
func (s *GormStore) SetRelayListenerManagedBy(ctx context.Context, listenerID int, serviceID int) error {
	var value any
	if serviceID > 0 {
		value = serviceID
	}
	return s.db.WithContext(ctx).Model(&RelayListenerRow{}).Where("id = ?", listenerID).Update("managed_by_service_id", value).Error
}

// ListServiceManagedRelayListeners returns listeners owned by serviceID.
func (s *GormStore) ListServiceManagedRelayListeners(ctx context.Context, serviceID int) ([]RelayListenerRow, error) {
	var rows []RelayListenerRow
	if err := s.db.WithContext(ctx).Where("managed_by_service_id = ?", serviceID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for index := range rows {
		normalizeRelayListenerRow(&rows[index])
	}
	return rows, nil
}

// EncodeServiceRow converts a service to its persisted row.
func EncodeServiceRow(service Service) (ServiceRow, error) {
	tags := service.Tags
	if tags == nil {
		tags = []string{}
	}
	backends := service.Backends
	if backends == nil {
		backends = []ServiceBackend{}
	}
	encoded := map[string]any{
		"tags":           tags,
		"entry":          service.Entry,
		"backends":       backends,
		"load_balancing": service.LoadBalancing,
		"routing":        service.Routing,
		"options":        service.Options,
		"state":          service.State,
	}
	columns := make(map[string]string, len(encoded))
	for name, value := range encoded {
		data, err := json.Marshal(value)
		if err != nil {
			return ServiceRow{}, fmt.Errorf("encode service %d %s: %w", service.ID, name, err)
		}
		columns[name] = string(data)
	}
	policyRef := ""
	if service.PolicyRef != nil {
		data, err := json.Marshal(service.PolicyRef)
		if err != nil {
			return ServiceRow{}, fmt.Errorf("encode service %d policy_ref: %w", service.ID, err)
		}
		policyRef = string(data)
	}
	return ServiceRow{
		ID:                service.ID,
		Kind:              strings.TrimSpace(service.Kind),
		Name:              service.Name,
		EntryAgentID:      strings.TrimSpace(service.EntryAgentID),
		ServiceAgentID:    strings.TrimSpace(service.ServiceAgentID),
		Enabled:           service.Enabled,
		TagsJSON:          columns["tags"],
		EntryJSON:         columns["entry"],
		BackendsJSON:      columns["backends"],
		LoadBalancingJSON: columns["load_balancing"],
		RoutingJSON:       columns["routing"],
		OptionsJSON:       columns["options"],
		PolicyRefJSON:     policyRef,
		EgressProfileID:   copyOptionalPositiveInt(service.EgressProfileID),
		AccessLogEnabled:  copyOptionalBool(service.AccessLogEnabled),
		EntryToken:        service.EntryToken,
		ConfigVersion:     service.ConfigVersion,
		Revision:          service.Revision,
		StateJSON:         columns["state"],
		CreatedAt:         service.CreatedAt,
		UpdatedAt:         service.UpdatedAt,
	}, nil
}

// DecodeServiceRow converts a persisted row to a service.
func DecodeServiceRow(row ServiceRow) (Service, error) {
	service := Service{
		ID:               row.ID,
		Kind:             strings.TrimSpace(row.Kind),
		Name:             row.Name,
		EntryAgentID:     strings.TrimSpace(row.EntryAgentID),
		ServiceAgentID:   strings.TrimSpace(row.ServiceAgentID),
		Enabled:          row.Enabled,
		EgressProfileID:  copyOptionalPositiveInt(row.EgressProfileID),
		AccessLogEnabled: copyOptionalBool(row.AccessLogEnabled),
		EntryToken:       row.EntryToken,
		ConfigVersion:    row.ConfigVersion,
		Revision:         row.Revision,
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}
	for _, column := range []struct {
		name     string
		raw      string
		fallback string
		target   any
	}{
		{"tags", row.TagsJSON, "[]", &service.Tags},
		{"entry", row.EntryJSON, "{}", &service.Entry},
		{"backends", row.BackendsJSON, "[]", &service.Backends},
		{"load_balancing", row.LoadBalancingJSON, "{}", &service.LoadBalancing},
		{"routing", row.RoutingJSON, "{}", &service.Routing},
		{"options", row.OptionsJSON, "{}", &service.Options},
		{"state", row.StateJSON, "{}", &service.State},
	} {
		raw := defaultJSON(column.raw, column.fallback)
		if raw == "null" {
			raw = column.fallback
		}
		if err := json.Unmarshal([]byte(raw), column.target); err != nil {
			return Service{}, fmt.Errorf("decode service %d %s: %w", row.ID, column.name, err)
		}
	}
	if service.Tags == nil {
		service.Tags = []string{}
	}
	if service.Backends == nil {
		service.Backends = []ServiceBackend{}
	}
	if raw := strings.TrimSpace(row.PolicyRefJSON); raw != "" && raw != "null" {
		// Same fail-closed rule as rule-era rows: a malformed persisted policy
		// attachment must reach the Agent as an invalid reference instead of
		// silently dropping protection.
		service.PolicyRef = parsePolicyRef(raw)
	}
	return service, nil
}

// DecodeServiceRows decodes rows and keeps them ordered by ID.
func DecodeServiceRows(rows []ServiceRow) ([]Service, error) {
	services := make([]Service, 0, len(rows))
	for _, row := range rows {
		service, err := DecodeServiceRow(row)
		if err != nil {
			return nil, err
		}
		services = append(services, service)
	}
	sort.SliceStable(services, func(i, j int) bool { return services[i].ID < services[j].ID })
	return services, nil
}

// ServicesAfterAgentDeletion decides what happens to services when agentID is
// deleted. A service entered only on the agent goes with it. A cutover that
// involves the agent is finished on the surviving side instead of leaving a
// dangling previous entry or dropping a live service:
//   - the old (previous) entry ran on the agent: the cutover completes and the
//     new entry stays as is;
//   - the new entry ran on the agent while the previous entry runs elsewhere
//     under the service ID: the cutover is cancelled and the previous
//     configuration becomes the service again (the surviving node already
//     runs exactly that entry, so no revision is needed).
//
// A previous entry kept under a different ID (a migrated in-flight cutover)
// cannot be restored without a new revision; such a service is deleted as
// before. updated holds the services to save, deleted the services to remove.
func ServicesAfterAgentDeletion(services []Service, agentID string, now string) (updated []Service, deleted []Service) {
	agentID = strings.TrimSpace(agentID)
	for _, service := range services {
		entryOnAgent := strings.TrimSpace(service.EntryAgentID) == agentID
		previous := servicePreviousEntry(service)
		previousOnAgent := previous != nil && strings.TrimSpace(previous.Config.EntryAgentID) == agentID
		switch {
		case entryOnAgent && previous != nil && !previousOnAgent && (previous.EntryID <= 0 || previous.EntryID == service.ID):
			restored := previous.Config
			restored.ID = service.ID
			restored.Kind = service.Kind
			restored.Name = service.Name
			restored.Tags = append([]string(nil), service.Tags...)
			restored.EntryToken = previous.EntryToken
			if restored.EntryToken == "" {
				restored.EntryToken = service.EntryToken
			}
			restored.Revision = previous.Revision
			restored.CreatedAt = service.CreatedAt
			restored.UpdatedAt = now
			restored.State = service.State
			restored.State.SecondaryEntryID = previous.SecondaryEntryID
			restored.State.Cutover = nil
			restored.State.Probes = nil
			restored.State.LastError = "entry node " + agentID + " was deleted; the entry cutover was cancelled"
			updated = append(updated, restored)
		case entryOnAgent:
			deleted = append(deleted, service)
		case previousOnAgent:
			next := service
			state := service.State
			state.Cutover = nil
			next.State = state
			next.UpdatedAt = now
			updated = append(updated, next)
		}
	}
	return updated, deleted
}

// ErrServiceChanged rejects a write based on a service row that changed or
// was deleted after the writer read it.
var ErrServiceChanged = errors.New("service changed concurrently")

// ServiceVersionMatches reports whether current is the row version expected
// was read from. A generation protects same-ID recreation and a monotonic
// sequence protects multiple metadata edits in the same clock tick.
func ServiceVersionMatches(current, expected Service) bool {
	return current.ConfigVersion == expected.ConfigVersion && current.Revision == expected.Revision && current.UpdatedAt == expected.UpdatedAt
}

// CheckServiceCurrent verifies inside the store's transaction (or a fresh
// read) that the service row still is the version expected was read from.
// A deleted row is never written back.
func (s *GormStore) CheckServiceCurrent(ctx context.Context, expected Service) (Service, error) {
	var row ServiceRow
	err := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", expected.ID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Service{}, fmt.Errorf("%w: service %d was deleted", ErrServiceChanged, expected.ID)
	}
	if err != nil {
		return Service{}, err
	}
	current, err := DecodeServiceRow(row)
	if err != nil {
		return Service{}, err
	}
	if !ServiceVersionMatches(current, expected) {
		return Service{}, fmt.Errorf("%w: service %d was modified by another write; reload and retry", ErrServiceChanged, expected.ID)
	}
	return current, nil
}

// SaveServiceIfCurrent saves service only while the stored row still is the
// version expected was read from (optimistic concurrency for writes that do
// not go through a revision mutation).
func (s *GormStore) SaveServiceIfCurrent(ctx context.Context, service Service, expected Service) error {
	return s.SecurityTransaction(ctx, func(tx *GormStore) error {
		if _, err := tx.CheckServiceCurrent(ctx, expected); err != nil {
			return err
		}
		return tx.SaveServices(ctx, []Service{service})
	})
}
