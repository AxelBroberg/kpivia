package grid_test

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	sqlitedialect "github.com/AxelBroberg/kpivia/internal/semantic/dialect/sqlite"
)

var allDialects = []string{"postgres", "redshift", "duckdb", "mysql", "sqlite", "snowflake", "trino", "bigquery", "databricks", "clickhouse", "mssql", "oracle"}

var rowFormulas = []string{
	`SIGN(revenue - 100)`, `MOD(qty, 2)`, `TRUNC(revenue / 7)`, `INT(revenue)`, `LOG(revenue, 10)`, `LOG10(revenue)`, `SQUARE(qty)`,
	`LEAST(revenue, 100, qty)`, `GREATEST(revenue, 100)`, `CLAMP(revenue, 10, 500)`, `ZN(revenue)`, `SAFE_DIVIDE(revenue, qty)`,
	`ISEVEN(qty)`, `IF(ISODD(qty), "odd", "even")`, `IF(BETWEEN(revenue, 10, 500), 1, 0)`, `IF(IN(region, "North", "East"), 1, 0)`,
	`IF(NOT_IN(region, "North"), 1, 0)`, `IF(ISNOTBLANK(revenue), 1, 0)`, `NULLIF(region, "East")`, `IF(XOR(qty > 1, revenue > 100), 1, 0)`,
	`LEFT(region, 2)`, `RIGHT(region, 2)`, `MID(region, 2, 3)`, `LTRIM(region)`, `RTRIM(region)`, `FIND("o", region)`,
	`IF(STARTSWITH(region, "No"), 1, 0)`, `IF(ENDSWITH(region, "th"), 1, 0)`, `TEXT(qty) & "x"`, `VALUE("12.5") + 1`, `IF(EXACT(region, "North"), 1, 0)`,
	`DATEDIFF(day, TODAY(), "day")`, `DATEDIFF(day, TODAY(), "month")`, `DATEDIFF(day, TODAY(), "quarter")`, `DATEDIFF(day, TODAY(), "year")`,
	`START_OF_WEEK(day)`, `START_OF_MONTH(day)`, `START_OF_QUARTER(day)`, `START_OF_YEAR(day)`, `END_OF_QUARTER(day)`, `END_OF_YEAR(day)`, `END_OF_MONTH(day)`,
	`IF(ISWEEKEND(day), 1, 0)`, `XLOOKUP(region, region, revenue, 0)`,
}

var groupAggs = []string{
	`STDEV(revenue)`, `STDEVP(revenue)`, `VAR(revenue)`, `VARP(revenue)`, `SPREAD(revenue)`, `CV(revenue)`, `COUNTBLANK(revenue)`,
	`COVAR(revenue, qty)`, `CORREL(revenue, qty)`, `RSQ(revenue, qty)`, `SLOPE(revenue, qty)`, `INTERCEPT(revenue, qty)`,
	`SUMPRODUCT(revenue, qty)`, `WEIGHTED_AVG(revenue, qty)`,
}

func TestNewFunctionsCompileEverywhere(t *testing.T) {
	for _, name := range allDialects {
		d, ok := dialect.ByName(name)
		if !ok {
			t.Fatalf("no dialect %s", name)
		}
		for _, f := range rowFormulas {
			q := steps(grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: f}})
			res, err := grid.Compile(baseQuery(), d, q, grid.Options{})
			if err != nil {
				// XLOOKUP, ClickHouse is documented as unsupported; day maths needs a date.
				if name == "clickhouse" && strings.Contains(f, "XLOOKUP") {
					continue
				}
				if strings.Contains(err.Error(), "date parts are not supported") {
					continue
				}
				t.Errorf("%s: %s: %v", name, f, err)
				continue
			}
			if strings.Contains(res.SQL, "\x00") {
				t.Errorf("%s: %s: unbound marker", name, f)
			}
		}
		for _, f := range groupAggs {
			res, err := grid.Compile(baseQuery(), d, steps(group("g", []string{"region"}, agg("X", f))), grid.Options{})
			if err != nil {
				t.Errorf("%s: %s: %v", name, f, err)
				continue
			}
			if strings.Contains(res.SQL, "\x00") {
				t.Errorf("%s: %s: unbound marker", name, f)
			}
		}
	}
}

// Golden fragments for functions whose SQL differs by engine.
func TestDialectSpecificSQL(t *testing.T) {
	cases := []struct{ dialect, formula, want string }{
		{"postgres", `FIND("a", region)`, `STRPOS(`},
		{"mssql", `FIND("a", region)`, `CHARINDEX(`},
		{"clickhouse", `FIND("a", region)`, `position(`},
		{"sqlite", `FIND("a", region)`, `INSTR(`},
		{"mssql", `MOD(qty, 2)`, `% NULLIF(`},
		{"postgres", `MOD(qty, 2)`, `MOD(`},
		{"mssql", `MID(region, 1, 2)`, `SUBSTRING(`},
		{"postgres", `MID(region, 1, 2)`, `SUBSTR(`},
		{"mysql", `TODAY()`, `CURRENT_DATE`},
		{"mssql", `TODAY()`, `GETDATE()`},
		{"bigquery", `TODAY()`, `CURRENT_DATE()`},
		{"oracle", `TODAY()`, `SYSDATE`},
	}
	for _, c := range cases {
		d, _ := dialect.ByName(c.dialect)
		q := steps(grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: c.formula}})
		res, err := grid.Compile(baseQuery(), d, q, grid.Options{})
		if err != nil {
			t.Errorf("%s %s: %v", c.dialect, c.formula, err)
			continue
		}
		if !strings.Contains(res.SQL, c.want) {
			t.Errorf("%s %s: want %q in\n%s", c.dialect, c.formula, c.want, res.SQL)
		}
	}
}

func TestNewFunctionsLive(t *testing.T) {
	db := openSales(t)
	one := func(expr string) []string {
		t.Helper()
		_, rows := run(t, db, steps(grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: expr}}, grid.Step{ID: "s", Op: grid.OpSelect, Select: &grid.SelectStep{Columns: []grid.SelectColumn{{Name: "region"}, {Name: "X"}}}}))
		var out []string
		for _, r := range rows {
			out = append(out, r[0]+"="+r[1])
		}
		return out
	}
	check := func(expr string, want ...string) {
		t.Helper()
		got := one(expr)
		for _, w := range want {
			found := false
			for _, g := range got {
				if g == w {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: want %s in %v", expr, w, got)
			}
		}
	}
	check(`LEFT(region, 2)`, "North=No", "West=We")
	check(`RIGHT(region, 3)`, "North=rth", "East=ast")
	check(`MID(region, 2, 2)`, "North=or")
	check(`FIND("o", region)`, "North=2", "West=0")
	check(`IF(STARTSWITH(region, "no"), 1, 0)`, "North=1", "West=0")
	check(`IF(ENDSWITH(region, "ST"), 1, 0)`, "East=1", "North=0")
	check(`CLAMP(qty, 2, 4)`, "North=2", "East=4")
	check(`GREATEST(qty, 3)`, "South=3", "East=5")
	check(`LEAST(qty, 3)`, "East=3")
	check(`MOD(qty, 2)`, "East=1")
	check(`TRUNC(0 - 2.5)`, "East=-2")
	check(`XLOOKUP("West", region, qty)`, "North=1", "East=1")
	check(`XLOOKUP(region, region, qty)`, "North=3", "South=4", "West=1")
	check(`XLOOKUP("Nowhere", region, qty, -1)`, "North=-1")
	check(`IF(IN(region, "North", "West"), "y", "n")`, "North=y", "East=n")
	check(`DATEDIFF(DATE_TRUNC(day, "year"), day, "day")`)

	// Statistics over groups.
	_, rows := run(t, db, steps(group("g", []string{"region"}, agg("sd", "STDEV(revenue)"), agg("sp", "SUMPRODUCT(revenue, qty)"), agg("w", "WEIGHTED_AVG(revenue, qty)"), agg("c", "COUNTBLANK(revenue)"))))
	var north []string
	for _, r := range rows {
		if r[0] == "North" {
			north = r
		}
	}
	// North revenues 50, 150, 600 with quantities 1, 2, 3.
	if len(north) < 5 || north[2] != "2150" || north[4] != "0" {
		t.Fatalf("North = %v", north)
	}
	_, rows = run(t, db, steps(group("g", []string{"region"}, agg("r", "CORREL(revenue, qty)"), agg("s", "SLOPE(revenue, qty)"), agg("i", "INTERCEPT(revenue, qty)"))))
	for _, r := range rows {
		if r[0] == "North" && (!strings.HasPrefix(r[1], "0.93") || !strings.HasPrefix(r[2], "275")) {
			t.Fatalf("North regression = %v", r)
		}
	}
	_ = sqlitedialect.New
}

func TestPeriodFunctions(t *testing.T) {
	db := openSales(t)
	sel := func(expr string) map[string]string {
		t.Helper()
		_, rows := run(t, db, steps(
			grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: expr}},
			grid.Step{ID: "s", Op: grid.OpSelect, Select: &grid.SelectStep{Columns: []grid.SelectColumn{{Name: "region"}, {Name: "day"}, {Name: "X"}}}},
		))
		out := map[string]string{}
		for _, r := range rows {
			out[r[0]+"@"+r[1]] = r[2]
		}
		return out
	}
	ytd := sel(`YTD(revenue, day BY region)`)
	if ytd["North@2024-03-05"] != "800" || ytd["North@2024-01-15"] != "50" {
		t.Fatalf("YTD = %v", ytd)
	}
	mtd := sel(`MTD(revenue, day)`)
	if mtd["North@2024-02-10"] != "550" && mtd["South@2024-02-25"] != "550" {
		t.Fatalf("MTD = %v", mtd)
	}
	mom := sel(`MOM(revenue, day)`)
	if mom["North@2024-02-10"] != "140" || mom["North@2024-01-15"] != "NULL" {
		t.Fatalf("MOM = %v", mom)
	}
	pct := sel(`MOM_PCT(revenue, day)`)
	if !strings.HasPrefix(pct["North@2024-02-10"], "2.92") {
		t.Fatalf("MOM_PCT = %v", pct)
	}
	if yoy := sel(`YOY(revenue, day)`); yoy["North@2024-02-10"] != "NULL" {
		t.Fatalf("YOY = %v", yoy)
	}
	co := sel(`COHORT_INDEX(MIN(day BY region), day)`)
	if co["North@2024-03-05"] != "2" || co["North@2024-01-15"] != "0" {
		t.Fatalf("cohort = %v", co)
	}
}

func TestPeriodFunctionsCompileEverywhere(t *testing.T) {
	for _, name := range allDialects {
		d, _ := dialect.ByName(name)
		for _, f := range []string{`YTD(revenue, day)`, `QTD(revenue, day BY region)`, `MTD(revenue, day)`, `YOY(revenue, day)`, `QOQ_PCT(revenue, day)`, `MOM(revenue, day, "day")`, `WOW_PCT(revenue, day)`, `COHORT_INDEX(MIN(day BY region), day, "quarter")`} {
			q := steps(grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "X", Expression: f}})
			_, err := grid.Compile(baseQuery(), d, q, grid.Options{})
			ok := err == nil || strings.Contains(err.Error(), "date parts are not supported")
			sameData := !strings.HasPrefix(f, "YTD") && !strings.HasPrefix(f, "QTD") && !strings.HasPrefix(f, "MTD") && !strings.HasPrefix(f, "COHORT")
			if name == "clickhouse" && sameData {
				ok = true // documented: no correlated subqueries
			}
			if !ok {
				t.Errorf("%s: %s: %v", name, f, err)
			}
		}
	}
}

func TestThroughReplaysAnEarlierPoint(t *testing.T) {
	db := openSales(t)
	q := steps(
		grid.Step{ID: "f", Op: grid.OpFormula, Formula: &grid.FormulaStep{Name: "Double", Expression: "revenue * 2"}},
		group("g", []string{"region"}, agg("Total", "SUM(revenue)")),
	)
	_, all := run(t, db, q)
	q.Through = "f"
	names, upTo := run(t, db, q)
	if len(upTo) != 9 || len(all) != 4 || names[len(names)-1] != "Double" {
		t.Fatalf("through f: %d rows %v; full: %d rows", len(upTo), names, len(all))
	}
	q.Through = "nope"
	if err := q.Validate(); err == nil {
		t.Fatal("an unknown step id must be refused")
	}
}
