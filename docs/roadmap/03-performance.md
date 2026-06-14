# Mejoras: Performance

## Situación actual

La arquitectura básica es correcta. Los fixes de Round 2 (proxy cacheado, atomic lastActivity, skipHeaders package-level) eliminaron los bottlenecks más obvios. Lo que queda es optimización bajo carga.

---

## 1. Image pre-pulling paralelo

**Problema:** La primera sesión con cualquier imagen tarda 30-120 segundos en hacer `docker pull`. Las siguientes son instantáneas, pero la primera es mala experiencia.

**Solución A — flag `-prefetch` al arrancar:**
```go
func prefetchImages(client service.DockerClient, cfg *config.Config) {
    var wg sync.WaitGroup
    for _, img := range cfg.AllImages() {
        wg.Add(1)
        go func(image string) {
            defer wg.Done()
            log.Printf("[prefetch] pulling %s ...", image)
            start := time.Now()
            if err := client.ImagePull(context.Background(), image); err != nil {
                log.Printf("[prefetch] %s failed: %v", image, err)
                return
            }
            log.Printf("[prefetch] %s ready in %s", image, time.Since(start).Round(time.Second))
        }(img)
    }
    wg.Wait()
}
```

**Solución B — pre-pull periódico (para hot-reload):**
Cuando se recarga `browsers.json` via SIGHUP, lanzar pre-pull de las imágenes nuevas en background.

---

## 2. HTTP Client reutilizable en `waitHTTP`

**Problema actual (`service/selenium.go`):**
```go
// Crea un nuevo http.Client en cada llamada a waitHTTP
probeClient := &http.Client{Timeout: 2 * time.Second}
```

Si 10 sesiones Selenium arrancan en paralelo, hay 10 clientes HTTP con 10 transportes separados. Cada transporte tiene su propio pool de conexiones TCP.

**Solución:** Client a nivel de struct `seleniumDocker`:
```go
type seleniumDocker struct {
    client      DockerClient
    cfg         config.BrowserVersion
    timeout     time.Duration
    probeClient *http.Client  // compartido entre llamadas a waitHTTP
}

func NewSeleniumStarter(client DockerClient, cfg config.BrowserVersion, timeout time.Duration) Starter {
    return &seleniumDocker{
        client:  client,
        cfg:     cfg,
        timeout: timeout,
        probeClient: &http.Client{
            Timeout:   2 * time.Second,
            Transport: &http.Transport{
                MaxIdleConns:    10,
                IdleConnTimeout: 30 * time.Second,
                DisableKeepAlives: false,
            },
        },
    }
}
```

**Impacto:** Bajo carga (10+ sesiones simultáneas), reduce el overhead de TCP handshake para los probes de startup.

---

## 3. Context propagation en container startup

**Problema actual:** El cliente HTTP recibe la petición con un contexto (que puede tener timeout), pero los starters usan `context.Background()`:

```go
// service/selenium.go y playwright.go
ctx := context.Background()  // ignora el context del request HTTP
resp, err := p.client.ContainerCreate(ctx, ...)
```

**Consecuencia:** Si el cliente cancela la petición HTTP después de 5s, el hub sigue intentando crear el contenedor otros 25s. El contenedor puede quedar huérfano.

**Solución:**
```go
func (s *seleniumDocker) StartWithCancel(ctx context.Context) (*StartedService, error) {
    // Usa ctx del caller — si el cliente cancela, el startup se aborta
    resp, err := s.client.ContainerCreate(ctx, ...)
    
    // Para cleanup, usar context.Background() — no queremos que el cleanup
    // se cancele si el cliente ya se fue
    cancel := func() {
        _ = s.client.ContainerStop(context.Background(), resp.ID)
        _ = s.client.ContainerRemove(context.Background(), resp.ID)
    }
    ...
}
```

**Impacto:** Previene contenedores huérfanos cuando los clientes tienen timeouts ajustados.

---

## 4. Docker operation batching

**Problema:** Cada sesión dispara 4-6 operaciones de Docker CLI (`create`, `start`, `inspect`, `stop`, `rm`), cada una como proceso separado (fork+exec):

```
docker create ... → fork/exec
docker start ...  → fork/exec
docker inspect ... → fork/exec
```

**Situación actual:** Inevitable con la arquitectura de `os/exec` (necesaria por el bug del SDK).

**Optimización posible:** Cache de `inspect` para el mismo container ID:
```go
type inspectCache struct {
    mu    sync.Mutex
    cache map[string]*ContainerInfo
}

// ContainerInspect con TTL de 100ms para evitar llamadas duplicadas
// durante el startup concurrente
```

**Impacto real:** Bajo para el caso normal; útil solo si hay >20 sesiones arrancando simultáneamente.

---

## 5. Playwright WS dial retry con exponential backoff

**Problema actual (`proxy/playwright.go`):**
```go
time.Sleep(500 * time.Millisecond) // fijo para todos los reintentos
```

Si 10 Playwright sessions fallan simultáneamente y todas hacen retry en el mismo momento, el contenedor recibe una tormenta de conexiones (thundering herd).

**Solución:**
```go
func dialContainerWS(url string, headers http.Header, maxAttempts int) (*websocket.Conn, error) {
    var lastErr error
    for i := 0; i < maxAttempts; i++ {
        if i > 0 {
            // Exponential backoff con jitter: base 200ms, max 2s
            backoff := time.Duration(200*(1<<(i-1))) * time.Millisecond
            if backoff > 2*time.Second {
                backoff = 2 * time.Second
            }
            jitter := time.Duration(rand.Int63n(int64(backoff / 4)))
            time.Sleep(backoff + jitter)
        }
        conn, _, err := websocket.DefaultDialer.Dial(url, headers)
        if err == nil {
            return conn, nil
        }
        lastErr = err
    }
    return nil, lastErr
}
```

---

## 6. VNC buffer configurable

**Problema actual (`proxy/vnc.go`):**
```go
buf := make([]byte, 32*1024) // 32KB fijo para todos los clientes
```

Para conexiones de alta resolución (4K VNC, 60fps), 32KB puede ser pequeño y causar fragmentación. Para clientes en red lenta, es desperdicio.

**Solución:** Configurable via flag o browsers.json:
```go
// Por ahora: pool de buffers para evitar GC pressure
var vncBufPool = sync.Pool{
    New: func() any { return make([]byte, 32*1024) },
}

go func() {
    defer teardown()
    buf := vncBufPool.Get().([]byte)
    defer vncBufPool.Put(buf)
    for {
        n, err := tcpConn.Read(buf)
        ...
    }
}()
```

**Impacto:** Elimina 32KB de GC pressure por sesión VNC. Bajo carga (50 sesiones VNC simultáneas) = 1.6MB menos de garbage.

---

## 7. Session map: lock contention bajo carga extrema

**Situación actual:** `sync.RWMutex` sobre un único map. A 1000+ sesiones simultáneas, `RLock` sigue siendo un bottleneck porque Go's RWMutex tiene overhead de cache coherence.

**Situación real:** Con los límites actuales (5-20 sesiones), no es problema. Aplica solo si el target son 100+ sesiones simultáneas.

**Solución futura (si se necesita):** Sharded map:
```go
const numShards = 16

type ShardedMap struct {
    shards [numShards]struct {
        mu sync.RWMutex
        m  map[string]*Session
    }
}

func (s *ShardedMap) shard(k string) int {
    h := fnv.New32a()
    h.Write([]byte(k))
    return int(h.Sum32()) % numShards
}
```

**Decisión:** Implementar solo si el load testing muestra contención real (> 5% del tiempo en lock wait).

---

## 8. Idle reaper efficiency

**Problema actual (`main.go`):** El reaper itera TODAS las sesiones cada 30s:
```go
sessions.Each(func(id string, s *session.Session) { ... })
```

A 1000 sesiones, esto es 1000 comparaciones de `time.Since` cada 30 segundos. Trivial.

**Optimización si se necesita:** Min-heap por `lastActivity` para O(log n) eviction en vez de O(n) scan.

**Decisión:** No implementar ahora. El overhead actual es < 1ms incluso con 10,000 sesiones.

---

## Resumen: qué hacer primero

| Mejora | Esfuerzo | Impacto | Cuando aplicar |
|--------|----------|---------|---------------|
| Image pre-pulling | 3h | Alto — primera sesión instantánea | Ahora |
| Context propagation | 2h | Medio — previene containers huérfanos | Ahora |
| HTTP Client reutilizable | 1h | Bajo — visible solo a 10+ sesiones paralelas | Mes 1 |
| WS retry backoff + jitter | 1h | Bajo — solo en thundering herd | Mes 1 |
| VNC buffer pool | 1h | Bajo — menos GC pressure | Mes 2 |
| Sharded session map | 1 sprint | Ninguno bajo 100 sesiones | Solo si load test lo requiere |
