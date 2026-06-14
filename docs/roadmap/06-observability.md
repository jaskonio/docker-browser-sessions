# Mejoras: Observabilidad

## Situación actual

El hub solo usa `log.Printf`. No hay métricas, no hay trazas, no hay niveles de log. Un operador que quiere saber "¿cuántas sesiones fallaron en la última hora?" no tiene respuesta.

---

## 1. Structured logging

### Por qué importa

Con `log.Printf` no se puede:
- Filtrar logs por session ID
- Agregar logs por protocolo en Kibana/Loki
- Detectar errores automáticamente (sin parsing de texto)

### Propuesta: `slog` (Go 1.21+, ya en Go 1.25)

```go
// main.go — inicializar structured logger
logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
    Level: logLevel, // configurable via -log-level flag
}))
slog.SetDefault(logger)
```

**Antes:**
```go
log.Printf("[playwright] new connection request version=%s remote=%s", version, r.RemoteAddr)
```

**Después:**
```go
slog.Info("new connection",
    "protocol", "playwright",
    "version", version,
    "remote", r.RemoteAddr,
)
```

**Output JSON (parseable por Loki, Elastic, Datadog):**
```json
{
    "time": "2025-06-14T10:00:00Z",
    "level": "INFO",
    "msg": "new connection",
    "protocol": "playwright",
    "version": "1.60.0-vnc",
    "remote": "172.18.0.1:54321"
}
```

### Correlation IDs

```go
// Cada request recibe un ID único para correlacionar todos sus logs
func withRequestID(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        reqID := r.Header.Get("X-Request-ID")
        if reqID == "" {
            reqID = uuid.New().String()[:8]
        }
        ctx := context.WithValue(r.Context(), requestIDKey, reqID)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}

// En los handlers:
slog.InfoContext(r.Context(), "session created",
    "requestId", requestIDFrom(r.Context()),
    "sessionId", sid,
    "protocol",  "selenium",
    "container", containerID[:12],
)
```

### Niveles de log configurables

```
-log-level debug|info|warn|error   (default: info)
```

En producción: `info`. Al debuggear un problema: `-log-level debug` → logs de cada frame WS, cada probe de startup.

---

## 2. Métricas Prometheus

### Endpoint

```
GET /metrics  → Prometheus text format
```

### Métricas clave

```go
// proxy/metrics.go
var (
    // Sesiones activas
    activeSessions = prometheus.NewGaugeVec(prometheus.GaugeOpts{
        Name: "docker_session_active_sessions",
        Help: "Number of currently active browser sessions",
    }, []string{"protocol"})

    // Cola
    queueDepth = prometheus.NewGaugeVec(prometheus.GaugeOpts{
        Name: "docker_session_queue_depth",
        Help: "Current queue depth",
    }, []string{"protocol", "state"}) // state: pending, used

    // Latencia de startup de container
    containerStartDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
        Name:    "docker_session_container_start_seconds",
        Help:    "Container startup duration",
        Buckets: []float64{1, 2, 5, 10, 15, 30},
    }, []string{"protocol", "status"}) // status: success, failure

    // Duración de sesiones
    sessionDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
        Name:    "docker_session_duration_seconds",
        Help:    "Session total duration",
        Buckets: []float64{10, 30, 60, 120, 300, 600, 1800},
    }, []string{"protocol", "end_reason"}) // end_reason: client_close, idle_reap, error

    // Errores
    sessionErrors = prometheus.NewCounterVec(prometheus.CounterOpts{
        Name: "docker_session_errors_total",
        Help: "Total session errors by type",
    }, []string{"protocol", "error_type"})

    // Docker operations
    dockerOpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
        Name:    "docker_session_docker_op_seconds",
        Help:    "Docker operation duration",
        Buckets: []float64{0.1, 0.5, 1, 2, 5},
    }, []string{"operation"}) // operation: create, start, inspect, stop, remove

    // VNC throughput
    vncBytesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
        Name: "docker_session_vnc_bytes_total",
        Help: "VNC proxy bytes transferred",
    }, []string{"direction"}) // direction: client_to_server, server_to_client
)
```

### Uso en el código

```go
// service/playwright.go — medir startup
timer := prometheus.NewTimer(containerStartDuration.WithLabelValues("playwright", ""))
svc, err := p.startContainer(ctx)
if err != nil {
    timer.ObserveDuration() // registra con label status="failure"
    sessionErrors.WithLabelValues("playwright", "container_start").Inc()
    return nil, err
}
timer.ObserveDuration()
activeSessions.WithLabelValues("playwright").Inc()
```

### Grafana dashboard

Con estas métricas se pueden crear los dashboards que QA necesita:

```
Panel 1: Sesiones activas (gauge por protocolo)
Panel 2: Cola pendiente (line chart, alertar si > 10)
Panel 3: Startup latency p50/p95/p99 (histogram)
Panel 4: Error rate (counter, alertar si > 5%)
Panel 5: Session duration distribution (heatmap)
Panel 6: Docker operation timing (bar chart)
```

---

## 3. Alertas recomendadas

```yaml
# prometheus/alerts.yml
groups:
  - name: docker-session
    rules:
      - alert: QueueSaturated
        expr: docker_session_queue_depth{state="pending"} > 10
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "Queue has {{ $value }} pending requests for 2+ minutes"

      - alert: HighErrorRate
        expr: rate(docker_session_errors_total[5m]) > 0.1
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Error rate {{ $value }}/s — check container startup"

      - alert: SlowContainerStartup
        expr: histogram_quantile(0.95, docker_session_container_start_seconds_bucket) > 20
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "P95 startup time is {{ $value }}s (threshold: 20s)"

      - alert: NoActiveSessions
        expr: docker_session_active_sessions == 0
        for: 30m
        labels:
          severity: info
        annotations:
          summary: "No active sessions for 30 minutes — hub may be idle or stuck"
```

---

## 4. Distributed Tracing (OpenTelemetry)

Para equipos que ya tienen Jaeger o Tempo en su stack.

```go
// main.go — inicializar OTel
tp, err := initTracer("docker-session", exporterURL)
otel.SetTracerProvider(tp)

// proxy/selenium.go — span para sesión completa
tracer := otel.Tracer("docker-session/selenium")
ctx, span := tracer.Start(r.Context(), "selenium.create_session",
    trace.WithAttributes(
        attribute.String("browser.name", browserName),
        attribute.String("session.group", sessionGroup),
    ),
)
defer span.End()

// Sub-span para startup de container
_, startSpan := tracer.Start(ctx, "docker.container_start")
svc, err := starter.StartWithCancel(ctx)
startSpan.End()
```

**Trace visualizada:**
```
selenium.create_session (total: 8.2s)
├── docker.container_create (0.3s)
├── docker.container_start (0.1s)
├── docker.container_inspect (0.05s)
├── selenium.wait_ready (7.5s)  ← bottleneck visible
└── session.register (0.01s)
```

---

## 5. Session diagnostics API

```
GET /session/{id}/diagnostics
→ {
    "session": {...},
    "container": {
        "id": "abc123",
        "state": "running",
        "startedAt": "2025-06-14T10:00:00Z",
        "cpu": "45%",
        "memory": "1.2GB / 2GB"
    },
    "connectivity": {
        "hubToContainer": "ok",
        "vncReachable": true,
        "lastPing": "2025-06-14T10:05:30Z"
    },
    "activity": {
        "lastActivity": "2025-06-14T10:05:28Z",
        "idleFor": "2s",
        "willReapAt": "2025-06-14T10:10:28Z"
    }
}
```

---

## 6. Filtros en `/sessions`

**Actual:** `GET /sessions` devuelve todo, sin filtros.

**Propuesto:**

```
GET /sessions?protocol=playwright
GET /sessions?group=ci-pipeline
GET /sessions?sort=lastActivity&order=asc
GET /sessions?idle_gt=300       → sesiones idle > 5 minutos
GET /sessions?since=2025-06-14  → sesiones creadas después de esta fecha
```

**Implementación:**

```go
// proxy/sessions.go
func NewSessionsHandler(sessions *session.Map) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        protocol := r.URL.Query().Get("protocol")
        group    := r.URL.Query().Get("group")
        
        var result []sessionInfo
        sessions.Each(func(id string, s *session.Session) {
            if protocol != "" && string(s.Protocol) != protocol { return }
            if group != "" && s.Group != group { return }
            result = append(result, toSessionInfo(id, s))
        })
        
        // Sort
        sort := r.URL.Query().Get("sort")
        // ... ordenar por lastActivity, name, etc.
        
        json.NewEncoder(w).Encode(result)
    }
}
```

---

## Resumen: stack de observabilidad recomendado

```
docker-session → Prometheus → Grafana
                            → Alertmanager → Slack/PagerDuty

docker-session → Loki (JSON logs) → Grafana
docker-session → Tempo (OTel traces) → Grafana

# Stack completo self-hosted:
docker compose --profile observability up
# Incluye: prometheus + grafana + loki + tempo + alertmanager
```

### docker-compose.yml (profile observability)

```yaml
  prometheus:
    image: prom/prometheus:latest
    profiles: ["observability"]
    volumes:
      - ./observability/prometheus.yml:/etc/prometheus/prometheus.yml
    ports:
      - "9090:9090"

  grafana:
    image: grafana/grafana:latest
    profiles: ["observability"]
    volumes:
      - ./observability/dashboards:/etc/grafana/provisioning/dashboards
    ports:
      - "3000:3000"

  loki:
    image: grafana/loki:latest
    profiles: ["observability"]
    ports:
      - "3100:3100"
```
