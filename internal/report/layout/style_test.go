// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package layout

import "testing"

const styledDef = `{"page":{"size":"A4"},"bands":[{"id":"d","type":"detail","height":6,"elements":[
{"type":"field","field":"v","x":0,"y":0,"w":30,"h":5,"format":"#,##0.00;[Red](#,##0.00)","colour":"#112233","fill":"#EEEEEE","border":"bt","italic":true,"font":"mono",
 "rules":[{"if":"[v] > 1000","colour":"#00ff00","bold":true}]},
{"type":"field","field":"v","x":40,"y":0,"w":30,"h":5,"format":"not a [pattern","border":"zz","colour":"red;drop"}]}]}`

func styledRows(vals ...float64) []Row {
	var out []Row
	for _, v := range vals {
		out = append(out, Row{"v": v})
	}
	return out
}

func TestFormatPatternFollowsRegion(t *testing.T) {
	pages, err := WithRegion([]byte(styledDef), styledRows(1234.5), nil, nil, "de-DE")
	if err != nil {
		t.Fatal(err)
	}
	it := pages[0].Items[0]
	if it.Text != "1.234,50" {
		t.Errorf("text = %q", it.Text)
	}
}

func TestStyleAndConditionalRules(t *testing.T) {
	pages, err := Layout([]byte(styledDef), styledRows(-5, 2000))
	if err != nil {
		t.Fatal(err)
	}
	neg, big := pages[0].Items[0], pages[0].Items[2]
	if neg.Text != "(5.00)" || neg.Colour != "#c0392b" {
		t.Errorf("negative = %q %q", neg.Text, neg.Colour)
	}
	if neg.Fill != "#eeeeee" || neg.Border != "tb" || !neg.Italic || neg.Font != "mono" || neg.Bold {
		t.Errorf("style not carried: %+v", neg)
	}
	if big.Colour != "#00ff00" || !big.Bold || big.Text != "2,000.00" {
		t.Errorf("rule not applied: %+v", big)
	}
}

func TestInvalidStyleValuesAreDropped(t *testing.T) {
	pages, err := Layout([]byte(styledDef), styledRows(7))
	if err != nil {
		t.Fatal(err)
	}
	it := pages[0].Items[1]
	if it.Text != "7" || it.Colour != "" || it.Border != "" {
		t.Errorf("invalid values kept: %+v", it)
	}
}

func TestRuleAddsBorderSides(t *testing.T) {
	def := `{"page":{"size":"A4"},"bands":[{"id":"d","type":"detail","height":6,"elements":[
{"type":"field","field":"v","x":0,"y":0,"w":30,"h":5,"border":"b","borderColour":"#e2e8f0",
 "rules":[{"if":"[v] > 1000","border":"t","borderColour":"#94a3b8"}]},
{"type":"field","field":"v","x":40,"y":0,"w":30,"h":5,
 "rules":[{"if":"[v] > 1000","border":"tz"}]}]}]}`
	pages, err := Layout([]byte(def), styledRows(5, 2000))
	if err != nil {
		t.Fatal(err)
	}
	small, big, bare := pages[0].Items[0], pages[0].Items[2], pages[0].Items[3]
	if small.Border != "b" || small.BorderColour != "#e2e8f0" {
		t.Errorf("rule applied to a row it does not match: %+v", small)
	}
	if big.Border != "tb" || big.BorderColour != "#94a3b8" {
		t.Errorf("rule border not merged: %+v", big)
	}
	if bare.Border != "t" || bare.BorderWidth <= 0 {
		t.Errorf("rule border on a bare element: %+v", bare)
	}
}
