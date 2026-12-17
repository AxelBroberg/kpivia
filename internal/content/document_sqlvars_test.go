// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestScanSQLPlaceholders(t *testing.T) {
	sql := "select {{a}}, '{{lit}}', \"{{id}}\", {{ b }} -- {{c}}\n/* {{d}} */ $$ {{e}} $$ $t$ {{f}} $t$ {{a}} $1 {1}"
	found, hidden := ScanSQLPlaceholders(sql)
	var names []string
	for _, f := range found {
		names = append(names, f.Name)
		if sql[f.Start:f.End][:2] != "{{" {
			t.Fatalf("bad offsets for %s", f.Name)
		}
	}
	if got := strings.Join(names, ","); got != "a,b,a" {
		t.Fatalf("found %s", got)
	}
	if got := strings.Join(hidden, ","); got != "lit,id,c,d,e,f" {
		t.Fatalf("hidden %s", got)
	}
}

func sqlDoc(query string) string {
	return fmt.Sprintf(`{"schemaVersion":1,"prompts":[
 {"id":"p1","label":"Year","type":"number","default":2026},
 {"id":"p2","label":"Regions","type":"text","multi":true},
 {"id":"p3","label":"Name","type":"text"}],
"queries":[{"id":"q1","name":"Raw","query":%s}],"reports":[]}`, query)
}

func TestValidateSQLVariables(t *testing.T) {
	ok := `{"kind":"sql","dataSourceId":"d","sql":"select * from t where y = {{year}} and n = {{name}} and y2 = {{year}}",
 "variables":[{"name":"year","type":"number","default":2026,"prompt":"p1"},{"name":"name","type":"text","default":"x"}]}`
	if err := ValidateDocument([]byte(sqlDoc(ok))); err != nil {
		t.Fatalf("valid rejected: %v", err)
	}
	if err := ValidateDocument([]byte(sqlDoc(`{"kind":"sql","dataSourceId":"d","sql":"select 1"}`))); err != nil {
		t.Fatalf("plain SQL rejected: %v", err)
	}
	cases := map[string]string{
		"undeclared": `{"kind":"sql","sql":"select {{a}}","variables":[]}`,
		"unused":     `{"kind":"sql","sql":"select 1","variables":[{"name":"a","type":"text","default":"x"}]}`,
		"twice":      `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"text","default":"x"},{"name":"a","type":"text","default":"x"}]}`,
		"name":       `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a b","type":"text","default":"x"}]}`,
		"type":       `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"blob","default":"x"}]}`,
		"default":    `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"number","default":"x"}]}`,
		"no value":   `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"text"}]}`,
		"no prompt":  `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"text","prompt":"zz"}]}`,
		"prompt typ": `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"text","prompt":"p1"}]}`,
		"multi":      `{"kind":"sql","sql":"select {{a}}","variables":[{"name":"a","type":"text","prompt":"p2"}]}`,
		"in literal": `{"kind":"sql","sql":"select '{{a}}'","variables":[{"name":"a","type":"text","default":"x"}]}`,
		"in comment": `{"kind":"sql","sql":"select 1 -- {{a}}","variables":[{"name":"a","type":"text","default":"x"}]}`,
		"bad list":   `{"kind":"sql","sql":"select 1","variables":{"a":1}}`,
		"too many": `{"kind":"sql","sql":"select 1","variables":[` +
			strings.TrimSuffix(strings.Repeat(`{"name":"a","type":"text","default":"x"},`, MaxSQLVariables+1), ",") + `]}`,
	}
	for name, q := range cases {
		err := ValidateDocument([]byte(sqlDoc(q)))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}
