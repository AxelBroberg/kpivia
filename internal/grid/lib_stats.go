// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// moments registers statistics built from sums and counts, so they work on
// every dialect without engine-specific functions. They are plain group
// aggregates (no BY).
func moments() {
	sum := func(c *ectx, x string) (string, error) { return c.d.Aggregate(semantic.AggSum, x) }
	cnt := func(c *ectx, x string) (string, error) { return c.d.Aggregate(semantic.AggCount, x) }
	fl := func(c *ectx, x string) (string, error) { return c.d.Cast(x, semantic.TypeFloat) }

	one := func(name, summary string, aliases []string, f func(c *ectx, x string) (string, error)) {
		register(&FuncDef{
			Name: name, Category: "statistics", Kind: "aggregate", Summary: summary + " Only in group steps.",
			Signature: name + "(values)", Returns: "number", Aliases: aliases,
			Args:     []ArgDef{a("values", "number", "")},
			Examples: []Example{ex1(name+"(revenue)", "Per group")},
			agg: func(c *ectx, args []*ex) (string, semantic.DataType, bool, error) {
				s, err := f(c, args[0].sql)
				return s, semantic.TypeFloat, false, err
			},
		})
	}
	// variance returns the sum of squared deviations and the count.
	parts := func(c *ectx, x string) (ss, n string, err error) {
		fx, err := fl(c, x)
		if err != nil {
			return "", "", err
		}
		s1, err := sum(c, fx)
		if err != nil {
			return "", "", err
		}
		s2, err := sum(c, fx+" * "+fx)
		if err != nil {
			return "", "", err
		}
		n, err = cnt(c, x)
		if err != nil {
			return "", "", err
		}
		return "(" + s2 + " - " + s1 + " * " + s1 + " / NULLIF(" + n + ", 0))", n, nil
	}
	variance := func(sample bool) func(*ectx, string) (string, error) {
		return func(c *ectx, x string) (string, error) {
			ss, n, err := parts(c, x)
			if err != nil {
				return "", err
			}
			den := n
			if sample {
				den = "(" + n + " - 1)"
			}
			return "(" + ss + " / NULLIF(" + den + ", 0))", nil
		}
	}
	stdev := func(sample bool) func(*ectx, string) (string, error) {
		return func(c *ectx, x string) (string, error) {
			v, err := variance(sample)(c, x)
			if err != nil {
				return "", err
			}
			return "SQRT(CASE WHEN " + v + " < 0 THEN 0 ELSE " + v + " END)", nil
		}
	}
	one("STDEV", "Sample standard deviation: how spread out the values are.", []string{"STDDEV"}, stdev(true))
	one("STDEVP", "Standard deviation of the whole population.", nil, stdev(false))
	one("VAR", "Sample variance.", []string{"VARIANCE"}, variance(true))
	one("VARP", "Population variance.", nil, variance(false))
	one("SPREAD", "Largest minus smallest value.", []string{"RANGE_OF"}, func(c *ectx, x string) (string, error) {
		hi, err := c.d.Aggregate(semantic.AggMax, x)
		if err != nil {
			return "", err
		}
		lo, err := c.d.Aggregate(semantic.AggMin, x)
		return "(" + hi + " - " + lo + ")", err
	})
	one("COEFFICIENT_OF_VARIATION", "Standard deviation divided by the mean.", []string{"CV"}, func(c *ectx, x string) (string, error) {
		sd, err := stdev(true)(c, x)
		if err != nil {
			return "", err
		}
		fx, err := fl(c, x)
		if err != nil {
			return "", err
		}
		avg, err := c.d.Aggregate(semantic.AggAvg, fx)
		return "(" + sd + " / NULLIF(" + avg + ", 0))", err
	})
	one("COUNTBLANK", "Number of empty values.", nil, func(c *ectx, x string) (string, error) {
		return sum(c, "CASE WHEN "+x+" IS NULL THEN 1 ELSE 0 END")
	})

	// Two-column statistics. Rows where either side is empty are ignored.
	pair := func(name, summary string, aliases []string, f func(sxy, sx, sy, sxx, syy, n string) string) {
		register(&FuncDef{
			Name: name, Category: "statistics", Kind: "aggregate", Summary: summary + " Only in group steps.",
			Signature: name + "(y, x)", Returns: "number", Aliases: aliases,
			Args:     []ArgDef{a("y", "number", "The values to explain."), a("x", "number", "The values that explain them.")},
			Examples: []Example{ex1(name+"(revenue, ad_spend)", "Per group")},
			agg: func(c *ectx, args []*ex) (string, semantic.DataType, bool, error) {
				y, x := args[0].sql, args[1].sql
				fy, err := fl(c, y)
				if err != nil {
					return "", "", false, err
				}
				fx, err := fl(c, x)
				if err != nil {
					return "", "", false, err
				}
				both := x + " IS NULL OR " + y + " IS NULL"
				vx := "(CASE WHEN " + both + " THEN NULL ELSE " + fx + " END)"
				vy := "(CASE WHEN " + both + " THEN NULL ELSE " + fy + " END)"
				var out [6]string
				for i, e := range []string{vx + " * " + vy, vx, vy, vx + " * " + vx, vy + " * " + vy} {
					if out[i], err = sum(c, e); err != nil {
						return "", "", false, err
					}
				}
				if out[5], err = cnt(c, "CASE WHEN "+both+" THEN NULL ELSE 1 END"); err != nil {
					return "", "", false, err
				}
				return f(out[0], out[1], out[2], out[3], out[4], out[5]), semantic.TypeFloat, false, nil
			},
		})
	}
	cov := func(sxy, sx, sy, n string) string {
		return "(" + sxy + " - " + sx + " * " + sy + " / NULLIF(" + n + ", 0))"
	}
	pair("COVAR", "Sample covariance of two columns.", []string{"COVARIANCE"}, func(sxy, sx, sy, _, _, n string) string {
		return "(" + cov(sxy, sx, sy, n) + " / NULLIF(" + n + " - 1, 0))"
	})
	corr := func(sxy, sx, sy, sxx, syy, n string) string {
		vx := "(" + sxx + " - " + sx + " * " + sx + " / NULLIF(" + n + ", 0))"
		vy := "(" + syy + " - " + sy + " * " + sy + " / NULLIF(" + n + ", 0))"
		return "(" + cov(sxy, sx, sy, n) + " / NULLIF(SQRT(CASE WHEN " + vx + " * " + vy + " < 0 THEN 0 ELSE " + vx + " * " + vy + " END), 0))"
	}
	pair("CORREL", "Correlation of two columns, from -1 to 1.", []string{"CORR"}, corr)
	pair("RSQ", "R squared: how much of y a straight line on x explains, 0 to 1.", nil, func(sxy, sx, sy, sxx, syy, n string) string {
		r := corr(sxy, sx, sy, sxx, syy, n)
		return "(" + r + " * " + r + ")"
	})
	slope := func(sxy, sx, sy, sxx, _, n string) string {
		return "(" + cov(sxy, sx, sy, n) + " / NULLIF(" + sxx + " - " + sx + " * " + sx + " / NULLIF(" + n + ", 0), 0))"
	}
	pair("SLOPE", "Slope of the best straight line of y on x.", nil, slope)
	pair("INTERCEPT", "Where the best straight line of y on x crosses y at x = 0.", nil, func(sxy, sx, sy, sxx, syy, n string) string {
		return "(" + sy + " / NULLIF(" + n + ", 0) - " + slope(sxy, sx, sy, sxx, syy, n) + " * " + sx + " / NULLIF(" + n + ", 0))"
	})
	register(&FuncDef{
		Name: "SUMPRODUCT", Category: "aggregate", Kind: "aggregate", Summary: "Sum of the products of two columns, such as price times quantity.",
		Signature: "SUMPRODUCT(a, b [BY group, ...])", Returns: "number", Args: []ArgDef{a("a", "number", ""), a("b", "number", "")},
		Examples: []Example{ex1("SUMPRODUCT(price, qty)", "Revenue from price and quantity")},
		agg: func(c *ectx, args []*ex) (string, semantic.DataType, bool, error) {
			s, err := c.d.Aggregate(semantic.AggSum, args[0].sql+" * "+args[1].sql)
			return s, semantic.TypeDecimal, true, err
		},
	})
	register(&FuncDef{
		Name: "WEIGHTED_AVG", Category: "aggregate", Kind: "aggregate", Summary: "Average of values weighted by another column. Only in group steps.",
		Signature: "WEIGHTED_AVG(values, weights)", Returns: "number", Aliases: []string{"WAVG"},
		Args:     []ArgDef{a("values", "number", ""), a("weights", "number", "")},
		Examples: []Example{ex1("WEIGHTED_AVG(price, qty)", "Average price weighted by quantity")},
		agg: func(c *ectx, args []*ex) (string, semantic.DataType, bool, error) {
			fv, err := fl(c, args[0].sql)
			if err != nil {
				return "", "", false, err
			}
			num, err := sum(c, fv+" * "+args[1].sql)
			if err != nil {
				return "", "", false, err
			}
			den, err := sum(c, "CASE WHEN "+args[0].sql+" IS NULL THEN NULL ELSE "+args[1].sql+" END")
			return "(" + num + " / NULLIF(" + den + ", 0))", semantic.TypeFloat, false, err
		},
	})
}
