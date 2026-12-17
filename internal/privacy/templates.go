// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package privacy

import (
	"fmt"
	"strings"
)

// TemplateRoPA and TemplateDPIA name the generated documents.
const (
	TemplateRoPA = "ropa"
	TemplateDPIA = "dpia"
)

// Template returns a Markdown draft of the record of processing activities
// (Art. 30) or of a data protection impact assessment (Art. 35), filled in
// from the inventory. Fields only the operator can answer are marked
// "TODO".
func (s *Service) Template(kind string) (string, error) {
	switch kind {
	case TemplateRoPA:
		return s.ropa(), nil
	case TemplateDPIA:
		return s.dpia(), nil
	}
	return "", fmt.Errorf("privacy: unknown template %q", kind)
}

func (s *Service) retentionTable() string {
	if len(s.retention) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n| Setting | Value | Configured with |\n|---|---|---|\n")
	for _, r := range s.retention {
		fmt.Fprintf(&b, "| %s | %s | `%s` |\n", r.Name, r.Value, r.Setting)
	}
	return b.String()
}

func (s *Service) ropa() string {
	var b strings.Builder
	fmt.Fprintf(&b, `# Record of processing activities (GDPR Art. 30): %s

> Draft generated from the Kpivia personal data inventory. Rows describe what
> the software stores; the operator completes everything marked TODO and
> reviews the legal bases. Keep the result with your other records.

## Controller

- Name and contact details: TODO
- Joint controller, if any: TODO
- Representative in the EU, if any: TODO
- Data protection officer, if any: TODO

## Processing activity: business intelligence with Kpivia

- Purpose: reporting, analysis and sharing of the organisation's own data; sign-in and access control for the people who use it.
- Categories of data subjects: employees and other users, service accounts, external report recipients. Data in connected sources may concern further groups (customers, patients, ...): TODO list them per data source.
- Recipients: administrators of the installation; processors you use for hosting, email delivery and backups: TODO
- Transfers to third countries: TODO (Kpivia itself sends nothing to third parties unless you configure it to; telemetry exports nothing unless configured)
- Security measures (Art. 32): see the security and compliance documentation shipped with Kpivia (encryption of secrets, hash-chained audit log, role-based access, row-level data policies, two-step verification).

## Personal data Kpivia stores about its users
`, s.instance)
	for _, c := range categories {
		fmt.Fprintf(&b, `
### %s

- Data subjects: %s
- Data: %s
- Purpose: %s
- Suggested legal basis: %s (operator to confirm)
- Retention: %s
- Erasure: %s
`, c.Name, c.Subjects, strings.Join(c.Fields, ", "), c.Purpose, c.LegalBasis, c.Retention, c.Erasure)
	}
	b.WriteString("\n## Retention settings in effect\n")
	if t := s.retentionTable(); t != "" {
		b.WriteString(t)
	} else {
		b.WriteString("\nTODO\n")
	}
	b.WriteString("\n## Data in connected data sources\n\nKpivia reads data from the sources you connect and keeps only extracts you create and results in its cache. List each data source that holds personal data, its purpose, legal basis and retention: TODO\n")
	return b.String()
}

func (s *Service) dpia() string {
	var b strings.Builder
	fmt.Fprintf(&b, `# Data protection impact assessment (GDPR Art. 35): %s

> Draft generated from the Kpivia personal data inventory. A DPIA is needed
> when processing is likely to result in a high risk to people, for example
> large-scale profiling or sensitive data. Complete the TODO items, decide, and
> keep the result with your records.

## 1. Description of the processing

- Nature: self-hosted business intelligence. People sign in, query data sources and share dashboards and reports.
- Scope: users of the installation, and personal data held in connected data sources: TODO
- Context: TODO (who the people are, what they expect, any vulnerable groups)
- Purposes: TODO
- Personal data processed by Kpivia itself:
`, s.instance)
	for _, c := range categories {
		fmt.Fprintf(&b, "  - %s: %s\n", c.Name, strings.Join(c.Fields, ", "))
	}
	b.WriteString(`
## 2. Necessity and proportionality

- Legal basis per category: see the record of processing activities.
- Data minimisation: Kpivia stores no analytics about people beyond the audit log and query history. Row- and column-level data policies limit what each person sees; columns marked as personal data can be masked.
- Retention: see the retention settings in the record of processing activities.
- Rights of data subjects: access and portability (data export), erasure (pseudonymising the audit log), rectification (user editing) are available in the admin area. Objection and restriction: TODO describe your process.
- Processors and transfers: TODO

## 3. Risks to people

Rate each as low, medium or high likelihood and severity, and add your own.

| Risk | Likelihood | Severity | Measures in Kpivia | Residual risk |
|---|---|---|---|---|
| Unauthorised access to personal data in reports | TODO | TODO | Deny-by-default roles, per-content grants, row and column policies, audit of access | TODO |
| Account takeover | TODO | TODO | Argon2id hashing, breached-password check, two-step verification, lockout, session controls | TODO |
| Excessive access over time | TODO | TODO | Access review report (ISO 27001 A.5.18), SCIM deprovisioning | TODO |
| Personal data kept longer than needed | TODO | TODO | Retention settings, audit pseudonymisation, erasure | TODO |
| Exfiltration through exports and scheduled delivery | TODO | TODO | Export permission, audited exports, delivery egress allow-list | TODO |
| Loss or tampering of audit evidence | TODO | TODO | Hash-chained, append-only audit log with verification | TODO |

## 4. Measures to address the risks

TODO: additional organisational measures (training, procedures, contracts).

## 5. Outcome

- Advice of the data protection officer: TODO
- Views of data subjects or their representatives, where appropriate: TODO
- Decision and date: TODO
- If a high residual risk remains: consult the supervisory authority before processing (Art. 36).
- Review date: TODO
`)
	return b.String()
}
