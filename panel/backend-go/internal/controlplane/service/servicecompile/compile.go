// Package servicecompile turns services into the runtime entries Agents
// execute. The pure projection core lives in storage (CompileServiceRows) so
// the storage-side migration and snapshot builders can use it; this package
// is the service-layer view: one Entry per runtime entry with the snapshot
// HTTP/L4 spec, its role (primary or previous during a cutover) and the
// listeners a service manages.
package servicecompile

import (
	"sort"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	RolePrimary  = "primary"
	RolePrevious = "previous"
)

// Entry is one runtime entry of a service (ServiceEntry in the v2 Agent
// snapshot): kind http carries HTTP, kind l4 carries L4.
type Entry struct {
	ServiceID int               `json:"service_id"`
	ID        int               `json:"id"`
	Kind      string            `json:"kind"`
	AgentID   string            `json:"agent_id"`
	Role      string            `json:"role"`
	Revision  int64             `json:"revision"`
	Enabled   bool              `json:"enabled"`
	Tags      []string          `json:"tags"`
	HTTP      *storage.HTTPRule `json:"http,omitempty"`
	L4        *storage.L4Rule   `json:"l4,omitempty"`
}

// Rows returns the rule-equivalent runtime rows of all services.
func Rows(services []storage.Service) (storage.ServiceRuntimeRows, error) {
	return storage.CompileServicesRows(services)
}

// Compile returns the runtime entries of one service: the primary entry and,
// during a cutover, the previous entry. A deleting service has none.
func Compile(service storage.Service) ([]Entry, error) {
	rows, err := storage.CompileServiceRows(service)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(rows.HTTPRules)+len(rows.L4Rules))
	for _, row := range rows.HTTPRules {
		enabled := row.Enabled
		row.Enabled = true
		spec := storage.SnapshotHTTPRules([]storage.HTTPRuleRow{row})[0]
		entries = append(entries, Entry{
			ServiceID: service.ID, ID: row.ID, Kind: storage.ServiceEntryKindHTTP, AgentID: row.AgentID,
			Role: role(service, row.AgentID, row.ID), Revision: int64(row.Revision), Enabled: enabled,
			Tags: tags(service.Tags), HTTP: &spec,
		})
	}
	for _, row := range rows.L4Rules {
		enabled := row.Enabled
		row.Enabled = true
		spec := storage.SnapshotL4Rules([]storage.L4RuleRow{row})[0]
		entries = append(entries, Entry{
			ServiceID: service.ID, ID: row.ID, Kind: storage.ServiceEntryKindL4, AgentID: row.AgentID,
			Role: role(service, row.AgentID, row.ID), Revision: int64(row.Revision), Enabled: enabled,
			Tags: tags(service.Tags), L4: &spec,
		})
	}
	sortEntries(entries)
	return entries, nil
}

// CompileAll compiles every service and rejects two entries that would occupy
// the same (agent, id) slot.
func CompileAll(services []storage.Service) ([]Entry, error) {
	if _, err := storage.CompileServicesRows(services); err != nil {
		return nil, err
	}
	entries := []Entry{}
	for _, service := range services {
		compiled, err := Compile(service)
		if err != nil {
			return nil, err
		}
		entries = append(entries, compiled...)
	}
	sortEntries(entries)
	return entries, nil
}

// ForAgent filters entries that run on agentID.
func ForAgent(entries []Entry, agentID string) []Entry {
	agentID = strings.TrimSpace(agentID)
	filtered := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.AgentID == agentID {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// ManagedListeners maps each service-managed relay listener to its service.
func ManagedListeners(services []storage.Service) map[int]int {
	owners := map[int]int{}
	for _, service := range services {
		if id := service.Routing.ManagedListenerID; id > 0 {
			owners[id] = service.ID
		}
	}
	return owners
}

// ReferencedListeners lists the relay listener IDs the runtime entries of a
// service use (all layers, including a previous cutover entry).
func ReferencedListeners(service storage.Service) []int {
	seen := map[int]struct{}{}
	collect := func(layers [][]int) {
		for _, layer := range layers {
			for _, id := range layer {
				seen[id] = struct{}{}
			}
		}
	}
	collect(storage.ServiceRelayLayers(service))
	if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
		collect(storage.ServiceRelayLayers(cutover.Previous.Config))
	}
	ids := make([]int, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func role(service storage.Service, agentID string, id int) string {
	if id == service.ID && agentID == strings.TrimSpace(service.EntryAgentID) {
		return RolePrimary
	}
	return RolePrevious
}

func tags(values []string) []string {
	if values == nil {
		return []string{}
	}
	return append([]string(nil), values...)
}

func sortEntries(entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].AgentID != entries[j].AgentID {
			return entries[i].AgentID < entries[j].AgentID
		}
		return entries[i].ID < entries[j].ID
	})
}
