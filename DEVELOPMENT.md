# docker-session — Development Guide

## Qué es esto

Hub unificado de automatización de browsers. Acepta dos tipos de conexión:

- **Selenium WebDriver** (`POST /wd/hub/session`) → lanza un contenedor Docker con el browser, proxea la sesión HTTP completa
- **Playwright remote** (`ws://host:port/?version=X`) → lanza un contenedor con `playwright run-server`, proxea el WebSocket bidireccional

Cada protocolo tiene su propia cola de concurrencia. Si el pool de Selenium está lleno, las sesiones Playwright no se bloquean.

---

## Requisitos

| Herramienta | Versión mínima | Notas |
|-------------|---------------|-------|
| Go | 1.22+ | Cualquier versión moderna funciona |
| Docker | 24+ | Daemon corriendo y accesible (el CLI `docker` debe estar en el PATH) |
| Docker images | — | Pull manual antes del primer uso (ver Configuración) |

> **Sin dependencia del SDK de Docker**: `main.go` usa el CLI de Docker (`docker create`, `docker start`, etc.) vía `os/exec` en lugar del SDK `docker/docker +incompatible`. Esto elimina el bug de compilación con Go 1.26+ y simplifica el árbol de dependencias.

---

## Estructura del proyecto

```
docker-session/
├── main.go              # Entry point: flags, wiring, graceful shutdown
├── browsers.json        # Configuración de imágenes (editar según necesidad)
├── go.mod / go.sum
├── hub/
│   ├── hub.go           # Router: inspecciona cada request y decide Selenium vs Playwright
│   └── hub_test.go
├── config/
│   ├── config.go        # Carga browsers.json, FindBrowser(), FindPlaywright()
│   └── config_test.go
├── session/
│   └── session.go       # Session struct + Map concurrente (RWMutex)
├── service/
│   ├── docker_client.go # Interface DockerClient (sin imports del SDK — testeable)
│   ├── service.go       # Interfaces Starter y Manager, struct StartedService
│   ├── selenium.go      # seleniumDocker: crea container, waitHTTP, devuelve URL http://
│   ├── playwright.go    # playwrightDocker: crea container, waitTCP, devuelve URL ws://
│   └── *_test.go
├── proxy/
│   ├── selenium.go      # NewSeleniumHandler: cola → start → ReverseProxy → store → DELETE teardown
│   ├── playwright.go    # NewPlaywrightHandler: cola → start → gorilla upgrade → 2 goroutines pump
│   └── *_test.go
└── protect/
    ├── queue.go          # Semáforo basado en channels (adaptado de Selenoid)
    └── queue_test.go
```

**Regla de dependencias clave**: ningún package importa el Docker SDK. `main.go` implementa `service.DockerClient` usando el CLI de Docker vía `os/exec`. Esto permite correr todos los tests sin un daemon Docker y compilar con cualquier versión de Go.

---

## Compilar

**Windows (PowerShell):**
```powershell
go build -o docker-session.exe .
```

**Linux / macOS:**
```bash
go build -o docker-session .
```

Con Go 1.22 instalado vía `goenv` o `mise`:

```bash
goenv local 1.22.10
go build -o docker-session .      # Linux/macOS
go build -o docker-session.exe .  # Windows
```

---

## Ejecutar tests

Los tests no necesitan Docker. Cubren config, queue, router, starters y proxy handlers con mocks.

```bash
# Todos los packages testables
go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...

# Con output detallado
go test -v ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...

# Con coverage
go test -cover ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...

# Coverage detallada por función
go test -coverprofile=coverage.out ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...
go tool cover -func=coverage.out

# Coverage en el browser
go tool cover -html=coverage.out
```

Resultado esperado:

```
ok  github.com/docker-navigator/docker-session/config    — 8 tests
ok  github.com/docker-navigator/docker-session/protect   — 3 tests
ok  github.com/docker-navigator/docker-session/service   — 5 tests
ok  github.com/docker-navigator/docker-session/proxy     — 6 tests
ok  github.com/docker-navigator/docker-session/hub       — 4 tests
```

Para correr un test específico:

```bash
go test -v -run TestPlaywrightHandler_FramesPassThroughBothDirections ./proxy/...
```

---

## Configuración (`browsers.json`)

El hub lee este archivo al arrancar. Estructura:

```json
{
  "browsers": {
    "<nombre>": {
      "default": "<versión por defecto>",
      "versions": {
        "<versión>": {
          "image": "<imagen Docker>",
          "port": "<puerto interno del container>"
        }
      }
    }
  },
  "playwright": {
    "<versión exacta>": {
      "image": "<imagen Docker>",
      "command": ["<comando a ejecutar en el container>"],
      "port": "<puerto interno del container>"
    }
  }
}
```

### Ejemplo completo

```json
{
  "browsers": {
    "chrome": {
      "default": "120.0",
      "versions": {
        "120.0": {
          "image": "selenoid/chrome:120.0",
          "port": "4444"
        },
        "119.0": {
          "image": "selenoid/chrome:119.0",
          "port": "4444"
        }
      }
    },
    "firefox": {
      "default": "121.0",
      "versions": {
        "121.0": {
          "image": "selenoid/firefox:121.0",
          "port": "4444"
        }
      }
    }
  },
  "playwright": {
    "1.60.0": {
      "image": "mcr.microsoft.com/playwright:v1.60.0-noble",
      "command": [
        "npx", "playwright@1.60.0", "run-server",
        "--port", "3000", "--host", "0.0.0.0"
      ],
      "port": "3000"
    },
    "1.48.0": {
      "image": "mcr.microsoft.com/playwright:v1.48.0-noble",
      "command": [
        "npx", "playwright@1.48.0", "run-server",
        "--port", "3000", "--host", "0.0.0.0"
      ],
      "port": "3000"
    }
  }
}
```

> **Playwright usa pin exacto**. No hay inferencia de versiones ni `latest`. Si el cliente pide `?version=1.61.0` y no está en el config, el hub cierra el WebSocket con error.

### Imágenes VNC (Playwright)

El directorio `images/playwright-vnc/` contiene una imagen con Xvfb + VNC habilitado. Para buildearla:

```bash
# Default: noble (Ubuntu 24.04)
bash images/playwright-vnc/build.sh 1.60.0

# Con distro explícita: noble | jammy | focal
bash images/playwright-vnc/build.sh 1.60.0 jammy
```

El script imprime el bloque JSON listo para pegar en `browsers.json`. Los tags disponibles siguen el patrón `v{version}-{distro}` del registro `mcr.microsoft.com/playwright`.

### Pull de imágenes previo

El hub hace pull automático al crear cada container, pero en entornos sin acceso a internet conviene hacer pull manual:

```bash
# Selenium
docker pull selenoid/chrome:120.0
docker pull selenoid/firefox:121.0

# Playwright (sin VNC)
docker pull mcr.microsoft.com/playwright:v1.60.0-noble

# Playwright VNC (buildeada localmente)
bash images/playwright-vnc/build.sh 1.60.0
```

---

## Ejecutar el hub

**Windows (PowerShell):**
```powershell
.\docker-session.exe [flags]
```

**Linux / macOS:**
```bash
./docker-session [flags]
```

| Flag | Default | Descripción |
|------|---------|-------------|
| `-listen` | `:4444` | Dirección en la que escucha |
| `-config` | `browsers.json` | Path al archivo de configuración |
| `-selenium-limit` | `10` | Máximo de sesiones Selenium concurrentes |
| `-playwright-limit` | `10` | Máximo de sesiones Playwright concurrentes |
| `-startup-timeout` | `30s` | Tiempo máximo para que un container esté listo |
| `-idle-timeout` | `5m` | Tiempo de inactividad antes de destruir una sesión |

### Ejemplo

**Windows (PowerShell):**
```powershell
.\docker-session.exe `
  -listen :4444 `
  -config .\browsers.json `
  -selenium-limit 5 `
  -playwright-limit 3 `
  -startup-timeout 45s `
  -idle-timeout 10m
```

**Linux / macOS:**
```bash
./docker-session \
  -listen :4444 \
  -config ./browsers.json \
  -selenium-limit 5 \
  -playwright-limit 3 \
  -startup-timeout 45s \
  -idle-timeout 10m
```

O en una sola línea (funciona en todos lados):
```
docker-session -listen :4444 -config browsers.json -selenium-limit 5 -playwright-limit 3
```

---

## Uso — Selenium

El hub es compatible con cualquier cliente WebDriver estándar. El endpoint es `http://host:4444/wd/hub`.

Los headers `X-Session-Name` y `X-Session-Group` son opcionales y permiten identificar y agrupar sesiones en la UI. Son consumidos por el hub y no se reenvían al container.

### Python (selenium)

```python
from selenium import webdriver

options = webdriver.ChromeOptions()
driver = webdriver.Remote(
    command_executor="http://localhost:4444/wd/hub",
    options=options
)

driver.get("https://example.com")
print(driver.title)
driver.quit()
```

### Java (selenium)

```java
ChromeOptions options = new ChromeOptions();
WebDriver driver = new RemoteWebDriver(
    new URL("http://localhost:4444/wd/hub"),
    options
);
driver.get("https://example.com");
driver.quit();
```

### curl (raw WebDriver)

```bash
# Crear sesión con nombre y grupo
SESSION=$(curl -s -X POST http://localhost:4444/wd/hub/session \
  -H "Content-Type: application/json" \
  -H "X-Session-Name: smoke-test" \
  -H "X-Session-Group: ci-pipeline" \
  -d '{"capabilities":{"alwaysMatch":{"browserName":"chrome","browserVersion":"120.0"}}}' \
  | jq -r '.sessionId')

echo "Session ID: $SESSION"

# Navegar
curl -s -X POST "http://localhost:4444/wd/hub/session/$SESSION/url" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://example.com"}'

# Destruir sesión (para el container)
curl -s -X DELETE "http://localhost:4444/wd/hub/session/$SESSION"
```

---

## Uso — Playwright

El hub escucha conexiones WebSocket en `ws://host:4444/?version=<versión exacta>`.

Los headers `X-Session-Name` y `X-Session-Group` se pasan en el WebSocket upgrade para identificar y agrupar la sesión en la UI.

### Node.js

```javascript
const { chromium } = require('playwright');

const browser = await chromium.connect(
  'ws://localhost:4444/?version=1.60.0',
  {
    headers: {
      'X-Session-Name':  'my-session',   // opcional, default: container ID
      'X-Session-Group': 'ci-pipeline',  // opcional, default: "default"
    },
  }
);

const page = await browser.newPage();
await page.goto('https://example.com');
console.log(await page.title());
await browser.close();
```

### Python

```python
from playwright.sync_api import sync_playwright

with sync_playwright() as p:
    browser = p.chromium.connect(
        "ws://localhost:4444/?version=1.60.0",
        headers={
            "X-Session-Name":  "my-session",
            "X-Session-Group": "ci-pipeline",
        },
    )
    page = browser.new_page()
    page.goto("https://example.com")
    print(page.title())
    browser.close()
```

> El hub detecta el WebSocket upgrade y la ausencia del prefijo `/wd/hub` para rutear a Playwright. La versión viaja como query param porque sobrevive a la mayoría de clientes WebSocket sin configuración adicional. `X-Session-Name` y `X-Session-Group` son consumidos por el hub y no se reenvían al container.

---

## Routing interno

```
Request entrante
│
├─ Upgrade: websocket  +  path NO empieza con /wd/hub
│   └──▶ PlaywrightHandler
│         queue.Protect → Manager.Find("playwright", version)
│         → start container → gorilla upgrade → 2 goroutines pump frames
│
├─ path empieza con /wd/hub  (con o sin WS upgrade)
│   └──▶ SeleniumHandler
│         cola de nueva sesión: queue.Protect → Manager.Find → start → ReverseProxy
│         sesión existente:    directo → ReverseProxy  (sin cola)
│         DELETE:              ReverseProxy → Cancel() → Remove()
│
└─ Cualquier otra cosa  →  HTTP 404
```

---

## Limitaciones conocidas

| Limitación | Detalle |
|-----------|---------|
| Sin SDK de Docker en el binario | `main.go` usa el CLI de Docker vía `os/exec`. El daemon debe estar corriendo y `docker` debe estar en el PATH. |
| Sin WebDriver BiDi | Fuera del MVP. El hub trata cualquier WS sobre `/wd/hub` como Selenium clásico. |
| Queue sin timer propio | La cola libera slots si el cliente HTTP desconecta (context cancel), pero no hay un `queue_timeout` configurable independiente del cliente. |
| Idle reaper en `main.go` | La función `reapIdleSessions` vive en el package `main` y no tiene test unitario directo. |

---

## go vet / linting

```powershell
go vet ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...
```

`go build ./...` no es usable con Go 1.26+ por el motivo explicado arriba. Usá `go vet` para verificar correctitud estática de los packages testables.
