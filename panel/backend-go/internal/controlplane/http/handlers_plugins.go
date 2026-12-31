package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func (d Dependencies) handleMarketplaceSources(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sources, err := d.MarketplaceService.ListSources(r.Context())
		if err != nil {
			writePluginError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
	case http.MethodPost:
		var input struct {
			ID              string `json:"id"`
			Name            string `json:"name"`
			URL             string `json:"url"`
			Purpose         string `json:"purpose"`
			RefKind         string `json:"ref_kind"`
			RefName         string `json:"ref_name"`
			CredentialRef   string `json:"credential_ref,omitempty"`
			SignerKeyID     string `json:"signer_key_id"`
			SignerSecretRef string `json:"signer_secret_ref"`
			RefreshInterval string `json:"refresh_interval,omitempty"`
		}
		if err := decodeStrictPluginJSON(r, &input); err != nil {
			if auditErr := d.auditMarketplaceFailure(r, "add", "unknown", "invalid_json"); auditErr != nil {
				writePluginError(w, fmt.Errorf("marketplace failure audit persistence: %w", auditErr))
				return
			}
			writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
			return
		}
		var interval time.Duration
		var err error
		if input.RefreshInterval != "" {
			interval, err = time.ParseDuration(input.RefreshInterval)
			if err != nil || interval < 0 {
				if auditErr := d.auditMarketplaceFailure(r, "add", input.ID, "invalid_interval"); auditErr != nil {
					writePluginError(w, auditErr)
					return
				}
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid refresh_interval"))
				return
			}
		}
		if err := d.authorizeMarketplaceCredential(r, input.CredentialRef); err != nil {
			if auditErr := d.auditMarketplaceFailure(r, "add", input.ID, "credential_authorization"); auditErr != nil {
				writePluginError(w, fmt.Errorf("marketplace failure audit persistence: %w", auditErr))
				return
			}
			writePluginError(w, err)
			return
		}
		signer, err := d.resolveMarketplaceSigner(r, input.SignerKeyID, input.SignerSecretRef)
		if err != nil {
			if auditErr := d.auditMarketplaceFailure(r, "add", input.ID, "signer_authorization"); auditErr != nil {
				writePluginError(w, fmt.Errorf("marketplace failure audit persistence: %w", auditErr))
				return
			}
			writePluginError(w, err)
			return
		}
		source, err := d.MarketplaceService.AddGitRepositorySource(r.Context(), input.ID, input.Name, input.URL, input.Purpose, input.RefKind, input.RefName, input.CredentialRef, interval, signer)
		if err != nil {
			writePluginError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"source": source})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
	}
}

func (d Dependencies) resolveMarketplaceSigner(r *http.Request, keyID, secretID string) (marketplace.SourceSigner, error) {
	if keyID == "" || secretID == "" || keyID != strings.TrimSpace(keyID) || secretID != strings.TrimSpace(secretID) {
		return marketplace.SourceSigner{}, fmt.Errorf("%w: marketplace signer_key_id and signer_secret_ref are required", service.ErrInvalidArgument)
	}
	actor, ok := actorFromRequest(r)
	if !ok || d.SecretVault == nil || d.AccessManager == nil {
		return marketplace.SourceSigner{}, fmt.Errorf("%w: marketplace signer authorization is unavailable", authz.ErrForbidden)
	}
	metadata, err := d.SecretVault.Get(r.Context(), secretID)
	if err != nil || metadata.Purpose != marketplace.SignerSecretPurpose {
		return marketplace.SourceSigner{}, fmt.Errorf("%w: marketplace signer key is unavailable or has an invalid purpose", authz.ErrForbidden)
	}
	if err := d.AccessManager.Authorize(r.Context(), actor, authz.PermissionSecretUse, "secret", secretID, metadata.ResourceGroupID); err != nil {
		return marketplace.SourceSigner{}, err
	}
	correlationID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
	plaintext, err := d.SecretVault.Resolve(r.Context(), secrets.OperationContext{ActorID: actor.ID, SessionID: actor.SessionID, CorrelationID: correlationID, ResourceGroupID: metadata.ResourceGroupID}, secretID)
	if err != nil {
		return marketplace.SourceSigner{}, fmt.Errorf("%w: marketplace signer key could not be resolved", authz.ErrForbidden)
	}
	publicKey := string(plaintext)
	clear(plaintext)
	if publicKey == "" || publicKey != strings.TrimSpace(publicKey) {
		return marketplace.SourceSigner{}, fmt.Errorf("%w: marketplace signer key is unavailable or invalid", authz.ErrForbidden)
	}
	return marketplace.SourceSigner{KeyID: keyID, SecretRef: secretID, PublicKey: publicKey}, nil
}

func (d Dependencies) handleMarketplaceSource(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		source, err := d.MarketplaceService.Source(r.Context(), r.PathValue("id"))
		if err != nil {
			writePluginError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"source": source})
	case http.MethodPatch:
		d.handleMarketplaceSourcePatch(w, r)
	case http.MethodDelete:
		if err := d.MarketplaceService.DeleteSource(r.Context(), r.PathValue("id")); err != nil {
			writePluginError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
	}
}

func (d Dependencies) handleMarketplaceSourcePatch(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name            *string `json:"name"`
		URL             *string `json:"url"`
		Purpose         *string `json:"purpose"`
		RefKind         *string `json:"ref_kind"`
		RefName         *string `json:"ref_name"`
		CredentialRef   *string `json:"credential_ref"`
		SignerKeyID     *string `json:"signer_key_id"`
		SignerSecretRef *string `json:"signer_secret_ref"`
		RefreshInterval *string `json:"refresh_interval"`
		ConfigRevision  *uint64 `json:"config_revision"`
	}
	if err := decodeStrictPluginJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	current, err := d.MarketplaceService.Source(r.Context(), r.PathValue("id"))
	if err != nil {
		writePluginError(w, err)
		return
	}
	if current.Kind == marketplace.SourceKindOfficial {
		writePluginError(w, fmt.Errorf("%w: official source is immutable", service.ErrInvalidArgument))
		return
	}
	if input.ConfigRevision == nil || *input.ConfigRevision == 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("config_revision is required"))
		return
	}
	next := current
	if input.Name != nil {
		next.Name = *input.Name
	}
	if input.URL != nil {
		next.URL = *input.URL
	}
	if input.Purpose != nil {
		next.Purpose = *input.Purpose
	}
	if input.RefKind != nil {
		next.RefKind = *input.RefKind
	}
	if input.RefName != nil {
		next.RefName = *input.RefName
	}
	if input.CredentialRef != nil {
		next.CredentialRef = *input.CredentialRef
	}
	if input.RefreshInterval != nil {
		next.RefreshInterval, err = time.ParseDuration(*input.RefreshInterval)
		if err != nil || next.RefreshInterval < 0 {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid refresh_interval"))
			return
		}
	}
	clearSigner := input.SignerSecretRef != nil && *input.SignerSecretRef == "" && (input.SignerKeyID == nil || *input.SignerKeyID == "") || input.SignerKeyID != nil && *input.SignerKeyID == "" && input.SignerSecretRef == nil
	keepSigner := input.SignerKeyID != nil && input.SignerSecretRef == nil && *input.SignerKeyID == current.SignerKeyID
	if clearSigner {
		next.SignerKeyID, next.SignerSecretRef, next.SignerPublicKey, next.SignerFingerprint = "", "", "", ""
	} else if keepSigner {
		// The public key ID is safe to echo. The write-only secret reference is
		// omitted by clients and remains bound when the ID is unchanged.
	} else if input.SignerKeyID != nil && input.SignerSecretRef != nil {
		signer, signerErr := d.resolveMarketplaceSigner(r, *input.SignerKeyID, *input.SignerSecretRef)
		if signerErr != nil {
			writePluginError(w, signerErr)
			return
		}
		next.SignerKeyID, next.SignerSecretRef, next.SignerPublicKey = signer.KeyID, signer.SecretRef, signer.PublicKey
		next.SignerFingerprint, err = marketplace.SourceSignerFingerprint(signer.PublicKey)
		if err != nil {
			writePluginError(w, err)
			return
		}
	} else if input.SignerKeyID != nil || input.SignerSecretRef != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("a changed signer_key_id requires signer_secret_ref"))
		return
	}
	if err := d.authorizeMarketplaceCredential(r, next.CredentialRef); err != nil {
		writePluginError(w, err)
		return
	}
	expectedRevision := *input.ConfigRevision
	next.ConfigRevision = expectedRevision + 1
	next.CredentialConfigured = next.CredentialRef != ""
	updated, err := d.MarketplaceService.UpdateGitRepositorySource(r.Context(), next, expectedRevision)
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": updated})
}

func (d Dependencies) handleMarketplaceRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	source, err := d.MarketplaceService.Source(r.Context(), r.PathValue("id"))
	if err != nil {
		if auditErr := d.auditMarketplaceFailure(r, "refresh", r.PathValue("id"), "source_lookup"); auditErr != nil {
			writePluginError(w, fmt.Errorf("marketplace failure audit persistence: %w", auditErr))
			return
		}
		writePluginError(w, err)
		return
	}
	if err := d.authorizeMarketplaceCredential(r, source.CredentialRef); err != nil {
		if auditErr := d.auditMarketplaceFailure(r, "refresh", source.ID, "credential_authorization"); auditErr != nil {
			writePluginError(w, fmt.Errorf("marketplace failure audit persistence: %w", auditErr))
			return
		}
		writePluginError(w, err)
		return
	}
	// Refresh survives client disconnects: slow Git transfers can take many
	// minutes, so the operation is bounded by the configured refresh timeout
	// instead of the HTTP request lifecycle. Context values (actor, credential
	// authorization) are preserved by WithoutCancel.
	refreshTimeout := d.Config.MarketplaceRefreshTimeout
	if refreshTimeout <= 0 {
		refreshTimeout = service.DefaultMarketplaceRefreshTimeout
	}
	refreshCtx, cancelRefresh := context.WithTimeout(context.WithoutCancel(r.Context()), refreshTimeout)
	defer cancelRefresh()
	snapshot, err := d.MarketplaceService.Refresh(refreshCtx, r.PathValue("id"))
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshot": snapshot})
}

func (d Dependencies) authorizeMarketplaceCredential(r *http.Request, secretID string) error {
	secretID = strings.TrimSpace(secretID)
	if secretID == "" {
		return nil
	}
	actor, ok := actorFromRequest(r)
	if !ok || d.SecretVault == nil || d.AccessManager == nil {
		return fmt.Errorf("%w: marketplace credential authorization is unavailable", authz.ErrForbidden)
	}
	metadata, err := d.SecretVault.Get(r.Context(), secretID)
	if err != nil {
		return fmt.Errorf("%w: marketplace credential is unavailable", authz.ErrForbidden)
	}
	if metadata.Purpose != marketplace.CredentialPurpose {
		return fmt.Errorf("%w: marketplace credential must use purpose git.marketplace", authz.ErrForbidden)
	}
	if err := d.AccessManager.Authorize(r.Context(), actor, authz.PermissionSecretUse, "secret", secretID, metadata.ResourceGroupID); err != nil {
		return err
	}
	authorization := marketplace.CredentialAuthorization{SecretID: secretID, ResourceGroupID: metadata.ResourceGroupID, Actor: marketplace.OperationActor{ActorID: actor.ID, SessionID: actor.SessionID, CorrelationID: strings.TrimSpace(r.Header.Get("X-Request-ID"))}}
	*r = *r.WithContext(marketplace.WithCredentialAuthorization(r.Context(), authorization))
	return nil
}

func (d Dependencies) auditMarketplaceFailure(r *http.Request, action, sourceID, errorClass string) error {
	if d.MarketplaceService == nil {
		return errors.New("marketplace audit service is unavailable")
	}
	if strings.TrimSpace(sourceID) == "" {
		sourceID = "unknown"
	}
	return d.MarketplaceService.AuditSourceFailure(r.Context(), action, sourceID, errorClass)
}

func (d Dependencies) handleMarketplaceEntries(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	catalog, err := d.MarketplaceService.CurrentCatalog(r.Context(), r.PathValue("id"))
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": catalog.Source, "snapshot": catalog.Snapshot, "entries": catalog.Snapshot.Entries, "direct_plugin": catalog.Snapshot.DirectPlugin})
}

type pluginPackageSelection struct {
	SourceID             string   `json:"source_id"`
	PluginID             string   `json:"plugin_id,omitempty"`
	Version              string   `json:"version"`
	Digest               string   `json:"digest"`
	ConfirmedPermissions []string `json:"confirmed_permissions"`
	RiskAccepted         bool     `json:"risk_accepted"`
}

func (d Dependencies) handlePlugins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorPayload("plugin actor is unavailable"))
		return
	}
	if projected, supported := d.PluginService.(interface {
		ListProjectionsForActor(context.Context, authz.Actor) ([]service.PluginListProjection, error)
	}); supported {
		items, err := projected.ListProjectionsForActor(r.Context(), actor)
		if err != nil {
			writePluginError(w, err)
			return
		}
		// This compact view uses the same actor-scoped instances as the
		// catalog and avoids pulling configuration from each detail endpoint.
		if r.URL.Query().Get("view") == "instance-labels" {
			node := strings.TrimSpace(r.URL.Query().Get("node_id"))
			if node == "" {
				writeJSON(w, http.StatusBadRequest, errorPayload("node_id is required"))
				return
			}
			labels := make(map[string]string)
			for _, item := range items {
				if item.Plugin.Summary == nil {
					continue
				}
				for _, instance := range item.Instances {
					if slices.Contains(instance.Targets, node) {
						labels[instance.ID] = item.Plugin.Summary.Name
					}
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"instance_labels": labels})
			return
		}
		installed, err := d.populatePluginListPublishedEntries(r.Context(), items)
		if err != nil {
			writePluginError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plugins": installed})
		return
	}
	scoped, supported := d.PluginService.(interface {
		ListForActor(context.Context, authz.Actor) ([]service.PluginSummary, error)
	})
	if !supported {
		writePluginError(w, errors.New("scoped plugin reads are unavailable"))
		return
	}
	installed, err := scoped.ListForActor(r.Context(), actor)
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plugins": installed})
}

func (d Dependencies) handlePluginCapabilitiesStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorPayload("plugin actor is unavailable"))
		return
	}
	scoped, supported := d.PluginService.(interface {
		CapabilityStatusesForActor(context.Context, authz.Actor, service.PluginCapabilityStatusQuery) (service.PluginCapabilityStatusResponse, error)
	})
	if !supported {
		writePluginError(w, errors.New("plugin capability status is unavailable"))
		return
	}
	query := service.PluginCapabilityStatusQuery{
		PluginIDs:      r.URL.Query()["ids"],
		AgentID:        strings.TrimSpace(r.URL.Query().Get("agent_id")),
		ExtensionPoint: strings.TrimSpace(r.URL.Query().Get("extension_point")),
	}
	result, err := scoped.CapabilityStatusesForActor(r.Context(), actor, query)
	if err != nil {
		writePluginError(w, err)
		return
	}
	if strings.TrimSpace(d.Config.DDNS.Token) != "" {
		for index := range result.Capabilities {
			if result.Capabilities[index].PluginID == "cloudflare-dns" {
				result.Capabilities[index].FallbackConfigured = true
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func (d Dependencies) handlePluginPackageDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var input pluginPackageSelection
	if err := decodeStrictPluginJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	candidate, _, err := d.resolveHTTPPluginPackage(r, input)
	if err != nil {
		writePluginError(w, err)
		return
	}
	detail, err := d.PluginService.PackageDetail(r.Context(), candidate, input.PluginID)
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"package": detail})
}

func (d Dependencies) handlePluginInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var input pluginPackageSelection
	if err := decodeStrictPluginJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	candidate, _, err := d.resolveHTTPPluginPackage(r, input)
	if err != nil {
		writePluginError(w, err)
		return
	}
	installed, err := d.PluginService.InstallMutation(r.Context(), service.PluginInstallRequest{Package: candidate, ActorID: pluginActorID(r), ConfirmedPermissions: input.ConfirmedPermissions, RiskAccepted: input.RiskAccepted})
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"plugin": installed})
}

func (d Dependencies) handlePlugin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorPayload("plugin actor is unavailable"))
		return
	}
	scoped, supported := d.PluginService.(interface {
		DetailForActor(context.Context, string, authz.Actor) (service.PluginDetail, error)
	})
	if !supported {
		writePluginError(w, errors.New("scoped plugin reads are unavailable"))
		return
	}
	detail, err := scoped.DetailForActor(r.Context(), r.PathValue("id"), actor)
	if err != nil {
		writePluginError(w, err)
		return
	}
	entries, err := d.publishedPluginEntries(r.Context(), detail)
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pluginDetailView{
		PluginDetail: detail, PublishedEntries: entries,
		PolicyServices:        d.pluginPolicyServices(r.Context(), actor, detail),
		PolicyServicesPartial: detail.HasAutomaticEntryPolicies(),
	})
}

// A missing list means usage could not be established. An empty list is
// returned only after checking the caller's authorized services.
func (d Dependencies) pluginPolicyServices(ctx context.Context, actor authz.Actor, detail service.PluginDetail) *[]service.PluginPolicyService {
	if !actor.Bootstrap && !actor.Has(authz.PermissionResourceRead) {
		return nil
	}
	if len(detail.Instances) == 0 || !detail.ProjectsAgentPolicy() {
		return &[]service.PluginPolicyService{}
	}
	usage := d.serviceUsage(ctx)
	if usage == nil {
		return nil
	}
	refs, err := usage.PolicyServices(detail, d.Config.LocalAgentID)
	if err != nil {
		return nil
	}
	if d.accessFilteringActive(ctx) && len(refs) > 0 {
		// The previous entry's node may be outside the scope of a caller
		// with access to the current service. Never disclose its identity.
		access, err := d.listAccess(ctx, len(refs), "agent")
		if err != nil {
			return nil
		}
		visible := refs[:0]
		for _, ref := range refs {
			ok, err := access.visible("agent", ref.AgentID)
			if err != nil {
				return nil
			}
			if ok {
				visible = append(visible, ref)
			}
		}
		refs = visible
	}
	return &refs
}

func (d Dependencies) handlePluginOperations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorPayload("plugin actor is unavailable"))
		return
	}
	scoped, supported := d.PluginService.(interface {
		OperationsForActor(context.Context, string, authz.Actor) ([]service.PluginOperationDetail, error)
	})
	if !supported {
		writePluginError(w, errors.New("scoped plugin reads are unavailable"))
		return
	}
	operations, err := scoped.OperationsForActor(r.Context(), r.PathValue("id"), actor)
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operations": operations})
}

func (d Dependencies) handlePluginLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorPayload("plugin log actor is unavailable"))
		return
	}
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			writeJSON(w, http.StatusBadRequest, errorPayload("plugin log limit must be between 1 and 100"))
			return
		}
	}
	api, supported := d.PluginService.(interface {
		LogsForActor(context.Context, string, string, string, string, int, authz.Actor) (service.PluginRuntimeLogPage, error)
	})
	if !supported {
		writePluginError(w, errors.New("plugin runtime logs are unavailable"))
		return
	}
	page, err := api.LogsForActor(r.Context(), r.PathValue("id"), r.PathValue("instance"), r.URL.Query().Get("agent_id"), r.URL.Query().Get("cursor"), limit, actor)
	if err != nil {
		if strings.Contains(err.Error(), "cursor is invalid") {
			writeJSON(w, http.StatusBadRequest, errorPayload("plugin log cursor is invalid"))
			return
		}
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (d Dependencies) handlePluginInstance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorPayload("plugin actor is unavailable"))
		return
	}
	err := d.PluginService.DeleteInstanceMutation(r.Context(), service.PluginDeleteInstanceRequest{
		PluginID: r.PathValue("id"), InstanceID: r.PathValue("instance"), ActorID: actor.ID, Actor: actor,
	})
	if err != nil {
		writePluginError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"deleted": true})
}

func (d Dependencies) handlePluginAction(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if !isPluginLifecycleAction(action) {
		d.handlePluginUI(w, r)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	pluginID, actorID := r.PathValue("id"), pluginActorID(r)
	var result any
	var err error
	status := http.StatusAccepted
	switch action {
	case "enable":
		result, err = d.PluginService.EnableMutation(r.Context(), pluginID, actorID)
	case "disable":
		result, err = d.PluginService.DisableMutation(r.Context(), pluginID, actorID)
	case "rollback":
		var input struct {
			ConfirmedPermissions []string `json:"confirmed_permissions"`
		}
		if err = decodeStrictPluginJSON(r, &input); err == nil {
			result, err = d.PluginService.RollbackMutation(r.Context(), service.PluginRollbackRequest{PluginID: pluginID, ActorID: actorID, ConfirmedPermissions: input.ConfirmedPermissions})
		}
	case "configure":
		var input struct {
			InstanceID         string                                  `json:"instance_id"`
			ResourceGroupID    string                                  `json:"resource_group_id"`
			Targets            any                                     `json:"targets"`
			PolicyChains       *[]string                               `json:"policy_chains"`
			Bindings           *[]storage.PluginInstanceBindingRequest `json:"bindings"`
			Config             json.RawMessage                         `json:"config"`
			SecretReplacements map[string]json.RawMessage              `json:"secret_replacements,omitempty"`
		}
		if err = decodeStrictPluginJSON(r, &input); err == nil {
			if input.PolicyChains == nil {
				err = fmt.Errorf("%w: policy_chains is required", service.ErrInvalidArgument)
				break
			}
			var actor authz.Actor
			if current, ok := actorFromRequest(r); ok {
				actor = current
			}
			result, err = d.PluginService.ConfigureMutation(r.Context(), service.PluginConfigureRequest{PluginID: pluginID, InstanceID: input.InstanceID, ResourceGroupID: input.ResourceGroupID, Targets: input.Targets, PolicyChains: input.PolicyChains, Bindings: input.Bindings, Config: input.Config, SecretReplacements: input.SecretReplacements, ActorID: actorID, Actor: actor})
		}
	case "upgrade":
		var input pluginPackageSelection
		if err = decodeStrictPluginJSON(r, &input); err == nil {
			input.PluginID = pluginID
			var candidate service.PluginPackageCandidate
			candidate, _, err = d.resolveHTTPPluginPackage(r, input)
			if err == nil {
				result, err = d.PluginService.UpgradeMutation(r.Context(), service.PluginUpgradeRequest{PluginID: pluginID, Package: candidate, ActorID: actorID, ConfirmedPermissions: input.ConfirmedPermissions, RiskAccepted: input.RiskAccepted})
			}
		}
	case "uninstall":
		var input struct {
			Drained bool `json:"drained"`
		}
		if err = decodeStrictPluginJSON(r, &input); err == nil {
			err = d.PluginService.Uninstall(r.Context(), service.PluginUninstallRequest{PluginID: pluginID, ActorID: actorID, Drained: input.Drained})
			result = map[string]any{"uninstalled": err == nil}
			status = http.StatusOK
		}
	case "publish":
		d.handlePluginPublish(w, r)
		return
	case "unpublish":
		d.handlePluginUnpublish(w, r)
		return
	default:
		writeJSON(w, http.StatusNotFound, errorPayload("plugin action not found"))
		return
	}
	if err != nil {
		if errors.Is(err, service.ErrInvalidArgument) {
			writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		} else {
			writePluginError(w, err)
		}
		return
	}
	writeJSON(w, status, map[string]any{"result": result})
}

func isPluginLifecycleAction(action string) bool {
	switch action {
	case "enable", "disable", "rollback", "configure", "upgrade", "uninstall", "publish", "unpublish":
		return true
	default:
		return false
	}
}

func (d Dependencies) handlePluginPublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var input struct {
		InstanceID         string                                  `json:"instance_id"`
		ResourceGroupID    string                                  `json:"resource_group_id"`
		Targets            any                                     `json:"targets"`
		PolicyChains       *[]string                               `json:"policy_chains"`
		Bindings           *[]storage.PluginInstanceBindingRequest `json:"bindings"`
		Config             json.RawMessage                         `json:"config"`
		SecretReplacements map[string]json.RawMessage              `json:"secret_replacements,omitempty"`
		FrontendURL        string                                  `json:"frontend_url"`
		ServiceID          *int                                    `json:"service_id"`
		// RuleID is the deprecated alias of service_id.
		RuleID *int `json:"rule_id"`
	}
	if err := decodeStrictPluginJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	if input.PolicyChains == nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("policy_chains is required"))
		return
	}
	frontendURL := strings.TrimSpace(input.FrontendURL)
	if frontendURL == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("frontend_url is required"))
		return
	}
	if _, err := pluginPublishTargetIDs(input.Targets); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	ruleID, err := pluginPublishServiceID(input.ServiceID, input.RuleID, false)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	var actor authz.Actor
	if current, haveActor := actorFromRequest(r); haveActor {
		actor = current
	}
	request := service.PluginConfigureRequest{
		PluginID:              r.PathValue("id"),
		InstanceID:            input.InstanceID,
		ResourceGroupID:       input.ResourceGroupID,
		Targets:               input.Targets,
		PolicyChains:          input.PolicyChains,
		Bindings:              input.Bindings,
		Config:                input.Config,
		SecretReplacements:    input.SecretReplacements,
		ActorID:               pluginActorID(r),
		Actor:                 actor,
		PublishDesiredEnabled: true,
	}
	publisher, ok := d.PluginService.(PluginPublishAPI)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("plugin publish is unavailable"))
		return
	}
	instance, rule, err := publisher.PublishMutation(r.Context(), request, frontendURL, ruleID)
	if err != nil {
		if errors.Is(err, service.ErrInvalidArgument) {
			writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		} else {
			writePluginError(w, err)
		}
		return
	}
	entries := []pluginPublishedEntry{}
	if rule.ID > 0 {
		entries = []pluginPublishedEntry{pluginPublishedEntryFromRule(instance.ID, rule, pluginEntryReachable(instance, nil, rule))}
	}
	if projected, projectErr := d.publishedPluginEntries(r.Context(), service.PluginDetail{Instances: []service.PluginInstanceDetail{instance}}); projectErr == nil && len(projected) > 0 {
		entries = projected
	}
	result := pluginPublishResult{Instance: instance, PublishedEntries: entries}
	if rule.ID > 0 {
		result.ServiceID = rule.ID
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"result": result})
}

func (d Dependencies) handlePluginUnpublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var input struct {
		Targets   any  `json:"targets"`
		ServiceID *int `json:"service_id"`
		// RuleID is the deprecated alias of service_id.
		RuleID *int `json:"rule_id"`
	}
	if err := decodeStrictPluginJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	if _, err := pluginPublishTargetIDs(input.Targets); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	serviceID, err := pluginPublishServiceID(input.ServiceID, input.RuleID, true)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	var actor authz.Actor
	if current, haveActor := actorFromRequest(r); haveActor {
		actor = current
	}
	publisher, ok := d.PluginService.(PluginPublishAPI)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("plugin publish is unavailable"))
		return
	}
	instance, _, err := publisher.UnpublishMutation(r.Context(), service.PluginUnpublishRequest{
		PluginID: r.PathValue("id"),
		Targets:  input.Targets,
		RuleID:   serviceID,
		ActorID:  pluginActorID(r),
		Actor:    actor,
	})
	if err != nil {
		if errors.Is(err, service.ErrInvalidArgument) {
			writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		} else {
			writePluginError(w, err)
		}
		return
	}
	entries := []pluginPublishedEntry{}
	if projected, projectErr := d.publishedPluginEntries(r.Context(), service.PluginDetail{Instances: []service.PluginInstanceDetail{instance}}); projectErr == nil {
		entries = projected
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"result": pluginPublishResult{Instance: instance, PublishedEntries: entries}})
}

type pluginDetailView struct {
	service.PluginDetail
	PublishedEntries      []pluginPublishedEntry         `json:"published_entries"`
	PolicyServicesPartial bool                           `json:"policy_services_partial,omitempty"`
	PolicyServices        *[]service.PluginPolicyService `json:"policy_services,omitempty"`
}

type pluginPublishResult struct {
	Instance service.PluginInstanceDetail `json:"instance"`
	// ServiceID is the web service the publish created or updated.
	ServiceID        int                    `json:"service_id,omitempty"`
	PublishedEntries []pluginPublishedEntry `json:"published_entries"`
}

type pluginPublishedEntry struct {
	InstanceID string `json:"instance_id"`
	// ServiceID is the web service that publishes the instance.
	ServiceID   int    `json:"service_id"`
	AgentID     string `json:"agent_id"`
	FrontendURL string `json:"frontend_url"`
	Enabled     bool   `json:"enabled"`
	Accessible  bool   `json:"accessible"`
}

// pluginPublishServiceID reads the service a publish/unpublish targets:
// service_id, or the deprecated rule_id alias (both only with the same value).
// required rejects a missing ID.
func pluginPublishServiceID(serviceID, ruleID *int, required bool) (int, error) {
	if serviceID != nil && ruleID != nil && *serviceID != *ruleID {
		return 0, errors.New("service_id conflicts with rule_id")
	}
	value := serviceID
	if value == nil {
		value = ruleID
	}
	if value == nil {
		if required {
			return 0, errors.New("service_id must be a positive service id")
		}
		return 0, nil
	}
	if *value <= 0 {
		return 0, errors.New("service_id must be a positive service id")
	}
	return *value, nil
}

func pluginPublishTargetIDs(targets any) ([]string, error) {
	if targets == nil {
		return nil, fmt.Errorf("%w: publish requires exactly one target agent", service.ErrInvalidArgument)
	}
	raw, err := json.Marshal(targets)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid plugin targets", service.ErrInvalidArgument)
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		return nil, fmt.Errorf("%w: plugin targets must be an array of agent IDs", service.ErrInvalidArgument)
	}
	cleaned := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}
	if len(cleaned) != 1 {
		return nil, fmt.Errorf("%w: publish requires exactly one target agent", service.ErrInvalidArgument)
	}
	return cleaned, nil
}

type cachedAgentHTTPRules struct {
	rulesByAgent map[string][]service.HTTPRule
	ruleByKey    map[string]*service.HTTPRule
}

func (d Dependencies) populatePluginListPublishedEntries(ctx context.Context, items []service.PluginListProjection) ([]service.PluginSummary, error) {
	result := make([]service.PluginSummary, 0, len(items))
	cache := &cachedAgentHTTPRules{
		rulesByAgent: make(map[string][]service.HTTPRule),
		ruleByKey:    make(map[string]*service.HTTPRule),
	}
	for _, item := range items {
		entries, err := d.publishedPluginEntriesWithCache(ctx, item.Instances, item.AgentStatuses, cache)
		if err != nil {
			return nil, err
		}
		summary := item.Plugin.Summary
		if summary == nil {
			summary = &service.PluginListSummary{}
			item.Plugin.Summary = summary
		}
		var firstAccessibleURL, firstAnyURL string
		accessibleCount := 0
		for _, entry := range entries {
			url := strings.TrimSpace(entry.FrontendURL)
			if url != "" && firstAnyURL == "" {
				firstAnyURL = url
			}
			if entry.Enabled && entry.Accessible {
				accessibleCount++
				if url != "" && firstAccessibleURL == "" {
					firstAccessibleURL = url
				}
			}
		}
		summary.PublishedEntryCount = len(entries)
		summary.AccessibleEntryCount = accessibleCount
		if firstAccessibleURL != "" {
			summary.FirstPublishedURL = firstAccessibleURL
		} else {
			summary.FirstPublishedURL = firstAnyURL
		}
		result = append(result, item.Plugin)
	}
	return result, nil
}

func (d Dependencies) publishedPluginEntries(ctx context.Context, detail service.PluginDetail) ([]pluginPublishedEntry, error) {
	return d.publishedPluginEntriesWithCache(ctx, detail.Instances, detail.AgentStatuses, nil)
}

func (d Dependencies) publishedPluginEntriesWithCache(ctx context.Context, instances []service.PluginInstanceDetail, agentStatuses []service.PluginAgentStatus, cache *cachedAgentHTTPRules) ([]pluginPublishedEntry, error) {
	instanceIDs := make(map[string]service.PluginInstanceDetail, len(instances))
	agentIDs := make(map[string]struct{})
	for _, instance := range instances {
		if id := strings.TrimSpace(instance.ID); id != "" {
			instanceIDs[id] = instance
		}
		for _, target := range instance.Targets {
			if id := strings.TrimSpace(target); id != "" {
				agentIDs[id] = struct{}{}
			}
		}
		for _, target := range instance.PendingTargets {
			if id := strings.TrimSpace(target); id != "" {
				agentIDs[id] = struct{}{}
			}
		}
		for _, binding := range instance.Bindings {
			if id := strings.TrimSpace(binding.TargetAgentID); id != "" {
				agentIDs[id] = struct{}{}
			}
		}
	}
	if d.HTTPEntries == nil || len(instanceIDs) == 0 {
		return []pluginPublishedEntry{}, nil
	}
	seen := make(map[string]struct{})
	entries := make([]pluginPublishedEntry, 0)
	for agentID := range agentIDs {
		rules, err := d.cachedFilteredHTTPRulesForAgent(ctx, agentID, cache)
		if err != nil {
			return nil, err
		}
		for _, rule := range rules {
			instance, ok := pluginRulePublishedInstance(rule, instanceIDs)
			if !ok {
				continue
			}
			key := rule.AgentID + ":" + strconv.Itoa(rule.ID)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			entries = append(entries, pluginPublishedEntryFromRule(instance.ID, rule, pluginEntryReachable(instance, agentStatuses, rule)))
		}
	}
	for _, instance := range instanceIDs {
		for _, binding := range instance.Bindings {
			if !strings.EqualFold(strings.TrimSpace(binding.Consumer.Kind), storage.PluginDependencyConsumerHTTPRule) {
				continue
			}
			ruleID, err := strconv.Atoi(strings.TrimSpace(binding.Consumer.ID))
			if err != nil || ruleID <= 0 {
				continue
			}
			agentID := strings.TrimSpace(binding.TargetAgentID)
			if agentID == "" {
				continue
			}
			key := agentID + ":" + strconv.Itoa(ruleID)
			if _, exists := seen[key]; exists {
				continue
			}
			rule, ok, err := d.cachedFilteredHTTPRule(ctx, agentID, ruleID, cache)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			seen[key] = struct{}{}
			entries = append(entries, pluginPublishedEntryFromRule(instance.ID, rule, pluginEntryReachable(instance, agentStatuses, rule)))
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].AgentID != entries[j].AgentID {
			return entries[i].AgentID < entries[j].AgentID
		}
		return entries[i].ServiceID < entries[j].ServiceID
	})
	return entries, nil
}

func (d Dependencies) cachedFilteredHTTPRulesForAgent(ctx context.Context, agentID string, cache *cachedAgentHTTPRules) ([]service.HTTPRule, error) {
	if cache != nil {
		if cached, ok := cache.rulesByAgent[agentID]; ok {
			return cached, nil
		}
	}
	rules, err := d.HTTPEntries.List(ctx, agentID)
	if err != nil {
		if errors.Is(err, service.ErrAgentNotFound) {
			if cache != nil {
				cache.rulesByAgent[agentID] = []service.HTTPRule{}
			}
			return nil, nil
		}
		return nil, err
	}
	rules, err = d.filterHTTPRules(ctx, rules)
	if err != nil {
		return nil, err
	}
	if cache != nil {
		cache.rulesByAgent[agentID] = rules
		for index := range rules {
			copied := rules[index]
			cache.ruleByKey[agentID+":"+strconv.Itoa(copied.ID)] = &copied
		}
	}
	return rules, nil
}

func (d Dependencies) cachedFilteredHTTPRule(ctx context.Context, agentID string, ruleID int, cache *cachedAgentHTTPRules) (service.HTTPRule, bool, error) {
	key := agentID + ":" + strconv.Itoa(ruleID)
	if cache != nil {
		if cached, ok := cache.ruleByKey[key]; ok {
			if cached == nil {
				return service.HTTPRule{}, false, nil
			}
			return *cached, true, nil
		}
	}
	rule, err := d.HTTPEntries.Get(ctx, agentID, ruleID)
	if err != nil {
		if errors.Is(err, service.ErrRuleNotFound) || errors.Is(err, service.ErrAgentNotFound) {
			if cache != nil {
				cache.ruleByKey[key] = nil
			}
			return service.HTTPRule{}, false, nil
		}
		return service.HTTPRule{}, false, err
	}
	filtered, err := d.filterHTTPRules(ctx, []service.HTTPRule{rule})
	if err != nil {
		return service.HTTPRule{}, false, err
	}
	if len(filtered) == 0 {
		if cache != nil {
			cache.ruleByKey[key] = nil
		}
		return service.HTTPRule{}, false, nil
	}
	if cache != nil {
		copied := filtered[0]
		cache.ruleByKey[key] = &copied
	}
	return filtered[0], true, nil
}

func pluginRulePublishedInstance(rule service.HTTPRule, instances map[string]service.PluginInstanceDetail) (service.PluginInstanceDetail, bool) {
	for _, backend := range rule.Backends {
		if backend.PluginProvider == nil {
			continue
		}
		instance, ok := instances[strings.TrimSpace(backend.PluginProvider.InstanceID)]
		if ok {
			return instance, true
		}
	}
	return service.PluginInstanceDetail{}, false
}

func pluginPublishedEntryFromRule(instanceID string, rule service.HTTPRule, accessible bool) pluginPublishedEntry {
	return pluginPublishedEntry{
		InstanceID:  strings.TrimSpace(instanceID),
		ServiceID:   rule.ID,
		AgentID:     rule.AgentID,
		FrontendURL: rule.FrontendURL,
		Enabled:     rule.Enabled,
		Accessible:  accessible,
	}
}

func pluginEntryReachable(instance service.PluginInstanceDetail, statuses []service.PluginAgentStatus, rule service.HTTPRule) bool {
	if !rule.Enabled {
		return false
	}
	agentID := strings.TrimSpace(rule.AgentID)
	if agentID == "" {
		return false
	}
	for _, status := range statuses {
		if strings.TrimSpace(status.InstanceID) == strings.TrimSpace(instance.ID) && strings.TrimSpace(status.AgentID) == agentID {
			return status.Available
		}
	}
	for _, target := range instance.Targets {
		if strings.TrimSpace(target) == agentID {
			return instance.DesiredEnabled && strings.EqualFold(strings.TrimSpace(instance.CurrentState), "active")
		}
	}
	return false
}

func (d Dependencies) resolveHTTPPluginPackage(r *http.Request, input pluginPackageSelection) (service.PluginPackageCandidate, string, error) {
	resolveCtx, cancel := pluginPackageResolutionContext(r.Context(), service.DefaultPluginPackageResolutionTimeout)
	defer cancel()
	source, err := d.MarketplaceService.Source(resolveCtx, input.SourceID)
	if err != nil {
		return service.PluginPackageCandidate{}, "", err
	}
	candidate, err := d.MarketplaceService.ResolvePackage(resolveCtx, input.SourceID, input.PluginID, input.Version, input.Digest)
	return candidate, source.Kind, err
}

func pluginPackageResolutionContext(requestCtx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = service.DefaultPluginPackageResolutionTimeout
	}
	return context.WithTimeout(context.WithoutCancel(requestCtx), timeout)
}

func decodeStrictPluginJSON(r *http.Request, target any) error {
	data, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
	if err != nil {
		return fmt.Errorf("%w: read JSON body: %v", service.ErrInvalidArgument, err)
	}
	if len(data) > 1<<20 {
		return fmt.Errorf("%w: JSON body exceeds 1 MiB", service.ErrInvalidArgument)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("%w: invalid JSON body: %v", service.ErrInvalidArgument, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("%w: multiple JSON values are forbidden", service.ErrInvalidArgument)
		}
		return fmt.Errorf("%w: invalid JSON body: %v", service.ErrInvalidArgument, err)
	}
	return nil
}

func pluginActorID(r *http.Request) string {
	actor, ok := actorFromRequest(r)
	if !ok {
		return "system.admin"
	}
	return actor.ID
}

func writePluginError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrPluginNotInstalled), errors.Is(err, service.ErrPluginInstanceNotFound), errors.Is(err, service.ErrMarketplaceSourceNotFound), errors.Is(err, service.ErrMarketplaceEntryNotFound), errors.Is(err, service.ErrRuleNotFound), errors.Is(err, service.ErrAgentNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrPluginPermissionConfirmation), errors.Is(err, service.ErrPluginRiskConfirmation), errors.Is(err, service.ErrPluginResourceAuthorization), errors.Is(err, service.ErrMutationPrincipalRequired):
		status = http.StatusForbidden
	case errors.Is(err, service.ErrPluginUninstallBlocked), errors.Is(err, storage.ErrQuotaExceeded), errors.Is(err, storage.ErrPluginDependencyConsumerInUse):
		status = http.StatusConflict
	case errors.Is(err, service.ErrMarketplaceSourceExists), errors.Is(err, storage.ErrPluginAlreadyInstalled), errors.Is(err, storage.ErrPluginConflict), errors.Is(err, storage.ErrOfficialPackageImmutable):
		status = http.StatusConflict
	case errors.Is(err, marketplace.ErrRefreshLeaseHeld):
		status = http.StatusConflict
	case errors.Is(err, marketplace.ErrSourceGenerationChanged):
		status = http.StatusConflict
	case errors.Is(err, authz.ErrForbidden), errors.Is(err, service.ErrPluginResourceAuthorization):
		status = http.StatusForbidden
	case errors.Is(err, marketplace.ErrInvalidSource), errors.Is(err, service.ErrInvalidArgument), errors.Is(err, authz.ErrInvalidInput):
		status = http.StatusBadRequest
	case errors.Is(err, storage.ErrPluginInstanceScope):
		status = http.StatusUnprocessableEntity
	default:
		var validation *plugins.ValidationError
		if errors.As(err, &validation) {
			status = http.StatusUnprocessableEntity
		}
	}
	message := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("[plugins] internal marketplace or plugin service error: %v", err)
		message = "internal marketplace or plugin service error"
	}
	writeJSON(w, status, errorPayload(message))
}
