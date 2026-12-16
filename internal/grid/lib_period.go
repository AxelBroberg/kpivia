// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Period calculations: to-date totals, prior-period values and growth, and
// cohort ages. They are functions, so they compose with every other formula.
func init() {
	// MTD, QTD and YTD restart at the start of the month, quarter or year.
	toDate := func(name, summary string, parts ...string) {
		register(&FuncDef{
			Name: name, Category: "period", Kind: "window", Summary: summary,
			Signature: name + "(values, date [BY group, ...])", Returns: "number",
			Args:     []ArgDef{a("values", "number", "What to add up."), a("date", "date", "The date that orders the rows.")},
			Examples: []Example{ex1(name+"(revenue, order_date)", "Running total since the period began"), ex1(name+"(revenue, order_date BY region)", "Per region")},
			win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
				o.order = []string{c.d.OrderBy(args[1].sql, false, semantic.NullsLast)}
				for _, p := range parts {
					s, err := datePart(c.d, p, args[1].sql)
					if err != nil {
						return "", "", err
					}
					o.partition = append(o.partition, s)
				}
				s, err := c.d.Aggregate(semantic.AggSum, args[0].sql)
				return s + " " + o.clause(""), semantic.TypeDecimal, err
			},
		})
	}
	toDate("YTD", "Total since the start of the year, up to and including each row's date.", "year")
	toDate("QTD", "Total since the start of the quarter, up to and including each row's date.", "year", "quarter")
	toDate("MTD", "Total since the start of the month, up to and including each row's date.", "year", "month")

	// Prior-period values: the total of the rows one unit earlier, compared
	// at the given grain.
	prior := func(name, unit, defGrain, what string) {
		for _, pct := range []bool{false, true} {
			n, sum := name, "The total for "+what+"."
			if pct {
				n, sum = name+"_PCT", "Change against "+what+", as a fraction: 0.1 is 10% up."
			}
			register(&FuncDef{
				Name: n, Category: "period", Kind: "row", Summary: sum + " Rows are matched by period, so group by that period first for the fastest result.",
				Signature: n + `(values, date, ["` + defGrain + `"])`, Returns: "number",
				Args: []ArgDef{a("values", "number", "What to add up."), a("date", "date", "The date that places each row in a period."),
					opt(a("grain", "text", `The period to compare. Default "`+defGrain+`".`))},
				Examples: []Example{ex1(n+"(revenue, order_date)", "Per row, compared with "+what)},
				row:      periodFn(n, unit, defGrain, pct),
			})
		}
	}
	prior("YOY", "year", "month", "the same period a year earlier")
	prior("QOQ", "quarter", "quarter", "the previous quarter")
	prior("MOM", "month", "month", "the previous month")
	prior("WOW", "week", "week", "the previous week")

	register(&FuncDef{
		Name: "COHORT_INDEX", Category: "period", Kind: "row",
		Summary:   "How many whole periods a date is after its cohort's start. Pair with MIN(date BY customer) to get each customer's first date.",
		Signature: `COHORT_INDEX(cohort_start, date, ["month"])`, Returns: "number",
		Args: []ArgDef{a("cohort_start", "date", ""), a("date", "date", ""), opt(a("unit", "text", "day, month, quarter or year. Default month."))},
		Examples: []Example{
			ex1("COHORT_INDEX(MIN(order_date BY customer), order_date)", "Months since a customer's first order"),
		},
		row: func(c *ectx, call *formula.Call, a []*ex) (*ex, *Diagnostic) {
			g := semantic.GrainMonth
			if len(a) > 2 {
				var d *Diagnostic
				if g, d = grainArg(a[2], call.Args[2].Span()); d != nil {
					return nil, d
				}
			}
			s, d := c.dateDiff(call, a[0].sql, a[1].sql, g)
			if d != nil {
				return nil, d
			}
			return &ex{sql: s, typ: semantic.TypeInteger}, nil
		},
	})
}

func periodFn(name, unit, defGrain string, pct bool) func(c *ectx, call *formula.Call, a []*ex) (*ex, *Diagnostic) {
	return func(c *ectx, call *formula.Call, a []*ex) (*ex, *Diagnostic) {
		if c.mode != modeRow || c.from == "" {
			return nil, errAt(call.P, "lookup_context", "%s works on single rows, in a formula or filter step.", name)
		}
		if c.d.Name() == "clickhouse" {
			return nil, errAt(call.P, "unsupported", "ClickHouse does not support period comparisons against the same data.")
		}
		grain := semantic.TimeGrain(defGrain)
		if len(a) > 2 {
			var d *Diagnostic
			if grain, d = grainArg(a[2], call.Args[2].Span()); d != nil {
				return nil, d
			}
		}
		// The row's own date is written with the relation's name, so it is
		// not mistaken for the inner copy of the column.
		cp := *c
		cp.qual = c.from
		own, d := cp.node(call.Args[1])
		if d != nil {
			return nil, d
		}
		t := own.typ
		cur, err := c.d.TruncateTime(own.sql, t, grain)
		if err != nil {
			return nil, errAt(call.P, "unsupported", "%v", err)
		}
		shifted, err := c.d.AddInterval(cur, t, semantic.TimeGrain(unit), -1)
		if err != nil {
			return nil, errAt(call.P, "unsupported", "%v", err)
		}
		inner, err := c.d.TruncateTime(a[1].sql, a[1].typ, grain)
		if err != nil {
			return nil, errAt(call.P, "unsupported", "%v", err)
		}
		sum := func(match string) (string, error) {
			s, err := c.d.Aggregate(semantic.AggSum, a[0].sql)
			if err != nil {
				return "", err
			}
			return "(SELECT " + s + " FROM " + c.from + " AS __l WHERE " + inner + " = " + match + ")", nil
		}
		before, err := sum(shifted)
		if err != nil {
			return nil, errAt(call.P, "unsupported", "%v", err)
		}
		if !pct {
			return &ex{sql: before, typ: semantic.TypeDecimal}, nil
		}
		now, err := sum(cur)
		if err != nil {
			return nil, errAt(call.P, "unsupported", "%v", err)
		}
		return &ex{sql: "(" + now + " / NULLIF(" + before + ", 0) - 1)", typ: semantic.TypeFloat}, nil
	}
}
