# OWASP ASVS 4.0.3 level 2 self-assessment

Chapter-level self-assessment against the [OWASP Application Security Verification Standard](https://owasp.org/www-project-application-security-verification-standard/) 4.0.3, level 2. It is the maintainers' own assessment, not an independent audit; it states where Kpivia meets, partly meets or does not yet meet a chapter, and points to the evidence. Review it at each release.

Status: **Met** (implemented and tested), **Partial** (implemented with a known gap), **Operator** (depends on deployment, see [hardening.md](hardening.md)), **Open** (not done).

| ASVS chapter | Status | How Kpivia addresses it | Gaps and notes |
|---|---|---|---|
| V1 Architecture, design, threat modelling | Met | Documented architecture, [threat model](../threat-model.md), [security design](../security-compliance.md), ADRs for lasting decisions, depguard-enforced module boundaries | Threat model is updated per feature, not re-reviewed externally |
| V2 Authentication | Met | Argon2id passwords, lockout and per-address rate limits, MFA (TOTP, WebAuthn, recovery codes, [ADR-0015](../adr/0015-multi-factor-authentication.md)), OIDC and SAML SSO, SCIM token with failure throttling; see [authentication.md](../operations/authentication.md) | Password policy rejects breached passwords (`internal/auth/passwords`) |
| V3 Session management | Met | Server-side sessions, `__Host-` cookie, `HttpOnly`, `SameSite`, CSRF token, idle timeout 30 min and absolute 12 h | |
| V4 Access control | Met | Every endpoint declares `x-kpivia-permission` and has an authorisation test; row and column policies are applied in the query compiler ([ADR-0007](../adr/0007-data-policies-in-the-compiler.md)) | |
| V5 Validation, sanitisation, encoding | Met | OpenAPI-validated requests, parameterised SQL, identifiers quoted through the dialect, strict CSP (no inline script or style), fuzz targets for parsers (`.github/workflows/fuzz.yml`) | Fuzz coverage grows with new parsers |
| V6 Stored cryptography | Met | AES-256-GCM envelope encryption with per-value data keys, KEK from keyring, Vault Transit, AWS KMS, Azure Key Vault or GCP KMS, rotation without re-encrypting data ([encryption.md](../operations/encryption.md)) | FIPS 140-3 build is a later option |
| V7 Error handling and logging | Met | RFC 9457 problem responses without internals, structured logs that exclude secrets, tamper-evident audit log with verification and SIEM export ([audit.md](../operations/audit.md)) | |
| V8 Data protection | Partial | Secrets encrypted at rest, `Cache-Control: no-store` on authentication and SCIM responses, GDPR tooling ([gdpr.md](gdpr.md)), extract retention and erasure | Data source contents are protected by the source's permissions and Kpivia policies, not encrypted by Kpivia |
| V9 Communication | Operator | TLS 1.2+ when Kpivia terminates TLS, HSTS and secure cookies; TLS to data sources configurable | Reverse proxy TLS is the operator's; see [hardening.md](hardening.md) |
| V10 Malicious code | Met | SBOM, signed images, provenance, dependency review, OSV-Scanner, govulncheck, CodeQL, SPDX header check ([supply-chain.md](supply-chain.md)) | |
| V11 Business logic | Met | Rate limits on sign-in, SSO, embed exchange and SCIM failures; job and query timeouts and row limits | |
| V12 Files and resources | Met | Request body limits and type checks on uploads; verify against the ASVS V12 requirements before citing | |
| V13 API and web service | Met | OpenAPI-first with lint (`make lint-api`), content-type checks, SCIM and REST authentication separate | GraphQL is not offered |
| V14 Configuration | Met | Secure defaults, config only through `KPIVIA_*` variables with validation, hardened container image and Helm chart, security headers checked by ZAP rules that fail the build | |

## Evidence in CI

| Check | Where |
|---|---|
| Static analysis (CodeQL, gosec through golangci-lint) | `.github/workflows/codeql.yml`, `ci.yml` |
| Dependency and vulnerability scanning (OSV-Scanner, govulncheck, dependency review) | `.github/workflows/security.yml` |
| Dynamic scan: OWASP ZAP baseline against the Compose stack, secure-default rules set to FAIL in `.zap/rules.tsv` | `.github/workflows/dast.yml` |
| Fuzzing: every Go `Fuzz` target for 20 s on pull requests, longer weekly | `.github/workflows/fuzz.yml`, `scripts/fuzz.sh` |

## Open items

- **External penetration test** with fixes: not yet commissioned. It needs a third party and a budget decision by the project owner. Until it is done, the acceptance criterion "no open high/critical findings" is only established for the automated checks above.
- Verify this table line by line against ASVS 4.0.3 requirements (this is a chapter-level summary) before citing it in a customer questionnaire.
