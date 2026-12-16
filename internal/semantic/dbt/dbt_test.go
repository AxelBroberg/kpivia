// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dbt_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dbt"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

var update = flag.Bool("update", false, "rewrite golden files")

var opts = dbt.Options{DataSource: "warehouse"}

// render is the import as a reviewable text: notes, issues, then models.
func render(t *testing.T, res *dbt.Result) string {
	t.Helper()
	var b strings.Builder
	for _, n := range res.Notes {
		b.WriteString("# note: " + n.String() + "\n")
	}
	for _, is := range res.Issues {
		b.WriteString("# issue: " + is.String() + "\n")
	}
	y, err := semantic.MarshalYAML(res.Project)
	if err != nil {
		t.Fatal(err)
	}
	b.Write(y)
	return b.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs (run with -update and review):\n%s", name, got)
	}
}

func TestImportProject(t *testing.T) {
	for _, name := range []string{"current", "legacy"} {
		t.Run(name, func(t *testing.T) {
			res, err := dbt.ImportProject(os.DirFS(filepath.Join("testdata", name)), opts)
			if err != nil {
				t.Fatal(err)
			}
			if res.Issues.HasErrors() {
				t.Errorf("imported models have errors:\n%s", render(t, res))
			}
			compileAll(t, res.Project)
			golden(t, name+".yaml", render(t, res))
		})
	}
}

func TestImportManifest(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	res, err := dbt.ImportManifest(f, dbt.Options{DataSource: "warehouse", Catalog: "lake"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Issues.HasErrors() {
		t.Errorf("imported models have errors:\n%s", render(t, res))
	}
	compileAll(t, res.Project)
	golden(t, "manifest.yaml", render(t, res))
}

func TestImportErrors(t *testing.T) {
	if _, err := dbt.ImportProject(os.DirFS("testdata/current"), dbt.Options{}); err == nil {
		t.Error("missing data source accepted")
	}
	if _, err := dbt.ImportProject(os.DirFS("testdata/current"), dbt.Options{DataSource: "x", Schema: "a\x00b"}); err == nil {
		t.Error("invalid schema accepted")
	}
	if _, err := dbt.ImportProject(os.DirFS("testdata"), opts); err == nil || !strings.Contains(err.Error(), "dbt_project.yml") {
		t.Errorf("directory without dbt_project.yml: %v", err)
	}
	for _, in := range []string{`{`, `{"semantic_models": {}}`, `[]`} {
		if _, err := dbt.ImportManifest(strings.NewReader(in), opts); err == nil {
			t.Errorf("manifest %q accepted", in)
		}
	}
}

// compileAll compiles every visible measure and metric of every model, each
// grouped by the model's first time dimension at its finest grain, so that the
// import is known to produce queryable models.
func compileAll(t *testing.T, p *semantic.Project) {
	t.Helper()
	for _, m := range p.Models {
		var td *semantic.Dimension
		for _, d := range m.Dimensions {
			if d.Type.Temporal() {
				td = d
				break
			}
		}
		var fields []string
		for _, x := range m.Measures {
			fields = append(fields, x.Name)
		}
		for _, x := range m.Metrics {
			fields = append(fields, x.Name)
		}
		for _, f := range fields {
			q := &semantic.Query{Measures: []string{m.Name + "." + f}}
			if td != nil {
				grain := semantic.GrainDay
				if len(td.TimeGrains) > 0 {
					grain = td.TimeGrains[0]
				}
				q.Dimensions = []semantic.QueryDim{{Field: m.Name + "." + td.Name, Grain: grain}}
			}
			if _, err := semantic.Compile(p, postgres.New(), q, semantic.CompileOptions{}); err != nil {
				t.Errorf("compile %s.%s: %v", m.Name, f, err)
			}
		}
	}
}

// TestJaffleShop imports dbt Labs' jaffle-shop project when
// KPIVIA_DBT_JAFFLE_SHOP points at a checkout (CI clones a pinned commit).
func TestJaffleShop(t *testing.T) {
	dir := os.Getenv("KPIVIA_DBT_JAFFLE_SHOP")
	if dir == "" {
		t.Skip("KPIVIA_DBT_JAFFLE_SHOP is not set")
	}
	res, err := dbt.ImportProject(os.DirFS(dir), opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range res.Notes {
		t.Errorf("skipped: %s", n)
	}
	for _, is := range res.Issues {
		t.Errorf("issue: %s", is)
	}
	want := []string{"customers", "locations", "order_items", "orders", "products", "supplies"}
	var got []string
	for _, m := range res.Project.Models {
		got = append(got, m.Name)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("models = %v, want %v", got, want)
	}
	for _, name := range []string{"orders.order_total", "orders.new_customer_orders", "order_items.food_revenue_pct", "order_items.revenue_growth_mom", "order_items.order_gross_profit", "order_items.cumulative_revenue", "customers.average_order_value"} {
		mod, f, _ := strings.Cut(name, ".")
		m := res.Project.Model(mod)
		if m == nil || (m.Measure(f) == nil && m.Metric(f) == nil) {
			t.Errorf("%s was not imported", name)
		}
	}
	compileAll(t, res.Project)
}
