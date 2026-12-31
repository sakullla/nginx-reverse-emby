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

// A standalone lookup has no competing certificates. Callers that have the
// inventory must use servicesUsingCertificates before applying list filters.
func servicesUsingCertificate(services []storage.Service, cert ManagedCertificate) []ServiceReference {
	return servicesUsingCertificates(services, []ManagedCertificate{cert})[0]
}

func servicesUsingCertificates(services []storage.Service, certs []ManagedCertificate) [][]ServiceReference {
	return indexManagedCertificates(certs).serviceReferences(services, nil)
}

func (index *certificateHostIndex) serviceReferences(services []storage.Service, revisions map[string]int) [][]ServiceReference {
	result := make([][]ServiceReference, len(index.certs))
	for i := range result {
		result[i] = []ServiceReference{}
	}
	for _, svc := range services {
		add := func(i int) {
			if i < 0 {
				return
			}
			// Planning, runtime and cutover can each point to the same ID.
			refs := result[i]
			if len(refs) == 0 || refs[len(refs)-1].ID != svc.ID {
				result[i] = append(refs, serviceReferenceOf(svc))
			}
		}
		for _, entry := range serviceRuntimeConfigs(svc) {
			if entry.Kind != storage.ServiceKindWeb {
				continue
			}
			host, ok := serviceHTTPSHost(entry.Entry.FrontendURL)
			if !ok {
				continue
			}
			choice := index.selectEntry(entry, host, revisions[entry.EntryAgentID])
			add(choice.planned)
			for _, pos := range choice.possible {
				add(pos)
			}
		}
	}
	for _, refs := range result {
		sortServiceReferences(refs)
	}
	return result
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
