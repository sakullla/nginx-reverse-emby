package config

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

var hostLabel = regexp.MustCompile(`^[[:alnum:]](?:[[:alnum:]-]{0,61}[[:alnum:]])?$`)

func (c Config) ValidateAgentControl() error {
	mode, err := pkicrypto.ParseTransportMode(string(c.ControlTransportMode))
	if err != nil {
		return err
	}
	if c.AgentControlListen == "" && c.AgentControlHostname == "" && mode == pkicrypto.TransportCompat {
		return nil
	}
	_, port, err := net.SplitHostPort(c.AgentControlListen)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || number == 0 || c.AgentControlListen == c.ListenAddr {
		return errors.New("NRE_AGENT_CONTROL_LISTEN requires a distinct host:port address")
	}
	host := c.AgentControlHostname
	if net.ParseIP(host) != nil {
		return nil
	}
	if len(host) == 0 || len(host) > 253 {
		return errors.New("NRE_AGENT_CONTROL_HOSTNAME requires a DNS hostname or IP address")
	}
	for _, label := range strings.Split(host, ".") {
		if !hostLabel.MatchString(label) {
			return errors.New("NRE_AGENT_CONTROL_HOSTNAME requires a DNS hostname or IP address")
		}
	}
	return nil
}
