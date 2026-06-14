# Mejoras: Flujo de Desarrollo

## Situación actual

El proyecto compila y funciona, pero el flujo de desarrollo tiene fricciones significativas que ralentizan iteraciones y onboarding de nuevos desarrolladores.

---

## 1. Makefile

**Problema:** Los comandos de build, test y e2e están dispersos en la documentación. No hay un punto de entrada único.

**Propuesta:**

```makefile
# Makefile
.PHONY: build test test-race e2e lint clean docker-build docker-up

BIN := docker-session
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)"

build:
	go build $(LDFLAGS) -o $(BIN) .

test:
	go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...

test-race:
	CGO_ENABLED=1 go test -race ./...

lint:
	golangci-lint run ./...

e2e:
	bash e2e-test.sh --skip-build

e2e-full:
	bash e2e-test.sh

docker-build:
	docker compose build docker-session

docker-up:
	docker compose up -d

docker-down:
	docker compose down

clean:
	rm -f $(BIN) $(BIN).exe
```

**Beneficio:** `make build`, `make test`, `make e2e` — tres comandos para todo el ciclo.

---

## 2. Versión embebida en el binario

**Problema:** No hay forma de saber qué versión está corriendo en producción.

**Propuesta (`main.go`):**
```go
var (
    Version   = "dev"
    BuildTime = "unknown"
)

// En GET /version o en el log de arranque:
log.Printf("[docker-session] version=%s built=%s", Version, BuildTime)
```

**Endpoint:**
```
GET /version
{"version": "v1.3.2", "buildTime": "2025-06-14T10:00:00Z", "protocol": ["selenium", "playwright"]}
```

**Beneficio:** Operadores pueden verificar qué está corriendo sin acceso al sistema de archivos.

---

## 3. Config hot-reload (SIGHUP)

**Problema:** Agregar un nuevo browser/versión a `browsers.json` requiere reiniciar el hub. En producción, eso corta todas las sesiones activas.

**Propuesta (`main.go`):**
```go
sigs := make(chan os.Signal, 1)
signal.Notify(sigs, syscall.SIGHUP)
go func() {
    for range sigs {
        newCfg, err := config.Load(configPath)
        if err != nil {
            log.Printf("[config] reload failed: %v", err)
            continue
        }
        manager.Reload(newCfg)
        log.Printf("[config] reloaded successfully")
    }
}()
```

**Uso:**
```bash
kill -HUP $(pgrep docker-session)   # recarga browsers.json sin downtime
```

**Beneficio:** Agregar versiones de Playwright/Selenium sin reiniciar = cero downtime.

---

## 4. Variables de entorno como alternativa a flags

**Problema:** Kubernetes y Docker Compose no manejan flags de CLI bien; prefieren env vars.

**Propuesta:** Soporte `DOCKER_SESSION_*` env vars con fallback a flags:

```go
func envOrDefault(key, fallback string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return fallback
}

// Uso:
flag.StringVar(&listenAddr, "listen",
    envOrDefault("DOCKER_SESSION_LISTEN", ":4444"), "listen address")
flag.IntVar(&seleniumLimit, "selenium-limit",
    envOrIntOrDefault("DOCKER_SESSION_SELENIUM_LIMIT", 5), "max selenium sessions")
```

**Equivalencia:**
```yaml
# docker-compose.yml
environment:
  DOCKER_SESSION_SELENIUM_LIMIT: "10"
  DOCKER_SESSION_IDLE_TIMEOUT: "10m"
  DOCKER_SESSION_CONFIG: "/config/browsers.json"
```

---

## 5. Profiles de Docker Compose

**Problema:** Para desarrollo local se necesita levantar solo el hub (no la UI). Para QA se quiere todo.

**Propuesta:**
```yaml
services:
  docker-session:
    profiles: ["hub", "full"]

  ui:
    profiles: ["full"]

  # Solo para dev: hot-reload del binario compilado localmente
  docker-session-dev:
    profiles: ["dev"]
    image: golang:1.25-alpine
    command: go run .
    volumes:
      - .:/app
      - /var/run/docker.sock:/var/run/docker.sock
    working_dir: /app
```

**Uso:**
```bash
docker compose --profile dev up    # solo hub, con código local montado
docker compose --profile full up   # hub + UI
```

---

## 6. Image pre-warming

**Problema:** La primera sesión con un browser tarda mucho porque hay que hacer `docker pull`.

**Propuesta:** Script de pre-warming y flag `--prefetch`:

```bash
# scripts/prefetch-images.sh
cat browsers.json | jq -r '.. | .image? // empty' | sort -u | while read img; do
    echo "Pulling $img ..."
    docker pull "$img"
done
```

**Alternativa en Go:** flag `-prefetch` que lanza pulls paralelos al arrancar:
```go
if *prefetch {
    for _, img := range cfg.AllImages() {
        go func(image string) {
            log.Printf("[prefetch] pulling %s", image)
            _ = client.ImagePull(context.Background(), image)
        }(img)
    }
}
```

---

## 7. Documentación de entorno Windows

**Problema:** La colisión `hub.go` / `hub/hub.go` es confusa en Windows. Los paths con `host.docker.internal` requieren configuración específica.

**Pendiente agregar a DEVELOPMENT.md:**
- Por qué `go build ./...` no funciona (colisión de nombres)
- Diferencias entre Docker Desktop en Windows vs WSL2
- Setup de `host.docker.internal` en Linux (no viene por defecto)
- Scripts PowerShell equivalentes para comandos bash

---

## Resumen de impacto

| Mejora | Esfuerzo | Impacto en dev velocity |
|--------|----------|------------------------|
| Makefile | 1h | Alto — punto único de entrada |
| Version embedding | 30min | Medio — diagnóstico en prod |
| Config hot-reload | 2h | Alto — zero downtime deploys |
| Env vars | 2h | Alto — K8s/Docker native |
| Compose profiles | 1h | Medio — setup más limpio |
| Image pre-warming | 3h | Alto — primera sesión instantánea |
