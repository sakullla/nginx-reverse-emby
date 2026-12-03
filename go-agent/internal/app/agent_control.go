package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulepki "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func CheckAgentControl(ctx context.Context, cfg Config) error {
	if cfg.AgentControlURL == "" {
		return errors.New("NRE_AGENT_CONTROL_URL is required for the Agent control check")
	}
	if err := cfg.ValidateAgentControl(); err != nil {
		return err
	}
	if err := pkicrypto.EnforceTransportFloor(cfg.DataDir, cfg.ControlTransportMode); err != nil {
		return err
	}
	store, err := modulepki.NewStore(cfg.DataDir)
	if err != nil {
		return err
	}
	return probeAgentControl(ctx, agentControlTLS(cfg, store), cfg.HTTPTransport, cfg.AgentToken)
}

func agentControlTLS(cfg Config, store *modulepki.Store) control.AgentTLS {
	return control.AgentTLS{
		Endpoint: cfg.AgentControlURL, Mode: cfg.ControlTransportMode,
		Trust: func() (model.PKISecuritySnapshot, error) {
			state, err := store.LoadSecuritySnapshot()
			return state.Snapshot, err
		},
		ClientCert: func(request *tls.CertificateRequestInfo) (*tls.Certificate, error) {
			var material tls.Config
			metadata, err := store.InstallTLSCertificate(remoteAgentPKIStorageIdentity, &material)
			if err != nil {
				return nil, fmt.Errorf("Agent control client credential: %w", err)
			}
			if material.GetClientCertificate == nil || metadata.Manifest.Expectation.AgentID != cfg.AgentID {
				return nil, errors.New("Agent control client credential does not match the configured Agent")
			}
			certificate, err := material.GetClientCertificate(request)
			if err != nil {
				return nil, err
			}
			if err := request.SupportsCertificate(certificate); err != nil {
				return nil, fmt.Errorf("Agent control generation %d: %w", metadata.Manifest.Credential.CAGeneration, err)
			}
			return certificate, nil
		},
	}
}

func probeAgentControl(ctx context.Context, transportTLS control.AgentTLS, transportConfig model.HTTPTransportConfig, token string) error {
	client := control.NewAgentControlClient(transportConfig, transportTLS.Config())
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, transportTLS.Endpoint+"/api/agent-control/check", nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-Agent-Token", token)
	reply, err := client.Do(request)
	if err != nil {
		return err
	}
	defer reply.Body.Close()
	if reply.StatusCode != http.StatusNoContent {
		return fmt.Errorf("Agent control credential verification returned %s", reply.Status)
	}
	return nil
}
