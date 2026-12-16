// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"strings"
	"testing"
)

const goodReport = `{"schemaVersion":1,"page":{"size":"A4","orientation":"portrait","margins":{"top":10,"left":10}},
"parameters":[{"name":"year","type":"number"}],
"datasets":[{"name":"main","query":{"model":"sales"}}],
"groups":[{"name":"customer","field":"customer","sort":"asc"}],
"bands":[{"id":"ph","type":"pageHeader","height":15},
{"id":"gh","type":"groupHeader","group":"customer","height":8},
{"id":"d","type":"detail","height":6,"elements":[{"type":"field","field":"amount"},{"type":"expression","expr":"[amount]*2","visibleIf":"@year > 2000"}]},
{"id":"gf","type":"groupFooter","group":"customer","height":8},
{"id":"pf","type":"pageFooter","height":10}]}`

func TestValidateReportAcceptsLinkedSubreport(t *testing.T) {
	d := strings.Replace(goodReport, `{"type":"field","field":"amount"}`,
		`{"type":"subreport","reportId":"0198d000-0000-7000-8000-0000000000aa","linkField":"customer","linkParam":"who"}`, 1)
	if err := ValidateReport([]byte(d)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateReport(t *testing.T) {
	if err := ValidateReport([]byte(goodReport)); err != nil {
		t.Fatalf("valid report rejected: %v", err)
	}
	cases := map[string]string{
		"version":   strings.Replace(goodReport, `"schemaVersion":1`, `"schemaVersion":2`, 1),
		"page size": strings.Replace(goodReport, `"A4"`, `"B7"`, 1),
		"margin":    strings.Replace(goodReport, `"top":10`, `"top":500`, 1),
		"no data":   strings.Replace(goodReport, `[{"name":"main","query":{"model":"sales"}}]`, `[]`, 1),
		"param":     strings.Replace(goodReport, `"type":"number"`, `"type":"blob"`, 1),
		"group ref": strings.Replace(goodReport, `"group":"customer","height":8},
{"id":"d"`, `"group":"nope","height":8},
{"id":"d"`, 1),
		"dup band":  strings.Replace(goodReport, `"id":"pf","type":"pageFooter"`, `"id":"pf","type":"pageHeader"`, 1),
		"band type": strings.Replace(goodReport, `"type":"detail"`, `"type":"sidebar"`, 1),
		"height":    strings.Replace(goodReport, `"height":6`, `"height":-1`, 1),
		"element":   strings.Replace(goodReport, `"type":"field"`, `"type":"script"`, 1),
		"expr":      strings.Replace(goodReport, `{"type":"field","field":"amount"}`, `{"type":"expression","expr":"1 +"}`, 1),
		"no expr":   strings.Replace(goodReport, `{"type":"field","field":"amount"}`, `{"type":"expression"}`, 1),
		"visibleIf": strings.Replace(goodReport, `"id":"pf","type":"pageFooter"`, `"id":"pf","visibleIf":"[a","type":"pageFooter"`, 1),
		"sub id":    strings.Replace(goodReport, `{"type":"field","field":"amount"}`, `{"type":"subreport","reportId":"nope"}`, 1),
		"sub link":  strings.Replace(goodReport, `{"type":"field","field":"amount"}`, `{"type":"subreport","reportId":"0198d000-0000-7000-8000-0000000000aa","linkField":"customer"}`, 1),
		"types":     `{"schemaVersion":"1"}`,
		"too big":   goodReport + strings.Repeat(" ", MaxDefinitionSize),
	}
	for name, def := range cases {
		err := ValidateReport([]byte(def))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}
