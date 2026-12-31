package service

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	DefaultListPageSize = 20
	MaxListPageSize     = 100
)

// ListQuery is the shared list filter/pagination contract for resource list APIs.
// Empty AgentID means all agents; non-empty filters to that agent.
// Enabled nil means no enabled filter; non-nil filters to that value.
// Empty Status means no status filter; non-empty matches status case-insensitively.
// Tags filters resources containing any of the given tags (exact element match, OR
// within the dimension, AND with the other dimensions).
// CertificateID filters http rules by certificate domain approximation and relay
// listeners by their explicit certificate_id. EgressProfileID filters rules by egress
// profile. RelayListenerID filters rules whose relay_layers contain the listener id.
// Sync filters by approximate apply state ("applied"/"pending"); unrecognized values
// are normalized away (no filter). Referenced nil means no referenced filter;
// non-nil filters certificates by whether any rule/listener references them.
type ListQuery struct {
	AgentID  string
	Page     int
	PageSize int
	Q        string
	Enabled  *bool
	Status   string

	Tags            []string
	CertificateID   *int
	EgressProfileID *int
	RelayListenerID *int
	Sync            string
	Referenced      *bool
	// CertificateReferenceVisible scopes the "referenced" list filter.
	// Mutations always check dependencies against the full store.
	CertificateReferenceVisible func(kind, agentID string, id int) (bool, error) `json:"-"`

	// Sort orders the filtered items before paging: a field name, or
	// -field for descending order. Each list documents its fields; an
	// unknown field keeps the default order.
	Sort string
	// Ownership filters relay listeners: ListOwnershipManual or
	// ListOwnershipServiceManaged ("managed" is accepted); anything else is
	// normalized away (no filter).
	Ownership string
	// Search and sort by the name visible to the caller, including when
	// the listener's generated name would identify an inaccessible owner.
	RelayListenerName func(RelayListener) string `json:"-"`
	// ExcludeIDs drops the listed resource IDs before counting and paging.
	ExcludeIDs []int
	// ExpiringWithinDays keeps certificates that are expired or expire
	// within that many whole days (nil: no filter).
	ExpiringWithinDays *int
}

const (
	// ListOwnershipManual selects relay listeners created by hand.
	ListOwnershipManual = "manual"
	// ListOwnershipServiceManaged selects relay listeners a service owns.
	ListOwnershipServiceManaged = "service_managed"
)

const (
	// ListSyncApplied marks resources whose revision is covered by the owning
	// agent's last_apply_revision (approximate, agent-level semantics).
	ListSyncApplied = "applied"
	// ListSyncPending marks resources whose revision is ahead of the owning
	// agent's last_apply_revision, or whose agent never reported one.
	ListSyncPending = "pending"
)

// PageMeta is returned with every paginated list response.
type PageMeta struct {
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// NormalizeListQuery clamps page/page_size and trims filter fields.
// Invalid or missing page defaults to 1; page_size defaults to 20 and is capped at 100.
func NormalizeListQuery(query ListQuery) ListQuery {
	query.AgentID = strings.TrimSpace(query.AgentID)
	query.Q = strings.TrimSpace(query.Q)
	query.Status = strings.TrimSpace(query.Status)
	tags := make([]string, 0, len(query.Tags))
	for _, tag := range query.Tags {
		if trimmed := strings.TrimSpace(tag); trimmed != "" {
			tags = append(tags, trimmed)
		}
	}
	query.Tags = tags
	// Only the two documented sync values are meaningful; anything else is
	// silently ignored (no filter) per the list-filter contract.
	switch strings.ToLower(strings.TrimSpace(query.Sync)) {
	case ListSyncApplied:
		query.Sync = ListSyncApplied
	case ListSyncPending:
		query.Sync = ListSyncPending
	default:
		query.Sync = ""
	}
	switch strings.ToLower(strings.TrimSpace(query.Ownership)) {
	case ListOwnershipManual:
		query.Ownership = ListOwnershipManual
	case ListOwnershipServiceManaged, "managed":
		query.Ownership = ListOwnershipServiceManaged
	default:
		query.Ownership = ""
	}
	query.Sort = strings.TrimSpace(query.Sort)
	if query.ExpiringWithinDays != nil && *query.ExpiringWithinDays < 0 {
		query.ExpiringWithinDays = nil
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 {
		query.PageSize = DefaultListPageSize
	}
	if query.PageSize > MaxListPageSize {
		query.PageSize = MaxListPageSize
	}
	return query
}

// ApplyPage slices items for the given normalized page and returns the page slice plus meta.
// total is the pre-pagination filtered count.
func ApplyPage[T any](items []T, query ListQuery) ([]T, PageMeta) {
	query = NormalizeListQuery(query)
	total := len(items)
	meta := PageMeta{
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}
	if total == 0 {
		return []T{}, meta
	}
	// Prove the page is in range before multiplying. A hostile MaxInt page
	// would otherwise overflow start to a negative value and panic while slicing.
	pageIndex := query.Page - 1
	if pageIndex > (total-1)/query.PageSize {
		return []T{}, meta
	}
	start := pageIndex * query.PageSize
	count := query.PageSize
	if remaining := total - start; count > remaining {
		count = remaining
	}
	end := start + count
	page := make([]T, end-start)
	copy(page, items[start:end])
	return page, meta
}

// exactIDQuery recognizes the "#id=N" search the panel uses to jump to one
// resource: it matches that ID only, so total and paging stay exact.
func exactIDQuery(q string) (int, bool) {
	q = strings.TrimSpace(q)
	if len(q) < 4 || !strings.EqualFold(q[:4], "#id=") {
		return 0, false
	}
	id, err := strconv.Atoi(strings.TrimSpace(q[4:]))
	if err != nil {
		// A malformed exact-ID query matches nothing rather than every row.
		return -1, true
	}
	return id, true
}

// matchesListSearch applies q to one resource: "#id=N" compares the ID,
// anything else is a case-insensitive substring search over parts.
func matchesListSearch(q string, id int, parts ...string) bool {
	if exactID, ok := exactIDQuery(q); ok {
		return exactID == id
	}
	return matchesListQuery(q, parts...)
}

// matchesExcludedIDs reports whether id is not excluded.
func matchesExcludedIDs(excluded []int, id int) bool {
	for _, value := range excluded {
		if value == id {
			return false
		}
	}
	return true
}

// sortListItems orders items in place by the sort parameter ("field" or
// "-field"); ties keep ascending ID order. Unknown fields leave the order
// unchanged and report false.
func sortListItems[T any](items []T, order string, fields map[string]func(T) any, id func(T) int) bool {
	order = strings.TrimSpace(order)
	desc := strings.HasPrefix(order, "-")
	field := fields[strings.ToLower(strings.TrimPrefix(order, "-"))]
	if field == nil {
		return false
	}
	keys := make([]any, len(items))
	for index := range items {
		keys[index] = field(items[index])
	}
	indexes := make([]int, len(items))
	for index := range indexes {
		indexes[index] = index
	}
	sort.SliceStable(indexes, func(i, j int) bool {
		left, right := indexes[i], indexes[j]
		compared := compareListSortValues(keys[left], keys[right])
		if desc {
			compared = -compared
		}
		if compared != 0 {
			return compared < 0
		}
		return id(items[left]) < id(items[right])
	})
	sorted := make([]T, len(items))
	for position, index := range indexes {
		sorted[position] = items[index]
	}
	copy(items, sorted)
	return true
}

func compareListSortValues(left, right any) int {
	switch l := left.(type) {
	case int:
		r, _ := right.(int)
		return compareOrdered(l, r)
	case int64:
		r, _ := right.(int64)
		return compareOrdered(l, r)
	case bool:
		r, _ := right.(bool)
		return compareOrdered(boolRank(l), boolRank(r))
	case string:
		r, _ := right.(string)
		if compared := strings.Compare(strings.ToLower(l), strings.ToLower(r)); compared != 0 {
			return compared
		}
		return strings.Compare(l, r)
	default:
		return 0
	}
}

func compareOrdered[V int | int64](left, right V) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}

func boolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}

// applyOptionsPage slices one page of a picker list. Unlike ApplyPage it
// keeps the caller's page size (pickers allow larger pages than lists).
func applyOptionsPage[T any](items []T, page, pageSize int) []T {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || len(items) == 0 {
		return []T{}
	}
	pageIndex := page - 1
	if pageIndex > (len(items)-1)/pageSize {
		return []T{}
	}
	start := pageIndex * pageSize
	end := min(start+pageSize, len(items))
	return append([]T(nil), items[start:end]...)
}

func matchesListQuery(q string, parts ...string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return true
	}
	needle := strings.ToLower(q)
	for _, part := range parts {
		if strings.Contains(strings.ToLower(part), needle) {
			return true
		}
	}
	return false
}

// matchesEnabledFilter returns true when Enabled is nil, or when value equals *Enabled.
func matchesEnabledFilter(enabled *bool, value bool) bool {
	if enabled == nil {
		return true
	}
	return value == *enabled
}

// matchesStatusFilter returns true when status filter is empty, or when value matches case-insensitively.
func matchesStatusFilter(status string, value string) bool {
	status = strings.TrimSpace(status)
	if status == "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(value), status)
}

// matchesTagsFilter returns true when no tags are requested, or when values contains
// any requested tag. Tag matching is exact element equality (not substring) and the
// requested tags combine with OR semantics.
func matchesTagsFilter(requested []string, values []string) bool {
	if len(requested) == 0 {
		return true
	}
	for _, want := range requested {
		for _, value := range values {
			if value == want {
				return true
			}
		}
	}
	return false
}

// matchesOptionalIntFilter returns true when filter is nil, or when value is non-nil
// and equals *filter.
func matchesOptionalIntFilter(filter *int, value *int) bool {
	if filter == nil {
		return true
	}
	return value != nil && *value == *filter
}

// matchesSyncFilter returns true when sync is not a recognized value (no filter).
// A resource counts as applied only when its owning agent is known, has reported a
// last_apply_revision, and that revision covers the resource revision; everything
// else (unknown agent, agent never reported, revision ahead) counts as pending.
func matchesSyncFilter(sync string, revision int, lastApplyRevision int, agentKnown bool) bool {
	applied := agentKnown && lastApplyRevision > 0 && revision <= lastApplyRevision
	switch strings.ToLower(strings.TrimSpace(sync)) {
	case ListSyncApplied:
		return applied
	case ListSyncPending:
		return !applied
	default:
		return true
	}
}

// agentRevisionStore is the store surface needed to resolve per-agent apply revisions.
type agentRevisionStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
	LoadLocalAgentState(context.Context) (storage.LocalAgentStateRow, error)
}

// agentLastApplyRevisionMap collects each agent's last applied revision from agent
// rows, overlaying the embedded local agent state when the local agent is enabled.
func agentLastApplyRevisionMap(ctx context.Context, cfg config.Config, store agentRevisionStore) (map[string]int, error) {
	revisions := map[string]int{}
	rows, err := store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if id := strings.TrimSpace(row.ID); id != "" {
			revisions[id] = row.LastApplyRevision
		}
	}
	if cfg.EnableLocalAgent && strings.TrimSpace(cfg.LocalAgentID) != "" {
		state, err := store.LoadLocalAgentState(ctx)
		if err != nil {
			return nil, err
		}
		revisions[cfg.LocalAgentID] = state.LastApplyRevision
	}
	return revisions, nil
}

// managedCertificateLister is the store surface needed to resolve certificate domains.
type managedCertificateLister interface {
	ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error)
}

// certificateDomainByID resolves a certificate id to its normalized domain for the
// http-rule certificate domain-approximation filter. found is false when no
// certificate with the id exists (in which case no rule can match the filter).
func certificateDomainByID(ctx context.Context, store managedCertificateLister, id int) (domain string, found bool, err error) {
	rows, err := store.ListManagedCertificates(ctx)
	if err != nil {
		return "", false, err
	}
	for _, row := range rows {
		if row.ID == id {
			return strings.ToLower(normalizeCertificateHost(row.Domain)), true, nil
		}
	}
	return "", false, nil
}

// certificateReferenceStore is the store surface needed to compute certificate
// referenced state (http rule hostnames + relay listener certificate references).
type certificateReferenceStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
	ListHTTPRules(context.Context, string) ([]storage.HTTPRuleRow, error)
	ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error)
}

type certificateReferences struct {
	legacyHosts     map[string]bool
	listenerCertIDs map[int]bool
}

// Use one service inventory for filtering and displayed usage, including
// wildcard hosts and the previous entry of a cutover. Explicit listener
// references also count for the filter, but are not web services.
func certificateReferenceSets(ctx context.Context, cfg config.Config, store certificateReferenceStore, query ListQuery, index *certificateHostIndex, agents []storage.AgentRow) (certificateReferences, error) {
	refs := certificateReferences{listenerCertIDs: map[int]bool{}}
	visible := query.CertificateReferenceVisible
	if visible == nil {
		visible = func(string, string, int) (bool, error) { return true, nil }
	}
	services, ok, err := listServicesIfSupported(ctx, store)
	if err != nil {
		return refs, err
	}
	var listeners []storage.RelayListenerRow
	if query.Referenced != nil || ok && index.needsRelayTargets {
		listeners, err = store.ListRelayListeners(ctx, "")
		if err != nil {
			return refs, err
		}
	}
	if ok {
		index.addRelayTargets(services, listeners)
		var localID string
		if cfg.EnableLocalAgent {
			localID = cfg.LocalAgentID
		}
		for i, usage := range index.serviceReferences(services, certificateAgentRevisions(ctx, store, localID, agents)) {
			allowed := usage[:0]
			for _, ref := range usage {
				if ok, err := visible("http_rule", strings.TrimSpace(ref.EntryAgentID), ref.ID); err != nil {
					return refs, err
				} else if ok {
					allowed = append(allowed, ref)
				}
			}
			index.certs[i].UsedByServices = allowed
		}
	}
	if query.Referenced == nil {
		return refs, nil
	}
	if !ok {
		// Older stores expose only HTTP rules. Retain their domain lookup.
		refs.legacyHosts = map[string]bool{}
		agentIDs, err := allKnownAgentIDs(ctx, cfg, store)
		if err != nil {
			return refs, err
		}
		for _, agentID := range agentIDs {
			rows, err := store.ListHTTPRules(ctx, agentID)
			if err != nil {
				return refs, err
			}
			for _, row := range rows {
				if ok, err := visible("http_rule", agentID, row.ID); err != nil {
					return refs, err
				} else if !ok {
					continue
				}
				if _, host, ok := parseRuleFrontendTarget(row.FrontendURL); ok {
					refs.legacyHosts[host] = true
				}
			}
		}
	}
	for _, row := range listeners {
		if ok, err := visible("relay_listener", row.AgentID, row.ID); err != nil {
			return refs, err
		} else if !ok {
			continue
		}
		if row.CertificateID != nil {
			refs.listenerCertIDs[*row.CertificateID] = true
		}
		for _, id := range parseIntArray(row.TrustedCACertificateIDs) {
			refs.listenerCertIDs[id] = true
		}
	}
	return refs, nil
}

func (refs certificateReferences) referenced(cert ManagedCertificate) bool {
	return len(cert.UsedByServices) > 0 || refs.listenerCertIDs[cert.ID] || refs.legacyHosts[strings.ToLower(normalizeCertificateHost(cert.Domain))]
}

func agentDisplayNameMap(ctx context.Context, cfg config.Config, store agentLister) (map[string]string, error) {
	rows, err := store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	return agentDisplayNames(cfg, rows), nil
}

func agentDisplayNames(cfg config.Config, rows []storage.AgentRow) map[string]string {
	names := map[string]string{}
	if cfg.EnableLocalAgent && strings.TrimSpace(cfg.LocalAgentID) != "" {
		name := strings.TrimSpace(cfg.LocalAgentName)
		if name == "" {
			name = cfg.LocalAgentID
		}
		names[cfg.LocalAgentID] = name
	}
	for _, row := range rows {
		id := strings.TrimSpace(row.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(row.Name)
		if name == "" {
			name = id
		}
		names[id] = name
	}
	return names
}

func resolveAgentDisplayName(names map[string]string, agentID string) string {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return ""
	}
	if name := strings.TrimSpace(names[agentID]); name != "" {
		return name
	}
	return agentID
}

func ensureKnownAgentID(ctx context.Context, cfg config.Config, store agentLister, agentID string) (string, error) {
	resolvedID := strings.TrimSpace(agentID)
	if resolvedID == "" {
		return "", nil
	}
	if cfg.EnableLocalAgent && resolvedID == cfg.LocalAgentID {
		return resolvedID, nil
	}
	known, err := agentIDKnown(ctx, store, resolvedID)
	if err != nil {
		return "", err
	}
	if !known {
		return "", ErrAgentNotFound
	}
	return resolvedID, nil
}

// agentIDKnown reports whether an agent row with the ID exists. It uses the
// store's single-row lookup when available instead of loading every agent.
func agentIDKnown(ctx context.Context, store agentLister, agentID string) (bool, error) {
	if getter, ok := store.(agentRowGetter); ok {
		_, found, err := getter.GetAgent(ctx, agentID)
		return found, err
	}
	rows, err := store.ListAgents(ctx)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if row.ID == agentID {
			return true, nil
		}
	}
	return false, nil
}

// compile-time guard that storage.AgentRow stays available to this helper package surface.
var _ = storage.AgentRow{}
