package strategy

import (
	"load_balance_nginx/server"
	"sync/atomic"
)

type RoundRobin struct {
	servers []*server.Backend
	current uint64
}

func NewRoundRobin(servers []*server.Backend) *RoundRobin {
	return &RoundRobin{
		servers: servers,
	}
}

func (r *RoundRobin) NextServer() *server.Backend {
	next := atomic.AddUint64(&r.current, 1)
	return r.servers[(next-1)%uint64(len(r.servers))]
}
