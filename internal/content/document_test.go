// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

const goodDocument = `{"schemaVersion":1,
"queries":[{"id":"q1","name":"Sales","query":{"measures":["sales.revenue"],"dimensions":[{"field":"region"},{"field":"day","grain":"month"}]},"refreshOnOpen":true},
{"id":"q2","name":"Budget","query":{"sql":"select 1"}}],
"mergeKeys":[{"name":"Region","fields":[{"queryId":"q1","field":"region"},{"queryId":"q2","field":"area"}]}],
"controls":[{"id":"c1","label":"Year","type":"select","op":"eq","default":2026,"mappings":[{"queryId":"q1","field":"year"}]}],
"variables":[{"id":"v1","name":"Total","formula":"SUM([amount])"}],
"reports":[{"id":"r1","name":"Overview","layout":"canvas",
 "filters":[{"field":"year","op":"eq","value":2026}],
 "sections":[{"id":"s1","dimension":"region","queryId":"q1","break":true,"sort":"asc"}],
 "blocks":[{"id":"b1","type":"table","kind":"vertical","queryId":"q1","x":0,"y":0,"w":400,"h":200,"assignment":{"rows":["region"]}},
 {"id":"b2","type":"chart","kind":"column","queryId":"q1","sectionId":"s1","x":0,"y":210,"w":400,"h":200,"format":{"format":{"revenue":{"decimals":2}}},"z":1,
  "sorts":[{"field":"region","dir":"asc"},{"field":"revenue","dir":"desc"}],"ranking":{"measure":"revenue","n":5,"order":"top"}},
 {"id":"b3","type":"cell","kind":"formula","x":410,"y":0,"w":100,"h":30,"formula":"=1+1","text":"hi"}]},
 {"id":"r2","name":"Invoice","layout":"print","blocks":[],"print":{"schemaVersion":1}}]}`

func TestValidateDocument(t *testing.T) {
	if err := ValidateDocument([]byte(goodDocument)); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}
	if err := ValidateDocument([]byte(`{"schemaVersion":1,"queries":[],"reports":[]}`)); err != nil {
		t.Fatalf("empty document rejected: %v", err)
	}
	rep := func(from, to string) string { return strings.Replace(goodDocument, from, to, 1) }
	many := func(n int, item string) string { return strings.TrimSuffix(strings.Repeat(item+",", n), ",") }
	cases := map[string]string{
		"version":            rep(`"schemaVersion":1`, `"schemaVersion":2`),
		"types":              `{"schemaVersion":"1"}`,
		"query id":           rep(`"id":"q1"`, `"id":"q 1"`),
		"dup query id":       rep(`"id":"q2"`, `"id":"q1"`),
		"query name":         rep(`"name":"Sales"`, `"name":""`),
		"query object":       rep(`"query":{"measures":["sales.revenue"],"dimensions":[{"field":"region"},{"field":"day","grain":"month"}]}`, `"query":"x"`),
		"too many queries":   `{"schemaVersion":1,"queries":[` + many(MaxDocumentQueries+1, `{"id":"q","name":"n","query":{}}`) + `],"reports":[]}`,
		"merge ref":          rep(`{"queryId":"q2","field":"area"}`, `{"queryId":"nope","field":"area"}`),
		"merge single query": rep(`{"queryId":"q2","field":"area"}`, `{"queryId":"q1","field":"day__month"}`),
		"merge one field":    rep(`{"queryId":"q1","field":"region"},{"queryId":"q2","field":"area"}`, `{"queryId":"q1","field":"region"}`),
		"merge not a dim":    rep(`{"queryId":"q1","field":"region"}`, `{"queryId":"q1","field":"revenue"}`),
		"merge dup name":     rep(`"mergeKeys":[`, `"mergeKeys":[{"name":"Region","fields":[{"queryId":"q1","field":"region"},{"queryId":"q2","field":"x"}]},`),
		"too many merges":    rep(`"mergeKeys":[`, `"mergeKeys":[`+mergeN(MaxDocumentMergeKeys)+`,`),
		"section merged":     rep(`"dimension":"region"`, `"dimension":"m:Nope"`),
		"assign merged":      rep(`"assignment":{"rows":["region"]}`, `"assignment":{"rows":["m:Nope"]}`),
		"assign other query": rep(`"assignment":{"rows":["region"]}`, `"assignment":{"rows":["q:zz:amount"]}`),
		"merge name":         rep(`"name":"Region"`, `"name":""`),
		"control ref":        rep(`"mappings":[{"queryId":"q1"`, `"mappings":[{"queryId":"zz"`),
		"control type":       rep(`"type":"select"`, `"type":""`),
		"dup control":        rep(`"controls":[{"id":"c1"`, `"controls":[{"id":"c1","label":"x","type":"t"},{"id":"c1"`),
		"variable formula":   rep(`"formula":"SUM([amount])"`, `"formula":"`+strings.Repeat("a", 2001)+`"`),
		"dup variable":       rep(`"variables":[{"id":"v1","name":"Total","formula":"SUM([amount])"}`, `"variables":[{"id":"v1","name":"a","formula":""},{"id":"v1","name":"b","formula":""}`),
		"variable bracket":   rep(`"name":"Total"`, `"name":"To[tal"`),
		"dup variable name":  rep(`"variables":[{"id":"v1","name":"Total","formula":"SUM([amount])"}`, `"variables":[{"id":"v1","name":"Total","formula":""},{"id":"v2","name":"total","formula":""}`),
		"assign variable":    rep(`"assignment":{"rows":["region"]}`, `"assignment":{"rows":["v:nope"]}`),
		"layout":             rep(`"layout":"canvas"`, `"layout":"grid"`),
		"dup report":         rep(`"id":"r2"`, `"id":"r1"`),
		"section dim":        rep(`"dimension":"region"`, `"dimension":""`),
		"section query":      rep(`"queryId":"q1","break"`, `"queryId":"nope","break"`),
		"section sort":       rep(`"sort":"asc"`, `"sort":"up"`),
		"too many sections":  `{"schemaVersion":1,"queries":[],"reports":[{"id":"r","name":"n","layout":"canvas","sections":[` + sectionsN(MaxDocumentSections+1) + `],"blocks":[]}]}`,
		"dup section":        rep(`"sections":[{"id":"s1"`, `"sections":[{"id":"s1","dimension":"x"},{"id":"s1"`),
		"block section":      rep(`"sectionId":"s1"`, `"sectionId":"s9"`),
		"sort dir":           rep(`"dir":"asc"`, `"dir":"up"`),
		"sort field":         rep(`"field":"region","dir"`, `"field":"","dir"`),
		"dup sort field":     rep(`"field":"revenue","dir"`, `"field":"region","dir"`),
		"too many sorts":     rep(`"sorts":[`, `"sorts":[`+many(MaxBlockSorts, `{"field":"x","dir":"asc"}`)+`,`),
		"ranking n":          rep(`"n":5`, `"n":0`),
		"ranking n large":    rep(`"n":5`, `"n":1001`),
		"ranking order":      rep(`"order":"top"`, `"order":"first"`),
		"ranking measure":    rep(`"measure":"revenue"`, `"measure":""`),
		"ranking types":      rep(`"n":5`, `"n":"5"`),
		"print type":         rep(`"print":{"schemaVersion":1}`, `"print":3`),
		"block type":         rep(`"type":"table"`, `"type":"image"`),
		"table kind":         rep(`"kind":"vertical"`, `"kind":"pie"`),
		"chart kind":         rep(`"kind":"column"`, `"kind":"vertical"`),
		"cell kind":          rep(`"kind":"formula"`, `"kind":"column"`),
		"block query":        rep(`"queryId":"q1","sectionId"`, `"queryId":"nope","sectionId"`),
		"dup block":          rep(`"id":"b2"`, `"id":"b1"`),
		"negative geometry":  rep(`"x":410`, `"x":-1`),
		"huge geometry":      rep(`"w":100,`, `"w":100001,`),
		"missing geometry":   rep(`"h":30,`, ``),
		"block formula":      rep(`"formula":"=1+1"`, `"formula":"`+strings.Repeat("a", 2001)+`"`),
		"assignment":         rep(`"assignment":{"rows":["region"]}`, `"assignment":[]`),
		"too many blocks":    `{"schemaVersion":1,"queries":[],"reports":[{"id":"r","name":"n","layout":"canvas","blocks":[` + blocksN(MaxDocumentBlocks+1) + `]}]}`,
		"too big":            goodDocument + strings.Repeat(" ", MaxDefinitionSize),
	}
	for name, def := range cases {
		err := ValidateDocument([]byte(def))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func sectionsN(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"id":"s` + strconv.Itoa(i) + `","dimension":"d"}`)
	}
	return b.String()
}

func blocksN(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"id":"b` + strconv.Itoa(i) + `","type":"cell","kind":"blank","x":0,"y":0,"w":1,"h":1}`)
	}
	return b.String()
}

func mergeN(n int) string {
	var parts []string
	for i := range n {
		parts = append(parts, `{"name":"K`+strconv.Itoa(i)+`","fields":[{"queryId":"q1","field":"region"},{"queryId":"q2","field":"a"}]}`)
	}
	return strings.Join(parts, ",")
}

func TestValidateDocumentMergedItems(t *testing.T) {
	ok := strings.Replace(goodDocument, `"assignment":{"rows":["region"]}`, `"assignment":{"rows":["m:Region"],"values":["q:q2:budget","v:v1"]}`, 1)
	ok = strings.Replace(ok, `"dimension":"region"`, `"dimension":"m:Region"`, 1)
	if err := ValidateDocument([]byte(ok)); err != nil {
		t.Fatalf("merged items rejected: %v", err)
	}
	// Exactly the limit is fine; a SQL query's columns are not checked.
	atLimit := strings.Replace(goodDocument, `"mergeKeys":[`, `"mergeKeys":[`+mergeN(MaxDocumentMergeKeys-1)+`,`, 1)
	if err := ValidateDocument([]byte(atLimit)); err != nil {
		t.Fatalf("limit rejected: %v", err)
	}
}
