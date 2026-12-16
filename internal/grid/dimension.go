// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// DimensionExpr is a bucket compiled to a semantic-model dimension.
type DimensionExpr struct {
	// Expr is raw SQL over the model's columns, written as ${column}.
	Expr string
	Type semantic.DataType
}

// refDialect writes column references as ${column}, the form a model
// dimension's expression uses, mapping query output names to source columns.
type refDialect struct {
	semantic.Dialect
	src map[string]string
}

func (r refDialect) QuoteIdent(name string) (string, error) {
	col, ok := r.src[name]
	if !ok {
		return "", fmt.Errorf("%q is not a plain column of the model", name)
	}
	return "${" + col + "}", nil
}

// BucketDimension turns a bucket step (width, edges, conditions, values or
// date parts) into a dimension expression, so a group made while exploring
// can be saved in the model. cols are the columns the bucket may use and src
// maps each of their names to the model column behind it. Values are written
// into the expression as literals; the model validator rejects anything that
// is not safe.
func BucketDimension(d semantic.Dialect, cols []Column, src map[string]string, bk *BucketStep) (*DimensionExpr, error) {
	b := &builder{d: refDialect{Dialect: d, src: src}, sc: &scope{cols: cols}}
	c := b.ctx(modeRow)
	var col Column
	if bk.Method != BucketConditions {
		var diag *Diagnostic
		if col, diag = b.resolveCol(bk.Column, "bucket.column"); diag != nil {
			return nil, errors.New(diag.Message)
		}
	}
	var out *bucketOut
	var diag *Diagnostic
	typ := semantic.TypeString
	switch bk.Method {
	case BucketWidth:
		out, diag = b.bucketWidth(c, bk, col)
	case BucketEdges:
		out, diag = b.bucketEdges(c, bk, col)
	case BucketConditions:
		out, diag = b.bucketConditions(c, bk)
	case BucketValues:
		out, diag = b.bucketValues(c, bk, col)
	case BucketDateParts:
		var e string
		if e, diag = b.bucketDatePart(bk, col); diag == nil {
			out, typ = &bucketOut{label: e}, semantic.TypeInteger
		}
	default:
		return nil, fmt.Errorf("a %s group depends on the data and cannot be saved as a dimension", bk.Method)
	}
	if diag != nil {
		return nil, errors.New(diag.Message)
	}
	expr, err := inlineParams(out.label, b.args)
	if err != nil {
		return nil, err
	}
	return &DimensionExpr{Expr: expr, Type: typ}, nil
}

// inlineParams writes the bound values of sql into it as literals.
func inlineParams(sql string, args []any) (string, error) {
	const m = "\x00"
	var out strings.Builder
	for {
		i := strings.Index(sql, m)
		if i < 0 {
			out.WriteString(sql)
			return out.String(), nil
		}
		j := strings.Index(sql[i+1:], m)
		if j < 0 {
			return "", errors.New("grid: unterminated parameter marker")
		}
		n, err := strconv.Atoi(sql[i+1 : i+1+j])
		if err != nil || n < 0 || n >= len(args) {
			return "", errors.New("grid: bad parameter marker")
		}
		lit, err := literal(args[n])
		if err != nil {
			return "", err
		}
		out.WriteString(sql[:i])
		out.WriteString(lit)
		sql = sql[i+1+j+1:]
	}
}

func literal(v any) (string, error) {
	switch x := v.(type) {
	case string:
		if strings.ContainsAny(x, "\\\x00;") || strings.Contains(x, "--") || strings.Contains(x, "/*") {
			return "", fmt.Errorf("the text %q has characters that cannot be written into a model expression", x)
		}
		return "'" + strings.ReplaceAll(x, "'", "''") + "'", nil
	case int:
		return strconv.Itoa(x), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case float64:
		return num(x), nil
	}
	return "", fmt.Errorf("a value of type %T cannot be saved in a model expression", v)
}
