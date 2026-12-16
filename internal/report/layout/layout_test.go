package layout

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const invoiceDef = `{"schemaVersion":1,"page":{"size":"A4","orientation":"portrait","margins":{"top":10,"right":10,"bottom":10,"left":10}},
"groups":[{"name":"customer","field":"customer","pageBreakBefore":false,"repeatHeader":true}],
"bands":[
{"id":"rh","type":"reportHeader","height":20,"elements":[{"type":"text","x":0,"y":0,"w":100,"h":10,"text":"Sales"}]},
{"id":"ph","type":"pageHeader","height":10,"elements":[{"type":"text","x":0,"y":0,"w":50,"h":5,"text":"Page {page} of {pages}"}]},
{"id":"gh","type":"groupHeader","group":"customer","height":10,"elements":[{"type":"field","field":"customer","x":0,"y":0,"w":50,"h":5,"bold":true}]},
{"id":"d","type":"detail","height":10,"elements":[{"type":"field","field":"amount","x":0,"y":0,"w":30,"h":5,"decimals":2}]},
{"id":"gf","type":"groupFooter","group":"customer","height":10,"elements":[{"type":"summary","fn":"sum","field":"amount","x":0,"y":0,"w":30,"h":5,"decimals":2}]},
{"id":"pf","type":"pageFooter","height":10,"elements":[{"type":"text","x":0,"y":0,"w":50,"h":5,"text":"Confidential"}]},
{"id":"rf","type":"reportFooter","height":10,"elements":[{"type":"summary","fn":"count","scope":"report","x":0,"y":0,"w":30,"h":5}]}
]}`

func rows(n int, customers ...string) []Row {
	var out []Row
	for i := 0; i < n; i++ {
		out = append(out, Row{"customer": customers[i%len(customers)], "amount": float64(i + 1)})
	}
	return out
}

func texts(p Page) []string {
	var out []string
	for _, it := range p.Items {
		if it.Kind == KindText {
			out = append(out, it.Text)
		}
	}
	return out
}

func TestGroupsSubtotalsAndSinglePage(t *testing.T) {
	pages, err := Layout([]byte(invoiceDef), rows(4, "B", "A"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	got := strings.Join(texts(pages[0]), "|")
	// Groups sorted: A has amounts 2,4 and B has 1,3.
	want := "Page 1 of 1|Sales|A|2.00|4.00|6.00|B|1.00|3.00|4.00|4|Confidential"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestPaginationRepeatsHeaderAndNumbersPages(t *testing.T) {
	pages, err := Layout([]byte(invoiceDef), rows(60, "A"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 3 {
		t.Fatalf("expected several pages, got %d", len(pages))
	}
	for i, p := range pages {
		tx := texts(p)
		if tx[len(tx)-1] != "Confidential" && !(i == len(pages)-1) {
			t.Errorf("page %d lacks footer: %v", i+1, tx)
		}
		if want := fmt.Sprintf("Page %d of %d", i+1, len(pages)); !contains(tx, want) {
			t.Errorf("page %d lacks %q: %v", i+1, want, tx)
		}
		if i > 0 && !contains(tx, "A") {
			t.Errorf("page %d did not repeat the group header", i+1)
		}
		for _, it := range p.Items {
			if it.Y < 10-1e-9 || it.Y+it.H > p.Height-10+1e-9 {
				t.Errorf("page %d item outside margins: %+v", i+1, it)
			}
		}
	}
}

func TestPageBreakBeforeGroup(t *testing.T) {
	def := strings.Replace(invoiceDef, `"pageBreakBefore":false`, `"pageBreakBefore":true`, 1)
	pages, err := Layout([]byte(def), rows(4, "A", "B"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2 (one per group)", len(pages))
	}
}

func TestEmptyAndLimits(t *testing.T) {
	pages, err := Layout([]byte(invoiceDef), nil)
	if err != nil || len(pages) != 1 {
		t.Fatalf("empty report: %v, %d pages", err, len(pages))
	}
	if _, err := Layout([]byte(strings.Replace(invoiceDef, `"top":10`, `"top":270`, 1)), nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tiny page: %v", err)
	}
	if _, err := Layout([]byte(`{"page":{"size":"B9"}}`), nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown size: %v", err)
	}
	if _, err := Layout([]byte(`not json`), nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad json: %v", err)
	}
	huge := strings.Replace(invoiceDef, `"height":10,"elements":[{"type":"field","field":"amount"`, `"height":250,"elements":[{"type":"field","field":"amount"`, 1)
	if _, err := Layout([]byte(huge), rows(MaxPages+10, "A")); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("page cap: %v", err)
	}
}

func TestLandscapeSwapsSize(t *testing.T) {
	def := strings.Replace(invoiceDef, `"portrait"`, `"landscape"`, 1)
	pages, err := Layout([]byte(def), rows(1, "A"))
	if err != nil || pages[0].Width != 297 || pages[0].Height != 210 {
		t.Fatalf("%v %+v", err, pages[0])
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
