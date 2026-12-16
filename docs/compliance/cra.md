# Cyber Resilience Act mapping

Regulation (EU) 2024/2847 applies to products with digital elements placed on the EU market in the course of a commercial activity. Open-source software developed outside commercial activity can fall outside the scope, but a steward role and good practice still apply, and commercial distributors and integrators carry the obligations for what they ship. This table maps Annex I Part I (product requirements) and Part II (vulnerability handling) to Kpivia. Reporting obligations apply from September 2026, the rest from December 2027. Status key: see [README](README.md).

## Part I: security requirements

| Requirement                                                                                | Kpivia support                                                                                                                                           | Status                 |
| ------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------- |
| (1) No known exploitable vulnerabilities at release                                        | `govulncheck`, OSV-Scanner and CodeQL gate every PR; weekly scheduled scans                                                                              | Implemented            |
| (2)(a) Secure by default configuration                                                     | Secure defaults listed in [security-compliance.md](../security-compliance.md#1-principles)                                                               | Implemented            |
| (2)(b) Security updates, automatic where applicable                                        | Patch releases through release-please; update procedure in [install.md](../operations/install.md); no automatic self-update (operators control upgrades) | Implemented            |
| (2)(c) Protection from unauthorised access, authentication, identity and access management | RBAC, sessions, lockout, token hashing; MFA and SSO planned                                                                                              | Partial (#12, #13)     |
| (2)(d) Confidentiality of data (encryption at rest and in transit)                         | Envelope encryption of secrets; TLS to PostgreSQL by default; disk encryption by operator                                                                | Implemented / Operator |
| (2)(e) Integrity                                                                           | Parameterised SQL, authorisation checks in the service layer, audit hash chain, signed releases                                                          | Implemented            |
| (2)(f) Data minimisation                                                                   | See [gdpr.md](gdpr.md)                                                                                                                                   | Implemented            |
| (2)(g) Availability and resilience                                                         | Stateless replicas, health and readiness probes, query limits and cancellation, rate limiting                                                            | Implemented            |
| (2)(h) Minimise impact on other services                                                   | Egress controls, read-only data source access                                                                                                            | Implemented            |
| (2)(i) Limit attack surfaces                                                               | Distroless non-root image, read-only filesystem, no shell, one listening port                                                                            | Implemented            |
| (2)(j) Exploitation mitigation                                                             | Strict CSP, Go memory safety                                                                                                                             | Implemented            |
| (2)(k) Security logging and monitoring                                                     | Audit log and exports                                                                                                                                    | Implemented            |
| (2)(l) Secure removal of data and settings                                                 | Retention and deletion settings; documented                                                                                                              | Partial                |

## Part II: vulnerability handling

| Requirement                                         | Kpivia support                                                                  | Status        |
| --------------------------------------------------- | ------------------------------------------------------------------------------- | ------------- |
| (1) Identify and document components, SBOM          | CycloneDX SBOM per release, attached to the release and as a signed attestation | Implemented   |
| (2) Address and remediate without delay             | Dependency scanning in CI, Renovate, security advisories                        | Implemented   |
| (3) Regular security testing                        | Unit, integration, fuzz tests; DAST and external pen test planned               | Partial (#68) |
| (4) Publicly disclose fixed vulnerabilities         | GitHub Security Advisories with CVE                                             | Implemented   |
| (5) Coordinated vulnerability disclosure policy     | [SECURITY.md](../../SECURITY.md)                                                | Implemented   |
| (6) Facilitate sharing of vulnerability information | Private vulnerability reporting, contact in SECURITY.md                         | Implemented   |
| (7) Secure update distribution                      | Signed images and checksummed binaries from GitHub releases                     | Implemented   |
| (8) Free security patches with advisory information | Patches are part of public releases                                             | Implemented   |

Support period and end-of-support communication: see [supply-chain.md](supply-chain.md).
