package http

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayplan"
)

func (r *Runtime) registerHealth(s *Server) error {
	for _, routes := range s.routes {
		for _, e := range routes {
			p := e.rule.HealthCheck
			if p == nil || !e.rule.Enabled {
				continue
			}
			if err := p.Validate("http", len(e.rule.Backends)); err != nil {
				return err
			}
			if len(e.backends.order) != len(e.rule.Backends) {
				return fmt.Errorf("health check requires fixed HTTP targets")
			}
			e.health = &r.health
			for _, group := range e.backends.byID {
				for _, b := range group {
					if b.candidate.provider != nil || b.candidate.target == nil {
						return fmt.Errorf("health check cannot target a plugin backend")
					}
					target := *b.candidate.target
					target.User = nil
					target.RawQuery = ""
					target.Fragment = ""
					target.ForceQuery = false
					if p.Path != "" {
						path, _ := url.ParseRequestURI(p.Path)
						target.Path, target.RawPath = path.Path, path.RawPath
					}
					r.health.Add(e.rule.AgentID, e.rule.ID, e.rule.Revision, "http", b.index, *p, func(ctx context.Context) (int, error) {
						req, err := http.NewRequestWithContext(relayplan.WithActiveCheck(ctx), http.MethodGet, target.String(), nil)
						if err != nil {
							return 0, err
						}
						// Use the route's TLS, relay and egress policy. RoundTrip never follows
						// redirects or forwards private request headers to another origin.
						resp, err := e.transport.RoundTrip(req)
						if err != nil {
							return 0, err
						}
						resp.Body.Close()
						return resp.StatusCode, nil
					})
				}
			}
		}
	}
	return nil
}
