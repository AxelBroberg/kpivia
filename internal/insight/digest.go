// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Frequency is how often a digest is sent, and the length of the period it
// reports on.
type Frequency string

// Frequencies, from most to least frequent.
const (
	Daily   Frequency = "daily"
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
)

// Valid reports whether f is a known frequency.
func (f Frequency) Valid() bool { return f == Daily || f == Weekly || f == Monthly }

// rank orders frequencies by how often they send; higher is more often.
func (f Frequency) rank() int {
	switch f {
	case Daily:
		return 3
	case Weekly:
		return 2
	}
	return 1
}

// NoMoreOftenThan reports whether f sends no more often than o.
func (f Frequency) NoMoreOftenThan(o Frequency) bool { return f.rank() <= o.rank() }

// Periods returns the last complete period before now in loc and the one
// before it: yesterday and the day before, the previous Monday to Sunday
// week, or the previous calendar month.
func (f Frequency) Periods(now time.Time, loc *time.Location) (current, previous Period) {
	n := now.In(loc)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc)
	switch f {
	case Weekly:
		monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		return Period{monday.AddDate(0, 0, -7), monday}, Period{monday.AddDate(0, 0, -14), monday.AddDate(0, 0, -7)}
	case Monthly:
		first := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, loc)
		return Period{first.AddDate(0, -1, 0), first}, Period{first.AddDate(0, -2, 0), first.AddDate(0, -1, 0)}
	}
	return Period{today.AddDate(0, 0, -1), today}, Period{today.AddDate(0, 0, -2), today.AddDate(0, 0, -1)}
}

func (f Frequency) grain() semantic.TimeGrain {
	switch f {
	case Weekly:
		return semantic.GrainWeek
	case Monthly:
		return semantic.GrainMonth
	}
	return semantic.GrainDay
}

// Digest limits.
const (
	SparkPoints   = 12
	DigestDrivers = 3
)

// DigestRequest asks for the digest of one metric for one subject.
type DigestRequest struct {
	Measure       string
	TimeDimension string
	Filters       []*semantic.QueryFilter
	Segments      []string
	Frequency     Frequency
	// Location is the time zone periods are cut in; nil means UTC.
	Location *time.Location
	Now      time.Time
	// Dimensions to look for drivers in; empty uses the model's visible
	// string and boolean dimensions.
	Dimensions []string
}

// DigestDriver is one of the top contributions to the change.
type DigestDriver struct {
	Dimension string  `json:"dimension"`
	Value     string  `json:"value"`
	Change    float64 `json:"change"`
}

// Digest is what one recipient is told about one metric.
type Digest struct {
	Measure   string    `json:"measure"`
	Label     string    `json:"label"`
	Frequency Frequency `json:"frequency"`
	Current   Period    `json:"-"`
	Previous  Period    `json:"-"`
	// Value and PreviousValue are nil when the period had no data.
	Value         *float64 `json:"value"`
	PreviousValue *float64 `json:"previousValue"`
	Change        *float64 `json:"change"`
	// ChangePercent is nil when the previous value is missing or zero.
	ChangePercent *float64 `json:"changePercent"`
	// Series is the metric per period, oldest first, ending with the
	// reported period.
	Series  []float64      `json:"series"`
	Drivers []DigestDriver `json:"drivers"`
}

// BuildDigest computes the digest through ex, so it contains only what the
// executor's subject may query. Drivers are best effort: a metric that does
// not decompose, or dimensions the subject may not read, simply give none.
func BuildDigest(ctx context.Context, p *semantic.Project, ex Executor, req DigestRequest) (*Digest, error) {
	if !req.Frequency.Valid() {
		return nil, invalid("frequency must be daily, weekly or monthly")
	}
	if req.TimeDimension == "" || req.Measure == "" {
		return nil, invalid("a measure and a time dimension are required")
	}
	loc := req.Location
	if loc == nil {
		loc = time.UTC
	}
	d := &Digest{Measure: req.Measure, Label: req.Measure, Frequency: req.Frequency, Series: []float64{}, Drivers: []DigestDriver{}}
	d.Current, d.Previous = req.Frequency.Periods(req.Now, loc)
	if mod, name, ok := strings.Cut(req.Measure, "."); ok {
		if m := p.Model(mod); m != nil {
			switch {
			case m.Measure(name) != nil:
				d.Label = labelOf(m.Measure(name).Label, name)
			case m.Metric(name) != nil:
				d.Label = labelOf(m.Metric(name).Label, name)
			default:
				return nil, invalid("unknown measure %q", req.Measure)
			}
		} else {
			return nil, invalid("unknown model %q", mod)
		}
	} else {
		return nil, invalid("measure %q must be qualified as model.name", req.Measure)
	}

	value := func(period Period) (*float64, error) {
		t, err := ex.Run(ctx, &semantic.Query{
			Measures: []string{req.Measure},
			Filters:  append(append([]*semantic.QueryFilter{}, req.Filters...), periodFilters(req.TimeDimension, period)...),
			Segments: req.Segments, Limit: 1, TimeZone: loc.String(),
		})
		if err != nil {
			return nil, err
		}
		if t.Rows() == 0 || len(t.Data) != 1 || t.Data[0][0] == nil {
			return nil, nil
		}
		r, err := ratOf(t.Data[0][0])
		if err != nil {
			return nil, err
		}
		f := toFloat(r)
		return &f, nil
	}
	var err error
	if d.Value, err = value(d.Current); err != nil {
		return nil, err
	}
	if d.PreviousValue, err = value(d.Previous); err != nil {
		return nil, err
	}
	if d.Value != nil && d.PreviousValue != nil {
		c := *d.Value - *d.PreviousValue
		d.Change = &c
		if *d.PreviousValue != 0 {
			pct := c / math.Abs(*d.PreviousValue) * 100
			d.ChangePercent = &pct
		}
	}

	// Trend: the metric per period over the last SparkPoints periods.
	from := d.Current.To
	for range SparkPoints {
		switch req.Frequency {
		case Weekly:
			from = from.AddDate(0, 0, -7)
		case Monthly:
			from = from.AddDate(0, -1, 0)
		default:
			from = from.AddDate(0, 0, -1)
		}
	}
	st, err := ex.Run(ctx, &semantic.Query{
		Measures:   []string{req.Measure},
		Dimensions: []semantic.QueryDim{{Field: req.TimeDimension, Grain: req.Frequency.grain()}},
		Filters:    append(append([]*semantic.QueryFilter{}, req.Filters...), periodFilters(req.TimeDimension, Period{From: from, To: d.Current.To})...),
		Segments:   req.Segments,
		Sort:       []semantic.QuerySort{{Field: req.TimeDimension, Grain: req.Frequency.grain()}},
		Limit:      SparkPoints + 2, TimeZone: loc.String(),
	})
	if err != nil {
		return nil, err
	}
	if len(st.Data) == 2 {
		for i := range st.Data[1] {
			if st.Data[1][i] == nil {
				continue
			}
			if r, err := ratOf(st.Data[1][i]); err == nil {
				d.Series = append(d.Series, toFloat(r))
			}
		}
		if len(d.Series) > SparkPoints {
			d.Series = d.Series[len(d.Series)-SparkPoints:]
		}
	}

	// Drivers need a change to explain and a metric that decomposes.
	if d.Change != nil && *d.Change != 0 {
		res, err := Drivers(ctx, p, ex, DriverRequest{
			Measure: req.Measure, TimeDimension: req.TimeDimension, Current: d.Current, Previous: d.Previous,
			Dimensions: req.Dimensions, Filters: req.Filters, Segments: req.Segments, TimeZone: loc.String(),
			TopValues: DigestDrivers, MaxDimensions: 3,
		})
		switch {
		case err == nil && len(res.Dimensions) > 0:
			for _, dr := range res.Dimensions[0].Drivers {
				if dr.Change == 0 {
					continue
				}
				d.Drivers = append(d.Drivers, DigestDriver{Dimension: res.Dimensions[0].Label, Value: dr.Value, Change: dr.Change})
			}
		case err == nil, errors.Is(err, ErrNotAnalysable), errors.Is(err, ErrInvalidRequest), errors.Is(err, semantic.ErrPolicyDenied):
			// no drivers to show
		default:
			return nil, err
		}
	}
	return d, nil
}

// PeriodLabel names the reported period for a subject line.
func (d *Digest) PeriodLabel() string {
	last := d.Current.To.AddDate(0, 0, -1)
	switch d.Frequency {
	case Monthly:
		return d.Current.From.Format("January 2006")
	case Weekly:
		return d.Current.From.Format("2 Jan") + " – " + last.Format("2 Jan 2006")
	}
	return d.Current.From.Format("Mon 2 Jan 2006")
}

var sparkRunes = []rune("▁▂▃▄▅▆▇█")

// Sparkline draws values as block characters scaled between their minimum
// and maximum; a flat series is drawn at mid height.
func Sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	lo, hi := values[0], values[0]
	for _, v := range values {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	var b strings.Builder
	for _, v := range values {
		i := len(sparkRunes) / 2
		if hi > lo {
			i = int(math.Round((v - lo) / (hi - lo) * float64(len(sparkRunes)-1)))
		}
		b.WriteRune(sparkRunes[i])
	}
	return b.String()
}

// Text renders the digest as plain text for email, Slack and Teams.
func (d *Digest) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %s\n\n", d.Label, d.PeriodLabel())
	if d.Value == nil {
		b.WriteString("No data for this period.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Value: %s", formatNumber(*d.Value))
	if d.Change != nil {
		arrow := "no change"
		switch {
		case *d.Change > 0:
			arrow = "up " + formatNumber(*d.Change)
		case *d.Change < 0:
			arrow = "down " + formatNumber(-*d.Change)
		}
		fmt.Fprintf(&b, " (%s", arrow)
		if d.ChangePercent != nil && *d.Change != 0 {
			fmt.Fprintf(&b, ", %s%%", formatNumber(math.Abs(*d.ChangePercent)))
		}
		fmt.Fprintf(&b, " on the previous %s)", map[Frequency]string{Daily: "day", Weekly: "week", Monthly: "month"}[d.Frequency])
	} else if d.PreviousValue == nil {
		b.WriteString(" (no data in the previous period)")
	}
	b.WriteString("\n")
	if len(d.Series) > 1 {
		fmt.Fprintf(&b, "Trend: %s (last %d periods)\n", Sparkline(d.Series), len(d.Series))
	}
	if len(d.Drivers) > 0 {
		b.WriteString("Top drivers:\n")
		for _, dr := range d.Drivers {
			fmt.Fprintf(&b, "  %s = %s: %s\n", dr.Dimension, dr.Value, signed(dr.Change))
		}
	}
	return b.String()
}
