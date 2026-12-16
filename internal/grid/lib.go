// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"errors"
	"fmt"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func a(name, typ, desc string) ArgDef { return ArgDef{Name: name, Type: typ, Description: desc} }
func opt(d ArgDef) ArgDef             { d.Optional = true; return d }
func rest(d ArgDef) ArgDef            { d.Variadic = true; d.Optional = true; return d }
func ex1(f, desc string) Example      { return Example{Formula: f, Description: desc} }

func (c *ectx) fn(name string, typ semantic.DataType, args ...string) *ex {
	return &ex{sql: name + "(" + strings.Join(args, ", ") + ")", typ: typ}
}

func init() {
	// ---- logical ----
	register(&FuncDef{
		Name: "IF", Category: "logical", Kind: "row", Summary: "One value when a condition is true, another when it is not.",
		Signature: "IF(condition, then, [else])", Returns: "any",
		Args:     []ArgDef{a("condition", "condition", "A true/false test."), a("then", "any", "Value when true."), opt(a("else", "any", "Value when false. NULL if left out."))},
		Examples: []Example{ex1(`IF(revenue > 1000, "big", "small")`, "Label rows by size")},
		row: func(c *ectx, _ *formula.Call, a []*ex) (*ex, *Diagnostic) {
			els := &ex{sql: "NULL", typ: semantic.TypeUnknown, null: true}
			if len(a) > 2 {
				els = a[2]
			}
			return c.caseExpr([]*ex{a[0]}, []*ex{a[1]}, els)
		},
	})
	register(&FuncDef{
		Name: "IFS", Category: "logical", Kind: "row", Summary: "The value of the first condition that is true. End with TRUE for a catch-all.",
		Signature: "IFS(condition1, value1, [condition2, value2, ...])", Returns: "any",
		Args:     []ArgDef{a("condition1", "condition", ""), a("value1", "any", ""), rest(a("more", "any", "More condition, value pairs."))},
		Examples: []Example{ex1(`IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")`, "Revenue bands")},
		row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
			if len(args)%2 != 0 {
				return nil, errAt(call.P, "wrong_arg_count", "IFS needs condition and value pairs, but the last condition has no value.")
			}
			var conds, vals []*ex
			for i := 0; i < len(args); i += 2 {
				p, d := c.toPred(args[i], call.Args[i].Span())
				if d != nil {
					return nil, d
				}
				conds, vals = append(conds, p), append(vals, args[i+1])
			}
			return c.caseExpr(conds, vals, &ex{sql: "NULL", typ: semantic.TypeUnknown, null: true})
		},
	})
	register(&FuncDef{
		Name: "AND", Category: "logical", Kind: "row", Summary: "True when every condition is true.",
		Signature: "AND(condition1, condition2, ...)", Returns: "bool",
		Args: []ArgDef{a("condition1", "condition", ""), a("condition2", "condition", ""), rest(a("more", "condition", ""))},
		row:  func(_ *ectx, _ *formula.Call, a []*ex) (*ex, *Diagnostic) { return joinPreds("AND", a), nil },
	})
	register(&FuncDef{
		Name: "OR", Category: "logical", Kind: "row", Summary: "True when any condition is true.",
		Signature: "OR(condition1, condition2, ...)", Returns: "bool",
		Args: []ArgDef{a("condition1", "condition", ""), a("condition2", "condition", ""), rest(a("more", "condition", ""))},
		row:  func(_ *ectx, _ *formula.Call, a []*ex) (*ex, *Diagnostic) { return joinPreds("OR", a), nil },
	})
	register(&FuncDef{
		Name: "NOT", Category: "logical", Kind: "row", Summary: "Reverses a condition.",
		Signature: "NOT(condition)", Returns: "bool", Args: []ArgDef{a("condition", "condition", "")},
		row: func(_ *ectx, _ *formula.Call, a []*ex) (*ex, *Diagnostic) {
			return &ex{sql: "(NOT " + a[0].sql + ")", typ: semantic.TypeBoolean, pred: true}, nil
		},
	})
	register(&FuncDef{
		Name: "ISBLANK", Category: "logical", Kind: "row", Summary: "True when the value is empty (NULL).",
		Signature: "ISBLANK(value)", Returns: "bool", Aliases: []string{"ISNULL"}, Args: []ArgDef{a("value", "any", "")},
		row: func(_ *ectx, _ *formula.Call, a []*ex) (*ex, *Diagnostic) {
			return &ex{sql: "(" + a[0].sql + " IS NULL)", typ: semantic.TypeBoolean, pred: true}, nil
		},
	})
	register(&FuncDef{
		Name: "IFERROR", Category: "logical", Kind: "row", Summary: "The value, or a fallback when it is empty. Division by zero is already empty, so this also covers it.",
		Signature: "IFERROR(value, fallback)", Returns: "any", Aliases: []string{"IFNULL"},
		Args:     []ArgDef{a("value", "any", ""), a("fallback", "any", "")},
		Examples: []Example{ex1("IFERROR(profit / revenue, 0)", "Margin, 0 when there is no revenue")},
		row: func(_ *ectx, _ *formula.Call, a []*ex) (*ex, *Diagnostic) {
			return &ex{sql: "COALESCE(" + a[0].sql + ", " + a[1].sql + ")", typ: pickType(a[0], a[1])}, nil
		},
	})
	register(&FuncDef{
		Name: "COALESCE", Category: "logical", Kind: "row", Summary: "The first value that is not empty.",
		Signature: "COALESCE(value1, value2, ...)", Returns: "any",
		Args: []ArgDef{a("value1", "any", ""), a("value2", "any", ""), rest(a("more", "any", ""))},
		row: func(_ *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
			parts := make([]string, len(args))
			t := args[0]
			for i, x := range args {
				parts[i] = x.sql
				t = &ex{typ: pickType(t, x)}
			}
			return &ex{sql: "COALESCE(" + strings.Join(parts, ", ") + ")", typ: t.typ}, nil
		},
	})
	register(&FuncDef{
		Name: "SWITCH", Category: "logical", Kind: "row", Summary: "Match a value against a list and return the result for the first match, or a default.",
		Signature: "SWITCH(value, match1, result1, [match2, result2, ...], [default])", Returns: "any",
		Args:     []ArgDef{a("value", "any", ""), a("match1", "any", ""), a("result1", "any", ""), rest(a("more", "any", "More match, result pairs, then an optional default."))},
		Examples: []Example{ex1(`SWITCH(country, "SE", "Nordics", "NO", "Nordics", "Other")`, "Map values to groups")},
		row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
			rem := args[1:]
			els := &ex{sql: "NULL", typ: semantic.TypeUnknown, null: true}
			if len(rem)%2 == 1 {
				els, rem = rem[len(rem)-1], rem[:len(rem)-1]
			}
			var conds, vals []*ex
			for i := 0; i < len(rem); i += 2 {
				if !comparableTypes(args[0].typ, rem[i].typ) {
					return nil, errAt(call.Args[i+1].Span(), "type_mismatch", "SWITCH cannot compare %s with %s.", typeName(args[0].typ), typeName(rem[i].typ))
				}
				conds = append(conds, &ex{sql: "(" + args[0].sql + " = " + rem[i].sql + ")", typ: semantic.TypeBoolean, pred: true})
				vals = append(vals, rem[i+1])
			}
			return c.caseExpr(conds, vals, els)
		},
	})

	// ---- math ----
	num1 := func(name, sqlName, summary string, ret semantic.DataType, keep bool) {
		register(&FuncDef{
			Name: name, Category: "math", Kind: "row", Summary: summary, Signature: name + "(number)", Returns: "number",
			Args: []ArgDef{a("number", "number", "")},
			row: func(c *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
				t := ret
				if keep {
					t = args[0].typ
				}
				n := sqlName
				if sqlName == "CEILING" && c.d.Name() == "bigquery" {
					n = "CEIL"
				}
				return c.fn(n, t, args[0].sql), nil
			},
		})
	}
	num1("ABS", "ABS", "Absolute value.", semantic.TypeDecimal, true)
	num1("FLOOR", "FLOOR", "Rounds down to a whole number.", semantic.TypeDecimal, true)
	num1("CEILING", "CEILING", "Rounds up to a whole number.", semantic.TypeDecimal, true)
	num1("SQRT", "SQRT", "Square root.", semantic.TypeFloat, false)
	num1("LN", "LN", "Natural logarithm.", semantic.TypeFloat, false)
	num1("EXP", "EXP", "e raised to a power.", semantic.TypeFloat, false)
	register(&FuncDef{
		Name: "ROUND", Category: "math", Kind: "row", Summary: "Rounds to a number of decimals (0 by default).",
		Signature: "ROUND(number, [decimals])", Returns: "number", Args: []ArgDef{a("number", "number", ""), opt(a("decimals", "number", ""))},
		Examples: []Example{ex1("ROUND(revenue / orders, 2)", "Average order value in cents")},
		row: func(c *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
			dec := "0"
			if len(args) > 1 {
				dec = args[1].sql
			}
			return c.fn("ROUND", args[0].typ, args[0].sql, dec), nil
		},
	})
	register(&FuncDef{
		Name: "POWER", Category: "math", Kind: "row", Summary: "A number raised to a power. Same as ^.",
		Signature: "POWER(number, exponent)", Returns: "number", Args: []ArgDef{a("number", "number", ""), a("exponent", "number", "")},
		row: func(c *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
			return c.fn("POWER", semantic.TypeFloat, args[0].sql, args[1].sql), nil
		},
	})

	// ---- text ----
	text1 := func(name, summary string, ret semantic.DataType, sqlName func(d string) string) {
		register(&FuncDef{
			Name: name, Category: "text", Kind: "row", Summary: summary, Signature: name + "(text)", Returns: string(ret),
			Args: []ArgDef{a("text", "text", "")},
			row: func(c *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
				return c.fn(sqlName(c.d.Name()), ret, args[0].sql), nil
			},
		})
	}
	same := func(n string) func(string) string { return func(string) string { return n } }
	text1("UPPER", "Upper-case text.", semantic.TypeString, same("UPPER"))
	text1("LOWER", "Lower-case text.", semantic.TypeString, same("LOWER"))
	text1("TRIM", "Removes spaces at both ends.", semantic.TypeString, same("TRIM"))
	text1("LEN", "Number of characters.", semantic.TypeInteger, func(d string) string {
		switch d {
		case "mssql":
			return "LEN"
		case "mysql", "clickhouse":
			return "CHAR_LENGTH"
		}
		return "LENGTH"
	})
	register(&FuncDef{
		Name: "CONCAT", Category: "text", Kind: "row", Summary: "Joins values as text. Empty values count as empty text. Same as &.",
		Signature: "CONCAT(value1, value2, ...)", Returns: "text", Args: []ArgDef{a("value1", "any", ""), rest(a("more", "any", ""))},
		Examples: []Example{ex1(`CONCAT(first_name, " ", last_name)`, "Full name")},
		row: func(c *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
			acc, err := c.asText(args[0])
			if err != nil {
				return nil, &Diagnostic{Severity: "error", Code: "unsupported", Message: err.Error()}
			}
			for _, x := range args[1:] {
				t, err := c.asText(x)
				if err != nil {
					return nil, &Diagnostic{Severity: "error", Code: "unsupported", Message: err.Error()}
				}
				acc = c.concat(acc, t)
			}
			return &ex{sql: acc, typ: semantic.TypeString}, nil
		},
	})
	register(&FuncDef{
		Name: "CONTAINS", Category: "text", Kind: "row", Summary: "True when the text contains the fixed text, ignoring capitals.",
		Signature: `CONTAINS(text, "search")`, Returns: "bool", Args: []ArgDef{a("text", "text", ""), a("search", "text", "Fixed text, not a column.")},
		Examples: []Example{ex1(`CONTAINS(product, "pro")`, "Products with pro in the name")},
		row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
			if args[1].str == nil {
				return nil, errAt(call.Args[1].Span(), "needs_literal", `CONTAINS searches for fixed text, such as CONTAINS(product, "pro").`)
			}
			pat := "%" + semantic.EscapeLikeFor(c.d, *args[1].str) + "%"
			return &ex{sql: c.d.ContainsInsensitive(args[0].sql, c.param(pat)), typ: semantic.TypeBoolean, pred: true}, nil
		},
	})
	register(&FuncDef{
		Name: "SUBSTITUTE", Category: "text", Kind: "row", Summary: "Replaces text.",
		Signature: "SUBSTITUTE(text, old, new)", Returns: "text", Aliases: []string{"REPLACE"},
		Args: []ArgDef{a("text", "text", ""), a("old", "text", ""), a("new", "text", "")},
		row: func(c *ectx, _ *formula.Call, args []*ex) (*ex, *Diagnostic) {
			return c.fn("REPLACE", semantic.TypeString, args[0].sql, args[1].sql, args[2].sql), nil
		},
	})

	// ---- date ----
	for _, p := range []struct{ name, part, sum string }{
		{"YEAR", "year", "The year of a date."}, {"QUARTER", "quarter", "The quarter (1 to 4) of a date."},
		{"MONTH", "month", "The month (1 to 12) of a date."}, {"DAY", "day", "The day of the month."},
		{"HOUR", "hour", "The hour (0 to 23) of a timestamp."}, {"WEEK", "week", "The ISO week number."},
		{"WEEKDAY", "dow", "The weekday, Monday = 1 to Sunday = 7."},
	} {
		register(&FuncDef{
			Name: p.name, Category: "date", Kind: "row", Summary: p.sum, Signature: p.name + "(date)", Returns: "number",
			Args: []ArgDef{a("date", "date", "")},
			row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
				s, err := datePart(c.d, p.part, args[0].sql)
				if err != nil {
					return nil, errAt(call.P, "unsupported", "%v", err)
				}
				return &ex{sql: s, typ: semantic.TypeInteger}, nil
			},
		})
	}
	register(&FuncDef{
		Name: "DATE_TRUNC", Category: "date", Kind: "row", Summary: "Rounds a date down to the start of a day, week (Monday), month, quarter or year.",
		Signature: `DATE_TRUNC(date, "month")`, Returns: "date", Args: []ArgDef{a("date", "date", ""), a("unit", "text", "second, minute, hour, day, week, month, quarter or year.")},
		Examples: []Example{ex1(`DATE_TRUNC(order_date, "month")`, "Month of an order")},
		row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
			g, d := grainArg(args[1], call.Args[1].Span())
			if d != nil {
				return nil, d
			}
			s, err := c.d.TruncateTime(args[0].sql, args[0].typ, g)
			if err != nil {
				return nil, errAt(call.P, "unsupported", "%v", err)
			}
			return &ex{sql: s, typ: args[0].typ}, nil
		},
	})
	register(&FuncDef{
		Name: "DATEADD", Category: "date", Kind: "row", Summary: "Adds (or subtracts, with a negative number) days, months and so on. Month ends are respected.",
		Signature: `DATEADD(date, amount, "day")`, Returns: "date", Args: []ArgDef{a("date", "date", ""), a("amount", "number", "A whole number, not a column."), a("unit", "text", "")},
		row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
			if args[1].ival == nil {
				return nil, errAt(call.Args[1].Span(), "needs_literal", "DATEADD needs a fixed whole number such as 7 or -1.")
			}
			g, d := grainArg(args[2], call.Args[2].Span())
			if d != nil {
				return nil, d
			}
			s, err := c.d.AddInterval(args[0].sql, args[0].typ, g, int(*args[1].ival))
			if err != nil {
				return nil, errAt(call.P, "unsupported", "%v", err)
			}
			return &ex{sql: s, typ: args[0].typ}, nil
		},
	})
	register(&FuncDef{
		Name: "EOMONTH", Category: "date", Kind: "row", Aliases: []string{"END_OF_MONTH"}, Summary: "The last day of the month, optionally some months away.",
		Signature: "EOMONTH(date, [months])", Returns: "date", Args: []ArgDef{a("date", "date", ""), opt(a("months", "number", "A whole number, not a column."))},
		row: func(c *ectx, call *formula.Call, args []*ex) (*ex, *Diagnostic) {
			m := int64(0)
			if len(args) > 1 {
				if args[1].ival == nil {
					return nil, errAt(call.Args[1].Span(), "needs_literal", "EOMONTH needs a fixed whole number of months.")
				}
				m = *args[1].ival
			}
			t := args[0].typ
			start, err := c.d.TruncateTime(args[0].sql, t, semantic.GrainMonth)
			if err == nil {
				start, err = c.d.AddInterval(start, t, semantic.GrainMonth, int(m)+1)
			}
			if err == nil {
				start, err = c.d.AddInterval(start, t, semantic.GrainDay, -1)
			}
			if err != nil {
				return nil, errAt(call.P, "unsupported", "%v", err)
			}
			return &ex{sql: start, typ: t}, nil
		},
	})

	// ---- aggregates ----
	simpleAgg := func(name string, fn semantic.AggFunc, summary string, windowable bool, typ func(semantic.DataType) semantic.DataType, aliases ...string) {
		register(&FuncDef{
			Name: name, Category: "aggregate", Kind: "aggregate", Summary: summary, Aliases: aliases,
			Signature: name + "(values [BY group, ...])", Returns: "number",
			Args:     []ArgDef{a("values", "any", "The column or formula to aggregate.")},
			Examples: []Example{ex1(name+"(revenue)", "Over all rows"), ex1(name+"(revenue BY region)", "Per region, kept on every row")},
			agg: func(c *ectx, args []*ex) (string, semantic.DataType, bool, error) {
				s, err := c.d.Aggregate(fn, args[0].sql)
				return s, typ(args[0].typ), windowable, err
			},
		})
	}
	sumT := func(t semantic.DataType) semantic.DataType {
		if t == semantic.TypeFloat {
			return semantic.TypeFloat
		}
		return semantic.TypeDecimal
	}
	keepT := func(t semantic.DataType) semantic.DataType { return t }
	simpleAgg("SUM", semantic.AggSum, "Total of the values.", true, sumT)
	simpleAgg("AVG", semantic.AggAvg, "Average of the values.", true, func(t semantic.DataType) semantic.DataType { return sumT(t) }, "AVERAGE")
	simpleAgg("MIN", semantic.AggMin, "Smallest value.", true, keepT)
	simpleAgg("MAX", semantic.AggMax, "Largest value.", true, keepT)
	simpleAgg("MEDIAN", semantic.AggMedian, "Middle value. Only in group steps.", false, sumT)
	simpleAgg("COUNTD", semantic.AggCountDistinct, "Number of different values. Only in group steps.", false, func(semantic.DataType) semantic.DataType { return semantic.TypeInteger }, "COUNT_DISTINCT")
	register(&FuncDef{
		Name: "COUNT", Category: "aggregate", Kind: "aggregate", Summary: "Number of rows, or of non-empty values when given a column.",
		Signature: "COUNT([values] [BY group, ...])", Returns: "number",
		Args:     []ArgDef{opt(a("values", "any", "Leave empty to count rows."))},
		Examples: []Example{ex1("COUNT()", "Rows"), ex1("COUNT(email)", "Rows with an email")},
		agg: func(c *ectx, args []*ex) (string, semantic.DataType, bool, error) {
			x := ""
			if len(args) > 0 {
				x = args[0].sql
			}
			s, err := c.d.Aggregate(semantic.AggCount, x)
			return s, semantic.TypeInteger, true, err
		},
	})
	ifs := func(name string, fn semantic.AggFunc, summary, sig string, typ func(semantic.DataType) semantic.DataType, withValues bool) {
		args := []ArgDef{a("condition1", "condition", "A true/false test; rows must pass all conditions."), rest(a("more", "condition", ""))}
		if withValues {
			args = append([]ArgDef{a("values", "any", "")}, args...)
		}
		register(&FuncDef{
			Name: name, Category: "aggregate", Kind: "aggregate", Summary: summary, Signature: sig, Returns: "number", Args: args,
			Examples: []Example{ex1(strings.Replace(sig, "condition1", `status = "won"`, 1), "")},
			agg: func(c *ectx, a []*ex) (string, semantic.DataType, bool, error) {
				var val string
				conds := a
				if withValues {
					val, conds = a[0].sql, a[1:]
				}
				parts := make([]string, len(conds))
				for i, x := range conds {
					parts[i] = x.sql
				}
				when := strings.Join(parts, " AND ")
				if !withValues {
					val = "1"
				}
				s, err := c.d.Aggregate(fn, "CASE WHEN "+when+" THEN "+val+" END")
				t := semantic.TypeInteger
				if withValues {
					t = typ(a[0].typ)
				}
				return s, t, true, err
			},
		})
	}
	ifs("SUMIFS", semantic.AggSum, "Total of the values for rows that meet every condition.", "SUMIFS(values, condition1, [condition2, ...])", sumT, true)
	ifs("AVERAGEIFS", semantic.AggAvg, "Average of the values for rows that meet every condition.", "AVERAGEIFS(values, condition1, [condition2, ...])", sumT, true)
	ifs("MAXIFS", semantic.AggMax, "Largest value among rows that meet every condition.", "MAXIFS(values, condition1, [condition2, ...])", keepT, true)
	ifs("MINIFS", semantic.AggMin, "Smallest value among rows that meet every condition.", "MINIFS(values, condition1, [condition2, ...])", keepT, true)
	ifs("COUNTIFS", semantic.AggCount, "Number of rows that meet every condition.", "COUNTIFS(condition1, [condition2, ...])", keepT, false)
}

func joinPreds(op string, args []*ex) *ex {
	parts := make([]string, len(args))
	for i, x := range args {
		parts[i] = x.sql
	}
	return &ex{sql: "(" + strings.Join(parts, " "+op+" ") + ")", typ: semantic.TypeBoolean, pred: true}
}

func pickType(x, y *ex) semantic.DataType {
	switch {
	case x.typ == semantic.TypeUnknown:
		return y.typ
	case y.typ == semantic.TypeUnknown || x.typ == y.typ:
		return x.typ
	case isNum(x.typ) && isNum(y.typ):
		return numResult(x.typ, y.typ)
	}
	return x.typ
}

// caseExpr builds CASE WHEN c THEN v ... ELSE e END, checking the branches agree.
func (c *ectx) caseExpr(conds, vals []*ex, els *ex) (*ex, *Diagnostic) {
	var b strings.Builder
	b.WriteString("CASE")
	typ := semantic.TypeUnknown
	merge := func(x *ex) *Diagnostic {
		if x.typ == semantic.TypeUnknown {
			return nil
		}
		if typ != semantic.TypeUnknown && !comparableTypes(typ, x.typ) {
			return &Diagnostic{Severity: "error", Code: "type_mismatch", Message: fmt.Sprintf("The results mix %s and %s; they must be the same kind of value.", typeName(typ), typeName(x.typ))}
		}
		if typ == semantic.TypeUnknown {
			typ = x.typ
		} else {
			typ = pickType(&ex{typ: typ}, x)
		}
		return nil
	}
	for i := range conds {
		v, err := c.toValue(vals[i])
		if err != nil {
			return nil, &Diagnostic{Severity: "error", Code: "unsupported", Message: err.Error()}
		}
		if d := merge(v); d != nil {
			return nil, d
		}
		b.WriteString(" WHEN " + conds[i].sql + " THEN " + v.sql)
	}
	ev, err := c.toValue(els)
	if err != nil {
		return nil, &Diagnostic{Severity: "error", Code: "unsupported", Message: err.Error()}
	}
	if d := merge(ev); d != nil {
		return nil, d
	}
	b.WriteString(" ELSE " + ev.sql + " END")
	return &ex{sql: b.String(), typ: typ}, nil
}

func grainArg(e *ex, p formula.Pos) (semantic.TimeGrain, *Diagnostic) {
	if e.str == nil {
		return "", errAt(p, "needs_literal", `The unit must be fixed text such as "month".`)
	}
	g := semantic.TimeGrain(strings.ToLower(strings.TrimSpace(*e.str)))
	if !g.Valid() {
		return "", errAt(p, "bad_unit", "%q is not a unit; use one of second, minute, hour, day, week, month, quarter, year.", *e.str)
	}
	return g, nil
}

// datePart extracts a calendar component as an integer. part is year,
// quarter, month, day, hour, week (ISO) or dow (Monday = 1).
func datePart(d semantic.Dialect, part, x string) (string, error) {
	name := d.Name()
	switch name {
	case "postgres", "redshift", "duckdb", "mysql", "snowflake", "trino", "bigquery", "databricks":
		switch part {
		case "dow":
			switch name {
			case "mysql":
				return "(WEEKDAY(" + x + ") + 1)", nil
			case "snowflake":
				return "DAYOFWEEKISO(" + x + ")", nil
			case "trino":
				return "day_of_week(" + x + ")", nil
			case "bigquery":
				return "(MOD(EXTRACT(DAYOFWEEK FROM " + x + ") + 5, 7) + 1)", nil
			case "databricks":
				return "(MOD(DAYOFWEEK(" + x + ") + 5, 7) + 1)", nil
			}
			return "CAST(EXTRACT(ISODOW FROM " + x + ") AS integer)", nil
		case "week":
			switch name {
			case "mysql":
				return "WEEK(" + x + ", 3)", nil
			case "snowflake":
				return "WEEKISO(" + x + ")", nil
			case "trino":
				return "week(" + x + ")", nil
			case "bigquery":
				return "EXTRACT(ISOWEEK FROM " + x + ")", nil
			case "databricks":
				return "WEEKOFYEAR(" + x + ")", nil
			}
			return "CAST(EXTRACT(WEEK FROM " + x + ") AS integer)", nil
		}
		return "CAST(EXTRACT(" + strings.ToUpper(part) + " FROM " + x + ") AS integer)", nil
	case "mssql":
		switch part {
		case "dow":
			return "((DATEDIFF(day, '1900-01-01', " + x + ") % 7) + 1)", nil
		case "week":
			return "DATEPART(iso_week, " + x + ")", nil
		}
		return "DATEPART(" + part + ", " + x + ")", nil
	case "sqlite":
		f := map[string]string{"year": "%Y", "month": "%m", "day": "%d", "hour": "%H", "week": "%W"}
		switch part {
		case "quarter":
			return "((CAST(strftime('%m', " + x + ") AS integer) + 2) / 3)", nil
		case "dow":
			return "(((CAST(strftime('%w', " + x + ") AS integer) + 6) % 7) + 1)", nil
		case "week":
			return "", semantic.Unsupported("sqlite", "ISO week numbers")
		}
		return "CAST(strftime('" + f[part] + "', " + x + ") AS integer)", nil
	case "clickhouse":
		f := map[string]string{"year": "toYear", "quarter": "toQuarter", "month": "toMonth", "day": "toDayOfMonth", "hour": "toHour", "week": "toISOWeek", "dow": "toDayOfWeek"}
		return f[part] + "(" + x + ")", nil
	}
	return "", errors.New("date parts are not supported for " + name)
}
