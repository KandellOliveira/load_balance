# Load Balance NGINX (toy Go load balancer)

Resumo curto
- Aplicação Go simples que atua como um balanceador de carga HTTP.
- Suporta estratégias: `round_robin`, `weighted`, `least_connections`.
- Recursos adicionais: health checks, circuito de proteção (OPEN/HALF-OPEN/CLOSED), métricas Prometheus e sticky sessions (Cookie, IP Hash, JWT claim).

**Desenho / Arquitetura**
- `main.go`: orquestra a aplicação — carrega `config.yaml`, cria backends, seleciona estratégia e expõe endpoints (`/` e `/metrics`).
- `server/backend.go`: representa cada backend, mantém contadores de conexões, estado de saúde e um circuito simples (falhas acumuladas -> OPEN, reconexão -> HALF-OPEN).
- `strategy/`: implementações de estratégias de balanceamento:
  - `roud_robin.go` — Round Robin
  - `weighted.go` — Weighted Round Robin (usa uma pool baseada em pesos)
  - `least_connections.go` — seleciona o backend com menos conexões ativas
- `config/config.go`: carrega `config.yaml` (strategy, sticky, servers).
- Health checker: goroutine periódica que verifica `/health` (ou `/`) para marcar backends Alive/Down.
- Métricas Prometheus: `requests_total`, `active_connections`, `backend_errors{backend}`, `response_time_seconds` disponíveis em `/metrics`.

Files-chave
- [main.go](main.go)
- [server/backend.go](server/backend.go)
- [config/config.go](config/config.go)
- [config.yaml](config.yaml)
- [docker-compose.yml](docker-compose.yml)

Configuração (config.yaml)
Exemplo fornecido em [config.yaml](config.yaml). Campos principais:
- `strategy`: `weighted`|`round_robin`|`least_connections`
- `sticky.type`: `cookie`, `ip`, ou `jwt`
- `sticky.cookie_name`: nome do cookie para sticky sessions
- `sticky.jwt_claim`: claim do JWT a usar para sticky mapping
- `servers`: lista de backends com `url` e `weight`

Como rodar (local)
Requisitos: Go (1.20+ recomendado), Docker (opcional, para backends de teste)

1) Subir backends de teste com Docker Compose:
```bash
docker-compose up -d
```

2) Rodar o balanceador:
```bash
go build -o lb .
./lb
```
Ou diretamente:
```bash
go run main.go
```

3) Endpoints úteis:
- Proxy: http://localhost:8080/
- Métricas Prometheus: http://localhost:8080/metrics

Como testar funcionalidades
- Testar distribuição básica:
  - Faça várias requisições `curl http://localhost:8080/` e observe respostas dos backends.
- Sticky Cookie:
  - Configure `sticky.type: cookie` em `config.yaml`, reinicie o LB.
  - Faça uma requisição e verifique que o cookie `LBSESSION` (ou o nome configurado) é retornado; requisições subsequentes com o mesmo cookie irão para o mesmo backend.
- IP Hash:
  - Configure `sticky.type: ip` e observe que clientes com o mesmo `RemoteAddr` tendem a ir para o mesmo backend.
- JWT Claim:
  - Configure `sticky.type: jwt` e `sticky.jwt_claim: sub`.
  - Envie um header `Authorization: Bearer <token>` onde `<token>` tenha o claim escolhido no payload (não há verificação de assinatura no código atual — somente decodifica o payload para o teste).
- Circuit Breaker / Falhas:
  - Pare um dos containers (`docker-compose stop server2`) e envie requisições; o health checker marcará o backend como down.
  - Se um backend retorna erros HTTP 5xx repetidos, o LB marca falha e abre o circuito (não encaminha até o período de retry).
- Métricas:
  - Acesse `http://localhost:8080/metrics` ou configure Prometheus para coletá-las.

Prometheus (exemplo de scrape config)
```yaml
scrape_configs:
  - job_name: 'lb'
    static_configs:
      - targets: ['host.docker.internal:8080']
```

Notas e limitações
- O circuito é intencionalmente simples: contador de falhas → OPEN por ~10s → HALF-OPEN → CLOSED ao sucesso.
- A extração do claim JWT não valida assinatura (apenas decodifica a parte payload); não use em produção sem validação.
- Ajuste thresholds, timeouts e política de retry conforme necessidade.

Próximos passos sugeridos
- Expor parâmetros (timeouts, thresholds) via `config.yaml`.
- Validar e verificar JWTs (com chaves públicas ou JWKS).
- Adicionar testes automatizados e integrações para as estratégias.

Se quiser, eu adiciono um README em inglês também ou gero exemplos de Prometheus + Grafana dashboards.
