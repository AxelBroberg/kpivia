// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Season is the repeating pattern a series is compared within.
type Season string

// Seasons. The expected value of a point is the median of the same
// position in earlier seasons.
const (
	// SeasonAuto picks from the spacing of the points: hours give
	// hour_of_day, days give day_of_week, anything else none.
	SeasonAuto      Season = ""
	SeasonNone      Season = "none"
	SeasonDayOfWeek Season = "day_of_week"
	SeasonHourOfDay Season = "hour_of_day"
)

// Sensitivity maps to the robust z-score a point must reach to be flagged.
type Sensitivity string

// Sensitivities.
const (
	SensitivityLow    Sensitivity = "low"    // 4.0
	SensitivityMedium Sensitivity = "medium" // 3.0, the default
	SensitivityHigh   Sensitivity = "high"   // 2.5
)

// Threshold returns the z-score for s, or false for an unknown value.
func (s Sensitivity) Threshold() (float64, bool) {
	switch s {
	case SensitivityLow:
		return 4, true
	case SensitivityMedium, "":
		return 3, true
	case SensitivityHigh:
		return 2.5, true
	}
	return 0, false
}

// Limits of one detection. A series is cut to its last MaxPoints points and
// every point costs a median over at most Lookback values, so a run is
// O(MaxPoints·Lookback) with no allocation per point beyond the slices.
const (
	MaxPoints  = 2000
	Lookback   = 8  // earlier seasons compared per point
	MinHistory = 14 // default points needed before anything is flagged
	// RelativeScaleFloor stops a nearly constant series from flagging tiny
	// moves: the scale is at least this share of the expected value.
	RelativeScaleFloor = 0.01
	absoluteScaleFloor = 1e-9
	madToSigma         = 1.4826
)

// Point is one observation of a series.
type Point struct {
	T time.Time
	V float64
}

// Span is a closed time range [From, To] with a label, an event annotation
// that explains movements, such as a campaign or a holiday.
type Span struct {
	From, To time.Time
	Label    string
}

// Params tunes Detect.
type Params struct {
	Season      Season
	Sensitivity Sensitivity
	// Direction limits flags to "increase" or "decrease"; "" or "any" flags both.
	Direction string
	// MinHistory is the number of points before the latest that are needed;
	// zero means MinHistory.
	MinHistory int
	// Consecutive is how many of the latest points must all be anomalous in
	// the same direction; zero means 1.
	Consecutive int
	// Suppress lists annotated spans. Points inside them are ignored when
	// learning the norm, and a latest point inside one is never flagged.
	Suppress []Span
}

// Verdict is the outcome of Detect.
type Verdict struct {
	Anomalous bool
	// Learning means there is not enough history to judge yet.
	Learning bool
	// Suppressed names the annotation that explains the latest point.
	Suppressed string
	Latest     Point
	Expected   float64
	Scale      float64
	// Score is the robust z-score: (value − expected) / scale.
	Score  float64
	Season Season
	// Explanation is a plain-language account, set unless Learning.
	Explanation string

	// The facts behind Explanation, for callers that word it in another
	// language. Threshold and Consecutive are the limit and the number of
	// periods in a row that were judged; HavePoints and NeedPoints describe
	// a Learning verdict, and Comparable says whether the points counted are
	// those comparable with the latest one.
	Threshold   float64
	Consecutive int
	HavePoints  int
	NeedPoints  int
	Comparable  bool
}

// ErrBadParams is returned for invalid parameters.
var ErrBadParams = errors.New("insight: invalid detection parameters")

// Detect judges whether the latest point of a series is anomalous. The
// series is sorted by time, cut to MaxPoints and judged against earlier
// points only. The method is seasonal median and median absolute deviation,
// which a few earlier outliers do not distort, and every verdict explains
// itself with the numbers behind it.
func Detect(points []Point, p Params) (Verdict, error) {
	thr, ok := p.Sensitivity.Threshold()
	if !ok {
		return Verdict{}, fmt.Errorf("%w: sensitivity must be low, medium or high", ErrBadParams)
	}
	switch p.Direction {
	case "", "any", "increase", "decrease":
	default:
		return Verdict{}, fmt.Errorf("%w: direction must be increase, decrease or any", ErrBadParams)
	}
	switch p.Season {
	case SeasonAuto, SeasonNone, SeasonDayOfWeek, SeasonHourOfDay:
	default:
		return Verdict{}, fmt.Errorf("%w: season must be none, day_of_week or hour_of_day", ErrBadParams)
	}
	minHist, consec := p.MinHistory, p.Consecutive
	if minHist <= 0 {
		minHist = MinHistory
	}
	if consec <= 0 {
		consec = 1
	}
	if minHist > MaxPoints/2 || consec > 10 {
		return Verdict{}, fmt.Errorf("%w: min history at most %d and consecutive at most 10", ErrBadParams, MaxPoints/2)
	}

	pts := append([]Point(nil), points...)
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].T.Before(pts[j].T) })
	if len(pts) > MaxPoints {
		pts = pts[len(pts)-MaxPoints:]
	}
	season := p.Season
	if season == SeasonAuto {
		season = inferSeason(pts)
	}
	if len(pts) == 0 {
		return Verdict{Learning: true, Season: season}, nil
	}
	latest := pts[len(pts)-1]
	v := Verdict{Latest: latest, Season: season}
	if label := annotation(p.Suppress, latest.T); label != "" {
		v.Suppressed = label
		v.Explanation = fmt.Sprintf("%s is explained by the annotation %q.", formatNumber(latest.V), label)
		return v, nil
	}
	// Annotated points are not learned from.
	var hist []Point
	for _, pt := range pts {
		if annotation(p.Suppress, pt.T) == "" {
			hist = append(hist, pt)
		}
	}
	if len(hist) < minHist+consec {
		v.Learning = true
		v.HavePoints, v.NeedPoints = len(hist)-1, minHist
		v.Explanation = fmt.Sprintf("Not enough history yet: %d points, %d needed.", len(hist)-1, minHist)
		return v, nil
	}

	// Residuals of every point against the norm built from points before it.
	type judged struct{ expected, resid float64 }
	res := make([]judged, len(hist))
	var residuals []float64
	for i := range hist {
		e, ok := expectedAt(hist, i, season)
		if !ok {
			res[i] = judged{math.NaN(), math.NaN()}
			continue
		}
		res[i] = judged{e, hist[i].V - e}
		if i < len(hist)-consec {
			residuals = append(residuals, res[i].resid)
		}
	}
	if len(residuals) < minHist {
		v.Learning = true
		v.HavePoints, v.NeedPoints, v.Comparable = len(residuals), minHist, true
		v.Explanation = fmt.Sprintf("Not enough history yet: %d comparable points, %d needed.", len(residuals), minHist)
		return v, nil
	}
	centre := median(residuals)
	dev := make([]float64, len(residuals))
	for i, r := range residuals {
		dev[i] = math.Abs(r - centre)
	}
	mad := madToSigma * median(dev)

	score := func(i int) (z, expected, scale float64, ok bool) {
		if math.IsNaN(res[i].expected) {
			return 0, 0, 0, false
		}
		expected = res[i].expected
		scale = math.Max(mad, math.Max(RelativeScaleFloor*math.Abs(expected), absoluteScaleFloor))
		return (hist[i].V - expected - centre) / scale, expected, scale, true
	}
	n := len(hist)
	z, expected, scale, ok := score(n - 1)
	if !ok {
		v.Learning = true
		return v, nil
	}
	v.Expected, v.Scale, v.Score = expected, scale, z
	fires := func(z float64) bool {
		switch p.Direction {
		case "increase":
			return z >= thr
		case "decrease":
			return z <= -thr
		}
		return math.Abs(z) >= thr
	}
	anomalous := fires(z)
	for k := 2; k <= consec && anomalous; k++ {
		zk, _, _, ok := score(n - k)
		anomalous = ok && fires(zk) && (zk > 0) == (z > 0)
	}
	v.Anomalous = anomalous
	v.Threshold, v.Consecutive = thr, consec
	v.Explanation = explain(v, season, thr, consec)
	return v, nil
}

// annotation returns the label of the span containing t, or "".
func annotation(spans []Span, t time.Time) string {
	for _, s := range spans {
		if !t.Before(s.From) && !t.After(s.To) {
			if s.Label == "" {
				return "annotated event"
			}
			return s.Label
		}
	}
	return ""
}

// expectedAt is the median of the Lookback most recent earlier points that
// share point i's position in the season. ok is false until two exist.
func expectedAt(pts []Point, i int, season Season) (float64, bool) {
	var vals []float64
	for j := i - 1; j >= 0 && len(vals) < Lookback; j-- {
		if samePosition(pts[i].T, pts[j].T, season) {
			vals = append(vals, pts[j].V)
		}
	}
	if len(vals) < 2 {
		return 0, false
	}
	return median(vals), true
}

func samePosition(a, b time.Time, s Season) bool {
	a, b = a.UTC(), b.UTC()
	switch s {
	case SeasonDayOfWeek:
		return a.Weekday() == b.Weekday()
	case SeasonHourOfDay:
		return a.Hour() == b.Hour()
	}
	return true
}

// inferSeason chooses from the median spacing of the points.
func inferSeason(pts []Point) Season {
	if len(pts) < 3 {
		return SeasonNone
	}
	gaps := make([]float64, 0, len(pts)-1)
	for i := 1; i < len(pts); i++ {
		gaps = append(gaps, pts[i].T.Sub(pts[i-1].T).Hours())
	}
	switch g := median(gaps); {
	case g > 0 && g <= 2:
		return SeasonHourOfDay
	case g >= 20 && g <= 28:
		return SeasonDayOfWeek
	}
	return SeasonNone
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	if n := len(s); n%2 == 1 {
		return s[n/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func explain(v Verdict, season Season, thr float64, consec int) string {
	dir := "above"
	if v.Score < 0 {
		dir = "below"
	}
	norm := "recent norm"
	switch season {
	case SeasonDayOfWeek:
		norm = v.Latest.T.UTC().Weekday().String() + " norm"
	case SeasonHourOfDay:
		norm = fmt.Sprintf("%02d:00 norm", v.Latest.T.UTC().Hour())
	}
	s := fmt.Sprintf("%s standard deviations %s the %s (value %s, expected about %s)",
		strconv.FormatFloat(math.Abs(v.Score), 'f', 1, 64), dir, norm, formatNumber(v.Latest.V), formatNumber(v.Expected))
	if v.Anomalous {
		s += fmt.Sprintf(", past the %s limit", strconv.FormatFloat(thr, 'f', -1, 64))
		if consec > 1 {
			s += fmt.Sprintf(" for %d periods in a row", consec)
		}
	} else {
		s += fmt.Sprintf(", within the %s limit", strconv.FormatFloat(thr, 'f', -1, 64))
	}
	return s + "."
}

// ParseTime reads a result cell that holds a date or timestamp: the lossless
// encodings YYYY-MM-DD and RFC 3339, or a time.Time.
func ParseTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		x = strings.TrimSpace(x)
		for _, layout := range []string{time.RFC3339Nano, time.DateOnly, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
			if t, err := time.ParseInLocation(layout, x, time.UTC); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}
