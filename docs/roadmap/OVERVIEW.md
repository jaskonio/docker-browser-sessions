# docker-session — Roadmap de Mejoras

> Análisis completo de oportunidades de mejora para convertir docker-session en una plataforma de browser automation lista para equipos de QA en producción.

## Documentos

| Documento | Descripción |
|-----------|-------------|
| [01-dev-workflow.md](./01-dev-workflow.md) | Experiencia de desarrollo local, Makefile, hot-reload, entorno |
| [02-testing.md](./02-testing.md) | Estrategia de tests: unitarios, integración, carga, chaos |
| [03-performance.md](./03-performance.md) | Bottlenecks, connection pooling, goroutine lifecycle |
| [04-cicd.md](./04-cicd.md) | Pipeline CI/CD, imágenes, versionado, releases |
| [05-qa-platform.md](./05-qa-platform.md) | Features para equipos QA: recordings, scheduling, analytics |
| [06-observability.md](./06-observability.md) | Métricas Prometheus, structured logging, distributed tracing |
| [07-security.md](./07-security.md) | Autenticación, autorización, aislamiento de contenedores |

---

## Matriz de prioridades

| Mejora | Impacto | Esfuerzo | Prioridad |
|--------|---------|----------|-----------|
| API Key auth | CRÍTICO | Medio | 🔴 Inmediata |
| Resource limits en containers | CRÍTICO | Bajo | 🔴 Inmediata |
| `/health` + `/metrics` endpoints | Alto | Bajo | 🟠 Semana 1 |
| Structured logging + correlation IDs | Alto | Medio | 🟠 Semana 1 |
| Integration tests: Selenium lifecycle + queue | Alto | Medio | 🟠 Semana 1 |
| GitHub Actions CI pipeline | Alto | Medio | 🟠 Semana 2 |
| Prometheus metrics | Alto | Medio | 🟡 Mes 1 |
| Session recording (VNC video) | Alto | Alto | 🟡 Mes 1 |
| Config hot-reload (SIGHUP) | Medio | Bajo | 🟡 Mes 1 |
| Load testing suite | Medio | Medio | 🟡 Mes 1 |
| REST API completa (GET logs, screenshots) | Alto | Medio | 🟡 Mes 2 |
| Multi-tenant / RBAC | Alto | Alto | 🟢 Q2 |
| OpenTelemetry tracing | Medio | Alto | 🟢 Q2 |
| Session priority queue | Medio | Alto | 🟢 Q2 |
| Kubernetes Helm chart | Medio | Alto | 🟢 Q2 |

---

## Contexto: estado del mercado (2025)

Los equipos de QA enterprise en 2025 están migrando de Selenium a **Playwright** para suites nuevas, manteniendo soporte Selenium para tests legacy. Los principales pain points que ninguna solución self-hosted resuelve bien son:

- **Observabilidad**: BrowserStack y LambdaTest tienen dashboards ricos; las alternativas open-source (Selenoid, Moon) son básicas
- **Session debugging**: Live VNC es estándar; video recording es cada vez más requerido
- **CI/CD native**: GitHub Actions support sin configuración manual
- **Autenticación**: toda plataforma productiva necesita API keys + RBAC

docker-session tiene una arquitectura sólida para ser la base de una plataforma completa. Los documentos siguientes detallan el camino.
