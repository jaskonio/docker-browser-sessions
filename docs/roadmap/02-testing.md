# Mejoras: Estrategia de Testing

## Situación actual

Los tests unitarios están bien estructurados y cubren los paths críticos. El `e2e-test.sh` cubre el happy path de Playwright + VNC. Los gaps están en: integración de Selenium, concurrencia, carga y chaos testing.

---

## 1. Gaps de cobertura actuales

### 1.1 Ciclo completo de sesión Selenium

El `e2e-test.sh` solo testea Playwright. Selenium (que sigue siendo el protocolo dominante en enterprise) no tiene test de integración.

**Agregar a `e2e-test.sh`:**
```bash
# ── Selenium session lifecycle ─────────────────────────────────────────────
log "Running Selenium session lifecycle test..."
SID=$(curl -sf -X POST http://localhost:4444/wd/hub/session \
  -H "Content-Type: application/json" \
  -H "X-Session-Name: e2e-selenium" \
  -H "X-Session-Group: ci" \
  -d '{"capabilities":{"browserName":"chrome"}}' | jq -r '.sessionId // empty')

if [[ -n "$SID" ]]; then
  ok "Selenium session created (id=${SID:0:8}…)"
  
  # Navigate to a URL
  STATUS=$(curl -sf -X POST "http://localhost:4444/wd/hub/session/$SID/url" \
    -H "Content-Type: application/json" \
    -d '{"url":"data:text/html,<h1>OK</h1>"}' | jq -r '.value // "error"')
  [[ "$STATUS" != "error" ]] && ok "Selenium navigate" || fail "Selenium navigate"
  
  # Delete session
  curl -sf -X DELETE "http://localhost:4444/wd/hub/session/$SID" > /dev/null
  ok "Selenium session deleted"
else
  fail "Selenium session creation"
fi
```

### 1.2 Independencia de queues (Selenium + Playwright simultáneos)

**Test faltante:** dos protocolos corriendo concurrentemente sin interferirse.

```bash
# Inicia Playwright en background
(cd "$EXAMPLES_DIR" && npm run playwright) &
PW_PID=$!

# Crea sesión Selenium en paralelo
SID=$(curl -sf -X POST http://localhost:4444/wd/hub/session ...)

# Verifica que ambos están en /sessions con protocolos distintos
SESSIONS=$(curl -sf http://localhost:4444/sessions)
PW_COUNT=$(echo "$SESSIONS" | jq '[.[] | select(.protocol=="playwright")] | length')
SEL_COUNT=$(echo "$SESSIONS" | jq '[.[] | select(.protocol=="selenium")] | length')
[[ "$PW_COUNT" -ge 1 && "$SEL_COUNT" -ge 1 ]] && ok "Queues independent" || fail "Queue isolation"

wait $PW_PID
```

### 1.3 Saturación de queue

**Test faltante:** ¿Qué pasa cuando se supera `-selenium-limit`?

```bash
# Con limit=2, enviar 3 requests concurrentes
for i in 1 2 3; do
  curl -sf -X POST http://localhost:4444/wd/hub/session \
    -d '{"capabilities":{"browserName":"chrome"}}' &
done
wait

# El tercero debe quedar en queue (response debe tardar, no fallar)
```

---

## 2. Tests unitarios faltantes

### 2.1 `reapIdleSessions` — el reaper no tiene test directo

```go
// main_test.go (o session/session_test.go)
func TestReapIdleSessions_RemovesExpiredSessions(t *testing.T) {
    sessions := session.NewMap()
    cancelCalled := false
    
    s := &session.Session{Cancel: func() { cancelCalled = true }}
    s.SetLastActivity(time.Now().Add(-10 * time.Minute)) // expirado
    sessions.Put("expired", s)
    
    live := &session.Session{Cancel: func() {}}
    live.SetLastActivity(time.Now())
    sessions.Put("live", live)
    
    // Llama a la función de reap (extraer de main.go a función testeable)
    reapIdleSessions(sessions, 5*time.Minute)
    
    assert.True(t, cancelCalled, "expired session must be cancelled")
    _, ok := sessions.Get("expired")
    assert.False(t, ok, "expired session must be removed")
    _, ok = sessions.Get("live")
    assert.True(t, ok, "live session must remain")
}
```

> **Prerequisito:** Extraer `reapIdleSessions` de `main.go` a un paquete testeable (actualmente es inline).

### 2.2 `protect.Queue` — state machine edge cases

```go
func TestQueue_DoubleRelease_DoesNotDeadlock(t *testing.T) {
    q := protect.NewQueue(1, 10)
    done := make(chan struct{})
    q.Protect(func(w http.ResponseWriter, r *http.Request) {
        q.Create()
        close(done)
    })(&fakeW{}, &http.Request{})
    <-done
    q.Release()
    q.Release() // segunda llamada: no debe deadlock ni panic
}

func TestQueue_DropWithoutProtect_IsNoOp(t *testing.T) {
    q := protect.NewQueue(1, 10)
    // Drop sin haber entrado por Protect — no debe bloquear
    done := make(chan struct{})
    go func() { q.Drop(); close(done) }()
    select {
    case <-done:
    case <-time.After(500 * time.Millisecond):
        t.Fatal("Drop blocked without prior Protect call")
    }
}
```

### 2.3 `config.Load` — validación de schema

```go
func TestLoad_MissingImageField_ReturnsError(t *testing.T) {
    json := `{"playwright":{"1.0.0":{"command":["npx"],"port":"3000"}}}`
    // image faltante -> debe devolver error, no un struct con campo vacío
    _, err := config.LoadFromReader(strings.NewReader(json))
    require.Error(t, err)
    assert.Contains(t, err.Error(), "image")
}

func TestLoad_InvalidVersionFormat_ReturnsError(t *testing.T) {
    json := `{"playwright":{"../../../etc/passwd":{"image":"x","port":"3000"}}}`
    _, err := config.LoadFromReader(strings.NewReader(json))
    require.Error(t, err)
}
```

---

## 3. Load testing

**Herramienta recomendada:** `k6` — nativo para WebSocket y HTTP, scriptable en JS.

### 3.1 Test de throughput de sesiones Selenium

```javascript
// tests/load/selenium-sessions.js
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  scenarios: {
    constant_load: {
      executor: 'constant-arrival-rate',
      rate: 2,           // 2 sesiones por segundo
      timeUnit: '1s',
      duration: '2m',
      preAllocatedVUs: 10,
    },
  },
  thresholds: {
    http_req_duration: ['p(95)<5000'],  // 95% de sesiones en < 5s
    http_req_failed: ['rate<0.01'],     // < 1% de fallos
  },
};

export default function () {
  // Crear sesión
  const res = http.post('http://localhost:4444/wd/hub/session',
    JSON.stringify({ capabilities: { browserName: 'chrome' } }),
    { headers: { 'Content-Type': 'application/json' } }
  );
  
  check(res, { 'session created': (r) => r.status === 200 });
  const sid = JSON.parse(res.body).sessionId;
  
  if (sid) {
    sleep(2); // simula test corriendo
    http.del(`http://localhost:4444/wd/hub/session/${sid}`);
  }
}
```

### 3.2 Test de VNC concurrent connections

```javascript
// tests/load/vnc-concurrent.js
import { WebSocket } from 'k6/experimental/websockets';

export const options = {
  vus: 20,       // 20 usuarios VNC simultáneos
  duration: '1m',
};

export default function () {
  const sessionId = getActiveVNCSession(); // helper
  const ws = new WebSocket(`ws://localhost:4444/session/${sessionId}/vnc`);
  
  ws.onopen = () => { /* connected */ };
  ws.onclose = () => { /* verify clean close */ };
  
  sleep(10); // mantener conexión 10 segundos
  ws.close();
}
```

### 3.3 Métricas objetivo

| Métrica | Target | Umbral de alerta |
|---------|--------|-----------------|
| Tiempo de creación de sesión (p95) | < 8s | > 15s |
| Sesiones concurrentes máximas sin degradación | 20 | - |
| Memory del hub por sesión activa | < 5MB | > 20MB |
| Goroutines activas en idle | < 10 | > 50 |
| Tiempo de teardown de sesión (p95) | < 500ms | > 2s |

---

## 4. Chaos testing

**Herramienta:** Pumba o scripts bash para simular fallos.

### 4.1 Container dies mid-session

```bash
# tests/chaos/container-kill.sh
SESSION_ID=$(create_playwright_session)
CONTAINER_ID=$(curl -s http://localhost:4444/sessions | jq -r ".[0].containerId")

# Matar el contenedor en medio de la sesión
docker kill "$CONTAINER_ID"

# Verificar que el hub limpia correctamente
sleep 2
SESSION_COUNT=$(curl -s http://localhost:4444/sessions | jq '. | length')
assert_equals 0 "$SESSION_COUNT" "Session must be removed after container death"
```

### 4.2 Docker daemon unavailable

```bash
# Simula Docker daemon inaccesible
docker pause docker-session-docker-session-1

# El hub debe responder 503 (no 500 sin body)
STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST http://localhost:4444/wd/hub/session \
  -d '{"capabilities":{}}')
assert_equals 503 "$STATUS"

docker unpause docker-session-docker-session-1
```

### 4.3 Network partition mid-session

```bash
# Cortar red del contenedor de browser sin matarlo
docker network disconnect docker-session_default "$BROWSER_CONTAINER_ID"

# El hub debe detectar el fallo y limpiar dentro del idle timeout
sleep 310  # idle timeout 5min + margen
SESSION_COUNT=$(curl -s http://localhost:4444/sessions | jq '. | length')
assert_equals 0 "$SESSION_COUNT"
```

---

## 5. Test infrastructure

### 5.1 Refactoring: extraer `reapIdleSessions` de `main.go`

Actualmente la lógica de reaper está inline en `main()`. Para testearlo:

```go
// internal/reaper/reaper.go
package reaper

func Run(sessions *session.Map, idleTimeout time.Duration, interval time.Duration, stop <-chan struct{}) {
    ticker := time.NewTicker(interval)
    defer ticker.Stop()
    for {
        select {
        case <-ticker.C:
            Reap(sessions, idleTimeout)
        case <-stop:
            return
        }
    }
}

func Reap(sessions *session.Map, idleTimeout time.Duration) {
    type pending struct{ id string; cancel func() }
    var dead []pending
    sessions.Each(func(id string, s *session.Session) {
        if time.Since(s.GetLastActivity()) > idleTimeout {
            dead = append(dead, pending{id, s.Cancel})
        }
    })
    for _, d := range dead {
        d.cancel()
    }
}
```

### 5.2 Test data builders

```go
// testutil/sessions.go
func BuildSession(opts ...func(*session.Session)) *session.Session {
    s := &session.Session{
        Protocol:    session.ProtocolSelenium,
        ContainerID: "test-container-id",
        Cancel:      func() {},
    }
    s.SetLastActivity(time.Now())
    for _, opt := range opts {
        opt(s)
    }
    return s
}

func WithExpiredActivity(d time.Duration) func(*session.Session) {
    return func(s *session.Session) {
        s.SetLastActivity(time.Now().Add(-d))
    }
}

func WithVNC(addr string) func(*session.Session) {
    return func(s *session.Session) { s.VNCAddr = addr }
}
```

---

## 6. Cobertura objetivo

| Paquete | Cobertura actual | Target |
|---------|-----------------|--------|
| `config` | ~85% | 95% |
| `protect` | ~70% | 90% |
| `session` | ~80% | 95% |
| `service` | ~75% | 85% |
| `proxy` | ~65% | 85% |
| `hub` | ~70% | 85% |
| E2E integration | Playwright only | Selenium + Playwright + concurrencia |
| Load tests | Ninguno | Throughput + concurrencia + VNC |
| Chaos tests | Ninguno | Container death + network partition |
