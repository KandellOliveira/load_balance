package strategy

import (
	"load_balance_nginx/server"
)

type LeastConnections struct {
	servers []*server.Backend
}

func NewLeastConnections(servers []*server.Backend) *LeastConnections {
	return &LeastConnections{
		servers: servers,
	}
}

func (l *LeastConnections) NextServer() *server.Backend {

	selected := l.servers[0]

	for _, s := range l.servers {
		if s.GetConnections() < selected.GetConnections() {
			selected = s
		}
	}

	return selected
}
