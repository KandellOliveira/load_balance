package strategy

import "load_balance_nginx/server"

type WeightedRoundRobin struct {
	servers []*server.Backend
	current int
	pool    []*server.Backend
}

func NewWeightedRoundRobin(servers []*server.Backend) *WeightedRoundRobin {

	pool := make([]*server.Backend, 0)

	for _, s := range servers {
		for i := 0; i < s.Weight; i++ {
			pool = append(pool, s)
		}
	}

	return &WeightedRoundRobin{
		servers: servers,
		pool:    pool,
	}
}

func (w *WeightedRoundRobin) NextServer() *server.Backend {

	backend := w.pool[w.current]

	w.current++

	if w.current >= len(w.pool) {
		w.current = 0
	}

	return backend
}
