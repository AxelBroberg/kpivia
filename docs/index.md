# Kpivia documentation

Kpivia is a self-hosted business intelligence platform: connect your databases, model your metrics once in a semantic layer, explore and build dashboards, and keep control of your data and your audit trail.

## Use Kpivia

- [User guide](user-guide/index.md) for everyday users: signing in, connecting data and asking your first question. [Svenska](user-guide/sv/index.md), [Deutsch](user-guide/de/index.md), [Français](user-guide/fr/index.md), [Nederlands](user-guide/nl/index.md).

## Install and run

- [Install with Docker Compose](operations/install.md) and verify the signed release.
- [Deploy on Kubernetes](operations/kubernetes.md) with the Helm chart.
- [Database](operations/database.md), [encryption keys](operations/encryption.md), [jobs](operations/jobs.md), [license key](operations/license.md) and [observability](operations/observability.md).
- [Performance and load testing](operations/performance.md).

## Administer

- [Sign-in, sessions and users](operations/authentication.md)
- [SCIM provisioning (Entra ID)](operations/scim.md)
- [Microsoft 365 embedding (SharePoint and Teams)](operations/microsoft-365.md)
- [Roles and permissions](operations/permissions.md)
- [Data sources](operations/data-sources.md)
- [Audit log](operations/audit.md)

## Model and query

- [Semantic models](semantic/models.md), [queries](semantic/queries.md), [data policies](semantic/policies.md) and [driver analysis](semantic/drivers.md).

## Security and compliance

- [Security and compliance design](security-compliance.md) and [threat model](threat-model.md)
- [Compliance pack](compliance/README.md): hardening guide and ISO 27001, NIS2, GDPR and CRA mappings.
- [Report a vulnerability](https://github.com/AxelBroberg/kpivia/blob/main/SECURITY.md)

## Reference

- [REST API reference](/api/index.html) generated from the OpenAPI document.
- [Architecture](architecture.md), [roadmap](roadmap.md) and [architecture decision records](adr/README.md).
