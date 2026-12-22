// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"strings"
	"testing"
)

//nolint:misspell // the shared format model's JSON uses `color` and `center`
const goodBlockFormat = `{"format":{"revenue":{"style":"currency","currency":"SEK","decimals":0,"prefix":"~","suffix":"","dateGranularity":"month"}},
"columnStyle":{"revenue":{"align":"right","width":120,"bold":true,"wrap":false,"hidden":false}},
"striped":false,"density":"comfortable","totalsRow":true,
"conditional":[{"kind":"threshold","column":"revenue","operator":"between","value":1,"value2":9,"status":"good"},
 {"kind":"threshold","column":"region","operator":"=","value":"North","color":"#257de0","wholeRow":true},
 {"kind":"scale","column":"revenue","scale":"diverging","min":0,"max":10,"mid":5},{"kind":"bar","column":"revenue"}],
"seriesColors":{"revenue":"#257de0"},"valueAxis":{"title":"Sales","min":0,"max":100,"log":false,"grid":false},
"categoryAxis":{"title":"Region"},"legendPosition":"bottom","showLegend":true,"showValues":true,"stack":"percent"}`

//nolint:misspell // the shared format model's JSON uses `color` and `center`
func TestValidateBlockFormat(t *testing.T) {
	doc := func(format string) string {
		return strings.Replace(goodDocument, `"format":{"format":{"revenue":{"decimals":2}}}`, `"format":`+format, 1)
	}
	if err := ValidateDocument([]byte(doc(goodBlockFormat))); err != nil {
		t.Fatalf("valid format rejected: %v", err)
	}
	for _, ok := range []string{`null`, `{}`, `{"format":{"a":{"thousands":true}}}`, `{"format":{"a":{"thousands":false,"decimals":2}}}`,
		`{"crossStyle":{"borders":"grid","totals":"both","separators":false,"zones":{"header":{"bold":true,"italic":true,"align":"center","fill":"#112233","color":"#ffffff"},"rowLabel":{},"body":{},"total":{"bold":true}}}}`} {
		if err := ValidateDocument([]byte(doc(ok))); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
	// Chart blocks keep the same threshold rule shape as tables.
	chart := strings.Replace(goodDocument, `"type":"table","kind":"vertical"`, `"type":"chart","kind":"column"`, 1)
	chartRules := `{"conditional":[{"kind":"threshold","column":"revenue","operator":"<","value":100,"status":"critical"},{"kind":"threshold","column":"revenue","operator":"between","value":100,"value2":200,"color":"#aabbcc"}]}`
	if err := ValidateDocument([]byte(strings.Replace(chart, `"format":{"format":{"revenue":{"decimals":2}}}`, `"format":`+chartRules, 1))); err != nil {
		t.Errorf("chart rules rejected: %v", err)
	}
	badChart := strings.Replace(chart, `"format":{"format":{"revenue":{"decimals":2}}}`, `"format":{"conditional":[{"kind":"threshold","column":"revenue","operator":">","value":1,"status":"fine"}]}`, 1)
	if err := ValidateDocument([]byte(badChart)); !errors.Is(err, ErrInvalid) {
		t.Errorf("chart rule with a bad status: want ErrInvalid, got %v", err)
	}
	long := strings.Repeat("a", 201)
	cases := map[string]string{
		"unknown key":      `{"colour":"red"}`,
		"old flat shape":   `{"decimals":2}`,
		"not an object":    `[]`,
		"style":            `{"format":{"a":{"style":"bitcoin"}}}`,
		"currency":         `{"format":{"a":{"currency":"sek"}}}`,
		"decimals":         `{"format":{"a":{"decimals":11}}}`,
		"negative decimal": `{"format":{"a":{"decimals":-1}}}`,
		"decimals type":    `{"format":{"a":{"decimals":"2"}}}`,
		"thousands text":   `{"format":{"a":{"thousands":"yes"}}}`,
		"thousands number": `{"format":{"a":{"thousands":1}}}`,
		"affix":            `{"format":{"a":{"prefix":"` + strings.Repeat("x", 17) + `"}}}`,
		"granularity":      `{"format":{"a":{"dateGranularity":"decade"}}}`,
		"pattern":          `{"format":{"a":{"pattern":"` + strings.Repeat("0", 101) + `"}}}`,
		"empty column":     `{"format":{"":{"decimals":1}}}`,
		"long column":      `{"columnStyle":{"` + long + `":{}}}`,
		"align":            `{"columnStyle":{"a":{"align":"justify"}}}`,
		"width":            `{"columnStyle":{"a":{"width":0}}}`,
		"width large":      `{"columnStyle":{"a":{"width":5000}}}`,
		"row height":       `{"rowHeight":0}`,
		"header height":    `{"headerHeight":5000}`,
		"density":          `{"density":"tight"}`,
		"rule kind":        `{"conditional":[{"kind":"icon","column":"a"}]}`,
		"rule column":      `{"conditional":[{"kind":"bar","column":""}]}`,
		"rule operator":    `{"conditional":[{"kind":"threshold","column":"a","operator":"~"}]}`,
		"rule status":      `{"conditional":[{"kind":"threshold","column":"a","operator":">","value":1,"status":"fine"}]}`,
		"rule colour":      `{"conditional":[{"kind":"threshold","column":"a","operator":">","value":1,"color":"red"}]}`,
		"rule value":       `{"conditional":[{"kind":"threshold","column":"a","operator":">","value":{"x":1}}]}`,
		"rule scale":       `{"conditional":[{"kind":"scale","column":"a","scale":"rainbow"}]}`,
		"too many rules":   `{"conditional":[` + strings.TrimSuffix(strings.Repeat(`{"kind":"bar","column":"a"},`, MaxBlockRules+1), ",") + `]}`,
		"series colour":    `{"seriesColors":{"a":"blue"}}`,
		"axis title":       `{"valueAxis":{"title":"` + long + `"}}`,
		"legend":           `{"legendPosition":"left"}`,
		"stack":            `{"stack":"heap"}`,
		"cross borders":    `{"crossStyle":{"borders":"dashed"}}`,
		"cross totals":     `{"crossStyle":{"totals":"all"}}`,
		"cross zone":       `{"crossStyle":{"zones":{"footer":{"bold":true}}}}`,
		"cross colour":     `{"crossStyle":{"zones":{"body":{"fill":"red"}}}}`,
		"cross align":      `{"crossStyle":{"zones":{"body":{"align":"justify"}}}}`,
		"cross key":        `{"crossStyle":{"lines":"all"}}`,
		"too big":          `{"seriesColors":{"a":"#000000"},"valueAxis":{"title":"` + strings.Repeat("a", MaxBlockFormatSize) + `"}}`,
	}
	for name, f := range cases {
		err := ValidateDocument([]byte(doc(f)))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

// Cross tables take the same rule shape, validation and cap as vertical tables.
func TestValidateCrossTableRules(t *testing.T) {
	cross := func(format string) string {
		d := strings.Replace(goodDocument, `"type":"chart","kind":"column"`, `"type":"table","kind":"cross"`, 1)
		return strings.Replace(d, `"format":{"format":{"revenue":{"decimals":2}}}`, `"format":`+format, 1)
	}
	if !strings.Contains(cross(`{}`), `"kind":"cross"`) {
		t.Fatal("fixture has no cross table")
	}
	ok := `{"conditional":[{"kind":"threshold","column":"revenue","operator":">","value":100,"status":"good"},` +
		`{"kind":"scale","column":"revenue","scale":"sequential"},{"kind":"bar","column":"revenue"}]}`
	if err := ValidateDocument([]byte(cross(ok))); err != nil {
		t.Fatalf("rules on a cross table rejected: %v", err)
	}
	many := `{"conditional":[` + strings.TrimSuffix(strings.Repeat(`{"kind":"bar","column":"a"},`, MaxBlockRules+1), ",") + `]}`
	for name, f := range map[string]string{
		"status":   `{"conditional":[{"kind":"threshold","column":"a","operator":">","value":1,"status":"fine"}]}`,
		"too many": many,
	} {
		if err := ValidateDocument([]byte(cross(f))); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestBlockFormatPrintPattern(t *testing.T) {
	two, zero, one := 2, 0, 1
	yes, no := true, false
	cases := []struct {
		name string
		in   blockFormatOptions
		want string
	}{
		{"auto", blockFormatOptions{}, ""},
		{"decimals", blockFormatOptions{Decimals: &two}, "#,##0.00"},
		{"integer", blockFormatOptions{Decimals: &zero}, "#,##0"},
		{"percent", blockFormatOptions{Style: "percent", Decimals: &zero}, "#,##0%"},
		{"percent whole", blockFormatOptions{Style: "percent", PercentIsWhole: true, Decimals: &two}, `#,##0.00"%"`},
		{"currency", blockFormatOptions{Style: "currency", Currency: "SEK", Decimals: &zero}, `#,##0" SEK"`},
		{"currency default decimals", blockFormatOptions{Style: "currency"}, `#,##0.00" USD"`},
		{"affixes", blockFormatOptions{Prefix: "~", Suffix: " st"}, `"~"#,##0.##" st"`},
		{"pattern wins", blockFormatOptions{Pattern: "0.0", Style: "percent"}, "0.0"},
		{"thousands on", blockFormatOptions{Thousands: &yes, Decimals: &two}, "#,##0.00"},
		{"thousands off", blockFormatOptions{Thousands: &no, Decimals: &two}, "0.00"},
		{"thousands off integer", blockFormatOptions{Thousands: &no, Decimals: &zero}, "0"},
		{"thousands off with prefix", blockFormatOptions{Thousands: &no, Style: "number", Prefix: "-"}, `"-"0.##`},
		{"thousands off percent", blockFormatOptions{Style: "percent", Thousands: &no, Decimals: &one}, "0.0%"},
		{"thousands off percent whole", blockFormatOptions{Style: "percent", PercentIsWhole: true, Thousands: &no}, `0"%"`},
		{"thousands off currency", blockFormatOptions{Style: "currency", Currency: "SEK", Thousands: &no, Decimals: &zero}, `0" SEK"`},
		{"thousands off currency default decimals", blockFormatOptions{Style: "currency", Thousands: &no}, `0.00" USD"`},
		{"thousands on currency", blockFormatOptions{Style: "currency", Currency: "EUR", Thousands: &yes, Decimals: &zero}, `#,##0" EUR"`},
		{"thousands alone keeps default", blockFormatOptions{Thousands: &no}, ""},
		{"pattern beats thousands", blockFormatOptions{Pattern: "#,##0", Thousands: &no}, "#,##0"},
		{"compact ignores thousands", blockFormatOptions{Style: "compact", Thousands: &no}, ""},
		{"compact has none", blockFormatOptions{Style: "compact"}, ""},
	}
	for _, c := range cases {
		if got := c.in.printPattern(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

//nolint:misspell // the shared format model's JSON uses `color` and `center`
func TestPrintAppliesBlockFormats(t *testing.T) {
	def := strings.Replace(printDocument, `"assignment":{"fields":["region","product","revenue","v:x"]},`,
		`"assignment":{"fields":["region","product","revenue","v:x"]},"format":{"format":{"revenue":{"style":"currency","currency":"SEK","decimals":0}},"columnStyle":{"product":{"hidden":true},"revenue":{"align":"center"}}},`, 1)
	if def == printDocument {
		t.Fatal("fixture was not changed")
	}
	_, pages := layoutPrint(t, def, printResults())
	first := pageText(pages[0])
	if !strings.Contains(first, "SEK") {
		t.Errorf("revenue is not printed with the block's format: %s", first)
	}
	// The table's header row lists region then revenue; "product" is only a title of the chart tables.
	if !strings.Contains(first, "region|Revenue|") {
		t.Errorf("a hidden column is printed in the table: %s", first)
	}
}

func TestBlockFormatDefaultPattern(t *testing.T) {
	no, yes := false, true
	cases := []struct {
		name string
		in   blockFormatOptions
		def  string
		want string
	}{
		{"absent", blockFormatOptions{}, "#,##0.##", "#,##0.##"},
		{"on", blockFormatOptions{Thousands: &yes}, "#,##0.##", "#,##0.##"},
		{"off", blockFormatOptions{Thousands: &no}, "#,##0.##", "0.##"},
		{"off integer column", blockFormatOptions{Thousands: &no, Style: "number"}, "#,##0", "0"},
		{"off compact", blockFormatOptions{Thousands: &no, Style: "compact"}, "#,##0.##", "#,##0.##"},
	}
	for _, c := range cases {
		if got := c.in.defaultPattern(c.def); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
