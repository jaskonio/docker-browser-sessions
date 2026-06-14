# Mejoras: CI/CD Pipeline

## Situación actual

No hay pipeline CI/CD. Los tests se corren manualmente. No hay releases automatizados ni publicación de imágenes Docker.

---

## 1. GitHub Actions: pipeline completo

### Workflow principal (`.github/workflows/ci.yml`)

```yaml
name: CI

on:
  push:
    branches: [main, master]
  pull_request:
    branches: [main, master]

jobs:
  # ── 1. Unit tests ────────────────────────────────────────────────────────
  test:
    name: Unit Tests
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: '1.25'
          cache: true

      - name: Verify go.mod is tidy
        run: |
          go mod tidy
          git diff --exit-code go.mod go.sum

      - name: Run unit tests
        run: |
          go test \
            ./config/... ./protect/... ./session/... \
            ./service/... ./proxy/... ./hub/...

      - name: Check build
        run: go build -o docker-session .

  # ── 2. Lint ──────────────────────────────────────────────────────────────
  lint:
    name: Lint
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.25'
          cache: true
      - uses: golangci/golangci-lint-action@v4
        with:
          version: latest

  # ── 3. E2E Integration Tests ─────────────────────────────────────────────
  e2e:
    name: E2E Integration
    runs-on: ubuntu-latest
    needs: test
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: '1.25'
          cache: true

      - uses: actions/setup-node@v4
        with:
          node-version: '20'
          cache: 'npm'
          cache-dependency-path: examples/typescript/package-lock.json

      - name: Pull playwright-vnc image
        run: docker pull docker-session/playwright-vnc:1.60.0 || true
        # Nota: si la imagen está en un registry privado, agregar credenciales

      - name: Run E2E tests
        run: bash e2e-test.sh
        timeout-minutes: 10

      - name: Dump logs on failure
        if: failure()
        run: docker compose logs

  # ── 4. Build & push Docker image (solo en main) ──────────────────────────
  publish:
    name: Publish Image
    runs-on: ubuntu-latest
    needs: [test, e2e]
    if: github.ref == 'refs/heads/main' && github.event_name == 'push'
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0  # necesario para git describe

      - name: Log in to GitHub Container Registry
        uses: docker/login-action@v3
        with:
          registry: ghcr.io
          username: ${{ github.actor }}
          password: ${{ secrets.GITHUB_TOKEN }}

      - name: Extract version
        id: version
        run: echo "version=$(git describe --tags --always --dirty)" >> $GITHUB_OUTPUT

      - name: Build and push
        uses: docker/build-push-action@v5
        with:
          push: true
          tags: |
            ghcr.io/${{ github.repository }}:latest
            ghcr.io/${{ github.repository }}:${{ steps.version.outputs.version }}
          build-args: |
            VERSION=${{ steps.version.outputs.version }}
```

---

## 2. Workflow de release (`.github/workflows/release.yml`)

```yaml
name: Release

on:
  push:
    tags:
      - 'v*'

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - uses: actions/setup-go@v5
        with:
          go-version: '1.25'

      - name: Build binaries
        run: |
          GOOS=linux  GOARCH=amd64 go build -ldflags "-X main.Version=${{ github.ref_name }}" -o dist/docker-session-linux-amd64 .
          GOOS=linux  GOARCH=arm64 go build -ldflags "-X main.Version=${{ github.ref_name }}" -o dist/docker-session-linux-arm64 .
          GOOS=darwin GOARCH=amd64 go build -ldflags "-X main.Version=${{ github.ref_name }}" -o dist/docker-session-darwin-amd64 .

      - name: Create GitHub Release
        uses: softprops/action-gh-release@v1
        with:
          files: dist/*
          generate_release_notes: true
```

---

## 3. Dockerfile optimizado

**Problema actual:** El Dockerfile tiene capas poco optimizadas y no inyecta versión.

```dockerfile
# Dockerfile — optimizado para caching
FROM golang:1.25-alpine AS builder

# ── Dependencias (capa cacheada si go.mod no cambia) ──────────────────────
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

# ── Build ─────────────────────────────────────────────────────────────────
COPY . .
ARG VERSION=dev
ARG BUILD_TIME
RUN go build \
    -ldflags "-X main.Version=${VERSION} -X main.BuildTime=${BUILD_TIME} -s -w" \
    -o /docker-session .

# ── Runtime: imagen mínima ─────────────────────────────────────────────────
FROM docker:27-cli AS runtime
WORKDIR /app
COPY --from=builder /docker-session /usr/local/bin/docker-session
COPY browsers.json /app/browsers.json

# Health check integrado
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://localhost:4444/health || exit 1

EXPOSE 4444
ENTRYPOINT ["docker-session"]
CMD ["-listen", ":4444", "-config", "/app/browsers.json"]
```

**Beneficio del `-s -w` en ldflags:** Reduce el binario de ~15MB a ~9MB (strip debug symbols).

---

## 4. Health check endpoint

**Necesario para:** Dockerfile HEALTHCHECK, Kubernetes readiness probe, load balancers.

```go
// proxy/health.go
func NewHealthHandler(client service.DockerClient) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        // Verifica que Docker daemon es accesible
        ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
        defer cancel()
        
        if err := client.Ping(ctx); err != nil {
            w.WriteHeader(http.StatusServiceUnavailable)
            json.NewEncoder(w).Encode(map[string]string{
                "status": "unhealthy",
                "reason": "docker daemon unreachable",
            })
            return
        }
        
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{
            "status":    "ok",
            "version":   main.Version,
            "buildTime": main.BuildTime,
        })
    }
}
```

**Endpoints:**
```
GET /health   → 200 OK / 503 Service Unavailable
GET /ready    → 200 cuando el hub aceptó la primera conexión
GET /version  → versión del binario
```

---

## 5. Semantic versioning y changelog

**Herramienta recomendada:** `release-please` (Google) o `semantic-release`.

**Convención de commits (ya en uso):** Conventional Commits → release-please genera CHANGELOG y bumps version automáticamente.

```yaml
# .github/workflows/release-please.yml
name: Release Please
on:
  push:
    branches: [main]

jobs:
  release-please:
    runs-on: ubuntu-latest
    steps:
      - uses: google-github-actions/release-please-action@v4
        with:
          release-type: go
          package-name: docker-session
```

---

## 6. Image scanning

```yaml
  # En el workflow de CI, después del build:
  security-scan:
    name: Security Scan
    runs-on: ubuntu-latest
    needs: publish
    steps:
      - name: Run Trivy vulnerability scanner
        uses: aquasecurity/trivy-action@master
        with:
          image-ref: ghcr.io/${{ github.repository }}:latest
          format: 'sarif'
          output: 'trivy-results.sarif'
          severity: 'CRITICAL,HIGH'

      - name: Upload results to GitHub Security
        uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: 'trivy-results.sarif'
```

---

## 7. Kubernetes deployment (futuro)

```yaml
# k8s/deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: docker-session
spec:
  replicas: 1
  template:
    spec:
      containers:
        - name: docker-session
          image: ghcr.io/org/docker-session:latest
          ports:
            - containerPort: 4444
          env:
            - name: DOCKER_SESSION_SELENIUM_LIMIT
              valueFrom:
                configMapKeyRef:
                  name: docker-session-config
                  key: selenium-limit
          readinessProbe:
            httpGet:
              path: /health
              port: 4444
            initialDelaySeconds: 5
            periodSeconds: 10
          livenessProbe:
            httpGet:
              path: /health
              port: 4444
            initialDelaySeconds: 30
            periodSeconds: 30
          resources:
            requests:
              memory: "128Mi"
              cpu: "100m"
            limits:
              memory: "512Mi"
              cpu: "500m"
```

---

## Roadmap de implementación

| Semana | Tarea |
|--------|-------|
| 1 | `.github/workflows/ci.yml`: unit tests + build |
| 1 | Endpoint `/health` en el hub |
| 1 | `HEALTHCHECK` en Dockerfile |
| 2 | Lint (`golangci-lint`) en CI |
| 2 | E2E test en CI (GitHub Actions) |
| 3 | Image build + push a GHCR |
| 3 | Trivy security scan |
| 4 | `release-please` para versioning automático |
| Mes 2 | Helm chart + Kubernetes manifests |
