package service

import (
	"context"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// DefaultReadSnapshotTTL is how long a cached service or agent snapshot is
// reused when nothing invalidated it. Heartbeat-driven changes (online
// state, applied revision of remote agents) become visible within it.
const DefaultReadSnapshotTTL = 2 * time.Second

// Facet names accepted by ServiceListQuery.Facets.
const ServiceFacetTags = "tags"

// serviceSnapshot is one read-only, already presented (redacted) view of
// every service plus the indexes the list filters use. It is shared by
// concurrent readers and never mutated after it was built.
type serviceSnapshot struct {
	generation  uint64
	fingerprint string
	builtAt     time.Time

	views        []ServiceView
	byID         map[int]int
	byEntryAgent map[string][]int
	byAnyAgent   map[string][]int
	byListener   map[int][]int
	byProfile    map[int][]int
	byTag        map[string][]int
	byKind       map[string][]int
	// search is the lowercase search text of each view; values are joined
	// with NUL so a query never matches across two values.
	search    []string
	attention []bool
	// pending is set when a service is deleting or in a cutover: the
	// reconciler only loads fresh facts when there is something to advance.
	pending bool
}

// readSnapshotCache holds the current snapshot of one read model and
// coalesces concurrent rebuilds.
type readSnapshotCache[T any] struct {
	mu      sync.Mutex
	current *T
	group   singleflight.Group
}

func (c *readSnapshotCache[T]) load() *T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current
}

func (c *readSnapshotCache[T]) store(next *T, newer func(current, next *T) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil || newer(c.current, next) {
		c.current = next
	}
}

func (c *readSnapshotCache[T]) reset() {
	c.mu.Lock()
	c.current = nil
	c.mu.Unlock()
}

// snapshotKey identifies one build: readers that observe the same
// generation and fingerprint share a build; a reader after an invalidation
// never joins a build that started before it.
func snapshotKey(generation uint64, fingerprint string) string {
	return strconv.FormatUint(generation, 10) + "|" + fingerprint
}

// snapshotFresh reports whether a snapshot built at builtAt for
// (generation, fingerprint) can still be served.
func snapshotFresh(builtAt time.Time, generation uint64, fingerprint string, now time.Time, ttl time.Duration, wantGeneration uint64, wantFingerprint string) bool {
	if generation != wantGeneration || fingerprint != wantFingerprint {
		return false
	}
	age := now.Sub(builtAt)
	return age >= 0 && age < ttl
}

func (s *ServiceService) invalidate() {
	s.bus.Invalidate()
}

// snapshot returns the current service snapshot, rebuilding it under
// singleflight when it is outdated. Stores that cannot report a fingerprint
// (unit test fakes) are rebuilt on every read so direct fake mutations stay
// visible; the read path is still side-effect free.
func (s *ServiceService) snapshot(ctx context.Context) (*serviceSnapshot, error) {
	generation := s.bus.Generation()
	fingerprint, cacheable, err := readModelFingerprint(ctx, s.store)
	if err != nil {
		return nil, err
	}
	if cacheable {
		if current := s.snapshots.load(); current != nil &&
			snapshotFresh(current.builtAt, current.generation, current.fingerprint, s.snapshotClock(), s.snapshotTTL, generation, fingerprint) {
			return current, nil
		}
	}
	key := snapshotKey(generation, fingerprint)
	if !cacheable {
		// Without a fingerprint every read may see different data; only
		// readers of the same instant share a build.
		key = "nocache|" + key + "|" + strconv.FormatInt(s.snapshotClock().UnixNano(), 10)
	}
	value, err, _ := s.snapshots.group.Do(key, func() (any, error) {
		if cacheable {
			if current := s.snapshots.load(); current != nil &&
				snapshotFresh(current.builtAt, current.generation, current.fingerprint, s.snapshotClock(), s.snapshotTTL, generation, fingerprint) {
				return current, nil
			}
		}
		// The build is shared: it must not fail because the first caller
		// went away.
		built, err := s.buildSnapshot(context.WithoutCancel(ctx), generation, fingerprint)
		if err != nil {
			return nil, err
		}
		s.snapshotBuilds.Add(1)
		if cacheable {
			s.snapshots.store(built, func(current, next *serviceSnapshot) bool {
				return next.generation >= current.generation
			})
		}
		return built, nil
	})
	if err != nil {
		return nil, err
	}
	return value.(*serviceSnapshot), nil
}

// buildSnapshot loads the facts once and presents every service.
func (s *ServiceService) buildSnapshot(ctx context.Context, generation uint64, fingerprint string) (*serviceSnapshot, error) {
	builtAt := s.snapshotClock()
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return nil, err
	}
	facts.observedAt = s.now().UTC()
	services := append([]storage.Service(nil), facts.services...)
	sort.SliceStable(services, func(i, j int) bool { return services[i].ID < services[j].ID })
	snap := &serviceSnapshot{
		generation: generation, fingerprint: fingerprint, builtAt: builtAt,
		views:        make([]ServiceView, 0, len(services)),
		byID:         make(map[int]int, len(services)),
		byEntryAgent: map[string][]int{},
		byAnyAgent:   map[string][]int{},
		byListener:   map[int][]int{},
		byProfile:    map[int][]int{},
		byTag:        map[string][]int{},
		byKind:       map[string][]int{},
		search:       make([]string, 0, len(services)),
		attention:    make([]bool, 0, len(services)),
	}
	for _, service := range services {
		if serviceIsDeleting(service) || service.State.Cutover != nil {
			snap.pending = true
		}
		view := s.present(service, facts)
		index := len(snap.views)
		snap.views = append(snap.views, view)
		snap.byID[view.ID] = index
		snap.byEntryAgent[view.EntryAgentID] = append(snap.byEntryAgent[view.EntryAgentID], index)
		for _, agentID := range ServiceAgentIDs(view) {
			snap.byAnyAgent[agentID] = append(snap.byAnyAgent[agentID], index)
		}
		for _, id := range serviceListenerIDs(view.Service) {
			snap.byListener[id] = append(snap.byListener[id], index)
		}
		for _, id := range serviceEgressProfileIDs(view.Service) {
			snap.byProfile[id] = append(snap.byProfile[id], index)
		}
		seenTags := map[string]struct{}{}
		for _, tag := range view.Tags {
			if _, dup := seenTags[tag]; dup {
				continue
			}
			seenTags[tag] = struct{}{}
			snap.byTag[tag] = append(snap.byTag[tag], index)
		}
		snap.byKind[view.Kind] = append(snap.byKind[view.Kind], index)
		snap.search = append(snap.search, serviceSearchText(view))
		snap.attention = append(snap.attention, ServiceNeedsAttention(view))
	}
	return snap, nil
}

// ServiceAgentIDs gives the exact scope of via_agent_id, including agents
// involved in a cutover, with overlapping roles counted once.
func ServiceAgentIDs(view ServiceView) []string {
	seen := map[string]struct{}{}
	agents := []string{}
	add := func(agentID string) {
		if agentID == "" {
			return
		}
		if _, ok := seen[agentID]; ok {
			return
		}
		seen[agentID] = struct{}{}
		agents = append(agents, agentID)
	}
	add(view.EntryAgentID)
	add(view.ServiceAgentID)
	for _, node := range view.Nodes {
		add(node.AgentID)
	}
	if cutover := view.State.Cutover; cutover != nil && cutover.Previous != nil {
		add(cutover.Previous.Config.EntryAgentID)
		add(cutover.Previous.Config.ServiceAgentID)
	}
	for _, id := range view.previousRelayAgents {
		add(id)
	}
	return agents
}

func serviceEgressProfileIDs(row storage.Service) []int {
	var ids []int
	if id := row.EgressProfileID; id != nil && *id > 0 {
		ids = append(ids, *id)
	}
	if cutover := row.State.Cutover; cutover != nil && cutover.Previous != nil {
		if id := cutover.Previous.Config.EgressProfileID; id != nil && *id > 0 && !containsInt(ids, *id) {
			ids = append(ids, *id)
		}
	}
	return ids
}

// serviceSearchText is the lowercase text the q filter searches: name, ID,
// frontend URL, entry/service node IDs and display names, protocol, listen
// mode/host/port/range, SNI hosts, tags, and backends (URL, host, port,
// host:port, and plugin provider IDs).
func serviceSearchText(view ServiceView) string {
	values := make([]string, 0, 16)
	add := func(value string) {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			values = append(values, trimmed)
		}
	}
	add(view.Name)
	add(strconv.Itoa(view.ID))
	add(view.Entry.FrontendURL)
	add(view.EntryAgentID)
	add(view.ServiceAgentID)
	for _, node := range view.Nodes {
		add(node.Name)
		add(node.AgentID)
	}
	add(view.Entry.Protocol)
	if strings.EqualFold(view.Entry.Protocol, storage.ServiceProtocolTCPUDP) {
		add("tcp")
		add("udp")
		add("tcp+udp")
	}
	add(view.Path.TransportMode)
	add(view.Entry.ListenMode)
	add(view.Entry.ListenHost)
	if view.Entry.ListenPort > 0 {
		add(strconv.Itoa(view.Entry.ListenPort))
	}
	if view.Entry.ListenPortEnd > 0 {
		add(strconv.Itoa(view.Entry.ListenPortEnd))
		if view.Entry.ListenPort > 0 && view.Entry.ListenPortEnd > view.Entry.ListenPort {
			add(strconv.Itoa(view.Entry.ListenPort) + "-" + strconv.Itoa(view.Entry.ListenPortEnd))
		}
	}
	for _, host := range view.Entry.SNIHosts {
		add(host)
	}
	for _, tag := range view.Tags {
		add(tag)
	}
	for _, backend := range view.Backends {
		add(backend.URL)
		host := strings.TrimSpace(backend.Host)
		add(host)
		if backend.Port > 0 {
			portText := strconv.Itoa(backend.Port)
			add(portText)
			if host != "" {
				add(host + ":" + portText)
			}
		}
		if backend.PluginProvider != nil {
			add(backend.PluginProvider.ProviderID)
			add(backend.PluginProvider.InstanceID)
		}
	}
	return strings.ToLower(strings.Join(values, "\x00"))
}

// matchesSearchTokens reports whether haystack contains every token (AND).
func matchesSearchTokens(haystack string, tokens []string) bool {
	for _, token := range tokens {
		if !strings.Contains(haystack, token) {
			return false
		}
	}
	return true
}

// listPage filters, counts, facets, sorts and pages a snapshot.
//
// Counts (all/web/port/impaired/attention) follow every filter except kind; the tag
// facet follows every filter except tag. Restricted callers pass Visible:
// invisible services are excluded before anything is counted.
func (snap *serviceSnapshot) listPage(query ServiceListQuery) (ServiceListPage, error) {
	kind := strings.TrimSpace(query.Kind)
	if kind == "all" {
		kind = ""
	}
	entryAgent := strings.TrimSpace(query.AgentID)
	viaAgent := strings.TrimSpace(query.ViaAgentID)
	status := strings.TrimSpace(query.Status)
	tag := strings.TrimSpace(query.Tag)
	qTokens := strings.Fields(strings.ToLower(strings.TrimSpace(query.Q)))
	wantTagFacet := false
	for _, facet := range query.Facets {
		if strings.EqualFold(strings.TrimSpace(facet), ServiceFacetTags) {
			wantTagFacet = true
		}
	}

	listenerFilter := query.RelayListenerIDs
	if query.RelayListenerID > 0 {
		listenerFilter = append([]int{query.RelayListenerID}, listenerFilter...)
	}

	var candidates []int
	switch {
	case entryAgent != "":
		candidates = snap.byEntryAgent[entryAgent]
	case viaAgent != "":
		candidates = snap.byAnyAgent[viaAgent]
	case query.EgressProfileID > 0:
		candidates = snap.byProfile[query.EgressProfileID]
	case len(listenerFilter) == 1:
		candidates = snap.byListener[listenerFilter[0]]
	default:
		candidates = make([]int, len(snap.views))
		for index := range candidates {
			candidates[index] = index
		}
	}

	counts := map[string]int{
		"all":                   0,
		storage.ServiceKindWeb:  0,
		storage.ServiceKindPort: 0,
		ServiceStatusImpaired:   0,
		ServiceStatusAttention:  0,
	}
	var tagFacet map[string]int
	if wantTagFacet {
		tagFacet = map[string]int{}
	}
	filtered := make([]int, 0, len(candidates))
	for _, index := range candidates {
		view := &snap.views[index]
		if entryAgent != "" && view.EntryAgentID != entryAgent {
			continue
		}
		if viaAgent != "" && entryAgent != "" && !serviceUsesAgent(*view, viaAgent) {
			continue
		}
		impaired := ServiceStatusIsImpaired(view.Status)
		switch status {
		case "":
		case ServiceStatusAttention:
			if !snap.attention[index] {
				continue
			}
		case ServiceStatusImpaired:
			if !impaired {
				continue
			}
		default:
			if view.Status != status {
				continue
			}
		}
		if query.EgressProfileID > 0 && !containsInt(serviceEgressProfileIDs(view.Service), query.EgressProfileID) {
			continue
		}
		if len(listenerFilter) > 0 && !usesAnyListener(serviceListenerIDs(view.Service), listenerFilter) {
			continue
		}
		if len(qTokens) > 0 && !matchesSearchTokens(snap.search[index], qTokens) {
			continue
		}
		if query.Visible != nil {
			visible, err := query.Visible(*view)
			if err != nil {
				return ServiceListPage{}, err
			}
			if !visible {
				continue
			}
		}
		kindMatches := kind == "" || view.Kind == kind
		if wantTagFacet && kindMatches {
			seen := map[string]struct{}{}
			for _, value := range view.Tags {
				if _, dup := seen[value]; dup {
					continue
				}
				seen[value] = struct{}{}
				tagFacet[value]++
			}
		}
		if tag != "" && !containsString(view.Tags, tag) {
			continue
		}
		counts["all"]++
		counts[view.Kind]++
		if impaired {
			counts[ServiceStatusImpaired]++
		}
		if snap.attention[index] {
			counts[ServiceStatusAttention]++
		}
		if !kindMatches {
			continue
		}
		filtered = append(filtered, index)
	}

	sortServiceIndexes(snap.views, filtered, query.Sort)
	page, pageSize := query.Page, query.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = len(filtered)
		if pageSize == 0 {
			pageSize = 1
		}
	}
	start, end := len(filtered), len(filtered)
	if pageIndex := page - 1; pageIndex <= (len(filtered)-1)/pageSize {
		start = pageIndex * pageSize
		end = start + pageSize
		if end > len(filtered) {
			end = len(filtered)
		}
	}
	items := make([]ServiceView, 0, end-start)
	for _, index := range filtered[start:end] {
		items = append(items, snap.views[index])
	}
	result := ServiceListPage{Items: items, Total: len(filtered), Page: page, PageSize: pageSize, Counts: counts}
	if wantTagFacet {
		result.Facets = map[string]map[string]int{ServiceFacetTags: tagFacet}
	}
	return result, nil
}

// sortServiceIndexes orders snapshot indexes like sortServiceViews orders
// views (id ascending by default; name, updated_at, status; "-" reverses).
func sortServiceIndexes(views []ServiceView, indexes []int, order string) {
	order = strings.TrimSpace(order)
	desc := strings.HasPrefix(order, "-")
	key := strings.TrimPrefix(order, "-")
	less := func(left, right *ServiceView) bool { return left.ID < right.ID }
	switch key {
	case "name":
		less = func(left, right *ServiceView) bool {
			if left.Name == right.Name {
				return left.ID < right.ID
			}
			return strings.ToLower(left.Name) < strings.ToLower(right.Name)
		}
	case "updated_at":
		less = func(left, right *ServiceView) bool {
			if left.UpdatedAt == right.UpdatedAt {
				return left.ID < right.ID
			}
			return left.UpdatedAt < right.UpdatedAt
		}
	case "status":
		less = func(left, right *ServiceView) bool {
			if left.Status == right.Status {
				return left.ID < right.ID
			}
			return left.Status < right.Status
		}
	}
	sort.SliceStable(indexes, func(i, j int) bool {
		left, right := &views[indexes[i]], &views[indexes[j]]
		if desc {
			return less(right, left)
		}
		return less(left, right)
	})
}

// ---- facts indexes ---------------------------------------------------------

// listenerIndex maps listener IDs to their row position, built once per
// facts load.
func (f *serviceFacts) listenerIndex() map[int]int {
	if f.listenerByID != nil && f.listenerIndexed == len(f.listenerRows) {
		return f.listenerByID
	}
	index := make(map[int]int, len(f.listenerRows))
	for position, row := range f.listenerRows {
		if _, exists := index[row.ID]; !exists {
			index[row.ID] = position
		}
	}
	f.listenerByID = index
	f.listenerIndexed = len(f.listenerRows)
	return index
}

// certificateHosts indexes the managed certificates by host, built once per
// facts load.
func (f *serviceFacts) certificateHosts() *certificateHostIndex {
	if f.certHosts == nil {
		f.certHosts = newCertificateHostIndex(f.certificates)
		f.certHosts.addRelayTargets(f.services, f.listenerRows)
	}
	return f.certHosts
}

// certificateHostIndex finds the best managed certificate for a host with
// exact-host and wildcard-parent maps instead of scanning every certificate.
// The result is the one findBestManagedCertificateForHost returns.
type certificateHostIndex struct {
	certs             []ManagedCertificate
	exact             map[string][]int
	wildcard          map[string][]int
	material          map[string]bool
	needsRelayTargets bool
	relayTargets      map[string]map[int]bool
}

func newCertificateHostIndex(rows []storage.ManagedCertificateRow) *certificateHostIndex {
	index := indexManagedCertificates(managedCertificatesFromRows(rows))
	for _, row := range rows {
		if row.ActiveGenerationID != "" {
			index.material[normalizeCertificateHost(row.Domain)] = true
		}
	}
	return index
}

func indexManagedCertificates(certs []ManagedCertificate) *certificateHostIndex {
	index := &certificateHostIndex{
		certs:    certs,
		exact:    map[string][]int{},
		wildcard: map[string][]int{},
		material: map[string]bool{},
	}
	for position, cert := range certs {
		usage := defaultString(cert.Usage, "https")
		if !cert.Enabled || !strings.EqualFold(usage, "https") && !strings.EqualFold(usage, "mixed") {
			continue
		}
		domain := strings.ToLower(normalizeCertificateHost(cert.Domain))
		scope := defaultString(cert.Scope, "domain")
		if scope == "ip" || strings.EqualFold(usage, "mixed") {
			index.needsRelayTargets = true
		}
		exactKey := scope + "|" + domain
		index.exact[exactKey] = append(index.exact[exactKey], position)
		if scope != "ip" && isWildcardCertificateDomain(domain) {
			wildcardKey := scope + "|" + strings.TrimPrefix(domain, "*.")
			index.wildcard[wildcardKey] = append(index.wildcard[wildcardKey], position)
		}
	}
	return index
}

// best returns the highest-priority enabled certificate of scope that covers
// host, with the tie-breaking of findBestManagedCertificateForHost (the
// earlier row wins among equals).
func (index *certificateHostIndex) best(agentID, host, scope string) (ManagedCertificate, bool) {
	position := index.bestPosition(agentID, index.matchingPositions(host, scope))
	if position < 0 {
		return ManagedCertificate{}, false
	}
	return index.certs[position], true
}

func (index *certificateHostIndex) matchingPositions(host, scope string) []int {
	target := strings.ToLower(normalizeCertificateHost(host))
	candidates := append([]int(nil), index.exact[scope+"|"+target]...)
	if scope != "ip" {
		if dot := strings.IndexByte(target, '.'); dot >= 0 {
			candidates = append(candidates, index.wildcard[scope+"|"+target[dot+1:]]...)
		}
	}
	sort.Ints(candidates)
	matches := candidates[:0]
	previous := -1
	for _, position := range candidates {
		if position == previous {
			continue
		}
		previous = position
		if doesManagedCertificateMatchHost(index.certs[position], host) {
			matches = append(matches, position)
		}
	}
	return matches
}

func (index *certificateHostIndex) bestPosition(agentID string, positions []int) int {
	bestIndex := -1
	for _, position := range positions {
		if bestIndex < 0 || compareManagedCertificateMatchPriority(index.certs[position], index.certs[bestIndex], agentID) < 0 {
			bestIndex = position
		}
	}
	return bestIndex
}

// ---- deep copy -------------------------------------------------------------

// deepCopyValue copies src into dst (both of the same type) without sharing
// pointers, slices, maps or interface values. Unexported fields are copied
// by value.
func deepCopyValue(dst, src reflect.Value) {
	switch src.Kind() {
	case reflect.Pointer:
		if src.IsNil() {
			dst.Set(reflect.Zero(src.Type()))
			return
		}
		copied := reflect.New(src.Type().Elem())
		deepCopyValue(copied.Elem(), src.Elem())
		dst.Set(copied)
	case reflect.Struct:
		dst.Set(src)
		for field := 0; field < src.NumField(); field++ {
			if target := dst.Field(field); target.CanSet() {
				deepCopyValue(target, src.Field(field))
			}
		}
	case reflect.Slice:
		if src.IsNil() {
			dst.Set(reflect.Zero(src.Type()))
			return
		}
		copied := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		if src.Type().Elem().Kind() == reflect.Uint8 {
			reflect.Copy(copied, src)
		} else {
			for item := 0; item < src.Len(); item++ {
				deepCopyValue(copied.Index(item), src.Index(item))
			}
		}
		dst.Set(copied)
	case reflect.Map:
		if src.IsNil() {
			dst.Set(reflect.Zero(src.Type()))
			return
		}
		copied := reflect.MakeMapWithSize(src.Type(), src.Len())
		iter := src.MapRange()
		for iter.Next() {
			value := reflect.New(src.Type().Elem()).Elem()
			deepCopyValue(value, iter.Value())
			copied.SetMapIndex(iter.Key(), value)
		}
		dst.Set(copied)
	case reflect.Interface:
		if src.IsNil() {
			dst.Set(reflect.Zero(src.Type()))
			return
		}
		value := reflect.New(src.Elem().Type()).Elem()
		deepCopyValue(value, src.Elem())
		dst.Set(value)
	default:
		dst.Set(src)
	}
}

// usesAnyListener reports whether the service listeners include any of the
// wanted ids.
func usesAnyListener(listeners []int, wanted []int) bool {
	for _, id := range wanted {
		if id > 0 && containsInt(listeners, id) {
			return true
		}
	}
	return false
}
