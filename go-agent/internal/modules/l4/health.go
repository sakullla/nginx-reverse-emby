package l4

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayplan"
)

func (s *Server) registerHealth(rules []model.L4Rule) error {
	for _, rule := range rules {
		p := rule.HealthCheck
		if p == nil || !rule.Enabled {
			continue
		}
		if err := p.Validate(strings.ToLower(rule.Protocol), len(rule.Backends)); err != nil {
			return err
		}
		if rule.ListenMode == "proxy" || (rule.ListenPortEnd > rule.ListenPort && rule.BackendPortMode != "fixed") {
			return fmt.Errorf("TCP health checks require fixed destination ports")
		}
		for i, b := range rule.Backends {
			addr := net.JoinHostPort(b.Host, strconv.Itoa(b.Port))
			s.health.Add(rule.AgentID, rule.ID, rule.Revision, "tcp", i, *p, func(ctx context.Context) (int, error) {
				var c net.Conn
				var err error
				if ruleUsesRelay(rule) {
					c, err = s.dialRelayPathContext(relayplan.WithActiveCheck(ctx), "tcp", addr, rule, relay.DialOptions{})
				} else {
					c, err = s.dialTCPLocalEgressContext(ctx, rule, addr)
				}
				if err != nil {
					return 0, err
				}
				c.Close()
				return 0, nil
			})
		}
	}
	return nil
}
