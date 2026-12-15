# Security policy

## Reporting a vulnerability

Please do **not** open a public issue for security problems. Report privately through [GitHub private vulnerability reporting](https://github.com/AxelBroberg/kpivia/security/advisories/new).

We aim to acknowledge reports within 3 working days, provide an initial assessment within 10 working days, and publish a fix and advisory (with CVE where applicable) as soon as practical. We follow coordinated disclosure and credit reporters who wish to be named.

## Supported versions

Before 1.0, only the latest release receives security fixes. From 1.0, each minor release is supported for at least 12 months; the support period is stated in the release notes (EU Cyber Resilience Act).

## Supply chain

Every release ships with a CycloneDX SBOM, cosign signature and SLSA provenance attestation. See `docs/security-compliance.md`.
