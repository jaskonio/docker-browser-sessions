# Mejoras: Plataforma QA

> Este es el documento más importante. Describe qué necesita un equipo de QA para usar docker-session como su plataforma de browser automation, comparando con BrowserStack, Selenoid y Moon.

---

## Análisis comparativo

| Feature | docker-session (hoy) | Selenoid | Moon | BrowserStack |
|---------|---------------------|----------|------|-------------|
| Selenium support | ✅ | ✅ | ✅ | ✅ |
| Playwright support | ✅ | ❌ | ✅ | ✅ |
| Live VNC view | ✅ | ✅ | ✅ | ✅ |
| Session recording | ❌ | ✅ | ✅ | ✅ |
| REST API management | Parcial | ✅ | ✅ | ✅ |
| Autenticación | ❌ | ❌ | ✅ | ✅ |
| Multi-tenant / RBAC | ❌ | ❌ | ✅ | ✅ |
| Métricas (Prometheus) | ❌ | ✅ | ✅ | ✅ |
| Session logs export | ❌ | ✅ | ✅ | ✅ |
| Screenshot on demand | ❌ | ✅ | ✅ | ✅ |
| Test annotations | ❌ | ✅ | ✅ | ✅ |
| Parallel queue mgmt | ✅ básico | ✅ | ✅ | ✅ |
| CI/CD native integr. | ❌ | ✅ | ✅ | ✅ |
| Resource limits | ❌ | ✅ | ✅ | N/A |
| Self-hosted | ✅ | ✅ | ✅ | ❌ |
| Sin licencia / costo | ✅ | ✅ | Freemium | Pago |

---

## 1. API REST completa para gestión de sesiones

### Estado actual
Solo `GET /sessions` existe. No hay endpoints de gestión.

### Propuesta

```
GET    /sessions                     → lista todas las sesiones
GET    /sessions?protocol=playwright → filtro por protocolo
GET    /sessions?group=ci-pipeline   → filtro por grupo
GET    /session/{id}                 → detalle de una sesión
DELETE /session/{id}                 → forzar cierre
PATCH  /session/{id}                 → actualizar nombre/grupo/tags
GET    /session/{id}/logs            → stdout/stderr del contenedor
GET    /session/{id}/screenshot      → screenshot PNG (Selenium)
POST   /session/{id}/annotate        → anotar con pass/fail/test-name
```

### Implementación `/session/{id}/logs`

```go
// proxy/session_logs.go
func NewSessionLogsHandler(sessions *session.Map, client service.DockerClient) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        id := extractSessionIDFromPath(r.URL.Path)
        sess, ok := sessions.Get(id)
        if !ok {
            http.Error(w, "session not found", http.StatusNotFound)
            return
        }
        
        logs, err := client.ContainerLogs(r.Context(), sess.ContainerID)
        if err != nil {
            http.Error(w, err.Error(), http.StatusInternalServerError)
            return
        }
        defer logs.Close()
        
        w.Header().Set("Content-Type", "text/plain")
        io.Copy(w, logs)
    }
}
```

---

## 2. Session recording (VNC video)

Esta es la feature más solicitada por equipos QA. Ver qué pasó en un test fallido sin reproducirlo.

### Opción A: ffmpeg recording en el contenedor VNC

El contenedor `playwright-vnc` ya tiene acceso a `$DISPLAY`. Agregar recording con ffmpeg:

```dockerfile
# images/playwright-vnc/Dockerfile
RUN apt-get install -y ffmpeg

# entrypoint.sh: si RECORD=true, iniciar ffmpeg
if [ "${RECORD:-false}" = "true" ]; then
    ffmpeg -f x11grab -r 15 -i "$DISPLAY" \
           -vcodec libx264 -preset ultrafast \
           "/recordings/session-${SESSION_ID}.mp4" &
    FFMPEG_PID=$!
fi
```

### Opción B: VNC pump recording en el hub

El hub puede grabar los frames RFB que pasan por el proxy VNC:

```go
// proxy/vnc_recorder.go
type Recorder struct {
    sessionID string
    file      *os.File
    mu        sync.Mutex
}

func (r *Recorder) WriteFrame(data []byte, ts time.Time) {
    r.mu.Lock()
    defer r.mu.Unlock()
    // Format: [timestamp 8 bytes][length 4 bytes][data N bytes]
    binary.Write(r.file, binary.BigEndian, ts.UnixNano())
    binary.Write(r.file, binary.BigEndian, uint32(len(data)))
    r.file.Write(data)
}
```

### Configuración

```json
// browsers.json (extensión)
"1.60.0-vnc": {
    "image": "docker-session/playwright-vnc:1.60.0",
    "record": true,
    "record_format": "mp4",
    "record_path": "/var/recordings"
}
```

### API de recordings

```
GET  /session/{id}/recording    → descarga el video MP4
GET  /recordings                → lista todos los recordings disponibles
DELETE /recordings/{id}         → borrar un recording
```

---

## 3. Anotaciones de test (pass/fail/test name)

Los equipos QA necesitan marcar qué pasó en cada sesión para analytics.

### Headers extendidos

```
X-Session-Name:  mi-test-de-checkout
X-Session-Group: suite-regresion-v2
X-Test-Status:   passed | failed | skipped
X-Build-ID:      ci-build-20250614-abc123
X-PR-Number:     PR-456
```

### Endpoint de anotación mid-session

```
POST /session/{id}/annotate
Content-Type: application/json

{
    "status": "failed",
    "testName": "checkout-flow-with-coupon",
    "buildId": "gh-actions-run-12345",
    "errorMessage": "Element #submit-btn not found after 30s"
}
```

### Dashboard de resultados

```
GET /reports?group=suite-regresion&since=2025-06-01
→ {
    "total": 150,
    "passed": 142,
    "failed": 8,
    "passRate": 0.947,
    "avgDuration": "4m32s",
    "p95Duration": "8m15s",
    "flakiest": [...]
}
```

---

## 4. Autenticación: API Keys

Sin auth, cualquiera en la red puede crear containers. Inaceptable en producción.

### Implementación mínima

```go
// proxy/auth.go
type APIKeyMiddleware struct {
    validKeys map[string]APIKeyInfo
}

type APIKeyInfo struct {
    Name          string
    MaxSessions   int
    AllowedGroups []string
}

func (m *APIKeyMiddleware) Wrap(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Aceptar header o query param para compatibilidad
        key := r.Header.Get("X-API-Key")
        if key == "" {
            key = r.URL.Query().Get("api_key")
        }
        
        info, ok := m.validKeys[key]
        if !ok {
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        }
        
        // Inyectar info del caller en el context para logging y quotas
        ctx := context.WithValue(r.Context(), apiKeyContextKey, info)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

### Configuración de API keys

```yaml
# api-keys.yaml (montado como secret en K8s)
keys:
  - key: "ds-ci-pipeline-abc123"
    name: "CI Pipeline"
    maxSessions: 20
    allowedGroups: ["ci", "staging"]
  - key: "ds-qa-team-xyz789"
    name: "QA Team"
    maxSessions: 10
    allowedGroups: ["qa", "regression"]
  - key: "ds-admin-secret"
    name: "Admin"
    maxSessions: -1  # sin límite
    allowedGroups: ["*"]  # todos los grupos
```

---

## 5. Gestión de versiones de browsers

### Problema actual

El `browsers.json` es manual y estático. Para agregar Playwright 1.61.0 hay que:
1. Build de la imagen
2. Editar `browsers.json`
3. Reiniciar el hub

### Estado del arte (2025)

Playwright publica nuevas versiones cada 2-3 semanas. Selenium tiene versiones mensuales. Las plataformas como BrowserStack tienen 2000+ combinaciones.

### Propuesta: versiones auto-descubribles

```go
// config/registry.go
type RegistryDiscoverer struct {
    registryURL string
}

// Consulta el registry de Docker para listar versiones disponibles
func (r *RegistryDiscoverer) ListPlaywrightVersions(ctx context.Context) ([]string, error) {
    // GET https://mcr.microsoft.com/v2/playwright/tags/list
    // Filtra tags con formato "v{version}-noble"
}
```

### API de versiones disponibles

```
GET /browsers
→ {
    "playwright": {
        "available": ["1.60.0", "1.61.0"],
        "configured": ["1.60.0", "1.60.0-vnc"],
        "latest": "1.61.0"
    },
    "selenium": {
        "available": ["chrome/120.0", "chrome/121.0", "firefox/121.0"],
        "configured": ["chrome/120.0"]
    }
}
```

---

## 6. Scheduling y cola de prioridades

### Problema actual

Todos los requests entran a la misma cola con el mismo peso. En un equipo QA con CI/CD:
- Los tests del PR que aprietan un deadline son más urgentes
- Los nightly regression runs pueden esperar
- Los tests manuales de un desarrollador no deben bloquear CI

### Propuesta: Priority Queue

```go
// protect/priority_queue.go
type Priority int

const (
    PriorityLow    Priority = 0  // nightly runs, non-blocking
    PriorityNormal Priority = 1  // default
    PriorityHigh   Priority = 2  // PR gating tests
    PriorityCritical Priority = 3 // prod verification
)
```

**Header de prioridad:**
```
X-Session-Priority: high
```

**Implementación:** Min-heap con goroutines + condition variable para dequeue por prioridad.

---

## 7. Resource limits por container

**Problema actual:** Un container puede usar toda la CPU del host.

```go
// main.go - shellDockerClient.ContainerCreate
func (c *shellDockerClient) ContainerCreate(ctx context.Context, cfg ContainerConfig, host HostConfig, name string) (ContainerCreateResponse, error) {
    args := []string{"create"}
    
    // Resource limits (configurables via flag)
    args = append(args,
        "--cpus", c.cpuLimit,         // e.g., "1.0"
        "--memory", c.memoryLimit,     // e.g., "2g"
        "--memory-swap", c.memoryLimit, // no swap
        "--pids-limit", "512",         // max procesos
        "--shm-size", "256m",          // /dev/shm para Chrome
    )
    
    // Aislamiento de red (contenedores no se comunican entre sí)
    if c.networkIsolation {
        args = append(args, "--network", "docker-session-browsers")
    }
    ...
}
```

**Flags nuevos:**
```
-browser-cpu-limit    float   CPU limit por container (default: 1.0)
-browser-memory-limit string  Memory limit por container (default: 2g)
-browser-network      string  Docker network para los browsers
```

---

## 8. Session prewarming (warm pool)

**Concepto:** Mantener N contenedores pre-iniciados y listos para aceptar conexiones. La primera sesión obtiene un contenedor inmediatamente en vez de esperar el startup.

```
Warm pool: [Container1-ready][Container2-ready][Container3-starting]
                    ↓
Request →  [Container1 asignado] → sesión inmediata (<100ms)
           [Container3 listo] → vuelve al pool
           [Container4 arranca] → se agrega al pool
```

**Implementación:**
```go
// service/warmpool.go
type WarmPool struct {
    target   int
    ready    chan *WarmContainer
    starter  Starter
    mu       sync.Mutex
    stopping bool
}

func (p *WarmPool) Acquire(ctx context.Context) (*StartedService, error) {
    select {
    case c := <-p.ready:
        go p.refill() // reponer uno
        return c.svc, nil
    case <-ctx.Done():
        return nil, ctx.Err()
    case <-time.After(p.coldStartTimeout):
        return p.starter.StartWithCancel(ctx) // cold start fallback
    }
}
```

**Configuración:**
```
-selenium-warm-pool  2   # mantener 2 Chrome listos
-playwright-warm-pool 1  # mantener 1 Playwright listo
```

**Beneficio:** Latencia de creación de sesión < 100ms vs 5-15s actual.

---

## 9. Integración con herramientas de QA

### 9.1 Allure Report integration

Allure es el estándar de facto para reportes de test en equipos QA enterprise.

```
POST /session/{id}/allure-attachment
→ sube screenshots/logs al servidor Allure configurado
```

### 9.2 Jira / Azure DevOps linking

```
X-Jira-Issue: QA-1234      → linking de sesión a ticket
X-Azure-TestRun: TR-5678   → linking a Azure DevOps test run
```

### 9.3 Slack/Teams notifications

```go
// notifications/slack.go
// Notifica cuando una sesión falla con status "failed" en la anotación
func (n *SlackNotifier) OnSessionFailed(sess *session.Session) {
    payload := SlackMessage{
        Text: fmt.Sprintf(
            "❌ Test fallido: *%s* (grupo: %s)\nSesión: %s\nDuración: %s",
            sess.Name, sess.Group, sess.ID[:8],
            time.Since(sess.StartTime).Round(time.Second),
        ),
        Attachments: []SlackAttachment{{
            Color: "#FF0000",
            Fields: []SlackField{
                {Title: "Container", Value: sess.ContainerID[:12]},
                {Title: "Build", Value: sess.BuildID},
            },
        }},
    }
    n.Send(payload)
}
```

---

## Roadmap de features QA

### Q1 (crítico para adopción)
- [ ] API Key authentication
- [ ] Resource limits por container
- [ ] `GET /session/{id}/logs`
- [ ] `POST /session/{id}/annotate`
- [ ] `DELETE /session/{id}` con drain graceful
- [ ] Filtros en `GET /sessions`

### Q2 (diferenciador vs Selenoid)
- [ ] Session recording (MP4)
- [ ] Priority queue
- [ ] Session prewarming
- [ ] `GET /browsers` con versiones disponibles

### Q3 (paridad con Moon)
- [ ] Multi-tenant con API keys + quotas
- [ ] Dashboard de analytics (pass rate, duración, flakiness)
- [ ] Allure Report integration
- [ ] Config hot-reload

### Q4 (liderazgo de mercado)
- [ ] Auto-discovery de versiones de browsers desde registries
- [ ] AI-assisted failure classification
- [ ] Visual regression testing integration
- [ ] Kubernetes native operator
