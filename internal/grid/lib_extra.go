// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Everyday helpers that read better than the expression they expand to. All
// of them are built from portable SQL, so they compile on every dialect.
func init() {
	defRow("CUBE", "math", "A number times itself twice.", "CUBE(number)", "number", []ArgDef{nArg("number")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " * " + a[0].sql + " * " + a[0].sql + ")", a[0].typ, false, nil
		}, []Example{ex1("CUBE(side)", "Volume of a cube")})
	defRow("RECIPROCAL", "math", "One divided by the number; empty when it is zero.", "RECIPROCAL(number)", "number", []ArgDef{nArg("number")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return c.d.SafeDivide("1", a[0].sql), semantic.TypeFloat, false, nil
		}, []Example{ex1("RECIPROCAL(price)", "Units per currency unit")})
	defRow("ABS_DIFF", "math", "The distance between two numbers, never negative.", "ABS_DIFF(a, b)", "number", []ArgDef{nArg("a"), nArg("b")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "ABS(" + a[0].sql + " - " + a[1].sql + ")", semantic.TypeFloat, false, nil
		}, []Example{ex1("ABS_DIFF(actual, budget)", "Deviation from budget")})
	defRow("PERCENT_DIFF", "math", "How far a is from b as a fraction of b; empty when b is zero.", "PERCENT_DIFF(a, b)", "number", []ArgDef{nArg("a"), nArg("b")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return c.d.SafeDivide("("+a[0].sql+" - "+a[1].sql+")", "ABS("+a[1].sql+")"), semantic.TypeFloat, false, nil
		}, []Example{ex1("PERCENT_DIFF(actual, budget)", "Over or under budget, as a fraction")})
	defRow("MARGIN", "math", "Profit as a fraction of revenue; empty when revenue is zero.", "MARGIN(revenue, cost)", "number", []ArgDef{nArg("revenue"), nArg("cost")},
		func(c *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return c.d.SafeDivide("("+a[0].sql+" - "+a[1].sql+")", a[0].sql), semantic.TypeFloat, false, nil
		}, []Example{ex1("MARGIN(revenue, cost)", "Gross margin")})
	sign := func(name, op, summary string) {
		defRow(name, "math", summary, name+"(number)", "bool", []ArgDef{nArg("number")},
			func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
				return "(" + a[0].sql + " " + op + " 0)", semantic.TypeBoolean, true, nil
			}, []Example{ex1(name+"(balance)", "Test the sign of a balance")})
	}
	sign("ISPOSITIVE", ">", "True when the number is above zero.")
	sign("ISNEGATIVE", "<", "True when the number is below zero.")
	sign("ISZERO", "=", "True when the number is exactly zero.")

	defRow("ISEMPTY", "text", "True when the text is missing or has no characters.", "ISEMPTY(text)", "bool", []ArgDef{tArg("text")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " IS NULL OR " + a[0].sql + " = '')", semantic.TypeBoolean, true, nil
		}, []Example{ex1("ISEMPTY(comment)", "Rows without a comment")})
	defRow("ISNOTEMPTY", "text", "True when the text has at least one character.", "ISNOTEMPTY(text)", "bool", []ArgDef{tArg("text")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " IS NOT NULL AND " + a[0].sql + " <> '')", semantic.TypeBoolean, true, nil
		}, []Example{ex1("ISNOTEMPTY(comment)", "Rows with a comment")})

	defRow("IS_BEFORE", "date", "True when the first date is earlier than the second.", "IS_BEFORE(date, other)", "bool", []ArgDef{dArg("date"), dArg("other")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " < " + a[1].sql + ")", semantic.TypeBoolean, true, nil
		}, []Example{ex1("IS_BEFORE(shipped, due)", "Shipped early")})
	defRow("IS_AFTER", "date", "True when the first date is later than the second.", "IS_AFTER(date, other)", "bool", []ArgDef{dArg("date"), dArg("other")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(" + a[0].sql + " > " + a[1].sql + ")", semantic.TypeBoolean, true, nil
		}, []Example{ex1("IS_AFTER(shipped, due)", "Shipped late")})

	defRow("FLAG", "logical", "1 when the condition is true, otherwise 0. Handy for counting with SUM.", "FLAG(condition)", "number",
		[]ArgDef{a("condition", "condition", "")},
		func(_ *ectx, _ *formula.Call, a []*ex) (string, semantic.DataType, bool, *Diagnostic) {
			return "(CASE WHEN " + a[0].sql + " THEN 1 ELSE 0 END)", semantic.TypeInteger, false, nil
		}, []Example{ex1("SUM(FLAG(revenue > 100))", "Number of large orders")})
}
