// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

var day0 = time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC) // a Monday

// weekly builds a daily series with a weekday pattern (weekends are low) and
// small deterministic noise.
func weekly(n int) []Point {
	var pts []Point
	for i := 0; i < n; i++ {
		t := day0.AddDate(0, 0, i)
		base := 1000.0
		if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
			base = 400
		}
		noise := float64((i*37)%11-5) * 4 // -20..20
		pts = append(pts, Point{t, base + noise})
	}
	return pts
}

func detect(t *testing.T, pts []Point, p Params) Verdict {
	t.Helper()
	v, err := Detect(pts, p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNormalPointIsNotFlagged(t *testing.T) {
	v := detect(t, weekly(60), Params{})
	if v.Anomalous || v.Learning || v.Season != SeasonDayOfWeek {
		t.Fatalf("%+v", v)
	}
	if !strings.Contains(v.Explanation, "within the 3 limit") {
		t.Error(v.Explanation)
	}
}

func TestSpikeIsFlaggedAndExplained(t *testing.T) {
	pts := weekly(60)
	last := &pts[len(pts)-1]
	last.V += 300
	v := detect(t, pts, Params{})
	if !v.Anomalous || v.Score <= 3 {
		t.Fatalf("%+v", v)
	}
	want := last.T.Weekday().String() + " norm"
	if !strings.Contains(v.Explanation, "standard deviations above the "+want) || !strings.Contains(v.Explanation, "past the 3 limit") {
		t.Error(v.Explanation)
	}
	last.V -= 600
	v = detect(t, pts, Params{})
	if !v.Anomalous || !strings.Contains(v.Explanation, "below") {
		t.Fatalf("drop: %+v", v)
	}
}

func TestSeasonalityPreventsWeekendFalsePositives(t *testing.T) {
	// 60 days end on a Saturday-or-Sunday for some n; check every ending.
	for n := 50; n < 64; n++ {
		if v := detect(t, weekly(n), Params{}); v.Anomalous {
			t.Errorf("n=%d flagged: %s", n, v.Explanation)
		}
	}
	// Without a season the same data is noisy enough to flag a weekend.
	flagged := false
	for n := 50; n < 64; n++ {
		if detect(t, weekly(n), Params{Season: SeasonNone}).Anomalous {
			flagged = true
		}
	}
	if !flagged {
		t.Error("expected the seasonless model to mistake weekends for anomalies")
	}
}

func TestSensitivityAndDirection(t *testing.T) {
	pts := weekly(60)
	pts[len(pts)-1].V += 110 // a moderate rise
	var counts = map[Sensitivity]bool{}
	for _, s := range []Sensitivity{SensitivityLow, SensitivityMedium, SensitivityHigh} {
		counts[s] = detect(t, pts, Params{Sensitivity: s}).Anomalous
	}
	if counts[SensitivityLow] && !counts[SensitivityHigh] {
		t.Errorf("sensitivity not monotone: %v", counts)
	}
	if !counts[SensitivityHigh] {
		t.Errorf("high sensitivity should flag a rise of 110: %+v", detect(t, pts, Params{Sensitivity: SensitivityHigh}))
	}
	pts[len(pts)-1].V += 500
	if detect(t, pts, Params{Direction: "decrease"}).Anomalous {
		t.Error("a rise flagged as decrease")
	}
	if !detect(t, pts, Params{Direction: "increase"}).Anomalous {
		t.Error("a rise not flagged as increase")
	}
}

func TestLearningWithShortHistory(t *testing.T) {
	v := detect(t, weekly(10), Params{})
	if !v.Learning || v.Anomalous {
		t.Fatalf("%+v", v)
	}
	if v := detect(t, nil, Params{}); !v.Learning {
		t.Fatalf("%+v", v)
	}
}

func TestAnnotationsSuppress(t *testing.T) {
	pts := weekly(60)
	last := &pts[len(pts)-1]
	last.V += 500
	span := Span{From: last.T.Add(-time.Hour), To: last.T.Add(time.Hour), Label: "Campaign"}
	v := detect(t, pts, Params{Suppress: []Span{span}})
	if v.Anomalous || v.Suppressed != "Campaign" || !strings.Contains(v.Explanation, "Campaign") {
		t.Fatalf("%+v", v)
	}
	// A past annotated spike must not poison the norm: with it removed the
	// next ordinary point stays normal, and a later real spike is still found.
	pts = weekly(60)
	for i := 40; i < 43; i++ {
		pts[i].V *= 3
	}
	pts[59].V += 400
	past := Span{From: pts[40].T, To: pts[42].T, Label: "Sale"}
	if v := detect(t, pts, Params{Suppress: []Span{past}}); !v.Anomalous {
		t.Fatalf("%+v", v)
	}
}

func TestConsecutive(t *testing.T) {
	pts := weekly(60)
	pts[59].V += 400
	if !detect(t, pts, Params{Consecutive: 1}).Anomalous {
		t.Fatal("single spike not flagged")
	}
	if detect(t, pts, Params{Consecutive: 2}).Anomalous {
		t.Error("a single spike flagged when two in a row are required")
	}
	pts[58].V += 400
	v := detect(t, pts, Params{Consecutive: 2})
	if !v.Anomalous || !strings.Contains(v.Explanation, "2 periods in a row") {
		t.Fatalf("%+v", v)
	}
}

func TestFlatSeriesDoesNotFlagTinyMoves(t *testing.T) {
	var pts []Point
	for i := 0; i < 40; i++ {
		pts = append(pts, Point{day0.AddDate(0, 0, i), 5000})
	}
	pts[39].V = 5030 // 0.6% move on a series with zero variance
	if v := detect(t, pts, Params{}); v.Anomalous {
		t.Fatalf("%+v", v)
	}
	pts[39].V = 5400
	if v := detect(t, pts, Params{}); !v.Anomalous {
		t.Fatalf("%+v", v)
	}
}

func TestHourlyAutoSeason(t *testing.T) {
	var pts []Point
	h0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 24*10; i++ {
		t := h0.Add(time.Duration(i) * time.Hour)
		v := 100.0
		if t.Hour() >= 9 && t.Hour() <= 17 {
			v = 900
		}
		pts = append(pts, Point{t, v + float64(i%5)})
	}
	v := detect(t, pts, Params{})
	if v.Season != SeasonHourOfDay || v.Anomalous {
		t.Fatalf("%+v", v)
	}
	pts[len(pts)-1].V = 800 // an off-hours point that looks like opening hours
	if v := detect(t, pts, Params{}); !v.Anomalous || !strings.Contains(v.Explanation, ":00 norm") {
		t.Fatalf("%+v", v)
	}
}

func TestUnsortedInputAndCap(t *testing.T) {
	pts := weekly(60)
	pts[59].V += 400
	rev := make([]Point, len(pts))
	for i, p := range pts {
		rev[len(pts)-1-i] = p
	}
	if !detect(t, rev, Params{}).Anomalous {
		t.Error("input order must not matter")
	}
	long := weekly(MaxPoints + 500)
	if v := detect(t, long, Params{}); v.Learning || math.IsNaN(v.Score) {
		t.Fatalf("%+v", v)
	}
}

func TestBadParams(t *testing.T) {
	for _, p := range []Params{{Sensitivity: "x"}, {Direction: "up"}, {Season: "year"}, {Consecutive: 11}, {MinHistory: MaxPoints}} {
		if _, err := Detect(weekly(40), p); !errors.Is(err, ErrBadParams) {
			t.Errorf("%+v: %v", p, err)
		}
	}
}

func TestParseTime(t *testing.T) {
	for _, s := range []string{"2026-12-01", "2026-12-01T10:00:00Z", "2026-12-01T10:00:00.5+01:00", "2026-12-01 10:00:00"} {
		if _, ok := ParseTime(s); !ok {
			t.Errorf("%s", s)
		}
	}
	if _, ok := ParseTime("yesterday"); ok {
		t.Error("accepted")
	}
	if _, ok := ParseTime(42); ok {
		t.Error("accepted number")
	}
}
