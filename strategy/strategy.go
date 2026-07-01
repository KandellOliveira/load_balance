package strategy

import "load_balance_nginx/server"

type LoadBalancerStrategy interface {
	NextServer() *server.Backend
}
