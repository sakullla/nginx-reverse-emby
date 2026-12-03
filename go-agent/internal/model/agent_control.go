package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func (c *Config) LoadAgentControlEnv() error {
	mode, err := pkicrypto.ParseTransportMode(strings.TrimSpace(os.Getenv("NRE_CONTROL_TRANSPORT_MODE")))
	if err != nil {
		return fmt.Errorf("NRE_CONTROL_TRANSPORT_MODE: %w", err)
	}
	c.ControlTransportMode = mode
	c.AgentControlURL = strings.TrimRight(strings.TrimSpace(os.Getenv("NRE_AGENT_CONTROL_URL")), "/")
	c.AgentControlCASHA256 = strings.TrimSpace(os.Getenv("NRE_AGENT_CONTROL_CA_SHA256"))
	return c.ValidateAgentControl()
}

func (c Config) ValidateAgentControl() error {
	mode, err := pkicrypto.ParseTransportMode(string(c.ControlTransportMode))
	if err != nil {
		return err
	}
	if c.AgentControlURL == "" && c.AgentControlCASHA256 == "" && mode == pkicrypto.TransportCompat {
		return nil
	}
	endpoint, err := url.Parse(c.AgentControlURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil ||
		endpoint.Path != "" || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" {
		return errors.New("NRE_AGENT_CONTROL_URL requires an HTTPS origin with no path, query, or credentials")
	}
	fingerprint, err := hex.DecodeString(c.AgentControlCASHA256)
	if err != nil || len(fingerprint) != sha256.Size {
		return errors.New("NRE_AGENT_CONTROL_CA_SHA256 requires the SHA-256 fingerprint of the bootstrap CA certificate")
	}
	return nil
}
