// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func loadShop(t *testing.T) *semantic.Project {
	t.Helper()
	p, issues := semantic.LoadFiles([]string{"testdata/shop"}, semantic.ValidateOptions{})
	for _, is := range issues {
		t.Errorf("unexpected issue: %s", is)
	}
	if p == nil || len(p.Models) != 2 {
		t.Fatalf("loaded %v", p)
	}
	// Files load in name order; put orders first to match the cases below.
	p.Models = []*semantic.Model{p.Model("orders"), p.Model("customers")}
	return p
}

func TestLoadShop(t *testing.T) {
	p := loadShop(t)
	o := p.Model("orders")
	if o == nil || o.Table.Schema != "shop" || o.Measure("revenue").Agg != semantic.AggSum {
		t.Fatalf("orders = %+v", o)
	}
	if got := o.Measure("completed_revenue").Filters[0].Values; !reflect.DeepEqual(got, []any{"completed"}) {
		t.Errorf("filter values = %#v", got)
	}
	if p.Model("customers").Dimension("email").PII != semantic.PIIEmail {
		t.Error("pii tag lost")
	}
}

func TestYAMLRoundTrip(t *testing.T) {
	p := loadShop(t)
	data, err := semantic.MarshalYAML(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := semantic.ParseYAML(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !reflect.DeepEqual(p, q) {
		t.Errorf("round trip changed the project:\n%s", data)
	}
}

// invalid lists broken models and the error each must produce. Each case
// edits a fresh copy of the shop project.
var invalid = []struct {
	name string
	edit func(p *semantic.Project)
	path string
	msg  string
}{
	{"bad model name", func(p *semantic.Project) { p.Models[0].Name = "Orders" }, "models[0].name", `invalid model name "Orders"`},
	{"duplicate model", func(p *semantic.Project) { p.Models[1].Name = "orders" }, "models[1].name", `duplicate model name "orders"`},
	{"no source", func(p *semantic.Project) { p.Models[0].Table = nil }, "models[0]", "a source is required"},
	{"two sources", func(p *semantic.Project) { p.Models[0].SQL = "select 1" }, "models[0]", "set either table or sql"},
	{"sql not select", func(p *semantic.Project) { p.Models[0].Table, p.Models[0].SQL = nil, "DELETE FROM orders" }, "models[0].sql", "single SELECT"},
	{"sql two statements", func(p *semantic.Project) { p.Models[0].Table, p.Models[0].SQL = nil, "select 1; drop table x" }, "models[0].sql", "without semicolons"},
	{"no data source", func(p *semantic.Project) { p.Models[0].DataSource = "" }, "models[0].data_source", "data source is required"},
	{"bad type", func(p *semantic.Project) { p.Models[0].Dimensions[1].Type = "strng" }, "models[0].dimensions[1].type", `unknown type "strng"`},
	{"type suggestion", func(p *semantic.Project) { p.Models[0].Dimensions[1].Type = "strng" }, "models[0].dimensions[1].type", `did you mean "string"?`},
	{"missing type", func(p *semantic.Project) { p.Models[0].Dimensions[1].Type = "" }, "models[0].dimensions[1].type", "type is required"},
	{"duplicate field", func(p *semantic.Project) { p.Models[0].Measures[0].Name = "status" }, "models[0].measures[0].name", `already used by a dimension`},
	{"grain on string", func(p *semantic.Project) { p.Models[0].Dimensions[1].TimeGrains = []semantic.TimeGrain{"day"} }, "models[0].dimensions[1].time_grains", "only to date and timestamp"},
	{"hour on date", func(p *semantic.Project) { p.Models[1].Dimensions[3].TimeGrains = []semantic.TimeGrain{"hour"} }, "models[1].dimensions[3].time_grains[0]", "a date has no hour grain"},
	{"bad grain", func(p *semantic.Project) { p.Models[0].Dimensions[2].TimeGrains = []semantic.TimeGrain{"mnth"} }, "models[0].dimensions[2].time_grains[0]", `did you mean "month"?`},
	{"bad agg", func(p *semantic.Project) { p.Models[0].Measures[1].Agg = "summ" }, "models[0].measures[1].agg", `did you mean "sum"?`},
	{"sum without column", func(p *semantic.Project) { p.Models[0].Measures[1].Column = "" }, "models[0].measures[1]", "sum needs a column"},
	{"column and expr", func(p *semantic.Project) { p.Models[0].Measures[1].Expr = "${amount} * 2" }, "models[0].measures[1]", "either column or expr"},
	{"expr semicolon", func(p *semantic.Project) {
		p.Models[0].Measures[1].Column, p.Models[0].Measures[1].Expr = "", "${amount}; drop table x"
	}, "models[0].measures[1].expr", "semicolons"},
	{"expr comment", func(p *semantic.Project) {
		p.Models[0].Measures[1].Column, p.Models[0].Measures[1].Expr = "", "${amount} -- x"
	}, "models[0].measures[1].expr", "comments"},
	{"expr parens", func(p *semantic.Project) {
		p.Models[0].Measures[1].Column, p.Models[0].Measures[1].Expr = "", "(${amount}"
	}, "models[0].measures[1].expr", "unbalanced"},
	{"expr bad ref", func(p *semantic.Project) {
		p.Models[0].Measures[1].Column, p.Models[0].Measures[1].Expr = "", "${amount"
	}, "models[0].measures[1].expr", "unterminated"},
	{"unknown join", func(p *semantic.Project) { p.Models[0].Joins[0].Model = "customer" }, "models[0].joins[0].model", `unknown model "customer" (did you mean "customers"?)`},
	{"self join", func(p *semantic.Project) { p.Models[0].Joins[0].Model = "orders" }, "models[0].joins[0].model", "self-joins"},
	{"bad relationship", func(p *semantic.Project) { p.Models[0].Joins[0].Relationship = "many" }, "models[0].joins[0].relationship", "unknown relationship"},
	{"no keys", func(p *semantic.Project) { p.Models[0].Joins[0].On = nil }, "models[0].joins[0].on", "at least one key"},
	{"cross source join", func(p *semantic.Project) { p.Models[1].DataSource = "crm" }, "models[0].joins[0].model", "across data sources"},
	{"unknown filter dim", func(p *semantic.Project) { p.Models[0].Measures[2].Filters[0].Dimension = "stats" }, "models[0].measures[2].filters[0].dimension", `unknown dimension "stats" in model "orders" (did you mean "status"?)`},
	{"unjoined filter", func(p *semantic.Project) { p.Models[0].Joins = nil }, "models[0].segments[0].filters[0].dimension", `not joined`},
	{"bad op", func(p *semantic.Project) { p.Models[0].Measures[2].Filters[0].Op = "equals" }, "models[0].measures[2].filters[0].op", "unknown operator"},
	{"arity", func(p *semantic.Project) { p.Models[0].Measures[2].Filters[0].Values = nil }, "models[0].measures[2].filters[0].values", "eq needs exactly one value"},
	{"between arity", func(p *semantic.Project) {
		p.Models[0].Measures[2].Filters[0].Op, p.Models[0].Measures[2].Filters[0].Values = "between", []any{1, 2, 3}
	}, "models[0].measures[2].filters[0].values", "between takes exactly 2 values, got 3"},
	{"non-scalar value", func(p *semantic.Project) { p.Models[0].Measures[2].Filters[0].Values = []any{map[string]any{"a": 1}} }, "models[0].measures[2].filters[0].values[0]", "strings, numbers or booleans"},
	{"null value", func(p *semantic.Project) { p.Models[0].Measures[2].Filters[0].Values = []any{nil} }, "models[0].measures[2].filters[0].values[0]", "strings, numbers or booleans"},
	{"contains on number", func(p *semantic.Project) {
		p.Models[0].Measures[2].Filters[0].Dimension, p.Models[0].Measures[2].Filters[0].Op = "id", "contains"
	}, "models[0].measures[2].filters[0].op", "applies to string dimensions"},
	{"empty segment", func(p *semantic.Project) { p.Models[0].Segments[0].Filters = nil }, "models[0].segments[0].filters", "at least one filter"},
	{"bad pii", func(p *semantic.Project) { p.Models[1].Dimensions[1].PII = "secret" }, "models[1].dimensions[1].pii", "unknown PII kind"},
	{"bad identifier", func(p *semantic.Project) { p.Models[0].Dimensions[1].Column = "a\x00b" }, "models[0].dimensions[1].column", "control character"},
	{"version", func(p *semantic.Project) { p.Version = 2 }, "version", "unsupported version 2"},
	{"metric type", func(p *semantic.Project) { p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "ratoi"}} }, "models[0].metrics[0].type", `did you mean "ratio"?`},
	{"ratio refs", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "ratio", Numerator: "revenu", Denominator: "order_count"}}
	}, "models[0].metrics[0]", `unknown measure or metric "revenu" in model "orders" (did you mean "revenue"?)`},
	{"ratio unjoined", func(p *semantic.Project) {
		p.Models[0].Joins = nil
		p.Models[0].Segments = nil
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "ratio", Numerator: "revenue", Denominator: "customers.customer_count"}}
	}, "models[0].metrics[0]", `not joined`},
	{"derived syntax", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "derived", Expr: "${revenue}; DROP TABLE x"}}
	}, "models[0].metrics[0].expr", `unexpected ";"`},
	{"derived raw sql", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "derived", Expr: "abs(${revenue})"}}
	}, "models[0].metrics[0].expr", `unexpected "a"`},
	{"metric cycle", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "a", Type: "derived", Expr: "${b} + 1"}, {Name: "b", Type: "derived", Expr: "${a} * 2"}}
	}, "models[0].metrics[0]", `references itself`},
	{"cumulative avg", func(p *semantic.Project) {
		p.Models[0].Measures = append(p.Models[0].Measures, &semantic.Measure{Name: "avg_amount", Agg: "avg", Column: "amount"})
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "cumulative", Measure: "avg_amount", TimeDimension: "ordered_at"}}
	}, "models[0].metrics[0].measure", "needs a sum, count, min or max"},
	{"pop time dim", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "period_over_period", Measure: "revenue", TimeDimension: "status", Grain: "year"}}
	}, "models[0].metrics[0].time_dimension", "not a date or timestamp"},
	{"pop grain", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "m", Type: "period_over_period", Measure: "revenue", TimeDimension: "ordered_at"}}
	}, "models[0].metrics[0].grain", "grain is required"},
	{"metric name clash", func(p *semantic.Project) {
		p.Models[0].Metrics = []*semantic.Metric{{Name: "revenue", Type: "derived", Expr: "1"}}
	}, "models[0].metrics[0].name", "already used by a measure"},
}

func TestValidateRejects(t *testing.T) {
	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			p := loadShop(t)
			c.edit(p)
			issues := semantic.Validate(p, semantic.ValidateOptions{})
			err := issues.Err()
			var ve *semantic.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("no error; issues: %v", issues)
			}
			for _, is := range ve.Issues {
				if is.Severity == semantic.SeverityError && is.Path == c.path && strings.Contains(is.Message, c.msg) {
					return
				}
			}
			t.Errorf("want error at %s containing %q; got:\n%v", c.path, c.msg, err)
		})
	}
}

func TestValidateWarnings(t *testing.T) {
	p := loadShop(t)
	p.Models[0].PrimaryKey = nil
	p.Models[1].PrimaryKey = nil
	p.Models[1].Joins = []*semantic.Join{{Model: "orders", Relationship: semantic.OneToMany, On: []semantic.JoinKey{{From: "id", To: "customer_id"}}}}
	issues := semantic.Validate(p, semantic.ValidateOptions{})
	if issues.HasErrors() {
		t.Fatalf("unexpected errors: %v", issues)
	}
	var msgs []string
	for _, is := range issues {
		msgs = append(msgs, is.String())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		`measures of "customers" grouped by dimensions of "orders" can be double counted`,
		`join to "orders" can multiply rows of "customers"`,
		`equally short join paths`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing warning %q in:\n%s", want, all)
		}
	}
}

type catalog map[string][]semantic.Column

func (c catalog) Columns(ds string, t semantic.TableRef) ([]semantic.Column, bool) {
	cols, ok := c[ds+":"+strings.Join(t.Parts(), ".")]
	return cols, ok
}

func TestValidateCatalog(t *testing.T) {
	cat := catalog{
		"warehouse:shop.orders": {
			{Name: "id", Type: semantic.TypeInteger}, {Name: "status", Type: semantic.TypeString},
			{Name: "ordered_at", Type: semantic.TypeTimestamp}, {Name: "customer_id", Type: semantic.TypeInteger},
		},
		"warehouse:shop.customers": {
			{Name: "id", Type: semantic.TypeInteger}, {Name: "email", Type: semantic.TypeString},
			{Name: "country", Type: semantic.TypeString}, {Name: "created_on", Type: semantic.TypeDate},
		},
	}
	p := loadShop(t)
	p.Models[0].Joins[0].On[0].To = "ident"
	issues := semantic.Validate(p, semantic.ValidateOptions{Catalog: cat})
	all := ""
	for _, is := range issues {
		all += is.String() + "\n"
	}
	for _, want := range []string{
		`error: models[0].measures[1].column: column "amount" not found in shop.orders`,
		`error: models[0].joins[0].on[0].to: column "ident" not found in model "customers"`,
		`warning: models[0].dimensions[2].type: declared timestamptz but column "ordered_at" is timestamp`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	p.Models[1].Table.Name = "clients"
	if all := semantic.Validate(p, semantic.ValidateOptions{Catalog: cat}); !strings.Contains(all.Err().Error(), "table shop.clients not found") {
		t.Errorf("missing table not reported: %v", all.Err())
	}
}

func TestLoadReportsLines(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.yaml", `version: 1
models:
  - name: a
    data_source: dw
    table: {name: a}
    dimensions:
      - name: x
        type: strng
`)
	write("b.yml", `version: 1
models:
  - name: b
    data_source: dw
    table: {name: b}
    dimensions:
      - name: y
        typo: string
`)
	write("notes.txt", "ignored")
	_, issues := semantic.LoadFiles([]string{dir}, semantic.ValidateOptions{})
	if len(issues) == 0 {
		t.Fatal("no issues")
	}
	got := issues[0]
	if got.File != filepath.Join(dir, "b.yml") || got.Line != 8 || !strings.Contains(got.Message, "field typo not found") {
		t.Errorf("parse error = %+v", got)
	}

	write("b.yml", "version: 1\nmodels: []\n")
	_, issues = semantic.LoadFiles([]string{dir}, semantic.ValidateOptions{})
	if len(issues) != 1 || issues[0].Line != 8 || issues[0].File != filepath.Join(dir, "a.yaml") || issues[0].Path != "models[0].dimensions[0].type" {
		t.Errorf("issues = %v", issues)
	}
	if s := issues[0].String(); !strings.HasPrefix(s, filepath.Join(dir, "a.yaml")+":8: error: models[0].dimensions[0].type: unknown type") {
		t.Errorf("String() = %q", s)
	}
}

func TestParseRejects(t *testing.T) {
	for name, doc := range map[string]string{
		"empty":     "",
		"aliases":   "version: 1\nmodels:\n  - &m {name: a, data_source: d, table: {name: t}}\n  - *m\n",
		"two docs":  "version: 1\n---\nversion: 1\n",
		"not a map": "- 1\n",
		"unknown":   "version: 1\nmodel: []\n",
	} {
		if _, err := semantic.ParseYAML([]byte(doc)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}
