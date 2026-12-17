// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"fmt"
	"strings"
	"testing"
)

func TestMsgsFallbackOrder(t *testing.T) {
	s := &Service{deps: Deps{DefaultLanguage: "fr"}}
	for saved, want := range map[string]string{"sv": "Rapport: x", "nl-BE": "Rapport: x", "de-BE": "Bericht: x", "": "Rapport : x", "zz": "Rapport : x"} {
		if got := fmt.Sprintf(s.msgsFor(saved).reportSubject, "x"); got != want {
			t.Errorf("saved %q: subject %q, want %q", saved, got, want)
		}
	}
	e := &Service{}
	if got := fmt.Sprintf(e.msgsFor("").reportSubject, "x"); got != "Report: x" {
		t.Errorf("default subject %q", got)
	}
}

func TestMsgsAreWellFormed(t *testing.T) {
	for lang, m := range allMsgs {
		for name, f := range map[string]string{
			"reportSubject": m.reportSubject, "notice": m.notice, "reportRan": m.reportRan, "attachedAs": m.attachedAs,
			"rows": m.rows, "alertFiring": m.alertFiring, "alertFiringText": m.alertFiringText, "alertNoData": m.alertNoData,
			"alertNoDataText": m.alertNoDataText, "alertOK": m.alertOK, "alertOKText": m.alertOKText, "alertValue": m.alertValue,
		} {
			if f == "" {
				t.Errorf("%s.%s is empty", lang, name)
			}
		}
		if got := fmt.Sprintf(m.alertFiringText, "A", "B"); strings.Contains(got, "%!") {
			t.Errorf("%s: %q", lang, got)
		}
		if got := fmt.Sprintf(m.rows, 3); !strings.Contains(got, "3") {
			t.Errorf("%s rows: %q", lang, got)
		}
	}
}

func TestExplainVerdictEnglishMatchesDetector(t *testing.T) {
	cond, err := ParseCondition([]byte(`{"kind":"anomaly","column":"revenue","timeColumn":"day"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tab := range []*Table{series(60, 0), series(60, 400), series(8, 400)} {
		out, err := cond.Evaluate(tab, nil)
		if err != nil || out.Verdict == nil {
			t.Fatalf("%+v %v", out, err)
		}
		if got := allMsgs["en"].explainVerdict(*out.Verdict); got != out.Detail {
			t.Errorf("english explanation %q differs from the detector's %q", got, out.Detail)
		}
		for lang, m := range allMsgs {
			if got := m.explainVerdict(*out.Verdict); got == "" || strings.Contains(got, "%!") {
				t.Errorf("%s: %q", lang, got)
			}
		}
	}
}
