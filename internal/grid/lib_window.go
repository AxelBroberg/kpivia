// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"errors"
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

const (
	runningFrame = "ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW"
)

func init() {
	byGroup := "Add BY group to restart per group."
	// Running aggregates over the order given.
	running := func(name string, fn semantic.AggFunc, summary string, typ func(semantic.DataType) semantic.DataType) {
		register(&FuncDef{
			Name: name, Category: "window", Kind: "window", Summary: summary, needOrder: true,
			Signature: name + "(values ORDER BY order [BY group, ...])", Returns: "number",
			Args:     []ArgDef{a("values", "any", "The column or formula to accumulate.")},
			Examples: []Example{ex1(name+"(revenue ORDER BY month)", "Cumulative over time"), ex1(name+"(revenue ORDER BY month BY region)", byGroup)},
			win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
				s, err := c.d.Aggregate(fn, args[0].sql)
				return s + " " + o.clause(runningFrame), typ(args[0].typ), err
			},
		})
	}
	sumT := func(t semantic.DataType) semantic.DataType {
		if t == semantic.TypeFloat {
			return semantic.TypeFloat
		}
		return semantic.TypeDecimal
	}
	running("RUNNING_SUM", semantic.AggSum, "Cumulative total up to and including each row.", sumT)
	running("RUNNING_AVG", semantic.AggAvg, "Average of all rows up to and including each row.", sumT)
	running("RUNNING_MIN", semantic.AggMin, "Smallest value so far.", func(t semantic.DataType) semantic.DataType { return t })
	running("RUNNING_MAX", semantic.AggMax, "Largest value so far.", func(t semantic.DataType) semantic.DataType { return t })
	register(&FuncDef{
		Name: "RUNNING_COUNT", Category: "window", Kind: "window", Summary: "Number of rows so far.", needOrder: true,
		Signature: "RUNNING_COUNT(ORDER BY order [BY group, ...])", Returns: "number",
		win: func(c *ectx, _ []*ex, o winOver) (string, semantic.DataType, error) {
			s, err := c.d.Aggregate(semantic.AggCount, "")
			return s + " " + o.clause(runningFrame), semantic.TypeInteger, err
		},
	})

	// Moving windows of a fixed number of rows.
	moving := func(name string, fn semantic.AggFunc, summary string) {
		register(&FuncDef{
			Name: name, Category: "window", Kind: "window", Summary: summary, needOrder: true,
			Signature: name + "(values, rows ORDER BY order [BY group, ...])", Returns: "number",
			Args:     []ArgDef{a("values", "any", ""), a("rows", "number", "How many rows the window spans, a whole number such as 7.")},
			Examples: []Example{ex1(name+"(revenue, 3 ORDER BY month)", "Over the current and two previous rows")},
			win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
				if args[1].ival == nil || *args[1].ival < 1 || *args[1].ival > 10000 {
					return "", "", errors.New("the number of rows must be a fixed whole number from 1 to 10000")
				}
				s, err := c.d.Aggregate(fn, args[0].sql)
				frame := "ROWS BETWEEN " + strconv.FormatInt(*args[1].ival-1, 10) + " PRECEDING AND CURRENT ROW"
				return s + " " + o.clause(frame), sumT(args[0].typ), err
			},
		})
	}
	moving("MOVING_AVG", semantic.AggAvg, "Average over the last number of rows, the current one included.")
	moving("MOVING_SUM", semantic.AggSum, "Total over the last number of rows, the current one included.")

	// Neighbouring rows.
	neighbour := func(name, fn, summary string) {
		register(&FuncDef{
			Name: name, Category: "window", Kind: "window", Summary: summary, needOrder: true,
			Signature: name + "(values, [rows] ORDER BY order [BY group, ...])", Returns: "any",
			Args:     []ArgDef{a("values", "any", ""), opt(a("rows", "number", "How many rows away, default 1. A whole number."))},
			Examples: []Example{ex1(name+"(revenue ORDER BY month)", ""), ex1(name+"(revenue, 12 ORDER BY month BY region)", "Twelve rows away, per region")},
			win: func(_ *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
				n := int64(1)
				if len(args) > 1 {
					if args[1].ival == nil || *args[1].ival < 1 || *args[1].ival > 10000 {
						return "", "", errors.New("the distance must be a fixed whole number from 1 to 10000")
					}
					n = *args[1].ival
				}
				return fn + "(" + args[0].sql + ", " + strconv.FormatInt(n, 10) + ") " + o.clause(""), args[0].typ, nil
			},
		})
	}
	neighbour("LAG", "LAG", "The value some rows before this one in the order, or empty at the start.")
	neighbour("LEAD", "LEAD", "The value some rows after this one in the order, or empty at the end.")
	change := func(name, summary string, pct bool) {
		register(&FuncDef{
			Name: name, Category: "window", Kind: "window", Summary: summary, needOrder: true,
			Signature: name + "(values, [rows] ORDER BY order [BY group, ...])", Returns: "number",
			Args:     []ArgDef{a("values", "number", ""), opt(a("rows", "number", "How many rows back, default 1. Use 12 for year over year on monthly rows."))},
			Examples: []Example{ex1(name+"(revenue ORDER BY month)", "Versus the previous month"), ex1(name+"(revenue, 12 ORDER BY month)", "Versus the same month last year")},
			win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
				n := int64(1)
				if len(args) > 1 {
					if args[1].ival == nil || *args[1].ival < 1 || *args[1].ival > 10000 {
						return "", "", errors.New("the distance must be a fixed whole number from 1 to 10000")
					}
					n = *args[1].ival
				}
				prev := "LAG(" + args[0].sql + ", " + strconv.FormatInt(n, 10) + ") " + o.clause("")
				if pct {
					return c.d.SafeDivide("("+args[0].sql+" - "+prev+")", prev), semantic.TypeFloat, nil
				}
				return "(" + args[0].sql + " - " + prev + ")", sumT(args[0].typ), nil
			},
		})
	}
	change("CHANGE", "Difference from the row some rows before. Assumes one row per period, with no gaps.", false)
	change("PCT_CHANGE", "Change from the row some rows before, as a fraction (0.1 is 10 percent). Assumes one row per period, with no gaps.", true)

	// Ranks and shares.
	rank := func(name, fn, summary string) {
		register(&FuncDef{
			Name: name, Category: "window", Kind: "window", Summary: summary,
			Signature: name + "(values [BY group, ...])", Returns: "number",
			Args:     []ArgDef{a("values", "any", "Ranked from biggest (1) to smallest.")},
			Examples: []Example{ex1(name+"(revenue BY region) <= 3", "The top three per region (in a filter)")},
			win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
				o.order = []string{c.d.OrderBy(args[0].sql, true, semantic.NullsLast)}
				return fn + "() " + o.clause(""), semantic.TypeInteger, nil
			},
		})
	}
	rank("RANK", "RANK", "Position by size, with ties sharing a rank and leaving gaps (1, 2, 2, 4).")
	rank("DENSE_RANK", "DENSE_RANK", "Position by size, with ties sharing a rank and no gaps (1, 2, 2, 3).")
	register(&FuncDef{
		Name: "ROW_NUMBER", Category: "window", Kind: "window", Summary: "Number the rows 1, 2, 3 in the given order.", needOrder: true,
		Signature: "ROW_NUMBER(ORDER BY order [BY group, ...])", Returns: "number",
		win: func(_ *ectx, _ []*ex, o winOver) (string, semantic.DataType, error) {
			return "ROW_NUMBER() " + o.clause(""), semantic.TypeInteger, nil
		},
	})
	register(&FuncDef{
		Name: "PERCENT_OF_TOTAL", Category: "window", Kind: "window", Summary: "Each value as a fraction of the total, over all rows or per group.",
		Signature: "PERCENT_OF_TOTAL(values [BY group, ...])", Returns: "number", Aliases: []string{"SHARE"},
		Args:     []ArgDef{a("values", "number", "")},
		Examples: []Example{ex1("PERCENT_OF_TOTAL(revenue BY region)", "Share of the region's revenue")},
		win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
			tot, err := c.d.Aggregate(semantic.AggSum, args[0].sql)
			if err != nil {
				return "", "", err
			}
			return c.d.SafeDivide(args[0].sql, tot+" "+o.clause("")), semantic.TypeFloat, nil
		},
	})
	register(&FuncDef{
		Name: "NTILE", Category: "window", Kind: "window", Summary: "Splits the rows into equal-count groups (4 is quartiles) and returns the group number.",
		Signature: "NTILE(values, groups [BY group, ...])", Returns: "number",
		Args: []ArgDef{a("values", "any", "Rows are ordered by this, smallest first."), a("groups", "number", "A whole number from 2 to 100.")},
		win: func(c *ectx, args []*ex, o winOver) (string, semantic.DataType, error) {
			if args[1].ival == nil || *args[1].ival < 2 || *args[1].ival > 100 {
				return "", "", errors.New("the number of groups must be a fixed whole number from 2 to 100")
			}
			o.order = []string{c.d.OrderBy(args[0].sql, false, semantic.NullsLast)}
			return "NTILE(" + strconv.FormatInt(*args[1].ival, 10) + ") " + o.clause(""), semantic.TypeInteger, nil
		},
	})
}
