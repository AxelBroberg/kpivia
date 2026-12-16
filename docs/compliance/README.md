# Compliance pack

Kpivia is software you run yourself, so it cannot make an organisation compliant on its own. This pack shows which product features support which obligations, where to find them in the code, and what remains your responsibility.

| Document                             | Purpose                                                                 |
| ------------------------------------ | ----------------------------------------------------------------------- |
| [hardening.md](hardening.md)         | Operator hardening guide: what to configure beyond the secure defaults  |
| [iso27001.md](iso27001.md)           | ISO/IEC 27001:2022 Annex A control mapping                              |
| [nis2.md](nis2.md)                   | NIS2 Article 21(2) measures mapping                                     |
| [gdpr.md](gdpr.md)                   | GDPR article mapping                                                    |
| [cra.md](cra.md)                     | Cyber Resilience Act Annex I essential requirements mapping             |
| [ropa-template.md](ropa-template.md) | Record of processing activities (Art. 30) template                      |
| [dpia-template.md](dpia-template.md) | Data protection impact assessment (Art. 35) template                    |
| [supply-chain.md](supply-chain.md)   | SBOM, signatures, provenance, support period and vulnerability handling |

## How to read the mappings

Each row has a status:

- **Implemented**: on `main`, with the code path or document given.
- **Partial**: the building blocks exist; the gap is stated.
- **Planned**: tracked in the [roadmap](../roadmap.md) with the issue number; do not rely on it yet.
- **Operator**: your responsibility (infrastructure, organisation, process). The hardening guide says how.

The mappings are maintained with the code: a pull request that adds or changes a security-relevant feature updates the matching row (the PR template's security checklist asks for it). Statements describe `main` at the time of writing; verify against the release you run. They are not legal advice or a certification.
