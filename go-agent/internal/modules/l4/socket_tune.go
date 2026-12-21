package l4

import (
	"net"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func tuneL4TCPConn(conn net.Conn) {
	model.TuneTCPConn(conn)
}
