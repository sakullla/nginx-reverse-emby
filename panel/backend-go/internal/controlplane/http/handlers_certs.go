package http

import (
	"context"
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
			"certificates": certs,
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
		d.writeMutationResource(w, r, http.StatusCreated, "certificate", cert, nil)
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleGlobalCertificates(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		query := r.URL.Query()
		if query.Has("page") || query.Has("page_size") || query.Has("q") || query.Has("agent_id") || query.Has("enabled") || query.Has("status") ||
			query.Has("sort") || query.Has("expiring_within_days") || query.Has("tags") || query.Has("referenced") {
			d.handleCertificatesList(w, r)
			return
		}
	}
	r = r.Clone(r.Context())
	r.SetPathValue("agentID", "")
	d.handleCertificates(w, r)
}

// certificateFilteredLister returns every filtered, sorted certificate
// without paging (certificateService.ListFiltered).
type certificateFilteredLister interface {
	ListFiltered(context.Context, service.ListQuery) ([]service.ManagedCertificate, error)
}

func (d Dependencies) handleCertificatesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	query := parseListQuery(r)
	var certs []service.ManagedCertificate
	var meta service.PageMeta
	var err error
	if d.accessFilteringActive(r.Context()) {
		if filtered, ok := d.CertificateService.(certificateFilteredLister); ok {
			// One load and one visibility pass, then one page.
			var all []service.ManagedCertificate
			all, err = filtered.ListFiltered(r.Context(), query)
			if err == nil {
				all, err = d.filterCertificates(r.Context(), "", all)
				certs, meta = service.ApplyPage(all, query)
			}
		} else {
			certs, meta, err = authorizedListPage(query, func(q service.ListQuery) ([]service.ManagedCertificate, service.PageMeta, error) {
				return d.CertificateService.ListPage(r.Context(), q)
			}, func(items []service.ManagedCertificate) ([]service.ManagedCertificate, error) {
				return d.filterCertificates(r.Context(), "", items)
			})
		}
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
	writeListPageJSON(w, "certificates", certs, meta)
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
		d.writeMutationResource(w, r, http.StatusOK, "certificate", cert, nil)
	case http.MethodDelete:
		cert, err := d.CertificateService.Delete(r.Context(), agentID, certID)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeMutationResource(w, r, http.StatusOK, "certificate", cert, nil)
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
	d.writeMutationResource(w, r, http.StatusOK, "certificate", cert, nil)
}
