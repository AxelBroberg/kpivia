# Kpivia

Kpivia is a modern, self-hosted business intelligence platform: connect your databases, model your metrics once, explore with a visual query builder or SQL, and share fast, interactive dashboards. Built secure-by-default for organisations that must meet ISO/IEC 27001, NIS2 and GDPR.

> Status: early development. See [docs/roadmap.md](docs/roadmap.md).

## Documentation

- [Architecture](docs/architecture.md)
- [Security and compliance design](docs/security-compliance.md) (ISO/IEC 27001, NIS2, GDPR, CRA)
- [Roadmap](docs/roadmap.md)
- [Architecture decision records](docs/adr/)
- [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md)

## Stack at a glance

Go modular monolith · PostgreSQL (only required dependency) · embedded DuckDB + Apache Arrow · React 19 + TypeScript + Vite · TanStack Router/Query · Tailwind + shadcn/ui · Apache ECharts · OpenAPI 3.1 · OpenTelemetry · distroless signed images with SBOM.
