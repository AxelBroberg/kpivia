// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"strings"
	"testing"
)

const appTable = "0198a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

func TestValidateApp(t *testing.T) {
	ok := `{"schemaVersion":1,"pages":[{"id":"p1","name":"Requests","visibleTo":["viewer","editor"]}],
	"cards":[{"id":"c1","tab":"p1","type":"requests","x":0,"y":0,"w":12,"h":6,"visibleTo":["editor"]},
	{"id":"c2","tab":"p1","type":"input_form","inputTableId":"` + appTable + `","x":0,"y":6,"w":6,"h":6}],
	"actions":[{"id":"a1","type":"submit","label":"Submit"},{"id":"a2","type":"approve","label":"Approve","visibleTo":["editor"],"webhooks":["w1"]}],
	"approval":{"inputTableId":"` + appTable + `","approverRoles":["editor","admin"]},
	"webhooks":[{"id":"w1","name":"ERP","url":"https://erp.example.com/hook"}]}`
	if err := ValidateApp([]byte(ok)); err != nil {
		t.Fatalf("valid app rejected: %v", err)
	}
	bad := map[string]string{
		"version":        `{"schemaVersion":2,"pages":[{"id":"p","name":"x"}]}`,
		"no pages":       `{"schemaVersion":1,"pages":[]}`,
		"unknown role":   `{"schemaVersion":1,"pages":[{"id":"p","name":"x","visibleTo":["root"]}]}`,
		"card page":      `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"cards":[{"id":"c","tab":"zz","type":"text","x":0,"y":0,"w":1,"h":1}]}`,
		"http webhook":   `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"webhooks":[{"id":"w","name":"n","url":"http://example.com/h"}]}`,
		"creds webhook":  `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"webhooks":[{"id":"w","name":"n","url":"https://u:p@example.com/h"}]}`,
		"action hook":    `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"actions":[{"id":"a","type":"comment","label":"c","webhooks":["nope"]}]}`,
		"approve w/o":    `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"actions":[{"id":"a","type":"approve","label":"c"}]}`,
		"action type":    `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"actions":[{"id":"a","type":"delete","label":"c"}]}`,
		"approval table": `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"approval":{"inputTableId":"x","approverRoles":["admin"]}}`,
		"no approvers":   `{"schemaVersion":1,"pages":[{"id":"p","name":"x"}],"approval":{"inputTableId":"` + appTable + `","approverRoles":[]}}`,
		"too large":      `{"schemaVersion":1,"pages":[{"id":"p","name":"` + strings.Repeat("a", MaxDefinitionSize) + `"}]}`,
	}
	for name, def := range bad {
		if err := ValidateApp([]byte(def)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}
