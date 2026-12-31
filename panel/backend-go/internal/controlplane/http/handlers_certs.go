package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

func (d Dependencies) handleCertificates(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("agentID")

	switch r.Method {
	case http.MethodGet:
		certs, err := d.CertificateService.List(r.Context(), agentID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		certs, err = d.filterCertificates(r.Context(), agentID, certs)
		if err != nil {
			writeAccessError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"certificates": panelCertificates(certs),
		})
	case http.MethodPost:
		var payload service.ManagedCertificateInput
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		cert, err := d.CertificateService.Create(r.Context(), agentID, payload)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeCertificateMutation(w, r, http.StatusCreated, cert)
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleGlobalCertificates(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		query := r.URL.Query()
		if query.Has("page") || query.Has("page_size") || query.Has("q") || query.Has("agent_id") || query.Has("enabled") || query.Has("status") ||
			query.Has("sort") || query.Has("expiring_within_days") || query.Has("tags") || query.Has("referenced") || query.Has("facets") {
			d.handleCertificatesList(w, r)
			return
		}
	}
	r = r.Clone(r.Context())
	r.SetPathValue("agentID", "")
	d.handleCertificates(w, r)
}

// handleCertificatesList serves GET /certificates in paged mode. facets=tags
// adds facets.tags, the tag counts over every filter except tags (as GET
// /services). Restricted actors only see (and count) the certificates they
// may access: one filtered load, one visibility pass, then the page.
func (d Dependencies) handleCertificatesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	query := parseListQuery(r)
	tagFacet := wantsTagFacet(r.URL.Query().Get("facets"))
	var certs []service.ManagedCertificate
	var meta service.PageMeta
	var facets map[string]map[string]int
	var err error
	restricted := d.accessFilteringActive(r.Context())
	if restricted && query.Referenced != nil {
		access, err := d.listAccess(r.Context(), 2, "http_rule", "relay_listener")
		if err != nil {
			writeAccessError(w, err)
			return
		}
		query.CertificateReferenceVisible = func(kind, agentID string, id int) (bool, error) {
			return access.visible(kind, resourceKey(agentID, id))
		}
	}
	if restricted || tagFacet {
		request := listPageRequest[service.ManagedCertificate]{
			query:    query,
			tagFacet: tagFacet,
			listAll: func(q service.ListQuery) ([]service.ManagedCertificate, error) {
				return d.CertificateService.ListFiltered(r.Context(), q)
			},
			tags: service.CertificateTags,
		}
		if restricted {
			request.filter = func(items []service.ManagedCertificate) ([]service.ManagedCertificate, error) {
				return d.filterCertificates(r.Context(), "", items)
			}
		}
		certs, meta, facets, err = authorizedListPage(request)
	} else {
		certs, meta, err = d.CertificateService.ListPage(r.Context(), query)
	}
	if err != nil {
		if isAccessError(err) {
			writeAccessError(w, err)
			return
		}
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeListPageWithFacetsJSON(w, "certificates", panelCertificates(certs), meta, facets)
}

func (d Dependencies) handleCertificate(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("agentID")
	certID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || certID <= 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid certificate id"))
		return
	}

	switch r.Method {
	case http.MethodPut:
		var payload service.ManagedCertificateInput
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		cert, err := d.CertificateService.Update(r.Context(), agentID, certID, payload)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeCertificateMutation(w, r, http.StatusOK, cert)
	case http.MethodDelete:
		cert, err := d.CertificateService.Delete(r.Context(), agentID, certID)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeCertificateMutation(w, r, http.StatusOK, cert)
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleGlobalCertificate(w http.ResponseWriter, r *http.Request) {
	r = r.Clone(r.Context())
	r.SetPathValue("agentID", "")
	d.handleCertificate(w, r)
}

func (d Dependencies) handleIssueCertificate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	agentID := r.PathValue("agentID")
	certID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || certID <= 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid certificate id"))
		return
	}
	if agentID != "" {
		certs, err := d.CertificateService.List(r.Context(), agentID)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		found := false
		for _, cert := range certs {
			if cert.ID == certID {
				found = true
				break
			}
		}
		if !found {
			writeJSON(w, http.StatusNotFound, errorPayload("certificate not found"))
			return
		}
	}

	cert, err := d.CertificateService.Issue(r.Context(), agentID, certID)
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}
	d.writeCertificateMutation(w, r, http.StatusOK, cert)
}

func (d Dependencies) writeCertificateMutation(w http.ResponseWriter, r *http.Request, status int, cert service.ManagedCertificate) {
	cert.AgentReports = mutationCertificateReports(r.Context(), d, cert.AgentReports)
	d.writeMutationResource(w, r, status, "certificate", cert, nil)
}
