//go:build !linux

package l4

import "github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"

func (s *Server) runUDPReadLoop(conn udpListener, rule model.L4Rule) {
	s.runUDPSingleReadLoop(conn, rule)
}
