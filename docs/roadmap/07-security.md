# Mejoras: Seguridad

## Situación actual

El hub tiene **cero autenticación**. Cualquiera con acceso de red puede crear contenedores Docker arbitrarios, consumir recursos del host, y acceder a cualquier sesión VNC. En una red corporativa esto es un riesgo alto.

---

## 1. Autenticación: API Keys (CRÍTICO — prioridad 1)

### Por qué es crítico

Sin auth:
- Cualquier proceso en la misma red puede crear contenedores
- Un bug en un test puede crear 1000 contenedores y satuar el host
- No hay auditoría de quién hizo qué

### Implementación mínima (1 día de trabajo)

```go
// middleware/auth.go
const headerAPIKey = "X-API-Key"

func APIKeyMiddleware(validKeys map[string]string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // Endpoints públicos (no requieren auth)
            if r.URL.Path == "/health" || r.URL.Path == "/version" {
                next.ServeHTTP(w, r)
                return
            }
            
            key := r.Header.Get(headerAPIKey)
            if key == "" {
                key = r.URL.Query().Get("api_key") // compatibilidad con herramientas que no soportan headers
            }
            
            name, ok := validKeys[key]
            if !ok {
                w.Header().Set("WWW-Authenticate", `ApiKey realm="docker-session"`)
                http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
                return
            }
            
            slog.InfoContext(r.Context(), "authenticated request",
                "caller", name,
                "path",   r.URL.Path,
                "method", r.Method,
            )
            next.ServeHTTP(w, r)
        })
    }
}
```

### Configuración

```bash
# Variables de entorno (no flags — las keys no deben estar en ps aux)
DOCKER_SESSION_API_KEYS="ds-ci-abc123:CI Pipeline,ds-qa-xyz789:QA Team"
```

### Uso desde los tests

```python
# Python / pytest
import requests
session = requests.post(
    "http://hub:4444/wd/hub/session",
    headers={"X-API-Key": os.environ["DOCKER_SESSION_KEY"]},
    json={"capabilities": {"browserName": "chrome"}}
)
```

```typescript
// Playwright
const browser = await chromium.connect(HUB_URL, {
    headers: {
        "X-API-Key": process.env.DOCKER_SESSION_KEY!,
    }
});
```

---

## 2. Resource limits por container (CRÍTICO — prioridad 2)

### Por qué es crítico

Chrome/Chromium puede consumir 2-4GB de RAM y 400% CPU sin límites. Sin límites, un test mal escrito puede tirar el host.

### Implementación

```go
// main.go — shellDockerClient.ContainerCreate
args := append(args,
    // CPU: máximo 1 core por container
    "--cpus", "1.0",
    
    // RAM: máximo 2GB, sin swap
    "--memory", "2g",
    "--memory-swap", "2g",
    
    // /dev/shm: Chrome requiere al menos 128MB (o usa --disable-dev-shm-usage)
    "--shm-size", "512m",
    
    // Procesos: previene fork bombs
    "--pids-limit", "512",
    
    // Sin privilegios extra
    "--security-opt", "no-new-privileges",
    
    // Usuario no-root (si la imagen lo soporta)
    "--user", "1000:1000",
)
```

### Configuración via flags

```bash
docker-session \
    -browser-cpu-limit 1.0 \
    -browser-memory-limit 2g \
    -browser-shm-size 512m \
    -browser-pids-limit 512
```

---

## 3. Network isolation

### Problema

Los containers de browser pueden:
1. Comunicarse entre sí (cross-session data leak)
2. Acceder al metadata service de cloud providers (AWS: 169.254.169.254)
3. Escanear la red interna

### Solución: Red dedicada + reglas

```bash
# Crear red dedicada para los browsers (una vez)
docker network create \
    --driver bridge \
    --internal \          # sin acceso a internet directo (opcional)
    --opt "com.docker.network.bridge.name"="br-browsers" \
    docker-session-browsers
```

```go
// main.go
args = append(args,
    "--network", "docker-session-browsers",
    
    // Deshabilitar comunicación entre containers de la misma red
    // (cada container está aislado de los demás)
)
```

**Nota:** `--internal` bloquea internet. Para tests que acceden a URLs externas, usar una red sin `--internal` pero con `--icc=false` (inter-container communication disabled).

---

## 4. Audit logging

Los equipos enterprise necesitan saber quién creó qué sesión y cuándo.

```go
type AuditEvent struct {
    Timestamp   time.Time `json:"ts"`
    EventType   string    `json:"event"`  // session.created, session.deleted, session.reaped
    SessionID   string    `json:"sessionId,omitempty"`
    Protocol    string    `json:"protocol,omitempty"`
    Caller      string    `json:"caller,omitempty"` // API key name
    RemoteAddr  string    `json:"remoteAddr"`
    SessionName string    `json:"sessionName,omitempty"`
    Group       string    `json:"group,omitempty"`
    ContainerID string    `json:"containerId,omitempty"`
}

// Escribir a audit.log (rotable con logrotate) o a un stream separado
auditLogger.Info("session created",
    "event",       "session.created",
    "sessionId",   sid,
    "protocol",    "selenium",
    "caller",      apiKeyName,
    "remoteAddr",  r.RemoteAddr,
    "containerId", containerID,
)
```

---

## 5. TLS / HTTPS

En producción, el hub DEBE estar detrás de HTTPS. Las opciones:

### Opción A: Detrás de nginx (recomendado)

```nginx
# nginx proxy terminando TLS
server {
    listen 443 ssl;
    ssl_certificate     /certs/hub.crt;
    ssl_certificate_key /certs/hub.key;
    
    location / {
        proxy_pass http://docker-session:4444;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
```

### Opción B: TLS nativo en el hub

```go
// main.go
if *tlsCert != "" && *tlsKey != "" {
    log.Fatal(http.ListenAndServeTLS(*listenAddr, *tlsCert, *tlsKey, mux))
} else {
    log.Fatal(http.ListenAndServe(*listenAddr, mux))
}
```

### Opción C: Auto-TLS con Let's Encrypt (para deployments públicos)

```go
// Usando golang.org/x/crypto/acme/autocert
m := autocert.Manager{
    Prompt:     autocert.AcceptTOS,
    HostPolicy: autocert.HostWhitelist("hub.midominio.com"),
    Cache:      autocert.DirCache("/certs"),
}
log.Fatal(http.Serve(m.Listener(), mux))
```

---

## 6. Validación de `browsers.json`

### Problema actual

Si `browsers.json` tiene `"image": ""` o le falta el campo `port`, el hub arranca sin error y luego falla con mensajes crípticos al crear la primera sesión.

### Validación al startup

```go
// config/validator.go
func Validate(cfg *Config) []error {
    var errs []error
    
    for version, pw := range cfg.Playwright {
        if pw.Image == "" {
            errs = append(errs, fmt.Errorf("playwright[%s]: image is required", version))
        }
        if pw.Port == "" {
            errs = append(errs, fmt.Errorf("playwright[%s]: port is required", version))
        }
        if _, err := strconv.Atoi(pw.Port); err != nil {
            errs = append(errs, fmt.Errorf("playwright[%s]: port must be numeric, got %q", version, pw.Port))
        }
        // Validar formato de versión (evitar path traversal en nombres de versión)
        if !isValidVersionString(version) {
            errs = append(errs, fmt.Errorf("playwright: invalid version string %q", version))
        }
    }
    
    return errs
}

func isValidVersionString(v string) bool {
    // Solo alfanumérico, puntos y guiones
    return regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.\-]*$`).MatchString(v)
}
```

```go
// main.go
cfg, err := config.Load(configPath)
if err != nil { log.Fatal(err) }

if errs := config.Validate(cfg); len(errs) > 0 {
    for _, e := range errs { log.Printf("[config] ERROR: %v", e) }
    log.Fatal("invalid browsers.json — fix errors above and restart")
}
```

---

## 7. Protección contra header injection

### Situación actual

`sanitiseHeaderValue` elimina caracteres de control. Bien.

### Gaps adicionales

```go
// proxy/session_meta.go — mejoras
func sanitiseHeaderValue(s string) string {
    // Normalización Unicode: previene homograph attacks
    // "аdmin" (а = U+0430 cirílico) vs "admin" (a = U+0061 latino)
    s = norm.NFC.String(s)
    
    var b strings.Builder
    b.Grow(min(len(s), maxHeaderLen*4))
    count := 0
    for _, r := range s {
        if unicode.IsControl(r) { continue }
        if count >= maxHeaderLen { break }
        b.WriteRune(r)
        count++
    }
    return b.String()
}
```

---

## 8. Checklist de seguridad por entorno

### Desarrollo local
- [ ] API keys no requeridas (--no-auth flag para dev)
- [ ] Resource limits no estrictos

### Staging
- [ ] API keys requeridas
- [ ] Resource limits habilitados
- [ ] Audit logging activado
- [ ] TLS habilitado (self-signed OK)

### Producción
- [ ] API keys con rotación periódica
- [ ] Resource limits estrictos (CPU, RAM, PIDs)
- [ ] Network isolation entre containers
- [ ] TLS con cert válido (Let's Encrypt o CA corporativa)
- [ ] Audit logging a sistema externo (no solo stdout)
- [ ] Image scanning en CI antes de deploy
- [ ] Docker socket montado con permisos mínimos (grupo docker, no root)
- [ ] Rotación de logs del hub (logrotate)
- [ ] Monitoreo de intentos de auth fallidos (alerta si > 10/min)

---

## Priorización

| Fix | Esfuerzo | Riesgo si no se hace |
|-----|----------|---------------------|
| API Key auth | 1 día | CRÍTICO — acceso no autorizado |
| Resource limits | 2h | CRÍTICO — resource exhaustion del host |
| Config validation | 2h | Alto — startup silenciosamente roto |
| Network isolation | 4h | Alto — cross-session access |
| Audit logging | 4h | Medio — sin trazabilidad |
| TLS | Variable | Medio — tráfico en claro en redes inseguras |
| Header normalization | 1h | Bajo — edge case |
