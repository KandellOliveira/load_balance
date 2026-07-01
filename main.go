package main

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"load_balance_nginx/config"
	"load_balance_nginx/server"
	"load_balance_nginx/strategy"
)

type StrategyType string

const (
	RoundRobin StrategyType = "round_robin"
	Weighted   StrategyType = "weighted"
	LeastConn  StrategyType = "least_connections"
)

var (
	requestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "requests_total", Help: "Total number of requests"},
		[]string{"code"},
	)
	activeConnections = prometheus.NewGauge(prometheus.GaugeOpts{Name: "active_connections", Help: "Active connections"})
	backendErrors    = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "backend_errors", Help: "Errors returned by backends"}, []string{"backend"})
	responseTime = prometheus.NewHistogram(prometheus.HistogramOpts{Name: "response_time_seconds", Help: "Response time in seconds"})
)

func init() {
	prometheus.MustRegister(requestsTotal, activeConnections, backendErrors, responseTime)
}

func main() {

	cfgPath := "config.yaml"
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		log.Printf("config.yaml not found, fallback to defaults")
	}

	var cfg *config.Config

	if c, err := config.LoadConfig(cfgPath); err == nil {
		cfg = c
	}

	// build backends
	var backends []*server.Backend

	if cfg != nil && len(cfg.Servers) > 0 {
		for _, s := range cfg.Servers {
			u, err := url.Parse(s.URL)
			if err != nil {
				log.Fatalf("invalid backend url: %v", err)
			}
			b := &server.Backend{URL: u, Weight: s.Weight, Alive: true}
			backends = append(backends, b)
		}
	} else {
		backends = []*server.Backend{
			mustBackend("http://localhost:8001", 5),
			mustBackend("http://localhost:8002", 3),
			mustBackend("http://localhost:8003", 1),
		}
	}

	// choose strategy
	var lb strategy.LoadBalancerStrategy

	strat := LeastConn
	if cfg != nil {
		switch strings.ToLower(cfg.Strategy) {
		case "weighted":
			strat = Weighted
		case "round_robin":
			strat = RoundRobin
		case "least_connections":
			strat = LeastConn
		}
	}

	lb = createStrategy(strat, backends)

	// sticky session map
	stickyMap := sync.Map{}
	stickyType := ""
	cookieName := "LBSESSION"
	jwtClaim := "sub"

	if cfg != nil {
		stickyType = cfg.Sticky.Type
		if cfg.Sticky.Cookie != "" {
			cookieName = cfg.Sticky.Cookie
		}
		if cfg.Sticky.JWTClaim != "" {
			jwtClaim = cfg.Sticky.JWTClaim
		}
	}

	// start health checker
	go healthChecker(backends)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {

		start := time.Now()
		activeConnections.Inc()
		defer activeConnections.Dec()

		requestsTotal.WithLabelValues("").Inc()

		var selected *server.Backend

		// attempt sticky selection
		switch strings.ToLower(stickyType) {
		case "cookie":
			if c, err := r.Cookie(cookieName); err == nil {
				if v, ok := stickyMap.Load(c.Value); ok {
					if b, ok2 := v.(*server.Backend); ok2 && b.IsAvailable() {
						selected = b
					}
				}
			}
		case "ip":
			ip := r.RemoteAddr
			h := sha1.Sum([]byte(ip))
			idx := int(h[0]) % len(backends)
			if backends[idx].IsAvailable() {
				selected = backends[idx]
			}
		case "jwt":
			auth := r.Header.Get("Authorization")
			if strings.HasPrefix(auth, "Bearer ") {
				token := strings.TrimPrefix(auth, "Bearer ")
				if key := jwtClaimKey(token, jwtClaim); key != "" {
					if v, ok := stickyMap.Load(key); ok {
						if b, ok2 := v.(*server.Backend); ok2 && b.IsAvailable() {
							selected = b
						}
					}
				}
			}
		}

		// fall back to strategy selection
		if selected == nil {
			// try up to N times to find available backend
			for i := 0; i < len(backends); i++ {
				b := lb.NextServer()
				if b.IsAvailable() {
					selected = b
					break
				}
			}
		}

		if selected == nil {
			http.Error(w, "no backend available", http.StatusServiceUnavailable)
			requestsTotal.WithLabelValues("503").Inc()
			return
		}

		// set sticky mapping if needed
		if stickyType == "cookie" {
			// create session id from url + timestamp
			sid := fmt.Sprintf("%x", sha1.Sum([]byte(selected.URL.String()+time.Now().String())))
			stickyMap.Store(sid, selected)
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: sid, Path: "/"})
		}

		selected.IncrementConnections()
		defer selected.DecrementConnections()

		proxy := httputil.NewSingleHostReverseProxy(selected.URL)

		proxy.ModifyResponse = func(resp *http.Response) error {
			// mark success or failure
			if resp.StatusCode >= 500 {
				backendErrors.WithLabelValues(selected.URL.String()).Inc()
				selected.MarkFailure()
				requestsTotal.WithLabelValues(fmt.Sprintf("%d", resp.StatusCode)).Inc()
			} else {
				selected.MarkSuccess()
				requestsTotal.WithLabelValues(fmt.Sprintf("%d", resp.StatusCode)).Inc()
			}
			responseTime.Observe(time.Since(start).Seconds())
			return nil
		}

		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			backendErrors.WithLabelValues(selected.URL.String()).Inc()
			selected.MarkFailure()
			http.Error(w, "backend error", http.StatusBadGateway)
		}

		proxy.ServeHTTP(w, r)
	})

	// prometheus endpoint
	http.Handle("/metrics", promhttp.Handler())

	log.Println("Load Balancer running on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func createStrategy(
	strategyType StrategyType,
	servers []*server.Backend,
) strategy.LoadBalancerStrategy {

	switch strategyType {

	case RoundRobin:
		return strategy.NewRoundRobin(servers)

	case Weighted:
		return strategy.NewWeightedRoundRobin(servers)

	case LeastConn:
		return strategy.NewLeastConnections(servers)

	default:
		panic("invalid strategy")
	}
}

func mustBackend(rawURL string, weight int) *server.Backend {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}

	return &server.Backend{URL: u, Weight: weight, Alive: true}
}

func healthChecker(backends []*server.Backend) {
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		for _, b := range backends {
			go func(b *server.Backend) {
				healthURL := b.URL.String()
				// try /health first
				resp, err := client.Get(healthURL + "/health")
				if err != nil || resp.StatusCode >= 500 {
					// try root
					resp2, err2 := client.Get(healthURL)
					if err2 != nil || resp2.StatusCode >= 500 {
						b.SetAlive(false)
						return
					}
					b.SetAlive(true)
					return
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				b.SetAlive(true)
			}(b)
		}
		time.Sleep(5 * time.Second)
	}
}

func jwtClaimKey(token, claim string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payload := parts[1]
	// add padding
	switch len(payload) % 4 {
	case 2:
		payload += "=="
	case 3:
		payload += "="
	}
	raw, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	if v, ok := m[claim]; ok {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

