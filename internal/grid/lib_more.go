// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// rowFn is the body of a simple row function: it returns SQL, its type and
// whether it is a predicate.
type rowFn func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic)

func defRow(name, cat, summary, sig, ret string, args []ArgDef, f rowFn, examples []Example, aliases ...string) {
	register(&FuncDef{
		Name: name, Category: cat, Kind: "row", Summary: summary, Signature: sig, Returns: ret, Args: args, Aliases: aliases, Examples: examples,
		row: func(c *ectx, call *formula.Call, a []*ex) (*ex, *Diagnostic) {
			s, t, pred, d := f(c, call, a)
			if d != nil {
				return nil, d
			}
			return &ex{sql: s, typ: t, pred: pred}, nil
		},
	})
}

func nArg(n string) ArgDef { return a(n, "number", "") }
func tArg(n string) ArgDef { return a(n, "text", "") }
func dArg(n string) ArgDef { return a(n, "date", "") }
func vArg(n string) ArgDef { return a(n, "any", "") }

func lenName(d string) string {
	switch d {
	case "mssql":
		return "LEN"
	case "mysql", "clickhouse":
		return "CHAR_LENGTH"
	}
	return "LENGTH"
}

func substrName(d string) string {
	if d == "mssql" {
		return "SUBSTRING"
	}
	return "SUBSTR"
}

func init() {
	// ---- math ----
	f1 := func(name, sqlName, summary string, ret semantic.DataType) {
		defRow(name, "math", summary, name+"(number)", "number", []ArgDef{nArg("number")},
			func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				t := ret
				if t == "" {
					t = a[0].typ
				}
				return sqlName + "(" + a[0].sql + ")", t, false, nil
			}, nil)
	}
	f1("SIGN", "SIGN", "-1, 0 or 1 by the sign of the number.", semantic.TypeInteger)
	f1("LOG10", "LOG10", "Base-10 logarithm.", semantic.TypeFloat)
	f1("SIN", "SIN", "Sine of an angle in radians.", semantic.TypeFloat)
	f1("COS", "COS", "Cosine of an angle in radians.", semantic.TypeFloat)
	f1("TAN", "TAN", "Tangent of an angle in radians.", semantic.TypeFloat)
	f1("ASIN", "ASIN", "Arcsine, in radians.", semantic.TypeFloat)
	f1("ACOS", "ACOS", "Arccosine, in radians.", semantic.TypeFloat)
	f1("ATAN", "ATAN", "Arctangent, in radians.", semantic.TypeFloat)
	f1("DEGREES", "DEGREES", "Radians to degrees.", semantic.TypeFloat)
	f1("RADIANS", "RADIANS", "Degrees to radians.", semantic.TypeFloat)
	defRow("PI", "math", "The number pi.", "PI()", "number", nil,
		func(*ectx, *formula.Call, []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "3.141592653589793", semantic.TypeFloat, false, nil
		}, nil)
	defRow("SQUARE", "math", "A number times itself.", "SQUARE(number)", "number", []ArgDef{nArg("number")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " * " + a[0].sql + ")", a[0].typ, false, nil
		}, nil)
	defRow("MOD", "math", "The remainder after dividing. Empty when dividing by zero.", "MOD(number, divisor)", "number",
		[]ArgDef{nArg("number"), nArg("divisor")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			den := "NULLIF(" + a[1].sql + ", 0)"
			switch c.d.Name() {
			case "sqlite", "mssql":
				return "(" + a[0].sql + " % " + den + ")", a[0].typ, false, nil
			}
			return "MOD(" + a[0].sql + ", " + den + ")", a[0].typ, false, nil
		}, []Example{ex1("MOD(order_no, 2)", "0 for even order numbers")})
	defRow("TRUNC", "math", "Drops the decimals without rounding.", "TRUNC(number)", "number", []ArgDef{nArg("number")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			x := a[0].sql
			return "(CASE WHEN " + x + " >= 0 THEN FLOOR(" + x + ") ELSE CEILING(" + x + ") END)", a[0].typ, false, nil
		}, nil)
	defRow("INT", "math", "Rounds down to a whole number.", "INT(number)", "number", []ArgDef{nArg("number")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "FLOOR(" + a[0].sql + ")", a[0].typ, false, nil
		}, nil)
	defRow("LOG", "math", "Logarithm to a base (10 by default).", "LOG(number, [base])", "number",
		[]ArgDef{nArg("number"), opt(nArg("base"))},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			if len(a) == 1 {
				return "LOG10(" + a[0].sql + ")", semantic.TypeFloat, false, nil
			}
			return "(LN(" + a[0].sql + ") / NULLIF(LN(" + a[1].sql + "), 0))", semantic.TypeFloat, false, nil
		}, nil)
	pick := func(name, cmp, summary string) {
		defRow(name, "math", summary, name+"(value1, value2, ...)", "number", []ArgDef{nArg("value1"), nArg("value2"), rest(nArg("more"))},
			func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				acc, t := a[0].sql, a[0].typ
				for _, x := range a[1:] {
					acc = "(CASE WHEN " + acc + " IS NULL THEN " + x.sql + " WHEN " + x.sql + " IS NULL THEN " + acc +
						" WHEN " + acc + " " + cmp + " " + x.sql + " THEN " + acc + " ELSE " + x.sql + " END)"
					t = pickType(&ex{typ: t}, x)
				}
				return acc, t, false, nil
			}, []Example{ex1(name+"(revenue, 100)", "Compare a column with a fixed value")})
	}
	pick("LEAST", "<=", "The smallest of several values; empty values are ignored.")
	pick("GREATEST", ">=", "The largest of several values; empty values are ignored.")
	defRow("CLAMP", "math", "Keeps a number between a low and a high limit.", "CLAMP(number, low, high)", "number",
		[]ArgDef{nArg("number"), nArg("low"), nArg("high")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			x, lo, hi := a[0].sql, a[1].sql, a[2].sql
			return "(CASE WHEN " + x + " < " + lo + " THEN " + lo + " WHEN " + x + " > " + hi + " THEN " + hi + " ELSE " + x + " END)", a[0].typ, false, nil
		}, []Example{ex1("CLAMP(score, 0, 100)", "Cap a score")})
	defRow("SAFE_DIVIDE", "math", "Divides, giving empty instead of an error when the divisor is zero. The / operator already does this.", "SAFE_DIVIDE(number, divisor)", "number",
		[]ArgDef{nArg("number"), nArg("divisor")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return c.d.SafeDivide(a[0].sql, a[1].sql), semantic.TypeFloat, false, nil
		}, nil)
	defRow("ZN", "math", "The number, or 0 when it is empty.", "ZN(number)", "number", []ArgDef{nArg("number")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "COALESCE(" + a[0].sql + ", 0)", a[0].typ, false, nil
		}, []Example{ex1("ZN(revenue) - ZN(cost)", "Treat missing values as 0")})
	defRow("ISEVEN", "math", "True for even whole numbers.", "ISEVEN(number)", "bool", []ArgDef{nArg("number")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + modSQL(c, a[0].sql, "2") + " = 0)", semantic.TypeBoolean, true, nil
		}, nil)
	defRow("ISODD", "math", "True for odd whole numbers.", "ISODD(number)", "bool", []ArgDef{nArg("number")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + modSQL(c, a[0].sql, "2") + " <> 0)", semantic.TypeBoolean, true, nil
		}, nil)

	// ---- logical ----
	defRow("BETWEEN", "logical", "True when a value lies between two limits, both included.", "BETWEEN(value, low, high)", "bool",
		[]ArgDef{vArg("value"), vArg("low"), vArg("high")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " BETWEEN " + a[1].sql + " AND " + a[2].sql + ")", semantic.TypeBoolean, true, nil
		}, []Example{ex1("BETWEEN(revenue, 100, 500)", "Mid-sized orders")})
	inList := func(name string, not bool, summary string) {
		op := " IN ("
		if not {
			op = " NOT IN ("
		}
		defRow(name, "logical", summary, name+"(value, option1, option2, ...)", "bool", []ArgDef{vArg("value"), vArg("option1"), rest(vArg("more"))},
			func(_ *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				parts := make([]string, len(a)-1)
				for i, x := range a[1:] {
					if !comparableTypes(a[0].typ, x.typ) {
						return "", "", false, errAt(call.Args[i+1].Span(), "type_mismatch", "%s cannot compare %s with %s.", name, typeName(a[0].typ), typeName(x.typ))
					}
					parts[i] = x.sql
				}
				return "(" + a[0].sql + op + strings.Join(parts, ", ") + "))", semantic.TypeBoolean, true, nil
			}, []Example{ex1(name+`(country, "SE", "NO", "DK")`, "Match any of a list")})
	}
	inList("IN", false, "True when the value equals any of the options.")
	inList("NOT_IN", true, "True when the value equals none of the options.")
	defRow("ISNOTBLANK", "logical", "True when the value is not empty.", "ISNOTBLANK(value)", "bool", []ArgDef{vArg("value")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " IS NOT NULL)", semantic.TypeBoolean, true, nil
		}, nil)
	defRow("NULLIF", "logical", "Empty when the two values are equal, otherwise the first.", "NULLIF(value, other)", "any", []ArgDef{vArg("value"), vArg("other")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "NULLIF(" + a[0].sql + ", " + a[1].sql + ")", a[0].typ, false, nil
		}, []Example{ex1(`NULLIF(status, "unknown")`, "Treat a placeholder as empty")})
	defRow("XOR", "logical", "True when exactly one of two conditions is true.", "XOR(condition1, condition2)", "bool",
		[]ArgDef{a("condition1", "condition", ""), a("condition2", "condition", "")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "((" + a[0].sql + " AND NOT " + a[1].sql + ") OR (NOT " + a[0].sql + " AND " + a[1].sql + "))", semantic.TypeBoolean, true, nil
		}, nil)

	// ---- text ----
	defRow("LEFT", "text", "The first characters of the text.", "LEFT(text, count)", "text", []ArgDef{tArg("text"), nArg("count")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return substrName(c.d.Name()) + "(" + a[0].sql + ", 1, " + a[1].sql + ")", semantic.TypeString, false, nil
		}, []Example{ex1("LEFT(sku, 3)", "Product family code")})
	defRow("RIGHT", "text", "The last characters of the text.", "RIGHT(text, count)", "text", []ArgDef{tArg("text"), nArg("count")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			d := c.d.Name()
			start := "(" + lenName(d) + "(" + a[0].sql + ") - " + a[1].sql + " + 1)"
			return substrName(d) + "(" + a[0].sql + ", CASE WHEN " + start + " < 1 THEN 1 ELSE " + start + " END)", semantic.TypeString, false, nil
		}, nil)
	defRow("MID", "text", "Characters from the middle of the text. The first character is position 1.", "MID(text, start, count)", "text",
		[]ArgDef{tArg("text"), nArg("start"), nArg("count")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return substrName(c.d.Name()) + "(" + a[0].sql + ", " + a[1].sql + ", " + a[2].sql + ")", semantic.TypeString, false, nil
		}, nil, "SUBSTRING")
	defRow("LTRIM", "text", "Removes spaces at the start.", "LTRIM(text)", "text", []ArgDef{tArg("text")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "LTRIM(" + a[0].sql + ")", semantic.TypeString, false, nil
		}, nil)
	defRow("RTRIM", "text", "Removes spaces at the end.", "RTRIM(text)", "text", []ArgDef{tArg("text")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "RTRIM(" + a[0].sql + ")", semantic.TypeString, false, nil
		}, nil)
	defRow("FIND", "text", "Position of the first match of the search text, counting from 1. 0 when not found.", "FIND(search, text)", "number",
		[]ArgDef{tArg("search"), tArg("text")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			s, t := a[0].sql, a[1].sql
			switch c.d.Name() {
			case "mssql":
				return "CHARINDEX(" + s + ", " + t + ")", semantic.TypeInteger, false, nil
			case "clickhouse":
				return "position(" + t + ", " + s + ")", semantic.TypeInteger, false, nil
			case "postgres", "redshift", "trino":
				return "STRPOS(" + t + ", " + s + ")", semantic.TypeInteger, false, nil
			}
			return "INSTR(" + t + ", " + s + ")", semantic.TypeInteger, false, nil
		}, []Example{ex1(`FIND("@", email)`, "Where the at-sign is")}, "SEARCH")
	affix := func(name string, prefix bool, summary string) {
		defRow(name, "text", summary, name+`(text, "fixed text")`, "bool", []ArgDef{tArg("text"), a("fixed", "text", "Fixed text, not a column.")},
			func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				if a[1].str == nil {
					return "", "", false, errAt(call.Args[1].Span(), "needs_literal", `%s compares with fixed text, such as %s(product, "pro").`, name, name)
				}
				pat := semantic.EscapeLikeFor(c.d, *a[1].str)
				if prefix {
					pat += "%"
				} else {
					pat = "%" + pat
				}
				return c.d.ContainsInsensitive(a[0].sql, c.param(pat)), semantic.TypeBoolean, true, nil
			}, nil)
	}
	affix("STARTSWITH", true, "True when the text starts with the fixed text, ignoring capitals.")
	affix("ENDSWITH", false, "True when the text ends with the fixed text, ignoring capitals.")
	defRow("TEXT", "text", "Turns any value into text.", "TEXT(value)", "text", []ArgDef{vArg("value")},
		func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			s, err := c.asText(a[0])
			if err != nil {
				return "", "", false, errAt(call.P, "unsupported", "%v", err)
			}
			return s, semantic.TypeString, false, nil
		}, nil)
	defRow("VALUE", "text", "Turns text such as \"12.5\" into a number. Empty when it is not a number.", "VALUE(text)", "number", []ArgDef{tArg("text")},
		func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			s, err := c.d.Cast(a[0].sql, semantic.TypeFloat)
			if err != nil {
				return "", "", false, errAt(call.P, "unsupported", "%v", err)
			}
			return s, semantic.TypeFloat, false, nil
		}, nil, "NUMBERVALUE")
	defRow("EXACT", "text", "True when two texts are identical, capitals included.", "EXACT(text1, text2)", "bool", []ArgDef{tArg("text1"), tArg("text2")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " = " + a[1].sql + ")", semantic.TypeBoolean, true, nil
		}, nil)

	// ---- date ----
	defRow("TODAY", "date", "Today's date, taken when the query runs.", "TODAY()", "date", nil,
		func(c *ectx, _ *formula.Call, _ []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			switch c.d.Name() {
			case "sqlite":
				return "date('now')", semantic.TypeDate, false, nil
			case "mssql":
				return "CAST(GETDATE() AS date)", semantic.TypeDate, false, nil
			case "oracle":
				return "TRUNC(SYSDATE)", semantic.TypeDate, false, nil
			case "clickhouse":
				return "today()", semantic.TypeDate, false, nil
			case "bigquery":
				return "CURRENT_DATE()", semantic.TypeDate, false, nil
			}
			return "CURRENT_DATE", semantic.TypeDate, false, nil
		}, []Example{ex1(`DATEDIFF(order_date, TODAY(), "day")`, "Age of an order in days")})
	start := func(name, unit, summary string) {
		defRow(name, "date", summary, name+"(date)", "date", []ArgDef{dArg("date")},
			func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				s, err := c.d.TruncateTime(a[0].sql, a[0].typ, semantic.TimeGrain(unit))
				if err != nil {
					return "", "", false, errAt(call.P, "unsupported", "%v", err)
				}
				return s, a[0].typ, false, nil
			}, nil)
	}
	start("START_OF_WEEK", "week", "The Monday of the date's week.")
	start("START_OF_MONTH", "month", "The first day of the date's month.")
	start("START_OF_QUARTER", "quarter", "The first day of the date's quarter.")
	start("START_OF_YEAR", "year", "The first day of the date's year.")
	endOf := func(name, unit string, step int, summary string) {
		defRow(name, "date", summary, name+"(date)", "date", []ArgDef{dArg("date")},
			func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				t := a[0].typ
				s, err := c.d.TruncateTime(a[0].sql, t, semantic.TimeGrain(unit))
				if err == nil {
					s, err = c.d.AddInterval(s, t, semantic.TimeGrain(unit), step)
				}
				if err == nil {
					s, err = c.d.AddInterval(s, t, semantic.GrainDay, -1)
				}
				if err != nil {
					return "", "", false, errAt(call.P, "unsupported", "%v", err)
				}
				return s, t, false, nil
			}, nil)
	}
	endOf("END_OF_QUARTER", "quarter", 1, "The last day of the date's quarter.")
	endOf("END_OF_YEAR", "year", 1, "The last day of the date's year.")
	endOf("END_OF_WEEK", "week", 1, "The Sunday of the date's week.")
	defRow("ISWEEKEND", "date", "True for Saturday and Sunday.", "ISWEEKEND(date)", "bool", []ArgDef{dArg("date")},
		func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			s, err := datePart(c.d, "dow", a[0].sql)
			if err != nil {
				return "", "", false, errAt(call.P, "unsupported", "%v", err)
			}
			return "(" + s + " >= 6)", semantic.TypeBoolean, true, nil
		}, nil)
	defRow("DATEDIFF", "date", "Whole units between two dates (end minus start). Units: day, month, quarter, year.", `DATEDIFF(start, end, "day")`, "number",
		[]ArgDef{dArg("start"), dArg("end"), a("unit", "text", "day, month, quarter or year.")},
		func(c *ectx, call *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			g, d := grainArg(a[2], call.Args[2].Span())
			if d != nil {
				return "", "", false, d
			}
			x, d := c.dateDiff(call, a[0].sql, a[1].sql, g)
			if d != nil {
				return "", "", false, d
			}
			return x, semantic.TypeInteger, false, nil
		}, []Example{ex1(`DATEDIFF(signup_date, order_date, "day")`, "Days from signup to order")}, "DATEDIF")

	// ---- aggregates built from sums ----
	moments()

	// ---- lookup ----
	register(&FuncDef{
		Name: "XLOOKUP", Category: "lookup", Kind: "row",
		Summary:   "Finds the row whose key equals a value and returns another column from it, like Excel's XLOOKUP over the same data. If several rows match, the largest result is used.",
		Signature: "XLOOKUP(value, keys, results, [if_missing])", Returns: "any", Aliases: []string{"LOOKUP"},
		Args: []ArgDef{vArg("value"), a("keys", "any", "A column to search in."), a("results", "any", "The column to return from the matching row."), opt(vArg("if_missing"))},
		Examples: []Example{
			ex1("XLOOKUP(region, region, budget)", "Each row's own region budget"),
			ex1(`XLOOKUP("North", region, revenue, 0)`, "One fixed row's value on every row"),
		},
		row: func(c *ectx, call *formula.Call, a []*ex) (*ex, *Diagnostic) {
			if c.mode != modeRow || c.from == "" {
				return nil, errAt(call.P, "lookup_context", "XLOOKUP works on single rows, in a formula or filter step.")
			}
			if c.d.Name() == "clickhouse" {
				return nil, errAt(call.P, "unsupported", "ClickHouse does not support lookups against the same data; use a group step and a join in the model instead.")
			}
			cp := *c
			cp.qual = c.from
			v, d := cp.node(call.Args[0])
			if d != nil {
				return nil, d
			}
			if !comparableTypes(v.typ, a[1].typ) {
				return nil, errAt(call.Args[1].Span(), "type_mismatch", "XLOOKUP cannot compare %s with %s.", typeName(v.typ), typeName(a[1].typ))
			}
			q := "(SELECT MAX(" + a[2].sql + ") FROM " + c.from + " AS __l WHERE " + a[1].sql + " = " + v.sql + ")"
			// The keys and results are written without a prefix so that they
			// resolve to the inner relation; the value is qualified, so it
			// resolves to the current row.
			t := a[2].typ
			if len(a) > 3 {
				q = "COALESCE(" + q + ", " + a[3].sql + ")"
				t = pickType(&ex{typ: t}, a[3])
			}
			return &ex{sql: q, typ: t}, nil
		},
	})
}

func modSQL(c *ectx, x, y string) string {
	switch c.d.Name() {
	case "sqlite", "mssql":
		return "(" + x + " % " + y + ")"
	}
	return "MOD(" + x + ", " + y + ")"
}

func daysBetween(d, s, e string) (string, error) {
	switch d {
	case "postgres", "redshift", "duckdb":
		return "(CAST(" + e + " AS date) - CAST(" + s + " AS date))", nil
	case "mysql", "databricks":
		return "DATEDIFF(" + e + ", " + s + ")", nil
	case "mssql", "snowflake":
		return "DATEDIFF(day, " + s + ", " + e + ")", nil
	case "bigquery":
		return "DATE_DIFF(" + e + ", " + s + ", DAY)", nil
	case "trino":
		return "date_diff('day', " + s + ", " + e + ")", nil
	case "clickhouse":
		return "dateDiff('day', " + s + ", " + e + ")", nil
	case "oracle":
		return "(TRUNC(" + e + ") - TRUNC(" + s + "))", nil
	case "sqlite":
		return "CAST(ROUND(julianday(date(" + e + ")) - julianday(date(" + s + "))) AS integer)", nil
	}
	return "", fmt.Errorf("DATEDIFF in days is not available for %s", d)
}

// dateDiff counts whole units from s to e (day, month, quarter, year).
func (c *ectx) dateDiff(call *formula.Call, s, e string, g semantic.TimeGrain) (string, *Diagnostic) {
	switch g {
	case semantic.GrainMonth, semantic.GrainQuarter, semantic.GrainYear:
		ys, e1 := datePart(c.d, "year", s)
		ye, e2 := datePart(c.d, "year", e)
		ms, e3 := datePart(c.d, "month", s)
		me, e4 := datePart(c.d, "month", e)
		for _, err := range []error{e1, e2, e3, e4} {
			if err != nil {
				return "", errAt(call.P, "unsupported", "%v", err)
			}
		}
		months := "((" + ye + " - " + ys + ") * 12 + " + me + " - " + ms + ")"
		switch g {
		case semantic.GrainQuarter:
			return "CAST(" + months + " / 3 AS integer)", nil
		case semantic.GrainYear:
			return "(" + ye + " - " + ys + ")", nil
		}
		return months, nil
	case semantic.GrainDay:
		x, err := daysBetween(c.d.Name(), s, e)
		if err != nil {
			return "", errAt(call.P, "unsupported", "%v", err)
		}
		return x, nil
	}
	return "", errAt(call.P, "bad_unit", "DATEDIFF counts day, month, quarter or year.")
}
