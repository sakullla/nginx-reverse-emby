package service

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Cross-module references to services (R15). Listeners, certificates, agents
// and alert events name the services that use them instead of rule IDs.

// ServiceReference identifies a service for display and linking. The ID is
// the service ID (equal to the rule ID it was migrated from).
type ServiceReference struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	EntryAgentID string `json:"entry_agent_id"`
}

// ServiceReferenceError rejects an operation on a resource that services
// still use. It is an invalid-argument error that lists the services.
// HiddenCount counts referencing services left out of Services because the
// caller may not see them (see Restrict).
type ServiceReferenceError struct {
	Message     string
	Services    []ServiceReference
	HiddenCount int
	// format renders Message from the rendered service list; nil keeps
	// Message unchanged on Restrict.
	format func(list string) string
}

func (e *ServiceReferenceError) Error() string {
	return ErrInvalidArgument.Error() + ": " + e.Message
}

func (e *ServiceReferenceError) Unwrap() error { return ErrInvalidArgument }

// newServiceReferenceError builds the error with format rendering the message
// around the service list ("services a (#1), b (#2)").
func newServiceReferenceError(refs []ServiceReference, format func(list string) string) *ServiceReferenceError {
	return &ServiceReferenceError{Message: format("services " + serviceReferenceList(refs)), Services: refs, format: format}
}

// Restrict returns a copy that names only the services visible reports as
// visible; the others are only counted, so a restricted caller does not learn
// the ID, name or agent of services outside its scope.
func (e *ServiceReferenceError) Restrict(visible func(ServiceReference) (bool, error)) (*ServiceReferenceError, error) {
	kept := make([]ServiceReference, 0, len(e.Services))
	hidden := e.HiddenCount
	for _, ref := range e.Services {
		ok, err := visible(ref)
		if err != nil {
			return nil, err
		}
		if ok {
			kept = append(kept, ref)
		} else {
			hidden++
		}
	}
	restricted := &ServiceReferenceError{Message: e.Message, Services: kept, HiddenCount: hidden, format: e.format}
	if hidden == e.HiddenCount {
		return restricted, nil
	}
	if e.format == nil {
		// Without a template the message cannot be re-rendered safely.
		restricted.Message = "resource is used by " + hiddenServicesText(hidden, false)
		if len(kept) > 0 {
			restricted.Message = "resource is used by services " + serviceReferenceList(kept) + " " + hiddenServicesText(hidden, true)
		}
		return restricted, nil
	}
	list := hiddenServicesText(hidden, false)
	if len(kept) > 0 {
		list = "services " + serviceReferenceList(kept) + " " + hiddenServicesText(hidden, true)
	}
	restricted.Message = e.format(list)
	return restricted, nil
}

// hiddenServicesText renders the count of services the caller may not see.
func hiddenServicesText(count int, more bool) string {
	noun := "services"
	if count == 1 {
		noun = "service"
	}
	if more {
		return fmt.Sprintf("and %d other %s not visible to you", count, noun)
	}
	return fmt.Sprintf("%d %s not visible to you", count, noun)
}

// serviceReferenceLister reads the services table.
type serviceReferenceLister interface {
	ListServices(context.Context) ([]storage.Service, error)
}

var _ serviceReferenceLister = (*storage.GormStore)(nil)

func serviceReferenceOf(service storage.Service) ServiceReference {
	return ServiceReference{ID: service.ID, Name: strings.TrimSpace(service.Name), Kind: service.Kind, EntryAgentID: strings.TrimSpace(service.EntryAgentID)}
}

// serviceReferenceLabel renders "name (#id)" or "#id".
func serviceReferenceLabel(ref ServiceReference) string {
	if ref.Name != "" {
		return fmt.Sprintf("%s (#%d)", ref.Name, ref.ID)
	}
	return fmt.Sprintf("#%d", ref.ID)
}

// serviceReferenceList renders the labels of refs, comma separated.
func serviceReferenceList(refs []ServiceReference) string {
	labels := make([]string, 0, len(refs))
	for _, ref := range refs {
		labels = append(labels, serviceReferenceLabel(ref))
	}
	return strings.Join(labels, ", ")
}

func sortServiceReferences(refs []ServiceReference) []ServiceReference {
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
	return refs
}

// serviceRuntimeConfigs lists the configurations a service runs: its own and,
// during a cutover, the previous entry's. A deleting service runs none.
func serviceRuntimeConfigs(service storage.Service) []storage.Service {
	if serviceIsDeleting(service) {
		return nil
	}
	configs := []storage.Service{service}
	if service.State.Cutover != nil && service.State.Cutover.Previous != nil {
		previous := service.State.Cutover.Previous.Config
		if strings.TrimSpace(previous.Kind) == "" {
			previous.Kind = service.Kind
		}
		configs = append(configs, previous)
	}
	return configs
}

// servicesReferencingListener lists the services whose relay path uses the
// listener. Services entered only on excludeAgentID are skipped (they go
// with that agent).
func servicesReferencingListener(services []storage.Service, listenerID int, excludeAgentID string) []ServiceReference {
	refs := []ServiceReference{}
	for _, service := range services {
		for _, config := range serviceRuntimeConfigs(service) {
			if excludeAgentID != "" && strings.TrimSpace(config.EntryAgentID) == excludeAgentID {
				continue
			}
			if serviceLayersReference(storage.ServiceRelayLayers(config), listenerID) {
				refs = append(refs, serviceReferenceOf(service))
				break
			}
		}
	}
	return sortServiceReferences(refs)
}

func serviceLayersReference(layers [][]int, listenerID int) bool {
	for _, layer := range layers {
		for _, id := range layer {
			if id == listenerID {
				return true
			}
		}
	}
	return false
}

// servicesOnAgent lists the services an agent runs or serves: an entry on
// the agent (current or cutover previous) or the agent as service node.
func servicesOnAgent(services []storage.Service, agentID string) []ServiceReference {
	agentID = strings.TrimSpace(agentID)
	refs := []ServiceReference{}
	if agentID == "" {
		return refs
	}
	for _, service := range services {
		if serviceIsDeleting(service) {
			continue
		}
		matched := strings.TrimSpace(service.ServiceAgentID) == agentID
		for _, entryAgentID := range storage.ServiceEntryAgentIDs(service) {
			if entryAgentID == agentID {
				matched = true
			}
		}
		if matched {
			refs = append(refs, serviceReferenceOf(service))
		}
	}
	return sortServiceReferences(refs)
}

// servicesUsingCertificate lists the web services whose HTTPS entry host is
// covered by the certificate (domain match, as the runtime selects
// certificates by host).
func servicesUsingCertificate(services []storage.Service, cert ManagedCertificate) []ServiceReference {
	refs := []ServiceReference{}
	if !cert.Enabled || !strings.EqualFold(defaultString(cert.Usage, "https"), "https") && cert.Usage != "mixed" {
		return refs
	}
	scope := defaultString(cert.Scope, "domain")
	for _, service := range services {
		for _, config := range serviceRuntimeConfigs(service) {
			if config.Kind != storage.ServiceKindWeb || !certificateTargetsEntry(cert, config.EntryAgentID) {
				continue
			}
			host, ok := serviceHTTPSHost(config.Entry.FrontendURL)
			if !ok {
				continue
			}
			if (scope == "ip") != isIPAddress(host) {
				continue
			}
			if doesManagedCertificateMatchHost(ManagedCertificate{Domain: cert.Domain, Scope: scope}, host) {
				refs = append(refs, serviceReferenceOf(service))
				break
			}
		}
	}
	return sortServiceReferences(refs)
}

// An unassigned certificate keeps the legacy domain match. When explicit
// targets are available, identical domains on other nodes are distinct.
func certificateTargetsEntry(cert ManagedCertificate, agentID string) bool {
	return len(cert.TargetAgentIDs) == 0 || containsString(cert.TargetAgentIDs, strings.TrimSpace(agentID))
}

func serviceHTTPSHost(frontendURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(frontendURL))
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, "https") {
		return "", false
	}
	host := strings.ToLower(normalizeCertificateHost(parsed.Hostname()))
	return host, host != ""
}

// listServicesIfSupported reads services when the store has them; ok is
// false for stores without a services table (unit test fakes).
func listServicesIfSupported(ctx context.Context, store any) ([]storage.Service, bool, error) {
	lister, ok := store.(serviceReferenceLister)
	if !ok {
		return nil, false, nil
	}
	services, err := lister.ListServices(ctx)
	return services, true, err
}

// ruleEntryReferencingListener is the fallback for stores without services:
// it scans the runtime entries of the given agents.
func ruleEntriesReferencingListener(ctx context.Context, store interface {
	ListHTTPRules(context.Context, string) ([]storage.HTTPRuleRow, error)
	ListL4Rules(context.Context, string) ([]storage.L4RuleRow, error)
}, agentIDs []string, listenerID int, excludeAgentID string) ([]ServiceReference, error) {
	refs := []ServiceReference{}
	for _, agentID := range agentIDs {
		if excludeAgentID != "" && agentID == excludeAgentID {
			continue
		}
		httpRules, err := store.ListHTTPRules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		for _, row := range httpRules {
			if relayLayersReferenceListener(row.RelayLayersJSON, listenerID) {
				refs = append(refs, ServiceReference{ID: row.ID, Kind: storage.ServiceKindWeb, EntryAgentID: agentID})
			}
		}
		l4Rules, err := store.ListL4Rules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		for _, row := range l4Rules {
			if relayLayersReferenceListener(row.RelayLayersJSON, listenerID) {
				refs = append(refs, ServiceReference{ID: row.ID, Kind: storage.ServiceKindPort, EntryAgentID: agentID, Name: strings.TrimSpace(row.Name)})
			}
		}
	}
	return sortServiceReferences(refs), nil
}

// serviceCertificateHostIndex maps the HTTPS entry hosts of web services
// (current and cutover-previous configurations) to the services using
// them, so certificate usage is found by host lookups instead of matching
// every certificate against every service.
type serviceCertificateHostIndex struct {
	byHost   map[string][]int
	byParent map[string][]int
	refs     []ServiceReference
	hosts    []string
	agents   []string
}

func newServiceCertificateHostIndex(services []storage.Service) *serviceCertificateHostIndex {
	index := &serviceCertificateHostIndex{byHost: map[string][]int{}, byParent: map[string][]int{}}
	for _, service := range services {
		for _, config := range serviceRuntimeConfigs(service) {
			if config.Kind != storage.ServiceKindWeb {
				continue
			}
			host, ok := serviceHTTPSHost(config.Entry.FrontendURL)
			if !ok {
				continue
			}
			position := len(index.refs)
			index.refs = append(index.refs, serviceReferenceOf(service))
			index.hosts = append(index.hosts, host)
			index.agents = append(index.agents, config.EntryAgentID)
			index.byHost[host] = append(index.byHost[host], position)
			if dot := strings.IndexByte(host, '.'); dot >= 0 {
				parent := host[dot+1:]
				index.byParent[parent] = append(index.byParent[parent], position)
			}
		}
	}
	return index
}

// usage returns the services whose HTTPS entry host the certificate covers,
// with the result of servicesUsingCertificate.
func (index *serviceCertificateHostIndex) usage(cert ManagedCertificate) []ServiceReference {
	refs := []ServiceReference{}
	if !cert.Enabled || !strings.EqualFold(defaultString(cert.Usage, "https"), "https") && cert.Usage != "mixed" {
		return refs
	}
	scope := defaultString(cert.Scope, "domain")
	domain := strings.ToLower(normalizeCertificateHost(cert.Domain))
	candidates := append([]int(nil), index.byHost[domain]...)
	if scope != "ip" && isWildcardCertificateDomain(domain) {
		candidates = append(candidates, index.byParent[strings.TrimPrefix(domain, "*.")]...)
	}
	seen := map[int]struct{}{}
	probe := ManagedCertificate{Domain: cert.Domain, Scope: scope}
	for _, position := range candidates {
		ref := index.refs[position]
		if _, dup := seen[ref.ID]; dup || !certificateTargetsEntry(cert, index.agents[position]) {
			continue
		}
		host := index.hosts[position]
		if (scope == "ip") != isIPAddress(host) {
			continue
		}
		if doesManagedCertificateMatchHost(probe, host) {
			seen[ref.ID] = struct{}{}
			refs = append(refs, ref)
		}
	}
	return sortServiceReferences(refs)
}

// servicesUsingCertificates is the batch form of servicesUsingCertificate:
// result[i] lists the services using certs[i]. It indexes the services once
// (O(S + C) lookups instead of O(C×S) matches).
func servicesUsingCertificates(services []storage.Service, certs []ManagedCertificate) [][]ServiceReference {
	index := newServiceCertificateHostIndex(services)
	result := make([][]ServiceReference, len(certs))
	for position, cert := range certs {
		result[position] = index.usage(cert)
	}
	return result
}
