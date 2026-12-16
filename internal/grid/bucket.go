// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// bucketOut is what a bucket method produces: a label expression and the
// expression of its sort key.
type bucketOut struct{ label, ord string }

func (b *builder) bucketStep(st *Step, pos int) *Diagnostic {
	bk := st.Bucket
	if d := b.newName(bk.Name, "bucket.name", false); d != nil {
		return d
	}
	c := b.ctx(modeRow)
	var col Column
	if bk.Method != BucketConditions {
		var d *Diagnostic
		col, d = b.resolveCol(bk.Column, "bucket.column")
		if d != nil {
			return d
		}
	}
	var out *bucketOut
	var d *Diagnostic
	outType := semantic.TypeString
	expr := ""
	switch bk.Method {
	case BucketWidth:
		out, d = b.bucketWidth(c, bk, col)
	case BucketEdges:
		out, d = b.bucketEdges(c, bk, col)
	case BucketConditions:
		out, d = b.bucketConditions(c, bk)
	case BucketValues:
		out, d = b.bucketValues(c, bk, col)
	case BucketQuantile:
		return b.bucketQuantile(st, c, bk, col, pos)
	case BucketDateParts:
		var e string
		e, d = b.bucketDatePart(bk, col)
		if d == nil {
			out, outType = &bucketOut{label: e}, semantic.TypeInteger
		}
	case BucketTopN:
		return b.bucketTopN(st, c, bk, col, pos)
	}
	if d != nil {
		return d
	}
	expr = describeBucket(bk)

	nameQ, _ := b.qi(bk.Name)
	all, d := b.selectCols(b.sc.cols)
	if d != nil {
		return d
	}
	parts := []string{all, out.label + " AS " + nameQ}
	cols := append([]Column(nil), b.sc.cols...)
	nc := Column{Name: bk.Name, Type: outType, Origin: OriginBucket, StepID: st.ID, Expression: expr, IsGroup: true}
	if out.ord != "" {
		ordName := "__o" + strconv.Itoa(pos)
		oq, _ := b.qi(ordName)
		parts = append(parts, out.ord+" AS "+oq)
		nc.Ord = ordName
		cols = append(cols, nc, Column{Name: ordName, Type: semantic.TypeInteger, Hidden: true})
	} else {
		cols = append(cols, nc)
	}
	b.addCTE("SELECT " + strings.Join(parts, ", ") + " FROM " + b.prev)
	b.sc = &scope{cols: cols}
	return nil
}

func describeBucket(bk *BucketStep) string {
	switch bk.Method {
	case BucketWidth:
		return fmt.Sprintf("BUCKET(%s, width %s)", quoteRef(bk.Column), num(bk.Width.Size))
	case BucketEdges:
		parts := make([]string, len(bk.Edges.Edges))
		for i, e := range bk.Edges.Edges {
			parts[i] = num(e)
		}
		return fmt.Sprintf("BUCKET(%s, %s)", quoteRef(bk.Column), strings.Join(parts, ", "))
	case BucketQuantile:
		return fmt.Sprintf("QUANTILE_BUCKET(%s, %d)", quoteRef(bk.Column), bk.Quantile.Count)
	case BucketDateParts:
		return fmt.Sprintf("%s(%s)", strings.ToUpper(string(bk.DateParts.Part)), quoteRef(bk.Column))
	case BucketTopN:
		return fmt.Sprintf("TOP_N_OTHER(%s, %d)", quoteRef(bk.Column), bk.TopN.N)
	case BucketValues:
		return fmt.Sprintf("GROUP VALUES OF %s", quoteRef(bk.Column))
	}
	var parts []string
	for _, t := range bk.Conditions.Tiers {
		parts = append(parts, t.When, strconv.Quote(t.Label))
	}
	return "IFS(" + strings.Join(parts, ", ") + ")"
}

func (b *builder) numCol(col Column, field string) (string, *Diagnostic) {
	if !col.Type.Numeric() && col.Type != semantic.TypeUnknown {
		return "", stepDiag("type_mismatch", field, "%q is %s; this needs a number column.", col.Name, typeName(col.Type))
	}
	q, d := b.qi(col.Name)
	if d != nil {
		d.Field = field
	}
	return q, d
}

func (b *builder) textParam(c *ectx, s string) (string, *Diagnostic) {
	cast, err := b.d.Cast(c.param(s), semantic.TypeString)
	if err != nil {
		return "", stepDiag("unsupported", "", "%v", err)
	}
	return cast, nil
}

func (b *builder) bucketWidth(c *ectx, bk *BucketStep, col Column) (*bucketOut, *Diagnostic) {
	x, d := b.numCol(col, "bucket.column")
	if d != nil {
		return nil, d
	}
	w := bk.Width
	size, start := num(w.Size), num(w.Start)
	q := b.d.SafeDivide("("+x+" - "+start+")", size)
	idx, err := b.d.Cast("FLOOR("+q+")", semantic.TypeInteger)
	if err != nil {
		return nil, stepDiag("unsupported", "bucket.width", "%v", err)
	}
	lo := "(" + start + " + " + idx + " * " + size + ")"
	hi := "(" + start + " + (" + idx + " + 1) * " + size + ")"
	loT, err1 := b.d.Cast(lo, semantic.TypeString)
	hiT, err2 := b.d.Cast(hi, semantic.TypeString)
	if err1 != nil || err2 != nil {
		return nil, stepDiag("unsupported", "bucket.width", "%v", errOr(err1, err2))
	}
	to, d := b.textParam(c, " to ")
	if d != nil {
		return nil, d
	}
	label := "CASE WHEN " + x + " IS NULL THEN NULL ELSE " + b.concat3(loT, to, hiT) + " END"
	return &bucketOut{label: label, ord: "CASE WHEN " + x + " IS NULL THEN NULL ELSE " + idx + " END"}, nil
}

func errOr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

func (b *builder) concat3(x, y, z string) string {
	c := &ectx{d: b.d}
	return c.concat(c.concat(x, y), z)
}

func (b *builder) bucketEdges(c *ectx, bk *BucketStep, col Column) (*bucketOut, *Diagnostic) {
	x, d := b.numCol(col, "bucket.column")
	if d != nil {
		return nil, d
	}
	e := bk.Edges
	labels := e.Labels
	if len(labels) == 0 {
		for i := 0; i <= len(e.Edges); i++ {
			switch {
			case i == 0 && !e.RightClosed:
				labels = append(labels, "Under "+num(e.Edges[0]))
			case i == 0:
				labels = append(labels, "Up to "+num(e.Edges[0]))
			case i == len(e.Edges) && !e.RightClosed:
				labels = append(labels, num(e.Edges[i-1])+" and over")
			case i == len(e.Edges):
				labels = append(labels, "Over "+num(e.Edges[i-1]))
			default:
				labels = append(labels, num(e.Edges[i-1])+" to "+num(e.Edges[i]))
			}
		}
	}
	op := "<"
	if e.RightClosed {
		op = "<="
	}
	var lb, ob strings.Builder
	lb.WriteString("CASE WHEN " + x + " IS NULL THEN NULL")
	ob.WriteString("CASE WHEN " + x + " IS NULL THEN NULL")
	for i, edge := range e.Edges {
		p, d := b.textParam(c, labels[i])
		if d != nil {
			return nil, d
		}
		lb.WriteString(" WHEN " + x + " " + op + " " + num(edge) + " THEN " + p)
		ob.WriteString(" WHEN " + x + " " + op + " " + num(edge) + " THEN " + strconv.Itoa(i+1))
	}
	last, d := b.textParam(c, labels[len(e.Edges)])
	if d != nil {
		return nil, d
	}
	lb.WriteString(" ELSE " + last + " END")
	ob.WriteString(" ELSE " + strconv.Itoa(len(e.Edges)+1) + " END")
	return &bucketOut{label: lb.String(), ord: ob.String()}, nil
}

func (b *builder) bucketConditions(c *ectx, bk *BucketStep) (*bucketOut, *Diagnostic) {
	var lb, ob strings.Builder
	lb.WriteString("CASE")
	ob.WriteString("CASE")
	for i, t := range bk.Conditions.Tiers {
		c.field = fmt.Sprintf("bucket.conditions.tiers[%d].when", i)
		p, d := c.compilePred(t.When)
		if d != nil {
			return nil, d
		}
		lp, d := b.textParam(c, t.Label)
		if d != nil {
			return nil, d
		}
		lb.WriteString(" WHEN " + p.sql + " THEN " + lp)
		ob.WriteString(" WHEN " + p.sql + " THEN " + strconv.Itoa(i+1))
	}
	if o := bk.Conditions.Otherwise; o != "" {
		lp, d := b.textParam(c, o)
		if d != nil {
			return nil, d
		}
		lb.WriteString(" ELSE " + lp)
		ob.WriteString(" ELSE " + strconv.Itoa(len(bk.Conditions.Tiers)+1))
	}
	lb.WriteString(" END")
	ob.WriteString(" END")
	// Conditions bound as parameters appear twice (label and order key); the
	// shared markers bind once per occurrence, which is what bindOffset does.
	return &bucketOut{label: lb.String(), ord: ob.String()}, nil
}

func (b *builder) valueSQL(c *ectx, col Column, v any, idx int) (string, *Diagnostic) {
	field := fmt.Sprintf("bucket.values (value %d)", idx+1)
	switch {
	case col.Type == semantic.TypeString || col.Type == semantic.TypeUnknown:
		s, ok := v.(string)
		if !ok {
			return "", stepDiag("type_mismatch", field, "%q holds text, so every value must be text; got %v.", col.Name, v)
		}
		return b.textParam(c, s)
	case col.Type.Numeric():
		var f float64
		switch n := v.(type) {
		case float64:
			f = n
		case int:
			f = float64(n)
		case int64:
			f = float64(n)
		case string: // decimals and large integers are strings in results
			parsed, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return "", stepDiag("type_mismatch", field, "%q holds numbers, so every value must be a number; got %v.", col.Name, v)
			}
			f = parsed
		default:
			return "", stepDiag("type_mismatch", field, "%q holds numbers, so every value must be a number; got %v.", col.Name, v)
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", stepDiag("type_mismatch", field, "Not a usable number.")
		}
		return num(f), nil
	case col.Type.Temporal():
		if tm, ok := v.(time.Time); ok {
			cast, err := c.d.Cast(c.param(tm.UTC()), col.Type)
			if err != nil {
				return "", stepDiag("unsupported", field, "%v", err)
			}
			return cast, nil
		}
		s, ok := v.(string)
		if !ok {
			return "", stepDiag("type_mismatch", field, "%q holds dates, so every value must be a date text; got %v.", col.Name, v)
		}
		cast, d := c.dateLiteral(s, col.Type, formula.Pos{})
		if d != nil {
			d.Field = field
		}
		return cast, d
	}
	return "", stepDiag("type_mismatch", field, "Groups by chosen values are not available for %s columns.", typeName(col.Type))
}

func (b *builder) bucketValues(c *ectx, bk *BucketStep, col Column) (*bucketOut, *Diagnostic) {
	x, d := b.qi(col.Name)
	if d != nil {
		return nil, d
	}
	var lb, ob strings.Builder
	lb.WriteString("CASE")
	ob.WriteString("CASE")
	for gi, g := range bk.Values.Groups {
		if len(g.Values) == 0 {
			continue
		}
		lits := make([]string, len(g.Values))
		for i, v := range g.Values {
			s, d := b.valueSQL(c, col, v, i)
			if d != nil {
				return nil, d
			}
			lits[i] = s
		}
		lp, d := b.textParam(c, g.Label)
		if d != nil {
			return nil, d
		}
		cond := x + " IN (" + strings.Join(lits, ", ") + ")"
		lb.WriteString(" WHEN " + cond + " THEN " + lp)
		ob.WriteString(" WHEN " + cond + " THEN " + strconv.Itoa(gi+1))
	}
	if o := bk.Values.Otherwise; o != "" {
		lp, d := b.textParam(c, o)
		if d != nil {
			return nil, d
		}
		lb.WriteString(" ELSE " + lp)
		ob.WriteString(" ELSE " + strconv.Itoa(len(bk.Values.Groups)+1))
	}
	lb.WriteString(" END")
	ob.WriteString(" END")
	return &bucketOut{label: lb.String(), ord: ob.String()}, nil
}

// The IN lists above are built once per use, so their parameters would be
// bound twice; the label and order key share them by text, and bindOffset
// binds each marker occurrence.

func (b *builder) bucketQuantile(st *Step, c *ectx, bk *BucketStep, col Column, pos int) *Diagnostic {
	x, d := b.numCol(col, "bucket.column")
	if d != nil {
		return d
	}
	q := bk.Quantile
	if !b.d.Capabilities().WindowFunctions {
		return stepDiag("unsupported", "bucket.quantile", "%s has no window functions, which quantile groups need.", b.d.Name())
	}
	labels := q.Labels
	if len(labels) == 0 {
		for i := 1; i <= q.Count; i++ {
			switch q.Count {
			case 4:
				labels = append(labels, "Q"+strconv.Itoa(i))
			case 10:
				labels = append(labels, "D"+strconv.Itoa(i))
			default:
				labels = append(labels, fmt.Sprintf("%d of %d", i, q.Count))
			}
		}
	}
	all, d := b.selectCols(b.sc.cols)
	if d != nil {
		return d
	}
	tn := "__q" + strconv.Itoa(pos)
	tq, _ := b.qi(tn)
	// Rows with no value are kept out of the tiles so they do not skew them.
	tile := "NTILE(" + strconv.Itoa(q.Count) + ") OVER (PARTITION BY CASE WHEN " + x + " IS NULL THEN 1 ELSE 0 END ORDER BY " + x + ")"
	b.addCTE("SELECT " + all + ", " + tile + " AS " + tq + " FROM " + b.prev)
	var lb strings.Builder
	lb.WriteString("CASE WHEN " + x + " IS NULL THEN NULL")
	for i, l := range labels {
		p, d := b.textParam(c, l)
		if d != nil {
			return d
		}
		lb.WriteString(" WHEN " + tq + " = " + strconv.Itoa(i+1) + " THEN " + p)
	}
	lb.WriteString(" END")
	nameQ, d := b.qi(bk.Name)
	if d != nil {
		return d
	}
	ordName := "__o" + strconv.Itoa(pos)
	oq, _ := b.qi(ordName)
	b.addCTE("SELECT " + all + ", " + lb.String() + " AS " + nameQ + ", CASE WHEN " + x + " IS NULL THEN NULL ELSE " + tq + " END AS " + oq + " FROM " + b.prev)
	cols := append([]Column(nil), b.sc.cols...)
	cols = append(cols,
		Column{Name: bk.Name, Type: semantic.TypeString, Origin: OriginBucket, StepID: st.ID, Expression: describeBucket(bk), IsGroup: true, Ord: ordName},
		Column{Name: ordName, Type: semantic.TypeInteger, Hidden: true})
	b.sc = &scope{cols: cols}
	return nil
}

func (b *builder) bucketDatePart(bk *BucketStep, col Column) (string, *Diagnostic) {
	if !col.Type.Temporal() && col.Type != semantic.TypeUnknown {
		return "", stepDiag("type_mismatch", "bucket.column", "%q is %s; date parts need a date column.", col.Name, typeName(col.Type))
	}
	x, d := b.qi(col.Name)
	if d != nil {
		return "", d
	}
	dp := bk.DateParts
	part := func(p string) (string, *Diagnostic) {
		s, err := datePart(b.d, p, x)
		if err != nil {
			return "", stepDiag("unsupported", "bucket.dateParts.part", "%v", err)
		}
		return s, nil
	}
	start := dp.FiscalYearStartMonth
	if start == 0 {
		start = 1
	}
	switch dp.Part {
	case PartYear:
		return part("year")
	case PartQuarter:
		return part("quarter")
	case PartMonth:
		return part("month")
	case PartWeek:
		return part("week")
	case PartDayOfWeek:
		return part("dow")
	case PartDayOfMonth:
		return part("day")
	case PartHour:
		return part("hour")
	}
	m, d2 := part("month")
	if d2 != nil {
		return "", d2
	}
	fm := "CASE WHEN " + m + " >= " + strconv.Itoa(start) + " THEN " + m + " - " + strconv.Itoa(start) + " + 1 ELSE " + m + " - " + strconv.Itoa(start) + " + 13 END"
	switch dp.Part {
	case PartFiscalMonth:
		return fm, nil
	case PartFiscalQuarter:
		return "CASE WHEN (" + fm + ") <= 3 THEN 1 WHEN (" + fm + ") <= 6 THEN 2 WHEN (" + fm + ") <= 9 THEN 3 ELSE 4 END", nil
	}
	y, d2 := part("year")
	if d2 != nil {
		return "", d2
	}
	if start == 1 {
		return y, nil
	}
	// A fiscal year is named by the calendar year it ends in.
	return "(" + y + " + CASE WHEN " + m + " >= " + strconv.Itoa(start) + " THEN 1 ELSE 0 END)", nil
}

func (b *builder) bucketTopN(st *Step, c *ectx, bk *BucketStep, col Column, pos int) *Diagnostic {
	t := bk.TopN
	if !b.d.Capabilities().WindowFunctions {
		return stepDiag("unsupported", "bucket.topN", "%s has no window functions, which top-N groups need.", b.d.Name())
	}
	x, d := b.qi(col.Name)
	if d != nil {
		return d
	}
	by := t.By
	if by == "" {
		by = "COUNT()"
	}
	ec := b.ctx(modeRow)
	ec.field = "bucket.topN.by"
	ec.implicitBy = []string{col.Name}
	e, d := ec.compileValue(by)
	if d != nil {
		return d
	}
	if e.kind != kindWin {
		return stepDiag("type_mismatch", "bucket.topN.by", "Rank by an aggregate such as SUM(revenue) or COUNT().")
	}
	all, d := b.selectCols(b.sc.cols)
	if d != nil {
		return d
	}
	tn, rn := "__t"+strconv.Itoa(pos), "__r"+strconv.Itoa(pos)
	tq, _ := b.qi(tn)
	rq, _ := b.qi(rn)
	b.addCTE("SELECT " + all + ", " + e.sql + " AS " + tq + " FROM " + b.prev)
	dense := "DENSE_RANK() OVER (ORDER BY " + b.d.OrderBy(tq, !t.Ascending, semantic.NullsLast) + ", " + b.d.OrderBy(x, false, semantic.NullsLast) + ")"
	b.addCTE("SELECT " + all + ", " + tq + ", " + dense + " AS " + rq + " FROM " + b.prev)

	other := t.OtherLabel
	if other == "" {
		other = "Other"
	}
	text := x
	if col.Type != semantic.TypeString {
		text, _ = b.d.Cast(x, semantic.TypeString)
	}
	op, d := b.textParam(c, other)
	if d != nil {
		return d
	}
	nameQ, d := b.qi(bk.Name)
	if d != nil {
		return d
	}
	ordName := "__o" + strconv.Itoa(pos)
	oq, _ := b.qi(ordName)
	n := strconv.Itoa(t.N)
	label := "CASE WHEN " + rq + " <= " + n + " THEN " + text + " ELSE " + op + " END"
	ord := "CASE WHEN " + rq + " <= " + n + " THEN " + rq + " ELSE " + strconv.Itoa(t.N+1) + " END"
	b.addCTE("SELECT " + all + ", " + label + " AS " + nameQ + ", " + ord + " AS " + oq + " FROM " + b.prev)
	cols := append([]Column(nil), b.sc.cols...)
	cols = append(cols,
		Column{Name: bk.Name, Type: semantic.TypeString, Origin: OriginBucket, StepID: st.ID, Expression: describeBucket(bk), IsGroup: true, Ord: ordName},
		Column{Name: ordName, Type: semantic.TypeInteger, Hidden: true})
	b.sc = &scope{cols: cols}
	return nil
}
